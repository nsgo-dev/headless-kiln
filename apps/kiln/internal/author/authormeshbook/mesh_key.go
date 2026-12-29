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
	mkeyDefaultStyle  = "skeleton"
	mkeyDefaultLength = 0.14
	mkeyDefaultTeeth  = 3
	mkeyMinTeeth      = 2
	mkeyMaxTeeth      = 6
	mkeyDefaultSeed   = int64(1)
)

// MeshKeyOptions configures BuildMeshKey and WriteMeshKeyGLB.
type MeshKeyOptions struct {
	Style       string  `json:"style,omitempty"`
	Length      float64 `json:"length,omitempty"`
	Teeth       int     `json:"teeth,omitempty"`
	Gem         bool    `json:"gem,omitempty"`
	GemSet      bool    `json:"-"`
	MetalColor  string  `json:"metalColor,omitempty"`
	AccentColor string  `json:"accentColor,omitempty"`
	Seed        int64   `json:"seed,omitempty"`
}

// DefaultMeshKeyOptions returns the default procedural key generation options.
func DefaultMeshKeyOptions() MeshKeyOptions {
	return MeshKeyOptions{
		Style:  mkeyDefaultStyle,
		Length: mkeyDefaultLength,
		Teeth:  mkeyDefaultTeeth,
		Gem:    false,
		Seed:   mkeyDefaultSeed,
	}
}

// MeshKeyReport summarizes geometry, submeshes, and world bounds of a generated key mesh.
type MeshKeyReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Teeth     int        `json:"teeth"`
	Gem       bool       `json:"gem"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mkeyStylePalette struct {
	metalHex        string
	accentHex       string
	metalMetallic   float32
	metalRoughness  float32
	accentEmissive  float32
	accentMetallic  float32
	accentRoughness float32
}

func mkeyPaletteForStyle(style string) mkeyStylePalette {
	switch style {
	case "ornate":
		return mkeyStylePalette{
			metalHex:        "#c9a24b",
			accentHex:       "#d92b4b",
			metalMetallic:   0.92,
			metalRoughness:  0.28,
			accentEmissive:  0.90,
			accentMetallic:  0.10,
			accentRoughness: 0.14,
		}
	case "modern":
		return mkeyStylePalette{
			metalHex:        "#c8b478",
			accentHex:       "#2e7dd1",
			metalMetallic:   0.88,
			metalRoughness:  0.32,
			accentEmissive:  0.75,
			accentMetallic:  0.12,
			accentRoughness: 0.18,
		}
	case "arcane":
		return mkeyStylePalette{
			metalHex:        "#a8b6cc",
			accentHex:       "#3ce8ff",
			metalMetallic:   0.90,
			metalRoughness:  0.22,
			accentEmissive:  1.20,
			accentMetallic:  0.08,
			accentRoughness: 0.12,
		}
	case "keycard":
		return mkeyStylePalette{
			metalHex:        "#2c3440",
			accentHex:       "#00e5ff",
			metalMetallic:   0.35,
			metalRoughness:  0.42,
			accentEmissive:  1.10,
			accentMetallic:  0.10,
			accentRoughness: 0.16,
		}
	default: // skeleton
		return mkeyStylePalette{
			metalHex:        "#4a4d52",
			accentHex:       "#e05228",
			metalMetallic:   0.85,
			metalRoughness:  0.48,
			accentEmissive:  0.85,
			accentMetallic:  0.10,
			accentRoughness: 0.16,
		}
	}
}

type mkeyResolvedOpts struct {
	style       string
	length      float64
	teeth       int
	gem         bool
	seed        int64
	metalColor  math3d.Vec4
	accentColor math3d.Vec4
	palette     mkeyStylePalette
}

func mkeyIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mkeyParseHexColor(label, raw string) (math3d.Vec4, error) {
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

func mkeyResolveOptions(opts MeshKeyOptions) (mkeyResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mkeyDefaultStyle
	}
	switch style {
	case "skeleton", "ornate", "modern", "arcane", "keycard":
	default:
		return mkeyResolvedOpts{}, fmt.Errorf("gen mesh key: unknown style %q (want skeleton, ornate, modern, arcane, or keycard)", opts.Style)
	}

	if !mkeyIsFinite(opts.Length) || opts.Length <= 0 {
		return mkeyResolvedOpts{}, fmt.Errorf("gen mesh key: length must be finite and > 0, got %v", opts.Length)
	}
	if opts.Teeth < mkeyMinTeeth || opts.Teeth > mkeyMaxTeeth {
		return mkeyResolvedOpts{}, fmt.Errorf("gen mesh key: teeth must be between %d and %d, got %d", mkeyMinTeeth, mkeyMaxTeeth, opts.Teeth)
	}

	gem := opts.Gem
	if !opts.GemSet && !opts.Gem && (style == "ornate" || style == "arcane") {
		gem = true
	}

	pal := mkeyPaletteForStyle(style)
	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = pal.metalHex
	}
	metalCol, err := mkeyParseHexColor("metal-color", metalHex)
	if err != nil {
		return mkeyResolvedOpts{}, err
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = pal.accentHex
	}
	accentCol, err := mkeyParseHexColor("accent-color", accentHex)
	if err != nil {
		return mkeyResolvedOpts{}, err
	}

	return mkeyResolvedOpts{
		style:       style,
		length:      opts.Length,
		teeth:       opts.Teeth,
		gem:         gem,
		seed:        opts.Seed,
		metalColor:  metalCol,
		accentColor: accentCol,
		palette:     pal,
	}, nil
}

// mkeyRNG is a deterministic splitmix64 PRNG for bit tooth profile variation.
type mkeyRNG struct {
	state uint64
}

func mkeyNewRNG(seed int64) *mkeyRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	return &mkeyRNG{state: s}
}

func (r *mkeyRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mkeyRNG) Float01() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mkeyRNG) FloatRange(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float01()
}

// mkeyBuilder accumulates indexed triangle geometry with outward unit normals and clean UVs.
type mkeyBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func mkeyNormalize3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 0, Z: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func (b *mkeyBuilder) AddVert(x, y, z float64, n math3d.Vec3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	b.nrm = append(b.nrm, n)
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mkeyBuilder) AddTriFlat(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	if nx*nx+ny*ny+nz*nz < 1e-24 {
		return
	}
	n := mkeyNormalize3(nx, ny, nz)
	i0 := b.AddVert(p0[0], p0[1], p0[2], n, uv0[0], uv0[1])
	i1 := b.AddVert(p1[0], p1[1], p1[2], n, uv1[0], uv1[1])
	i2 := b.AddVert(p2[0], p2[1], p2[2], n, uv2[0], uv2[1])
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mkeyBuilder) AddQuadFlat(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	if nx*nx+ny*ny+nz*nz < 1e-24 {
		return
	}
	n := mkeyNormalize3(nx, ny, nz)
	i0 := b.AddVert(p0[0], p0[1], p0[2], n, uv0[0], uv0[1])
	i1 := b.AddVert(p1[0], p1[1], p1[2], n, uv1[0], uv1[1])
	i2 := b.AddVert(p2[0], p2[1], p2[2], n, uv2[0], uv2[1])
	i3 := b.AddVert(p3[0], p3[1], p3[2], n, uv3[0], uv3[1])
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (b *mkeyBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	x0, x1 := cx-sx*0.5, cx+sx*0.5
	y0, y1 := cy-sy*0.5, cy+sy*0.5
	z0, z1 := cz-sz*0.5, cz+sz*0.5

	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	// +Z front
	b.AddQuadFlat([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, u00, u10, u11, u01)
	// -Z back
	b.AddQuadFlat([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, u00, u10, u11, u01)
	// +X right
	b.AddQuadFlat([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, u00, u10, u11, u01)
	// -X left
	b.AddQuadFlat([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, u00, u10, u11, u01)
	// +Y top
	b.AddQuadFlat([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, u00, u10, u11, u01)
	// -Y bottom
	b.AddQuadFlat([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, u00, u10, u11, u01)
}

// addCylinderX appends a tapered cylinder along the X axis from x0 to x1 (x1 > x0).
func (b *mkeyBuilder) AddCylinderX(x0, x1, cy, cz, r0, r1 float64, segs int, cap0, cap1 bool) {
	if x1 <= x0 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dx := x1 - x0
	dr := r0 - r1
	sl := math.Sqrt(dx*dx + dr*dr)
	nxSlope := dr / sl
	nrSlope := dx / sl

	// Side wall with smooth radial normals.
	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mkeyNormalize3(nxSlope, ca*nrSlope, sa*nrSlope)
		b.AddVert(x0, cy+r0*ca, cz+r0*sa, n, u, 0)
		b.AddVert(x1, cy+r1*ca, cz+r1*sa, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Cross((x1-x0,0,0), (0,-sin,cos)) = (0, -cos, -sin) -> invert order for outward (+cos, +sin).
		b.idx = append(b.idx, i0, i2, i1, i1, i2, i3)
	}

	if cap0 && r0 > 0 {
		n0 := math3d.Vec3{X: -1, Y: 0, Z: 0}
		cIdx := b.AddVert(x0, cy, cz, n0, 0.5, 0.5)
		ringBase := uint32(len(b.pos))
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVert(x0, cy+r0*ca, cz+r0*sa, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			// For -X normal, (cos, sin) -> (cos', sin') has +X cross, so reverse.
			b.idx = append(b.idx, cIdx, ringBase+uint32(next), ringBase+uint32(i))
		}
	}

	if cap1 && r1 > 0 {
		n1 := math3d.Vec3{X: 1, Y: 0, Z: 0}
		cIdx := b.AddVert(x1, cy, cz, n1, 0.5, 0.5)
		ringBase := uint32(len(b.pos))
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVert(x1, cy+r1*ca, cz+r1*sa, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.idx = append(b.idx, cIdx, ringBase+uint32(i), ringBase+uint32(next))
		}
	}
}

// addTorusZ appends a torus lying in the XY plane (hole axis along Z).
func (b *mkeyBuilder) AddTorusZ(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	base := uint32(len(b.pos))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + r*st
			pz := cz + minorR*sp
			n := mkeyNormalize3(cp*ct, cp*st, sp)
			b.AddVert(px, py, pz, n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			d := c + 1
			e := a + 1
			// dP/dtheta = (-st, ct, 0), dP/dphi = (-sp*ct, -sp*st, cp)
			// dP/dtheta x dP/dphi = (ct*cp, st*cp, sp) = outward normal.
			b.idx = append(b.idx, a, c, d, a, d, e)
		}
	}
}

// addTorusX appends a collar torus around the X axis (center circle in YZ plane).
func (b *mkeyBuilder) AddTorusX(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	base := uint32(len(b.pos))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + minorR*sp
			py := cy + r*ct
			pz := cz + r*st
			n := mkeyNormalize3(sp, cp*ct, cp*st)
			b.AddVert(px, py, pz, n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			d := c + 1
			e := a + 1
			// dP/dtheta = (0, -st, ct), dP/dphi = (cp, -sp*ct, -sp*st) -> cross = (sp, cp*ct, cp*st) = outward!
			b.idx = append(b.idx, a, c, d, a, d, e)
		}
	}
}

// addTwistedCollarX appends a fluted twisted collar along the X axis for ornate keys.
func (b *mkeyBuilder) addTwistedCollarX(x0, x1, cy, cz, baseR, ribAmp float64, ribs int, twistRad float64, radialSegs, lengthSegs int) {
	if x1 <= x0 || radialSegs < 6 || lengthSegs < 2 {
		return
	}
	// Compute grid of positions first so we can compute accurate outward normals.
	cols := radialSegs + 1
	rows := lengthSegs + 1
	pts := make([][3]float64, rows*cols)
	for iy := 0; iy <= lengthSegs; iy++ {
		v := float64(iy) / float64(lengthSegs)
		x := x0 + (x1-x0)*v
		// Taper smoothly at ends for collar silhouette.
		env := math.Sin(v * math.Pi)
		rEnv := baseR + ribAmp*0.35*env
		for ix := 0; ix <= radialSegs; ix++ {
			u := float64(ix) / float64(radialSegs)
			ang := u * 2 * math.Pi
			flute := ribAmp * env * math.Cos(float64(ribs)*ang+twistRad*v)
			r := rEnv + flute
			pts[iy*cols+ix] = [3]float64{x, cy + r*math.Cos(ang), cz + r*math.Sin(ang)}
		}
	}
	for iy := 0; iy < lengthSegs; iy++ {
		v0 := float64(iy) / float64(lengthSegs)
		v1 := float64(iy+1) / float64(lengthSegs)
		for ix := 0; ix < radialSegs; ix++ {
			u0 := float64(ix) / float64(radialSegs)
			u1 := float64(ix+1) / float64(radialSegs)
			p00 := pts[iy*cols+ix]
			p10 := pts[iy*cols+ix+1]
			p11 := pts[(iy+1)*cols+ix+1]
			p01 := pts[(iy+1)*cols+ix]
			// Winding: (p10-p00) is +theta, (p01-p00) is +X; (+theta) x (+X) = outward radial!
			b.AddQuadFlat(p00, p10, p11, p01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
}

// addPolygonRingZ extrudes a hollow 2D ring between outerPts and innerPts (both CCW, same length) from z0 to z1.
func (b *mkeyBuilder) addPolygonRingZ(z0, z1 float64, outerPts, innerPts [][2]float64) {
	n := len(outerPts)
	if n < 3 || len(innerPts) != n || z1 <= z0 {
		return
	}
	// Compute bounding box for clean planar UVs.
	minX, minY := outerPts[0][0], outerPts[0][1]
	maxX, maxY := minX, minY
	for _, p := range outerPts {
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
	spanX := math.Max(maxX-minX, 1e-6)
	spanY := math.Max(maxY-minY, 1e-6)
	uvOf := func(p [2]float64) [2]float64 {
		return [2]float64{(p[0] - minX) / spanX, (p[1] - minY) / spanY}
	}

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		o0, o1 := outerPts[i], outerPts[j]
		in0, in1 := innerPts[i], innerPts[j]

		// Front (+Z) face: in0 -> o0 -> o1 -> in1 (CCW viewed from +Z).
		b.AddQuadFlat(
			[3]float64{in0[0], in0[1], z1},
			[3]float64{o0[0], o0[1], z1},
			[3]float64{o1[0], o1[1], z1},
			[3]float64{in1[0], in1[1], z1},
			uvOf(in0), uvOf(o0), uvOf(o1), uvOf(in1),
		)
		// Back (-Z) face: o0 -> in0 -> in1 -> o1 (CCW viewed from -Z).
		b.AddQuadFlat(
			[3]float64{o0[0], o0[1], z0},
			[3]float64{in0[0], in0[1], z0},
			[3]float64{in1[0], in1[1], z0},
			[3]float64{o1[0], o1[1], z0},
			uvOf(o0), uvOf(in0), uvOf(in1), uvOf(o1),
		)
		// Outer perimeter wall (outward normal).
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)
		b.AddQuadFlat(
			[3]float64{o0[0], o0[1], z0},
			[3]float64{o1[0], o1[1], z0},
			[3]float64{o1[0], o1[1], z1},
			[3]float64{o0[0], o0[1], z1},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1},
		)
		// Inner hole wall (normal pointing into the hole).
		b.AddQuadFlat(
			[3]float64{in1[0], in1[1], z0},
			[3]float64{in0[0], in0[1], z0},
			[3]float64{in0[0], in0[1], z1},
			[3]float64{in1[0], in1[1], z1},
			[2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1},
		)
	}
}

// addExtrudedConvexZ extrudes a star-shaped CCW 2D polygon from z0 to z1 with optional Z-cap chamfer.
func (b *mkeyBuilder) addExtrudedConvexZ(pts [][2]float64, cx, cy, z0, z1, bevel float64) {
	n := len(pts)
	if n < 3 || z1 <= z0 {
		return
	}
	minX, minY := pts[0][0], pts[0][1]
	maxX, maxY := minX, minY
	for _, p := range pts {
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
	spanX := math.Max(maxX-minX, 1e-6)
	spanY := math.Max(maxY-minY, 1e-6)
	uvOf := func(p [2]float64) [2]float64 {
		return [2]float64{(p[0] - minX) / spanX, (p[1] - minY) / spanY}
	}
	cUV := uvOf([2]float64{cx, cy})

	maxBevel := (z1 - z0) * 0.35
	if bevel > maxBevel {
		bevel = maxBevel
	}
	if bevel < 1e-7 {
		// Straight extrusion.
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			p0, p1 := pts[i], pts[j]
			// +Z cap
			b.AddTriFlat([3]float64{cx, cy, z1}, [3]float64{p0[0], p0[1], z1}, [3]float64{p1[0], p1[1], z1}, cUV, uvOf(p0), uvOf(p1))
			// -Z cap
			b.AddTriFlat([3]float64{cx, cy, z0}, [3]float64{p1[0], p1[1], z0}, [3]float64{p0[0], p0[1], z0}, cUV, uvOf(p1), uvOf(p0))
			// Side wall
			u0 := float64(i) / float64(n)
			u1 := float64(i+1) / float64(n)
			b.AddQuadFlat(
				[3]float64{p0[0], p0[1], z0},
				[3]float64{p1[0], p1[1], z0},
				[3]float64{p1[0], p1[1], z1},
				[3]float64{p0[0], p0[1], z1},
				[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1},
			)
		}
		return
	}

	// Inset cap points slightly toward centroid for clean chamfered edges.
	inset := make([][2]float64, n)
	for i, p := range pts {
		dx, dy := p[0]-cx, p[1]-cy
		dist := math.Sqrt(dx*dx + dy*dy)
		if dist > bevel*1.5 {
			scale := (dist - bevel) / dist
			inset[i] = [2]float64{cx + dx*scale, cy + dy*scale}
		} else {
			inset[i] = [2]float64{cx + dx*0.7, cy + dy*0.7}
		}
	}
	zb0 := z0 + bevel
	zb1 := z1 - bevel
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0, p1 := pts[i], pts[j]
		q0, q1 := inset[i], inset[j]
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)

		// +Z cap
		b.AddTriFlat([3]float64{cx, cy, z1}, [3]float64{q0[0], q0[1], z1}, [3]float64{q1[0], q1[1], z1}, cUV, uvOf(q0), uvOf(q1))
		// +Z bevel strip
		b.AddQuadFlat(
			[3]float64{p0[0], p0[1], zb1},
			[3]float64{p1[0], p1[1], zb1},
			[3]float64{q1[0], q1[1], z1},
			[3]float64{q0[0], q0[1], z1},
			[2]float64{u0, 0.75}, [2]float64{u1, 0.75}, [2]float64{u1, 1}, [2]float64{u0, 1},
		)
		// Main side band
		b.AddQuadFlat(
			[3]float64{p0[0], p0[1], zb0},
			[3]float64{p1[0], p1[1], zb0},
			[3]float64{p1[0], p1[1], zb1},
			[3]float64{p0[0], p0[1], zb1},
			[2]float64{u0, 0.25}, [2]float64{u1, 0.25}, [2]float64{u1, 0.75}, [2]float64{u0, 0.75},
		)
		// -Z bevel strip
		b.AddQuadFlat(
			[3]float64{q0[0], q0[1], z0},
			[3]float64{q1[0], q1[1], z0},
			[3]float64{p1[0], p1[1], zb0},
			[3]float64{p0[0], p0[1], zb0},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 0.25}, [2]float64{u0, 0.25},
		)
		// -Z cap
		b.AddTriFlat([3]float64{cx, cy, z0}, [3]float64{q1[0], q1[1], z0}, [3]float64{q0[0], q0[1], z0}, cUV, uvOf(q1), uvOf(q0))
	}
}

// addFacetedGem appends a crisp brilliant-cut / bipyramid faceted gem centered at (cx, cy, cz).
func (b *mkeyBuilder) addFacetedGem(cx, cy, cz, rx, ry, rz float64, facets int) {
	if facets < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	girdle := make([][2]float64, facets)
	table := make([][2]float64, facets)
	for i := 0; i < facets; i++ {
		ang := float64(i) * 2 * math.Pi / float64(facets)
		ca, sa := math.Cos(ang), math.Sin(ang)
		girdle[i] = [2]float64{cx + rx*ca, cy + ry*sa}
		table[i] = [2]float64{cx + rx*0.52*ca, cy + ry*0.52*sa}
	}
	zFrontTable := cz + rz
	zFrontGirdle := cz + rz*0.28
	zBackGirdle := cz - rz*0.28
	zBackTable := cz - rz

	for i := 0; i < facets; i++ {
		j := (i + 1) % facets
		u0 := float64(i) / float64(facets)
		u1 := float64(i+1) / float64(facets)

		// Front table center fan (+Z).
		b.AddTriFlat(
			[3]float64{cx, cy, zFrontTable},
			[3]float64{table[i][0], table[i][1], zFrontTable},
			[3]float64{table[j][0], table[j][1], zFrontTable},
			[2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1},
		)
		// Front crown bevel.
		b.AddQuadFlat(
			[3]float64{girdle[i][0], girdle[i][1], zFrontGirdle},
			[3]float64{girdle[j][0], girdle[j][1], zFrontGirdle},
			[3]float64{table[j][0], table[j][1], zFrontTable},
			[3]float64{table[i][0], table[i][1], zFrontTable},
			[2]float64{u0, 0.65}, [2]float64{u1, 0.65}, [2]float64{u1, 0.9}, [2]float64{u0, 0.9},
		)
		// Girdle band.
		b.AddQuadFlat(
			[3]float64{girdle[i][0], girdle[i][1], zBackGirdle},
			[3]float64{girdle[j][0], girdle[j][1], zBackGirdle},
			[3]float64{girdle[j][0], girdle[j][1], zFrontGirdle},
			[3]float64{girdle[i][0], girdle[i][1], zFrontGirdle},
			[2]float64{u0, 0.35}, [2]float64{u1, 0.35}, [2]float64{u1, 0.65}, [2]float64{u0, 0.65},
		)
		// Back crown bevel.
		b.AddQuadFlat(
			[3]float64{table[i][0], table[i][1], zBackTable},
			[3]float64{table[j][0], table[j][1], zBackTable},
			[3]float64{girdle[j][0], girdle[j][1], zBackGirdle},
			[3]float64{girdle[i][0], girdle[i][1], zBackGirdle},
			[2]float64{u0, 0.1}, [2]float64{u1, 0.1}, [2]float64{u1, 0.35}, [2]float64{u0, 0.35},
		)
		// Back table center fan (-Z).
		b.AddTriFlat(
			[3]float64{cx, cy, zBackTable},
			[3]float64{table[j][0], table[j][1], zBackTable},
			[3]float64{table[i][0], table[i][1], zBackTable},
			[2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0},
		)
	}
}

// --- Style builders ---

func mkeyBuildSkeleton(metal, accent *mkeyBuilder, o mkeyResolvedOpts, rng *mkeyRNG) {
	L := o.length
	// Bow centered near x = 0.175*L, shaft from 0.33*L to 0.985*L.
	bowMajor := L * 0.145
	bowMinor := L * 0.026
	bowCX := bowMajor + bowMinor
	shaftR := L * 0.027
	shaftStart := bowCX + bowMajor - bowMinor*0.35
	shaftEnd := L - shaftR*0.6

	// Circular forged bow loop.
	metal.AddTorusZ(bowCX, 0, 0, bowMajor, bowMinor, 24, 12)
	// Decorative apex nib at -X tip of bow.
	metal.AddTorusZ(bowMinor*0.55, 0, 0, bowMinor*0.45, bowMinor*0.35, 10, 8)

	// Turned collar rings along the neck.
	collarX1 := shaftStart + L*0.035
	collarX2 := shaftStart + L*0.085
	collarX3 := shaftEnd - L*0.26
	metal.AddTorusX(collarX1, 0, 0, shaftR*1.25, shaftR*0.55, 16, 10)
	metal.AddTorusX(collarX2, 0, 0, shaftR*1.12, shaftR*0.42, 16, 10)
	metal.AddTorusX(collarX3, 0, 0, shaftR*1.08, shaftR*0.36, 16, 10)

	// Cylindrical shaft + tapered tip cap.
	metal.AddCylinderX(shaftStart, shaftEnd, 0, 0, shaftR, shaftR*0.92, 16, true, false)
	metal.AddCylinderX(shaftEnd, L, 0, 0, shaftR*0.92, shaftR*0.25, 16, false, true)

	// Warded bit below (-Y) near the +X end.
	bitStart := shaftEnd - L*0.23
	bitEnd := shaftEnd - L*0.03
	bitW := bitEnd - bitStart
	bitThick := shaftR * 1.15
	bitBaseH := L * 0.042
	// Solid spine of bit hanging from shaft.
	metal.AddBox((bitStart+bitEnd)*0.5, -shaftR*0.7-bitBaseH*0.5, 0, bitW, bitBaseH, bitThick)

	// Teeth with deterministic lengths and warded notches.
	nTeeth := o.teeth
	slotPitch := bitW / float64(nTeeth)
	toothW := slotPitch * 0.62
	for i := 0; i < nTeeth; i++ {
		tx := bitStart + (float64(i)+0.5)*slotPitch
		depthFactor := rng.FloatRange(0.55, 1.0)
		// Keep outer teeth taller for authentic skeleton key silhouette.
		if i == 0 || i == nTeeth-1 {
			depthFactor = math.Max(depthFactor, 0.82)
		}
		th := L * 0.115 * depthFactor
		ty := -shaftR*0.7 - bitBaseH - th*0.5
		metal.AddBox(tx, ty, 0, toothW, th, bitThick*0.92)
		// Small warded foot barb on alternating teeth.
		if i%2 == 0 {
			metal.AddBox(tx, ty-th*0.32, 0, toothW*1.32, th*0.22, bitThick*0.96)
		}
	}

	if o.gem {
		// Cross-bars and bezel holding a glowing gem at the center of the bow.
		barT := bowMinor * 0.45
		metal.AddBox(bowCX, 0, 0, bowMajor*1.85, barT, barT)
		metal.AddBox(bowCX, 0, 0, barT, bowMajor*1.85, barT)
		metal.AddTorusZ(bowCX, 0, 0, bowMajor*0.42, bowMinor*0.45, 16, 8)
		accent.addFacetedGem(bowCX, 0, 0, bowMajor*0.36, bowMajor*0.36, bowMinor*1.35, 8)
	}
}

func mkeyBuildOrnate(metal, accent *mkeyBuilder, o mkeyResolvedOpts, rng *mkeyRNG) {
	L := o.length
	// Quatrefoil cathedral bow centered around bowCX.
	bowCX := L * 0.21
	lobeOffset := L * 0.105
	lobeMajor := L * 0.082
	lobeMinor := L * 0.022

	// 4 overlapping quatrefoil torus lobes.
	metal.AddTorusZ(bowCX-lobeOffset, 0, 0, lobeMajor, lobeMinor, 20, 10)
	metal.AddTorusZ(bowCX+lobeOffset*0.82, 0, 0, lobeMajor*0.88, lobeMinor, 20, 10)
	metal.AddTorusZ(bowCX, lobeOffset, 0, lobeMajor, lobeMinor, 20, 10)
	metal.AddTorusZ(bowCX, -lobeOffset, 0, lobeMajor, lobeMinor, 20, 10)

	// Central jewel bezel ring.
	bezelR := L * 0.068
	metal.AddTorusZ(bowCX, 0, 0, bezelR, lobeMinor*0.95, 20, 10)

	// Crown finial at the far -X apex.
	finialStart := 0.0
	finialEnd := bowCX - lobeOffset - lobeMajor + lobeMinor*0.5
	if finialEnd > finialStart+L*0.01 {
		metal.AddCylinderX(finialStart, finialEnd, 0, 0, L*0.006, lobeMinor*0.75, 10, true, true)
	}

	// Twisted fluted collar at shaft neck.
	shaftR := L * 0.026
	neckStart := bowCX + lobeOffset*0.82 + lobeMajor*0.72
	neckEnd := neckStart + L*0.11
	metal.AddTorusX(neckStart, 0, 0, shaftR*1.32, shaftR*0.48, 16, 10)
	metal.addTwistedCollarX(neckStart, neckEnd, 0, 0, shaftR*1.12, shaftR*0.28, 6, math.Pi*1.5, 24, 12)
	metal.AddTorusX(neckEnd, 0, 0, shaftR*1.28, shaftR*0.46, 16, 10)

	// Shaft with mid-ring and spear-tip finial at +X.
	tipStart := L - L*0.055
	metal.AddCylinderX(neckEnd, tipStart, 0, 0, shaftR, shaftR*0.90, 16, true, false)
	metal.AddTorusX((neckEnd+tipStart)*0.52, 0, 0, shaftR*1.18, shaftR*0.34, 16, 8)
	metal.AddTorusX(tipStart, 0, 0, shaftR*1.15, shaftR*0.36, 16, 8)
	metal.AddCylinderX(tipStart, L, 0, 0, shaftR*0.90, L*0.005, 16, false, true)

	// Intricate symmetric warded bit (-Y) + ornate counter-spur (+Y).
	bitStart := tipStart - L*0.24
	bitEnd := tipStart - L*0.025
	bitW := bitEnd - bitStart
	bitThick := shaftR * 1.1
	barH := L * 0.032

	// Upper and lower warded crossbars.
	metal.AddBox((bitStart+bitEnd)*0.5, -shaftR*0.75-barH*0.5, 0, bitW, barH, bitThick)
	metal.AddBox((bitStart+bitEnd)*0.5, -shaftR*0.75-L*0.095, 0, bitW*0.86, barH*0.72, bitThick*0.88)

	// Symmetric teeth profiles driven by seed.
	nTeeth := o.teeth
	depths := make([]float64, nTeeth)
	for i := 0; i < (nTeeth+1)/2; i++ {
		d := rng.FloatRange(0.62, 1.0)
		if i == 0 {
			d = math.Max(d, 0.85)
		}
		depths[i] = d
		depths[nTeeth-1-i] = d
	}
	slotPitch := bitW / float64(nTeeth)
	toothW := slotPitch * 0.56
	for i := 0; i < nTeeth; i++ {
		tx := bitStart + (float64(i)+0.5)*slotPitch
		th := L * 0.135 * depths[i]
		ty := -shaftR*0.75 - barH - th*0.5
		metal.AddBox(tx, ty, 0, toothW, th, bitThick*0.92)
		metal.AddBox(tx, ty-th*0.42, 0, toothW*1.35, barH*0.55, bitThick)
	}

	// Matching smaller upper crest (+Y) above the bit.
	metal.AddBox((bitStart+bitEnd)*0.5, shaftR*0.75+L*0.022, 0, bitW*0.65, L*0.044, bitThick*0.85)

	if o.gem {
		// Faceted glowing centerpiece gem inside the cathedral bow bezel.
		accent.addFacetedGem(bowCX, 0, 0, bezelR*0.82, bezelR*0.82, lobeMinor*1.55, 8)
	}
}

func mkeyBuildModern(metal, accent *mkeyBuilder, o mkeyResolvedOpts, rng *mkeyRNG) {
	L := o.length
	// Flat pin-tumbler key: hexagonal bow with key-ring hole, grooved blade, bitting teeth.
	bowRX := L * 0.185
	bowRY := L * 0.165
	bowCX := bowRX
	thick := L * 0.028
	z0, z1 := -thick*0.5, thick*0.5

	// Hexagonal bow with circular-ish 12-vertex ring hole (use 12 vertices on both outer hex-chamfered and inner hole).
	outerPts := make([][2]float64, 12)
	innerPts := make([][2]float64, 12)
	holeCX := bowCX - bowRX*0.32
	holeR := bowRY * 0.34
	hexVerts := [6][2]float64{
		{bowCX + bowRX, 0},
		{bowCX + bowRX*0.52, bowRY},
		{bowCX - bowRX*0.58, bowRY},
		{bowCX - bowRX, 0},
		{bowCX - bowRX*0.58, -bowRY},
		{bowCX + bowRX*0.52, -bowRY},
	}
	for i := 0; i < 6; i++ {
		a := hexVerts[i]
		b := hexVerts[(i+1)%6]
		outerPts[i*2] = a
		outerPts[i*2+1] = [2]float64{(a[0] + b[0]) * 0.5, (a[1] + b[1]) * 0.5}
	}
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2 * math.Pi / 12.0
		innerPts[i] = [2]float64{holeCX + holeR*math.Cos(ang), holeR * math.Sin(ang)}
	}
	metal.addPolygonRingZ(z0, z1, outerPts, innerPts)

	// Shoulder stop tabs where bow meets blade.
	bladeStart := bowCX + bowRX*0.88
	bladeEnd := L - L*0.045
	bladeSpineH := L * 0.052
	bladeCenterY := L * 0.020
	metal.AddBox(bladeStart+L*0.015, bladeCenterY, 0, L*0.032, bladeSpineH*2.2, thick*1.08)

	// Main blade spine + longitudinal keyway milling ribs on both +/-Z faces.
	bladeLen := bladeEnd - bladeStart
	metal.AddBox(bladeStart+bladeLen*0.5, bladeCenterY, 0, bladeLen, bladeSpineH, thick*0.72)
	// Upper and lower raised milling rails creating a recessed center groove on both sides.
	railH := bladeSpineH * 0.28
	metal.AddBox(bladeStart+bladeLen*0.5, bladeCenterY+bladeSpineH*0.34, 0, bladeLen*0.96, railH, thick*0.98)
	metal.AddBox(bladeStart+bladeLen*0.5, bladeCenterY-bladeSpineH*0.34, 0, bladeLen*0.96, railH, thick*0.98)

	// Tapered insertion tip at +X.
	tipPts := [][2]float64{
		{bladeEnd, bladeCenterY - bladeSpineH*0.5},
		{L, bladeCenterY - bladeSpineH*0.18},
		{L, bladeCenterY + bladeSpineH*0.26},
		{bladeEnd, bladeCenterY + bladeSpineH*0.5},
	}
	metal.addExtrudedConvexZ(tipPts, (bladeEnd+L)*0.5, bladeCenterY, -thick*0.36, thick*0.36, thick*0.08)

	// Deterministic pin-tumbler bitting teeth along the -Y edge of the blade.
	nTeeth := o.teeth
	cutStart := bladeStart + L*0.06
	cutEnd := bladeEnd - L*0.02
	cutSpan := cutEnd - cutStart
	toothPitch := cutSpan / float64(nTeeth)
	baseY := bladeCenterY - bladeSpineH*0.5
	for i := 0; i < nTeeth; i++ {
		x0 := cutStart + float64(i)*toothPitch
		x1 := x0 + toothPitch
		// Discrete pin-tumbler depths (levels 1..5).
		level := 1 + int(rng.Float01()*4.999)
		th := L * (0.012 + 0.0085*float64(level))
		// Trapezoidal tooth profile for realistic key bitting ramps.
		tPts := [][2]float64{
			{x0 + toothPitch*0.06, baseY + L*0.003},
			{x0 + toothPitch*0.26, baseY - th},
			{x1 - toothPitch*0.26, baseY - th},
			{x1 - toothPitch*0.06, baseY + L*0.003},
		}
		// Reverse to CCW: bottom-left -> bottom-right -> top-right -> top-left.
		ccw := [][2]float64{tPts[1], tPts[2], tPts[3], tPts[0]}
		metal.addExtrudedConvexZ(ccw, (x0+x1)*0.5, baseY-th*0.45, -thick*0.36, thick*0.36, thick*0.05)
	}

	if o.gem {
		// Small glowing RFID/transponder jewel inset on the bow head.
		accent.addFacetedGem(bowCX+bowRX*0.32, 0, 0, bowRX*0.18, bowRY*0.22, thick*0.72, 6)
	}
}

func mkeyBuildArcane(metal, accent *mkeyBuilder, o mkeyResolvedOpts, rng *mkeyRNG) {
	L := o.length
	// Geometric diamond bow centered at bowCX.
	bowRX := L * 0.19
	bowRY := L * 0.175
	bowCX := bowRX
	bowThick := L * 0.036
	z0, z1 := -bowThick*0.5, bowThick*0.5

	// 8-point faceted diamond frame (outer & inner loops).
	outerDiamond := [][2]float64{
		{bowCX + bowRX, 0},
		{bowCX + bowRX*0.42, bowRY * 0.42},
		{bowCX, bowRY},
		{bowCX - bowRX*0.42, bowRY * 0.42},
		{bowCX - bowRX, 0},
		{bowCX - bowRX*0.42, -bowRY * 0.42},
		{bowCX, -bowRY},
		{bowCX + bowRX*0.42, -bowRY * 0.42},
	}
	innerDiamond := make([][2]float64, len(outerDiamond))
	for i, p := range outerDiamond {
		innerDiamond[i] = [2]float64{
			bowCX + (p[0]-bowCX)*0.64,
			p[1] * 0.64,
		}
	}
	metal.addPolygonRingZ(z0, z1, outerDiamond, innerDiamond)

	// 4 small beveled arcane wing prongs flanking the diamond bow.
	wingS := L * 0.026
	for _, signY := range []float64{-1, 1} {
		metal.AddBox(bowCX-bowRX*0.58, signY*bowRY*0.64, 0, wingS*1.5, wingS*0.55, bowThick*0.75)
		metal.AddBox(bowCX+bowRX*0.58, signY*bowRY*0.64, 0, wingS*1.5, wingS*0.55, bowThick*0.75)
	}

	// Faceted octagonal shaft with stepped arcane collars.
	shaftR := L * 0.024
	shaftStart := bowCX + bowRX*0.86
	shaftEnd := L - L*0.045
	metal.AddCylinderX(shaftStart, shaftStart+L*0.04, 0, 0, shaftR*1.45, shaftR*1.15, 8, true, false)
	metal.AddCylinderX(shaftStart+L*0.04, shaftEnd, 0, 0, shaftR, shaftR*0.88, 8, false, false)
	metal.AddCylinderX(shaftEnd, L, 0, 0, shaftR*0.88, L*0.004, 8, false, true)
	// Mid-shaft hexagonal collar ring.
	metal.AddCylinderX(shaftStart+L*0.18, shaftStart+L*0.215, 0, 0, shaftR*1.32, shaftR*1.32, 6, true, true)

	// Split twin-prong bit (+Y and -Y forked warded blades) near +X.
	bitStart := shaftEnd - L*0.22
	bitEnd := shaftEnd - L*0.02
	bitW := bitEnd - bitStart
	bitThick := shaftR * 0.95
	nTeeth := o.teeth
	slotPitch := bitW / float64(nTeeth)
	toothW := slotPitch * 0.54

	// Twin spine rails above and below the shaft.
	for _, signY := range []float64{-1, 1} {
		metal.AddBox((bitStart+bitEnd)*0.5, signY*(shaftR*0.85+L*0.018), 0, bitW, L*0.032, bitThick)
	}
	for i := 0; i < nTeeth; i++ {
		tx := bitStart + (float64(i)+0.5)*slotPitch
		dLow := rng.FloatRange(0.55, 1.0)
		dHigh := rng.FloatRange(0.45, 0.85)
		// Lower prong tooth (-Y).
		hLow := L * 0.11 * dLow
		metal.AddBox(tx, -shaftR*0.85-L*0.034-hLow*0.5, 0, toothW, hLow, bitThick*0.92)
		// Upper prong tooth (+Y), slightly shorter for asymmetric arcane silhouette.
		hHigh := L * 0.075 * dHigh
		metal.AddBox(tx, shaftR*0.85+L*0.034+hHigh*0.5, 0, toothW*0.92, hHigh, bitThick*0.88)
	}

	// Emissive runic inlay strip along the shaft center.
	accent.AddBox((shaftStart+shaftEnd)*0.52, 0, 0, (shaftEnd-shaftStart)*0.45, shaftR*0.42, shaftR*2.05)

	if o.gem {
		// Floating elongated crystal core suspended inside the diamond bow.
		accent.addFacetedGem(bowCX, 0, 0, bowRX*0.38, bowRY*0.42, bowThick*0.92, 6)
	}
}

func mkeyBuildKeycard(metal, accent, chip *mkeyBuilder, o mkeyResolvedOpts, rng *mkeyRNG) {
	L := o.length
	H := L * 0.62
	T := L * 0.068
	z0, z1 := -T*0.5, T*0.5

	// Chamfered sci-fi access card body with grip notch cut on +X/+Y corner.
	ch := L * 0.055
	gripCutX := L * 0.14
	gripCutY := H * 0.20
	cardPts := [][2]float64{
		{ch, -H * 0.5},
		{L - ch, -H * 0.5},
		{L, -H*0.5 + ch},
		{L, H*0.5 - gripCutY},
		{L - gripCutX, H * 0.5},
		{ch, H * 0.5},
		{0, H*0.5 - ch},
		{0, -H*0.5 + ch},
	}
	metal.addExtrudedConvexZ(cardPts, L*0.48, 0, z0, z1, T*0.24)

	// Lanyard eyelet bezel ring near the -X edge.
	eyeCX := L * 0.11
	eyeCY := 0.0
	eyeOuter := H * 0.14
	eyeInner := H * 0.075
	eyeOutPts := make([][2]float64, 14)
	eyeInPts := make([][2]float64, 14)
	for i := 0; i < 14; i++ {
		ang := float64(i) * 2 * math.Pi / 14.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		eyeOutPts[i] = [2]float64{eyeCX + eyeOuter*ca, eyeCY + eyeOuter*sa}
		eyeInPts[i] = [2]float64{eyeCX + eyeInner*ca, eyeCY + eyeInner*sa}
	}
	metal.addPolygonRingZ(-T*0.56, T*0.56, eyeOutPts, eyeInPts)

	// Metallic smart-chip contact pad (3x2 contact tiles) on front (+Z) face.
	chipCX := L * 0.34
	chipCY := H * 0.06
	chipW := L * 0.19
	chipH := H * 0.28
	chipZ := z1 + T*0.09
	chip.AddBox(chipCX, chipCY, z1+T*0.03, chipW, chipH, T*0.07)
	tileW := chipW * 0.27
	tileH := chipH * 0.40
	for r := 0; r < 2; r++ {
		for c := 0; c < 3; c++ {
			tx := chipCX + (float64(c)-1.0)*chipW*0.32
			ty := chipCY + (float64(r)-0.5)*chipH*0.48
			chip.AddBox(tx, ty, chipZ, tileW, tileH, T*0.06)
		}
	}

	// Glowing access-tier stripe along the lower front & back faces.
	stripeY := -H * 0.27
	stripeW := L * 0.72
	stripeH := H * 0.11
	accent.AddBox(L*0.54, stripeY, z1+T*0.04, stripeW, stripeH, T*0.08)
	accent.AddBox(L*0.54, stripeY, z0-T*0.04, stripeW, stripeH, T*0.08)

	// Deterministic encoded security pips / barcode notches along the upper +X side (uses teeth & seed).
	nTeeth := o.teeth
	pipStart := L * 0.52
	pipEnd := L * 0.82
	pipPitch := (pipEnd - pipStart) / float64(nTeeth)
	for i := 0; i < nTeeth; i++ {
		px := pipStart + (float64(i)+0.5)*pipPitch
		scale := rng.FloatRange(0.55, 1.0)
		ph := H * 0.18 * scale
		accent.AddBox(px, H*0.18, z1+T*0.04, pipPitch*0.55, ph, T*0.07)
	}

	if o.gem {
		// Illuminated status crystal beacon near the upper-left corner.
		accent.addFacetedGem(L*0.16, H*0.30, z1+T*0.08, L*0.036, L*0.036, T*0.38, 6)
	}
}

func mkeyCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

// BuildMeshKey constructs a procedural quest-item key mesh centered at (0, 0, 0).
func BuildMeshKey(opts MeshKeyOptions) (*scenemodel.Built, MeshKeyReport, error) {
	o, err := mkeyResolveOptions(opts)
	if err != nil {
		return nil, MeshKeyReport{}, err
	}

	rng := mkeyNewRNG(o.seed)
	metalB := &mkeyBuilder{}
	accentB := &mkeyBuilder{}
	chipB := &mkeyBuilder{}

	switch o.style {
	case "skeleton":
		mkeyBuildSkeleton(metalB, accentB, o, rng)
	case "ornate":
		mkeyBuildOrnate(metalB, accentB, o, rng)
	case "modern":
		mkeyBuildModern(metalB, accentB, o, rng)
	case "arcane":
		mkeyBuildArcane(metalB, accentB, o, rng)
	case "keycard":
		mkeyBuildKeycard(metalB, accentB, chipB, o, rng)
	}

	type mkeySlot struct {
		name      string
		builder   *mkeyBuilder
		color     math3d.Vec4
		metallic  float32
		roughness float32
		emissive  math3d.Vec3
	}

	slots := []mkeySlot{
		{
			name:      "key_metal",
			builder:   metalB,
			color:     o.metalColor,
			metallic:  o.palette.metalMetallic,
			roughness: o.palette.metalRoughness,
		},
	}
	if len(accentB.pos) > 0 && len(accentB.idx) > 0 {
		em := o.palette.accentEmissive
		slots = append(slots, mkeySlot{
			name:      "key_accent",
			builder:   accentB,
			color:     o.accentColor,
			metallic:  o.palette.accentMetallic,
			roughness: o.palette.accentRoughness,
			emissive: math3d.Vec3{
				X: o.accentColor.X * em,
				Y: o.accentColor.Y * em,
				Z: o.accentColor.Z * em,
			},
		})
	}
	if len(chipB.pos) > 0 && len(chipB.idx) > 0 {
		chipCol, _ := mkeyParseHexColor("chip", "#d4af37")
		slots = append(slots, mkeySlot{
			name:      "key_chip",
			builder:   chipB,
			color:     chipCol,
			metallic:  0.92,
			roughness: 0.25,
		})
	}

	// Compute raw bounds across all slots and center at (0, 0, 0).
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sl := range slots {
		for _, p := range sl.builder.pos {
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

	cx := (bMin[0] + bMax[0]) * 0.5
	cy := (bMin[1] + bMax[1]) * 0.5
	cz := (bMin[2] + bMax[2]) * 0.5

	// Uniformly normalize X span to exact o.length if slightly off due to discretization.
	rawSpanX := bMax[0] - bMin[0]
	scale := 1.0
	if rawSpanX > 1e-9 && math.Abs(rawSpanX-o.length) > 1e-7 {
		scale = o.length / rawSpanX
	}

	finalMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	finalMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	parts := make([]scenemodel.Part, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	for i, sl := range slots {
		for vi := range sl.builder.pos {
			p := sl.builder.pos[vi]
			nx := (float64(p.X) - cx) * scale
			ny := (float64(p.Y) - cy) * scale
			nz := (float64(p.Z) - cz) * scale
			sl.builder.pos[vi] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			if nx < finalMin[0] {
				finalMin[0] = nx
			}
			if ny < finalMin[1] {
				finalMin[1] = ny
			}
			if nz < finalMin[2] {
				finalMin[2] = nz
			}
			if nx > finalMax[0] {
				finalMax[0] = nx
			}
			if ny > finalMax[1] {
				finalMax[1] = ny
			}
			if nz > finalMax[2] {
				finalMax[2] = nz
			}
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     uint32(i),
			MaterialID: uint32(i),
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
		finalMin[axis] = mkeyCleanZero(finalMin[axis])
		finalMax[axis] = mkeyCleanZero(finalMax[axis])
	}

	nodeName := "key_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshKeyReport{}, err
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

	report := MeshKeyReport{
		Style:     o.style,
		Length:    o.length,
		Teeth:     o.teeth,
		Gem:       o.gem,
		Seed:      o.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: finalMin,
		BoundsMax: finalMax,
	}
	return built, report, nil
}

// WriteMeshKeyGLB generates a procedural key mesh and writes it atomically as a GLB file.
func WriteMeshKeyGLB(outPath string, opts MeshKeyOptions) (MeshKeyReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshKeyReport{}, fmt.Errorf("gen mesh key: output path is required")
	}
	built, report, err := BuildMeshKey(opts)
	if err != nil {
		return MeshKeyReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshKeyReport{}, fmt.Errorf("gen mesh key: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshKeyReport{}, err
	}
	if err := mkeyWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshKeyReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mkeyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshkey-*.tmp")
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
