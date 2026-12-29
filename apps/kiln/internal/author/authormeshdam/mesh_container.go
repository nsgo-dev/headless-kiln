package authormeshdam

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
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
	mcntDefaultStyle     = "iso20"
	mcntDefaultRibs      = 16
	mcntMinRibs          = 2
	mcntMaxRibs          = 64
	mcntMaxDoorAngle     = 160.0
	mcntOpenDoorAngle    = 110.0
	mcntDefaultBodyColor = "#2c5d8f"
	mcntDefaultTrimColor = "#8c9298"
	mcntDefaultWoodColor = "#7c5c3b"
	mcntDefaultDarkColor = "#24272b"
	mcntDefaultEmisColor = "#38e8ff"
	mcntUVScale          = 1.0
	mcntBodyMetallic     = 0.25
	mcntBodyRoughness    = 0.55
	mcntTrimMetallic     = 0.85
	mcntTrimRoughness    = 0.32
	mcntWoodMetallic     = 0.0
	mcntWoodRoughness    = 0.82
	mcntDarkMetallic     = 0.20
	mcntDarkRoughness    = 0.75
	mcntEmissiveStrength = 2.2
	mcntIso20Length      = 6.06
	mcntIso20Width       = 2.44
	mcntIso20Height      = 2.59
	mcntIso40Length      = 12.19
	mcntIso40Width       = 2.44
	mcntIso40Height      = 2.90
	mcntScifiLength      = 6.40
	mcntScifiWidth       = 2.60
	mcntScifiHeight      = 2.75
)

// MeshContainerOptions configures BuildMeshContainer and WriteMeshContainerGLB.
type MeshContainerOptions struct {
	Style        string  `json:"style,omitempty"`
	Length       float64 `json:"length,omitempty"`
	Width        float64 `json:"width,omitempty"`
	Height       float64 `json:"height,omitempty"`
	DoorAngle    float64 `json:"doorAngle,omitempty"`
	DoorAngleSet bool    `json:"-"`
	Ribs         int     `json:"ribs,omitempty"`
	BodyColor    string  `json:"bodyColor,omitempty"`
	TrimColor    string  `json:"trimColor,omitempty"`
	Seed         int64   `json:"seed,omitempty"`
}

// DefaultMeshContainerOptions returns the default shipping container generation options.
func DefaultMeshContainerOptions() MeshContainerOptions {
	return MeshContainerOptions{
		Style:     mcntDefaultStyle,
		Length:    0,
		Width:     0,
		Height:    0,
		DoorAngle: 0,
		Ribs:      mcntDefaultRibs,
		BodyColor: mcntDefaultBodyColor,
		TrimColor: mcntDefaultTrimColor,
		Seed:      0,
	}
}

// MeshContainerReport summarizes geometry, submeshes, and world bounds of a generated container.
type MeshContainerReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	DoorAngle float64    `json:"doorAngle"`
	Ribs      int        `json:"ribs"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcntResolvedOpts struct {
	style     string
	length    float64
	width     float64
	height    float64
	doorAngle float64
	ribs      int
	bodyColor math3d.Vec4
	trimColor math3d.Vec4
	seed      int64
}

func mcntIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcntCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcntParseHexColor(label, raw string) (math3d.Vec4, error) {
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
	lin := authormeshbook.SRGBToLinearRGB([3]float64{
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

func mcntStyleDefaults(style string) (length, width, height float64) {
	switch style {
	case "iso40":
		return mcntIso40Length, mcntIso40Width, mcntIso40Height
	case "scifi":
		return mcntScifiLength, mcntScifiWidth, mcntScifiHeight
	default:
		return mcntIso20Length, mcntIso20Width, mcntIso20Height
	}
}

func mcntResolveOptions(opts MeshContainerOptions) (mcntResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcntDefaultStyle
	}
	switch style {
	case "iso20", "iso40", "open", "tank", "scifi":
	default:
		return mcntResolvedOpts{}, fmt.Errorf("gen mesh container: unknown style %q (want iso20, iso40, open, tank, or scifi)", opts.Style)
	}

	defL, defW, defH := mcntStyleDefaults(style)

	if !mcntIsFinite(opts.Length) || opts.Length < 0 {
		return mcntResolvedOpts{}, fmt.Errorf("gen mesh container: length must be finite and >= 0, got %v", opts.Length)
	}
	if !mcntIsFinite(opts.Width) || opts.Width < 0 {
		return mcntResolvedOpts{}, fmt.Errorf("gen mesh container: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mcntIsFinite(opts.Height) || opts.Height < 0 {
		return mcntResolvedOpts{}, fmt.Errorf("gen mesh container: height must be finite and >= 0, got %v", opts.Height)
	}

	length := opts.Length
	if length == 0 {
		length = defL
	}
	width := opts.Width
	if width == 0 {
		width = defW
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}

	if length < 1.0 {
		return mcntResolvedOpts{}, fmt.Errorf("gen mesh container: length must be >= 1.0m, got %v", length)
	}
	if width < 0.8 {
		return mcntResolvedOpts{}, fmt.Errorf("gen mesh container: width must be >= 0.8m, got %v", width)
	}
	if height < 0.8 {
		return mcntResolvedOpts{}, fmt.Errorf("gen mesh container: height must be >= 0.8m, got %v", height)
	}

	if !mcntIsFinite(opts.DoorAngle) || opts.DoorAngle < 0 || opts.DoorAngle > mcntMaxDoorAngle {
		return mcntResolvedOpts{}, fmt.Errorf("gen mesh container: door-angle must be in [0, %.0f], got %v", mcntMaxDoorAngle, opts.DoorAngle)
	}
	doorAngle := opts.DoorAngle
	if !opts.DoorAngleSet && doorAngle == 0 && style == "open" {
		doorAngle = mcntOpenDoorAngle
	}

	ribs := opts.Ribs
	if ribs == 0 {
		ribs = mcntDefaultRibs
	}
	if ribs < mcntMinRibs || ribs > mcntMaxRibs {
		return mcntResolvedOpts{}, fmt.Errorf("gen mesh container: ribs must be between %d and %d, got %d", mcntMinRibs, mcntMaxRibs, ribs)
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = mcntDefaultBodyColor
	}
	bodyColor, err := mcntParseHexColor("body-color", bodyHex)
	if err != nil {
		return mcntResolvedOpts{}, err
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = mcntDefaultTrimColor
	}
	trimColor, err := mcntParseHexColor("trim-color", trimHex)
	if err != nil {
		return mcntResolvedOpts{}, err
	}

	return mcntResolvedOpts{
		style:     style,
		length:    length,
		width:     width,
		height:    height,
		doorAngle: doorAngle,
		ribs:      ribs,
		bodyColor: bodyColor,
		trimColor: trimColor,
		seed:      opts.Seed,
	}, nil
}

type mcntBuilder struct {
	invUV float64
	pos   []math3d.Vec3
	nrm   []math3d.Vec3
	uv    []math3d.Vec2
	idx   []uint32
}

func mcntNewBuilder() *mcntBuilder {
	return &mcntBuilder{invUV: 1.0 / mcntUVScale}
}

func (b *mcntBuilder) Empty() bool {
	return len(b.idx) == 0
}

func (b *mcntBuilder) BoxUV(p, n math3d.Vec3) math3d.Vec2 {
	ax := math.Abs(float64(n.X))
	ay := math.Abs(float64(n.Y))
	az := math.Abs(float64(n.Z))
	if ax >= ay && ax >= az {
		return math3d.Vec2{X: float32(float64(p.Z) * b.invUV), Y: float32(float64(p.Y) * b.invUV)}
	}
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(float64(p.X) * b.invUV), Y: float32(float64(p.Z) * b.invUV)}
	}
	return math3d.Vec2{X: float32(float64(p.X) * b.invUV), Y: float32(float64(p.Y) * b.invUV)}
}

func mcntSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mcntCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mcntNormalize(v math3d.Vec3) (math3d.Vec3, bool) {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-12 {
		return math3d.Vec3{}, false
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}, true
}

func (b *mcntBuilder) AddQuad(v0, v1, v2, v3 math3d.Vec3) {
	n, ok := mcntNormalize(mcntCross(mcntSub(v1, v0), mcntSub(v2, v0)))
	if !ok {
		n, ok = mcntNormalize(mcntCross(mcntSub(v2, v0), mcntSub(v3, v0)))
		if !ok {
			return
		}
	}
	base := uint32(len(b.pos))
	b.pos = append(b.pos, v0, v1, v2, v3)
	b.nrm = append(b.nrm, n, n, n, n)
	b.uv = append(b.uv,
		b.BoxUV(v0, n),
		b.BoxUV(v1, n),
		b.BoxUV(v2, n),
		b.BoxUV(v3, n),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *mcntBuilder) AddTri(v0, v1, v2 math3d.Vec3) {
	n, ok := mcntNormalize(mcntCross(mcntSub(v1, v0), mcntSub(v2, v0)))
	if !ok {
		return
	}
	base := uint32(len(b.pos))
	b.pos = append(b.pos, v0, v1, v2)
	b.nrm = append(b.nrm, n, n, n)
	b.uv = append(b.uv, b.BoxUV(v0, n), b.BoxUV(v1, n), b.BoxUV(v2, n))
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mcntBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	fx0, fx1 := float32(x0), float32(x1)
	fy0, fy1 := float32(y0), float32(y1)
	fz0, fz1 := float32(z0), float32(z1)

	// +Z
	b.AddQuad(
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
	)
	// -Z
	b.AddQuad(
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
	)
	// +X
	b.AddQuad(
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
	)
	// -X
	b.AddQuad(
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
	)
	// +Y
	b.AddQuad(
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
	)
	// -Y
	b.AddQuad(
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
	)
}

func mcntRotY(px, pz, angleRad float64, x, y, z float64) math3d.Vec3 {
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	dx := x - px
	dz := z - pz
	return math3d.Vec3{
		X: float32(px + dx*c + dz*s),
		Y: float32(y),
		Z: float32(pz - dx*s + dz*c),
	}
}

func (b *mcntBuilder) AddBoxRotY(px, pz, angleRad, x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	v000 := mcntRotY(px, pz, angleRad, x0, y0, z0)
	v100 := mcntRotY(px, pz, angleRad, x1, y0, z0)
	v110 := mcntRotY(px, pz, angleRad, x1, y1, z0)
	v010 := mcntRotY(px, pz, angleRad, x0, y1, z0)
	v001 := mcntRotY(px, pz, angleRad, x0, y0, z1)
	v101 := mcntRotY(px, pz, angleRad, x1, y0, z1)
	v111 := mcntRotY(px, pz, angleRad, x1, y1, z1)
	v011 := mcntRotY(px, pz, angleRad, x0, y1, z1)

	b.AddQuad(v001, v101, v111, v011) // +Z
	b.AddQuad(v100, v000, v010, v110) // -Z
	b.AddQuad(v101, v100, v110, v111) // +X
	b.AddQuad(v000, v001, v011, v010) // -X
	b.AddQuad(v011, v111, v110, v010) // +Y
	b.AddQuad(v000, v100, v101, v001) // -Y
}

// addCylinderY emits a closed vertical cylinder aligned with the Y axis, optionally rotated around (px, pz).
func (b *mcntBuilder) addCylinderYRot(px, pz, angleRad, cx, cz, y0, y1, r float64, segs int) {
	if y1 <= y0 || r <= 0 || segs < 6 {
		return
	}
	base := uint32(len(b.pos))
	cosA := math.Cos(angleRad)
	sinA := math.Sin(angleRad)
	for i := 0; i <= segs; i++ {
		t := 2.0 * math.Pi * float64(i) / float64(segs)
		ct := math.Cos(t)
		st := math.Sin(t)
		lx := cx + r*ct
		lz := cz + r*st
		p0 := mcntRotY(px, pz, angleRad, lx, y0, lz)
		p1 := mcntRotY(px, pz, angleRad, lx, y1, lz)
		n := math3d.Vec3{
			X: float32(ct*cosA + st*sinA),
			Y: 0,
			Z: float32(-ct*sinA + st*cosA),
		}
		u := float32(float64(i) / float64(segs))
		b.pos = append(b.pos, p0, p1)
		b.nrm = append(b.nrm, n, n)
		b.uv = append(b.uv, math3d.Vec2{X: u, Y: float32(y0 * b.invUV)}, math3d.Vec2{X: u, Y: float32(y1 * b.invUV)})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.idx = append(b.idx, i0, i1, i3, i0, i3, i2)
	}
	// Top and bottom caps
	cTop := mcntRotY(px, pz, angleRad, cx, y1, cz)
	cBot := mcntRotY(px, pz, angleRad, cx, y0, cz)
	for i := 0; i < segs; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		pTop0 := mcntRotY(px, pz, angleRad, cx+r*math.Cos(t0), y1, cz+r*math.Sin(t0))
		pTop1 := mcntRotY(px, pz, angleRad, cx+r*math.Cos(t1), y1, cz+r*math.Sin(t1))
		b.AddTri(cTop, pTop1, pTop0)

		pBot0 := mcntRotY(px, pz, angleRad, cx+r*math.Cos(t0), y0, cz+r*math.Sin(t0))
		pBot1 := mcntRotY(px, pz, angleRad, cx+r*math.Cos(t1), y0, cz+r*math.Sin(t1))
		b.AddTri(cBot, pBot0, pBot1)
	}
}

// addCylinderZ emits an open-ended or capped horizontal cylinder along Z.
func (b *mcntBuilder) AddCylinderZ(cx, cy, z0, z1, r float64, segs int, capped bool) {
	if z1 <= z0 || r <= 0 || segs < 8 {
		return
	}
	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		t := 2.0 * math.Pi * float64(i) / float64(segs)
		ct := math.Cos(t)
		st := math.Sin(t)
		x := float32(cx + r*ct)
		y := float32(cy + r*st)
		n := math3d.Vec3{X: float32(ct), Y: float32(st), Z: 0}
		u := float32(float64(i) / float64(segs))
		b.pos = append(b.pos, math3d.Vec3{X: x, Y: y, Z: float32(z0)}, math3d.Vec3{X: x, Y: y, Z: float32(z1)})
		b.nrm = append(b.nrm, n, n)
		b.uv = append(b.uv, math3d.Vec2{X: u, Y: float32(z0 * b.invUV)}, math3d.Vec2{X: u, Y: float32(z1 * b.invUV)})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.idx = append(b.idx, i0, i2, i3, i0, i3, i1)
	}
	if capped {
		cFront := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)}
		cBack := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)}
		for i := 0; i < segs; i++ {
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0F := math3d.Vec3{X: float32(cx + r*math.Cos(t0)), Y: float32(cy + r*math.Sin(t0)), Z: float32(z1)}
			p1F := math3d.Vec3{X: float32(cx + r*math.Cos(t1)), Y: float32(cy + r*math.Sin(t1)), Z: float32(z1)}
			b.AddTri(cFront, p0F, p1F)
			p0B := math3d.Vec3{X: float32(cx + r*math.Cos(t0)), Y: float32(cy + r*math.Sin(t0)), Z: float32(z0)}
			p1B := math3d.Vec3{X: float32(cx + r*math.Cos(t1)), Y: float32(cy + r*math.Sin(t1)), Z: float32(z0)}
			b.AddTri(cBack, p1B, p0B)
		}
	}
}

// addDomeZ emits a smooth ellipsoidal end cap on a horizontal tank along dirZ (+1 or -1).
func (b *mcntBuilder) addDomeZ(cx, cy, zBase, dirZ, r, depth float64, segs, rings int) {
	if r <= 0 || depth <= 0 || segs < 8 || rings < 2 {
		return
	}
	base := uint32(len(b.pos))
	stride := uint32(segs + 1)
	for j := 0; j <= rings; j++ {
		phi := (0.5 * math.Pi) * float64(j) / float64(rings)
		cp := math.Cos(phi)
		sp := math.Sin(phi)
		rho := r * cp
		z := zBase + dirZ*depth*sp
		for i := 0; i <= segs; i++ {
			t := 2.0 * math.Pi * float64(i) / float64(segs)
			ct := math.Cos(t)
			st := math.Sin(t)
			x := cx + rho*ct
			y := cy + rho*st
			nx := cp * ct / r
			ny := cp * st / r
			nz := dirZ * sp / depth
			n, ok := mcntNormalize(math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			if !ok {
				n = math3d.Vec3{Z: float32(dirZ)}
			}
			b.pos = append(b.pos, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			b.nrm = append(b.nrm, n)
			b.uv = append(b.uv, math3d.Vec2{
				X: float32(float64(i) / float64(segs)),
				Y: float32(float64(j) / float64(rings)),
			})
		}
	}
	for j := 0; j < rings; j++ {
		row0 := base + uint32(j)*stride
		row1 := row0 + stride
		for i := 0; i < segs; i++ {
			a := row0 + uint32(i)
			b0 := a + 1
			c := row1 + uint32(i)
			d := c + 1
			if j == rings-1 {
				// Pole triangle fan
				if dirZ > 0 {
					b.idx = append(b.idx, a, b0, c)
				} else {
					b.idx = append(b.idx, a, c, b0)
				}
				continue
			}
			if dirZ > 0 {
				b.idx = append(b.idx, a, b0, d, a, d, c)
			} else {
				b.idx = append(b.idx, a, d, b0, a, c, d)
			}
		}
	}
}

// addRingZ emits a raised structural reinforcement band around a horizontal Z-aligned cylinder.
func (b *mcntBuilder) AddRingZ(cx, cy, z0, z1, rInner, rOuter float64, segs int) {
	if z1 <= z0 || rOuter <= rInner || segs < 8 {
		return
	}
	b.AddCylinderZ(cx, cy, z0, z1, rOuter, segs, false)
	for i := 0; i < segs; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)
		// +Z flange
		b.AddQuad(
			math3d.Vec3{X: float32(cx + rInner*c0), Y: float32(cy + rInner*s0), Z: float32(z1)},
			math3d.Vec3{X: float32(cx + rOuter*c0), Y: float32(cy + rOuter*s0), Z: float32(z1)},
			math3d.Vec3{X: float32(cx + rOuter*c1), Y: float32(cy + rOuter*s1), Z: float32(z1)},
			math3d.Vec3{X: float32(cx + rInner*c1), Y: float32(cy + rInner*s1), Z: float32(z1)},
		)
		// -Z flange
		b.AddQuad(
			math3d.Vec3{X: float32(cx + rInner*c1), Y: float32(cy + rInner*s1), Z: float32(z0)},
			math3d.Vec3{X: float32(cx + rOuter*c1), Y: float32(cy + rOuter*s1), Z: float32(z0)},
			math3d.Vec3{X: float32(cx + rOuter*c0), Y: float32(cy + rOuter*s0), Z: float32(z0)},
			math3d.Vec3{X: float32(cx + rInner*c0), Y: float32(cy + rInner*s0), Z: float32(z0)},
		)
	}
}

// addCorrugatedWallX emits a trapezoidal corrugated steel side wall facing dirX (+1 or -1).
func (b *mcntBuilder) addCorrugatedWallX(xBase, dirX, y0, y1, z0, z1 float64, ribs int, depth float64, rng *rand.Rand) {
	if y1 <= y0 || z1 <= z0 || ribs < 1 {
		return
	}
	period := (z1 - z0) / float64(ribs)
	type pt struct {
		x, z float64
	}
	profile := make([]pt, 0, ribs*5+1)
	profile = append(profile, pt{x: xBase, z: z0})
	for i := 0; i < ribs; i++ {
		zb := z0 + float64(i)*period
		jitter := 1.0
		if rng != nil {
			jitter = 0.94 + 0.12*rng.Float64()
		}
		xOut := xBase + dirX*depth*jitter
		profile = append(profile,
			pt{x: xBase, z: zb + 0.18*period},
			pt{x: xOut, z: zb + 0.34*period},
			pt{x: xOut, z: zb + 0.66*period},
			pt{x: xBase, z: zb + 0.82*period},
			pt{x: xBase, z: zb + period},
		)
	}
	fy0, fy1 := float32(y0), float32(y1)
	for i := 0; i+1 < len(profile); i++ {
		p0 := profile[i]
		p1 := profile[i+1]
		v00 := math3d.Vec3{X: float32(p0.x), Y: fy0, Z: float32(p0.z)}
		v01 := math3d.Vec3{X: float32(p0.x), Y: fy1, Z: float32(p0.z)}
		v10 := math3d.Vec3{X: float32(p1.x), Y: fy0, Z: float32(p1.z)}
		v11 := math3d.Vec3{X: float32(p1.x), Y: fy1, Z: float32(p1.z)}
		if dirX > 0 {
			b.AddQuad(v10, v00, v01, v11)
		} else {
			b.AddQuad(v00, v10, v11, v01)
		}
		// Close top and bottom rib valleys back to xBase
		if math.Abs(p0.x-xBase) > 1e-6 || math.Abs(p1.x-xBase) > 1e-6 {
			b0Top := math3d.Vec3{X: float32(xBase), Y: fy1, Z: float32(p0.z)}
			b1Top := math3d.Vec3{X: float32(xBase), Y: fy1, Z: float32(p1.z)}
			b0Bot := math3d.Vec3{X: float32(xBase), Y: fy0, Z: float32(p0.z)}
			b1Bot := math3d.Vec3{X: float32(xBase), Y: fy0, Z: float32(p1.z)}
			if dirX < 0 {
				b.AddQuad(b0Top, v01, v11, b1Top)
				b.AddQuad(b1Bot, v10, v00, b0Bot)
			} else {
				b.AddQuad(b1Top, v11, v01, b0Top)
				b.AddQuad(b0Bot, v00, v10, b1Bot)
			}
		}
	}
}

// addCorrugatedRoofY emits a trapezoidal corrugated roof sheet facing +Y, ribs arrayed along Z.
func (b *mcntBuilder) addCorrugatedRoofY(yBase, x0, x1, z0, z1 float64, ribs int, depth float64) {
	if x1 <= x0 || z1 <= z0 || ribs < 1 {
		return
	}
	period := (z1 - z0) / float64(ribs)
	type pt struct {
		y, z float64
	}
	profile := make([]pt, 0, ribs*5+1)
	profile = append(profile, pt{y: yBase, z: z0})
	for i := 0; i < ribs; i++ {
		zb := z0 + float64(i)*period
		yOut := yBase + depth
		profile = append(profile,
			pt{y: yBase, z: zb + 0.20*period},
			pt{y: yOut, z: zb + 0.35*period},
			pt{y: yOut, z: zb + 0.65*period},
			pt{y: yBase, z: zb + 0.80*period},
			pt{y: yBase, z: zb + period},
		)
	}
	fx0, fx1 := float32(x0), float32(x1)
	for i := 0; i+1 < len(profile); i++ {
		p0 := profile[i]
		p1 := profile[i+1]
		v00 := math3d.Vec3{X: fx0, Y: float32(p0.y), Z: float32(p0.z)}
		v10 := math3d.Vec3{X: fx1, Y: float32(p0.y), Z: float32(p0.z)}
		v11 := math3d.Vec3{X: fx1, Y: float32(p1.y), Z: float32(p1.z)}
		v01 := math3d.Vec3{X: fx0, Y: float32(p1.y), Z: float32(p1.z)}
		// Outward +Y winding: (v01, v11, v10, v00)
		b.AddQuad(v01, v11, v10, v00)
		if math.Abs(p0.y-yBase) > 1e-6 || math.Abs(p1.y-yBase) > 1e-6 {
			// Cap on +X and -X sides back down to yBase
			b0R := math3d.Vec3{X: fx1, Y: float32(yBase), Z: float32(p0.z)}
			b1R := math3d.Vec3{X: fx1, Y: float32(yBase), Z: float32(p1.z)}
			b.AddQuad(b1R, b0R, v10, v11)
			b0L := math3d.Vec3{X: fx0, Y: float32(yBase), Z: float32(p0.z)}
			b1L := math3d.Vec3{X: fx0, Y: float32(yBase), Z: float32(p1.z)}
			b.AddQuad(b0L, b1L, v01, v00)
		}
	}
}

// addCorrugatedFrontZ emits a trapezoidal corrugated front bulkhead facing -Z.
func (b *mcntBuilder) addCorrugatedFrontZ(zBase, x0, x1, y0, y1 float64, ribs int, depth float64) {
	if x1 <= x0 || y1 <= y0 || ribs < 1 {
		return
	}
	period := (x1 - x0) / float64(ribs)
	type pt struct {
		x, z float64
	}
	profile := make([]pt, 0, ribs*5+1)
	profile = append(profile, pt{x: x0, z: zBase})
	for i := 0; i < ribs; i++ {
		xb := x0 + float64(i)*period
		zOut := zBase - depth
		profile = append(profile,
			pt{x: xb + 0.18*period, z: zBase},
			pt{x: xb + 0.34*period, z: zOut},
			pt{x: xb + 0.66*period, z: zOut},
			pt{x: xb + 0.82*period, z: zBase},
			pt{x: xb + period, z: zBase},
		)
	}
	fy0, fy1 := float32(y0), float32(y1)
	for i := 0; i+1 < len(profile); i++ {
		p0 := profile[i]
		p1 := profile[i+1]
		v00 := math3d.Vec3{X: float32(p0.x), Y: fy0, Z: float32(p0.z)}
		v01 := math3d.Vec3{X: float32(p0.x), Y: fy1, Z: float32(p0.z)}
		v10 := math3d.Vec3{X: float32(p1.x), Y: fy0, Z: float32(p1.z)}
		v11 := math3d.Vec3{X: float32(p1.x), Y: fy1, Z: float32(p1.z)}
		// Outward -Z winding
		b.AddQuad(v10, v00, v01, v11)
		if math.Abs(p0.z-zBase) > 1e-6 || math.Abs(p1.z-zBase) > 1e-6 {
			b0T := math3d.Vec3{X: float32(p0.x), Y: fy1, Z: float32(zBase)}
			b1T := math3d.Vec3{X: float32(p1.x), Y: fy1, Z: float32(zBase)}
			b.AddQuad(b0T, b1T, v11, v01)
			b0B := math3d.Vec3{X: float32(p0.x), Y: fy0, Z: float32(zBase)}
			b1B := math3d.Vec3{X: float32(p1.x), Y: fy0, Z: float32(zBase)}
			b.AddQuad(b1B, b0B, v00, v10)
		}
	}
}

func (b *mcntBuilder) buildMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.WithArea(b.pos, b.idx),
	})
}

type mcntSlots struct {
	body     *mcntBuilder
	trim     *mcntBuilder
	wood     *mcntBuilder
	dark     *mcntBuilder
	emissive *mcntBuilder
}

func mcntNewSlots() *mcntSlots {
	return &mcntSlots{
		body:     mcntNewBuilder(),
		trim:     mcntNewBuilder(),
		wood:     mcntNewBuilder(),
		dark:     mcntNewBuilder(),
		emissive: mcntNewBuilder(),
	}
}

// mcntAddCornerCasting builds an ISO corner casting block with recessed twist-lock hole detail.
func mcntAddCornerCasting(s *mcntSlots, x0, x1, y0, y1, z0, z1 float64) {
	s.trim.AddBox(x0, x1, y0, y1, z0, z1)
	// Add recessed dark twist-lock slot insets on the exposed side/end faces.
	dx := x1 - x0
	dy := y1 - y0
	dz := z1 - z0
	inset := 0.004
	slotW := dx * 0.42
	slotH := dy * 0.40
	slotD := dz * 0.42
	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	cz := 0.5 * (z0 + z1)
	if x0 < 0 {
		s.dark.AddBox(x0-inset, x0+inset, cy-slotH/2, cy+slotH/2, cz-slotD/2, cz+slotD/2)
	} else {
		s.dark.AddBox(x1-inset, x1+inset, cy-slotH/2, cy+slotH/2, cz-slotD/2, cz+slotD/2)
	}
	if z0 < 0 {
		s.dark.AddBox(cx-slotW/2, cx+slotW/2, cy-slotH/2, cy+slotH/2, z0-inset, z0+inset)
	} else {
		s.dark.AddBox(cx-slotW/2, cx+slotW/2, cy-slotH/2, cy+slotH/2, z1-inset, z1+inset)
	}
}

// mcntAddCornerCastings adds all 8 ISO corner castings grounded at Y = 0.
func mcntAddCornerCastings(s *mcntSlots, L, W, H, cw, ch, cl float64) {
	halfW := W / 2
	halfL := L / 2
	// Bottom 4 corners (grounded at Y = 0)
	mcntAddCornerCasting(s, -halfW, -halfW+cw, 0, ch, -halfL, -halfL+cl)
	mcntAddCornerCasting(s, halfW-cw, halfW, 0, ch, -halfL, -halfL+cl)
	mcntAddCornerCasting(s, -halfW, -halfW+cw, 0, ch, halfL-cl, halfL)
	mcntAddCornerCasting(s, halfW-cw, halfW, 0, ch, halfL-cl, halfL)
	// Top 4 corners (reaching Y = H)
	mcntAddCornerCasting(s, -halfW, -halfW+cw, H-ch, H, -halfL, -halfL+cl)
	mcntAddCornerCasting(s, halfW-cw, halfW, H-ch, H, -halfL, -halfL+cl)
	mcntAddCornerCasting(s, -halfW, -halfW+cw, H-ch, H, halfL-cl, halfL)
	mcntAddCornerCasting(s, halfW-cw, halfW, H-ch, H, halfL-cl, halfL)
}

// mcntBuildISOBox builds iso20, iso40, and open corrugated steel shipping containers.
func mcntBuildISOBox(s *mcntSlots, o mcntResolvedOpts, rng *rand.Rand) {
	L, W, H := o.length, o.width, o.height
	halfL, halfW := L/2, W/2

	// Structural dimensions scaled conservatively to container size.
	cw := math.Min(0.18, W*0.09)
	ch := math.Min(0.18, H*0.09)
	cl := math.Min(0.20, L*0.06)

	postW := cw * 0.78
	railH := ch * 0.85
	railW := cw * 0.75
	floorTop := railH
	wallThick := math.Min(0.055, W*0.03)
	corrDepth := math.Min(0.045, W*0.025)

	// 1. Eight ISO corner castings (bare steel trim, bottom grounded at Y=0).
	mcntAddCornerCastings(s, L, W, H, cw, ch, cl)

	// 2. Vertical corner posts connecting bottom and top corner castings.
	s.body.AddBox(-halfW, -halfW+postW, ch, H-ch, -halfL, -halfL+cl*0.85)
	s.body.AddBox(halfW-postW, halfW, ch, H-ch, -halfL, -halfL+cl*0.85)
	s.body.AddBox(-halfW, -halfW+postW, ch, H-ch, halfL-cl*0.85, halfL)
	s.body.AddBox(halfW-postW, halfW, ch, H-ch, halfL-cl*0.85, halfL)

	// 3. Bottom and top perimeter rails.
	// Bottom longitudinal rails (with forklift pocket recesses along the lower middle).
	pocketHalfSpan := math.Min(L*0.18, 1.15)
	pocketW := math.Min(L*0.06, 0.36)
	pocketH := railH * 0.62
	mcntAddBottomRailWithPockets := func(x0, x1 float64) {
		zA := -halfL + cl
		zB := halfL - cl
		p1a, p1b := -pocketHalfSpan-pocketW/2, -pocketHalfSpan+pocketW/2
		p2a, p2b := pocketHalfSpan-pocketW/2, pocketHalfSpan+pocketW/2
		if p1a > zA+0.15 && p2b < zB-0.15 && p1b < p2a-0.15 {
			s.body.AddBox(x0, x1, 0, railH, zA, p1a)
			s.body.AddBox(x0, x1, pocketH, railH, p1a, p1b)
			s.dark.AddBox(x0+0.01, x1-0.01, 0.01, pocketH, p1a, p1b)
			s.body.AddBox(x0, x1, 0, railH, p1b, p2a)
			s.body.AddBox(x0, x1, pocketH, railH, p2a, p2b)
			s.dark.AddBox(x0+0.01, x1-0.01, 0.01, pocketH, p2a, p2b)
			s.body.AddBox(x0, x1, 0, railH, p2b, zB)
		} else {
			s.body.AddBox(x0, x1, 0, railH, zA, zB)
		}
	}
	mcntAddBottomRailWithPockets(-halfW, -halfW+railW)
	mcntAddBottomRailWithPockets(halfW-railW, halfW)

	// Bottom end sills.
	s.body.AddBox(-halfW+cw, halfW-cw, 0, railH, -halfL, -halfL+cl*0.85)
	s.body.AddBox(-halfW+cw, halfW-cw, 0, railH, halfL-cl*0.85, halfL)

	// Top longitudinal rails and end headers.
	s.body.AddBox(-halfW, -halfW+railW, H-railH, H, -halfL+cl, halfL-cl)
	s.body.AddBox(halfW-railW, halfW, H-railH, H, -halfL+cl, halfL-cl)
	s.body.AddBox(-halfW+cw, halfW-cw, H-railH, H, -halfL, -halfL+cl*0.85)
	s.body.AddBox(-halfW+cw, halfW-cw, H-railH, H, halfL-cl*0.85, halfL)

	// High-cube iso40 reinforced mid-span side stiffener rails and center posts.
	if o.style == "iso40" {
		midRailH := 0.07
		midY := H * 0.50
		s.body.AddBox(-halfW, -halfW+railW*0.65, midY-midRailH/2, midY+midRailH/2, -halfL+cl, halfL-cl)
		s.body.AddBox(halfW-railW*0.65, halfW, midY-midRailH/2, midY+midRailH/2, -halfL+cl, halfL-cl)
		// Center vertical side stiffener posts
		stiffZ := 0.09
		s.body.AddBox(-halfW, -halfW+railW*0.75, railH, H-railH, -stiffZ/2, stiffZ/2)
		s.body.AddBox(halfW-railW*0.75, halfW, railH, H-railH, -stiffZ/2, stiffZ/2)
	}

	// 4. Chassis under-floor steel crossbeams + interior wood plank floor.
	innerX0 := -halfW + railW
	innerX1 := halfW - railW
	innerZ0 := -halfL + cl*0.85
	innerZ1 := halfL - cl*0.85
	plankThick := 0.035
	floorY0 := floorTop - plankThick
	// Steel underbelly plate supporting the wood deck.
	s.dark.AddBox(innerX0, innerX1, 0.03, floorY0, innerZ0, innerZ1)

	// Wood plank floor (segmented longitudinal timber planks for crisp visual detail).
	plankCount := 8
	plankW := (innerX1 - innerX0) / float64(plankCount)
	gap := 0.004
	for i := 0; i < plankCount; i++ {
		px0 := innerX0 + float64(i)*plankW + gap*0.5
		px1 := innerX0 + float64(i+1)*plankW - gap*0.5
		pyOffset := 0.0
		if rng != nil {
			pyOffset = (rng.Float64() - 0.5) * 0.002
		}
		s.wood.AddBox(px0, px1, floorY0, floorTop+pyOffset, innerZ0, innerZ1)
	}

	// For open walkthrough style, add a beveled steel entry ramp plate at the +Z threshold.
	if o.style == "open" {
		rampLen := math.Min(0.28, L*0.06)
		s.trim.AddQuad(
			math3d.Vec3{X: float32(innerX0), Y: float32(floorTop), Z: float32(halfL)},
			math3d.Vec3{X: float32(innerX0), Y: 0, Z: float32(halfL + rampLen)},
			math3d.Vec3{X: float32(innerX1), Y: 0, Z: float32(halfL + rampLen)},
			math3d.Vec3{X: float32(innerX1), Y: float32(floorTop), Z: float32(halfL)},
		)
		// Close ramp bottom and side wedges
		s.trim.AddQuad(
			math3d.Vec3{X: float32(innerX0), Y: 0, Z: float32(halfL)},
			math3d.Vec3{X: float32(innerX1), Y: 0, Z: float32(halfL)},
			math3d.Vec3{X: float32(innerX1), Y: 0, Z: float32(halfL + rampLen)},
			math3d.Vec3{X: float32(innerX0), Y: 0, Z: float32(halfL + rampLen)},
		)
		s.trim.AddTri(
			math3d.Vec3{X: float32(innerX0), Y: 0, Z: float32(halfL)},
			math3d.Vec3{X: float32(innerX0), Y: 0, Z: float32(halfL + rampLen)},
			math3d.Vec3{X: float32(innerX0), Y: float32(floorTop), Z: float32(halfL)},
		)
		s.trim.AddTri(
			math3d.Vec3{X: float32(innerX1), Y: 0, Z: float32(halfL)},
			math3d.Vec3{X: float32(innerX1), Y: float32(floorTop), Z: float32(halfL)},
			math3d.Vec3{X: float32(innerX1), Y: 0, Z: float32(halfL + rampLen)},
		)
	}

	// 5. Corrugated side walls (left -X, right +X) + solid interior wall backing.
	wallY0 := railH
	wallY1 := H - railH
	wallZ0 := -halfL + cl*0.85
	wallZ1 := halfL - cl*0.85

	// Left wall backing + outer trapezoidal corrugations.
	leftOuterX := -halfW + corrDepth
	s.body.AddBox(leftOuterX, leftOuterX+wallThick, wallY0, wallY1, wallZ0, wallZ1)
	s.body.addCorrugatedWallX(leftOuterX, -1, wallY0, wallY1, wallZ0, wallZ1, o.ribs, corrDepth, rng)

	// Right wall backing + outer trapezoidal corrugations.
	rightOuterX := halfW - corrDepth
	s.body.AddBox(rightOuterX-wallThick, rightOuterX, wallY0, wallY1, wallZ0, wallZ1)
	s.body.addCorrugatedWallX(rightOuterX, +1, wallY0, wallY1, wallZ0, wallZ1, o.ribs, corrDepth, rng)

	// 6. Corrugated roof + solid ceiling backing.
	roofBaseY := H - corrDepth
	s.body.AddBox(-halfW+railW, halfW-railW, roofBaseY-wallThick, roofBaseY, wallZ0, wallZ1)
	s.body.addCorrugatedRoofY(roofBaseY, -halfW+railW, halfW-railW, wallZ0, wallZ1, o.ribs, corrDepth)

	// 7. Corrugated front bulkhead (-Z) + interior bulkhead backing.
	frontOuterZ := -halfL + corrDepth
	frontRibs := max(4, o.ribs/2)
	s.body.AddBox(-halfW+postW, halfW-postW, wallY0, wallY1, frontOuterZ, frontOuterZ+wallThick)
	s.body.addCorrugatedFrontZ(frontOuterZ, -halfW+postW, halfW-postW, wallY0, wallY1, frontRibs, corrDepth)

	// 8. Rear double doors (+Z) with vertical locking bars, cam keepers, handles, and hinges.
	mcntAddDoubleDoors(s, halfW-postW, wallY0, wallY1, halfL, o.doorAngle, rng)
}

// mcntAddDoubleDoors builds left and right swing-open container doors at +Z with locking hardware.
func mcntAddDoubleDoors(s *mcntSlots, doorHalfW, y0, y1, zFront, doorAngleDeg float64, rng *rand.Rand) {
	doorThick := 0.055
	gap := 0.012
	leafW := doorHalfW - gap*0.5
	zBack := zFront - doorThick

	// Subtle per-leaf angle asymmetry from seed when doors are open.
	asymL, asymR := 0.0, 0.0
	if doorAngleDeg > 1.0 && rng != nil {
		asymL = (rng.Float64() - 0.5) * 6.0
		asymR = (rng.Float64() - 0.5) * 6.0
	}
	angL := -math.Max(0, math.Min(mcntMaxDoorAngle, doorAngleDeg+asymL)) * math.Pi / 180.0
	angR := math.Max(0, math.Min(mcntMaxDoorAngle, doorAngleDeg+asymR)) * math.Pi / 180.0

	buildLeaf := func(pivotX, angleRad, x0, x1 float64) {
		// Main door slab.
		s.body.AddBoxRotY(pivotX, zFront, angleRad, x0, x1, y0, y1, zBack, zFront)
		// Perimeter rubber gasket strip.
		g := 0.018
		s.dark.AddBoxRotY(pivotX, zFront, angleRad, x0, x1, y0, y0+g, zBack-0.004, zFront+0.004)
		s.dark.AddBoxRotY(pivotX, zFront, angleRad, x0, x1, y1-g, y1, zBack-0.004, zFront+0.004)

		// Recessed horizontal door corrugation ribs on outer face.
		ribCount := 4
		panelH := y1 - y0 - 0.24
		if panelH > 0.3 {
			step := panelH / float64(ribCount)
			for i := 0; i < ribCount; i++ {
				ry0 := y0 + 0.14 + float64(i)*step
				ry1 := ry0 + step*0.45
				s.body.AddBoxRotY(pivotX, zFront, angleRad, x0+0.08, x1-0.08, ry0, ry1, zFront, zFront+0.018)
			}
		}

		// Two vertical metallic cam locking bars per leaf.
		barR := 0.016
		barZ := zFront + 0.038
		barX1 := x0 + (x1-x0)*0.32
		barX2 := x0 + (x1-x0)*0.68
		for _, bx := range []float64{barX1, barX2} {
			s.trim.addCylinderYRot(pivotX, zFront, angleRad, bx, barZ, y0+0.03, y1-0.03, barR, 10)
			// Top & bottom cam keepers.
			s.trim.AddBoxRotY(pivotX, zFront, angleRad, bx-0.03, bx+0.03, y0+0.03, y0+0.09, zFront, barZ+0.02)
			s.trim.AddBoxRotY(pivotX, zFront, angleRad, bx-0.03, bx+0.03, y1-0.09, y1-0.03, zFront, barZ+0.02)
			// Lever handle near waist height.
			hy := y0 + (y1-y0)*0.42
			s.trim.AddBoxRotY(pivotX, zFront, angleRad, bx-0.015, bx+0.14, hy-0.015, hy+0.015, barZ, barZ+0.026)
		}

		// Three heavy door hinges on the pivot edge.
		for _, frac := range []float64{0.15, 0.50, 0.85} {
			hy := y0 + (y1-y0)*frac
			hx0 := pivotX - 0.025
			hx1 := pivotX + 0.025
			s.trim.AddBoxRotY(pivotX, zFront, angleRad, hx0, hx1, hy-0.035, hy+0.035, zFront-0.01, zFront+0.032)
		}
	}

	// Left leaf: hinged at -doorHalfW, spans [-doorHalfW, -gap/2].
	buildLeaf(-doorHalfW, angL, -doorHalfW, -doorHalfW+leafW)
	// Right leaf: hinged at +doorHalfW, spans [+gap/2, +doorHalfW].
	buildLeaf(doorHalfW, angR, doorHalfW-leafW, doorHalfW)
}

// mcntBuildTank builds an industrial ISO frame tank container (tanktainer).
func mcntBuildTank(s *mcntSlots, o mcntResolvedOpts, rng *rand.Rand) {
	L, W, H := o.length, o.width, o.height
	halfL, halfW := L/2, W/2

	cw := math.Min(0.18, W*0.09)
	ch := math.Min(0.18, H*0.09)
	cl := math.Min(0.20, L*0.06)
	beam := math.Min(0.13, W*0.065)

	// 1. Eight ISO corner castings grounded at Y = 0.
	mcntAddCornerCastings(s, L, W, H, cw, ch, cl)

	// 2. Open structural steel beam cage frame (painted body color).
	// 4 vertical corner posts.
	s.body.AddBox(-halfW, -halfW+beam, ch, H-ch, -halfL, -halfL+beam)
	s.body.AddBox(halfW-beam, halfW, ch, H-ch, -halfL, -halfL+beam)
	s.body.AddBox(-halfW, -halfW+beam, ch, H-ch, halfL-beam, halfL)
	s.body.AddBox(halfW-beam, halfW, ch, H-ch, halfL-beam, halfL)

	// 4 longitudinal rails (bottom and top).
	s.body.AddBox(-halfW, -halfW+beam, 0, beam, -halfL+cl, halfL-cl)
	s.body.AddBox(halfW-beam, halfW, 0, beam, -halfL+cl, halfL-cl)
	s.body.AddBox(-halfW, -halfW+beam, H-beam, H, -halfL+cl, halfL-cl)
	s.body.AddBox(halfW-beam, halfW, H-beam, H, -halfL+cl, halfL-cl)

	// 4 end cross-beams (front -Z, rear +Z, bottom and top).
	s.body.AddBox(-halfW+cw, halfW-cw, 0, beam, -halfL, -halfL+beam)
	s.body.AddBox(-halfW+cw, halfW-cw, 0, beam, halfL-beam, halfL)
	s.body.AddBox(-halfW+cw, halfW-cw, H-beam, H, -halfL, -halfL+beam)
	s.body.AddBox(-halfW+cw, halfW-cw, H-beam, H, halfL-beam, halfL)

	// Lower cross-ties / saddle cradles under the tank.
	saddleZs := []float64{-L * 0.30, 0, L * 0.30}
	for _, sz := range saddleZs {
		s.body.AddBox(-halfW+beam, halfW-beam, 0.04, beam*1.35, sz-beam*0.6, sz+beam*0.6)
	}

	// 3. Pressurized horizontal cylindrical steel tank with domed end caps.
	tankR := math.Min(W*0.43, H*0.41)
	tankCY := H*0.50 + 0.04
	domeDepth := math.Min(tankR*0.45, L*0.12)
	cylHalfL := halfL - cl - domeDepth
	if cylHalfL < 0.2 {
		cylHalfL = halfL * 0.5
		domeDepth = math.Max(0.1, halfL-cl-cylHalfL)
	}
	tankSegs := 28
	s.trim.AddCylinderZ(0, tankCY, -cylHalfL, cylHalfL, tankR, tankSegs, false)
	s.trim.addDomeZ(0, tankCY, cylHalfL, +1, tankR, domeDepth, tankSegs, 8)
	s.trim.addDomeZ(0, tankCY, -cylHalfL, -1, tankR, domeDepth, tankSegs, 8)

	// Circumferential reinforcement rings driven by ribs.
	ringCount := max(2, o.ribs/3)
	ringThick := math.Min(0.055, (2*cylHalfL)/float64(ringCount*4))
	ringHeight := 0.032
	for i := 0; i < ringCount; i++ {
		frac := (float64(i) + 0.5) / float64(ringCount)
		rz := -cylHalfL + frac*(2*cylHalfL)
		jitter := 0.0
		if rng != nil {
			jitter = (rng.Float64() - 0.5) * 0.004
		}
		s.body.AddRingZ(0, tankCY, rz-ringThick/2, rz+ringThick/2, tankR-0.005, tankR+ringHeight+jitter, tankSegs)
	}

	// 4. Top inspection walkway grating & manhole hatch.
	walkY := math.Min(H-0.04, tankCY+tankR+0.03)
	walkW := math.Min(0.55, W*0.26)
	s.dark.AddBox(-walkW/2, walkW/2, walkY, walkY+0.03, -halfL+cl, halfL-cl)
	// Support stanchions from top side rails to walkway.
	for _, sz := range []float64{-L * 0.35, 0, L * 0.35} {
		s.body.AddBox(-halfW+beam, -walkW/2, walkY-0.04, walkY, sz-0.03, sz+0.03)
		s.body.AddBox(walkW/2, halfW-beam, walkY-0.04, walkY, sz-0.03, sz+0.03)
	}
	// Top manhole flange & lid.
	hatchR := math.Min(0.26, tankR*0.28)
	s.trim.addCylinderYRot(0, 0, 0, 0, 0, tankCY+tankR-0.04, walkY+0.07, hatchR, 16)

	// 5. Rear vertical access ladder on +Z end frame (right side).
	ladX0 := halfW - beam - 0.42
	ladX1 := halfW - beam - 0.08
	ladZ := halfL - beam*0.4
	s.trim.AddBox(ladX0, ladX0+0.03, beam, H-beam, ladZ-0.02, ladZ+0.02)
	s.trim.AddBox(ladX1-0.03, ladX1, beam, H-beam, ladZ-0.02, ladZ+0.02)
	rungs := 7
	for i := 1; i <= rungs; i++ {
		ry := beam + (H-2*beam)*float64(i)/float64(rungs+1)
		s.trim.AddBox(ladX0, ladX1, ry-0.014, ry+0.014, ladZ-0.014, ladZ+0.014)
	}
}

// mcntBuildScifi builds an armored orbital drop-freight container with chamfered bulkhead ribs,
// corner landing pads, and emissive status strips.
func mcntBuildScifi(s *mcntSlots, o mcntResolvedOpts, rng *rand.Rand) {
	L, W, H := o.length, o.width, o.height
	halfL, halfW := L/2, W/2

	padH := math.Min(0.18, H*0.08)
	padW := math.Min(0.42, W*0.18)
	padL := math.Min(0.55, L*0.11)
	chamfer := math.Min(0.28, math.Min(W, H)*0.12)

	hullY0 := padH
	hullY1 := H
	hullZ0 := -halfL
	hullZ1 := halfL

	// 1. Four heavy splayed corner landing pads grounded at Y = 0.
	padPositions := [][2]float64{
		{-halfW + padW/2, -halfL + padL/2},
		{halfW - padW/2, -halfL + padL/2},
		{-halfW + padW/2, halfL - padL/2},
		{halfW - padW/2, halfL - padL/2},
	}
	for _, pp := range padPositions {
		cx, cz := pp[0], pp[1]
		// Lower footplate (grounded at Y = 0).
		s.trim.AddBox(cx-padW/2, cx+padW/2, 0, padH*0.42, cz-padL/2, cz+padL/2)
		// Shock absorber column.
		s.dark.AddBox(cx-padW*0.36, cx+padW*0.36, padH*0.42, padH+0.04, cz-padL*0.36, cz+padL*0.36)
	}

	// 2. Chamfered octagonal armored hull shell (hollow inside so rear hatch can open).
	wallT := math.Min(0.10, W*0.05)
	// Bottom belly deck (body + interior dark deck floor).
	s.body.AddBox(-halfW+chamfer, halfW-chamfer, hullY0, hullY0+wallT, hullZ0, hullZ1)
	s.dark.AddBox(-halfW+chamfer+0.04, halfW-chamfer-0.04, hullY0+wallT, hullY0+wallT+0.025, hullZ0+wallT, hullZ1-wallT)

	// Top armored roof.
	s.body.AddBox(-halfW+chamfer, halfW-chamfer, hullY1-wallT, hullY1, hullZ0, hullZ1)

	// Vertical side armor walls.
	s.body.AddBox(-halfW, -halfW+wallT, hullY0+chamfer, hullY1-chamfer, hullZ0, hullZ1)
	s.body.AddBox(halfW-wallT, halfW, hullY0+chamfer, hullY1-chamfer, hullZ0, hullZ1)

	// Four 45-degree chamfered longitudinal armor bevels (connecting sides to top/bottom).
	addChamferStrip := func(ax, ay, bx, by float64) {
		// Outer bevel quad along Z
		s.body.AddQuad(
			math3d.Vec3{X: float32(ax), Y: float32(ay), Z: float32(hullZ0)},
			math3d.Vec3{X: float32(ax), Y: float32(ay), Z: float32(hullZ1)},
			math3d.Vec3{X: float32(bx), Y: float32(by), Z: float32(hullZ1)},
			math3d.Vec3{X: float32(bx), Y: float32(by), Z: float32(hullZ0)},
		)
	}
	// Top-left bevel: (-halfW, hullY1-chamfer) -> (-halfW+chamfer, hullY1)
	addChamferStrip(-halfW, hullY1-chamfer, -halfW+chamfer, hullY1)
	// Top-right bevel: (halfW-chamfer, hullY1) -> (halfW, hullY1-chamfer)
	addChamferStrip(halfW-chamfer, hullY1, halfW, hullY1-chamfer)
	// Bottom-left bevel: (-halfW+chamfer, hullY0) -> (-halfW, hullY0+chamfer)
	addChamferStrip(-halfW+chamfer, hullY0, -halfW, hullY0+chamfer)
	// Bottom-right bevel: (halfW, hullY0+chamfer) -> (halfW-chamfer, hullY0)
	addChamferStrip(halfW, hullY0+chamfer, halfW-chamfer, hullY0)

	// Front armored bulkhead (-Z).
	s.body.AddBox(-halfW+wallT, halfW-wallT, hullY0+wallT, hullY1-wallT, hullZ0, hullZ0+wallT)

	// 3. External armored bulkhead ribs wrapping around the hull (count driven by ribs).
	ribCount := max(2, o.ribs/2)
	ribThick := math.Min(0.11, (L*0.55)/float64(ribCount*2))
	ribOut := 0.055
	for i := 0; i < ribCount; i++ {
		frac := (float64(i) + 0.5) / float64(ribCount)
		rz := -halfL*0.86 + frac*(L*0.86)
		jitter := 0.0
		if rng != nil {
			jitter = (rng.Float64() - 0.5) * 0.005
		}
		ro := ribOut + jitter
		// Left & right rib segments.
		s.trim.AddBox(-halfW-ro, -halfW+0.01, hullY0+chamfer, hullY1-chamfer, rz-ribThick/2, rz+ribThick/2)
		s.trim.AddBox(halfW-0.01, halfW+ro, hullY0+chamfer, hullY1-chamfer, rz-ribThick/2, rz+ribThick/2)
		// Top rib segment.
		s.trim.AddBox(-halfW+chamfer, halfW-chamfer, hullY1-0.01, hullY1+ro, rz-ribThick/2, rz+ribThick/2)
	}

	// 4. Glowing emissive status strips along upper flanks and rear corners.
	stripY0 := hullY1 - chamfer - 0.16
	stripY1 := stripY0 + 0.065
	stripOut := 0.018
	s.emissive.AddBox(-halfW-stripOut, -halfW+0.005, stripY0, stripY1, -halfL*0.78, halfL*0.78)
	s.emissive.AddBox(halfW-0.005, halfW+stripOut, stripY0, stripY1, -halfL*0.78, halfL*0.78)
	// Rear beacon strips flanking the cargo hatch.
	beaconH := 0.24
	beaconY0 := hullY1 - chamfer - beaconH
	s.emissive.AddBox(-halfW+0.02, -halfW+wallT-0.01, beaconY0, beaconY0+beaconH, hullZ1-0.005, hullZ1+stripOut)
	s.emissive.AddBox(halfW-wallT+0.01, halfW-0.02, beaconY0, beaconY0+beaconH, hullZ1-0.005, hullZ1+stripOut)

	// 5. Rear armored double hatch doors (+Z, respects -door-angle).
	mcntAddDoubleDoors(s, halfW-wallT, hullY0+wallT, hullY1-wallT, hullZ1, o.doorAngle, rng)
}

// BuildMeshContainer builds a procedural 3D shipping container scene model and report.
func BuildMeshContainer(opts MeshContainerOptions) (*scenemodel.Built, MeshContainerReport, error) {
	o, err := mcntResolveOptions(opts)
	if err != nil {
		return nil, MeshContainerReport{}, err
	}

	var rng *rand.Rand
	if o.seed != 0 {
		rng = rand.New(rand.NewSource(o.seed))
	}

	slots := mcntNewSlots()
	switch o.style {
	case "iso20", "iso40", "open":
		mcntBuildISOBox(slots, o, rng)
	case "tank":
		mcntBuildTank(slots, o, rng)
	case "scifi":
		mcntBuildScifi(slots, o, rng)
	}

	woodColor, _ := mcntParseHexColor("wood", mcntDefaultWoodColor)
	darkColor, _ := mcntParseHexColor("dark", mcntDefaultDarkColor)
	emisColor, _ := mcntParseHexColor("emissive", mcntDefaultEmisColor)

	type slotSpec struct {
		name      string
		builder   *mcntBuilder
		color     math3d.Vec4
		metallic  float32
		roughness float32
		emissive  math3d.Vec3
	}

	specs := []slotSpec{
		{
			name:      "container_body",
			builder:   slots.body,
			color:     o.bodyColor,
			metallic:  mcntBodyMetallic,
			roughness: mcntBodyRoughness,
		},
		{
			name:      "container_trim",
			builder:   slots.trim,
			color:     o.trimColor,
			metallic:  mcntTrimMetallic,
			roughness: mcntTrimRoughness,
		},
		{
			name:      "container_wood_floor",
			builder:   slots.wood,
			color:     woodColor,
			metallic:  mcntWoodMetallic,
			roughness: mcntWoodRoughness,
		},
		{
			name:      "container_dark_accent",
			builder:   slots.dark,
			color:     darkColor,
			metallic:  mcntDarkMetallic,
			roughness: mcntDarkRoughness,
		},
		{
			name:      "container_emissive",
			builder:   slots.emissive,
			color:     emisColor,
			metallic:  0.1,
			roughness: 0.25,
			emissive: math3d.Vec3{
				X: emisColor.X * mcntEmissiveStrength,
				Y: emisColor.Y * mcntEmissiveStrength,
				Z: emisColor.Z * mcntEmissiveStrength,
			},
		},
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	parts := make([]scenemodel.Part, 0, len(specs))
	totalVerts := 0
	totalTris := 0

	for _, sp := range specs {
		if sp.builder.Empty() {
			continue
		}
		mesh := sp.builder.buildMesh()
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
		idx := uint32(len(parts))
		mat := scenemodel.Material{
			Name:      sp.name,
			BaseColor: sp.color,
			Metallic:  sp.metallic,
			Roughness: sp.roughness,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material:   mat,
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mcntCleanZero(bMin[axis])
		bMax[axis] = mcntCleanZero(bMax[axis])
	}

	nodeName := "container_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshContainerReport{}, err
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

	report := MeshContainerReport{
		Style:     o.style,
		Length:    o.length,
		Width:     o.width,
		Height:    o.height,
		DoorAngle: o.doorAngle,
		Ribs:      o.ribs,
		Seed:      o.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, report, nil
}

// WriteMeshContainerGLB generates a procedural shipping container and writes it atomically as a GLB file.
func WriteMeshContainerGLB(outPath string, opts MeshContainerOptions) (MeshContainerReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshContainerReport{}, fmt.Errorf("gen mesh container: output path is required")
	}
	built, report, err := BuildMeshContainer(opts)
	if err != nil {
		return MeshContainerReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshContainerReport{}, fmt.Errorf("gen mesh container: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshContainerReport{}, err
	}
	if err := mcntWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshContainerReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mcntWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcontainer-*.tmp")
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
