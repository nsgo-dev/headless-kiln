package authormeshbathtub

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

// MeshBarnStyle selects the rural farmstead building archetype to generate.
type MeshBarnStyle string

const (
	MeshBarnGambrel MeshBarnStyle = "gambrel"
	MeshBarnSilo    MeshBarnStyle = "silo"
	MeshBarnStable  MeshBarnStyle = "stable"
	MeshBarnShed    MeshBarnStyle = "shed"
	MeshBarnGranary MeshBarnStyle = "granary"
)

const (
	mbrnDefaultSeed = int64(1)
	mbrnEps         = 1e-9
)

// MeshBarnOptions configures BuildMeshBarn and WriteMeshBarnGLB.
type MeshBarnOptions struct {
	// Style selects the building archetype: gambrel, silo, stable, shed, or granary.
	Style MeshBarnStyle
	// Width is the footprint width along X in metres (0 uses style default).
	Width float64
	// Depth is the footprint depth along Z in metres (0 uses style default).
	Depth float64
	// Height is the target ridge/overall height in metres (0 uses style default).
	Height float64
	// Silo attaches a side cylindrical grain silo next to a gambrel barn when true.
	Silo bool
	// WallColor overrides the primary wall sRGB #RRGGBB colour when non-empty.
	WallColor string
	// RoofColor overrides the roof sRGB #RRGGBB colour when non-empty.
	RoofColor string
	// TrimColor overrides the trim/timber sRGB #RRGGBB colour when non-empty.
	TrimColor string
	// Seed drives deterministic subtle architectural variation (default 1).
	Seed int64
}

// DefaultMeshBarnOptions returns the default procedural barn generator options.
func DefaultMeshBarnOptions() MeshBarnOptions {
	return MeshBarnOptions{
		Style: MeshBarnGambrel,
		Seed:  mbrnDefaultSeed,
	}
}

// MeshBarnReport summarizes a BuildMeshBarn or WriteMeshBarnGLB run.
type MeshBarnReport struct {
	Output    string        `json:"output,omitempty"`
	Style     MeshBarnStyle `json:"style"`
	Width     float64       `json:"width"`
	Depth     float64       `json:"depth"`
	Height    float64       `json:"height"`
	Silo      bool          `json:"silo"`
	Seed      int64         `json:"seed"`
	Vertices  int           `json:"vertices"`
	Triangles int           `json:"triangles"`
	Materials []string      `json:"materials"`
	MinY      float64       `json:"minY"`
	MaxY      float64       `json:"maxY"`
}

type mbrnPalette struct {
	wallHex   string
	roofHex   string
	trimHex   string
	accHex    string
	wallRough float32
	wallMetal float32
	roofRough float32
	roofMetal float32
	trimRough float32
	trimMetal float32
	accRough  float32
	accMetal  float32
}

type mbrnNormalizedOpts struct {
	style   MeshBarnStyle
	width   float64
	depth   float64
	height  float64
	silo    bool
	seed    int64
	wallLin [3]float32
	roofLin [3]float32
	trimLin [3]float32
	accLin  [3]float32
	palette mbrnPalette
}

func mbrnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbrnDefaultDims(style MeshBarnStyle) (width, depth, height float64) {
	switch style {
	case MeshBarnSilo:
		return 3.6, 3.6, 12.0
	case MeshBarnStable:
		return 9.0, 5.5, 4.5
	case MeshBarnShed:
		return 7.0, 4.5, 3.8
	case MeshBarnGranary:
		return 4.6, 6.2, 5.2
	default: // gambrel
		return 8.0, 12.0, 8.5
	}
}

func mbrnStylePalette(style MeshBarnStyle) mbrnPalette {
	switch style {
	case MeshBarnSilo:
		return mbrnPalette{
			wallHex:   "#A8B0B8",
			roofHex:   "#C4CCD4",
			trimHex:   "#586068",
			accHex:    "#7A766E",
			wallRough: 0.48,
			wallMetal: 0.55,
			roofRough: 0.32,
			roofMetal: 0.82,
			trimRough: 0.42,
			trimMetal: 0.72,
			accRough:  0.88,
			accMetal:  0.0,
		}
	case MeshBarnStable:
		return mbrnPalette{
			wallHex:   "#7C5638",
			roofHex:   "#543C2C",
			trimHex:   "#4A3322",
			accHex:    "#6E6A62",
			wallRough: 0.86,
			wallMetal: 0.0,
			roofRough: 0.84,
			roofMetal: 0.0,
			trimRough: 0.82,
			trimMetal: 0.0,
			accRough:  0.85,
			accMetal:  0.15,
		}
	case MeshBarnShed:
		return mbrnPalette{
			wallHex:   "#8C6848",
			roofHex:   "#6C747C",
			trimHex:   "#5A402A",
			accHex:    "#76726A",
			wallRough: 0.86,
			wallMetal: 0.0,
			roofRough: 0.45,
			roofMetal: 0.65,
			trimRough: 0.84,
			trimMetal: 0.0,
			accRough:  0.88,
			accMetal:  0.0,
		}
	case MeshBarnGranary:
		return mbrnPalette{
			wallHex:   "#8A6542",
			roofHex:   "#62422E",
			trimHex:   "#4E3724",
			accHex:    "#8E8A80",
			wallRough: 0.86,
			wallMetal: 0.0,
			roofRough: 0.86,
			roofMetal: 0.0,
			trimRough: 0.82,
			trimMetal: 0.0,
			accRough:  0.88,
			accMetal:  0.0,
		}
	default: // gambrel
		return mbrnPalette{
			wallHex:   "#9E2A22",
			roofHex:   "#3B3E42",
			trimHex:   "#F0EDE6",
			accHex:    "#52555A",
			wallRough: 0.80,
			wallMetal: 0.0,
			roofRough: 0.78,
			roofMetal: 0.08,
			trimRough: 0.72,
			trimMetal: 0.0,
			accRough:  0.65,
			accMetal:  0.35,
		}
	}
}

func mbrnParseHexColor(label, raw, fallback string) ([3]float32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	hexStr := strings.TrimPrefix(s, "#")
	if len(hexStr) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh barn: %s %q must be #RRGGBB", label, raw)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh barn: invalid %s %q", label, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

func mbrnNormalizeOptions(opts MeshBarnOptions) (mbrnNormalizedOpts, error) {
	style := MeshBarnStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = MeshBarnGambrel
	}
	switch style {
	case MeshBarnGambrel, MeshBarnSilo, MeshBarnStable, MeshBarnShed, MeshBarnGranary:
	default:
		return mbrnNormalizedOpts{}, diag.Usagef("-style must be gambrel, silo, stable, shed, or granary, got %q", opts.Style)
	}

	defW, defD, defH := mbrnDefaultDims(style)
	if !mbrnIsFinite(opts.Width) || opts.Width < 0 {
		return mbrnNormalizedOpts{}, fmt.Errorf("gen mesh barn: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mbrnIsFinite(opts.Depth) || opts.Depth < 0 {
		return mbrnNormalizedOpts{}, fmt.Errorf("gen mesh barn: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mbrnIsFinite(opts.Height) || opts.Height < 0 {
		return mbrnNormalizedOpts{}, fmt.Errorf("gen mesh barn: height must be finite and >= 0, got %v", opts.Height)
	}

	w := opts.Width
	if w == 0 {
		w = defW
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}

	pal := mbrnStylePalette(style)
	wallLin, err := mbrnParseHexColor("wall-color", opts.WallColor, pal.wallHex)
	if err != nil {
		return mbrnNormalizedOpts{}, err
	}
	roofLin, err := mbrnParseHexColor("roof-color", opts.RoofColor, pal.roofHex)
	if err != nil {
		return mbrnNormalizedOpts{}, err
	}
	trimLin, err := mbrnParseHexColor("trim-color", opts.TrimColor, pal.trimHex)
	if err != nil {
		return mbrnNormalizedOpts{}, err
	}
	accLin, err := mbrnParseHexColor("accent-color", "", pal.accHex)
	if err != nil {
		return mbrnNormalizedOpts{}, err
	}

	return mbrnNormalizedOpts{
		style:   style,
		width:   w,
		depth:   d,
		height:  h,
		silo:    opts.Silo && style == MeshBarnGambrel,
		seed:    opts.Seed,
		wallLin: wallLin,
		roofLin: roofLin,
		trimLin: trimLin,
		accLin:  accLin,
		palette: pal,
	}, nil
}

// mbrnRNG is a deterministic splitmix64 PRNG.
type mbrnRNG struct {
	state uint64
}

func mbrnNewRNG(seed int64) *mbrnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mbrnRNG{state: s}
}

func (r *mbrnRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbrnRNG) Float01() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbrnRNG) Signed() float64 {
	return r.Float01()*2.0 - 1.0
}

type mbrnSlot int

const (
	mbrnSlotWall mbrnSlot = iota
	mbrnSlotRoof
	mbrnSlotTrim
	mbrnSlotAccent
	mbrnSlotCount
)

type mbrnMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbrnBuilder struct {
	slots [mbrnSlotCount]mbrnMeshBuf
}

func mbrnVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbrnVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbrnVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbrnVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbrnVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l <= mbrnEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func (b *mbrnBuilder) AddVert(slot mbrnSlot, p, n [3]float64, u, v float64) uint32 {
	buf := &b.slots[slot]
	idx := uint32(len(buf.positions))
	buf.positions = append(buf.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	buf.normals = append(buf.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mbrnBuilder) AddFlatQuad(slot mbrnSlot, p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	n := mbrnVecNorm(mbrnVecCross(mbrnVecSub(p1, p0), mbrnVecSub(p2, p0)))
	i0 := b.AddVert(slot, p0, n, 0, 0)
	i1 := b.AddVert(slot, p1, n, uScale, 0)
	i2 := b.AddVert(slot, p2, n, uScale, vScale)
	i3 := b.AddVert(slot, p3, n, 0, vScale)
	buf := &b.slots[slot]
	buf.indices = append(buf.indices, i0, i1, i2, i0, i2, i3)
}

// addBox appends an oriented box centered at (cx, cy, cz) with full extents (sx, sy, sz) rotated by yaw around Y.
func (b *mbrnBuilder) AddBox(slot mbrnSlot, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= mbrnEps || sy <= mbrnEps || sz <= mbrnEps {
		return
	}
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
	b.AddFlatQuad(slot, v001, v101, v111, v011, sx, sy)
	// -Z back
	b.AddFlatQuad(slot, v100, v000, v010, v110, sx, sy)
	// +X right
	b.AddFlatQuad(slot, v101, v100, v110, v111, sz, sy)
	// -X left
	b.AddFlatQuad(slot, v000, v001, v011, v010, sz, sy)
	// +Y top
	b.AddFlatQuad(slot, v011, v111, v110, v010, sx, sz)
	// -Y bottom
	b.AddFlatQuad(slot, v000, v100, v101, v001, sx, sz)
}

// addBeam appends an oriented rectangular strut from point a to point b with cross-section w x d.
func (b *mbrnBuilder) AddBeam(slot mbrnSlot, a, bPt [3]float64, w, d float64) {
	dir := mbrnVecSub(bPt, a)
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length <= mbrnEps {
		return
	}
	fwd := mbrnVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	right := mbrnVecNorm(mbrnVecCross(fwd, up))
	orthoUp := mbrnVecNorm(mbrnVecCross(right, fwd))

	hw, hd := w*0.5, d*0.5
	corner := func(base [3]float64, sx, sy float64) [3]float64 {
		return mbrnVecAdd(base, mbrnVecAdd(mbrnVecScale(right, sx), mbrnVecScale(orthoUp, sy)))
	}
	a0 := corner(a, -hw, -hd)
	a1 := corner(a, +hw, -hd)
	a2 := corner(a, +hw, +hd)
	a3 := corner(a, -hw, +hd)
	b0 := corner(bPt, -hw, -hd)
	b1 := corner(bPt, +hw, -hd)
	b2 := corner(bPt, +hw, +hd)
	b3 := corner(bPt, -hw, +hd)

	b.AddFlatQuad(slot, a0, a1, b1, b0, w, length)
	b.AddFlatQuad(slot, a1, a2, b2, b1, d, length)
	b.AddFlatQuad(slot, a2, a3, b3, b2, w, length)
	b.AddFlatQuad(slot, a3, a0, b0, b3, d, length)
	b.AddFlatQuad(slot, a3, a2, a1, a0, w, d)
	b.AddFlatQuad(slot, b0, b1, b2, b3, w, d)
}

// addConvexPrismZ extrudes a 2D CCW convex polygon in XY from z0 to z1 (z1 > z0).
func (b *mbrnBuilder) addConvexPrismZ(slot mbrnSlot, pts [][2]float64, z0, z1 float64) {
	n := len(pts)
	if n < 3 || z1 <= z0+mbrnEps {
		return
	}
	var cx, cy float64
	minX, maxX := pts[0][0], pts[0][0]
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts {
		cx += p[0]
		cy += p[1]
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	cx /= float64(n)
	cy /= float64(n)
	spanX := math.Max(maxX-minX, 1e-6)
	spanY := math.Max(maxY-minY, 1e-6)

	buf := &b.slots[slot]
	// +Z front cap (CCW when viewed from +Z)
	nFront := [3]float64{0, 0, 1}
	cFront := b.AddVert(slot, [3]float64{cx, cy, z1}, nFront, (cx-minX)/spanX, (cy-minY)/spanY)
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		i0 := b.AddVert(slot, [3]float64{p0[0], p0[1], z1}, nFront, (p0[0]-minX)/spanX, (p0[1]-minY)/spanY)
		i1 := b.AddVert(slot, [3]float64{p1[0], p1[1], z1}, nFront, (p1[0]-minX)/spanX, (p1[1]-minY)/spanY)
		buf.indices = append(buf.indices, cFront, i0, i1)
	}

	// -Z back cap (CCW when viewed from -Z)
	nBack := [3]float64{0, 0, -1}
	cBack := b.AddVert(slot, [3]float64{cx, cy, z0}, nBack, (cx-minX)/spanX, (cy-minY)/spanY)
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		i0 := b.AddVert(slot, [3]float64{p0[0], p0[1], z0}, nBack, (p0[0]-minX)/spanX, (p0[1]-minY)/spanY)
		i1 := b.AddVert(slot, [3]float64{p1[0], p1[1], z0}, nBack, (p1[0]-minX)/spanX, (p1[1]-minY)/spanY)
		buf.indices = append(buf.indices, cBack, i1, i0)
	}

	// Side walls along perimeter (outward for CCW XY polygon)
	dz := z1 - z0
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		edgeLen := math.Hypot(p1[0]-p0[0], p1[1]-p0[1])
		b.AddFlatQuad(slot,
			[3]float64{p0[0], p0[1], z0},
			[3]float64{p1[0], p1[1], z0},
			[3]float64{p1[0], p1[1], z1},
			[3]float64{p0[0], p0[1], z1},
			edgeLen, dz,
		)
	}
}

// addRoofSlab builds a thick sloped roof panel from a 2D line segment (x0,y0)->(x1,y1) extruded along Z in [z0, z1]
// with thickness thick extruded along the upward normal of the segment.
func (b *mbrnBuilder) addRoofSlab(slot mbrnSlot, x0, y0, x1, y1, z0, z1, thick float64) {
	dx := x1 - x0
	dy := y1 - y0
	segLen := math.Hypot(dx, dy)
	if segLen <= mbrnEps || z1 <= z0+mbrnEps || thick <= mbrnEps {
		return
	}
	// Choose normal pointing upward (+Y component > 0).
	nx, ny := -dy/segLen, dx/segLen
	if ny < 0 {
		nx, ny = -nx, -ny
		// Swap endpoints so (x0,y0)->(x1,y1) has (+Y) left-hand normal.
		x0, x1 = x1, x0
		y0, y1 = y1, y0
	}
	// CCW polygon in XY: bottom edge (x0,y0)->(x1,y1), then top edge shifted by +(nx,ny)*thick
	pts := [][2]float64{
		{x0, y0},
		{x1, y1},
		{x1 + nx*thick, y1 + ny*thick},
		{x0 + nx*thick, y0 + ny*thick},
	}
	b.addConvexPrismZ(slot, pts, z0, z1)
}

// addFrustum appends a tapered cylinder/prism from y0 (radius r0) to y1 (radius r1).
func (b *mbrnBuilder) AddFrustum(slot mbrnSlot, cx, cz, y0, y1, r0, r1 float64, segs int, yawOffset float64, capBot, capTop bool) {
	if segs < 3 || y1 <= y0+mbrnEps {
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

		n0 := mbrnVecNorm([3]float64{c0 * nr, ny, -s0 * nr})
		n1 := mbrnVecNorm([3]float64{c1 * nr, ny, -s1 * nr})

		i0 := b.AddVert(slot, p0, n0, u0, 0)
		i1 := b.AddVert(slot, p1, n1, u1, 0)
		i2 := b.AddVert(slot, p2, n1, u1, 1)
		i3 := b.AddVert(slot, p3, n0, u0, 1)
		buf.indices = append(buf.indices, i0, i1, i2, i0, i2, i3)
	}

	if capTop && r1 > mbrnEps {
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

	if capBot && r0 > mbrnEps {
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

// addDome appends an upper dome (hemisphere or flattened ellipsoid dome) centered at (cx, yBase, cz)
// with horizontal radius rx and vertical height ry.
func (b *mbrnBuilder) AddDome(slot mbrnSlot, cx, yBase, cz, rx, ry float64, segs, rings int, capBot bool) {
	if segs < 3 || rings < 2 || rx <= mbrnEps || ry <= mbrnEps {
		return
	}
	buf := &b.slots[slot]
	for r := 0; r < rings; r++ {
		phi0 := 0.5 * math.Pi * float64(r) / float64(rings)
		phi1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)

		cr0, sr0 := math.Cos(phi0), math.Sin(phi0)
		cr1, sr1 := math.Cos(phi1), math.Sin(phi1)

		for i := 0; i < segs; i++ {
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			p00 := [3]float64{cx + rx*cr0*c0, yBase + ry*sr0, cz - rx*cr0*s0}
			p10 := [3]float64{cx + rx*cr0*c1, yBase + ry*sr0, cz - rx*cr0*s1}
			p11 := [3]float64{cx + rx*cr1*c1, yBase + ry*sr1, cz - rx*cr1*s1}
			p01 := [3]float64{cx + rx*cr1*c0, yBase + ry*sr1, cz - rx*cr1*s0}

			n00 := mbrnVecNorm([3]float64{cr0 * c0 / rx, sr0 / ry, -cr0 * s0 / rx})
			n10 := mbrnVecNorm([3]float64{cr0 * c1 / rx, sr0 / ry, -cr0 * s1 / rx})
			n11 := mbrnVecNorm([3]float64{cr1 * c1 / rx, sr1 / ry, -cr1 * s1 / rx})
			n01 := mbrnVecNorm([3]float64{cr1 * c0 / rx, sr1 / ry, -cr1 * s0 / rx})

			if r == rings-1 {
				// Top cap triangles converging to apex
				apex := [3]float64{cx, yBase + ry, cz}
				up := [3]float64{0, 1, 0}
				i0 := b.AddVert(slot, p00, n00, u0, v0)
				i1 := b.AddVert(slot, p10, n10, u1, v0)
				ia := b.AddVert(slot, apex, up, 0.5*(u0+u1), 1.0)
				buf.indices = append(buf.indices, i0, i1, ia)
			} else {
				i0 := b.AddVert(slot, p00, n00, u0, v0)
				i1 := b.AddVert(slot, p10, n10, u1, v0)
				i2 := b.AddVert(slot, p11, n11, u1, v1)
				i3 := b.AddVert(slot, p01, n01, u0, v1)
				buf.indices = append(buf.indices, i0, i1, i2, i0, i2, i3)
			}
		}
	}

	if capBot {
		center := [3]float64{cx, yBase, cz}
		dn := [3]float64{0, -1, 0}
		ci := b.AddVert(slot, center, dn, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			p0 := [3]float64{cx + rx*c0, yBase, cz - rx*s0}
			p1 := [3]float64{cx + rx*c1, yBase, cz - rx*s1}
			i0 := b.AddVert(slot, p0, dn, 0.5+0.5*c0, 0.5-0.5*s0)
			i1 := b.AddVert(slot, p1, dn, 0.5+0.5*c1, 0.5-0.5*s1)
			buf.indices = append(buf.indices, ci, i1, i0)
		}
	}
}

// addPyramidRoof appends a 4-sided hipped/pyramidal cap from y0 to y1 centered at (cx, cz).
func (b *mbrnBuilder) AddPyramidRoof(slot mbrnSlot, cx, cz, y0, y1, sx, sz float64) {
	hx, hz := sx*0.5, sz*0.5
	apex := [3]float64{cx, y1, cz}
	fl := [3]float64{cx - hx, y0, cz + hz}
	fr := [3]float64{cx + hx, y0, cz + hz}
	br := [3]float64{cx + hx, y0, cz - hz}
	bl := [3]float64{cx - hx, y0, cz - hz}

	addTri := func(a, bPt, c [3]float64) {
		n := mbrnVecNorm(mbrnVecCross(mbrnVecSub(bPt, a), mbrnVecSub(c, a)))
		i0 := b.AddVert(slot, a, n, 0, 0)
		i1 := b.AddVert(slot, bPt, n, 1, 0)
		i2 := b.AddVert(slot, c, n, 0.5, 1)
		buf := &b.slots[slot]
		buf.indices = append(buf.indices, i0, i1, i2)
	}
	addTri(fl, fr, apex)
	addTri(fr, br, apex)
	addTri(br, bl, apex)
	addTri(bl, fl, apex)
	// Bottom cap
	b.AddFlatQuad(slot, bl, br, fr, fl, sx, sz)
}

// addXBracedDoor appends a framed rectangular door with X-brace crossbars on the +Z face at zFront.
func (b *mbrnBuilder) addXBracedDoor(panelSlot, trimSlot mbrnSlot, cx, y0, y1, zFront, w, depth float64) {
	h := y1 - y0
	if w <= mbrnEps || h <= mbrnEps {
		return
	}
	cy := 0.5 * (y0 + y1)
	// Door plank backing panel
	b.AddBox(panelSlot, cx, cy, zFront+depth*0.35, w, h, depth*0.7, 0)

	// Perimeter frame rails & stiles
	bar := math.Min(w, h) * 0.085
	if bar < 0.05 {
		bar = 0.05
	}
	if bar > 0.16 {
		bar = 0.16
	}
	fz := zFront + depth*0.85
	ft := depth * 0.55
	// Left & right stiles
	b.AddBox(trimSlot, cx-w*0.5+bar*0.5, cy, fz, bar, h, ft, 0)
	b.AddBox(trimSlot, cx+w*0.5-bar*0.5, cy, fz, bar, h, ft, 0)
	// Bottom, middle & top rails
	b.AddBox(trimSlot, cx, y0+bar*0.5, fz, w, bar, ft, 0)
	b.AddBox(trimSlot, cx, y1-bar*0.5, fz, w, bar, ft, 0)
	b.AddBox(trimSlot, cx, cy, fz, w, bar*0.8, ft*0.9, 0)

	// Diagonal X-bracing
	ix0 := cx - w*0.5 + bar
	ix1 := cx + w*0.5 - bar
	iy0 := y0 + bar
	iy1 := y1 - bar
	b.AddBeam(trimSlot, [3]float64{ix0, iy0, fz}, [3]float64{ix1, iy1, fz}, bar*0.75, ft*0.85)
	b.AddBeam(trimSlot, [3]float64{ix0, iy1, fz}, [3]float64{ix1, iy0, fz}, bar*0.75, ft*0.85)
}

// mbrnBuildSiloAt builds a cylindrical grain silo centered at (cx, cz) with radius r and total height h.
func mbrnBuildSiloAt(b *mbrnBuilder, cx, cz, r, h float64, rng *mbrnRNG, wallSlot, roofSlot, trimSlot, baseSlot mbrnSlot) {
	segs := 24
	padH := math.Min(0.32, h*0.04)
	ringH := math.Min(0.24, h*0.03)
	domeH := math.Min(r*0.92, h*0.24)
	finialH := math.Min(0.45, h*0.05)
	bodyY0 := padH
	bodyY1 := h - domeH - finialH
	if bodyY1 < bodyY0+1.0 {
		bodyY1 = bodyY0 + 1.0
	}

	// Concrete circular base pad
	b.AddFrustum(baseSlot, cx, cz, 0, padH, r*1.12, r*1.10, segs, 0, true, true)

	// Bolted steel base flange ring
	b.AddFrustum(trimSlot, cx, cz, padH, padH+ringH, r*1.05, r*1.05, segs, 0, true, true)
	boltCount := 12
	for i := 0; i < boltCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(boltCount)
		bx := cx + (r*1.06)*math.Cos(ang)
		bz := cz - (r*1.06)*math.Sin(ang)
		b.AddBox(trimSlot, bx, padH+ringH*0.65, bz, 0.08, 0.12, 0.08, ang)
	}

	// Main cylindrical ribbed body
	b.AddFrustum(wallSlot, cx, cz, bodyY0, bodyY1, r, r, segs, 0, false, true)

	// Horizontal structural rib bands along the cylinder
	numBands := int(math.Round((bodyY1 - bodyY0) / 1.15))
	if numBands < 3 {
		numBands = 3
	}
	if numBands > 14 {
		numBands = 14
	}
	for i := 1; i < numBands; i++ {
		t := float64(i) / float64(numBands)
		by := bodyY0 + t*(bodyY1-bodyY0) + rng.Signed()*0.015
		bandH := 0.08
		b.AddFrustum(trimSlot, cx, cz, by-bandH*0.5, by+bandH*0.5, r*1.028, r*1.028, segs, 0, true, true)
	}

	// Upper eave cornice ring beneath dome
	b.AddFrustum(trimSlot, cx, cz, bodyY1-0.14, bodyY1+0.04, r*1.055, r*1.055, segs, 0, true, true)

	// Hemispherical metallic dome cap + standing radial seam ribs
	b.AddDome(roofSlot, cx, bodyY1, cz, r*1.01, domeH, segs, 8, false)
	seamCount := 8
	for i := 0; i < seamCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(seamCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		prev := [3]float64{cx + r*1.015*ca, bodyY1, cz - r*1.015*sa}
		for step := 1; step <= 5; step++ {
			phi := 0.5 * math.Pi * float64(step) / 5.0
			cur := [3]float64{
				cx + r*1.015*math.Cos(phi)*ca,
				bodyY1 + domeH*math.Sin(phi),
				cz - r*1.015*math.Cos(phi)*sa,
			}
			b.AddBeam(trimSlot, prev, cur, 0.045, 0.045)
			prev = cur
		}
	}

	// Top ventilator cap & finial
	apexY := bodyY1 + domeH
	b.AddFrustum(trimSlot, cx, cz, apexY-0.05, apexY+finialH*0.55, r*0.16, r*0.16, 12, 0, true, true)
	b.AddFrustum(roofSlot, cx, cz, apexY+finialH*0.50, apexY+finialH, r*0.24, 0.02, 12, 0, true, true)

	// Vertical discharge chute housing on +Z side
	chuteW := math.Min(0.55, r*0.32)
	chuteD := math.Min(0.42, r*0.26)
	chuteZ := cz + r + chuteD*0.38
	chuteY0 := padH + 0.6
	chuteY1 := bodyY1 - 0.15
	if chuteY1 > chuteY0+0.5 {
		b.AddBox(trimSlot, cx, 0.5*(chuteY0+chuteY1), chuteZ, chuteW, chuteY1-chuteY0, chuteD, 0)
		// Angled unload spout at bottom of discharge chute
		b.AddBeam(trimSlot,
			[3]float64{cx, chuteY0 + 0.25, chuteZ},
			[3]float64{cx, padH + 0.2, chuteZ + chuteD*1.1},
			chuteW*0.65, chuteW*0.65,
		)
	}

	// Side vertical ladder next to discharge chute (offset in +X along front-right)
	ladAng := -0.38
	ladR := r + 0.18
	ladX := cx + ladR*math.Cos(ladAng)
	ladZ := cz - ladR*math.Sin(ladAng)
	tx, tz := -math.Sin(ladAng), -math.Cos(ladAng)
	railHalf := 0.18
	ladY0 := padH + 0.2
	ladY1 := bodyY1 + 0.25

	b.AddBeam(trimSlot,
		[3]float64{ladX - tx*railHalf, ladY0, ladZ - tz*railHalf},
		[3]float64{ladX - tx*railHalf, ladY1, ladZ - tz*railHalf},
		0.05, 0.05,
	)
	b.AddBeam(trimSlot,
		[3]float64{ladX + tx*railHalf, ladY0, ladZ + tz*railHalf},
		[3]float64{ladX + tx*railHalf, ladY1, ladZ + tz*railHalf},
		0.05, 0.05,
	)

	rungStep := 0.36
	for ry := ladY0 + 0.25; ry < ladY1-0.1; ry += rungStep {
		b.AddBeam(trimSlot,
			[3]float64{ladX - tx*railHalf, ry, ladZ - tz*railHalf},
			[3]float64{ladX + tx*railHalf, ry, ladZ + tz*railHalf},
			0.035, 0.035,
		)
	}

	// Ladder stand-off wall brackets
	for by := ladY0 + 1.0; by < ladY1-0.5; by += 2.2 {
		bxInner := cx + (r-0.02)*math.Cos(ladAng)
		bzInner := cz - (r-0.02)*math.Sin(ladAng)
		b.AddBeam(trimSlot,
			[3]float64{bxInner, by, bzInner},
			[3]float64{ladX, by, ladZ},
			0.04, 0.04,
		)
	}
}

// mbrnBuildGambrel builds an iconic red-painted dual-slope gambrel-roof barn with white trim,
// twin X-braced sliding doors, upper hayloft door + hay-hood hoist beam, rooftop cupola, and optional side silo.
func mbrnBuildGambrel(b *mbrnBuilder, cfg mbrnNormalizedOpts, rng *mbrnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	hw, hd := w*0.5, d*0.5

	// Reserve headroom for rooftop cupola so overall height stays close to cfg.height.
	cupolaH := math.Min(1.35, h*0.16)
	ridgeY := h - cupolaH
	foundH := math.Min(0.38, ridgeY*0.06)
	eaveY := foundH + (ridgeY-foundH)*0.50
	midY := foundH + (ridgeY-foundH)*0.84
	midW := hw * 0.62

	// 1. Concrete foundation plinth
	b.AddBox(mbrnSlotAccent, 0, foundH*0.5, 0, w+0.24, foundH, d+0.24, 0)

	// 2. Main lower rectangular walls
	wallH := eaveY - foundH
	b.AddBox(mbrnSlotWall, 0, foundH+wallH*0.5, 0, w, wallH, d, 0)

	// Subtle vertical board-and-batten siding ribs along ±X side walls
	battenStep := math.Max(0.65, d/14.0)
	for bz := -hd + battenStep*0.75; bz < hd-battenStep*0.5; bz += battenStep {
		jitter := rng.Signed() * 0.008
		b.AddBox(mbrnSlotWall, -hw-0.015, foundH+wallH*0.5, bz+jitter, 0.03, wallH-0.12, 0.06, 0)
		b.AddBox(mbrnSlotWall, +hw+0.015, foundH+wallH*0.5, bz-jitter, 0.03, wallH-0.12, 0.06, 0)
	}

	// 3. Gambrel upper gable body (convex 5-gon extruded along Z)
	gablePts := [][2]float64{
		{-hw, eaveY},
		{+hw, eaveY},
		{+midW, midY},
		{0, ridgeY},
		{-midW, midY},
	}
	b.addConvexPrismZ(mbrnSlotWall, gablePts, -hd, +hd)

	// 4. Dual-slope gambrel roof panels with eave & gable overhangs
	eaveOver := math.Min(0.45, w*0.06)
	gableOver := math.Min(0.55, d*0.05)
	roofThick := 0.14
	rz0, rz1 := -hd-gableOver, +hd+gableOver

	// Compute extended lower eave point continuing the lower slope downward
	lDx := hw - midW
	lDy := midY - eaveY
	lLen := math.Hypot(lDx, lDy)
	extX := hw + (lDx/lLen)*eaveOver
	extY := eaveY - (lDy/lLen)*eaveOver

	// Left & right lower steep slopes
	b.addRoofSlab(mbrnSlotRoof, -extX, extY, -midW, midY, rz0, rz1, roofThick)
	b.addRoofSlab(mbrnSlotRoof, +midW, midY, +extX, extY, rz0, rz1, roofThick)
	// Left & right upper gentler slopes
	b.addRoofSlab(mbrnSlotRoof, -midW, midY, 0, ridgeY, rz0, rz1, roofThick)
	b.addRoofSlab(mbrnSlotRoof, 0, ridgeY, +midW, midY, rz0, rz1, roofThick)

	// Ridge cap beam along top peak
	b.AddBox(mbrnSlotTrim, 0, ridgeY+roofThick+0.04, 0, 0.22, 0.12, d+gableOver*2.0+0.06, 0)

	// 5. Crisp white trim: corner boards, horizontal belly/eave bands, and gambrel verge trim
	trimW := math.Min(0.22, w*0.032)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.AddBox(mbrnSlotTrim, sx*(hw+0.02), foundH+wallH*0.5, sz*(hd+0.02), trimW, wallH+0.06, trimW, 0)
		}
		// Side eave fascia trim
		b.AddBox(mbrnSlotTrim, sx*(hw+0.04), eaveY-0.06, 0, 0.10, 0.18, d+0.12, 0)
		// Side base sill trim
		b.AddBox(mbrnSlotTrim, sx*(hw+0.03), foundH+0.07, 0, 0.08, 0.14, d+0.08, 0)
	}
	// Front & back horizontal mid-eave belt trim
	for _, sz := range []float64{-1, 1} {
		b.AddBox(mbrnSlotTrim, 0, eaveY, sz*(hd+0.04), w+0.14, 0.14, 0.08, 0)
		// Gambrel gable verge trim along both slopes
		gz := sz * (hd + gableOver*0.55)
		b.AddBeam(mbrnSlotTrim, [3]float64{-extX, extY, gz}, [3]float64{-midW, midY, gz}, 0.12, 0.12)
		b.AddBeam(mbrnSlotTrim, [3]float64{-midW, midY, gz}, [3]float64{0, ridgeY, gz}, 0.12, 0.12)
		b.AddBeam(mbrnSlotTrim, [3]float64{0, ridgeY, gz}, [3]float64{+midW, midY, gz}, 0.12, 0.12)
		b.AddBeam(mbrnSlotTrim, [3]float64{+midW, midY, gz}, [3]float64{+extX, extY, gz}, 0.12, 0.12)
	}

	// 6. Twin sliding X-braced front barn doors (+Z face) + overhead track rail
	doorTotalW := math.Min(w*0.44, 3.6)
	doorH := math.Min(wallH*0.84, 3.2)
	leafW := doorTotalW * 0.5
	gap := 0.04 + rng.Float01()*0.06
	// Dark recessed doorway backing
	b.AddBox(mbrnSlotAccent, 0, foundH+doorH*0.5, hd+0.01, doorTotalW+0.08, doorH+0.04, 0.06, 0)
	// Left & right sliding X-braced door leaves
	b.addXBracedDoor(mbrnSlotWall, mbrnSlotTrim, -leafW*0.5-gap*0.5, foundH+0.02, foundH+doorH, hd+0.04, leafW, 0.12)
	b.addXBracedDoor(mbrnSlotWall, mbrnSlotTrim, +leafW*0.5+gap*0.5, foundH+0.02, foundH+doorH, hd+0.04, leafW, 0.12)
	// Overhead metal sliding track rail
	b.AddBox(mbrnSlotAccent, 0, foundH+doorH+0.12, hd+0.12, doorTotalW*1.65, 0.09, 0.10, 0)

	// 7. Upper hayloft loading door (+Z gable) + overhanging hay-hood & hoist beam
	loftW := math.Min(w*0.24, 1.8)
	loftH := math.Min((midY-eaveY)*0.76, 1.9)
	loftY0 := eaveY + 0.18
	if loftH > 0.6 {
		b.addXBracedDoor(mbrnSlotWall, mbrnSlotTrim, 0, loftY0, loftY0+loftH, hd+0.02, loftW, 0.10)
	}
	// Protruding hay-hood peak canopy & hoist beam
	hoodLen := math.Min(1.25, d*0.12)
	hoodW := math.Min(w*0.28, 2.2)
	hoodBaseY := ridgeY - 0.55
	if hoodBaseY < midY {
		hoodBaseY = midY
	}
	b.addRoofSlab(mbrnSlotRoof, -hoodW*0.5, hoodBaseY, 0, ridgeY, hd+gableOver-0.05, hd+gableOver+hoodLen, roofThick*0.85)
	b.addRoofSlab(mbrnSlotRoof, 0, ridgeY, +hoodW*0.5, hoodBaseY, hd+gableOver-0.05, hd+gableOver+hoodLen, roofThick*0.85)
	// Protruding hoist beam under hay-hood
	b.AddBox(mbrnSlotTrim, 0, ridgeY-0.28, hd+gableOver+hoodLen*0.55, 0.18, 0.20, hoodLen+0.7, 0)

	// 8. Side barn windows with crisp white frames and cross muntins on ±X walls
	winCount := int(math.Round(d / 3.4))
	if winCount < 2 {
		winCount = 2
	}
	if winCount > 5 {
		winCount = 5
	}
	winW := 0.95
	winH := math.Min(1.05, wallH*0.36)
	winY := foundH + wallH*0.56
	for i := 0; i < winCount; i++ {
		t := (float64(i) + 0.5) / float64(winCount)
		wz := -hd + 0.9 + t*(d-1.8)
		for _, sx := range []float64{-1, 1} {
			wx := sx * (hw + 0.03)
			// Dark window pane
			b.AddBox(mbrnSlotAccent, wx, winY, wz, 0.05, winH, winW, 0)
			// Outer trim frame
			ft := 0.09
			b.AddBox(mbrnSlotTrim, wx+sx*0.02, winY+winH*0.5, wz, 0.07, ft, winW+ft*1.4, 0)
			b.AddBox(mbrnSlotTrim, wx+sx*0.02, winY-winH*0.5, wz, 0.07, ft, winW+ft*1.4, 0)
			b.AddBox(mbrnSlotTrim, wx+sx*0.02, winY, wz-winW*0.5, 0.07, winH, ft, 0)
			b.AddBox(mbrnSlotTrim, wx+sx*0.02, winY, wz+winW*0.5, 0.07, winH, ft, 0)
			// Cross muntins
			b.AddBox(mbrnSlotTrim, wx+sx*0.025, winY, wz, 0.05, 0.045, winW, 0)
			b.AddBox(mbrnSlotTrim, wx+sx*0.025, winY, wz, 0.05, winH, 0.045, 0)
		}
	}

	// 9. Rooftop cupola vent
	cupW := math.Min(w*0.20, 1.55)
	cupBaseY := ridgeY - 0.15
	cupWallH := cupolaH * 0.52
	cupRoofH := cupolaH * 0.42
	// Cupola wall core
	b.AddBox(mbrnSlotWall, 0, cupBaseY+cupWallH*0.5, 0, cupW, cupWallH, cupW, 0)
	// White corner posts & louver slats
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.AddBox(mbrnSlotTrim, sx*cupW*0.48, cupBaseY+cupWallH*0.5, sz*cupW*0.48, 0.10, cupWallH+0.04, 0.10, 0)
		}
	}
	for lv := 0; lv < 3; lv++ {
		ly := cupBaseY + cupWallH*(0.28+0.22*float64(lv))
		b.AddBox(mbrnSlotTrim, 0, ly, 0, cupW+0.06, 0.05, cupW+0.06, 0)
	}
	// Cupola pyramidal roof & weathervane finial
	cupTopY := cupBaseY + cupWallH
	b.AddPyramidRoof(mbrnSlotRoof, 0, 0, cupTopY, cupTopY+cupRoofH, cupW*1.32, cupW*1.32)
	b.AddFrustum(mbrnSlotAccent, 0, 0, cupTopY+cupRoofH-0.02, cupTopY+cupRoofH+cupolaH*0.22, 0.04, 0.015, 8, 0, false, true)

	// 10. Optional attached cylindrical grain silo on +X side
	if cfg.silo {
		siloR := math.Min(w*0.24, 1.9)
		siloH := math.Max(h*1.28, ridgeY+2.4)
		siloX := hw + siloR + 0.75
		siloZ := -hd * 0.25
		mbrnBuildSiloAt(b, siloX, siloZ, siloR, siloH, rng, mbrnSlotAccent, mbrnSlotRoof, mbrnSlotTrim, mbrnSlotAccent)
		// Connecting chute corridor between barn and silo
		connLen := siloX - hw
		connH := math.Min(wallH*0.72, 2.6)
		b.AddBox(mbrnSlotWall, hw+connLen*0.5, foundH+connH*0.5, siloZ, connLen+0.2, connH, 1.4, 0)
		b.AddBox(mbrnSlotRoof, hw+connLen*0.5, foundH+connH+0.08, siloZ, connLen+0.3, 0.14, 1.65, 0)
	}
}

// mbrnBuildSilo builds a standalone tall cylindrical ribbed grain silo with hemispherical dome cap,
// vertical ladder, discharge chute, and bolted base ring.
func mbrnBuildSilo(b *mbrnBuilder, cfg mbrnNormalizedOpts, rng *mbrnRNG) {
	r := 0.25 * (cfg.width + cfg.depth)
	if r < 0.5 {
		r = 0.5
	}
	mbrnBuildSiloAt(b, 0, 0, r, cfg.height, rng, mbrnSlotWall, mbrnSlotRoof, mbrnSlotTrim, mbrnSlotAccent)
}

// mbrnBuildStable builds a medieval/RPG timber horse stable with pitched gable roof,
// open front stall bays separated by half-height wooden partitions, and overhanging eaves.
func mbrnBuildStable(b *mbrnBuilder, cfg mbrnNormalizedOpts, rng *mbrnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	hw, hd := w*0.5, d*0.5

	sillH := math.Min(0.22, h*0.06)
	eaveY := h * 0.62
	ridgeY := h
	wallH := eaveY - sillH
	postT := math.Min(0.22, w*0.028)
	wallT := 0.16

	// 1. Stone/cobble foundation sill and timber floor deck
	b.AddBox(mbrnSlotAccent, 0, sillH*0.5, 0, w+0.24, sillH, d+0.24, 0)

	// 2. Rear plank wall (-Z) and gable end walls (±X)
	b.AddBox(mbrnSlotWall, 0, sillH+wallH*0.5, -hd+wallT*0.5, w, wallH, wallT, 0)
	b.AddBox(mbrnSlotWall, -hw+wallT*0.5, sillH+wallH*0.5, 0, wallT, wallH, d, 0)
	b.AddBox(mbrnSlotWall, +hw-wallT*0.5, sillH+wallH*0.5, 0, wallT, wallH, d, 0)

	// Triangular gable fills on ±X ends (oriented along X, extruded over wallT)
	// Build gable triangles by slicing a convex prism in Z? Here the ridge runs along X!
	// Let's build the ±X gable walls cleanly using horizontal beams/boxes or rotated quad/tri faces.
	// Since ridge runs along X (spanning -hw to +hw, eaves at -hd and +hd):
	addGableEndX := func(xCenter, thick float64) {
		x0, x1 := xCenter-thick*0.5, xCenter+thick*0.5
		// +X face (outward +X) and -X face (outward -X)
		pBack0 := [3]float64{x1, eaveY, -hd}
		pFront0 := [3]float64{x1, eaveY, +hd}
		pPeak0 := [3]float64{x1, ridgeY, 0}
		nPos := [3]float64{1, 0, 0}
		buf := &b.slots[mbrnSlotWall]
		i0 := b.AddVert(mbrnSlotWall, pFront0, nPos, 0, 0)
		i1 := b.AddVert(mbrnSlotWall, pBack0, nPos, d, 0)
		i2 := b.AddVert(mbrnSlotWall, pPeak0, nPos, d*0.5, ridgeY-eaveY)
		buf.indices = append(buf.indices, i0, i1, i2)

		pBack1 := [3]float64{x0, eaveY, -hd}
		pFront1 := [3]float64{x0, eaveY, +hd}
		pPeak1 := [3]float64{x0, ridgeY, 0}
		nNeg := [3]float64{-1, 0, 0}
		j0 := b.AddVert(mbrnSlotWall, pBack1, nNeg, 0, 0)
		j1 := b.AddVert(mbrnSlotWall, pFront1, nNeg, d, 0)
		j2 := b.AddVert(mbrnSlotWall, pPeak1, nNeg, d*0.5, ridgeY-eaveY)
		buf.indices = append(buf.indices, j0, j1, j2)

		// Top sloped edges closing thickness
		b.AddFlatQuad(mbrnSlotWall, pBack1, pPeak1, pPeak0, pBack0, 1, 1)
		b.AddFlatQuad(mbrnSlotWall, pPeak1, pFront1, pFront0, pPeak0, 1, 1)
	}
	addGableEndX(-hw+wallT*0.5, wallT)
	addGableEndX(+hw-wallT*0.5, wallT)

	// 3. Open front stall bays with timber posts, diagonal knee braces, half-height stall partitions & Dutch lower doors
	numBays := int(math.Round(w / 2.8))
	if numBays < 2 {
		numBays = 2
	}
	if numBays > 5 {
		numBays = 5
	}
	bayW := w / float64(numBays)
	halfWallH := wallH * 0.48

	// Top front header beam & rear eave plate
	b.AddBox(mbrnSlotTrim, 0, eaveY-postT*0.5, +hd-postT*0.5, w+0.12, postT, postT, 0)
	b.AddBox(mbrnSlotTrim, 0, eaveY-postT*0.5, -hd+postT*0.5, w+0.12, postT, postT, 0)

	for i := 0; i <= numBays; i++ {
		px := -hw + float64(i)*bayW
		// Front & rear vertical posts
		b.AddBox(mbrnSlotTrim, px, sillH+wallH*0.5, +hd-postT*0.5, postT, wallH, postT, 0)
		b.AddBox(mbrnSlotTrim, px, sillH+wallH*0.5, -hd+postT*0.5, postT, wallH, postT, 0)

		// Diagonal knee braces along front header
		braceLen := math.Min(0.65, bayW*0.26)
		if i < numBays {
			b.AddBeam(mbrnSlotTrim,
				[3]float64{px, eaveY - postT - braceLen, +hd - postT*0.5},
				[3]float64{px + braceLen, eaveY - postT*0.5, +hd - postT*0.5},
				postT*0.6, postT*0.6,
			)
		}
		if i > 0 {
			b.AddBeam(mbrnSlotTrim,
				[3]float64{px, eaveY - postT - braceLen, +hd - postT*0.5},
				[3]float64{px - braceLen, eaveY - postT*0.5, +hd - postT*0.5},
				postT*0.6, postT*0.6,
			)
		}

		// Interior half-height wooden stall partition walls
		if i > 0 && i < numBays {
			partD := d - wallT - postT
			b.AddBox(mbrnSlotWall, px, sillH+halfWallH*0.5, 0, 0.11, halfWallH, partD, 0)
			// Top cap rail on partition
			b.AddBox(mbrnSlotTrim, px, sillH+halfWallH+0.04, 0, 0.16, 0.08, partD, 0)
		}
	}

	// Front half-height Dutch stall gates & interior feed troughs per bay
	for i := 0; i < numBays; i++ {
		bayCX := -hw + (float64(i)+0.5)*bayW
		gateW := bayW - postT*1.3
		gateH := halfWallH * 0.92
		// Slight deterministic open/closed offset on Dutch gate
		gateZ := +hd - postT*0.5 + rng.Signed()*0.03
		if gateW > 0.4 {
			// Half-height gate plank panel + trim cap rail
			b.AddBox(mbrnSlotWall, bayCX, sillH+gateH*0.5, gateZ, gateW*0.72, gateH, 0.08, 0)
			b.AddBox(mbrnSlotTrim, bayCX, sillH+gateH+0.03, gateZ, gateW*0.76, 0.07, 0.12, 0)
			// Diagonal timber brace on gate
			b.AddBeam(mbrnSlotTrim,
				[3]float64{bayCX - gateW*0.32, sillH + 0.08, gateZ + 0.04},
				[3]float64{bayCX + gateW*0.32, sillH + gateH - 0.06, gateZ + 0.04},
				0.07, 0.06,
			)
		}
		// Wooden feed trough along rear wall inside stall
		b.AddBox(mbrnSlotTrim, bayCX, sillH+0.68, -hd+wallT+0.26, bayW*0.58, 0.32, 0.42, 0)
	}

	// 4. Pitched gable roof running along X with generous overhanging front eaves (protecting front stall walkway)
	frontOver := math.Min(1.15, d*0.22)
	backOver := math.Min(0.55, d*0.10)
	sideOver := math.Min(0.55, w*0.07)
	roofThick := 0.13

	slopeRise := ridgeY - eaveY
	slopeRun := hd
	frontDrop := slopeRise * (frontOver / slopeRun)
	backDrop := slopeRise * (backOver / slopeRun)

	// Build two pitched roof slabs along X (extruded across [-hw-sideOver, +hw+sideOver])
	addRoofSlabX := func(z0, y0, z1, y1 float64) {
		dz := z1 - z0
		dy := y1 - y0
		segLen := math.Hypot(dz, dy)
		if segLen <= mbrnEps {
			return
		}
		nz, ny := -dy/segLen, dz/segLen
		if ny < 0 {
			nz, ny = -nz, -ny
			z0, z1 = z1, z0
			y0, y1 = y1, y0
		}
		x0, x1 := -hw-sideOver, +hw+sideOver
		// 4 corners in YZ: bottom (z0,y0)->(z1,y1), top shifted by +(nz,ny)*roofThick
		b0 := [2]float64{z0, y0}
		b1 := [2]float64{z1, y1}
		t1 := [2]float64{z1 + nz*roofThick, y1 + ny*roofThick}
		t0 := [2]float64{z0 + nz*roofThick, y0 + ny*roofThick}

		// Top face
		b.AddFlatQuad(mbrnSlotRoof,
			[3]float64{x0, t0[1], t0[0]},
			[3]float64{x0, t1[1], t1[0]},
			[3]float64{x1, t1[1], t1[0]},
			[3]float64{x1, t0[1], t0[0]},
			segLen, x1-x0,
		)
		// Bottom face
		b.AddFlatQuad(mbrnSlotRoof,
			[3]float64{x0, b0[1], b0[0]},
			[3]float64{x1, b0[1], b0[0]},
			[3]float64{x1, b1[1], b1[0]},
			[3]float64{x0, b1[1], b1[0]},
			x1-x0, segLen,
		)
		// Eave & ridge edge faces
		b.AddFlatQuad(mbrnSlotRoof,
			[3]float64{x0, b0[1], b0[0]},
			[3]float64{x0, t0[1], t0[0]},
			[3]float64{x1, t0[1], t0[0]},
			[3]float64{x1, b0[1], b0[0]},
			roofThick, x1-x0,
		)
		b.AddFlatQuad(mbrnSlotRoof,
			[3]float64{x0, b1[1], b1[0]},
			[3]float64{x1, b1[1], b1[0]},
			[3]float64{x1, t1[1], t1[0]},
			[3]float64{x0, t1[1], t1[0]},
			x1-x0, roofThick,
		)
		// ±X gable fascia caps
		b.AddFlatQuad(mbrnSlotRoof,
			[3]float64{x1, b0[1], b0[0]},
			[3]float64{x1, t0[1], t0[0]},
			[3]float64{x1, t1[1], t1[0]},
			[3]float64{x1, b1[1], b1[0]},
			roofThick, segLen,
		)
		b.AddFlatQuad(mbrnSlotRoof,
			[3]float64{x0, b1[1], b1[0]},
			[3]float64{x0, t1[1], t1[0]},
			[3]float64{x0, t0[1], t0[0]},
			[3]float64{x0, b0[1], b0[0]},
			roofThick, segLen,
		)
	}

	// Front roof slope (0, ridgeY) -> (+hd+frontOver, eaveY-frontDrop)
	addRoofSlabX(0, ridgeY, +hd+frontOver, eaveY-frontDrop)
	// Rear roof slope (-hd-backOver, eaveY-backDrop) -> (0, ridgeY)
	addRoofSlabX(-hd-backOver, eaveY-backDrop, 0, ridgeY)

	// Ridge timber beam & exposed rafter tails
	b.AddBox(mbrnSlotTrim, 0, ridgeY+roofThick+0.03, 0, w+sideOver*2.0+0.08, 0.12, 0.18, 0)
	rafterCount := numBays*2 + 1
	for i := 0; i < rafterCount; i++ {
		rx := -hw + float64(i)*w/float64(rafterCount-1)
		b.AddBeam(mbrnSlotTrim,
			[3]float64{rx, ridgeY - 0.08, 0},
			[3]float64{rx, eaveY - frontDrop - 0.06, +hd + frontOver*0.92},
			0.09, 0.11,
		)
		b.AddBeam(mbrnSlotTrim,
			[3]float64{rx, ridgeY - 0.08, 0},
			[3]float64{rx, eaveY - backDrop - 0.06, -hd - backOver*0.92},
			0.09, 0.11,
		)
	}
}

// mbrnBuildShed builds an open-sided rural timber hay/tractor storage shed with pitched corrugated roof,
// braced corner posts, and rear plank wall.
func mbrnBuildShed(b *mbrnBuilder, cfg mbrnNormalizedOpts, rng *mbrnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	hw, hd := w*0.5, d*0.5

	// Single-slope shed roof: taller at front (+Z) for tractor/hay clearance, sloping down to rear (-Z).
	frontH := h - 0.16
	backH := math.Max(frontH*0.72, 2.0)
	postT := math.Min(0.22, w*0.035)
	footH := 0.22

	// 1. Structural timber posts (front & rear bays) on concrete footing blocks
	bays := int(math.Round(w / 3.2))
	if bays < 2 {
		bays = 2
	}
	if bays > 4 {
		bays = 4
	}
	for i := 0; i <= bays; i++ {
		px := -hw + float64(i)*w/float64(bays)
		// Front (+Z) post + concrete footing
		b.AddBox(mbrnSlotAccent, px, footH*0.5, +hd-postT*0.5, postT*1.65, footH, postT*1.65, 0)
		b.AddBox(mbrnSlotTrim, px, footH+(frontH-footH)*0.5, +hd-postT*0.5, postT, frontH-footH, postT, 0)
		// Rear (-Z) post + concrete footing
		b.AddBox(mbrnSlotAccent, px, footH*0.5, -hd+postT*0.5, postT*1.65, footH, postT*1.65, 0)
		b.AddBox(mbrnSlotTrim, px, footH+(backH-footH)*0.5, -hd+postT*0.5, postT, backH-footH, postT, 0)

		// Diagonal knee braces on corner & intermediate posts along X and Z
		brace := math.Min(0.75, w/float64(bays)*0.28)
		if i < bays {
			b.AddBeam(mbrnSlotTrim,
				[3]float64{px, frontH - postT - brace, +hd - postT*0.5},
				[3]float64{px + brace, frontH - postT*0.5, +hd - postT*0.5},
				postT*0.58, postT*0.58,
			)
		}
		if i > 0 {
			b.AddBeam(mbrnSlotTrim,
				[3]float64{px, frontH - postT - brace, +hd - postT*0.5},
				[3]float64{px - brace, frontH - postT*0.5, +hd - postT*0.5},
				postT*0.58, postT*0.58,
			)
		}
		// Side Z knee braces at front & rear posts
		b.AddBeam(mbrnSlotTrim,
			[3]float64{px, frontH - postT - brace, +hd - postT*0.5},
			[3]float64{px, frontH - postT*0.6 - brace*0.18, +hd - postT*0.5 - brace},
			postT*0.55, postT*0.55,
		)
		b.AddBeam(mbrnSlotTrim,
			[3]float64{px, backH - postT - brace*0.8, -hd + postT*0.5},
			[3]float64{px, backH - postT*0.5 + brace*0.18, -hd + postT*0.5 + brace*0.8},
			postT*0.55, postT*0.55,
		)

		// Exposed sloped timber rafter from front post top to rear post top
		b.AddBeam(mbrnSlotTrim,
			[3]float64{px, frontH - 0.04, +hd + 0.45},
			[3]float64{px, backH - 0.04, -hd - 0.45},
			0.11, 0.14,
		)
	}

	// Front & rear top plate beams
	b.AddBox(mbrnSlotTrim, 0, frontH-postT*0.5, +hd-postT*0.5, w+0.25, postT, postT, 0)
	b.AddBox(mbrnSlotTrim, 0, backH-postT*0.5, -hd+postT*0.5, w+0.25, postT, postT, 0)

	// 2. Rear plank wall (-Z) with horizontal plank courses
	plankCount := int(math.Round((backH - footH*0.5) / 0.28))
	if plankCount < 5 {
		plankCount = 5
	}
	plankH := (backH - 0.12) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		py := 0.08 + (float64(i)+0.5)*plankH
		jitterZ := rng.Signed() * 0.008
		b.AddBox(mbrnSlotWall, 0, py, -hd+0.04+jitterZ, w+0.06, plankH*0.92, 0.06, 0)
	}
	// Rear horizontal ledger girts
	b.AddBox(mbrnSlotTrim, 0, backH*0.35, -hd+postT*0.65, w, 0.10, 0.08, 0)
	b.AddBox(mbrnSlotTrim, 0, backH*0.70, -hd+postT*0.65, w, 0.10, 0.08, 0)

	// 3. Pitched corrugated metal roof with distinct longitudinal ribs
	frontOver := 0.55
	backOver := 0.48
	sideOver := 0.45
	zFront := +hd + frontOver
	zBack := -hd - backOver
	slope := (frontH - backH) / d
	yFront := frontH + slope*frontOver
	yBack := backH - slope*backOver

	// Purlins underneath roof
	for p := 0; p < 4; p++ {
		t := float64(p) / 3.0
		pz := zBack + 0.35 + t*(zFront-zBack-0.70)
		py := yBack + (pz-zBack)/(zFront-zBack)*(yFront-yBack) - 0.04
		b.AddBox(mbrnSlotTrim, 0, py, pz, w+sideOver*1.9, 0.08, 0.08, 0)
	}

	// Base corrugated roof sheet (thick sloped slab along X)
	dz := zFront - zBack
	dy := yFront - yBack
	segLen := math.Hypot(dz, dy)
	nz, ny := -dy/segLen, dz/segLen
	if ny < 0 {
		nz, ny = -nz, -ny
	}
	sheetThick := 0.055
	x0, x1 := -hw-sideOver, +hw+sideOver
	b0 := [2]float64{zBack, yBack}
	b1 := [2]float64{zFront, yFront}
	t0 := [2]float64{zBack + nz*sheetThick, yBack + ny*sheetThick}
	t1 := [2]float64{zFront + nz*sheetThick, yFront + ny*sheetThick}

	b.AddFlatQuad(mbrnSlotRoof,
		[3]float64{x0, t0[1], t0[0]},
		[3]float64{x0, t1[1], t1[0]},
		[3]float64{x1, t1[1], t1[0]},
		[3]float64{x1, t0[1], t0[0]},
		segLen, x1-x0,
	)
	b.AddFlatQuad(mbrnSlotRoof,
		[3]float64{x0, b0[1], b0[0]},
		[3]float64{x1, b0[1], b0[0]},
		[3]float64{x1, b1[1], b1[0]},
		[3]float64{x0, b1[1], b1[0]},
		x1-x0, segLen,
	)
	b.AddFlatQuad(mbrnSlotRoof,
		[3]float64{x0, b0[1], b0[0]},
		[3]float64{x0, t0[1], t0[0]},
		[3]float64{x1, t0[1], t0[0]},
		[3]float64{x1, b0[1], b0[0]},
		sheetThick, x1-x0,
	)
	b.AddFlatQuad(mbrnSlotRoof,
		[3]float64{x0, b1[1], b1[0]},
		[3]float64{x1, b1[1], b1[0]},
		[3]float64{x1, t1[1], t1[0]},
		[3]float64{x0, t1[1], t1[0]},
		x1-x0, sheetThick,
	)
	b.AddFlatQuad(mbrnSlotRoof,
		[3]float64{x1, b0[1], b0[0]},
		[3]float64{x1, t0[1], t0[0]},
		[3]float64{x1, t1[1], t1[0]},
		[3]float64{x1, b1[1], b1[0]},
		sheetThick, segLen,
	)
	b.AddFlatQuad(mbrnSlotRoof,
		[3]float64{x0, b1[1], b1[0]},
		[3]float64{x0, t1[1], t1[0]},
		[3]float64{x0, t0[1], t0[0]},
		[3]float64{x0, b0[1], b0[0]},
		sheetThick, segLen,
	)

	// Corrugated metal standing ribs running down the roof slope
	ribCount := int(math.Round((x1 - x0) / 0.36))
	if ribCount < 8 {
		ribCount = 8
	}
	if ribCount > 28 {
		ribCount = 28
	}
	for i := 0; i < ribCount; i++ {
		rx := x0 + 0.12 + float64(i)*(x1-x0-0.24)/float64(ribCount-1)
		b.AddBeam(mbrnSlotRoof,
			[3]float64{rx, t0[1] + 0.015, t0[0]},
			[3]float64{rx, t1[1] + 0.015, t1[0]},
			0.055, 0.045,
		)
	}
}

// mbrnBuildGranary builds an elevated medieval timber storehouse resting on 4-6 mushroom-shaped
// stone staddle-stone piers, with front access stairs and pitched gable roof.
func mbrnBuildGranary(b *mbrnBuilder, cfg mbrnNormalizedOpts, rng *mbrnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	hw, hd := w*0.5, d*0.5

	pierH := math.Min(0.95, h*0.20)
	sillH := 0.22
	floorY := pierH + sillH
	eaveY := floorY + (h-floorY)*0.56
	ridgeY := h
	wallH := eaveY - floorY

	// 1. 4 or 6 mushroom-shaped stone staddle-stone piers resting at Y = 0
	rowsZ := 3
	if d < w*1.05 {
		rowsZ = 2
	}
	stemH := pierH * 0.70
	capH := pierH - stemH
	capR := math.Min(0.42, w*0.105)
	stemRBot := capR * 0.62
	stemRTop := capR * 0.42

	pierInsetX := hw - capR*1.15
	pierInsetZ := hd - capR*1.15
	if pierInsetX < 0.4 {
		pierInsetX = hw * 0.65
	}
	if pierInsetZ < 0.4 {
		pierInsetZ = hd * 0.65
	}

	for _, sx := range []float64{-1, 1} {
		for rz := 0; rz < rowsZ; rz++ {
			var pz float64
			if rowsZ == 2 {
				pz = (float64(rz)*2.0 - 1.0) * pierInsetZ
			} else {
				pz = (float64(rz) - 1.0) * pierInsetZ
			}
			px := sx * pierInsetX
			// Subtle deterministic stone jitter
			jx := rng.Signed() * 0.015
			jz := rng.Signed() * 0.015
			// Tapered stone pedestal shaft
			b.AddFrustum(mbrnSlotAccent, px+jx, pz+jz, 0, stemH, stemRBot, stemRTop, 10, 0, true, true)
			// Overhanging mushroom capstone (rodent-proof dome + flat underside)
			b.AddDome(mbrnSlotAccent, px+jx, stemH, pz+jz, capR, capH, 12, 5, true)
		}
	}

	// 2. Heavy timber floor sill frame & floor deck resting on staddle-stone caps
	b.AddBox(mbrnSlotTrim, 0, pierH+sillH*0.5, 0, w+0.12, sillH, d+0.12, 0)
	// Longitudinal & transverse under-floor sill beams
	for _, sx := range []float64{-1, 1} {
		b.AddBox(mbrnSlotTrim, sx*pierInsetX, pierH+sillH*0.35, 0, 0.24, sillH*0.8, d+0.24, 0)
	}

	// 3. Elevated timber storehouse walls + triangular gables
	b.AddBox(mbrnSlotWall, 0, floorY+wallH*0.5, 0, w, wallH, d, 0)
	gablePts := [][2]float64{
		{-hw, eaveY},
		{+hw, eaveY},
		{0, ridgeY},
	}
	b.addConvexPrismZ(mbrnSlotWall, gablePts, -hd, +hd)

	// Timber framing posts, girts, and diagonal corner bracing
	postW := 0.16
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.AddBox(mbrnSlotTrim, sx*(hw+0.02), floorY+wallH*0.5, sz*(hd+0.02), postW, wallH+0.04, postW, 0)
		}
		// Side horizontal girts & mid post
		b.AddBox(mbrnSlotTrim, sx*(hw+0.02), floorY+wallH*0.5, 0, postW*0.85, wallH, postW*0.85, 0)
		b.AddBox(mbrnSlotTrim, sx*(hw+0.02), eaveY-0.06, 0, 0.10, 0.14, d+0.12, 0)
		b.AddBox(mbrnSlotTrim, sx*(hw+0.02), floorY+0.06, 0, 0.10, 0.14, d+0.12, 0)
		// Diagonal side braces
		b.AddBeam(mbrnSlotTrim,
			[3]float64{sx * (hw + 0.03), floorY + 0.12, -hd + 0.12},
			[3]float64{sx * (hw + 0.03), eaveY - 0.12, -hd * 0.45},
			0.10, 0.08,
		)
		b.AddBeam(mbrnSlotTrim,
			[3]float64{sx * (hw + 0.03), floorY + 0.12, +hd - 0.12},
			[3]float64{sx * (hw + 0.03), eaveY - 0.12, +hd * 0.45},
			0.10, 0.08,
		)
	}
	// Front & back eave tie beams
	for _, sz := range []float64{-1, 1} {
		b.AddBox(mbrnSlotTrim, 0, eaveY-0.05, sz*(hd+0.03), w+0.14, 0.14, 0.10, 0)
	}

	// 4. Front wooden door (+Z) with timber frame
	doorW := math.Min(1.15, w*0.30)
	doorH := math.Min(1.95, wallH*0.84)
	b.addXBracedDoor(mbrnSlotWall, mbrnSlotTrim, 0, floorY+0.02, floorY+doorH, hd+0.02, doorW, 0.10)

	// 5. Shuttered side ventilation windows on ±X walls
	winY := floorY + wallH*0.60
	for _, sx := range []float64{-1, 1} {
		for _, wz := range []float64{-hd * 0.42, +hd * 0.42} {
			b.AddBox(mbrnSlotAccent, sx*(hw+0.02), winY, wz, 0.05, 0.62, 0.56, 0)
			b.AddBox(mbrnSlotTrim, sx*(hw+0.04), winY+0.33, wz, 0.07, 0.07, 0.68, 0)
			b.AddBox(mbrnSlotTrim, sx*(hw+0.04), winY-0.33, wz, 0.07, 0.07, 0.68, 0)
			b.AddBox(mbrnSlotTrim, sx*(hw+0.04), winY, wz-0.30, 0.07, 0.62, 0.07, 0)
			b.AddBox(mbrnSlotTrim, sx*(hw+0.04), winY, wz+0.30, 0.07, 0.62, 0.07, 0)
		}
	}

	// 6. Front timber landing stoop & access stairs leading from Y = 0 up to floorY (+Z)
	stoopW := doorW + 0.55
	stoopD := 0.72
	stoopZ0 := hd
	stoopZ1 := hd + stoopD
	// Landing deck + two front corner support posts
	b.AddBox(mbrnSlotTrim, 0, floorY-0.08, 0.5*(stoopZ0+stoopZ1), stoopW, 0.16, stoopD, 0)
	for _, sx := range []float64{-1, 1} {
		b.AddBox(mbrnSlotTrim, sx*(stoopW*0.44), (floorY-0.12)*0.5, stoopZ1-0.08, 0.12, floorY-0.12, 0.12, 0)
	}
	// Stairs descending from stoopZ1 to stoopZ1 + stairRun
	steps := int(math.Round(floorY / 0.22))
	if steps < 3 {
		steps = 3
	}
	if steps > 7 {
		steps = 7
	}
	stairW := stoopW * 0.86
	treadD := 0.26
	stairRun := float64(steps) * treadD
	stepH := floorY / float64(steps)
	for s := 0; s < steps; s++ {
		sy := float64(steps-s)*stepH - 0.04
		sz := stoopZ1 + (float64(s)+0.5)*treadD
		b.AddBox(mbrnSlotTrim, 0, sy, sz, stairW, 0.06, treadD*0.95, 0)
	}
	// Twin sloped stair stringers and handrails
	for _, sx := range []float64{-1, 1} {
		rx := sx * (stairW*0.5 + 0.04)
		b.AddBeam(mbrnSlotTrim,
			[3]float64{rx, floorY - 0.08, stoopZ1},
			[3]float64{rx, 0.06, stoopZ1 + stairRun},
			0.08, 0.16,
		)
		// Bottom & top handrail newel posts + sloped handrail
		b.AddBox(mbrnSlotTrim, rx, 0.45, stoopZ1+stairRun-0.04, 0.08, 0.90, 0.08, 0)
		b.AddBox(mbrnSlotTrim, rx, floorY+0.42, stoopZ1-0.04, 0.08, 0.88, 0.08, 0)
		b.AddBeam(mbrnSlotTrim,
			[3]float64{rx, floorY + 0.84, stoopZ1 - 0.04},
			[3]float64{rx, 0.88, stoopZ1 + stairRun - 0.04},
			0.07, 0.07,
		)
	}

	// 7. Pitched gable roof with overhanging eaves, bargeboards, and ridge cap
	eaveOver := math.Min(0.55, w*0.12)
	gableOver := math.Min(0.55, d*0.09)
	roofThick := 0.13
	slope := (ridgeY - eaveY) / hw
	extX := hw + eaveOver
	extY := eaveY - slope*eaveOver
	rz0, rz1 := -hd-gableOver, +hd+gableOver

	b.addRoofSlab(mbrnSlotRoof, -extX, extY, 0, ridgeY, rz0, rz1, roofThick)
	b.addRoofSlab(mbrnSlotRoof, 0, ridgeY, +extX, extY, rz0, rz1, roofThick)
	// Ridge cap & front/back bargeboards
	b.AddBox(mbrnSlotTrim, 0, ridgeY+roofThick+0.03, 0, 0.18, 0.11, d+gableOver*2.0+0.06, 0)
	for _, sz := range []float64{-1, 1} {
		gz := sz * (hd + gableOver*0.65)
		b.AddBeam(mbrnSlotTrim, [3]float64{-extX, extY, gz}, [3]float64{0, ridgeY, gz}, 0.10, 0.10)
		b.AddBeam(mbrnSlotTrim, [3]float64{0, ridgeY, gz}, [3]float64{+extX, extY, gz}, 0.10, 0.10)
	}
}

// BuildMeshBarn constructs a procedural rural farmstead building scene model with clean UVs,
// outward unit normals, multi-material PBR slots, and grounding at Y = 0.
func BuildMeshBarn(opts MeshBarnOptions) (*scenemodel.Built, MeshBarnReport, error) {
	cfg, err := mbrnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBarnReport{}, err
	}
	rng := mbrnNewRNG(cfg.seed)
	b := &mbrnBuilder{}

	switch cfg.style {
	case MeshBarnGambrel:
		mbrnBuildGambrel(b, cfg, rng)
	case MeshBarnSilo:
		mbrnBuildSilo(b, cfg, rng)
	case MeshBarnStable:
		mbrnBuildStable(b, cfg, rng)
	case MeshBarnShed:
		mbrnBuildShed(b, cfg, rng)
	case MeshBarnGranary:
		mbrnBuildGranary(b, cfg, rng)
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
		return nil, MeshBarnReport{}, fmt.Errorf("gen mesh barn: style %q produced no geometry", cfg.style)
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

	slotSpecs := [mbrnSlotCount]struct {
		name      string
		baseColor math3d.Vec4
		roughness float32
		metallic  float32
	}{
		mbrnSlotWall: {
			name:      "barn_wall",
			baseColor: math3d.Vec4{X: cfg.wallLin[0], Y: cfg.wallLin[1], Z: cfg.wallLin[2], W: 1},
			roughness: cfg.palette.wallRough,
			metallic:  cfg.palette.wallMetal,
		},
		mbrnSlotRoof: {
			name:      "barn_roof",
			baseColor: math3d.Vec4{X: cfg.roofLin[0], Y: cfg.roofLin[1], Z: cfg.roofLin[2], W: 1},
			roughness: cfg.palette.roofRough,
			metallic:  cfg.palette.roofMetal,
		},
		mbrnSlotTrim: {
			name:      "barn_trim",
			baseColor: math3d.Vec4{X: cfg.trimLin[0], Y: cfg.trimLin[1], Z: cfg.trimLin[2], W: 1},
			roughness: cfg.palette.trimRough,
			metallic:  cfg.palette.trimMetal,
		},
		mbrnSlotAccent: {
			name:      "barn_accent",
			baseColor: math3d.Vec4{X: cfg.accLin[0], Y: cfg.accLin[1], Z: cfg.accLin[2], W: 1},
			roughness: cfg.palette.accRough,
			metallic:  cfg.palette.accMetal,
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

	for s := mbrnSlot(0); s < mbrnSlotCount; s++ {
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

	nodeName := "mesh_barn_" + string(cfg.style)
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBarnReport{}, err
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

	report := MeshBarnReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Silo:      cfg.silo,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: usedMats,
		MinY:      minY,
		MaxY:      maxY,
	}
	return built, report, nil
}

// WriteMeshBarnGLB generates a procedural rural farmstead building and writes it as a binary glTF (.glb) file.
func WriteMeshBarnGLB(outPath string, opts MeshBarnOptions) (MeshBarnReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshBarnReport{}, fmt.Errorf("gen mesh barn: output path is empty")
	}
	built, report, err := BuildMeshBarn(opts)
	if err != nil {
		return MeshBarnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBarnReport{}, fmt.Errorf("gen mesh barn: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBarnReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshBarnReport{}, err
	}
	report.Output = outPath
	return report, nil
}
