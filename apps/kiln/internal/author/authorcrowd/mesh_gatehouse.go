package authorcrowd

import (
	"fmt"
	"math"
	"math/rand"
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

// MeshGatehouseStyle selects the fortification architecture and gate mechanism for BuildMeshGatehouse.
type MeshGatehouseStyle string

const (
	// MeshGatehouseCastle is a twin-drum-tower medieval stone gatehouse with a vaulted carriageway, crenellations, arrow slits, and a vertically sliding spiked iron portcullis.
	MeshGatehouseCastle MeshGatehouseStyle = "castle"
	// MeshGatehouseDrawbridge is a stone fortress gatehouse with a front hinged timber-and-iron drawbridge deck suspended by twin diagonal iron chains.
	MeshGatehouseDrawbridge MeshGatehouseStyle = "drawbridge"
	// MeshGatehousePalisade is a heavy log-palisade frontier fort gatehouse with twin elevated wooden watch platforms, heavy timber lintel, and twin swinging plank gates.
	MeshGatehousePalisade MeshGatehouseStyle = "palisade"
	// MeshGatehouseEastern is an imperial East-Asian stone-base city gatehouse (yaguramon) with a vaulted tunnel, timber upper guardhouse, and sweeping curved tiled hip-and-gable roof.
	MeshGatehouseEastern MeshGatehouseStyle = "eastern"
	// MeshGatehouseSciFi is a futuristic armored perimeter bulkhead gatehouse with angled blast pylons, sliding segmented steel blast doors, and status beacons.
	MeshGatehouseSciFi MeshGatehouseStyle = "scifi"
)

const (
	mgthDefaultStyle  = MeshGatehouseCastle
	mgthDefaultWidth  = 10.0
	mgthDefaultHeight = 8.5
	mgthDefaultOpen   = 0.5
	mgthAreaEps       = 1e-10
	mgthNormalEps     = 1e-12
)

// MeshGatehouseOptions configures BuildMeshGatehouse and WriteMeshGatehouseGLB.
type MeshGatehouseOptions struct {
	// Style selects the gatehouse architecture (default "castle").
	Style MeshGatehouseStyle
	// Width is the overall gatehouse span along X in metres (> 0, default 10.0).
	Width float64
	// Height is the tower parapet height in metres (> 0, default 8.5).
	Height float64
	// Open is the gate/portcullis/drawbridge opening factor in [0, 1] (0 = sealed shut, 1 = fully open, default 0.5).
	Open float64
	// WallColor overrides the sRGB #RRGGBB masonry/log/pylon wall material colour when non-empty.
	WallColor string
	// GateColor overrides the sRGB #RRGGBB portcullis/drawbridge/door material colour when non-empty.
	GateColor string
	// TrimColor overrides the sRGB #RRGGBB iron/roof/accent trim material colour when non-empty.
	TrimColor string
	// Seed introduces deterministic subtle stone/timber variation when non-zero.
	Seed int64
}

// DefaultMeshGatehouseOptions returns the default procedural gatehouse generator options.
func DefaultMeshGatehouseOptions() MeshGatehouseOptions {
	return MeshGatehouseOptions{
		Style:  mgthDefaultStyle,
		Width:  mgthDefaultWidth,
		Height: mgthDefaultHeight,
		Open:   mgthDefaultOpen,
		Seed:   0,
	}
}

// MeshGatehouseReport summarizes a BuildMeshGatehouse or WriteMeshGatehouseGLB run.
type MeshGatehouseReport struct {
	Output    string  `json:"output,omitempty"`
	Style     string  `json:"style"`
	Width     float64 `json:"width"`
	Height    float64 `json:"height"`
	Open      float64 `json:"open"`
	Seed      int64   `json:"seed"`
	WallColor string  `json:"wallColor"`
	GateColor string  `json:"gateColor"`
	TrimColor string  `json:"trimColor"`
	Materials int     `json:"materials"`
	Vertices  int     `json:"vertices"`
	Triangles int     `json:"triangles"`
	MinY      float64 `json:"minY"`
	MaxY      float64 `json:"maxY"`
}

type mgthStylePalette struct {
	wallHex   string
	gateHex   string
	trimHex   string
	wallRough float32
	wallMetal float32
	gateRough float32
	gateMetal float32
	trimRough float32
	trimMetal float32
}

func mgthPaletteForStyle(style MeshGatehouseStyle) (mgthStylePalette, bool) {
	switch style {
	case MeshGatehouseCastle:
		return mgthStylePalette{
			wallHex: "#7E7B74", gateHex: "#2F3236", trimHex: "#5A564F",
			wallRough: 0.90, wallMetal: 0.0,
			gateRough: 0.42, gateMetal: 0.82,
			trimRough: 0.85, trimMetal: 0.05,
		}, true
	case MeshGatehouseDrawbridge:
		return mgthStylePalette{
			wallHex: "#76736C", gateHex: "#6E4B2E", trimHex: "#30343A",
			wallRough: 0.91, wallMetal: 0.0,
			gateRough: 0.82, gateMetal: 0.0,
			trimRough: 0.40, trimMetal: 0.85,
		}, true
	case MeshGatehousePalisade:
		return mgthStylePalette{
			wallHex: "#6B4C32", gateHex: "#543924", trimHex: "#3B3D40",
			wallRough: 0.88, wallMetal: 0.0,
			gateRough: 0.84, gateMetal: 0.0,
			trimRough: 0.48, trimMetal: 0.72,
		}, true
	case MeshGatehouseEastern:
		return mgthStylePalette{
			wallHex: "#8C8982", gateHex: "#6E2B23", trimHex: "#343A42",
			wallRough: 0.88, wallMetal: 0.0,
			gateRough: 0.62, gateMetal: 0.05,
			trimRough: 0.55, trimMetal: 0.18,
		}, true
	case MeshGatehouseSciFi:
		return mgthStylePalette{
			wallHex: "#58606A", gateHex: "#3A434E", trimHex: "#E09624",
			wallRough: 0.62, wallMetal: 0.35,
			gateRough: 0.36, gateMetal: 0.82,
			trimRough: 0.28, trimMetal: 0.45,
		}, true
	default:
		return mgthStylePalette{}, false
	}
}

type mgthNormalizedOpts struct {
	style   MeshGatehouseStyle
	width   float64
	height  float64
	open    float64
	seed    int64
	wallHex string
	gateHex string
	trimHex string
	wallLin [3]float32
	gateLin [3]float32
	trimLin [3]float32
	palette mgthStylePalette
}

func mgthIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgthParseHexColor(input, fallback, fieldName string) (string, [3]float32, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, fmt.Errorf("gen mesh gatehouse: %s %q must be #RRGGBB", fieldName, input)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, fmt.Errorf("gen mesh gatehouse: invalid hex %s %q", fieldName, input)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	norm := "#" + strings.ToUpper(hexStr)
	return norm, [3]float32{
		float32(SrgbToLinear(r)),
		float32(SrgbToLinear(g)),
		float32(SrgbToLinear(b)),
	}, nil
}

func mgthNormalizeOptions(opts MeshGatehouseOptions) (mgthNormalizedOpts, error) {
	style := MeshGatehouseStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = mgthDefaultStyle
	}
	pal, ok := mgthPaletteForStyle(style)
	if !ok {
		return mgthNormalizedOpts{}, diag.Usagef("-style must be castle, drawbridge, palisade, eastern, or scifi, got %q", opts.Style)
	}
	if !mgthIsFinite(opts.Width) || opts.Width <= 0 {
		return mgthNormalizedOpts{}, fmt.Errorf("gen mesh gatehouse: width must be finite and > 0, got %v", opts.Width)
	}
	if !mgthIsFinite(opts.Height) || opts.Height <= 0 {
		return mgthNormalizedOpts{}, fmt.Errorf("gen mesh gatehouse: height must be finite and > 0, got %v", opts.Height)
	}
	if !mgthIsFinite(opts.Open) || opts.Open < 0 || opts.Open > 1 {
		return mgthNormalizedOpts{}, fmt.Errorf("gen mesh gatehouse: open must be finite and in [0, 1], got %v", opts.Open)
	}
	wallHex, wallLin, err := mgthParseHexColor(opts.WallColor, pal.wallHex, "wall-color")
	if err != nil {
		return mgthNormalizedOpts{}, err
	}
	gateHex, gateLin, err := mgthParseHexColor(opts.GateColor, pal.gateHex, "gate-color")
	if err != nil {
		return mgthNormalizedOpts{}, err
	}
	trimHex, trimLin, err := mgthParseHexColor(opts.TrimColor, pal.trimHex, "trim-color")
	if err != nil {
		return mgthNormalizedOpts{}, err
	}
	return mgthNormalizedOpts{
		style:   style,
		width:   opts.Width,
		height:  opts.Height,
		open:    opts.Open,
		seed:    opts.Seed,
		wallHex: wallHex,
		gateHex: gateHex,
		trimHex: trimHex,
		wallLin: wallLin,
		gateLin: gateLin,
		trimLin: trimLin,
		palette: pal,
	}, nil
}

// mgthVec3 is a float64 3D vector helper for clean geometry construction before float32 packing.
type mgthVec3 struct {
	x, y, z float64
}

func mgthV(x, y, z float64) mgthVec3 { return mgthVec3{x: x, y: y, z: z} }

func (a mgthVec3) Add(b mgthVec3) mgthVec3 { return mgthVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a mgthVec3) Sub(b mgthVec3) mgthVec3 { return mgthVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a mgthVec3) Scale(s float64) mgthVec3 { return mgthVec3{a.x * s, a.y * s, a.z * s} }

func (a mgthVec3) Dot(b mgthVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mgthVec3) Len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func (a mgthVec3) Cross(b mgthVec3) mgthVec3 {
	return mgthVec3{a.y*b.z - a.z*b.y, a.z*b.x - a.x*b.z, a.x*b.y - a.y*b.x}
}

func (a mgthVec3) Norm() mgthVec3 {
	l := a.Len()
	if l <= mgthNormalEps {
		return mgthVec3{0, 1, 0}
	}
	return mgthVec3{a.x / l, a.y / l, a.z / l}
}

func (a mgthVec3) To32() math3d.Vec3 {
	return math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)}
}

// mgthPartBuilder accumulates indexed triangle geometry for one material bucket.
type mgthPartBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mgthPartBuilder) AddVertex(p, n mgthVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p.To32())
	b.normals = append(b.normals, n.Norm().To32())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mgthPartBuilder) AddTri(p0, p1, p2, n0, n1, n2 mgthVec3, u0, v0, u1, v1, u2, v2 float64) {
	cross := p1.Sub(p0).Cross(p2.Sub(p0))
	if cross.Len() <= mgthAreaEps {
		return
	}
	i0 := b.AddVertex(p0, n0, u0, v0)
	i1 := b.AddVertex(p1, n1, u1, v1)
	i2 := b.AddVertex(p2, n2, u2, v2)
	b.indices = append(b.indices, i0, i1, i2)
}

// addFlatQuad emits a CCW quad (p0, p1, p2, p3) with outward face normal (p1-p0) x (p2-p0).
func (b *mgthPartBuilder) AddFlatQuad(p0, p1, p2, p3 mgthVec3, u0, v0, u1, v1 float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0))
	if n.Len() <= mgthAreaEps {
		n = p2.Sub(p0).Cross(p3.Sub(p0))
		if n.Len() <= mgthAreaEps {
			return
		}
	}
	n = n.Norm()
	b.AddTri(p0, p1, p2, n, n, n, u0, v0, u1, v0, u1, v1)
	b.AddTri(p0, p2, p3, n, n, n, u0, v0, u1, v1, u0, v1)
}

// addOrientedBox emits a closed 6-face box centered at origin with orthonormal right-handed frame (ax, ay, az).
func (b *mgthPartBuilder) AddOrientedBox(origin, ax, ay, az mgthVec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	ax = ax.Norm()
	ay = ay.Norm()
	az = ax.Cross(ay).Norm()
	ay = az.Cross(ax).Norm()

	corner := func(sx, sy, sz float64) mgthVec3 {
		return origin.Add(ax.Scale(sx * hx)).Add(ay.Scale(sy * hy)).Add(az.Scale(sz * hz))
	}
	p000 := corner(-1, -1, -1)
	p100 := corner(+1, -1, -1)
	p110 := corner(+1, +1, -1)
	p010 := corner(-1, +1, -1)
	p001 := corner(-1, -1, +1)
	p101 := corner(+1, -1, +1)
	p111 := corner(+1, +1, +1)
	p011 := corner(-1, +1, +1)

	// +Z face
	b.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z face
	b.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	// +X face
	b.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	// -X face
	b.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y face
	b.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y face
	b.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

func (b *mgthPartBuilder) AddBox(center, size mgthVec3) {
	b.AddOrientedBox(center, mgthV(1, 0, 0), mgthV(0, 1, 0), mgthV(0, 0, 1), size.x*0.5, size.y*0.5, size.z*0.5)
}

func (b *mgthPartBuilder) AddBoxMinMax(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	b.AddBox(
		mgthV((x0+x1)*0.5, (y0+y1)*0.5, (z0+z1)*0.5),
		mgthV(x1-x0, y1-y0, z1-z0),
	)
}

// addTaperedBlock emits a vertical 4-sided frustum (battered stone block / tapered pylon) centered at (cx, cz).
func (b *mgthPartBuilder) addTaperedBlock(cx, cz, y0, y1, w0, d0, w1, d1 float64) {
	if y1 <= y0 || w0 <= 0 || d0 <= 0 || w1 <= 0 || d1 <= 0 {
		return
	}
	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5

	p000 := mgthV(cx-hw0, y0, cz-hd0)
	p100 := mgthV(cx+hw0, y0, cz-hd0)
	p101 := mgthV(cx+hw0, y0, cz+hd0)
	p001 := mgthV(cx-hw0, y0, cz+hd0)

	p010 := mgthV(cx-hw1, y1, cz-hd1)
	p110 := mgthV(cx+hw1, y1, cz-hd1)
	p111 := mgthV(cx+hw1, y1, cz+hd1)
	p011 := mgthV(cx-hw1, y1, cz+hd1)

	b.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	b.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	b.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	b.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	b.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	b.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

// addStrut emits a square-section beam from point a to point c with cross-section width 2*halfW.
func (b *mgthPartBuilder) AddStrut(a, c mgthVec3, halfW float64) {
	d := c.Sub(a)
	length := d.Len()
	if length <= 1e-6 || halfW <= 0 {
		return
	}
	ay := d.Scale(1.0 / length)
	ref := mgthV(0, 1, 0)
	if math.Abs(ay.Dot(ref)) > 0.92 {
		ref = mgthV(1, 0, 0)
	}
	ax := ref.Cross(ay).Norm()
	az := ax.Cross(ay).Norm()
	mid := a.Add(c).Scale(0.5)
	b.AddOrientedBox(mid, ax, ay, az, halfW, length*0.5, halfW)
}

// addCylinderAt emits a vertical tapered cylinder/prism centered at (cx, cz) from y0 to y1.
func (b *mgthPartBuilder) addCylinderAt(cx, cz, y0, y1, r0, r1 float64, sides int, phase float64, smooth, capBottom, capTop bool) {
	if sides < 3 || y1 <= y0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	for i := range sides {
		t0 := phase + 2*math.Pi*float64(i)/float64(sides)
		t1 := phase + 2*math.Pi*float64(i+1)/float64(sides)
		s0, c0 := math.Sin(t0), math.Cos(t0)
		s1, c1 := math.Sin(t1), math.Cos(t1)

		p0 := mgthV(cx+r0*s0, y0, cz+r0*c0)
		p1 := mgthV(cx+r0*s1, y0, cz+r0*c1)
		p2 := mgthV(cx+r1*s1, y1, cz+r1*c1)
		p3 := mgthV(cx+r1*s0, y1, cz+r1*c0)

		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)

		if smooth {
			n0 := mgthV(nr*s0, ny, nr*c0).Norm()
			n1 := mgthV(nr*s1, ny, nr*c1).Norm()
			if r1 > 1e-6 && r0 > 1e-6 {
				b.AddTri(p0, p1, p2, n0, n1, n1, u0, 0, u1, 0, u1, 1)
				b.AddTri(p0, p2, p3, n0, n1, n0, u0, 0, u1, 1, u0, 1)
			} else if r1 <= 1e-6 {
				apexN := mgthV(nr*math.Sin((t0+t1)*0.5), ny, nr*math.Cos((t0+t1)*0.5)).Norm()
				b.AddTri(p0, p1, p2, n0, n1, apexN, u0, 0, u1, 0, (u0+u1)*0.5, 1)
			} else {
				apexN := mgthV(nr*math.Sin((t0+t1)*0.5), ny, nr*math.Cos((t0+t1)*0.5)).Norm()
				b.AddTri(p0, p2, p3, apexN, n1, n0, (u0+u1)*0.5, 0, u1, 1, u0, 1)
			}
		} else {
			if r1 > 1e-6 && r0 > 1e-6 {
				b.AddFlatQuad(p0, p1, p2, p3, u0, 0, u1, 1)
			} else if r1 <= 1e-6 {
				n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
				b.AddTri(p0, p1, p2, n, n, n, u0, 0, u1, 0, (u0+u1)*0.5, 1)
			} else {
				n := p2.Sub(p0).Cross(p3.Sub(p0)).Norm()
				b.AddTri(p0, p2, p3, n, n, n, (u0+u1)*0.5, 0, u1, 1, u0, 1)
			}
		}

		if capBottom && r0 > 1e-6 {
			center := mgthV(cx, y0, cz)
			dn := mgthV(0, -1, 0)
			b.AddTri(center, p1, p0, dn, dn, dn, 0.5, 0.5, 0.5+0.5*s1, 0.5+0.5*c1, 0.5+0.5*s0, 0.5+0.5*c0)
		}
		if capTop && r1 > 1e-6 {
			center := mgthV(cx, y1, cz)
			un := mgthV(0, 1, 0)
			b.AddTri(center, p3, p2, un, un, un, 0.5, 0.5, 0.5+0.5*s0, 0.5+0.5*c0, 0.5+0.5*s1, 0.5+0.5*c1)
		}
	}
}

// addArchwayBridge emits a solid vaulted spandrel wall above a semicircular carriageway arch
// spanning [xCenter-archR, xCenter+archR] from springY to topY between zBack and zFront (zFront > zBack).
func (b *mgthPartBuilder) addArchwayBridge(xCenter, zFront, zBack, archR, springY, topY float64, segments int) {
	if segments < 4 || archR <= 0 || topY <= springY+archR || zFront <= zBack {
		return
	}
	for i := range segments {
		a0 := math.Pi * float64(i) / float64(segments)
		a1 := math.Pi * float64(i+1) / float64(segments)
		ax0 := xCenter + archR*math.Cos(a0)
		ay0 := springY + archR*math.Sin(a0)
		ax1 := xCenter + archR*math.Cos(a1)
		ay1 := springY + archR*math.Sin(a1)

		u0 := float64(i) / float64(segments)
		u1 := float64(i+1) / float64(segments)

		// Front spandrel (+Z)
		b.AddFlatQuad(
			mgthV(ax1, ay1, zFront),
			mgthV(ax0, ay0, zFront),
			mgthV(ax0, topY, zFront),
			mgthV(ax1, topY, zFront),
			u0, 0, u1, 1,
		)
		// Back spandrel (-Z)
		b.AddFlatQuad(
			mgthV(ax0, ay0, zBack),
			mgthV(ax1, ay1, zBack),
			mgthV(ax1, topY, zBack),
			mgthV(ax0, topY, zBack),
			u0, 0, u1, 1,
		)
		// Top deck (+Y)
		b.AddFlatQuad(
			mgthV(ax1, topY, zFront),
			mgthV(ax0, topY, zFront),
			mgthV(ax0, topY, zBack),
			mgthV(ax1, topY, zBack),
			u0, 0, u1, 1,
		)
		// Vaulted tunnel ceiling (outward normal pointing into the carriageway)
		b.AddFlatQuad(
			mgthV(ax0, ay0, zFront),
			mgthV(ax1, ay1, zFront),
			mgthV(ax1, ay1, zBack),
			mgthV(ax0, ay0, zBack),
			u0, 0, u1, 1,
		)
	}
	// Side caps at +archR and -archR
	b.AddFlatQuad(
		mgthV(xCenter+archR, springY, zFront),
		mgthV(xCenter+archR, springY, zBack),
		mgthV(xCenter+archR, topY, zBack),
		mgthV(xCenter+archR, topY, zFront),
		0, 0, 1, 1,
	)
	b.AddFlatQuad(
		mgthV(xCenter-archR, springY, zBack),
		mgthV(xCenter-archR, springY, zFront),
		mgthV(xCenter-archR, topY, zFront),
		mgthV(xCenter-archR, topY, zBack),
		0, 0, 1, 1,
	)
}

// addArchVoussoirs emits decorative dressed stone blocks curving around an arch portal on a Z plane.
func (b *mgthPartBuilder) AddArchVoussoirs(xCenter, zFace, springY, archR, thick, radialW float64, count int) {
	if count < 3 || archR <= 0 || thick <= 0 || radialW <= 0 {
		return
	}
	for i := range count {
		a := math.Pi * (float64(i) + 0.5) / float64(count)
		rMid := archR + radialW*0.5
		cx := xCenter + rMid*math.Cos(a)
		cy := springY + rMid*math.Sin(a)
		radDir := mgthV(math.Cos(a), math.Sin(a), 0)
		tanDir := mgthV(-math.Sin(a), math.Cos(a), 0)
		arcLen := (math.Pi * rMid / float64(count)) * 0.86
		b.AddOrientedBox(mgthV(cx, cy, zFace), tanDir, radDir, mgthV(0, 0, 1), arcLen*0.5, radialW*0.5, thick*0.5)
	}
}

// addSwingingDoorLeaf emits a hinged rectangular door leaf rotated around a vertical hinge line at (hingeX, hingeZ).
// side = -1 for left leaf (extends +X when closed), +1 for right leaf (extends -X when closed).
// openAngleRad > 0 swings the leaf inward toward -Z.
func mgthAddSwingingDoorLeaf(gate, trim *mgthPartBuilder, hingeX, hingeZ, y0, y1, leafW, leafT, side, openAngleRad float64, withStuds bool) {
	dirX := -side * math.Cos(openAngleRad)
	dirZ := -math.Sin(openAngleRad)
	ax := mgthV(dirX, 0, dirZ).Norm()
	ay := mgthV(0, 1, 0)
	az := ax.Cross(ay).Norm()

	center := mgthV(hingeX, (y0+y1)*0.5, hingeZ).Add(ax.Scale(leafW * 0.5))
	gate.AddOrientedBox(center, ax, ay, az, leafW*0.5, (y1-y0)*0.5, leafT*0.5)

	// Top & bottom iron strap hinges
	strapH := (y1 - y0) * 0.065
	strapT := leafT * 0.65
	for _, frac := range []float64{0.20, 0.80} {
		sy := y0 + (y1-y0)*frac
		sCenter := mgthV(hingeX, sy, hingeZ).Add(ax.Scale(leafW * 0.42))
		trim.AddOrientedBox(sCenter, ax, ay, az, leafW*0.42, strapH*0.5, strapT)
	}

	if withStuds {
		studR := math.Min(leafW, y1-y0) * 0.032
		for _, yf := range []float64{0.34, 0.50, 0.66} {
			for _, xf := range []float64{0.25, 0.52, 0.78} {
				p := mgthV(hingeX, y0+(y1-y0)*yf, hingeZ).Add(ax.Scale(leafW * xf))
				pFront := p.Add(az.Scale(leafT * 0.55))
				pBack := p.Add(az.Scale(-leafT * 0.55))
				trim.AddOrientedBox(pFront, ax, ay, az, studR, studR, studR*0.6)
				trim.AddOrientedBox(pBack, ax, ay, az, studR, studR, studR*0.6)
			}
		}
	}
}

func mgthJitter(rng *rand.Rand, scale float64) float64 {
	if rng == nil || scale == 0 {
		return 0
	}
	return (rng.Float64()*2 - 1) * scale
}

// mgthBuildCastle constructs a twin-drum-tower medieval stone castle gatehouse with sliding spiked iron portcullis.
func mgthBuildCastle(wall, gate, trim *mgthPartBuilder, cfg mgthNormalizedOpts, rng *rand.Rand) {
	w := cfg.width
	h := cfg.height
	passW := w * 0.34
	halfPass := passW * 0.5
	depth := w * 0.40
	halfD := depth * 0.5
	towerR := w * 0.21
	towerOffset := halfPass + towerR*0.68
	springY := h * 0.34
	archR := halfPass
	if springY+archR >= h*0.80 {
		springY = h*0.80 - archR
		if springY < h*0.18 {
			springY = h * 0.18
			archR = math.Min(halfPass, h*0.60)
		}
	}
	bridgeTopY := h * 0.88

	// Twin flanking drum towers grounded at Y = 0
	for _, side := range []float64{-1, 1} {
		tx := side * towerOffset
		plinthH := h * 0.17
		wall.addCylinderAt(tx, 0, 0, plinthH, towerR*1.12, towerR, 16, 0, false, true, true)
		wall.addCylinderAt(tx, 0, plinthH, h, towerR, towerR, 16, 0, false, false, true)

		// Corbelled machicolation collar
		trim.addCylinderAt(tx, 0, h*0.89, h*0.97, towerR*0.99, towerR*1.08, 16, 0, false, true, true)
		// Parapet wall ring base
		wall.addCylinderAt(tx, 0, h*0.97, h*1.02, towerR*1.08, towerR*1.08, 16, 0, false, true, true)

		// Crenellated merlons around tower top
		const merlons = 8
		merlonH := h * 0.11
		merlonW := 2 * math.Pi * towerR * 1.04 / float64(merlons) * 0.52
		merlonT := towerR * 0.20
		for i := range merlons {
			ang := 2*math.Pi*float64(i)/float64(merlons) + 0.18
			radDir := mgthV(math.Sin(ang), 0, math.Cos(ang))
			tanDir := mgthV(math.Cos(ang), 0, -math.Sin(ang))
			mh := merlonH + mgthJitter(rng, merlonH*0.08)
			mr := towerR*1.08 - merlonT*0.5
			center := mgthV(tx+mr*radDir.x, h*1.02+mh*0.5, mr*radDir.z)
			wall.AddOrientedBox(center, tanDir, mgthV(0, 1, 0), radDir, merlonW*0.5, mh*0.5, merlonT*0.5)
			// Stone coping cap on merlon
			capCenter := mgthV(tx+mr*radDir.x, h*1.02+mh+merlonH*0.10, mr*radDir.z)
			trim.AddOrientedBox(capCenter, tanDir, mgthV(0, 1, 0), radDir, merlonW*0.56, merlonH*0.10, merlonT*0.58)
		}

		// Arrow slits on front face of each drum tower
		for _, yf := range []float64{0.44, 0.72} {
			sy := h * yf
			slitH := h * 0.14
			slitW := towerR * 0.16
			frameT := towerR * 0.10
			zPos := towerR * 0.96
			trim.AddBox(mgthV(tx-slitW*0.65, sy, zPos), mgthV(slitW*0.45, slitH, frameT))
			trim.AddBox(mgthV(tx+slitW*0.65, sy, zPos), mgthV(slitW*0.45, slitH, frameT))
			trim.AddBox(mgthV(tx, sy+slitH*0.5+slitW*0.2, zPos), mgthV(slitW*1.8, slitW*0.42, frameT))
			trim.AddBox(mgthV(tx, sy-slitH*0.5-slitW*0.2, zPos), mgthV(slitW*1.8, slitW*0.42, frameT))
			// Cross-slit horizontal bar
			trim.AddBox(mgthV(tx, sy, zPos+frameT*0.15), mgthV(slitW*1.2, slitW*0.25, frameT*0.6))
		}
	}

	// Central gatehouse piers flanking the carriageway
	pierOuter := towerOffset
	for _, side := range []float64{-1, 1} {
		x0 := side * halfPass
		x1 := side * pierOuter
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		wall.AddBoxMinMax(x0, x1, 0, bridgeTopY, -halfD, halfD)
	}

	// Vaulted arched carriageway tunnel
	wall.addArchwayBridge(0, halfD, -halfD, archR, springY, bridgeTopY, 12)
	// Dressed arch voussoirs on front and rear portals
	trim.AddArchVoussoirs(0, halfD+depth*0.03, springY, archR, depth*0.07, archR*0.18, 9)
	trim.AddArchVoussoirs(0, -halfD-depth*0.03, springY, archR, depth*0.07, archR*0.18, 9)

	// Upper central parapet bridge & corbel ledge
	wall.AddBoxMinMax(-towerOffset, towerOffset, bridgeTopY, h, -halfD, halfD)
	trim.AddBoxMinMax(-towerOffset*0.86, towerOffset*0.86, h*0.86, h*0.91, halfD-depth*0.04, halfD+depth*0.09)
	trim.AddBoxMinMax(-towerOffset*0.86, towerOffset*0.86, h*0.86, h*0.91, -halfD-depth*0.09, -halfD+depth*0.04)

	// Central front & rear crenellations
	const bridgeMerlons = 4
	bSpan := passW * 1.05
	bStep := bSpan / float64(bridgeMerlons)
	bMerlonH := h * 0.11
	bMerlonT := depth * 0.14
	for i := range bridgeMerlons {
		mx := -bSpan*0.5 + bStep*(float64(i)+0.5)
		mh := bMerlonH + mgthJitter(rng, bMerlonH*0.08)
		wall.AddBox(mgthV(mx, h+mh*0.5, halfD-bMerlonT*0.5), mgthV(bStep*0.56, mh, bMerlonT))
		trim.AddBox(mgthV(mx, h+mh+bMerlonH*0.09, halfD-bMerlonT*0.5), mgthV(bStep*0.62, bMerlonH*0.18, bMerlonT*1.12))
		wall.AddBox(mgthV(mx, h+mh*0.5, -halfD+bMerlonT*0.5), mgthV(bStep*0.56, mh, bMerlonT))
	}

	// Vertically sliding spiked iron portcullis grille
	portW := passW * 0.94
	portZ := halfD * 0.62
	barR := math.Max(0.035, passW*0.016)
	spikeH := math.Max(0.18, passW*0.08)
	portH := (springY + archR*0.92) - spikeH
	lift := cfg.open * (springY + archR*0.65)
	baseY := lift + spikeH

	// Outer iron frame
	gate.AddBox(mgthV(-portW*0.5+barR, baseY+portH*0.5, portZ), mgthV(barR*2.4, portH, barR*2.4))
	gate.AddBox(mgthV(portW*0.5-barR, baseY+portH*0.5, portZ), mgthV(barR*2.4, portH, barR*2.4))
	gate.AddBox(mgthV(0, baseY+barR, portZ), mgthV(portW, barR*2.4, barR*2.4))
	gate.AddBox(mgthV(0, baseY+portH-barR, portZ), mgthV(portW, barR*2.4, barR*2.4))

	// Vertical iron bars with bottom spikes
	const vBars = 7
	for i := range vBars {
		bx := -portW*0.44 + portW*0.88*float64(i)/float64(vBars-1)
		gate.AddBox(mgthV(bx, baseY+portH*0.5, portZ), mgthV(barR*1.8, portH, barR*1.8))
		// Tapered iron spike pointing downward (tip at y = lift >= 0)
		gate.addCylinderAt(bx, portZ, lift, baseY, 0, barR*1.3, 4, math.Pi*0.25, false, false, true)
	}
	// Horizontal crossbars
	const hBars = 4
	for i := 1; i <= hBars; i++ {
		by := baseY + portH*float64(i)/float64(hBars+1)
		gate.AddBox(mgthV(0, by, portZ), mgthV(portW, barR*1.6, barR*2.0))
	}
}

// mgthBuildDrawbridge constructs a stone fortress gatehouse with a hinged timber-and-iron drawbridge deck and twin diagonal chains.
func mgthBuildDrawbridge(wall, gate, trim *mgthPartBuilder, cfg mgthNormalizedOpts, rng *rand.Rand) {
	w := cfg.width
	h := cfg.height
	passW := w * 0.36
	halfPass := passW * 0.5
	depth := w * 0.38
	halfD := depth * 0.5
	towerW := (w - passW) * 0.5
	springY := h * 0.34
	archR := halfPass
	if springY+archR >= h*0.76 {
		springY = h*0.76 - archR
		if springY < h*0.18 {
			springY = h * 0.18
			archR = math.Min(halfPass, h*0.56)
		}
	}
	bridgeTopY := h * 0.84

	// Twin square fortified towers with battered plinths
	for _, side := range []float64{-1, 1} {
		tx := side * (halfPass + towerW*0.5)
		plinthH := h * 0.16
		wall.addTaperedBlock(tx, 0, 0, plinthH, towerW*1.08, depth*1.12, towerW, depth)
		wall.AddBoxMinMax(tx-towerW*0.5, tx+towerW*0.5, plinthH, h, -halfD, halfD)

		// Tower cornice trim
		trim.AddBoxMinMax(tx-towerW*0.54, tx+towerW*0.54, h*0.92, h*0.97, -halfD*1.06, halfD*1.06)

		// Crenellated corner & mid merlons on tower roof
		merlonH := h * 0.12
		mW := towerW * 0.28
		mT := depth * 0.16
		for _, sx := range []float64{-0.35, 0.35} {
			for _, sz := range []float64{-1, 1} {
				mh := merlonH + mgthJitter(rng, merlonH*0.07)
				wall.AddBox(mgthV(tx+sx*towerW, h+mh*0.5, sz*(halfD-mT*0.5)), mgthV(mW, mh, mT))
			}
		}
		// Side merlon
		wall.AddBox(mgthV(tx+side*(towerW*0.5-mT*0.5), h+merlonH*0.5, 0), mgthV(mT, merlonH, depth*0.36))
	}

	// Central vaulted archway and upper parapet
	wall.addArchwayBridge(0, halfD, -halfD, archR, springY, bridgeTopY, 12)
	wall.AddBoxMinMax(-halfPass, halfPass, bridgeTopY, h*0.95, -halfD, halfD)
	trim.AddArchVoussoirs(0, halfD+depth*0.03, springY, archR, depth*0.06, archR*0.16, 9)

	// Central parapet merlons
	const cMerlons = 3
	for i := range cMerlons {
		mx := -halfPass*0.72 + passW*0.72*float64(i)/float64(cMerlons-1)
		mh := h*0.10 + mgthJitter(rng, h*0.01)
		wall.AddBox(mgthV(mx, h*0.95+mh*0.5, halfD-depth*0.08), mgthV(passW*0.22, mh, depth*0.16))
	}

	// Stone threshold sill grounded at Y = 0
	deckThick := math.Max(0.14, h*0.025)
	wall.AddBoxMinMax(-halfPass, halfPass, 0, deckThick*0.5, -halfD, halfD)

	// Upper twin iron chain-port collars on front wall
	chainX := halfPass * 0.84
	chainPortY := h * 0.78
	for _, side := range []float64{-1, 1} {
		trim.AddBox(mgthV(side*chainX, chainPortY, halfD+0.06), mgthV(0.28, 0.28, 0.16))
	}

	// Hinged timber-and-iron drawbridge deck
	// open = 0 -> raised upright sealing the portal; open = 1 -> lowered flat horizontally for passage.
	bridgeW := passW * 0.96
	bridgeL := math.Min(h*0.58, passW*1.18)
	theta := (1.0 - cfg.open) * (math.Pi * 0.48)

	hingeY := deckThick * 0.5
	hingeZ := halfD + deckThick*0.5
	dirLen := mgthV(0, math.Sin(theta), math.Cos(theta))
	dirUp := mgthV(0, math.Cos(theta), -math.Sin(theta))
	dirX := mgthV(1, 0, 0)

	// Hinge barrel & brackets
	for _, side := range []float64{-1, 1} {
		trim.AddBox(mgthV(side*bridgeW*0.44, hingeY, halfD+deckThick*0.25), mgthV(0.22, deckThick*0.9, deckThick*0.8))
	}

	// Timber deck planks
	const planks = 7
	plankL := bridgeL / float64(planks)
	for i := range planks {
		dist := (float64(i) + 0.5) * plankL
		center := mgthV(0, hingeY, hingeZ).Add(dirLen.Scale(dist))
		gate.AddOrientedBox(center, dirX, dirUp, dirLen, bridgeW*0.5, deckThick*0.5, plankL*0.46)
	}

	// Longitudinal iron side rails & cross reinforcement straps on the drawbridge
	railW := math.Max(0.08, bridgeW*0.045)
	for _, side := range []float64{-1, 1} {
		center := mgthV(side*(bridgeW*0.5-railW*0.5), hingeY, hingeZ).Add(dirLen.Scale(bridgeL * 0.5)).Add(dirUp.Scale(deckThick * 0.18))
		trim.AddOrientedBox(center, dirX, dirUp, dirLen, railW*0.5, deckThick*0.42, bridgeL*0.5)
	}
	for _, frac := range []float64{0.25, 0.55, 0.85} {
		center := mgthV(0, hingeY, hingeZ).Add(dirLen.Scale(bridgeL * frac)).Add(dirUp.Scale(deckThick * 0.48))
		trim.AddOrientedBox(center, dirX, dirUp, dirLen, bridgeW*0.48, deckThick*0.14, railW*0.55)
	}

	// Twin diagonal iron suspension chains from upper wall ports to bridge anchor rings
	anchorDist := bridgeL * 0.84
	chainR := math.Max(0.032, bridgeW*0.014)
	for _, side := range []float64{-1, 1} {
		pTop := mgthV(side*chainX, chainPortY, halfD+0.08)
		pAnchor := mgthV(side*chainX, hingeY, hingeZ).Add(dirLen.Scale(anchorDist)).Add(dirUp.Scale(deckThick * 0.55))
		trim.AddStrut(pTop, pAnchor, chainR)
		// Chain anchor shackle collar
		trim.AddOrientedBox(pAnchor, dirX, dirUp, dirLen, railW*0.7, railW*0.7, railW*0.7)
		// Chain link beads along the diagonal
		const links = 7
		for i := 1; i < links; i++ {
			t := float64(i) / float64(links)
			lp := pTop.Add(pAnchor.Sub(pTop).Scale(t))
			trim.AddBox(lp, mgthV(chainR*3.0, chainR*3.0, chainR*3.0))
		}
	}
}

// mgthBuildPalisade constructs a heavy log-palisade frontier fort gatehouse with elevated watch platforms and twin swinging plank gates.
func mgthBuildPalisade(wall, gate, trim *mgthPartBuilder, cfg mgthNormalizedOpts, rng *rand.Rand) {
	w := cfg.width
	h := cfg.height
	passW := w * 0.36
	halfPass := passW * 0.5
	depth := w * 0.32
	halfD := depth * 0.5
	towerW := (w - passW) * 0.5
	platY := h * 0.64
	lintelY := h * 0.54
	logR := math.Max(0.14, w*0.022)

	// Twin flanking log-palisade watchtowers grounded at Y = 0
	for _, side := range []float64{-1, 1} {
		tx := side * (halfPass + towerW*0.5)
		xMin := tx - towerW*0.5
		xMax := tx + towerW*0.5

		// Four heavy corner timber posts running from Y = 0 to parapet top (h)
		for _, cx := range []float64{xMin + logR, xMax - logR} {
			for _, cz := range []float64{-halfD + logR, halfD - logR} {
				wall.addCylinderAt(cx, cz, 0, h, logR*1.15, logR*1.05, 8, 0, true, true, true)
			}
		}

		// Palisade log wall curtain along front, back, and outer side up to watch platform
		frontCount := max(3, int(math.Round(towerW/(logR*2.1))))
		for i := range frontCount {
			lx := xMin + logR + (towerW-2*logR)*float64(i)/float64(max(1, frontCount-1))
			tipH := platY + h*0.18 + mgthJitter(rng, h*0.04)
			wall.addCylinderAt(lx, halfD-logR, 0, tipH, logR, logR*0.92, 8, 0, true, true, false)
			wall.addCylinderAt(lx, halfD-logR, tipH, tipH+logR*1.8, logR*0.92, 0, 8, 0, true, false, false)

			backH := platY + h*0.12 + mgthJitter(rng, h*0.03)
			wall.addCylinderAt(lx, -halfD+logR, 0, backH, logR, logR*0.92, 8, 0, true, true, true)
		}
		sideCount := max(3, int(math.Round(depth/(logR*2.1))))
		outerX := xMax - logR
		if side < 0 {
			outerX = xMin + logR
		}
		for i := 1; i < sideCount-1; i++ {
			lz := -halfD + logR + (depth-2*logR)*float64(i)/float64(sideCount-1)
			tipH := platY + h*0.16 + mgthJitter(rng, h*0.03)
			wall.addCylinderAt(outerX, lz, 0, tipH, logR, logR*0.92, 8, 0, true, true, false)
			wall.addCylinderAt(outerX, lz, tipH, tipH+logR*1.6, logR*0.92, 0, 8, 0, true, false, false)
		}

		// Elevated wooden watch platform deck
		wall.AddBoxMinMax(xMin-logR*0.4, xMax+logR*0.4, platY-0.18, platY, -halfD-logR*0.4, halfD+logR*0.4)

		// Watchtower railing beams at parapet height
		railH := h * 0.94
		wall.AddBoxMinMax(xMin, xMax, railH-0.14, railH, halfD-logR*1.2, halfD)
		wall.AddBoxMinMax(xMin, xMax, railH-0.14, railH, -halfD, -halfD+logR*1.2)
		wall.AddBoxMinMax(outerX-logR*0.6, outerX+logR*0.6, railH-0.14, railH, -halfD, halfD)

		// Diagonal timber X-bracing on tower front
		wall.AddStrut(mgthV(xMin+logR, h*0.12, halfD+logR*0.3), mgthV(xMax-logR, platY-0.2, halfD+logR*0.3), logR*0.42)
		wall.AddStrut(mgthV(xMax-logR, h*0.12, halfD+logR*0.3), mgthV(xMin+logR, platY-0.2, halfD+logR*0.3), logR*0.42)

		// Iron binding bands on corner posts
		for _, by := range []float64{platY - 0.09, railH - 0.07} {
			trim.AddBoxMinMax(xMin-logR*0.5, xMax+logR*0.5, by-0.06, by+0.06, halfD-logR*0.2, halfD+logR*0.5)
		}
	}

	// Heavy timber lintel beam and overhead defensive catwalk across the gateway
	wall.AddBoxMinMax(-halfPass-logR*2, halfPass+logR*2, lintelY, platY, -halfD*0.75, halfD*0.75)
	// Front parapet breastwork on the catwalk
	wall.AddBoxMinMax(-halfPass, halfPass, platY, h*0.84, halfD*0.52, halfD*0.75)
	// Defensive angled stakes along catwalk front
	const stakes = 5
	for i := range stakes {
		sx := -halfPass*0.78 + passW*0.78*float64(i)/float64(stakes-1)
		wall.AddStrut(mgthV(sx, platY+0.1, halfD*0.68), mgthV(sx, h*0.92, halfD*1.12), logR*0.38)
	}
	// Iron lintel brackets
	for _, side := range []float64{-1, 1} {
		trim.AddBox(mgthV(side*halfPass, lintelY+0.12, halfD*0.78), mgthV(0.24, 0.36, 0.14))
	}

	// Twin swinging heavy plank gates
	gateH := lintelY - 0.06
	leafW := halfPass * 0.98
	leafT := math.Max(0.14, logR*0.9)
	swingRad := cfg.open * (math.Pi * 0.46)
	mgthAddSwingingDoorLeaf(gate, trim, -halfPass, 0, 0.04, gateH, leafW, leafT, -1, swingRad, false)
	mgthAddSwingingDoorLeaf(gate, trim, +halfPass, 0, 0.04, gateH, leafW, leafT, +1, swingRad, false)
}

// mgthBuildEastern constructs an imperial East-Asian stone-base city gatehouse (yaguramon) with curved tiled hip-and-gable roof.
func mgthBuildEastern(wall, gate, trim *mgthPartBuilder, cfg mgthNormalizedOpts, rng *rand.Rand) {
	w := cfg.width
	h := cfg.height
	passW := w * 0.32
	halfPass := passW * 0.5
	depth := w * 0.38
	halfD := depth * 0.5
	baseH := h * 0.48
	pierW := (w - passW) * 0.5
	springY := baseH * 0.54
	archR := math.Min(halfPass, baseH*0.38)

	// Battered stone foundation (ishigaki) flanking the carriageway, grounded at Y = 0
	for _, side := range []float64{-1, 1} {
		px := side * (halfPass + pierW*0.5)
		wall.addTaperedBlock(px, 0, 0, baseH, pierW*1.10, depth*1.14, pierW*0.96, depth*0.98)
		// Dressed stone cap ledge
		trim.AddBoxMinMax(px-pierW*0.50, px+pierW*0.50, baseH-0.16, baseH+0.01, -halfD*1.02, halfD*1.02)
	}

	// Central stone vaulted archway
	wall.addArchwayBridge(0, halfD*0.98, -halfD*0.98, archR, springY, baseH, 12)
	trim.AddArchVoussoirs(0, halfD*1.00, springY, archR, 0.14, archR*0.16, 9)

	// Upper timber-and-plaster guardhouse (yagura)
	upperW := w * 0.86
	upperD := depth * 0.88
	eaveY := h * 0.84
	guardH := eaveY - baseH

	// Plaster guardhouse core, its ends inside the tie beams and the base
	wall.AddBoxMinMax(-upperW*0.48, upperW*0.48, baseH-0.05, eaveY-0.05, -upperD*0.46, upperD*0.46)

	// Lacquered timber framing columns and horizontal tie beams
	colR := math.Max(0.10, w*0.015)
	const bays = 4
	for i := 0; i <= bays; i++ {
		cx := -upperW*0.48 + upperW*0.96*float64(i)/float64(bays)
		gate.AddBox(mgthV(cx, baseH+guardH*0.5, upperD*0.48), mgthV(colR*2, guardH, colR*1.6))
		gate.AddBox(mgthV(cx, baseH+guardH*0.5, -upperD*0.48), mgthV(colR*2, guardH, colR*1.6))
	}
	// Horizontal timber tie beams and wooden window lattice on front
	gate.AddBoxMinMax(-upperW*0.50, upperW*0.50, baseH, baseH+colR*2.2, -upperD*0.50, upperD*0.50)
	gate.AddBoxMinMax(-upperW*0.50, upperW*0.50, eaveY-colR*2.4, eaveY, -upperD*0.50, upperD*0.50)
	// Upper guardhouse window grille trim
	winY := baseH + guardH*0.54
	for _, wx := range []float64{-upperW * 0.24, 0, upperW * 0.24} {
		trim.AddBox(mgthV(wx, winY, upperD*0.48), mgthV(upperW*0.16, guardH*0.34, colR*1.4))
	}

	// Sweeping curved tiled hip-and-gable roof (irimoya)
	roofW := w * 1.12
	roofD := depth * 1.38
	ridgeY := h*1.12 + mgthJitter(rng, h*0.015)
	ridgeHalfW := upperW * 0.34
	eaveDropY := eaveY - h*0.05
	slabT := math.Max(0.14, h*0.022)

	const slopeSteps = 5
	for _, zSide := range []float64{-1, 1} {
		for s := range slopeSteps {
			t0 := float64(s) / float64(slopeSteps)
			t1 := float64(s+1) / float64(slopeSteps)
			// Concave catenary-like curve from ridge (t=0) to upturned eave (t=1)
			y0 := ridgeY - (ridgeY-eaveDropY)*(0.35*t0+0.65*t0*t0)
			y1 := ridgeY - (ridgeY-eaveDropY)*(0.35*t1+0.65*t1*t1)
			// Slight upward flare at the very eave tip
			if s == slopeSteps-1 {
				y1 += h * 0.025
			}
			z0 := zSide * (roofD * 0.5) * t0
			z1 := zSide * (roofD * 0.5) * t1

			// Width widens smoothly from gable ridge toward overhanging eaves
			spanW := 2 * (ridgeHalfW + (roofW*0.5-ridgeHalfW)*((t0+t1)*0.5))

			pA := mgthV(0, y0, z0)
			pB := mgthV(0, y1, z1)
			seg := pB.Sub(pA)
			segLen := seg.Len()
			if segLen <= 1e-6 {
				continue
			}
			az := seg.Scale(1.0 / segLen)
			ax := mgthV(1, 0, 0)
			if zSide < 0 {
				ax = mgthV(-1, 0, 0)
			}
			ay := az.Cross(ax).Norm()
			if ay.y < 0 {
				ay = ay.Scale(-1)
				ax = ay.Cross(az).Norm()
			}
			mid := pA.Add(pB).Scale(0.5)
			trim.AddOrientedBox(mid, ax, ay, az, spanW*0.5, slabT*0.5, segLen*0.54)
		}
	}

	// Gable end triangles / hip pediments & ridge beam with decorative finials
	for _, xSide := range []float64{-1, 1} {
		gx := xSide * ridgeHalfW
		gate.AddBox(mgthV(gx, (eaveY+ridgeY)*0.5, 0), mgthV(colR*2.2, (ridgeY-eaveY)*0.82, upperD*0.32))
		// Ridge end finial (shachihoko cap)
		trim.AddBox(mgthV(gx*1.06, ridgeY+h*0.045, 0), mgthV(colR*2.6, h*0.09, colR*2.4))
	}
	// Main ridge beam
	trim.AddBox(mgthV(0, ridgeY+slabT*0.45, 0), mgthV(ridgeHalfW*2.18, slabT*1.3, slabT*1.4))

	// Twin lacquered studded timber doors inside the stone archway
	doorH := springY + archR*0.82
	leafW := halfPass * 0.96
	leafT := math.Max(0.14, w*0.016)
	swingRad := cfg.open * (math.Pi * 0.46)
	mgthAddSwingingDoorLeaf(gate, trim, -halfPass, 0, 0.02, doorH, leafW, leafT, -1, swingRad, true)
	mgthAddSwingingDoorLeaf(gate, trim, +halfPass, 0, 0.02, doorH, leafW, leafT, +1, swingRad, true)
}

// mgthBuildSciFi constructs a futuristic armored perimeter bulkhead gatehouse with angled blast pylons, sliding blast doors, and beacons.
func mgthBuildSciFi(wall, gate, trim *mgthPartBuilder, cfg mgthNormalizedOpts, rng *rand.Rand) {
	w := cfg.width
	h := cfg.height
	passW := w * 0.40
	halfPass := passW * 0.5
	depth := w * 0.34
	halfD := depth * 0.5
	pylonW := (w - passW) * 0.5
	gateH := h * 0.62

	// Twin angled armored blast pylons grounded at Y = 0
	for _, side := range []float64{-1, 1} {
		px := side * (halfPass + pylonW*0.5)
		// Heavy base footing
		wall.addTaperedBlock(px, 0, 0, h*0.18, pylonW*1.08, depth*1.16, pylonW*1.02, depth*1.04)
		// Main tapered pylon core
		wall.addTaperedBlock(px, 0, h*0.18, h*0.92, pylonW*1.02, depth*1.04, pylonW*0.78, depth*0.86)
		// Armored crown cap
		wall.addTaperedBlock(px, 0, h*0.92, h, pylonW*0.78, depth*0.86, pylonW*0.64, depth*0.72)

		// Outer angled buttress fin
		finBase := mgthV(side*(w*0.5+pylonW*0.04), h*0.06, 0)
		finTop := mgthV(side*(halfPass+pylonW*0.74), h*0.84, 0)
		wall.AddStrut(finBase, finTop, pylonW*0.14)

		// Structural hazard trim ribs on front & rear of pylons
		for _, yf := range []float64{0.26, 0.52, 0.78} {
			ry := h*yf + mgthJitter(rng, h*0.008)
			trim.AddBox(mgthV(px, ry, halfD*0.98), mgthV(pylonW*0.64, h*0.032, depth*0.08))
			trim.AddBox(mgthV(px, ry, -halfD*0.98), mgthV(pylonW*0.64, h*0.032, depth*0.08))
		}

		// Top glowing status beacon assembly
		beaconR := math.Max(0.14, pylonW*0.10)
		wall.addCylinderAt(px, 0, h, h*1.04, beaconR*1.35, beaconR*1.15, 8, 0, false, true, true)
		trim.addCylinderAt(px, 0, h*1.04, h*1.13, beaconR, beaconR*0.65, 8, 0, true, false, true)
	}

	// Overhead armored bulkhead bridge header
	wall.AddBoxMinMax(-halfPass-pylonW*0.18, halfPass+pylonW*0.18, gateH, h*0.92, -halfD*0.92, halfD*0.92)
	// Angled upper blast hood
	wall.addTaperedBlock(0, 0, h*0.92, h*1.02, passW*1.12, depth*0.90, passW*0.88, depth*0.68)

	// Portal frame hazard trim & overhead status beacon bar
	trim.AddBoxMinMax(-halfPass, halfPass, gateH-0.14, gateH+0.04, halfD*0.84, halfD*0.98)
	trim.AddBoxMinMax(-halfPass, halfPass, gateH-0.14, gateH+0.04, -halfD*0.98, -halfD*0.84)
	// Center overhead status beacon light
	trim.AddBox(mgthV(0, h*0.80, halfD*0.96), mgthV(passW*0.36, h*0.045, 0.14))
	trim.AddBox(mgthV(0, h*0.80, -halfD*0.96), mgthV(passW*0.36, h*0.045, 0.14))

	// Armored threshold deck grounded at Y = 0
	wall.AddBoxMinMax(-halfPass, halfPass, 0, 0.08, -halfD*0.92, halfD*0.92)

	// Sliding segmented steel blast doors (retract outward into pylon pockets as open increases 0..1)
	leafW := halfPass * 0.99
	leafT := math.Max(0.24, depth*0.14)
	slideDist := cfg.open * (passW * 0.46)
	doorH := gateH - 0.16

	for _, side := range []float64{-1, 1} {
		// When open = 0, leaves meet cleanly at x = 0.
		cx := side * (leafW*0.5 + slideDist)
		// Main blast door leaf
		gate.AddBox(mgthV(cx, 0.08+doorH*0.5, 0), mgthV(leafW, doorH, leafT))
		// Segmented upper & lower armor plates on front and back
		for _, yf := range []float64{0.28, 0.72} {
			py := 0.08 + doorH*yf
			gate.AddBox(mgthV(cx, py, leafT*0.54), mgthV(leafW*0.82, doorH*0.34, leafT*0.22))
			gate.AddBox(mgthV(cx, py, -leafT*0.54), mgthV(leafW*0.82, doorH*0.34, leafT*0.22))
		}
		// Vertical interlocking seam bar & hazard stripe on inner leading edge
		innerX := cx - side*(leafW*0.44)
		trim.AddBox(mgthV(innerX, 0.08+doorH*0.5, leafT*0.56), mgthV(leafW*0.09, doorH*0.86, leafT*0.18))
		trim.AddBox(mgthV(innerX, 0.08+doorH*0.5, -leafT*0.56), mgthV(leafW*0.09, doorH*0.86, leafT*0.18))
	}
}

// BuildMeshGatehouse generates a procedural multi-material gatehouse fortification as a scenemodel.Built.
func BuildMeshGatehouse(opts MeshGatehouseOptions) (*scenemodel.Built, MeshGatehouseReport, error) {
	cfg, err := mgthNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGatehouseReport{}, err
	}

	var rng *rand.Rand
	if cfg.seed != 0 {
		rng = rand.New(rand.NewSource(cfg.seed))
	}

	wall := &mgthPartBuilder{}
	gate := &mgthPartBuilder{}
	trim := &mgthPartBuilder{}

	switch cfg.style {
	case MeshGatehouseCastle:
		mgthBuildCastle(wall, gate, trim, cfg, rng)
	case MeshGatehouseDrawbridge:
		mgthBuildDrawbridge(wall, gate, trim, cfg, rng)
	case MeshGatehousePalisade:
		mgthBuildPalisade(wall, gate, trim, cfg, rng)
	case MeshGatehouseEastern:
		mgthBuildEastern(wall, gate, trim, cfg, rng)
	case MeshGatehouseSciFi:
		mgthBuildSciFi(wall, gate, trim, cfg, rng)
	}

	type bucket struct {
		name      string
		builder   *mgthPartBuilder
		colorLin  [3]float32
		roughness float32
		metallic  float32
	}
	buckets := []bucket{
		{"gatehouse_wall", wall, cfg.wallLin, cfg.palette.wallRough, cfg.palette.wallMetal},
		{"gatehouse_gate", gate, cfg.gateLin, cfg.palette.gateRough, cfg.palette.gateMetal},
		{"gatehouse_trim", trim, cfg.trimLin, cfg.palette.trimRough, cfg.palette.trimMetal},
	}

	minY := math.Inf(1)
	maxY := math.Inf(-1)
	totalVerts := 0
	totalTris := 0
	parts := make([]scenemodel.Part, 0, len(buckets))
	matNames := make(map[uint32]string, len(buckets))

	for idx, bk := range buckets {
		if len(bk.builder.indices) == 0 {
			continue
		}
		for _, p := range bk.builder.positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
		totalTris += len(bk.builder.indices) / 3

		id := uint32(idx + 1)
		matNames[id] = bk.name
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.builder.positions,
				Normals:   bk.builder.normals,
				UVs:       bk.builder.uvs,
				Indices:   bk.builder.indices,
			}),
			MeshID: id,
			Material: scenemodel.Material{
				Name:      bk.name,
				BaseColor: math3d.Vec4{X: bk.colorLin[0], Y: bk.colorLin[1], Z: bk.colorLin[2], W: 1},
				Metallic:  bk.metallic,
				Roughness: bk.roughness,
			},
			MaterialID: id,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
	}

	const nodeName = "mesh_gatehouse"
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshGatehouseReport{}, err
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

	report := MeshGatehouseReport{
		Style:     string(cfg.style),
		Width:     cfg.width,
		Height:    cfg.height,
		Open:      cfg.open,
		Seed:      cfg.seed,
		WallColor: cfg.wallHex,
		GateColor: cfg.gateHex,
		TrimColor: cfg.trimHex,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		MinY:      minY,
		MaxY:      maxY,
	}
	return built, report, nil
}

// WriteMeshGatehouseGLB generates a procedural gatehouse and writes it as a binary glTF (.glb) file.
func WriteMeshGatehouseGLB(outPath string, opts MeshGatehouseOptions) (MeshGatehouseReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshGatehouseReport{}, fmt.Errorf("gen mesh gatehouse: output path is empty")
	}
	built, report, err := BuildMeshGatehouse(opts)
	if err != nil {
		return MeshGatehouseReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGatehouseReport{}, fmt.Errorf("gen mesh gatehouse: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGatehouseReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshGatehouseReport{}, err
	}
	report.Output = outPath
	return report, nil
}
