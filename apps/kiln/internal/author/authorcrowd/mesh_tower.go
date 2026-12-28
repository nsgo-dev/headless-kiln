package authorcrowd

import (
	"fmt"
	"math"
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

// MeshTowerStyle selects the architectural tower archetype to generate.
type MeshTowerStyle string

const (
	MeshTowerCastle     MeshTowerStyle = "castle"
	MeshTowerWatchtower MeshTowerStyle = "watchtower"
	MeshTowerWizard     MeshTowerStyle = "wizard"
	MeshTowerLighthouse MeshTowerStyle = "lighthouse"
	MeshTowerScifi      MeshTowerStyle = "scifi"
)

const (
	mtwrDefaultHeight  = 8.0
	mtwrDefaultRadius  = 2.0
	mtwrDefaultMerlons = 10
	mtwrMinMerlons     = 6
	mtwrMaxMerlons     = 24
	mtwrDefaultSeed    = int64(1)
	mtwrEps            = 1e-9
)

// MeshTowerOptions configures BuildMeshTower and WriteMeshTowerGLB.
type MeshTowerOptions struct {
	// Style selects the tower archetype: castle, watchtower, wizard, lighthouse, or scifi.
	Style MeshTowerStyle
	// Height is the total tower height in metres (> 0, default 8.0).
	Height float64
	// Radius is the base tower radius in metres (> 0, default 2.0).
	Radius float64
	// Roof adds a conical/pitched/domed roof cap when true; false leaves an open deck/parapet (default true).
	Roof bool
	// Merlons is the number of battlement merlons around the castle parapet in [6, 24] (default 10).
	Merlons int
	// WallColor overrides the primary wall/structure sRGB #RRGGBB colour when non-empty.
	WallColor string
	// RoofColor overrides the roof/secondary sRGB #RRGGBB colour when non-empty.
	RoofColor string
	// AccentColor overrides the trim/accent sRGB #RRGGBB colour when non-empty.
	AccentColor string
	// Seed drives deterministic organic architectural variation (default 1).
	Seed int64
}

// DefaultMeshTowerOptions returns the default procedural tower generator options.
func DefaultMeshTowerOptions() MeshTowerOptions {
	return MeshTowerOptions{
		Style:   MeshTowerCastle,
		Height:  mtwrDefaultHeight,
		Radius:  mtwrDefaultRadius,
		Roof:    true,
		Merlons: mtwrDefaultMerlons,
		Seed:    mtwrDefaultSeed,
	}
}

// MeshTowerReport summarizes a BuildMeshTower or WriteMeshTowerGLB run.
type MeshTowerReport struct {
	Output    string         `json:"output,omitempty"`
	Style     MeshTowerStyle `json:"style"`
	Height    float64        `json:"height"`
	Radius    float64        `json:"radius"`
	Roof      bool           `json:"roof"`
	Merlons   int            `json:"merlons"`
	Seed      int64          `json:"seed"`
	Vertices  int            `json:"vertices"`
	Triangles int            `json:"triangles"`
	Materials []string       `json:"materials"`
	MinY      float64        `json:"minY"`
	MaxY      float64        `json:"maxY"`
}

type mtwrPalette struct {
	wallHex    string
	roofHex    string
	accentHex  string
	emissHex   string
	wallRough  float32
	wallMetal  float32
	roofRough  float32
	roofMetal  float32
	accRough   float32
	accMetal   float32
	emissScale float32
}

type mtwrNormalizedOpts struct {
	style     MeshTowerStyle
	height    float64
	radius    float64
	roof      bool
	merlons   int
	seed      int64
	wallLin   [3]float32
	roofLin   [3]float32
	accentLin [3]float32
	emissLin  [3]float32
	palette   mtwrPalette
}

func mtwrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtwrStylePalette(style MeshTowerStyle) mtwrPalette {
	switch style {
	case MeshTowerWatchtower:
		return mtwrPalette{
			wallHex:    "#7A5536",
			roofHex:    "#4F3B2B",
			accentHex:  "#3D2E22",
			emissHex:   "#FFAA44",
			wallRough:  0.86,
			wallMetal:  0.0,
			roofRough:  0.88,
			roofMetal:  0.0,
			accRough:   0.72,
			accMetal:   0.2,
			emissScale: 1.0,
		}
	case MeshTowerWizard:
		return mtwrPalette{
			wallHex:    "#6C6878",
			roofHex:    "#2B345E",
			accentHex:  "#543E32",
			emissHex:   "#66CCFF",
			wallRough:  0.84,
			wallMetal:  0.0,
			roofRough:  0.76,
			roofMetal:  0.05,
			accRough:   0.82,
			accMetal:   0.05,
			emissScale: 1.5,
		}
	case MeshTowerLighthouse:
		return mtwrPalette{
			wallHex:    "#E6E2D8",
			roofHex:    "#B53228",
			accentHex:  "#2C323B",
			emissHex:   "#FFE48F",
			wallRough:  0.82,
			wallMetal:  0.0,
			roofRough:  0.65,
			roofMetal:  0.15,
			accRough:   0.45,
			accMetal:   0.75,
			emissScale: 2.0,
		}
	case MeshTowerScifi:
		return mtwrPalette{
			wallHex:    "#4A525C",
			roofHex:    "#2C323A",
			accentHex:  "#D97724",
			emissHex:   "#00E5FF",
			wallRough:  0.42,
			wallMetal:  0.75,
			roofRough:  0.38,
			roofMetal:  0.82,
			accRough:   0.48,
			accMetal:   0.35,
			emissScale: 1.8,
		}
	default: // castle
		return mtwrPalette{
			wallHex:    "#7A7770",
			roofHex:    "#8C3B2B",
			accentHex:  "#4A4640",
			emissHex:   "#FFCC77",
			wallRough:  0.88,
			wallMetal:  0.0,
			roofRough:  0.78,
			roofMetal:  0.0,
			accRough:   0.84,
			accMetal:   0.1,
			emissScale: 1.0,
		}
	}
}

func mtwrParseHexColor(label, raw, fallback string) ([3]float32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	hexStr := strings.TrimPrefix(s, "#")
	if len(hexStr) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh tower: %s %q must be #RRGGBB", label, raw)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh tower: invalid %s %q", label, raw)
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

func mtwrNormalizeOptions(opts MeshTowerOptions) (mtwrNormalizedOpts, error) {
	style := MeshTowerStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = MeshTowerCastle
	}
	switch style {
	case MeshTowerCastle, MeshTowerWatchtower, MeshTowerWizard, MeshTowerLighthouse, MeshTowerScifi:
	default:
		return mtwrNormalizedOpts{}, diag.Usagef("-style must be castle, watchtower, wizard, lighthouse, or scifi, got %q", opts.Style)
	}
	if !mtwrIsFinite(opts.Height) || opts.Height <= 0 {
		return mtwrNormalizedOpts{}, fmt.Errorf("gen mesh tower: height must be finite and > 0, got %v", opts.Height)
	}
	if !mtwrIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mtwrNormalizedOpts{}, fmt.Errorf("gen mesh tower: radius must be finite and > 0, got %v", opts.Radius)
	}
	merlons := opts.Merlons
	if merlons == 0 {
		merlons = mtwrDefaultMerlons
	}
	if merlons < mtwrMinMerlons || merlons > mtwrMaxMerlons {
		return mtwrNormalizedOpts{}, fmt.Errorf("gen mesh tower: merlons must be in [%d, %d], got %d", mtwrMinMerlons, mtwrMaxMerlons, merlons)
	}

	pal := mtwrStylePalette(style)
	wallLin, err := mtwrParseHexColor("wall-color", opts.WallColor, pal.wallHex)
	if err != nil {
		return mtwrNormalizedOpts{}, err
	}
	roofLin, err := mtwrParseHexColor("roof-color", opts.RoofColor, pal.roofHex)
	if err != nil {
		return mtwrNormalizedOpts{}, err
	}
	accentLin, err := mtwrParseHexColor("accent-color", opts.AccentColor, pal.accentHex)
	if err != nil {
		return mtwrNormalizedOpts{}, err
	}
	emissLin, err := mtwrParseHexColor("emissive-color", "", pal.emissHex)
	if err != nil {
		return mtwrNormalizedOpts{}, err
	}

	return mtwrNormalizedOpts{
		style:     style,
		height:    opts.Height,
		radius:    opts.Radius,
		roof:      opts.Roof,
		merlons:   merlons,
		seed:      opts.Seed,
		wallLin:   wallLin,
		roofLin:   roofLin,
		accentLin: accentLin,
		emissLin:  emissLin,
		palette:   pal,
	}, nil
}

// mtwrRNG is a deterministic splitmix64 PRNG.
type mtwrRNG struct {
	state uint64
}

func mtwrNewRNG(seed int64) *mtwrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mtwrRNG{state: s}
}

func (r *mtwrRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtwrRNG) Float01() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtwrRNG) Signed() float64 {
	return r.Float01()*2.0 - 1.0
}

type mtwrSlot int

const (
	mtwrSlotWall mtwrSlot = iota
	mtwrSlotRoof
	mtwrSlotAccent
	mtwrSlotEmissive
	mtwrSlotCount
)

type mtwrMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtwrBuilder struct {
	slots [mtwrSlotCount]mtwrMeshBuf
}

func mtwrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mtwrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mtwrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mtwrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtwrVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l <= mtwrEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func (b *mtwrBuilder) AddVert(slot mtwrSlot, p, n [3]float64, u, v float64) uint32 {
	buf := &b.slots[slot]
	idx := uint32(len(buf.positions))
	buf.positions = append(buf.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	buf.normals = append(buf.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mtwrBuilder) AddFlatTri(slot mtwrSlot, p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	n := mtwrVecNorm(mtwrVecCross(mtwrVecSub(p1, p0), mtwrVecSub(p2, p0)))
	i0 := b.AddVert(slot, p0, n, uv0[0], uv0[1])
	i1 := b.AddVert(slot, p1, n, uv1[0], uv1[1])
	i2 := b.AddVert(slot, p2, n, uv2[0], uv2[1])
	buf := &b.slots[slot]
	buf.indices = append(buf.indices, i0, i1, i2)
}

func (b *mtwrBuilder) AddFlatQuad(slot mtwrSlot, p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	n := mtwrVecNorm(mtwrVecCross(mtwrVecSub(p1, p0), mtwrVecSub(p2, p0)))
	i0 := b.AddVert(slot, p0, n, 0, 0)
	i1 := b.AddVert(slot, p1, n, uScale, 0)
	i2 := b.AddVert(slot, p2, n, uScale, vScale)
	i3 := b.AddVert(slot, p3, n, 0, vScale)
	buf := &b.slots[slot]
	buf.indices = append(buf.indices, i0, i1, i2, i0, i2, i3)
}

// addBox appends an oriented box centered at (cx, cy, cz) with full extents (sx, sy, sz) rotated by yaw around Y.
func (b *mtwrBuilder) AddBox(slot mtwrSlot, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*cyaw - lz*syaw,
			cy + ly,
			cz + lx*syaw + lz*cyaw,
		}
	}
	v000 := pt(-hx, -hy, -hz)
	v100 := pt(+hx, -hy, -hz)
	v110 := pt(+hx, +hy, -hz)
	v010 := pt(-hx, +hy, -hz)
	v001 := pt(-hx, -hy, +hz)
	v101 := pt(+hx, -hy, +hz)
	v111 := pt(+hx, +hy, +hz)
	v011 := pt(-hx, +hy, +hz)

	// +Z front
	b.AddFlatQuad(slot, v001, v101, v111, v011, 1, 1)
	// -Z back
	b.AddFlatQuad(slot, v100, v000, v010, v110, 1, 1)
	// +X right
	b.AddFlatQuad(slot, v101, v100, v110, v111, 1, 1)
	// -X left
	b.AddFlatQuad(slot, v000, v001, v011, v010, 1, 1)
	// +Y top
	b.AddFlatQuad(slot, v011, v111, v110, v010, 1, 1)
	// -Y bottom
	b.AddFlatQuad(slot, v000, v100, v101, v001, 1, 1)
}

// addBeam appends an oriented rectangular strut from point a to point b with cross-section w x d.
func (b *mtwrBuilder) AddBeam(slot mtwrSlot, a, bPt [3]float64, w, d float64) {
	dir := mtwrVecSub(bPt, a)
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length <= mtwrEps {
		return
	}
	fwd := mtwrVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	right := mtwrVecNorm(mtwrVecCross(fwd, up))
	orthoUp := mtwrVecNorm(mtwrVecCross(right, fwd))

	hw, hd := w*0.5, d*0.5
	corner := func(base [3]float64, sx, sy float64) [3]float64 {
		return mtwrVecAdd(base, mtwrVecAdd(mtwrVecScale(right, sx), mtwrVecScale(orthoUp, sy)))
	}
	a0 := corner(a, -hw, -hd)
	a1 := corner(a, +hw, -hd)
	a2 := corner(a, +hw, +hd)
	a3 := corner(a, -hw, +hd)
	b0 := corner(bPt, -hw, -hd)
	b1 := corner(bPt, +hw, -hd)
	b2 := corner(bPt, +hw, +hd)
	b3 := corner(bPt, -hw, +hd)

	// 4 long faces (CCW outward when fwd points from a to b)
	b.AddFlatQuad(slot, a0, a1, b1, b0, 1, 1)
	b.AddFlatQuad(slot, a1, a2, b2, b1, 1, 1)
	b.AddFlatQuad(slot, a2, a3, b3, b2, 1, 1)
	b.AddFlatQuad(slot, a3, a0, b0, b3, 1, 1)
	// End caps
	b.AddFlatQuad(slot, a3, a2, a1, a0, 1, 1)
	b.AddFlatQuad(slot, b0, b1, b2, b3, 1, 1)
}

// addFrustum appends a tapered cylinder/prism from y0 (radius r0) to y1 (radius r1).
func (b *mtwrBuilder) AddFrustum(slot mtwrSlot, cx, cz, y0, y1, r0, r1 float64, segs int, yawOffset float64, capBot, capTop bool) {
	if segs < 3 || y1 <= y0+mtwrEps {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	buf := &b.slots[slot]
	for i := 0; i < segs; i++ {
		t0 := yawOffset + 2.0*math.Pi*float64(i)/float64(segs)
		t1 := yawOffset + 2.0*math.Pi*float64(i+1)/float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		p0 := [3]float64{cx + r0*c0, y0, cz - r0*s0}
		p1 := [3]float64{cx + r0*c1, y0, cz - r0*s1}
		p2 := [3]float64{cx + r1*c1, y1, cz - r1*s1}
		p3 := [3]float64{cx + r1*c0, y1, cz - r1*s0}

		n0 := mtwrVecNorm([3]float64{c0 * nr, ny, -s0 * nr})
		n1 := mtwrVecNorm([3]float64{c1 * nr, ny, -s1 * nr})

		i0 := b.AddVert(slot, p0, n0, u0, 0)
		i1 := b.AddVert(slot, p1, n1, u1, 0)
		i2 := b.AddVert(slot, p2, n1, u1, 1)
		i3 := b.AddVert(slot, p3, n0, u0, 1)
		buf.indices = append(buf.indices, i0, i1, i2, i0, i2, i3)
	}

	if capTop && r1 > mtwrEps {
		center := [3]float64{cx, y1, cz}
		up := [3]float64{0, 1, 0}
		ci := b.AddVert(slot, center, up, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			t0 := yawOffset + 2.0*math.Pi*float64(i)/float64(segs)
			t1 := yawOffset + 2.0*math.Pi*float64(i+1)/float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			p0 := [3]float64{cx + r1*c0, y1, cz - r1*s0}
			p1 := [3]float64{cx + r1*c1, y1, cz - r1*s1}
			i0 := b.AddVert(slot, p0, up, 0.5+0.5*c0, 0.5-0.5*s0)
			i1 := b.AddVert(slot, p1, up, 0.5+0.5*c1, 0.5-0.5*s1)
			buf.indices = append(buf.indices, ci, i0, i1)
		}
	}

	if capBot && r0 > mtwrEps {
		center := [3]float64{cx, y0, cz}
		dn := [3]float64{0, -1, 0}
		ci := b.AddVert(slot, center, dn, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			t0 := yawOffset + 2.0*math.Pi*float64(i)/float64(segs)
			t1 := yawOffset + 2.0*math.Pi*float64(i+1)/float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			p0 := [3]float64{cx + r0*c0, y0, cz - r0*s0}
			p1 := [3]float64{cx + r0*c1, y0, cz - r0*s1}
			i0 := b.AddVert(slot, p0, dn, 0.5+0.5*c0, 0.5-0.5*s0)
			i1 := b.AddVert(slot, p1, dn, 0.5+0.5*c1, 0.5-0.5*s1)
			buf.indices = append(buf.indices, ci, i1, i0)
		}
	}
}

// addCone appends a cone from y0 (radius r0) to apex (cx, y1, cz).
func (b *mtwrBuilder) addCone(slot mtwrSlot, cx, cz, y0, y1, r0 float64, segs int, yawOffset float64, capBot bool) {
	if segs < 3 || y1 <= y0+mtwrEps || r0 <= mtwrEps {
		return
	}
	dy := y1 - y0
	slopeLen := math.Hypot(dy, r0)
	ny := r0 / slopeLen
	nr := dy / slopeLen
	apex := [3]float64{cx, y1, cz}
	buf := &b.slots[slot]

	for i := 0; i < segs; i++ {
		t0 := yawOffset + 2.0*math.Pi*float64(i)/float64(segs)
		t1 := yawOffset + 2.0*math.Pi*float64(i+1)/float64(segs)
		tm := 0.5 * (t0 + t1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)
		cm, sm := math.Cos(tm), math.Sin(tm)

		p0 := [3]float64{cx + r0*c0, y0, cz - r0*s0}
		p1 := [3]float64{cx + r0*c1, y0, cz - r0*s1}

		n0 := mtwrVecNorm([3]float64{c0 * nr, ny, -s0 * nr})
		n1 := mtwrVecNorm([3]float64{c1 * nr, ny, -s1 * nr})
		nm := mtwrVecNorm([3]float64{cm * nr, ny, -sm * nr})

		i0 := b.AddVert(slot, p0, n0, u0, 0)
		i1 := b.AddVert(slot, p1, n1, u1, 0)
		ia := b.AddVert(slot, apex, nm, 0.5*(u0+u1), 1)
		buf.indices = append(buf.indices, i0, i1, ia)
	}

	if capBot {
		center := [3]float64{cx, y0, cz}
		dn := [3]float64{0, -1, 0}
		ci := b.AddVert(slot, center, dn, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			t0 := yawOffset + 2.0*math.Pi*float64(i)/float64(segs)
			t1 := yawOffset + 2.0*math.Pi*float64(i+1)/float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			p0 := [3]float64{cx + r0*c0, y0, cz - r0*s0}
			p1 := [3]float64{cx + r0*c1, y0, cz - r0*s1}
			i0 := b.AddVert(slot, p0, dn, 0.5+0.5*c0, 0.5-0.5*s0)
			i1 := b.AddVert(slot, p1, dn, 0.5+0.5*c1, 0.5-0.5*s1)
			buf.indices = append(buf.indices, ci, i1, i0)
		}
	}
}

// addRing appends a closed hollow annular ring between rIn and rOut from y0 to y1.
func (b *mtwrBuilder) addRing(slot mtwrSlot, cx, cz, y0, y1, rIn, rOut float64, segs int, yawOffset float64) {
	if segs < 3 || y1 <= y0+mtwrEps || rOut <= rIn+mtwrEps {
		return
	}
	buf := &b.slots[slot]
	up := [3]float64{0, 1, 0}
	dn := [3]float64{0, -1, 0}

	for i := 0; i < segs; i++ {
		t0 := yawOffset + 2.0*math.Pi*float64(i)/float64(segs)
		t1 := yawOffset + 2.0*math.Pi*float64(i+1)/float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		o00 := [3]float64{cx + rOut*c0, y0, cz - rOut*s0}
		o10 := [3]float64{cx + rOut*c1, y0, cz - rOut*s1}
		o11 := [3]float64{cx + rOut*c1, y1, cz - rOut*s1}
		o01 := [3]float64{cx + rOut*c0, y1, cz - rOut*s0}

		i00 := [3]float64{cx + rIn*c0, y0, cz - rIn*s0}
		i10 := [3]float64{cx + rIn*c1, y0, cz - rIn*s1}
		i11 := [3]float64{cx + rIn*c1, y1, cz - rIn*s1}
		i01 := [3]float64{cx + rIn*c0, y1, cz - rIn*s0}

		no0 := [3]float64{c0, 0, -s0}
		no1 := [3]float64{c1, 0, -s1}
		ni0 := [3]float64{-c0, 0, s0}
		ni1 := [3]float64{-c1, 0, s1}

		// Outer wall
		a0 := b.AddVert(slot, o00, no0, u0, 0)
		a1 := b.AddVert(slot, o10, no1, u1, 0)
		a2 := b.AddVert(slot, o11, no1, u1, 1)
		a3 := b.AddVert(slot, o01, no0, u0, 1)
		buf.indices = append(buf.indices, a0, a1, a2, a0, a2, a3)

		// Inner wall (reversed winding)
		b0 := b.AddVert(slot, i10, ni1, u1, 0)
		b1 := b.AddVert(slot, i00, ni0, u0, 0)
		b2 := b.AddVert(slot, i01, ni0, u0, 1)
		b3 := b.AddVert(slot, i11, ni1, u1, 1)
		buf.indices = append(buf.indices, b0, b1, b2, b0, b2, b3)

		// Top face
		tA := b.AddVert(slot, i01, up, u0, 0)
		tB := b.AddVert(slot, o01, up, u0, 1)
		tC := b.AddVert(slot, o11, up, u1, 1)
		tD := b.AddVert(slot, i11, up, u1, 0)
		buf.indices = append(buf.indices, tA, tB, tC, tA, tC, tD)

		// Bottom face
		dA := b.AddVert(slot, o00, dn, u0, 1)
		dB := b.AddVert(slot, i00, dn, u0, 0)
		dC := b.AddVert(slot, i10, dn, u1, 0)
		dD := b.AddVert(slot, o10, dn, u1, 1)
		buf.indices = append(buf.indices, dA, dB, dC, dA, dC, dD)
	}
}

// addDome appends an ellipsoidal dome cap starting at y0 with base radius r and height h.
func (b *mtwrBuilder) AddDome(slot mtwrSlot, cx, cz, y0, r, h float64, segs, rings int) {
	if segs < 3 || rings < 2 || r <= mtwrEps || h <= mtwrEps {
		return
	}
	for ri := 0; ri < rings; ri++ {
		phi0 := (math.Pi * 0.5) * float64(ri) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(ri+1) / float64(rings)
		r0 := r * math.Cos(phi0)
		r1 := r * math.Cos(phi1)
		yy0 := y0 + h*math.Sin(phi0)
		yy1 := y0 + h*math.Sin(phi1)
		if ri == rings-1 {
			b.addCone(slot, cx, cz, yy0, yy1, r0, segs, 0, false)
		} else {
			b.AddFrustum(slot, cx, cz, yy0, yy1, r0, r1, segs, 0, ri == 0, false)
		}
	}
}

func mtwrBuildCastle(b *mtwrBuilder, cfg mtwrNormalizedOpts, rng *mtwrRNG) {
	H := cfg.height
	R := cfg.radius
	segs := 20

	parapetTop := H
	if cfg.roof {
		parapetTop = H * 0.68
	}

	plinthH := parapetTop * 0.18
	shaftTop := parapetTop * 0.78
	corbelTop := parapetTop * 0.86
	deckY := parapetTop * 0.88
	parapetWallTop := parapetTop * 0.93

	// 1. Battered flared plinth base + stepped water-table collar.
	b.AddFrustum(mtwrSlotWall, 0, 0, 0, plinthH*0.88, R*1.16, R*1.00, segs, 0, true, false)
	b.AddFrustum(mtwrSlotAccent, 0, 0, plinthH*0.88, plinthH, R*1.03, R*0.97, segs, 0, false, true)

	// 2. Main cylindrical stone shaft with subtle organic taper and stone string courses.
	shaftRBot := R * 0.96
	shaftRTop := R * 0.91
	b.AddFrustum(mtwrSlotWall, 0, 0, plinthH, shaftTop, shaftRBot, shaftRTop, segs, 0, false, true)

	// Horizontal string-course stone bands.
	for _, frac := range []float64{0.38, 0.66} {
		by := plinthH + (shaftTop-plinthH)*frac
		br := shaftRBot + (shaftRTop-shaftRBot)*frac
		b.AddFrustum(mtwrSlotAccent, 0, 0, by-H*0.008, by+H*0.008, br+R*0.03, br+R*0.03, segs, 0, true, true)
	}

	// Arrow-slit embrasures arranged in 2 staggered tiers.
	slitCount := 4
	if R >= 2.5 {
		slitCount = 6
	}
	for tier := 0; tier < 2; tier++ {
		ty := plinthH + (shaftTop-plinthH)*(0.26+float64(tier)*0.34)
		tr := shaftRBot + (shaftRTop-shaftRBot)*(0.26+float64(tier)*0.34)
		slitH := (shaftTop - plinthH) * 0.18
		slitW := R * 0.08
		angleShift := float64(tier) * math.Pi / float64(slitCount)
		for i := 0; i < slitCount; i++ {
			ang := angleShift + 2.0*math.Pi*float64(i)/float64(slitCount) + rng.Signed()*0.03
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Dark recessed slit core + outer stone surround frame.
			cx := (tr + R*0.015) * ca
			cz := -(tr + R*0.015) * sa
			yaw := ang + math.Pi*0.5
			b.AddBox(mtwrSlotAccent, cx, ty, cz, slitW, slitH, R*0.04, yaw)
			// Cross-slit horizontal bar.
			b.AddBox(mtwrSlotAccent, cx, ty+slitH*0.12, cz, slitW*2.2, slitW*0.65, R*0.045, yaw)
			// Stone sill and lintel.
			b.AddBox(mtwrSlotWall, (tr+R*0.03)*ca, ty-slitH*0.54, -(tr+R*0.03)*sa, slitW*2.4, slitW*0.65, R*0.08, yaw)
			b.AddBox(mtwrSlotWall, (tr+R*0.03)*ca, ty+slitH*0.54, -(tr+R*0.03)*sa, slitW*2.4, slitW*0.65, R*0.08, yaw)
		}
	}

	// 3. Cantilevered corbel ring + radial machicolation brackets.
	galleryR := R * 1.07
	b.AddFrustum(mtwrSlotWall, 0, 0, shaftTop, corbelTop, shaftRTop, galleryR, segs, 0, false, true)
	corbelCount := cfg.merlons * 2
	for i := 0; i < corbelCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(corbelCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		cr := (shaftRTop + galleryR) * 0.5
		b.AddBox(mtwrSlotAccent, cr*ca, (shaftTop+corbelTop)*0.5, -cr*sa, R*0.10, (corbelTop-shaftTop)*0.92, galleryR-shaftRTop+R*0.08, ang+math.Pi*0.5)
	}

	// 4. Battlement deck + hollow parapet wall + crenellated merlons.
	innerR := galleryR * 0.80
	b.AddFrustum(mtwrSlotAccent, 0, 0, corbelTop, deckY, innerR+R*0.02, innerR+R*0.02, segs, 0, false, true)
	b.addRing(mtwrSlotWall, 0, 0, corbelTop, parapetWallTop, innerR, galleryR, segs, 0)

	merlonH := parapetTop - parapetWallTop
	if merlonH < H*0.04 {
		merlonH = H * 0.04
	}
	merlonDepth := galleryR - innerR
	circumference := 2.0 * math.Pi * ((galleryR + innerR) * 0.5)
	merlonWidth := (circumference / float64(cfg.merlons)) * 0.56
	for i := 0; i < cfg.merlons; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(cfg.merlons)
		ca, sa := math.Cos(ang), math.Sin(ang)
		mr := (galleryR + innerR) * 0.5
		mh := merlonH * (1.0 + rng.Signed()*0.03)
		mw := merlonWidth * (1.0 + rng.Signed()*0.02)
		yaw := ang + math.Pi*0.5
		b.AddBox(mtwrSlotWall, mr*ca, parapetWallTop+mh*0.5, -mr*sa, mw, mh, merlonDepth, yaw)
		// Beveled coping stone cap on each merlon.
		capH := mh * 0.16
		b.AddBox(mtwrSlotAccent, mr*ca, parapetWallTop+mh+capH*0.45, -mr*sa, mw*1.08, capH, merlonDepth*1.12, yaw)
	}

	// 5. Optional conical tiled roof with stepped shingle rings and apex finial.
	if cfg.roof {
		roofBaseY := parapetWallTop - H*0.015
		roofBaseR := galleryR * 1.06
		roofTopY := H * 0.95
		b.addCone(mtwrSlotRoof, 0, 0, roofBaseY, roofTopY, roofBaseR, segs, 0, true)
		// Stepped tile course rings for silhouette richness.
		for _, frac := range []float64{0.25, 0.50, 0.72} {
			ry := roofBaseY + (roofTopY-roofBaseY)*frac
			rr := roofBaseR * (1.0 - frac) * 1.03
			b.AddFrustum(mtwrSlotAccent, 0, 0, ry-H*0.006, ry+H*0.006, rr, rr*0.97, segs, 0, false, false)
		}
		// Iron finial rod & orb reaching exact H.
		b.AddFrustum(mtwrSlotAccent, 0, 0, roofTopY-H*0.01, H, R*0.03, R*0.01, 8, 0, false, true)
		b.AddDome(mtwrSlotAccent, 0, 0, roofTopY+H*0.005, R*0.06, R*0.06, 10, 4)
	}
}

func mtwrBuildWatchtower(b *mtwrBuilder, cfg mtwrNormalizedOpts, rng *mtwrRNG) {
	H := cfg.height
	R := cfg.radius

	deckY := H * 0.62
	if !cfg.roof {
		deckY = H * 0.82
	}
	railTopY := deckY + H*0.14
	if !cfg.roof {
		railTopY = H
	}
	roofBaseY := H * 0.80

	footSpan := R * 0.82
	topSpan := R * 0.68
	postThick := R * 0.12
	if postThick < 0.08 {
		postThick = 0.08
	}

	corners := [4][2]float64{{-1, -1}, {+1, -1}, {+1, +1}, {-1, +1}}

	// 1. Stone/timber footing pads & 4 splayed corner log posts.
	for _, c := range corners {
		bx := c[0] * footSpan
		bz := c[1] * footSpan
		tx := c[0] * topSpan
		tz := c[1] * topSpan
		// Footing pad grounded at Y=0.
		b.AddBox(mtwrSlotAccent, bx, H*0.025, bz, postThick*2.1, H*0.05, postThick*2.1, 0)
		// Main lower leg from footing to deck.
		b.AddBeam(mtwrSlotWall, [3]float64{bx, H * 0.04, bz}, [3]float64{tx, deckY, tz}, postThick, postThick)
		// Upper vertical post above deck to railing or roof eaves.
		upperTop := railTopY
		if cfg.roof {
			upperTop = roofBaseY + H*0.01
		}
		b.AddBeam(mtwrSlotWall, [3]float64{tx, deckY, tz}, [3]float64{tx, upperTop, tz}, postThick*0.88, postThick*0.88)
	}

	// 2. Two bays of horizontal girts and cross-braced diagonal X-struts on all 4 faces.
	bays := 2
	for bay := 0; bay < bays; bay++ {
		f0 := float64(bay) / float64(bays)
		f1 := float64(bay+1) / float64(bays)
		y0 := H*0.06 + (deckY-H*0.10)*f0
		y1 := H*0.06 + (deckY-H*0.10)*f1
		s0 := footSpan + (topSpan-footSpan)*f0
		s1 := footSpan + (topSpan-footSpan)*f1

		for side := 0; side < 4; side++ {
			cA := corners[side]
			cB := corners[(side+1)%4]
			pA0 := [3]float64{cA[0] * s0, y0, cA[1] * s0}
			pB0 := [3]float64{cB[0] * s0, y0, cB[1] * s0}
			pA1 := [3]float64{cA[0] * s1, y1, cA[1] * s1}
			pB1 := [3]float64{cB[0] * s1, y1, cB[1] * s1}

			// Horizontal girt at top of bay.
			b.AddBeam(mtwrSlotWall, pA1, pB1, postThick*0.65, postThick*0.65)
			// Diagonal X-bracing.
			braceT := postThick * 0.52
			b.AddBeam(mtwrSlotAccent, pA0, pB1, braceT, braceT)
			b.AddBeam(mtwrSlotAccent, pB0, pA1, braceT, braceT)
		}
	}

	// 3. Elevated wooden deck platform (rim joists + individual planks).
	deckSpan := R * 0.95
	deckThick := H * 0.032
	b.AddBox(mtwrSlotAccent, 0, deckY-deckThick*0.75, 0, deckSpan*1.85, deckThick*0.7, deckSpan*1.85, 0)
	plankCount := 8
	plankW := (deckSpan * 2.0) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -deckSpan + (float64(i)+0.5)*plankW
		jitter := rng.Signed() * 0.008 * R
		b.AddBox(mtwrSlotWall, px, deckY, jitter, plankW*0.92, deckThick*0.55, deckSpan*2.02, 0)
	}

	// 4. Waist-high guard rails around 3 sides + split front rail leaving ladder entry on +Z.
	railSpan := deckSpan * 0.92
	railMidY := deckY + (railTopY-deckY)*0.52
	railThick := postThick * 0.58
	for side := 0; side < 4; side++ {
		cA := corners[side]
		cB := corners[(side+1)%4]
		aX, aZ := cA[0]*railSpan, cA[1]*railSpan
		bX, bZ := cB[0]*railSpan, cB[1]*railSpan
		if side == 2 {
			// +Z front face: leave center opening for ladder.
			gap := railSpan * 0.34
			b.AddBeam(mtwrSlotWall, [3]float64{aX, railTopY, aZ}, [3]float64{gap, railTopY, aZ}, railThick, railThick)
			b.AddBeam(mtwrSlotWall, [3]float64{-gap, railTopY, aZ}, [3]float64{bX, railTopY, bZ}, railThick, railThick)
			b.AddBeam(mtwrSlotAccent, [3]float64{aX, railMidY, aZ}, [3]float64{gap, railMidY, aZ}, railThick*0.75, railThick*0.75)
			b.AddBeam(mtwrSlotAccent, [3]float64{-gap, railMidY, aZ}, [3]float64{bX, railMidY, bZ}, railThick*0.75, railThick*0.75)
			continue
		}
		b.AddBeam(mtwrSlotWall, [3]float64{aX, railTopY, aZ}, [3]float64{bX, railTopY, bZ}, railThick, railThick)
		b.AddBeam(mtwrSlotAccent, [3]float64{aX, railMidY, aZ}, [3]float64{bX, railMidY, bZ}, railThick*0.75, railThick*0.75)
		// Mid baluster post.
		mx, mz := 0.5*(aX+bX), 0.5*(aZ+bZ)
		b.AddBeam(mtwrSlotWall, [3]float64{mx, deckY, mz}, [3]float64{mx, railTopY, mz}, railThick*0.75, railThick*0.75)
	}

	// 5. Climbing ladder leaning on +Z face from Y=0 to deckY.
	ladderW := R * 0.32
	ladZBot := footSpan + R*0.36
	ladZTop := deckSpan + R*0.04
	railL0 := [3]float64{-ladderW * 0.5, 0, ladZBot}
	railL1 := [3]float64{-ladderW * 0.5, deckY + deckThick*0.5, ladZTop}
	railR0 := [3]float64{+ladderW * 0.5, 0, ladZBot}
	railR1 := [3]float64{+ladderW * 0.5, deckY + deckThick*0.5, ladZTop}
	b.AddBeam(mtwrSlotAccent, railL0, railL1, postThick*0.42, postThick*0.42)
	b.AddBeam(mtwrSlotAccent, railR0, railR1, postThick*0.42, postThick*0.42)

	rungs := int(math.Max(6, math.Round(deckY/0.42)))
	for i := 1; i < rungs; i++ {
		t := float64(i) / float64(rungs)
		ry := t * deckY
		rz := ladZBot + (ladZTop-ladZBot)*t
		b.AddBeam(mtwrSlotWall, [3]float64{-ladderW * 0.5, ry, rz}, [3]float64{+ladderW * 0.5, ry, rz}, postThick*0.32, postThick*0.32)
	}

	// 6. Optional pitched shingle roof (4-sided pyramid with overhanging eaves, corner rafters, and ridge cap).
	if cfg.roof {
		eaveR := deckSpan * 1.56 // diagonal radius for 4-sided rotated square pyramid
		midY := roofBaseY + (H-roofBaseY)*0.48
		b.AddFrustum(mtwrSlotRoof, 0, 0, roofBaseY, midY, eaveR, eaveR*0.56, 4, math.Pi*0.25, true, false)
		b.addCone(mtwrSlotRoof, 0, 0, midY, H, eaveR*0.58, 4, math.Pi*0.25, false)
		// Fascia eave trim frame.
		b.AddFrustum(mtwrSlotAccent, 0, 0, roofBaseY-H*0.012, roofBaseY+H*0.008, eaveR*1.01, eaveR*0.98, 4, math.Pi*0.25, true, false)
		// 4 corner hip rafters and apex cap.
		for _, c := range corners {
			ex := c[0] * deckSpan * 1.08
			ez := c[1] * deckSpan * 1.08
			b.AddBeam(mtwrSlotAccent, [3]float64{ex, roofBaseY, ez}, [3]float64{0, H, 0}, postThick*0.45, postThick*0.45)
		}
		b.AddBox(mtwrSlotAccent, 0, H-H*0.01, 0, postThick*1.2, H*0.025, postThick*1.2, 0)
	}
}

func mtwrBuildWizard(b *mtwrBuilder, cfg mtwrNormalizedOpts, rng *mtwrRNG) {
	H := cfg.height
	R := cfg.radius
	segs := 10

	baseTop := H * 0.12
	shaftTop := H * 0.50
	obsBot := H * 0.54
	obsTop := H * 0.70
	if !cfg.roof {
		obsTop = H * 0.94
		obsBot = H * 0.68
		shaftTop = H * 0.62
	}

	// 1. Stepped stone base plinth.
	b.AddFrustum(mtwrSlotWall, 0, 0, 0, baseTop*0.65, R*1.10, R*0.92, segs, 0, true, false)
	b.AddFrustum(mtwrSlotAccent, 0, 0, baseTop*0.65, baseTop, R*0.95, R*0.84, segs, 0, false, true)

	// 2. Slender tapered stone shaft in 3 slightly organic segments with corner buttresses.
	shaftSegs := 3
	for s := 0; s < shaftSegs; s++ {
		f0 := float64(s) / float64(shaftSegs)
		f1 := float64(s+1) / float64(shaftSegs)
		y0 := baseTop + (shaftTop-baseTop)*f0
		y1 := baseTop + (shaftTop-baseTop)*f1
		r0 := R * (0.84 - 0.16*f0)
		r1 := R * (0.84 - 0.16*f1)
		b.AddFrustum(mtwrSlotWall, 0, 0, y0, y1, r0, r1, segs, 0, false, s == shaftSegs-1)
	}

	// 5 narrow vertical stone buttress ribs along lower shaft.
	for i := 0; i < 5; i++ {
		ang := 2.0 * math.Pi * float64(i) / 5.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		b.AddBeam(mtwrSlotAccent,
			[3]float64{R * 0.88 * ca, baseTop * 0.5, -R * 0.88 * sa},
			[3]float64{R * 0.68 * ca, shaftTop, -R * 0.68 * sa},
			R*0.10, R*0.12)
	}

	// 3. Cantilevered overhanging timbered observatory chamber.
	obsR := R * 1.04
	b.AddFrustum(mtwrSlotAccent, 0, 0, shaftTop, obsBot, R*0.68, obsR*0.96, 8, math.Pi/8.0, false, true)
	// Angled timber corbel braces under the overhang.
	for i := 0; i < 8; i++ {
		ang := math.Pi/8.0 + 2.0*math.Pi*float64(i)/8.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		b.AddBeam(mtwrSlotAccent,
			[3]float64{R * 0.66 * ca, shaftTop - H*0.04, -R * 0.66 * sa},
			[3]float64{obsR * 0.94 * ca, obsBot, -obsR * 0.94 * sa},
			R*0.09, R*0.11)
	}

	// Octagonal observatory chamber walls.
	b.AddFrustum(mtwrSlotWall, 0, 0, obsBot, obsTop, obsR*0.96, obsR, 8, math.Pi/8.0, false, true)
	// Timber cornice rings top & bottom of observatory.
	b.AddFrustum(mtwrSlotAccent, 0, 0, obsBot, obsBot+H*0.018, obsR*1.02, obsR*1.02, 8, math.Pi/8.0, true, true)
	b.AddFrustum(mtwrSlotAccent, 0, 0, obsTop-H*0.018, obsTop, obsR*1.04, obsR*1.04, 8, math.Pi/8.0, true, true)

	// Half-timber vertical corner posts + glowing arcane window slits on alternating faces.
	obsMidY := 0.5 * (obsBot + obsTop)
	obsH := obsTop - obsBot
	for i := 0; i < 8; i++ {
		angCorner := math.Pi/8.0 + 2.0*math.Pi*float64(i)/8.0
		cc, sc := math.Cos(angCorner), math.Sin(angCorner)
		b.AddBeam(mtwrSlotAccent,
			[3]float64{obsR * 0.98 * cc, obsBot, -obsR * 0.98 * sc},
			[3]float64{obsR * 1.01 * cc, obsTop, -obsR * 1.01 * sc},
			R*0.07, R*0.07)

		// Glowing window slit centered on face.
		angFace := 2.0 * math.Pi * float64(i) / 8.0
		cf, sf := math.Cos(angFace), math.Sin(angFace)
		faceDist := obsR * math.Cos(math.Pi/8.0) * 0.99
		yaw := angFace + math.Pi*0.5
		winW := R * 0.16
		winH := obsH * 0.56
		b.AddBox(mtwrSlotEmissive, (faceDist+R*0.02)*cf, obsMidY, -(faceDist+R*0.02)*sf, winW, winH, R*0.03, yaw)
		// Window frame surround.
		b.AddBox(mtwrSlotAccent, (faceDist+R*0.035)*cf, obsMidY-winH*0.52, -(faceDist+R*0.035)*sf, winW*1.45, R*0.05, R*0.06, yaw)
		b.AddBox(mtwrSlotAccent, (faceDist+R*0.035)*cf, obsMidY+winH*0.52, -(faceDist+R*0.035)*sf, winW*1.45, R*0.05, R*0.06, yaw)
	}

	// 4. Steeply pitched conical witch-hat spire roof (or open observatory parapet).
	if cfg.roof {
		leanX := rng.Signed() * R * 0.12
		leanZ := rng.Signed() * R * 0.12
		spireRings := 4
		prevY := obsTop - H*0.01
		prevR := obsR * 1.18
		prevX, prevZ := 0.0, 0.0
		for ri := 1; ri <= spireRings; ri++ {
			t := float64(ri) / float64(spireRings)
			curY := obsTop + (H*0.96-obsTop)*t
			curR := prevR * 0.58
			if ri == spireRings {
				curR = 0
			} else {
				// Concave witch-hat profile.
				curR = obsR * 1.18 * math.Pow(1.0-t, 1.35)
			}
			curX := leanX * t * t
			curZ := leanZ * t * t
			if ri == spireRings {
				b.addCone(mtwrSlotRoof, curX, curZ, prevY, H*0.96, prevR, 12, 0, false)
			} else {
				// Use frustum centered at midpoint for slight organic crook.
				midX := 0.5 * (prevX + curX)
				midZ := 0.5 * (prevZ + curZ)
				b.AddFrustum(mtwrSlotRoof, midX, midZ, prevY, curY, prevR, curR, 12, 0, ri == 1, false)
			}
			prevY, prevR, prevX, prevZ = curY, curR, curX, curZ
		}
		// Arcane finial spire + glowing orb at apex.
		b.AddFrustum(mtwrSlotAccent, leanX, leanZ, H*0.94, H, R*0.025, R*0.008, 8, 0, false, true)
		b.AddDome(mtwrSlotEmissive, leanX, leanZ, H*0.965, R*0.055, R*0.055, 8, 3)
	} else {
		// Open observatory parapet ring reaching H.
		b.addRing(mtwrSlotWall, 0, 0, obsTop, H, obsR*0.84, obsR*1.02, 8, math.Pi/8.0)
	}
}

func mtwrBuildLighthouse(b *mtwrBuilder, cfg mtwrNormalizedOpts, rng *mtwrRNG) {
	H := cfg.height
	R := cfg.radius
	segs := 20

	plinthTop := H * 0.10
	shaftTop := H * 0.72
	galleryTop := H * 0.76
	lanternTop := H * 0.90
	if !cfg.roof {
		shaftTop = H * 0.78
		galleryTop = H * 0.82
		lanternTop = H
	}

	// 1. Coastal stone foundation plinth.
	b.AddFrustum(mtwrSlotAccent, 0, 0, 0, plinthTop*0.60, R*1.12, R*1.04, segs, 0, true, false)
	b.AddFrustum(mtwrSlotWall, 0, 0, plinthTop*0.60, plinthTop, R*1.04, R*0.96, segs, 0, false, true)

	// 2. Tapered striped coastal lighthouse shaft (alternating wall & roof daymark bands).
	bands := 5
	rBot := R * 0.95
	rTop := R * 0.62
	for bi := 0; bi < bands; bi++ {
		f0 := float64(bi) / float64(bands)
		f1 := float64(bi+1) / float64(bands)
		y0 := plinthTop + (shaftTop-plinthTop)*f0
		y1 := plinthTop + (shaftTop-plinthTop)*f1
		br0 := rBot + (rTop-rBot)*f0
		br1 := rBot + (rTop-rBot)*f1
		slot := mtwrSlotWall
		if bi%2 == 1 {
			slot = mtwrSlotRoof
		}
		b.AddFrustum(slot, 0, 0, y0, y1, br0, br1, segs, 0, false, bi == bands-1)
	}

	// Small stairwell porthole windows spiraling up the shaft.
	for wi := 0; wi < 3; wi++ {
		frac := 0.22 + float64(wi)*0.26
		wy := plinthTop + (shaftTop-plinthTop)*frac
		wr := rBot + (rTop-rBot)*frac
		ang := float64(wi)*1.25 + rng.Signed()*0.1
		ca, sa := math.Cos(ang), math.Sin(ang)
		yaw := ang + math.Pi*0.5
		b.AddBox(mtwrSlotAccent, (wr+R*0.02)*ca, wy, -(wr+R*0.02)*sa, R*0.14, H*0.036, R*0.05, yaw)
	}

	// 3. Flared cornice, gallery walkway deck & wrought-iron perimeter railing.
	galleryR := R * 0.88
	b.AddFrustum(mtwrSlotWall, 0, 0, shaftTop, galleryTop, rTop, galleryR, segs, 0, false, true)

	railH := (lanternTop - galleryTop) * 0.45
	railY := galleryTop + railH
	b.addRing(mtwrSlotAccent, 0, 0, railY-H*0.008, railY+H*0.008, galleryR*0.92, galleryR*0.98, segs, 0)
	b.addRing(mtwrSlotAccent, 0, 0, galleryTop+railH*0.5-H*0.006, galleryTop+railH*0.5+H*0.006, galleryR*0.93, galleryR*0.97, segs, 0)
	postCount := 12
	for i := 0; i < postCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(postCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pr := galleryR * 0.95
		b.AddBeam(mtwrSlotAccent,
			[3]float64{pr * ca, galleryTop, -pr * sa},
			[3]float64{pr * ca, railY, -pr * sa},
			R*0.028, R*0.028)
	}

	// 4. Lantern room: dark metallic parapet base, glowing emissive beacon core, vertical mullions.
	lanternR := R * 0.56
	lanternParapetTop := galleryTop + (lanternTop-galleryTop)*0.26
	b.AddFrustum(mtwrSlotRoof, 0, 0, galleryTop, lanternParapetTop, lanternR*1.04, lanternR*1.02, 12, 0, false, true)

	// Glowing Fresnel beacon core inside the lantern room.
	b.AddFrustum(mtwrSlotEmissive, 0, 0, lanternParapetTop, lanternTop-H*0.01, lanternR*0.72, lanternR*0.72, 12, 0, false, true)

	// Lantern glazing cage mullions & top sash ring.
	b.addRing(mtwrSlotAccent, 0, 0, lanternTop-H*0.015, lanternTop, lanternR*0.86, lanternR*1.04, 12, 0)
	for i := 0; i < 8; i++ {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		mr := lanternR * 0.96
		b.AddBeam(mtwrSlotAccent,
			[3]float64{mr * ca, lanternParapetTop, -mr * sa},
			[3]float64{mr * ca, lanternTop, -mr * sa},
			R*0.025, R*0.025)
	}

	// 5. Optional domed cupola cap + ventilator ball & lightning rod reaching H.
	if cfg.roof {
		domeH := (H - lanternTop) * 0.65
		b.AddDome(mtwrSlotRoof, 0, 0, lanternTop, lanternR*1.06, domeH, 16, 6)
		domeTop := lanternTop + domeH
		// Lightning rod spire to exact H.
		b.AddFrustum(mtwrSlotAccent, 0, 0, domeTop-H*0.005, H, R*0.022, R*0.008, 8, 0, false, true)
	}
}

func mtwrBuildScifi(b *mtwrBuilder, cfg mtwrNormalizedOpts, rng *mtwrRNG) {
	H := cfg.height
	R := cfg.radius

	podBot := H * 0.58
	podMidBot := H * 0.66
	podMidTop := H * 0.80
	podTop := H * 0.86
	if !cfg.roof {
		podBot = H * 0.64
		podMidBot = H * 0.72
		podMidTop = H * 0.90
		podTop = H
	}

	// 1. Central armored elevator/conduit core shaft + ribbed collar rings.
	coreR := R * 0.36
	b.AddFrustum(mtwrSlotRoof, 0, 0, 0, podBot+H*0.04, coreR*1.08, coreR*0.95, 6, 0, true, true)
	for _, frac := range []float64{0.25, 0.55, 0.82} {
		ry := podBot * frac
		b.AddFrustum(mtwrSlotAccent, 0, 0, ry-H*0.012, ry+H*0.012, coreR*1.12, coreR*1.12, 6, 0, true, true)
	}

	// 2. Four splayed heavy armored steel struts with grounded footpads and cross-braces.
	strutFootR := R * 1.04
	strutTopR := R * 0.68
	strutT := R * 0.14
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		fx, fz := strutFootR*ca, -strutFootR*sa
		tx, tz := strutTopR*ca, -strutTopR*sa

		// Grounded armored footpad at Y=0.
		b.AddBox(mtwrSlotRoof, fx, H*0.025, fz, strutT*2.2, H*0.05, strutT*2.2, ang)
		b.AddBox(mtwrSlotAccent, fx, H*0.055, fz, strutT*1.6, H*0.018, strutT*1.6, ang)
		// Main angled structural strut.
		b.AddBeam(mtwrSlotWall, [3]float64{fx, H * 0.04, fz}, [3]float64{tx, podBot + H*0.02, tz}, strutT, strutT*0.85)
		// Tie strut into central core at mid height.
		mx, mz := (fx+tx)*0.5, (fz+tz)*0.5
		b.AddBeam(mtwrSlotRoof, [3]float64{mx, podBot * 0.52, mz}, [3]float64{coreR * 0.9 * ca, podBot * 0.52, -coreR * 0.9 * sa}, strutT*0.55, strutT*0.55)
	}

	// 3. Hexagonal armored observation pod.
	podR := R * 1.06
	// Lower beveled hull underbelly.
	b.AddFrustum(mtwrSlotRoof, 0, 0, podBot, podMidBot, R*0.72, podR, 6, 0, true, false)
	// Main armored pod body.
	b.AddFrustum(mtwrSlotWall, 0, 0, podMidBot, podMidTop, podR, podR*0.98, 6, 0, false, false)
	// Upper beveled cornice collar.
	b.AddFrustum(mtwrSlotWall, 0, 0, podMidTop, podTop, podR*0.98, podR*0.82, 6, 0, false, true)

	// Continuous glowing emissive visor strip around the hexagonal observation band.
	visorBot := podMidBot + (podMidTop-podMidBot)*0.34
	visorTop := podMidBot + (podMidTop-podMidBot)*0.66
	b.AddFrustum(mtwrSlotEmissive, 0, 0, visorBot, visorTop, podR*1.015, podR*1.01, 6, 0, false, false)

	// Angled armored shutters / eyebrow hoods and corner armor ribs on each of the 6 hex faces.
	for i := 0; i < 6; i++ {
		// Corner vertical armor rib.
		angC := float64(i) * math.Pi / 3.0
		cc, sc := math.Cos(angC), math.Sin(angC)
		b.AddBeam(mtwrSlotAccent,
			[3]float64{podR * 1.02 * cc, podMidBot, -podR * 1.02 * sc},
			[3]float64{podR * 1.00 * cc, podMidTop, -podR * 1.00 * sc},
			R*0.075, R*0.075)

		// Angled armored shutter hood above each visor face.
		angF := (float64(i) + 0.5) * math.Pi / 3.0
		cf, sf := math.Cos(angF), math.Sin(angF)
		faceR := podR * math.Cos(math.Pi/6.0)
		yaw := angF + math.Pi*0.5
		shutterW := podR * 0.78
		b.AddBox(mtwrSlotRoof, (faceR+R*0.08)*cf, visorTop+H*0.015, -(faceR+R*0.08)*sf, shutterW, H*0.028, R*0.18, yaw)
		// Lower armored sill bumper.
		b.AddBox(mtwrSlotRoof, (faceR+R*0.05)*cf, visorBot-H*0.014, -(faceR+R*0.05)*sf, shutterW*0.92, H*0.022, R*0.12, yaw)
	}

	// 4. Optional tactical roof dome & comms/sensor antenna array reaching H.
	if cfg.roof {
		capTop := podTop + (H-podTop)*0.36
		b.AddFrustum(mtwrSlotRoof, 0, 0, podTop, capTop, podR*0.72, podR*0.54, 6, 0, false, true)
		// Primary tall comms mast reaching exact H.
		mastX := rng.Signed() * R * 0.14
		mastZ := rng.Signed() * R * 0.14
		b.AddFrustum(mtwrSlotAccent, mastX, mastZ, capTop-H*0.01, H, R*0.032, R*0.012, 8, 0, false, true)
		// Secondary shorter sensor mast + glowing beacon tip.
		secX := -mastX - R*0.18
		secZ := -mastZ + R*0.12
		secTop := capTop + (H-capTop)*0.65
		b.AddFrustum(mtwrSlotWall, secX, secZ, capTop-H*0.01, secTop, R*0.026, R*0.014, 8, 0, false, true)
		b.AddDome(mtwrSlotEmissive, secX, secZ, secTop, R*0.04, R*0.04, 8, 3)
	}
}

// BuildMeshTower generates a procedural multi-material tower scene grounded at Y = 0.
func BuildMeshTower(opts MeshTowerOptions) (*scenemodel.Built, MeshTowerReport, error) {
	cfg, err := mtwrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTowerReport{}, err
	}

	b := &mtwrBuilder{}
	rng := mtwrNewRNG(cfg.seed)

	switch cfg.style {
	case MeshTowerCastle:
		mtwrBuildCastle(b, cfg, rng)
	case MeshTowerWatchtower:
		mtwrBuildWatchtower(b, cfg, rng)
	case MeshTowerWizard:
		mtwrBuildWizard(b, cfg, rng)
	case MeshTowerLighthouse:
		mtwrBuildLighthouse(b, cfg, rng)
	case MeshTowerScifi:
		mtwrBuildScifi(b, cfg, rng)
	}

	// Ground strictly at Y = 0 and compute final vertical bounds.
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for s := range b.slots {
		for _, p := range b.slots[s].positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, MeshTowerReport{}, fmt.Errorf("gen mesh tower: style %q produced no geometry", cfg.style)
	}
	if minY != 0 {
		shift := float32(-minY)
		for s := range b.slots {
			for i := range b.slots[s].positions {
				b.slots[s].positions[i].Y += shift
			}
		}
		maxY -= minY
		minY = 0
	}

	slotSpecs := [mtwrSlotCount]struct {
		name      string
		baseColor math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}{
		mtwrSlotWall: {
			name:      "tower_wall",
			baseColor: math3d.Vec4{X: cfg.wallLin[0], Y: cfg.wallLin[1], Z: cfg.wallLin[2], W: 1},
			roughness: cfg.palette.wallRough,
			metallic:  cfg.palette.wallMetal,
		},
		mtwrSlotRoof: {
			name:      "tower_roof",
			baseColor: math3d.Vec4{X: cfg.roofLin[0], Y: cfg.roofLin[1], Z: cfg.roofLin[2], W: 1},
			roughness: cfg.palette.roofRough,
			metallic:  cfg.palette.roofMetal,
		},
		mtwrSlotAccent: {
			name:      "tower_accent",
			baseColor: math3d.Vec4{X: cfg.accentLin[0], Y: cfg.accentLin[1], Z: cfg.accentLin[2], W: 1},
			roughness: cfg.palette.accRough,
			metallic:  cfg.palette.accMetal,
		},
		mtwrSlotEmissive: {
			name:      "tower_emissive",
			baseColor: math3d.Vec4{X: cfg.emissLin[0], Y: cfg.emissLin[1], Z: cfg.emissLin[2], W: 1},
			roughness: 0.25,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: cfg.emissLin[0] * cfg.palette.emissScale,
				Y: cfg.emissLin[1] * cfg.palette.emissScale,
				Z: cfg.emissLin[2] * cfg.palette.emissScale,
			},
		},
	}

	var (
		parts      []scenemodel.Part
		matNames   = make(map[uint32]string)
		usedMats   []string
		totalVerts int
		totalTris  int
		nextID     uint32 = 1
	)

	for s := mtwrSlot(0); s < mtwrSlotCount; s++ {
		buf := b.slots[s]
		if len(buf.indices) == 0 {
			continue
		}
		spec := slotSpecs[s]
		mat := scenemodel.Material{
			Name:      spec.name,
			BaseColor: spec.baseColor,
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
			Emissive:  spec.emissive,
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: buf.positions,
			Normals:   buf.normals,
			UVs:       buf.uvs,
			Indices:   authorwinding.FaceOutward(buf.positions, buf.normals, buf.indices),
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			Material:   mat,
			MaterialID: nextID,
		})
		matNames[nextID] = spec.name
		usedMats = append(usedMats, spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_tower_" + string(cfg.style)
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshTowerReport{}, err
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

	report := MeshTowerReport{
		Style:     cfg.style,
		Height:    cfg.height,
		Radius:    cfg.radius,
		Roof:      cfg.roof,
		Merlons:   cfg.merlons,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: usedMats,
		MinY:      minY,
		MaxY:      maxY,
	}
	return built, report, nil
}

// WriteMeshTowerGLB generates a procedural tower and writes it as a binary glTF (.glb) file.
func WriteMeshTowerGLB(outPath string, opts MeshTowerOptions) (MeshTowerReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshTowerReport{}, fmt.Errorf("gen mesh tower: output path is empty")
	}
	built, report, err := BuildMeshTower(opts)
	if err != nil {
		return MeshTowerReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTowerReport{}, fmt.Errorf("gen mesh tower: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTowerReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshTowerReport{}, err
	}
	report.Output = outPath
	return report, nil
}
