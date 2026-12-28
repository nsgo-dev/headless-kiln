package authorsolidify

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshWindmillStyle selects the architectural silhouette and rotor design for BuildMeshWindmill.
type MeshWindmillStyle string

const (
	// MeshWindmillDutch is an octagonal European smock windmill with stone plinth, gallery deck, domed cap, and lattice canvas sails.
	MeshWindmillDutch MeshWindmillStyle = "dutch"
	// MeshWindmillStone is a medieval cylindrical stone tower mill with doorway, recessed windows, conical shingle cap, and tilted sail arms.
	MeshWindmillStone MeshWindmillStyle = "stone"
	// MeshWindmillFarm is an open-lattice 4-leg steel water-pump windmill with a multi-blade fan rotor and directional tail vane.
	MeshWindmillFarm MeshWindmillStyle = "farm"
	// MeshWindmillMediterranean is a whitewashed coastal cylindrical windmill with conical thatch cap and triangular jib sails.
	MeshWindmillMediterranean MeshWindmillStyle = "mediterranean"
	// MeshWindmillTurbine is a modern tapered tubular wind turbine with aerodynamic nacelle and swept airfoil blades.
	MeshWindmillTurbine MeshWindmillStyle = "turbine"
)

const (
	mwmlDefaultStyle       = MeshWindmillDutch
	mwmlDefaultHeight      = 8.0
	mwmlDefaultBladeLength = 4.2
	mwmlDefaultAngle       = 15.0
	mwmlMinBlades          = 2
	mwmlMaxBlades          = 36
	mwmlAreaEps            = 1e-10
	mwmlNormalEps          = 1e-12
)

// MeshWindmillOptions configures BuildMeshWindmill and WriteMeshWindmillGLB.
type MeshWindmillOptions struct {
	// Style selects the windmill architecture (default "dutch").
	Style MeshWindmillStyle
	// Height is the tower height from Y = 0 to the rotor hub in metres (> 0, default 8.0).
	Height float64
	// BladeLength is the sail or blade radius from the rotor hub in metres (> 0 and < Height, default 4.2).
	BladeLength float64
	// Blades is the number of sails or blades (0 uses the style default: 4 dutch/stone/mediterranean, 12 farm, 3 turbine).
	Blades int
	// Angle is the initial rotor rotation angle in degrees around the rotor axis (default 15).
	Angle float64
	// WallColor overrides the sRGB #RRGGBB tower wall/steel material colour when non-empty.
	WallColor string
	// RoofColor overrides the sRGB #RRGGBB cap/timber/nacelle material colour when non-empty.
	RoofColor string
	// SailColor overrides the sRGB #RRGGBB sail cloth/blade material colour when non-empty.
	SailColor string
	// Seed introduces deterministic subtle architectural variation when non-zero.
	Seed int64
}

// DefaultMeshWindmillOptions returns the default procedural windmill generator options.
func DefaultMeshWindmillOptions() MeshWindmillOptions {
	return MeshWindmillOptions{
		Style:       mwmlDefaultStyle,
		Height:      mwmlDefaultHeight,
		BladeLength: mwmlDefaultBladeLength,
		Blades:      0,
		Angle:       mwmlDefaultAngle,
		Seed:        0,
	}
}

// MeshWindmillReport summarizes a BuildMeshWindmill or WriteMeshWindmillGLB run.
type MeshWindmillReport struct {
	Output      string  `json:"output,omitempty"`
	Style       string  `json:"style"`
	Height      float64 `json:"height"`
	BladeLength float64 `json:"bladeLength"`
	Blades      int     `json:"blades"`
	Angle       float64 `json:"angle"`
	Seed        int64   `json:"seed"`
	WallColor   string  `json:"wallColor"`
	RoofColor   string  `json:"roofColor"`
	SailColor   string  `json:"sailColor"`
	Materials   int     `json:"materials"`
	Vertices    int     `json:"vertices"`
	Triangles   int     `json:"triangles"`
	MinY        float64 `json:"minY"`
	MaxY        float64 `json:"maxY"`
}

type mwmlStylePalette struct {
	wallHex   string
	roofHex   string
	sailHex   string
	wallRough float32
	wallMetal float32
	roofRough float32
	roofMetal float32
	sailRough float32
	sailMetal float32
	blades    int
}

func mwmlPaletteForStyle(style MeshWindmillStyle) (mwmlStylePalette, bool) {
	switch style {
	case MeshWindmillDutch:
		return mwmlStylePalette{
			wallHex: "#D8CCB8", roofHex: "#5C4332", sailHex: "#EDE3CE",
			wallRough: 0.85, wallMetal: 0.0,
			roofRough: 0.82, roofMetal: 0.0,
			sailRough: 0.90, sailMetal: 0.0,
			blades: 4,
		}, true
	case MeshWindmillStone:
		return mwmlStylePalette{
			wallHex: "#8A867E", roofHex: "#4E3B2E", sailHex: "#DFD3BA",
			wallRough: 0.92, wallMetal: 0.0,
			roofRough: 0.85, roofMetal: 0.0,
			sailRough: 0.90, sailMetal: 0.0,
			blades: 4,
		}, true
	case MeshWindmillFarm:
		return mwmlStylePalette{
			wallHex: "#7E868C", roofHex: "#9E3E2E", sailHex: "#A8B0B5",
			wallRough: 0.45, wallMetal: 0.78,
			roofRough: 0.50, roofMetal: 0.65,
			sailRough: 0.38, sailMetal: 0.82,
			blades: 12,
		}, true
	case MeshWindmillMediterranean:
		return mwmlStylePalette{
			wallHex: "#F0ECE1", roofHex: "#8B6843", sailHex: "#F5F2EA",
			wallRough: 0.88, wallMetal: 0.0,
			roofRough: 0.88, roofMetal: 0.0,
			sailRough: 0.88, sailMetal: 0.0,
			blades: 4,
		}, true
	case MeshWindmillTurbine:
		return mwmlStylePalette{
			wallHex: "#E8ECF0", roofHex: "#D5DCE2", sailHex: "#F2F4F7",
			wallRough: 0.35, wallMetal: 0.25,
			roofRough: 0.32, roofMetal: 0.30,
			sailRough: 0.28, sailMetal: 0.15,
			blades: 3,
		}, true
	default:
		return mwmlStylePalette{}, false
	}
}

type mwmlNormalizedOpts struct {
	style       MeshWindmillStyle
	height      float64
	bladeLength float64
	blades      int
	angleDeg    float64
	seed        int64
	wallHex     string
	roofHex     string
	sailHex     string
	wallLin     [3]float32
	roofLin     [3]float32
	sailLin     [3]float32
	palette     mwmlStylePalette
}

func mwmlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwmlParseHexColor(input, fallback, fieldName string) (string, [3]float32, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, fmt.Errorf("gen mesh windmill: %s %q must be #RRGGBB", fieldName, input)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, fmt.Errorf("gen mesh windmill: invalid hex %s %q", fieldName, input)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	norm := "#" + strings.ToUpper(hexStr)
	return norm, [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

func mwmlNormalizeOptions(opts MeshWindmillOptions) (mwmlNormalizedOpts, error) {
	style := MeshWindmillStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = mwmlDefaultStyle
	}
	pal, ok := mwmlPaletteForStyle(style)
	if !ok {
		return mwmlNormalizedOpts{}, diag.Usagef("-style must be dutch, stone, farm, mediterranean, or turbine, got %q", opts.Style)
	}
	if !mwmlIsFinite(opts.Height) || opts.Height <= 0 {
		return mwmlNormalizedOpts{}, fmt.Errorf("gen mesh windmill: height must be finite and > 0, got %v", opts.Height)
	}
	if !mwmlIsFinite(opts.BladeLength) || opts.BladeLength <= 0 {
		return mwmlNormalizedOpts{}, fmt.Errorf("gen mesh windmill: blade-length must be finite and > 0, got %v", opts.BladeLength)
	}
	if opts.BladeLength >= opts.Height {
		return mwmlNormalizedOpts{}, fmt.Errorf("gen mesh windmill: blade-length (%v) must be less than height (%v) so rotor clears ground", opts.BladeLength, opts.Height)
	}
	blades := opts.Blades
	if blades == 0 {
		blades = pal.blades
	}
	if blades < mwmlMinBlades || blades > mwmlMaxBlades {
		return mwmlNormalizedOpts{}, fmt.Errorf("gen mesh windmill: blades must be 0 (style default) or in [%d, %d], got %d", mwmlMinBlades, mwmlMaxBlades, opts.Blades)
	}
	if !mwmlIsFinite(opts.Angle) {
		return mwmlNormalizedOpts{}, fmt.Errorf("gen mesh windmill: angle must be finite, got %v", opts.Angle)
	}
	wallHex, wallLin, err := mwmlParseHexColor(opts.WallColor, pal.wallHex, "wall-color")
	if err != nil {
		return mwmlNormalizedOpts{}, err
	}
	roofHex, roofLin, err := mwmlParseHexColor(opts.RoofColor, pal.roofHex, "roof-color")
	if err != nil {
		return mwmlNormalizedOpts{}, err
	}
	sailHex, sailLin, err := mwmlParseHexColor(opts.SailColor, pal.sailHex, "sail-color")
	if err != nil {
		return mwmlNormalizedOpts{}, err
	}
	return mwmlNormalizedOpts{
		style:       style,
		height:      opts.Height,
		bladeLength: opts.BladeLength,
		blades:      blades,
		angleDeg:    opts.Angle,
		seed:        opts.Seed,
		wallHex:     wallHex,
		roofHex:     roofHex,
		sailHex:     sailHex,
		wallLin:     wallLin,
		roofLin:     roofLin,
		sailLin:     sailLin,
		palette:     pal,
	}, nil
}

// mwmlVec3 is a float64 3D vector helper for clean geometry construction before float32 packing.
type mwmlVec3 struct {
	x, y, z float64
}

func mwmlV(x, y, z float64) mwmlVec3 { return mwmlVec3{x: x, y: y, z: z} }

func (a mwmlVec3) Add(b mwmlVec3) mwmlVec3 { return mwmlVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a mwmlVec3) Sub(b mwmlVec3) mwmlVec3 { return mwmlVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a mwmlVec3) Scale(s float64) mwmlVec3 { return mwmlVec3{a.x * s, a.y * s, a.z * s} }

func (a mwmlVec3) Dot(b mwmlVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mwmlVec3) Len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func (a mwmlVec3) Cross(b mwmlVec3) mwmlVec3 {
	return mwmlVec3{a.y*b.z - a.z*b.y, a.z*b.x - a.x*b.z, a.x*b.y - a.y*b.x}
}

func (a mwmlVec3) Norm() mwmlVec3 {
	l := a.Len()
	if l <= mwmlNormalEps {
		return mwmlVec3{0, 1, 0}
	}
	return mwmlVec3{a.x / l, a.y / l, a.z / l}
}

func (a mwmlVec3) To32() math3d.Vec3 {
	return math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)}
}

// mwmlPartBuilder accumulates indexed triangle geometry for one material bucket.
type mwmlPartBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mwmlPartBuilder) AddVertex(p, n mwmlVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p.To32())
	b.normals = append(b.normals, n.Norm().To32())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mwmlPartBuilder) AddTri(p0, p1, p2, n0, n1, n2 mwmlVec3, u0, v0, u1, v1, u2, v2 float64) {
	cross := p1.Sub(p0).Cross(p2.Sub(p0))
	if cross.Len() <= mwmlAreaEps {
		return
	}
	i0 := b.AddVertex(p0, n0, u0, v0)
	i1 := b.AddVertex(p1, n1, u1, v1)
	i2 := b.AddVertex(p2, n2, u2, v2)
	b.indices = append(b.indices, i0, i1, i2)
}

// addFlatQuad emits a CCW quad (p0, p1, p2, p3) with outward face normal (p1-p0) x (p2-p0).
func (b *mwmlPartBuilder) AddFlatQuad(p0, p1, p2, p3 mwmlVec3, u0, v0, u1, v1 float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0))
	if n.Len() <= mwmlAreaEps {
		n = p2.Sub(p0).Cross(p3.Sub(p0))
		if n.Len() <= mwmlAreaEps {
			return
		}
	}
	n = n.Norm()
	b.AddTri(p0, p1, p2, n, n, n, u0, v0, u1, v0, u1, v1)
	b.AddTri(p0, p2, p3, n, n, n, u0, v0, u1, v1, u0, v1)
}

// addOrientedBox emits a closed 6-face box centered at origin with orthonormal right-handed frame (ax, ay, az).
func (b *mwmlPartBuilder) AddOrientedBox(origin, ax, ay, az mwmlVec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	ax = ax.Norm()
	ay = ay.Norm()
	az = ax.Cross(ay).Norm()
	ay = az.Cross(ax).Norm()

	corner := func(sx, sy, sz float64) mwmlVec3 {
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

func (b *mwmlPartBuilder) AddBox(center, size mwmlVec3) {
	b.AddOrientedBox(center, mwmlV(1, 0, 0), mwmlV(0, 1, 0), mwmlV(0, 0, 1), size.x*0.5, size.y*0.5, size.z*0.5)
}

// addStrut emits a square-section beam from point a to point b with cross-section width 2*halfW.
func (b *mwmlPartBuilder) AddStrut(a, c mwmlVec3, halfW float64) {
	d := c.Sub(a)
	length := d.Len()
	if length <= 1e-6 || halfW <= 0 {
		return
	}
	ay := d.Scale(1.0 / length)
	ref := mwmlV(0, 1, 0)
	if math.Abs(ay.Dot(ref)) > 0.92 {
		ref = mwmlV(1, 0, 0)
	}
	ax := ref.Cross(ay).Norm()
	az := ax.Cross(ay).Norm()
	mid := a.Add(c).Scale(0.5)
	b.AddOrientedBox(mid, ax, ay, az, halfW, length*0.5, halfW)
}

// addFrustum emits a vertical tapered prism/cylinder from y0 to y1 with radii r0..r1.
// Parameterization x = r*sin(theta), z = r*cos(theta) is CCW when viewed from +Y, yielding outward normals.
func (b *mwmlPartBuilder) AddFrustum(y0, y1, r0, r1 float64, sides int, phase float64, smooth, capBottom, capTop bool) {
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

		p0 := mwmlV(r0*s0, y0, r0*c0)
		p1 := mwmlV(r0*s1, y0, r0*c1)
		p2 := mwmlV(r1*s1, y1, r1*c1)
		p3 := mwmlV(r1*s0, y1, r1*c0)

		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)

		if smooth {
			n0 := mwmlV(nr*s0, ny, nr*c0).Norm()
			n1 := mwmlV(nr*s1, ny, nr*c1).Norm()
			if r1 > 1e-6 && r0 > 1e-6 {
				b.AddTri(p0, p1, p2, n0, n1, n1, u0, 0, u1, 0, u1, 1)
				b.AddTri(p0, p2, p3, n0, n1, n0, u0, 0, u1, 1, u0, 1)
			} else if r1 <= 1e-6 {
				apexN := mwmlV(nr*math.Sin((t0+t1)*0.5), ny, nr*math.Cos((t0+t1)*0.5)).Norm()
				b.AddTri(p0, p1, p2, n0, n1, apexN, u0, 0, u1, 0, (u0+u1)*0.5, 1)
			} else {
				apexN := mwmlV(nr*math.Sin((t0+t1)*0.5), ny, nr*math.Cos((t0+t1)*0.5)).Norm()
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
			center := mwmlV(0, y0, 0)
			dn := mwmlV(0, -1, 0)
			b.AddTri(center, p1, p0, dn, dn, dn, 0.5, 0.5, 0.5+0.5*s1, 0.5+0.5*c1, 0.5+0.5*s0, 0.5+0.5*c0)
		}
		if capTop && r1 > 1e-6 {
			center := mwmlV(0, y1, 0)
			un := mwmlV(0, 1, 0)
			b.AddTri(center, p3, p2, un, un, un, 0.5, 0.5, 0.5+0.5*s0, 0.5+0.5*c0, 0.5+0.5*s1, 0.5+0.5*c1)
		}
	}
}

// addDome emits a rounded domed cap starting at yBase with radius rBase and height h.
func (b *mwmlPartBuilder) AddDome(yBase, rBase, h float64, sides, rings int, phase float64, smooth bool) {
	if sides < 3 || rings < 2 || rBase <= 0 || h <= 0 {
		return
	}
	for r := range rings {
		a0 := 0.5 * math.Pi * float64(r) / float64(rings)
		a1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		y0 := yBase + h*math.Sin(a0)
		y1 := yBase + h*math.Sin(a1)
		rad0 := rBase * math.Cos(a0)
		rad1 := rBase * math.Cos(a1)
		if r == rings-1 {
			rad1 = 0
		}
		b.AddFrustum(y0, y1, rad0, rad1, sides, phase, smooth, r == 0, false)
	}
}

// addCylinderAlongAxis emits a tapered cylinder along dir starting at origin for distance length.
func (b *mwmlPartBuilder) addCylinderAlongAxis(origin, dir mwmlVec3, length, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 || length <= 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	az := dir.Norm()
	ref := mwmlV(0, 1, 0)
	if math.Abs(az.Dot(ref)) > 0.92 {
		ref = mwmlV(1, 0, 0)
	}
	ax := ref.Cross(az).Norm()
	ay := az.Cross(ax).Norm()

	endPt := origin.Add(az.Scale(length))
	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nz := dr / slopeLen
	nr := length / slopeLen

	for i := range sides {
		t0 := 2 * math.Pi * float64(i) / float64(sides)
		t1 := 2 * math.Pi * float64(i+1) / float64(sides)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		rad0Dir := ax.Scale(c0).Add(ay.Scale(s0))
		rad1Dir := ax.Scale(c1).Add(ay.Scale(s1))

		p0 := origin.Add(rad0Dir.Scale(r0))
		p1 := origin.Add(rad1Dir.Scale(r0))
		p2 := endPt.Add(rad1Dir.Scale(r1))
		p3 := endPt.Add(rad0Dir.Scale(r1))

		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)

		n0 := rad0Dir.Scale(nr).Add(az.Scale(nz)).Norm()
		n1 := rad1Dir.Scale(nr).Add(az.Scale(nz)).Norm()

		// Check winding: (p1-p0) x (p2-p0) should align with outward radial direction.
		// Since (ax, ay, az) is right-handed and t increases from ax to ay, p1-p0 is +tangent, p2-p1 is +az.
		// tangent x az = +radial (outward)!
		if r0 > 1e-6 && r1 > 1e-6 {
			b.AddTri(p0, p1, p2, n0, n1, n1, u0, 0, u1, 0, u1, 1)
			b.AddTri(p0, p2, p3, n0, n1, n0, u0, 0, u1, 1, u0, 1)
		} else if r1 <= 1e-6 {
			apexN := rad0Dir.Add(rad1Dir).Norm().Scale(nr).Add(az.Scale(nz)).Norm()
			b.AddTri(p0, p1, p2, n0, n1, apexN, u0, 0, u1, 0, (u0+u1)*0.5, 1)
		} else {
			apexN := rad0Dir.Add(rad1Dir).Norm().Scale(nr).Add(az.Scale(nz)).Norm()
			b.AddTri(p0, p2, p3, apexN, n1, n0, (u0+u1)*0.5, 0, u1, 1, u0, 1)
		}

		if capStart && r0 > 1e-6 {
			sn := az.Scale(-1)
			b.AddTri(origin, p1, p0, sn, sn, sn, 0.5, 0.5, 0.5+0.5*c1, 0.5+0.5*s1, 0.5+0.5*c0, 0.5+0.5*s0)
		}
		if capEnd && r1 > 1e-6 {
			en := az
			b.AddTri(endPt, p3, p2, en, en, en, 0.5, 0.5, 0.5+0.5*c0, 0.5+0.5*s0, 0.5+0.5*c1, 0.5+0.5*s1)
		}
	}
}

// addThinPrism emits a closed triangular prism (extruded triangle with thickness 2*halfT along normal).
func (b *mwmlPartBuilder) addThinTriangle(a, c, d mwmlVec3, halfT float64) {
	n := c.Sub(a).Cross(d.Sub(a))
	if n.Len() <= mwmlAreaEps || halfT <= 0 {
		return
	}
	n = n.Norm()
	off := n.Scale(halfT)
	a0, c0, d0 := a.Add(off), c.Add(off), d.Add(off)
	a1, c1, d1 := a.Sub(off), c.Sub(off), d.Sub(off)

	// Front face (+n)
	b.AddTri(a0, c0, d0, n, n, n, 0, 0, 1, 0, 0.5, 1)
	// Back face (-n)
	nb := n.Scale(-1)
	b.AddTri(a1, d1, c1, nb, nb, nb, 0, 0, 0.5, 1, 1, 0)
	// 3 edge quads
	b.AddFlatQuad(a1, c1, c0, a0, 0, 0, 1, 1)
	b.AddFlatQuad(c1, d1, d0, c0, 0, 0, 1, 1)
	b.AddFlatQuad(d1, a1, a0, d0, 0, 0, 1, 1)
}

// mwmlRotorFrame computes an orthonormal right-handed frame for a blade at angle rad around shaftDir.
// radDir points radially outward along the blade; tangDir is perpendicular in the rotor plane; shaftDir is forward.
func mwmlRotorFrame(shaftDir mwmlVec3, rad float64) (radDir, tangDir, fwdDir mwmlVec3) {
	fwdDir = shaftDir.Norm()
	upRef := mwmlV(0, 1, 0)
	right := upRef.Cross(fwdDir).Norm()
	up := fwdDir.Cross(right).Norm()
	c, s := math.Cos(rad), math.Sin(rad)
	radDir = right.Scale(c).Add(up.Scale(s)).Norm()
	tangDir = fwdDir.Cross(radDir).Norm()
	return radDir, tangDir, fwdDir
}

func mwmlBuildDutch(wall, roof, sail *mwmlPartBuilder, cfg mwmlNormalizedOpts, rng *rand.Rand) {
	h := cfg.height
	bl := cfg.bladeLength
	varScale := 1.0
	pitchJitter := 0.0
	if rng != nil {
		varScale = 1.0 + (rng.Float64()*2-1)*0.03
		pitchJitter = (rng.Float64()*2 - 1) * 2.0
	}
	phase := math.Pi / 8.0 // flat sides aligned with cardinal axes

	rPlinthBot := 0.24 * h * varScale
	rPlinthTop := 0.22 * h * varScale
	yPlinth := 0.17 * h

	// Stone base plinth and ledge collar
	wall.AddFrustum(0, yPlinth, rPlinthBot, rPlinthTop, 8, phase, false, true, true)
	wall.AddFrustum(yPlinth-0.015*h, yPlinth+0.012*h, rPlinthTop*1.04, rPlinthTop*1.04, 8, phase, false, true, true)

	// Tapered octagonal smock body
	rBodyBot := rPlinthTop * 0.96
	rBodyTop := 0.135 * h * varScale
	yBodyTop := 0.87 * h
	wall.AddFrustum(yPlinth, yBodyTop, rBodyBot, rBodyTop, 8, phase, false, false, true)

	// Corner timber ribs along the 8 smock edges
	for i := range 8 {
		t := phase + 2*math.Pi*float64(i)/8.0
		pBot := mwmlV(rBodyBot*math.Sin(t), yPlinth, rBodyBot*math.Cos(t))
		pTop := mwmlV(rBodyTop*math.Sin(t), yBodyTop, rBodyTop*math.Cos(t))
		roof.AddStrut(pBot, pTop, 0.008*h)
	}

	// Ground doorway on -Z face (clear of front sails)
	doorH := math.Min(0.19*h, 2.2)
	doorW := doorH * 0.56
	zDoor := -rPlinthBot * math.Cos(phase)
	roof.AddBox(mwmlV(0, doorH*0.5, zDoor-0.012*h), mwmlV(doorW, doorH, 0.03*h))
	wall.AddBox(mwmlV(0, doorH+0.015*h, zDoor-0.018*h), mwmlV(doorW*1.18, 0.03*h, 0.045*h))

	// Upper window frames on +X and -X walls
	winY := 0.62 * h
	tFrac := (winY - yPlinth) / (yBodyTop - yPlinth)
	rAtWin := rBodyBot + (rBodyTop-rBodyBot)*tFrac
	xWin := rAtWin * math.Cos(phase)
	for _, sign := range []float64{-1, 1} {
		roof.AddBox(mwmlV(sign*(xWin+0.006*h), winY, 0), mwmlV(0.025*h, 0.09*h, 0.065*h))
	}

	// Wrap-around wooden gallery deck at y = 0.34*H
	yDeck := 0.34 * h
	rDeckInner := rBodyBot + (rBodyTop-rBodyBot)*((yDeck-yPlinth)/(yBodyTop-yPlinth))
	rDeckOuter := 0.30 * h * varScale
	deckThick := 0.022 * h
	roof.AddFrustum(yDeck-deckThick, yDeck, rDeckOuter, rDeckOuter, 8, phase, false, true, true)

	// Underside support braces and railing posts + top rail
	railH := 0.09 * h
	for i := range 8 {
		t0 := phase + 2*math.Pi*float64(i)/8.0
		t1 := phase + 2*math.Pi*float64(i+1)/8.0
		s0, c0 := math.Sin(t0), math.Cos(t0)
		s1, c1 := math.Sin(t1), math.Cos(t1)

		// Diagonal underside brace
		braceWall := mwmlV(rDeckInner*0.95*s0, yDeck-0.11*h, rDeckInner*0.95*c0)
		braceRim := mwmlV(rDeckOuter*0.92*s0, yDeck-deckThick, rDeckOuter*0.92*c0)
		roof.AddStrut(braceWall, braceRim, 0.009*h)

		// Vertical railing post
		postBot := mwmlV(rDeckOuter*0.94*s0, yDeck, rDeckOuter*0.94*c0)
		postTop := mwmlV(rDeckOuter*0.94*s0, yDeck+railH, rDeckOuter*0.94*c0)
		roof.AddStrut(postBot, postTop, 0.007*h)

		// Top and mid rails
		nextTop := mwmlV(rDeckOuter*0.94*s1, yDeck+railH, rDeckOuter*0.94*c1)
		roof.AddStrut(postTop, nextTop, 0.007*h)
		mid0 := mwmlV(rDeckOuter*0.94*s0, yDeck+railH*0.5, rDeckOuter*0.94*c0)
		mid1 := mwmlV(rDeckOuter*0.94*s1, yDeck+railH*0.5, rDeckOuter*0.94*c1)
		roof.AddStrut(mid0, mid1, 0.005*h)
	}

	// Domed cap + finial + rear tailpole
	rCap := rBodyTop * 1.12
	roof.AddFrustum(yBodyTop-0.01*h, yBodyTop+0.04*h, rCap, rCap*0.98, 8, phase, false, true, false)
	roof.AddDome(yBodyTop+0.04*h, rCap*0.98, 0.20*h, 8, 5, phase, false)
	roof.AddFrustum(yBodyTop+0.23*h, yBodyTop+0.30*h, 0.015*h, 0.003*h, 6, 0, true, false, true)
	// Rear tailpole angled down to gallery
	roof.AddStrut(mwmlV(0, yBodyTop+0.06*h, -rCap*0.85), mwmlV(0, yDeck+0.03*h, -rDeckOuter*0.92), 0.011*h)

	// Rotor hub & lattice-framed canvas sails
	shaftTilt := 4.0 * math.Pi / 180.0
	shaftDir := mwmlV(0, math.Sin(shaftTilt), math.Cos(shaftTilt)).Norm()
	hubOrigin := mwmlV(0, h, rCap*0.55)
	hubLen := 0.14 * h
	hubCenter := hubOrigin.Add(shaftDir.Scale(hubLen))
	roof.addCylinderAlongAxis(hubOrigin, shaftDir, hubLen, 0.036*h, 0.028*h, 12, true, true)
	roof.addCylinderAlongAxis(hubCenter, shaftDir, 0.045*h, 0.032*h, 0.008*h, 12, false, true)

	// Keep radial reach strictly <= bl so blades always clear Y = 0
	maxReach := bl * 0.98
	sailWidth := math.Min(0.20*bl, 0.14*h)
	pitchRad := (12.0 + pitchJitter) * math.Pi / 180.0
	baseAngle := cfg.angleDeg * math.Pi / 180.0

	for i := range cfg.blades {
		theta := baseAngle + 2*math.Pi*float64(i)/float64(cfg.blades)
		radDir, tangDir, fwdDir := mwmlRotorFrame(shaftDir, theta)

		// Pitched sail plane axes
		sailTang := tangDir.Scale(math.Cos(pitchRad)).Add(fwdDir.Scale(math.Sin(pitchRad))).Norm()
		sailNorm := radDir.Cross(sailTang).Norm()

		// Main wooden stock spar
		sparEnd := hubCenter.Add(radDir.Scale(maxReach))
		roof.AddStrut(hubCenter, sparEnd, math.Max(0.012*bl, 0.025))

		// Outer longitudinal lattice rail offset to one side of stock
		rStart := 0.22 * maxReach
		rEnd := maxReach * 0.99
		railStart := hubCenter.Add(radDir.Scale(rStart)).Add(sailTang.Scale(sailWidth))
		railEnd := hubCenter.Add(radDir.Scale(rEnd)).Add(sailTang.Scale(sailWidth))
		roof.AddStrut(railStart, railEnd, math.Max(0.006*bl, 0.014))

		// Transverse lattice bars
		const barCount = 7
		for k := range barCount {
			f := float64(k) / float64(barCount-1)
			rPos := rStart + (rEnd-rStart)*f
			pIn := hubCenter.Add(radDir.Scale(rPos))
			pOut := pIn.Add(sailTang.Scale(sailWidth))
			roof.AddStrut(pIn, pOut, math.Max(0.005*bl, 0.012))
		}

		// Canvas sail cloth panel stretched over lattice
		panelCenter := hubCenter.
			Add(radDir.Scale((rStart + rEnd) * 0.5)).
			Add(sailTang.Scale(sailWidth * 0.52)).
			Add(sailNorm.Scale(0.008 * bl))
		sail.AddOrientedBox(panelCenter, radDir, sailTang, sailNorm, (rEnd-rStart)*0.49, sailWidth*0.46, math.Max(0.004*bl, 0.008))
	}
}

func mwmlBuildStone(wall, roof, sail *mwmlPartBuilder, cfg mwmlNormalizedOpts, rng *rand.Rand) {
	h := cfg.height
	bl := cfg.bladeLength
	varScale := 1.0
	winPhase := 0.0
	if rng != nil {
		varScale = 1.0 + (rng.Float64()*2-1)*0.03
		winPhase = (rng.Float64()*2 - 1) * 0.25
	}

	const sides = 18
	rFoot := 0.24 * h * varScale
	rBase := 0.215 * h * varScale
	rTop := 0.155 * h * varScale
	yTowerTop := 0.88 * h

	// Flared stone footing and battered cylindrical stone tower
	wall.AddFrustum(0, 0.10*h, rFoot, rBase, sides, 0, true, true, false)
	wall.AddFrustum(0.10*h, yTowerTop, rBase, rTop, sides, 0, true, false, true)
	// Stone corbel cornice collar at top
	wall.AddFrustum(yTowerTop-0.03*h, yTowerTop, rTop*1.02, rTop*1.08, sides, 0, true, true, true)

	// Arched doorway on -Z side
	doorH := math.Min(0.20*h, 2.3)
	doorW := doorH * 0.55
	zDoor := -rBase * 0.96
	// Stone door jambs and arch lintel
	wall.AddBox(mwmlV(-doorW*0.56, doorH*0.5, zDoor), mwmlV(0.04*h, doorH, 0.06*h))
	wall.AddBox(mwmlV(+doorW*0.56, doorH*0.5, zDoor), mwmlV(0.04*h, doorH, 0.06*h))
	wall.AddBox(mwmlV(0, doorH+0.025*h, zDoor), mwmlV(doorW*1.32, 0.05*h, 0.07*h))
	// Recessed oak door panel
	roof.AddBox(mwmlV(0, doorH*0.5, zDoor+0.01*h), mwmlV(doorW, doorH*0.96, 0.03*h))

	// Staggered recessed window frames with stone sills
	winHeights := []float64{0.38 * h, 0.58 * h, 0.74 * h}
	winAngles := []float64{math.Pi*0.45 + winPhase, -math.Pi*0.55 + winPhase, math.Pi*0.95 + winPhase}
	for i := range winHeights {
		wy := winHeights[i]
		wa := winAngles[i]
		rAt := rBase + (rTop-rBase)*((wy-0.10*h)/(yTowerTop-0.10*h))
		radOut := mwmlV(math.Sin(wa), 0, math.Cos(wa))
		tang := mwmlV(math.Cos(wa), 0, -math.Sin(wa))
		winCenter := radOut.Scale(rAt + 0.005*h).Add(mwmlV(0, wy, 0))
		roof.AddOrientedBox(winCenter, tang, mwmlV(0, 1, 0), radOut, 0.032*h, 0.048*h, 0.015*h)
		sillCenter := radOut.Scale(rAt + 0.014*h).Add(mwmlV(0, wy-0.054*h, 0))
		wall.AddOrientedBox(sillCenter, tang, mwmlV(0, 1, 0), radOut, 0.044*h, 0.012*h, 0.022*h)
	}

	// Steep conical shingle cap with layered eaves
	rEave := rTop * 1.22
	yCapTop := yTowerTop + 0.30*h
	roof.AddFrustum(yTowerTop-0.01*h, yTowerTop+0.05*h, rEave, rEave*0.88, sides, 0, true, true, false)
	roof.AddFrustum(yTowerTop+0.05*h, yCapTop, rEave*0.88, 0.004*h, sides, 0, true, false, true)
	roof.AddFrustum(yCapTop-0.01*h, yCapTop+0.05*h, 0.012*h, 0.002*h, 8, 0, true, false, true)

	// Upward-tilted medieval windshaft and 4 wooden sail arms
	shaftTilt := 6.0 * math.Pi / 180.0
	shaftDir := mwmlV(0, math.Sin(shaftTilt), math.Cos(shaftTilt)).Norm()
	hubOrigin := mwmlV(0, h, rTop*0.65)
	hubLen := 0.14 * h
	hubCenter := hubOrigin.Add(shaftDir.Scale(hubLen))
	roof.addCylinderAlongAxis(hubOrigin, shaftDir, hubLen, 0.038*h, 0.030*h, 12, true, true)
	roof.addCylinderAlongAxis(hubCenter, shaftDir, 0.04*h, 0.034*h, 0.012*h, 12, false, true)

	maxReach := bl * 0.98
	sailWidth := math.Min(0.19*bl, 0.13*h)
	pitchRad := 15.0 * math.Pi / 180.0
	baseAngle := cfg.angleDeg * math.Pi / 180.0

	for i := range cfg.blades {
		theta := baseAngle + 2*math.Pi*float64(i)/float64(cfg.blades)
		radDir, tangDir, fwdDir := mwmlRotorFrame(shaftDir, theta)
		sailTang := tangDir.Scale(math.Cos(pitchRad)).Add(fwdDir.Scale(math.Sin(pitchRad))).Norm()
		sailNorm := radDir.Cross(sailTang).Norm()

		// Main wooden arm
		roof.AddStrut(hubCenter, hubCenter.Add(radDir.Scale(maxReach)), math.Max(0.014*bl, 0.028))

		// Symmetric cross-bars & twin-sided or offset linen sail
		rStart := 0.24 * maxReach
		rEnd := maxReach * 0.98
		const bars = 6
		for k := range bars {
			f := float64(k) / float64(bars-1)
			rPos := rStart + (rEnd-rStart)*f
			pC := hubCenter.Add(radDir.Scale(rPos))
			roof.AddStrut(pC.Sub(sailTang.Scale(sailWidth*0.25)), pC.Add(sailTang.Scale(sailWidth*0.75)), math.Max(0.006*bl, 0.013))
		}
		// Outer tie rods
		roof.AddStrut(
			hubCenter.Add(radDir.Scale(rStart)).Add(sailTang.Scale(sailWidth*0.75)),
			hubCenter.Add(radDir.Scale(rEnd)).Add(sailTang.Scale(sailWidth*0.75)),
			math.Max(0.005*bl, 0.011),
		)
		// Sail cloth
		panelCenter := hubCenter.
			Add(radDir.Scale((rStart + rEnd) * 0.5)).
			Add(sailTang.Scale(sailWidth * 0.25)).
			Add(sailNorm.Scale(0.008 * bl))
		sail.AddOrientedBox(panelCenter, radDir, sailTang, sailNorm, (rEnd-rStart)*0.48, sailWidth*0.48, math.Max(0.004*bl, 0.008))
	}
}

func mwmlBuildFarm(wall, roof, sail *mwmlPartBuilder, cfg mwmlNormalizedOpts, rng *rand.Rand) {
	h := cfg.height
	bl := cfg.bladeLength
	varScale := 1.0
	if rng != nil {
		varScale = 1.0 + (rng.Float64()*2-1)*0.03
	}

	rBase := 0.20 * h * varScale
	rTop := 0.046 * h * varScale
	yTop := 0.94 * h
	legHalfW := math.Max(0.009*h, 0.035)
	braceHalfW := legHalfW * 0.65

	legPos := func(corner int, y float64) mwmlVec3 {
		t := math.Pi/4.0 + float64(corner)*math.Pi/2.0
		frac := y / yTop
		r := rBase + (rTop-rBase)*frac
		return mwmlV(r*math.Sin(t), y, r*math.Cos(t))
	}

	// 4 steel legs + grounded foot pads at Y = 0
	padH := math.Max(0.016*h, 0.06)
	for c := range 4 {
		pGround := legPos(c, 0)
		pBot := legPos(c, padH*0.5)
		pTop := legPos(c, yTop)
		wall.AddStrut(pBot, pTop, legHalfW)
		// Foot pad resting cleanly on Y = 0
		wall.AddBox(mwmlV(pGround.x, padH*0.5, pGround.z), mwmlV(legHalfW*4.2, padH, legHalfW*4.2))
	}

	// Horizontal girts & X-bracing across 5 tiers
	const tiers = 5
	for tier := range tiers {
		y0 := yTop * float64(tier) / float64(tiers)
		y1 := yTop * float64(tier+1) / float64(tiers)
		if tier == 0 {
			y0 = 0.03 * h
		}
		for c := range 4 {
			nc := (c + 1) % 4
			a0 := legPos(c, y0)
			b0 := legPos(nc, y0)
			a1 := legPos(c, y1)
			b1 := legPos(nc, y1)
			// Top horizontal girt of tier
			wall.AddStrut(a1, b1, braceHalfW)
			// X-braces
			wall.AddStrut(a0, b1, braceHalfW*0.85)
			wall.AddStrut(b0, a1, braceHalfW*0.85)
		}
	}

	// Central vertical pump rod from Y = 0 to gearbox
	wall.addCylinderAlongAxis(mwmlV(0, 0, 0), mwmlV(0, 1, 0), h, 0.008*h, 0.008*h, 8, true, true)

	// Compact top service platform at 0.89*H
	yPlat := 0.89 * h
	rPlat := rBase + (rTop-rBase)*(yPlat/yTop)
	wall.AddBox(mwmlV(0, yPlat, 0), mwmlV(rPlat*2.1, 0.016*h, rPlat*2.1))

	// Gearbox head at Y = H
	roof.AddBox(mwmlV(0, h, 0), mwmlV(0.075*h, 0.08*h, 0.14*h))
	wall.addCylinderAlongAxis(mwmlV(0, yTop, 0), mwmlV(0, 1, 0), h-yTop, rTop*0.55, rTop*0.45, 10, true, true)

	// Rear directional tail boom & vane extending toward -Z
	tailLen := math.Max(0.55*bl, 0.28*h)
	wall.AddStrut(mwmlV(0, h, -0.05*h), mwmlV(0, h, -tailLen), math.Max(0.006*h, 0.02))
	vaneH := math.Min(0.32*bl, 0.18*h)
	vaneL := tailLen * 0.42
	roof.AddBox(mwmlV(0, h+0.01*h, -tailLen+vaneL*0.35), mwmlV(math.Max(0.006*h, 0.015), vaneH, vaneL))

	// Multi-blade fan rotor on +Z
	shaftDir := mwmlV(0, 0, 1)
	hubCenter := mwmlV(0, h, 0.11*h)
	wall.addCylinderAlongAxis(mwmlV(0, h, 0.05*h), shaftDir, 0.08*h, 0.024*h, 0.020*h, 10, true, true)

	maxReach := bl * 0.98
	rInner := 0.28 * maxReach
	rOuter := 0.94 * maxReach
	baseAngle := cfg.angleDeg * math.Pi / 180.0
	pitchRad := 30.0 * math.Pi / 180.0

	// Spoke rings connecting blades
	for i := range cfg.blades {
		t0 := baseAngle + 2*math.Pi*float64(i)/float64(cfg.blades)
		t1 := baseAngle + 2*math.Pi*float64(i+1)/float64(cfg.blades)
		rDir0, _, _ := mwmlRotorFrame(shaftDir, t0)
		rDir1, _, _ := mwmlRotorFrame(shaftDir, t1)
		wall.AddStrut(hubCenter.Add(rDir0.Scale(rInner)), hubCenter.Add(rDir1.Scale(rInner)), math.Max(0.005*bl, 0.012))
		wall.AddStrut(hubCenter.Add(rDir0.Scale(rOuter)), hubCenter.Add(rDir1.Scale(rOuter)), math.Max(0.005*bl, 0.012))
	}

	// Radial spokes (every 2nd blade, at least 4)
	spokeStep := max(1, cfg.blades/6)
	for i := 0; i < cfg.blades; i += spokeStep {
		theta := baseAngle + 2*math.Pi*float64(i)/float64(cfg.blades)
		radDir, _, _ := mwmlRotorFrame(shaftDir, theta)
		wall.AddStrut(hubCenter, hubCenter.Add(radDir.Scale(rOuter)), math.Max(0.006*bl, 0.014))
	}

	// Pitched sheet-metal fan blades
	bladeChord := (2 * math.Pi * (rInner + maxReach) * 0.5 / float64(cfg.blades)) * 0.72
	bladeChord = math.Min(bladeChord, 0.16*bl)
	for i := range cfg.blades {
		theta := baseAngle + 2*math.Pi*float64(i)/float64(cfg.blades)
		radDir, tangDir, fwdDir := mwmlRotorFrame(shaftDir, theta)
		bladeTang := tangDir.Scale(math.Cos(pitchRad)).Add(fwdDir.Scale(math.Sin(pitchRad))).Norm()
		bladeNorm := radDir.Cross(bladeTang).Norm()

		center := hubCenter.Add(radDir.Scale((rInner + maxReach) * 0.5))
		sail.AddOrientedBox(center, radDir, bladeTang, bladeNorm, (maxReach-rInner)*0.49, bladeChord*0.5, math.Max(0.003*bl, 0.007))
	}
}

func mwmlBuildMediterranean(wall, roof, sail *mwmlPartBuilder, cfg mwmlNormalizedOpts, rng *rand.Rand) {
	h := cfg.height
	bl := cfg.bladeLength
	varScale := 1.0
	if rng != nil {
		varScale = 1.0 + (rng.Float64()*2-1)*0.03
	}

	const sides = 20
	rPlinth := 0.28 * h * varScale
	rBase := 0.255 * h * varScale
	rTop := 0.225 * h * varScale
	yTowerTop := 0.86 * h

	// Stepped whitewashed base plinth and sturdy cylindrical tower
	wall.AddFrustum(0, 0.07*h, rPlinth, rPlinth*0.97, sides, 0, true, true, true)
	wall.AddFrustum(0.07*h, yTowerTop, rBase, rTop, sides, 0, true, false, true)
	wall.AddFrustum(yTowerTop-0.025*h, yTowerTop+0.01*h, rTop, rTop*1.04, sides, 0, true, true, true)

	// Coastal doorway on -Z face with stone step
	doorH := math.Min(0.22*h, 2.2)
	doorW := doorH * 0.56
	zDoor := -rBase * 0.96
	wall.AddBox(mwmlV(0, 0.03*h, zDoor-0.04*h), mwmlV(doorW*1.3, 0.06*h, 0.09*h))
	roof.AddBox(mwmlV(0, doorH*0.5+0.03*h, zDoor), mwmlV(doorW, doorH, 0.035*h))

	// Deep-set coastal window shutters
	for _, wa := range []float64{math.Pi * 0.5, -math.Pi * 0.5} {
		wy := 0.56 * h
		rAt := rBase + (rTop-rBase)*((wy-0.07*h)/(yTowerTop-0.07*h))
		radOut := mwmlV(math.Sin(wa), 0, math.Cos(wa))
		tang := mwmlV(math.Cos(wa), 0, -math.Sin(wa))
		roof.AddOrientedBox(radOut.Scale(rAt+0.008*h).Add(mwmlV(0, wy, 0)), tang, mwmlV(0, 1, 0), radOut, 0.036*h, 0.052*h, 0.014*h)
	}

	// Steep conical thatch/timber cap with layered ridge bands
	rEave := rTop * 1.14
	yCapTop := yTowerTop + 0.31*h
	roof.AddFrustum(yTowerTop, yTowerTop+0.09*h, rEave, rEave*0.74, sides, 0, true, true, false)
	roof.AddFrustum(yTowerTop+0.09*h, yTowerTop+0.19*h, rEave*0.76, rEave*0.42, sides, 0, true, false, false)
	roof.AddFrustum(yTowerTop+0.19*h, yCapTop, rEave*0.44, 0.005*h, sides, 0, true, false, true)

	// Prominent forward bowsprit/windshaft
	shaftTilt := 5.0 * math.Pi / 180.0
	shaftDir := mwmlV(0, math.Sin(shaftTilt), math.Cos(shaftTilt)).Norm()
	hubOrigin := mwmlV(0, h, rTop*0.60)
	hubLen := 0.22 * h
	hubCenter := hubOrigin.Add(shaftDir.Scale(hubLen))
	roof.addCylinderAlongAxis(hubOrigin, shaftDir, hubLen, 0.034*h, 0.024*h, 12, true, true)
	// Extended bowsprit tip ahead of hub
	roof.addCylinderAlongAxis(hubCenter, shaftDir, 0.10*h, 0.024*h, 0.008*h, 10, false, true)

	// Radial wooden spars, perimeter rigging ring, and triangular cloth jib sails
	maxReach := bl * 0.98
	rRing := 0.78 * maxReach
	baseAngle := cfg.angleDeg * math.Pi / 180.0
	billow := 0.045 * bl

	for i := range cfg.blades {
		t0 := baseAngle + 2*math.Pi*float64(i)/float64(cfg.blades)
		t1 := baseAngle + 2*math.Pi*float64(i+1)/float64(cfg.blades)
		rDir0, tang0, fwd0 := mwmlRotorFrame(shaftDir, t0)
		rDir1, _, _ := mwmlRotorFrame(shaftDir, t1)

		// Main wooden spar
		roof.AddStrut(hubCenter, hubCenter.Add(rDir0.Scale(maxReach)), math.Max(0.011*bl, 0.022))

		// Perimeter rigging ring connecting adjacent spars
		roof.AddStrut(hubCenter.Add(rDir0.Scale(rRing)), hubCenter.Add(rDir1.Scale(rRing)), math.Max(0.004*bl, 0.010))

		// Triangular cloth jib sail (from inner spar to outer spar and clew offset toward adjacent spar)
		pInner := hubCenter.Add(rDir0.Scale(0.18 * maxReach))
		pTip := hubCenter.Add(rDir0.Scale(0.96 * maxReach))
		clewSpan := math.Min(0.38*bl, 2*math.Pi*0.55*maxReach/float64(cfg.blades)*0.72)
		pClew := hubCenter.
			Add(rDir0.Scale(0.62 * maxReach)).
			Add(tang0.Scale(clewSpan)).
			Add(fwd0.Scale(billow))
		sail.addThinTriangle(pInner, pTip, pClew, math.Max(0.004*bl, 0.008))
	}
}

func mwmlBuildTurbine(wall, roof, sail *mwmlPartBuilder, cfg mwmlNormalizedOpts, rng *rand.Rand) {
	h := cfg.height
	bl := cfg.bladeLength
	varScale := 1.0
	if rng != nil {
		varScale = 1.0 + (rng.Float64()*2-1)*0.025
	}

	const sides = 24
	rFlange := 0.085 * h * varScale
	rBase := 0.066 * h * varScale
	rTop := 0.036 * h * varScale
	yTowerTop := 0.96 * h

	// Concrete/steel base flange grounded at Y = 0
	wall.AddFrustum(0, 0.03*h, rFlange, rFlange*0.95, sides, 0, true, true, true)

	// Sleek tapered tubular tower in 3 subtle sections
	wall.AddFrustum(0.03*h, 0.35*h, rBase, rBase*0.84, sides, 0, true, false, false)
	wall.AddFrustum(0.35*h, 0.67*h, rBase*0.84, rBase*0.68, sides, 0, true, false, false)
	wall.AddFrustum(0.67*h, yTowerTop, rBase*0.68, rTop, sides, 0, true, false, true)

	// Compact steel service door at base (-Z side)
	doorH := math.Min(0.16*h, 2.0)
	doorW := math.Min(doorH*0.48, rBase*0.95)
	roof.AddBox(mwmlV(0, 0.03*h+doorH*0.5, -rBase*0.95), mwmlV(doorW, doorH, 0.022*h))

	// Aerodynamic nacelle housing at Y = H
	nacW := 0.088 * h * varScale
	nacH := 0.084 * h * varScale
	nacZBack := -0.14 * h
	nacZFront := 0.075 * h
	nacCenterZ := (nacZBack + nacZFront) * 0.5
	roof.AddBox(mwmlV(0, h, nacCenterZ), mwmlV(nacW, nacH, nacZFront-nacZBack))
	// Streamlined rear cowl taper
	roof.addCylinderAlongAxis(mwmlV(0, h, nacZBack), mwmlV(0, 0, -1), 0.045*h, nacH*0.48, nacH*0.24, 16, false, true)
	// Aviation beacon / anemometer fin on top of nacelle
	roof.AddBox(mwmlV(0, h+nacH*0.5+0.015*h, nacZBack*0.6), mwmlV(0.012*h, 0.03*h, 0.035*h))

	// Aerodynamic bullet nose cone (spinner)
	shaftDir := mwmlV(0, 0, 1)
	hubCenter := mwmlV(0, h, nacZFront+0.025*h)
	roof.addCylinderAlongAxis(mwmlV(0, h, nacZFront), shaftDir, 0.025*h, nacH*0.46, nacH*0.44, 18, true, false)
	roof.addCylinderAlongAxis(hubCenter, shaftDir, 0.075*h, nacH*0.44, 0.004*h, 18, false, true)

	// Swept, twisted multi-station airfoil blades
	maxReach := bl * 0.99
	baseAngle := cfg.angleDeg * math.Pi / 180.0

	type station struct {
		frac  float64
		chord float64
		thick float64
		pitch float64 // degrees
		sweep float64 // tangential offset fraction
	}
	stations := []station{
		{0.03, 0.038, 0.034, 18.0, 0.000},
		{0.16, 0.082, 0.024, 15.0, 0.012},
		{0.35, 0.074, 0.018, 11.0, 0.016},
		{0.60, 0.054, 0.012, 7.5, 0.010},
		{0.84, 0.032, 0.007, 5.0, -0.004},
		{1.00, 0.012, 0.003, 3.5, -0.014},
	}

	const profilePts = 8 // closed airfoil cross-section samples

	for i := range cfg.blades {
		theta := baseAngle + 2*math.Pi*float64(i)/float64(cfg.blades)
		radDir, tangDir, fwdDir := mwmlRotorFrame(shaftDir, theta)

		rings := make([][]mwmlVec3, len(stations))
		for sIdx, st := range stations {
			rPos := st.frac * maxReach
			chord := st.chord * bl
			thick := st.thick * bl
			pRad := st.pitch * math.Pi / 180.0
			cAxis := tangDir.Scale(math.Cos(pRad)).Add(fwdDir.Scale(math.Sin(pRad))).Norm()
			tAxis := radDir.Cross(cAxis).Norm()
			center := hubCenter.Add(radDir.Scale(rPos)).Add(tangDir.Scale(st.sweep * bl))

			ring := make([]mwmlVec3, profilePts)
			for p := range profilePts {
				ang := 2 * math.Pi * float64(p) / float64(profilePts)
				// Airfoil-like teardrop profile: rounded leading edge (+cAxis), sharper trailing edge (-cAxis)
				ca := math.Cos(ang)
				sa := math.Sin(ang)
				localC := 0.5 * chord * ca
				// Taper thickness toward trailing edge (ca < 0)
				taper := 0.65 + 0.35*ca
				localT := 0.5 * thick * sa * taper
				ring[p] = center.Add(cAxis.Scale(localC)).Add(tAxis.Scale(localT))
			}
			rings[sIdx] = ring
		}

		// Loft between consecutive stations
		for sIdx := 0; sIdx < len(stations)-1; sIdx++ {
			r0 := rings[sIdx]
			r1 := rings[sIdx+1]
			v0 := float64(sIdx) / float64(len(stations)-1)
			v1 := float64(sIdx+1) / float64(len(stations)-1)
			for p := range profilePts {
				np := (p + 1) % profilePts
				u0 := float64(p) / float64(profilePts)
				u1 := float64(p+1) / float64(profilePts)
				// Outward winding: tAxis = radDir x cAxis, so ring angle increases CCW around +radDir;
				// (r0[np]-r0[p]) x (r1[np]-r0[p]) points radially outward from blade centerline.
				sail.AddFlatQuad(r0[p], r0[np], r1[np], r1[p], u0, v0, u1, v1)
			}
		}

		// Close blade tip cap
		tipRing := rings[len(rings)-1]
		tipCenter := mwmlV(0, 0, 0)
		for _, pt := range tipRing {
			tipCenter = tipCenter.Add(pt)
		}
		tipCenter = tipCenter.Scale(1.0 / float64(len(tipRing)))
		for p := range profilePts {
			np := (p + 1) % profilePts
			sail.AddTri(tipCenter, tipRing[p], tipRing[np], radDir, radDir, radDir, 0.5, 0.5, 1, 0, 0, 1)
		}
	}
}

// BuildMeshWindmill procedurally constructs a multi-material windmill scene grounded at Y = 0.
func BuildMeshWindmill(opts MeshWindmillOptions) (*scenemodel.Built, MeshWindmillReport, error) {
	cfg, err := mwmlNormalizeOptions(opts)
	if err != nil {
		return nil, MeshWindmillReport{}, err
	}

	var rng *rand.Rand
	if cfg.seed != 0 {
		rng = rand.New(rand.NewSource(cfg.seed))
	}

	wall := &mwmlPartBuilder{}
	roof := &mwmlPartBuilder{}
	sail := &mwmlPartBuilder{}

	switch cfg.style {
	case MeshWindmillDutch:
		mwmlBuildDutch(wall, roof, sail, cfg, rng)
	case MeshWindmillStone:
		mwmlBuildStone(wall, roof, sail, cfg, rng)
	case MeshWindmillFarm:
		mwmlBuildFarm(wall, roof, sail, cfg, rng)
	case MeshWindmillMediterranean:
		mwmlBuildMediterranean(wall, roof, sail, cfg, rng)
	case MeshWindmillTurbine:
		mwmlBuildTurbine(wall, roof, sail, cfg, rng)
	}

	type bucket struct {
		name      string
		builder   *mwmlPartBuilder
		colorLin  [3]float32
		roughness float32
		metallic  float32
	}
	buckets := []bucket{
		{"windmill_wall", wall, cfg.wallLin, cfg.palette.wallRough, cfg.palette.wallMetal},
		{"windmill_roof", roof, cfg.roofLin, cfg.palette.roofRough, cfg.palette.roofMetal},
		{"windmill_sail", sail, cfg.sailLin, cfg.palette.sailRough, cfg.palette.sailMetal},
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

	const nodeName = "mesh_windmill"
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshWindmillReport{}, err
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

	report := MeshWindmillReport{
		Style:       string(cfg.style),
		Height:      cfg.height,
		BladeLength: cfg.bladeLength,
		Blades:      cfg.blades,
		Angle:       cfg.angleDeg,
		Seed:        cfg.seed,
		WallColor:   cfg.wallHex,
		RoofColor:   cfg.roofHex,
		SailColor:   cfg.sailHex,
		Materials:   len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		MinY:        minY,
		MaxY:        maxY,
	}
	return built, report, nil
}

// WriteMeshWindmillGLB generates a procedural windmill and writes it as a binary glTF (.glb) file.
func WriteMeshWindmillGLB(outPath string, opts MeshWindmillOptions) (MeshWindmillReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshWindmillReport{}, fmt.Errorf("gen mesh windmill: output path is empty")
	}
	built, report, err := BuildMeshWindmill(opts)
	if err != nil {
		return MeshWindmillReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshWindmillReport{}, fmt.Errorf("gen mesh windmill: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWindmillReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshWindmillReport{}, err
	}
	report.Output = outPath
	return report, nil
}
