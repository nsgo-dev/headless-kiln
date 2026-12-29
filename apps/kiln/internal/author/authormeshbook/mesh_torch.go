package authormeshbook

import (
	"fmt"
	"math"
	"math/rand"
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
	mtrcDefaultStyle      = "sconce"
	mtrcDefaultLength     = 0.65
	mtrcDefaultTikiLength = 1.50
	mtrcDefaultWoodColor  = "#5c3a21"
	mtrcDefaultMetalColor = "#3b3e42"
	mtrcDefaultFlameColor = "#ff7b1c"
	mtrcDefaultSeed       = int64(1)

	mtrcMinLength = 0.20
	mtrcMaxLength = 5.00

	mtrcWoodRoughness   = 0.82
	mtrcMetalRoughness  = 0.38
	mtrcMetalMetallic   = 0.88
	mtrcClothRoughness  = 0.92
	mtrcFlameRoughness  = 0.24
	mtrcFlameEmissive   = 2.6
	mtrcArcaneRoughness = 0.28
	mtrcArcaneMetallic  = 0.92
)

// MeshTorchOptions configures BuildMeshTorch and WriteMeshTorchGLB.
type MeshTorchOptions struct {
	Style      string  `json:"style,omitempty"`
	Length     float64 `json:"length,omitempty"`
	Lit        bool    `json:"lit"`
	Bracket    bool    `json:"bracket"`
	WoodColor  string  `json:"woodColor,omitempty"`
	MetalColor string  `json:"metalColor,omitempty"`
	FlameColor string  `json:"flameColor,omitempty"`
	Seed       int64   `json:"seed,omitempty"`
}

// DefaultMeshTorchOptions returns the default procedural torch generation options.
func DefaultMeshTorchOptions() MeshTorchOptions {
	return MeshTorchOptions{
		Style:      mtrcDefaultStyle,
		Length:     0,
		Lit:        true,
		Bracket:    true,
		WoodColor:  mtrcDefaultWoodColor,
		MetalColor: mtrcDefaultMetalColor,
		FlameColor: mtrcDefaultFlameColor,
		Seed:       mtrcDefaultSeed,
	}
}

// MeshTorchReport summarizes geometry, materials, and world bounds of a generated torch prop.
type MeshTorchReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	Lit         bool       `json:"lit"`
	Bracket     bool       `json:"bracket"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtrcResolvedOpts struct {
	style      string
	length     float64
	lit        bool
	bracket    bool
	woodColor  math3d.Vec4
	metalColor math3d.Vec4
	flameColor math3d.Vec4
	clothColor math3d.Vec4
	seed       int64
}

func mtrcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrcParseHexColor(label, raw string) (math3d.Vec4, error) {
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

func mtrcResolveOptions(opts MeshTorchOptions) (mtrcResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtrcDefaultStyle
	}
	switch style {
	case "sconce", "handheld", "cage", "tiki", "arcane":
	default:
		return mtrcResolvedOpts{}, fmt.Errorf("gen mesh torch: unknown style %q (want sconce, handheld, cage, tiki, or arcane)", opts.Style)
	}

	if !mtrcIsFinite(opts.Length) || opts.Length < 0 {
		return mtrcResolvedOpts{}, fmt.Errorf("gen mesh torch: length must be finite and >= 0, got %v", opts.Length)
	}
	length := opts.Length
	if length == 0 {
		if style == "tiki" {
			length = mtrcDefaultTikiLength
		} else {
			length = mtrcDefaultLength
		}
	}
	if length < mtrcMinLength || length > mtrcMaxLength {
		return mtrcResolvedOpts{}, fmt.Errorf("gen mesh torch: length must be in [%.2f, %.2f], got %v", mtrcMinLength, mtrcMaxLength, length)
	}

	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = mtrcDefaultWoodColor
	}
	woodColor, err := mtrcParseHexColor("wood-color", woodHex)
	if err != nil {
		return mtrcResolvedOpts{}, err
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = mtrcDefaultMetalColor
	}
	metalColor, err := mtrcParseHexColor("metal-color", metalHex)
	if err != nil {
		return mtrcResolvedOpts{}, err
	}

	flameHex := strings.TrimSpace(opts.FlameColor)
	if flameHex == "" {
		flameHex = mtrcDefaultFlameColor
	}
	flameColor, err := mtrcParseHexColor("flame-color", flameHex)
	if err != nil {
		return mtrcResolvedOpts{}, err
	}

	// Pitch-soaked cloth / charred ember wrap derived from a dark warm charcoal tone.
	clothColor, _ := mtrcParseHexColor("cloth", "#2b221c")
	if style == "tiki" {
		clothColor, _ = mtrcParseHexColor("cloth", "#7a5b38")
	} else if style == "arcane" && !opts.Lit {
		clothColor, _ = mtrcParseHexColor("cloth", "#2d2838")
	}

	return mtrcResolvedOpts{
		style:      style,
		length:     length,
		lit:        opts.Lit,
		bracket:    opts.Bracket,
		woodColor:  woodColor,
		metalColor: metalColor,
		flameColor: flameColor,
		clothColor: clothColor,
		seed:       opts.Seed,
	}, nil
}

// mtrcXform applies an optional X-axis tilt around a pivot, followed by translation.
type mtrcXform struct {
	origin math3d.Vec3
	cosX   float64
	sinX   float64
}

func mtrcIdentityXform() mtrcXform {
	return mtrcXform{cosX: 1, sinX: 0}
}

func mtrcTiltXform(origin math3d.Vec3, tiltXRad float64) mtrcXform {
	return mtrcXform{
		origin: origin,
		cosX:   math.Cos(tiltXRad),
		sinX:   math.Sin(tiltXRad),
	}
}

func (xf mtrcXform) Point(p math3d.Vec3) math3d.Vec3 {
	y := float64(p.Y)*xf.cosX - float64(p.Z)*xf.sinX
	z := float64(p.Y)*xf.sinX + float64(p.Z)*xf.cosX
	return math3d.Vec3{
		X: xf.origin.X + p.X,
		Y: xf.origin.Y + float32(y),
		Z: xf.origin.Z + float32(z),
	}
}

func (xf mtrcXform) Dir(d math3d.Vec3) math3d.Vec3 {
	y := float64(d.Y)*xf.cosX - float64(d.Z)*xf.sinX
	z := float64(d.Y)*xf.sinX + float64(d.Z)*xf.cosX
	return mtrcNormalize(math3d.Vec3{
		X: d.X,
		Y: float32(y),
		Z: float32(z),
	})
}

func mtrcVecSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mtrcVecAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mtrcVecScale(a math3d.Vec3, s float64) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(float64(a.X) * s),
		Y: float32(float64(a.Y) * s),
		Z: float32(float64(a.Z) * s),
	}
}

func mtrcCross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return math3d.Vec3{
		X: float32(ay*bz - az*by),
		Y: float32(az*bx - ax*bz),
		Z: float32(ax*by - ay*bx),
	}
}

func mtrcNormalize(v math3d.Vec3) math3d.Vec3 {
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

type mtrcBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mtrcBuilder) Empty() bool {
	return len(b.idx) == 0
}

func (b *mtrcBuilder) AddVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mtrcNormalize(n))
	b.uv = append(b.uv, uv)
	return id
}

func (b *mtrcBuilder) AddFlatTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	n := mtrcNormalize(mtrcCross(mtrcVecSub(p1, p0), mtrcVecSub(p2, p0)))
	i0 := b.AddVertex(p0, n, uv0)
	i1 := b.AddVertex(p1, n, uv1)
	i2 := b.AddVertex(p2, n, uv2)
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mtrcBuilder) AddFlatQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n := mtrcNormalize(mtrcCross(mtrcVecSub(p1, p0), mtrcVecSub(p2, p0)))
	i0 := b.AddVertex(p0, n, uv0)
	i1 := b.AddVertex(p1, n, uv1)
	i2 := b.AddVertex(p2, n, uv2)
	i3 := b.AddVertex(p3, n, uv3)
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

func (b *mtrcBuilder) AddBox(center, size math3d.Vec3, xf mtrcXform) {
	hx := float64(size.X) * 0.5
	hy := float64(size.Y) * 0.5
	hz := float64(size.Z) * 0.5
	cx, cy, cz := float64(center.X), float64(center.Y), float64(center.Z)

	p := func(dx, dy, dz float64) math3d.Vec3 {
		return xf.Point(math3d.Vec3{
			X: float32(cx + dx),
			Y: float32(cy + dy),
			Z: float32(cz + dz),
		})
	}
	uv0 := math3d.Vec2{X: 0, Y: 0}
	uv1 := math3d.Vec2{X: 1, Y: 0}
	uv2 := math3d.Vec2{X: 1, Y: 1}
	uv3 := math3d.Vec2{X: 0, Y: 1}

	// +Z front
	b.AddFlatQuad(p(-hx, -hy, hz), p(hx, -hy, hz), p(hx, hy, hz), p(-hx, hy, hz), uv0, uv1, uv2, uv3)
	// -Z back
	b.AddFlatQuad(p(hx, -hy, -hz), p(-hx, -hy, -hz), p(-hx, hy, -hz), p(hx, hy, -hz), uv0, uv1, uv2, uv3)
	// +X right
	b.AddFlatQuad(p(hx, -hy, hz), p(hx, -hy, -hz), p(hx, hy, -hz), p(hx, hy, hz), uv0, uv1, uv2, uv3)
	// -X left
	b.AddFlatQuad(p(-hx, -hy, -hz), p(-hx, -hy, hz), p(-hx, hy, hz), p(-hx, hy, -hz), uv0, uv1, uv2, uv3)
	// +Y top
	b.AddFlatQuad(p(-hx, hy, hz), p(hx, hy, hz), p(hx, hy, -hz), p(-hx, hy, -hz), uv0, uv1, uv2, uv3)
	// -Y bottom
	b.AddFlatQuad(p(-hx, -hy, -hz), p(hx, -hy, -hz), p(hx, -hy, hz), p(-hx, -hy, hz), uv0, uv1, uv2, uv3)
}

type mtrcLathePt struct {
	y float64
	r float64
}

// addLathe builds a smooth surface of revolution around +Y in local space, then transforms by xf.
// wobbleAmp adds subtle deterministic radial/lateral organic wood irregularity when > 0.
func (b *mtrcBuilder) AddLathe(profile []mtrcLathePt, radialSegs int, capBottom, capTop bool, xf mtrcXform, wobbleAmp float64, rng *rand.Rand) {
	if len(profile) < 2 || radialSegs < 3 {
		return
	}
	rings := len(profile)
	// Precompute cumulative arc length for clean V coordinates.
	vCoords := make([]float64, rings)
	totalLen := 0.0
	for j := 1; j < rings; j++ {
		dy := profile[j].y - profile[j-1].y
		dr := profile[j].r - profile[j-1].r
		totalLen += math.Sqrt(dy*dy + dr*dr)
		vCoords[j] = totalLen
	}
	if totalLen > 1e-9 {
		for j := range vCoords {
			vCoords[j] /= totalLen
		}
	}

	// Deterministic subtle lateral bend & radial grain offsets per ring.
	ox := make([]float64, rings)
	oz := make([]float64, rings)
	phase := 0.0
	if rng != nil {
		phase = rng.Float64() * 2 * math.Pi
	}
	if wobbleAmp > 0 && rng != nil {
		freq := 1.5 + rng.Float64()*1.5
		for j := 1; j < rings-1; j++ {
			t := float64(j) / float64(rings-1)
			env := math.Sin(t * math.Pi)
			ox[j] = math.Sin(t*math.Pi*freq+phase) * wobbleAmp * env
			oz[j] = math.Cos(t*math.Pi*freq*0.8+phase) * wobbleAmp * 0.7 * env
		}
	}

	cols := radialSegs + 1
	ringGrid := make([][]math3d.Vec3, rings)
	for j := range rings {
		ringGrid[j] = make([]math3d.Vec3, cols)
		for i := range cols {
			theta := 2.0 * math.Pi * float64(i%radialSegs) / float64(radialSegs)
			r := profile[j].r
			if wobbleAmp > 0 && r > 1e-4 {
				r *= 1.0 + 0.04*math.Sin(3.0*theta+phase+float64(j)*0.7)
			}
			lx := ox[j] + r*math.Cos(theta)
			lz := oz[j] - r*math.Sin(theta)
			ringGrid[j][i] = xf.Point(math3d.Vec3{
				X: float32(lx),
				Y: float32(profile[j].y),
				Z: float32(lz),
			})
		}
	}

	// Compute smooth vertex normals from ring tangents.
	nrmGrid := make([][]math3d.Vec3, rings)
	for j := range rings {
		nrmGrid[j] = make([]math3d.Vec3, cols)
		jPrev := j - 1
		if jPrev < 0 {
			jPrev = 0
		}
		jNext := j + 1
		if jNext >= rings {
			jNext = rings - 1
		}
		for i := range cols {
			iPrev := (i - 1 + radialSegs) % radialSegs
			iNext := (i + 1) % radialSegs
			tTheta := mtrcVecSub(ringGrid[j][iNext], ringGrid[j][iPrev])
			tV := mtrcVecSub(ringGrid[jNext][i], ringGrid[jPrev][i])
			n := mtrcCross(tTheta, tV)
			if float64(n.X*n.X+n.Y*n.Y+n.Z*n.Z) < 1e-12 {
				theta := 2.0 * math.Pi * float64(i%radialSegs) / float64(radialSegs)
				n = xf.Dir(math3d.Vec3{X: float32(math.Cos(theta)), Z: float32(-math.Sin(theta))})
			} else {
				n = mtrcNormalize(n)
			}
			nrmGrid[j][i] = n
		}
	}

	baseIdx := uint32(len(b.pos))
	for j := range rings {
		for i := range cols {
			u := float32(float64(i) / float64(radialSegs))
			v := float32(vCoords[j])
			b.AddVertex(ringGrid[j][i], nrmGrid[j][i], math3d.Vec2{X: u, Y: v})
		}
	}

	for j := 0; j < rings-1; j++ {
		if profile[j].r < 1e-6 && profile[j+1].r < 1e-6 {
			continue
		}
		for i := 0; i < radialSegs; i++ {
			a := baseIdx + uint32(j*cols+i)
			bv := baseIdx + uint32(j*cols+i+1)
			c := baseIdx + uint32((j+1)*cols+i+1)
			d := baseIdx + uint32((j+1)*cols+i)
			if profile[j].r > 1e-6 {
				b.idx = append(b.idx, a, bv, c)
			}
			if profile[j+1].r > 1e-6 {
				b.idx = append(b.idx, a, c, d)
			}
		}
	}

	if capBottom && profile[0].r > 1e-5 {
		center := xf.Point(math3d.Vec3{X: float32(ox[0]), Y: float32(profile[0].y), Z: float32(oz[0])})
		nDown := xf.Dir(math3d.Vec3{Y: -1})
		cIdx := b.AddVertex(center, nDown, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, radialSegs)
		for i := range radialSegs {
			theta := 2.0 * math.Pi * float64(i) / float64(radialSegs)
			uv := math3d.Vec2{
				X: float32(0.5 + 0.5*math.Cos(theta)),
				Y: float32(0.5 + 0.5*math.Sin(theta)),
			}
			rim[i] = b.AddVertex(ringGrid[0][i], nDown, uv)
		}
		for i := range radialSegs {
			b.idx = append(b.idx, cIdx, rim[(i+1)%radialSegs], rim[i])
		}
	}

	if capTop && profile[rings-1].r > 1e-5 {
		last := rings - 1
		center := xf.Point(math3d.Vec3{X: float32(ox[last]), Y: float32(profile[last].y), Z: float32(oz[last])})
		nUp := xf.Dir(math3d.Vec3{Y: 1})
		cIdx := b.AddVertex(center, nUp, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, radialSegs)
		for i := range radialSegs {
			theta := 2.0 * math.Pi * float64(i) / float64(radialSegs)
			uv := math3d.Vec2{
				X: float32(0.5 + 0.5*math.Cos(theta)),
				Y: float32(0.5 + 0.5*math.Sin(theta)),
			}
			rim[i] = b.AddVertex(ringGrid[last][i], nUp, uv)
		}
		for i := range radialSegs {
			b.idx = append(b.idx, cIdx, rim[i], rim[(i+1)%radialSegs])
		}
	}
}

// addTube connects p0 to p1 with a smooth frustum/cylinder of radius r0..r1.
func (b *mtrcBuilder) AddTube(p0, p1 math3d.Vec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	axis := mtrcVecSub(p1, p0)
	length := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if length < 1e-7 || segs < 3 {
		return
	}
	dir := mtrcNormalize(axis)
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.95 {
		ref = math3d.Vec3{X: 1}
	}
	uAxis := mtrcNormalize(mtrcCross(ref, dir))
	vAxis := mtrcNormalize(mtrcCross(dir, uAxis))

	// Build two rings with CCW winding around +dir:
	// ring(theta) = center + r*(cos(theta)*uAxis + sin(theta)*vAxis)
	// dP/dtheta = r*(-sin*u + cos*v). dP/dtheta x dir:
	// (-sin*u + cos*v) x dir = -sin*(u x dir) + cos*(v x dir).
	// Since u x v = dir, v x dir = u and dir x u = v => u x dir = -v.
	// So dP/dtheta x dir = sin*v + cos*u = outward radial!
	// Wait: triangle (a, bv, c) where bv = i+1 (along +theta) and c = top(i+1) (along +dir):
	// (bv - a) x (c - a) = (+theta) x (+dir) = outward!
	cols := segs + 1
	ring0 := make([]math3d.Vec3, cols)
	ring1 := make([]math3d.Vec3, cols)
	nrms := make([]math3d.Vec3, cols)
	slope := (r0 - r1) / length
	for i := range cols {
		theta := 2.0 * math.Pi * float64(i%segs) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mtrcVecAdd(mtrcVecScale(uAxis, ct), mtrcVecScale(vAxis, st))
		ring0[i] = mtrcVecAdd(p0, mtrcVecScale(rad, r0))
		ring1[i] = mtrcVecAdd(p1, mtrcVecScale(rad, r1))
		nrms[i] = mtrcNormalize(mtrcVecAdd(rad, mtrcVecScale(dir, slope)))
	}

	baseIdx := uint32(len(b.pos))
	for i := range cols {
		u := float32(float64(i) / float64(segs))
		b.AddVertex(ring0[i], nrms[i], math3d.Vec2{X: u, Y: 0})
	}
	for i := range cols {
		u := float32(float64(i) / float64(segs))
		b.AddVertex(ring1[i], nrms[i], math3d.Vec2{X: u, Y: 1})
	}
	for i := range segs {
		a := baseIdx + uint32(i)
		bv := baseIdx + uint32(i+1)
		c := baseIdx + uint32(cols+i+1)
		d := baseIdx + uint32(cols+i)
		b.idx = append(b.idx, a, bv, c, a, c, d)
	}

	if capStart && r0 > 1e-6 {
		nBack := mtrcVecScale(dir, -1)
		cIdx := b.AddVertex(p0, nBack, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, segs)
		for i := range segs {
			rim[i] = b.AddVertex(ring0[i], nBack, math3d.Vec2{X: 0.5, Y: 0.5})
		}
		for i := range segs {
			b.idx = append(b.idx, cIdx, rim[(i+1)%segs], rim[i])
		}
	}
	if capEnd && r1 > 1e-6 {
		cIdx := b.AddVertex(p1, dir, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, segs)
		for i := range segs {
			rim[i] = b.AddVertex(ring1[i], dir, math3d.Vec2{X: 0.5, Y: 0.5})
		}
		for i := range segs {
			b.idx = append(b.idx, cIdx, rim[i], rim[(i+1)%segs])
		}
	}
}

// addTorusRing builds a closed horizontal torus ring centered at localCenter, transformed by xf.
func (b *mtrcBuilder) AddTorusRing(localCenter math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int, xf mtrcXform) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	mCols := majorSegs + 1
	nCols := minorSegs + 1
	baseIdx := uint32(len(b.pos))

	for i := range mCols {
		u := 2.0 * math.Pi * float64(i%majorSegs) / float64(majorSegs)
		cu, su := math.Cos(u), math.Sin(u)
		// Ring runs CCW around +Y: (cos u, 0, -sin u)
		for j := range nCols {
			v := 2.0 * math.Pi * float64(j%minorSegs) / float64(minorSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			rr := majorR + minorR*cv
			lp := math3d.Vec3{
				X: localCenter.X + float32(rr*cu),
				Y: localCenter.Y + float32(minorR*sv),
				Z: localCenter.Z - float32(rr*su),
			}
			ln := math3d.Vec3{
				X: float32(cv * cu),
				Y: float32(sv),
				Z: float32(-cv * su),
			}
			b.AddVertex(xf.Point(lp), xf.Dir(ln), math3d.Vec2{
				X: float32(float64(i) / float64(majorSegs)),
				Y: float32(float64(j) / float64(minorSegs)),
			})
		}
	}

	for i := range majorSegs {
		for j := range minorSegs {
			a := baseIdx + uint32(i*nCols+j)
			bv := baseIdx + uint32((i+1)*nCols+j)
			c := baseIdx + uint32((i+1)*nCols+j+1)
			d := baseIdx + uint32(i*nCols+j+1)
			// dP/du = (-rr*su, 0, -rr*cu), dP/dv = (-r*sv*cu, r*cv, r*sv*su)
			// dP/du x dP/dv points outward!
			b.idx = append(b.idx, a, bv, c, a, c, d)
		}
	}
}

// addFlamePlume sculpts a stylized multi-tongue vertical flame rising from baseCenter.
func (b *mtrcBuilder) addFlamePlume(baseCenter math3d.Vec3, baseRadius, height float64, rng *rand.Rand) {
	b.addFlameTongue(baseCenter, baseRadius, height, 0, 0, 12, 10, rng)
	// Add 3 secondary licking flame tongues around the core for rich silhouette.
	tongueCount := 3
	baseAngle := rng.Float64() * 2.0 * math.Pi
	for k := range tongueCount {
		ang := baseAngle + float64(k)*(2.0*math.Pi/float64(tongueCount)) + (rng.Float64()-0.5)*0.4
		offR := baseRadius * (0.38 + rng.Float64()*0.18)
		cx := float64(baseCenter.X) + math.Cos(ang)*offR
		cz := float64(baseCenter.Z) + math.Sin(ang)*offR
		cy := float64(baseCenter.Y) + height*(0.04+rng.Float64()*0.06)
		tr := baseRadius * (0.42 + rng.Float64()*0.16)
		th := height * (0.55 + rng.Float64()*0.25)
		swayX := math.Cos(ang) * baseRadius * 0.45
		swayZ := math.Sin(ang) * baseRadius * 0.45
		b.addFlameTongue(math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}, tr, th, swayX, swayZ, 8, 7, rng)
	}
}

func (b *mtrcBuilder) addFlameTongue(baseCenter math3d.Vec3, radius, height, leanX, leanZ float64, radialSegs, heightSegs int, rng *rand.Rand) {
	phase := rng.Float64() * 2.0 * math.Pi
	swayAmp := radius * (0.28 + rng.Float64()*0.22)
	swayDir := rng.Float64() * 2.0 * math.Pi
	flutePhase := rng.Float64() * 2.0 * math.Pi

	rings := heightSegs + 1
	cols := radialSegs + 1
	grid := make([][]math3d.Vec3, rings)

	for j := range rings {
		t := float64(j) / float64(heightSegs)
		// Teardrop envelope: swells quickly near t=0.22 then tapers to sharp flickering tip.
		env := math.Pow(math.Sin(t*math.Pi), 0.72) * math.Pow(1.0-t, 0.55) * 1.55
		if j == 0 {
			env = 0.25
		}
		if j == heightSegs {
			env = 0.0
		}
		rRing := radius * env
		// Organic S-curve sway rising vertically.
		sway := math.Sin(t*math.Pi*1.4+phase) * swayAmp * t
		cx := float64(baseCenter.X) + leanX*t*t + math.Cos(swayDir)*sway
		cz := float64(baseCenter.Z) + leanZ*t*t + math.Sin(swayDir)*sway
		cy := float64(baseCenter.Y) + height*t

		grid[j] = make([]math3d.Vec3, cols)
		for i := range cols {
			theta := 2.0 * math.Pi * float64(i%radialSegs) / float64(radialSegs)
			flute := 1.0 + 0.14*math.Sin(3.0*theta+flutePhase+t*2.4)*math.Sin(t*math.Pi)
			rr := rRing * flute
			grid[j][i] = math3d.Vec3{
				X: float32(cx + rr*math.Cos(theta)),
				Y: float32(cy),
				Z: float32(cz - rr*math.Sin(theta)),
			}
		}
	}

	nrms := make([][]math3d.Vec3, rings)
	for j := range rings {
		nrms[j] = make([]math3d.Vec3, cols)
		jPrev := max(0, j-1)
		jNext := min(rings-1, j+1)
		for i := range cols {
			if j == rings-1 {
				nrms[j][i] = math3d.Vec3{Y: 1}
				continue
			}
			iPrev := (i - 1 + radialSegs) % radialSegs
			iNext := (i + 1) % radialSegs
			tTheta := mtrcVecSub(grid[j][iNext], grid[j][iPrev])
			tV := mtrcVecSub(grid[jNext][i], grid[jPrev][i])
			n := mtrcCross(tTheta, tV)
			if float64(n.X*n.X+n.Y*n.Y+n.Z*n.Z) < 1e-12 {
				theta := 2.0 * math.Pi * float64(i%radialSegs) / float64(radialSegs)
				n = math3d.Vec3{X: float32(math.Cos(theta)), Z: float32(-math.Sin(theta))}
			} else {
				n = mtrcNormalize(n)
			}
			nrms[j][i] = n
		}
	}

	baseIdx := uint32(len(b.pos))
	for j := range rings {
		v := float32(float64(j) / float64(heightSegs))
		for i := range cols {
			u := float32(float64(i) / float64(radialSegs))
			b.AddVertex(grid[j][i], nrms[j][i], math3d.Vec2{X: u, Y: v})
		}
	}
	for j := 0; j < heightSegs; j++ {
		for i := range radialSegs {
			a := baseIdx + uint32(j*cols+i)
			bv := baseIdx + uint32(j*cols+i+1)
			c := baseIdx + uint32((j+1)*cols+i+1)
			d := baseIdx + uint32((j+1)*cols+i)
			if j == heightSegs-1 {
				b.idx = append(b.idx, a, bv, c)
			} else {
				b.idx = append(b.idx, a, bv, c, a, c, d)
			}
		}
	}

	// Cap bottom of flame tongue.
	cIdx := b.AddVertex(baseCenter, math3d.Vec3{Y: -1}, math3d.Vec2{X: 0.5, Y: 0.5})
	rim := make([]uint32, radialSegs)
	for i := range radialSegs {
		rim[i] = b.AddVertex(grid[0][i], math3d.Vec3{Y: -1}, math3d.Vec2{X: 0.5, Y: 0.5})
	}
	for i := range radialSegs {
		b.idx = append(b.idx, cIdx, rim[(i+1)%radialSegs], rim[i])
	}
}

// addFacetedCrystal builds a flat-shaded bipyramidal crystal with faceted sides.
func (b *mtrcBuilder) addFacetedCrystal(center math3d.Vec3, radius, halfHeight float64, sides int, tiltX, tiltZ float64) {
	if sides < 4 {
		sides = 6
	}
	rot := func(p math3d.Vec3) math3d.Vec3 {
		// Tilt around X then Z, then translate to center.
		cx, sx := math.Cos(tiltX), math.Sin(tiltX)
		y1 := float64(p.Y)*cx - float64(p.Z)*sx
		z1 := float64(p.Y)*sx + float64(p.Z)*cx
		cz, sz := math.Cos(tiltZ), math.Sin(tiltZ)
		x2 := float64(p.X)*cz - y1*sz
		y2 := float64(p.X)*sz + y1*cz
		return math3d.Vec3{
			X: center.X + float32(x2),
			Y: center.Y + float32(y2),
			Z: center.Z + float32(z1),
		}
	}

	top := rot(math3d.Vec3{Y: float32(halfHeight)})
	bot := rot(math3d.Vec3{Y: float32(-halfHeight * 0.85)})
	upperRing := make([]math3d.Vec3, sides)
	lowerRing := make([]math3d.Vec3, sides)
	for i := range sides {
		theta := 2.0 * math.Pi * float64(i) / float64(sides)
		rUp := radius
		rLo := radius * 0.88
		upperRing[i] = rot(math3d.Vec3{
			X: float32(rUp * math.Cos(theta)),
			Y: float32(halfHeight * 0.22),
			Z: float32(-rUp * math.Sin(theta)),
		})
		lowerRing[i] = rot(math3d.Vec3{
			X: float32(rLo * math.Cos(theta)),
			Y: float32(-halfHeight * 0.20),
			Z: float32(-rLo * math.Sin(theta)),
		})
	}

	for i := range sides {
		in := (i + 1) % sides
		u0 := float32(float64(i) / float64(sides))
		u1 := float32(float64(i+1) / float64(sides))
		// Upper pyramid facet
		b.AddFlatTri(upperRing[i], upperRing[in], top,
			math3d.Vec2{X: u0, Y: 0.7}, math3d.Vec2{X: u1, Y: 0.7}, math3d.Vec2{X: (u0 + u1) * 0.5, Y: 1.0})
		// Mid belt quad
		b.AddFlatQuad(lowerRing[i], lowerRing[in], upperRing[in], upperRing[i],
			math3d.Vec2{X: u0, Y: 0.3}, math3d.Vec2{X: u1, Y: 0.3}, math3d.Vec2{X: u1, Y: 0.7}, math3d.Vec2{X: u0, Y: 0.7})
		// Lower pyramid facet (CCW outward pointing downward)
		b.AddFlatTri(lowerRing[in], lowerRing[i], bot,
			math3d.Vec2{X: u1, Y: 0.3}, math3d.Vec2{X: u0, Y: 0.3}, math3d.Vec2{X: (u0 + u1) * 0.5, Y: 0.0})
	}
}

// addCoalCluster places irregular faceted coal nuggets inside a fire-basket.
func (b *mtrcBuilder) addCoalCluster(center math3d.Vec3, basketR, coalR float64, count int, rng *rand.Rand) {
	for k := range count {
		ang := float64(k)*(2.0*math.Pi/float64(count)) + rng.Float64()*0.5
		dist := basketR * (0.15 + rng.Float64()*0.48)
		if k == 0 {
			dist = 0
		}
		cx := float64(center.X) + math.Cos(ang)*dist
		cz := float64(center.Z) + math.Sin(ang)*dist
		cy := float64(center.Y) + (rng.Float64()-0.25)*coalR*0.7
		r := coalR * (0.75 + rng.Float64()*0.5)
		h := coalR * (0.55 + rng.Float64()*0.45)
		b.addFacetedCrystal(
			math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)},
			r, h, 5,
			(rng.Float64()-0.5)*0.8,
			(rng.Float64()-0.5)*0.8,
		)
	}
}

// addWallBracket builds a wrought-iron wall mounting plate at Z=0, rivets, arm, diagonal brace, and ring holder.
func mtrcAddWallBracket(metal *mtrcBuilder, plateCenterY, ringY, ringZ, ringR float64, ornate bool) {
	id := mtrcIdentityXform()
	plateW := 0.082
	plateH := 0.24
	plateT := 0.016
	if ornate {
		plateW = 0.095
		plateH = 0.28
	}

	// Main backplate flush against wall at Z = 0..plateT.
	metal.AddBox(
		math3d.Vec3{X: 0, Y: float32(plateCenterY), Z: float32(plateT * 0.5)},
		math3d.Vec3{X: float32(plateW), Y: float32(plateH), Z: float32(plateT)},
		id,
	)
	// Decorative top & bottom stepped finials on the wall plate.
	metal.AddBox(
		math3d.Vec3{X: 0, Y: float32(plateCenterY + plateH*0.5 + 0.015), Z: float32(plateT * 0.45)},
		math3d.Vec3{X: float32(plateW * 0.62), Y: 0.03, Z: float32(plateT * 0.9)},
		id,
	)
	metal.AddBox(
		math3d.Vec3{X: 0, Y: float32(plateCenterY - plateH*0.5 - 0.015), Z: float32(plateT * 0.45)},
		math3d.Vec3{X: float32(plateW * 0.62), Y: 0.03, Z: float32(plateT * 0.9)},
		id,
	)
	// Mounting rivets/bolts protruding from plate front.
	for _, dy := range []float64{plateH * 0.36, -plateH * 0.36} {
		metal.AddTube(
			math3d.Vec3{X: 0, Y: float32(plateCenterY + dy), Z: float32(plateT)},
			math3d.Vec3{X: 0, Y: float32(plateCenterY + dy), Z: float32(plateT + 0.012)},
			0.009, 0.006, 8, false, true,
		)
	}

	// Horizontal support arm from wall plate to ring back.
	armStart := math3d.Vec3{X: 0, Y: float32(ringY), Z: float32(plateT * 0.8)}
	armEnd := math3d.Vec3{X: 0, Y: float32(ringY), Z: float32(math.Max(plateT+0.02, ringZ-ringR))}
	metal.AddTube(armStart, armEnd, 0.013, 0.011, 8, true, true)

	// Lower diagonal support strut for forged-iron strength.
	braceStart := math3d.Vec3{X: 0, Y: float32(plateCenterY - plateH*0.28), Z: float32(plateT * 0.8)}
	braceEnd := math3d.Vec3{X: 0, Y: float32(ringY - 0.008), Z: float32(math.Max(plateT+0.02, ringZ-ringR*0.65))}
	metal.AddTube(braceStart, braceEnd, 0.010, 0.009, 8, true, true)

	// Ring collar cradling the torch shaft.
	metal.AddTorusRing(
		math3d.Vec3{X: 0, Y: float32(ringY), Z: float32(ringZ)},
		ringR, 0.010, 18, 8, id,
	)
}

func mtrcBuildSconce(o mtrcResolvedOpts, rng *rand.Rand, wood, metal, cloth, flame *mtrcBuilder) {
	L := o.length
	scale := L / mtrcDefaultLength
	tiltRad := 22.0 * math.Pi / 180.0
	ringZ := 0.14 * math.Min(1.3, math.Max(0.85, scale))
	ringY := 0.03 * scale
	if !o.bracket {
		ringZ = 0
		ringY = 0
		tiltRad = 0
	}

	// Pivot shaft at the iron ring center so it passes cleanly through the ring.
	xf := mtrcTiltXform(math3d.Vec3{X: 0, Y: float32(ringY), Z: float32(ringZ)}, tiltRad)
	botY := -0.34 * L
	headBaseY := 0.44 * L
	headTopY := 0.66 * L

	// Tapered wooden torch shaft.
	shaftProf := []mtrcLathePt{
		{y: botY, r: 0.015 * scale},
		{y: botY + 0.06*L, r: 0.019 * scale},
		{y: 0.0, r: 0.023 * scale},
		{y: 0.24 * L, r: 0.028 * scale},
		{y: headBaseY, r: 0.036 * scale},
	}
	wood.AddLathe(shaftProf, 12, true, true, xf, 0.004*scale, rng)

	// Iron pommel finial at shaft bottom.
	pommelProf := []mtrcLathePt{
		{y: botY - 0.035*scale, r: 0.002 * scale},
		{y: botY - 0.015*scale, r: 0.019 * scale},
		{y: botY + 0.02*scale, r: 0.018 * scale},
	}
	metal.AddLathe(pommelProf, 10, true, true, xf, 0, nil)

	// Mid-shaft reinforcement band and flared iron drip-cup collar under fuel head.
	metal.AddTorusRing(math3d.Vec3{Y: float32(0.18 * L)}, 0.029*scale, 0.005*scale, 14, 6, xf)
	cupProf := []mtrcLathePt{
		{y: headBaseY - 0.03*L, r: 0.033 * scale},
		{y: headBaseY - 0.005*L, r: 0.044 * scale},
		{y: headBaseY + 0.02*L, r: 0.056 * scale},
		{y: headBaseY + 0.03*L, r: 0.050 * scale},
	}
	metal.AddLathe(cupProf, 14, true, true, xf, 0, nil)

	// Pitch-soaked cloth wrap & charred ember crown.
	clothProf := []mtrcLathePt{
		{y: headBaseY + 0.015*L, r: 0.043 * scale},
		{y: headBaseY + 0.06*L, r: 0.050 * scale},
		{y: headBaseY + 0.12*L, r: 0.052 * scale},
		{y: headBaseY + 0.18*L, r: 0.047 * scale},
		{y: headTopY, r: 0.034 * scale},
		{y: headTopY + 0.02*L, r: 0.016 * scale},
	}
	cloth.AddLathe(clothProf, 14, true, true, xf, 0.003*scale, rng)

	// Wall mounting plate & ring bracket when enabled.
	if o.bracket {
		mtrcAddWallBracket(metal, 0, ringY, ringZ, 0.034*scale, false)
	}

	// Stylized vertical flame rising from top of angled torch head.
	if o.lit {
		flameBase := xf.Point(math3d.Vec3{Y: float32(headTopY - 0.01*L)})
		flame.addFlamePlume(flameBase, 0.046*scale, 0.24*scale, rng)
	}
}

func mtrcBuildHandheld(o mtrcResolvedOpts, rng *rand.Rand, wood, metal, cloth, flame *mtrcBuilder) {
	L := o.length
	scale := L / mtrcDefaultLength
	ringZ := 0.0
	if o.bracket {
		ringZ = 0.12 * scale
	}
	xf := mtrcTiltXform(math3d.Vec3{Z: float32(ringZ)}, 0)

	// Grip-centered: Y = 0 is the center of the grip handle!
	botY := -0.35 * L
	headBaseY := 0.42 * L
	headTopY := 0.65 * L

	// Contoured wooden shaft from pommel through grip (Y=0) to fuel head.
	shaftProf := []mtrcLathePt{
		{y: botY, r: 0.017 * scale},
		{y: -0.18 * L, r: 0.019 * scale},
		{y: 0.0, r: 0.020 * scale},
		{y: 0.16 * L, r: 0.024 * scale},
		{y: 0.30 * L, r: 0.030 * scale},
		{y: headBaseY, r: 0.037 * scale},
	}
	wood.AddLathe(shaftProf, 12, true, true, xf, 0.003*scale, rng)

	// Wrapped leather/cloth grip ribs centered around Y = 0.
	for _, gy := range []float64{-0.07 * L, -0.023 * L, 0.023 * L, 0.07 * L} {
		cloth.AddTorusRing(math3d.Vec3{Y: float32(gy)}, 0.021*scale, 0.0045*scale, 12, 6, xf)
	}

	// Iron pommel cap & reinforcement bands.
	pommelProf := []mtrcLathePt{
		{y: botY - 0.025*scale, r: 0.008 * scale},
		{y: botY - 0.005*scale, r: 0.022 * scale},
		{y: botY + 0.025*scale, r: 0.019 * scale},
	}
	metal.AddLathe(pommelProf, 12, true, true, xf, 0, nil)
	metal.AddTorusRing(math3d.Vec3{Y: float32(0.18 * L)}, 0.026*scale, 0.005*scale, 14, 6, xf)
	metal.AddTorusRing(math3d.Vec3{Y: float32(0.32 * L)}, 0.032*scale, 0.0055*scale, 14, 6, xf)

	// Guard/drip-cup collar beneath the cloth fuel head.
	cupProf := []mtrcLathePt{
		{y: headBaseY - 0.02*L, r: 0.036 * scale},
		{y: headBaseY + 0.01*L, r: 0.052 * scale},
		{y: headBaseY + 0.025*L, r: 0.047 * scale},
	}
	metal.AddLathe(cupProf, 14, true, true, xf, 0, nil)

	// Cloth-wrapped fuel head.
	clothProf := []mtrcLathePt{
		{y: headBaseY + 0.015*L, r: 0.044 * scale},
		{y: headBaseY + 0.07*L, r: 0.053 * scale},
		{y: headBaseY + 0.14*L, r: 0.052 * scale},
		{y: headBaseY + 0.20*L, r: 0.045 * scale},
		{y: headTopY, r: 0.032 * scale},
		{y: headTopY + 0.018*L, r: 0.014 * scale},
	}
	cloth.AddLathe(clothProf, 14, true, true, xf, 0.003*scale, rng)

	if o.bracket {
		mtrcAddWallBracket(metal, 0.08*L, 0.12*L, ringZ, 0.030*scale, false)
	}

	if o.lit {
		flame.addFlamePlume(xf.Point(math3d.Vec3{Y: float32(headTopY - 0.01*L)}), 0.048*scale, 0.25*scale, rng)
	}
}

func mtrcBuildCage(o mtrcResolvedOpts, rng *rand.Rand, wood, metal, cloth, flame *mtrcBuilder) {
	L := o.length
	scale := L / mtrcDefaultLength
	id := mtrcIdentityXform()

	var basketX, basketBaseY, basketZ float64
	if o.bracket {
		// Wall-mounted iron sconce bracket supporting the fire-basket at +Z.
		basketZ = 0.20 * scale
		basketBaseY = 0.06 * scale
		mtrcAddWallBracket(metal, 0.0, basketBaseY-0.02*scale, basketZ, 0.045*scale, false)
		// Forged drop finial beneath the basket dish.
		dropProf := []mtrcLathePt{
			{y: basketBaseY - 0.12*scale, r: 0.003 * scale},
			{y: basketBaseY - 0.06*scale, r: 0.018 * scale},
			{y: basketBaseY, r: 0.032 * scale},
		}
		metal.AddLathe(dropProf, 10, true, true, mtrcTiltXform(math3d.Vec3{Z: float32(basketZ)}, 0), 0, nil)
	} else {
		// Freestanding iron brazier-torch stand with base at Y = 0.
		basketZ = 0
		basketBaseY = L * 0.72
		baseProf := []mtrcLathePt{
			{y: 0.0, r: 0.13 * scale},
			{y: 0.025 * scale, r: 0.12 * scale},
			{y: 0.055 * scale, r: 0.055 * scale},
			{y: 0.09 * scale, r: 0.026 * scale},
			{y: basketBaseY, r: 0.022 * scale},
		}
		metal.AddLathe(baseProf, 14, true, true, id, 0, nil)
		// Wood grip sleeve mid-stand.
		gripProf := []mtrcLathePt{
			{y: L * 0.25, r: 0.025 * scale},
			{y: L * 0.48, r: 0.026 * scale},
		}
		wood.AddLathe(gripProf, 12, true, true, id, 0.002*scale, rng)
	}

	basketCenter := math3d.Vec3{X: float32(basketX), Y: float32(basketBaseY), Z: float32(basketZ)}
	basketXf := mtrcTiltXform(basketCenter, 0)
	cageH := 0.22 * scale
	botR := 0.062 * scale
	midR := 0.088 * scale
	topR := 0.105 * scale

	// Heavy iron bottom ash dish.
	dishProf := []mtrcLathePt{
		{y: 0.0, r: botR * 0.55},
		{y: 0.018 * scale, r: botR},
		{y: 0.032 * scale, r: botR * 1.05},
	}
	metal.AddLathe(dishProf, 14, true, true, basketXf, 0, nil)

	// Two horizontal forged iron hoop rings (mid and top rim).
	metal.AddTorusRing(math3d.Vec3{Y: float32(cageH * 0.52)}, midR, 0.007*scale, 18, 6, basketXf)
	metal.AddTorusRing(math3d.Vec3{Y: float32(cageH)}, topR, 0.0085*scale, 18, 6, basketXf)

	// 8 flared vertical iron cage bars with forged spear finials above the top hoop.
	barCount := 8
	for i := range barCount {
		ang := 2.0 * math.Pi * float64(i) / float64(barCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := math3d.Vec3{
			X: float32(basketX + botR*ca),
			Y: float32(basketBaseY + 0.02*scale),
			Z: float32(basketZ - botR*sa),
		}
		p1 := math3d.Vec3{
			X: float32(basketX + midR*ca),
			Y: float32(basketBaseY + cageH*0.52),
			Z: float32(basketZ - midR*sa),
		}
		p2 := math3d.Vec3{
			X: float32(basketX + topR*ca),
			Y: float32(basketBaseY + cageH),
			Z: float32(basketZ - topR*sa),
		}
		pTip := math3d.Vec3{
			X: float32(basketX + (topR*1.08)*ca),
			Y: float32(basketBaseY + cageH + 0.035*scale),
			Z: float32(basketZ - (topR*1.08)*sa),
		}
		metal.AddTube(p0, p1, 0.0065*scale, 0.0065*scale, 6, true, true)
		metal.AddTube(p1, p2, 0.0065*scale, 0.0065*scale, 6, true, true)
		metal.AddTube(p2, pTip, 0.0065*scale, 0.0015*scale, 6, true, true)
	}

	// Charred base coals inside the iron basket.
	coalCenter := math3d.Vec3{
		X: float32(basketX),
		Y: float32(basketBaseY + 0.06*scale),
		Z: float32(basketZ),
	}
	cloth.addCoalCluster(coalCenter, botR*0.95, 0.026*scale, 7, rng)

	if o.lit {
		// Glowing upper embers + sculpted flame plume rising from the basket.
		emberCenter := math3d.Vec3{
			X: float32(basketX),
			Y: float32(basketBaseY + 0.11*scale),
			Z: float32(basketZ),
		}
		flame.addCoalCluster(emberCenter, midR*0.75, 0.024*scale, 6, rng)
		flameBase := math3d.Vec3{
			X: float32(basketX),
			Y: float32(basketBaseY + 0.12*scale),
			Z: float32(basketZ),
		}
		flame.addFlamePlume(flameBase, 0.068*scale, 0.30*scale, rng)
	}
}

func mtrcBuildTiki(o mtrcResolvedOpts, rng *rand.Rand, wood, metal, cloth, flame *mtrcBuilder) {
	L := o.length
	scale := L / mtrcDefaultTikiLength
	ringZ := 0.0
	if o.bracket {
		ringZ = 0.12 * scale
	}
	xf := mtrcTiltXform(math3d.Vec3{Z: float32(ringZ)}, 0)

	// Tall bamboo stake starting at Y = 0 (sharpened tip) with segmented bamboo nodes.
	poleTopY := L * 0.78
	poleR := 0.022 * scale
	var bambooProf []mtrcLathePt
	bambooProf = append(bambooProf,
		mtrcLathePt{y: 0.0, r: 0.003 * scale},
		mtrcLathePt{y: 0.10 * scale, r: poleR * 0.92},
	)
	segments := 5
	for s := 1; s <= segments; s++ {
		yNode := 0.10*scale + (poleTopY-0.10*scale)*float64(s)/float64(segments)
		yPre := yNode - 0.02*scale
		if yPre > bambooProf[len(bambooProf)-1].y+0.01 {
			bambooProf = append(bambooProf, mtrcLathePt{y: yPre, r: poleR})
		}
		bambooProf = append(bambooProf,
			mtrcLathePt{y: yNode, r: poleR * 1.18},
			mtrcLathePt{y: yNode + 0.015*scale, r: poleR * 1.02},
		)
	}
	wood.AddLathe(bambooProf, 12, true, true, xf, 0.006*scale, rng)

	// Woven rattan/cloth flared collar basket cradling the oil canister.
	collarBot := poleTopY - 0.06*scale
	collarTop := poleTopY + 0.24*scale
	collarProf := []mtrcLathePt{
		{y: collarBot, r: poleR * 1.25},
		{y: collarBot + 0.06*scale, r: 0.044 * scale},
		{y: collarBot + 0.14*scale, r: 0.062 * scale},
		{y: collarTop, r: 0.072 * scale},
		{y: collarTop + 0.015*scale, r: 0.066 * scale},
	}
	cloth.AddLathe(collarProf, 14, true, true, xf, 0.002*scale, rng)
	// Woven horizontal binding bands on the tiki collar.
	cloth.AddTorusRing(math3d.Vec3{Y: float32(collarBot + 0.02*scale)}, 0.032*scale, 0.007*scale, 14, 6, xf)
	cloth.AddTorusRing(math3d.Vec3{Y: float32(collarTop - 0.01*scale)}, 0.073*scale, 0.0075*scale, 16, 6, xf)

	// Cylindrical metal oil reservoir canister & wick nozzle at top.
	canBot := collarTop - 0.04*scale
	canTop := L
	canProf := []mtrcLathePt{
		{y: canBot, r: 0.052 * scale},
		{y: canTop - 0.05*scale, r: 0.054 * scale},
		{y: canTop - 0.025*scale, r: 0.034 * scale},
		{y: canTop - 0.02*scale, r: 0.016 * scale},
		{y: canTop, r: 0.015 * scale},
	}
	metal.AddLathe(canProf, 14, true, true, xf, 0, nil)

	// Braided cloth wick protruding from canister nozzle.
	wickProf := []mtrcLathePt{
		{y: canTop - 0.005*scale, r: 0.010 * scale},
		{y: canTop + 0.035*scale, r: 0.009 * scale},
		{y: canTop + 0.045*scale, r: 0.005 * scale},
	}
	cloth.AddLathe(wickProf, 8, false, true, xf, 0, nil)

	if o.bracket {
		mtrcAddWallBracket(metal, L*0.50, L*0.52, ringZ, poleR*1.4, false)
	}

	if o.lit {
		flame.addFlamePlume(xf.Point(math3d.Vec3{Y: float32(canTop + 0.03*scale)}), 0.038*scale, 0.22*scale, rng)
	}
}

func mtrcBuildArcane(o mtrcResolvedOpts, rng *rand.Rand, wood, metal, cloth, flame *mtrcBuilder) {
	L := o.length
	scale := L / mtrcDefaultLength
	ringZ := 0.0
	if o.bracket {
		ringZ = 0.13 * scale
	}
	xf := mtrcTiltXform(math3d.Vec3{Z: float32(ringZ)}, 0)

	// Sculpted dark wood/obsidian handle centered around grip, rising into gilded sconce prongs.
	botY := -0.32 * L
	collarY := 0.36 * L

	handleProf := []mtrcLathePt{
		{y: botY, r: 0.014 * scale},
		{y: -0.10 * L, r: 0.018 * scale},
		{y: 0.12 * L, r: 0.022 * scale},
		{y: collarY, r: 0.028 * scale},
	}
	wood.AddLathe(handleProf, 12, true, true, xf, 0, nil)

	// Ornate gilded metallic pommel spire & lotus collar cup.
	pommelProf := []mtrcLathePt{
		{y: botY - 0.055*scale, r: 0.002 * scale},
		{y: botY - 0.02*scale, r: 0.022 * scale},
		{y: botY + 0.02*scale, r: 0.017 * scale},
	}
	metal.AddLathe(pommelProf, 8, true, true, xf, 0, nil)

	collarProf := []mtrcLathePt{
		{y: collarY - 0.03*L, r: 0.026 * scale},
		{y: collarY, r: 0.042 * scale},
		{y: collarY + 0.03*L, r: 0.052 * scale},
		{y: collarY + 0.045*L, r: 0.040 * scale},
	}
	metal.AddLathe(collarProf, 12, true, true, xf, 0, nil)
	metal.AddTorusRing(math3d.Vec3{Y: float32(0.08 * L)}, 0.024*scale, 0.005*scale, 12, 6, xf)

	// 4 curved gilded metallic prongs/petals cupping the hovering crystal.
	prongCount := 4
	prongBaseY := collarY + 0.035*L
	prongMidY := collarY + 0.14*L
	prongTipY := collarY + 0.25*L
	for i := range prongCount {
		ang := float64(i)*(2.0*math.Pi/float64(prongCount)) + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := xf.Point(math3d.Vec3{X: float32(0.038 * scale * ca), Y: float32(prongBaseY), Z: float32(-0.038 * scale * sa)})
		p1 := xf.Point(math3d.Vec3{X: float32(0.072 * scale * ca), Y: float32(prongMidY), Z: float32(-0.072 * scale * sa)})
		p2 := xf.Point(math3d.Vec3{X: float32(0.056 * scale * ca), Y: float32(prongTipY), Z: float32(-0.056 * scale * sa)})
		metal.AddTube(p0, p1, 0.008*scale, 0.0065*scale, 6, true, true)
		metal.AddTube(p1, p2, 0.0065*scale, 0.002*scale, 6, true, true)
	}

	if o.bracket {
		mtrcAddWallBracket(metal, 0.04*L, 0.08*L, ringZ, 0.028*scale, true)
	}

	// Hovering faceted fire-crystal suspended between the gilded prongs.
	crystalCenter := xf.Point(math3d.Vec3{Y: float32(collarY + 0.22*L)})
	crystalTiltX := (rng.Float64() - 0.5) * 0.12
	crystalTiltZ := (rng.Float64() - 0.5) * 0.12
	if o.lit {
		flame.addFacetedCrystal(crystalCenter, 0.044*scale, 0.115*scale, 6, crystalTiltX, crystalTiltZ)
		// 3 small orbiting crystal shards around the core crystal.
		baseAng := rng.Float64() * 2.0 * math.Pi
		for k := range 3 {
			ang := baseAng + float64(k)*(2.0*math.Pi/3.0)
			rOrb := 0.068 * scale
			sc := math3d.Vec3{
				X: crystalCenter.X + float32(math.Cos(ang)*rOrb),
				Y: crystalCenter.Y + float32((rng.Float64()-0.3)*0.05*scale),
				Z: crystalCenter.Z - float32(math.Sin(ang)*rOrb),
			}
			flame.addFacetedCrystal(sc, 0.013*scale, 0.032*scale, 5, 0.35*math.Sin(ang), -0.35*math.Cos(ang))
		}
	} else {
		// Extinguished/dormant crystal with zero emissive glow.
		cloth.addFacetedCrystal(crystalCenter, 0.040*scale, 0.105*scale, 6, crystalTiltX, crystalTiltZ)
	}
}

func mtrcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

// BuildMeshTorch generates a procedural torch prop and returns its scenemodel.Built and MeshTorchReport.
func BuildMeshTorch(opts MeshTorchOptions) (*scenemodel.Built, MeshTorchReport, error) {
	o, err := mtrcResolveOptions(opts)
	if err != nil {
		return nil, MeshTorchReport{}, err
	}

	rng := rand.New(rand.NewSource(o.seed))
	wood := &mtrcBuilder{}
	metal := &mtrcBuilder{}
	cloth := &mtrcBuilder{}
	flame := &mtrcBuilder{}

	switch o.style {
	case "sconce":
		mtrcBuildSconce(o, rng, wood, metal, cloth, flame)
	case "handheld":
		mtrcBuildHandheld(o, rng, wood, metal, cloth, flame)
	case "cage":
		mtrcBuildCage(o, rng, wood, metal, cloth, flame)
	case "tiki":
		mtrcBuildTiki(o, rng, wood, metal, cloth, flame)
	case "arcane":
		mtrcBuildArcane(o, rng, wood, metal, cloth, flame)
	}

	metalRough := mtrcMetalRoughness
	metalMet := mtrcMetalMetallic
	if o.style == "arcane" {
		metalRough = mtrcArcaneRoughness
		metalMet = mtrcArcaneMetallic
	}

	type mtrcSlot struct {
		name      string
		builder   *mtrcBuilder
		color     math3d.Vec4
		roughness float64
		metallic  float64
		emissive  math3d.Vec3
	}

	slots := []mtrcSlot{
		{
			name:      "wood",
			builder:   wood,
			color:     o.woodColor,
			roughness: mtrcWoodRoughness,
			metallic:  0,
		},
		{
			name:      "metal",
			builder:   metal,
			color:     o.metalColor,
			roughness: metalRough,
			metallic:  metalMet,
		},
		{
			name:      "cloth",
			builder:   cloth,
			color:     o.clothColor,
			roughness: mtrcClothRoughness,
			metallic:  0,
		},
		{
			name:      "flame",
			builder:   flame,
			color:     o.flameColor,
			roughness: mtrcFlameRoughness,
			metallic:  0,
			emissive: math3d.Vec3{
				X: o.flameColor.X * mtrcFlameEmissive,
				Y: o.flameColor.Y * mtrcFlameEmissive,
				Z: o.flameColor.Z * mtrcFlameEmissive,
			},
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
			Indices:   authorwinding.WithArea(sl.builder.pos, sl.builder.idx),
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
		bMin[axis] = mtrcCleanZero(bMin[axis])
		bMax[axis] = mtrcCleanZero(bMax[axis])
	}

	nodeName := "torch_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshTorchReport{}, err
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

	report := MeshTorchReport{
		Style:       o.style,
		Length:      o.length,
		Lit:         o.lit,
		Bracket:     o.bracket,
		Seed:        o.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, report, nil
}

// WriteMeshTorchGLB generates a procedural torch prop and writes it atomically as a GLB file.
func WriteMeshTorchGLB(outPath string, opts MeshTorchOptions) (MeshTorchReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshTorchReport{}, fmt.Errorf("gen mesh torch: output path is required")
	}
	built, report, err := BuildMeshTorch(opts)
	if err != nil {
		return MeshTorchReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTorchReport{}, fmt.Errorf("gen mesh torch: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTorchReport{}, err
	}
	if err := mtrcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTorchReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mtrcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtorch-*.tmp")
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
