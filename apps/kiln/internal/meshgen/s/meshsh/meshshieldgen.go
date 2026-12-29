package meshsh

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	msgnDefaultStyle      = "dome"
	msgnDefaultSeed       = int64(1)
	msgnDefaultActive     = true
	msgnDefaultArmorColor = "#3d4650"
	msgnDefaultCoilColor  = "#c4783e"
	msgnDefaultCoreColor  = "#24dcff"

	msgnMinCoils = 2
	msgnMaxCoils = 12
	msgnMinFins  = 3
	msgnMaxFins  = 8
)

var MeshshieldgenCommand = &clikit.Command{
	Name:    "meshshieldgen",
	Summary: "Generate procedural sci-fi energy shield generator GLBs (dome, pylon, portable, relay)",
	Define:  msgnShieldDefine,
}

type msgnOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Coils      int
	Fins       int
	Active     bool
	ArmorColor string
	CoilColor  string
	CoreColor  string
	Seed       int64
}

type msgnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Coils     int        `json:"coils"`
	Fins      int        `json:"fins"`
	Active    bool       `json:"active"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msgnShieldResult struct {
	clikit.Result
	msgnReport
}

func msgnStyleDefaults(style string) (width, depth, height float64, coils, fins int) {
	switch style {
	case "pylon":
		return 2.0, 2.0, 5.8, 4, 3
	case "portable":
		return 1.4, 1.4, 1.65, 3, 3
	case "relay":
		return 2.4, 2.4, 6.4, 5, 4
	default: // dome
		return 4.8, 4.8, 5.2, 4, 4
	}
}

func msgnShieldDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		coils      int
		fins       int
		active     bool
		armorColor string
		coilColor  string
		coreColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msgnDefaultStyle, "generator `style`: dome, pylon, portable, or relay")
	fs.Float64Var(&width, "width", 0, "overall X `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall Z `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall Y `height` in meters (0 uses style default)")
	fs.IntVar(&coils, "coils", 0, "emitter/accelerator `coils` count (0 uses style default; range 2..12)")
	fs.IntVar(&fins, "fins", 0, "radiator or projector `fins` count (0 uses style default; range 3..8)")
	fs.BoolVar(&active, "active", msgnDefaultActive, "energize emissive plasma core, emitter strips, and status beacons")
	fs.StringVar(&armorColor, "armor-color", msgnDefaultArmorColor, "gunmetal armor chassis `color` in #RRGGBB hex")
	fs.StringVar(&coilColor, "coil-color", msgnDefaultCoilColor, "copper induction coil `color` in #RRGGBB hex")
	fs.StringVar(&coreColor, "core-color", msgnDefaultCoreColor, "emissive energy field core `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", msgnDefaultSeed, "deterministic PRNG `seed` for gimbal angle and conduit variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh shieldgen takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh shieldgen needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "dome", "pylon", "portable", "relay":
		default:
			return clikit.Usagef("-style must be dome, pylon, portable, or relay, got %q", style)
		}

		if !msgnIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !msgnIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !msgnIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if coils != 0 && (coils < msgnMinCoils || coils > msgnMaxCoils) {
			return clikit.Usagef("-coils must be 0 or in [%d, %d], got %d", msgnMinCoils, msgnMaxCoils, coils)
		}
		if fins != 0 && (fins < msgnMinFins || fins > msgnMaxFins) {
			return clikit.Usagef("-fins must be 0 or in [%d, %d], got %d", msgnMinFins, msgnMaxFins, fins)
		}

		opts := msgnOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Coils:      coils,
			Fins:       fins,
			Active:     active,
			ArmorColor: armorColor,
			CoilColor:  coilColor,
			CoreColor:  coreColor,
			Seed:       seed,
		}

		rep, err := msgnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msgnShieldResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshshieldgen"},
			msgnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, coils=%d, fins=%d, active=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Coils, rep.Fins, rep.Active, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msgnSlot int

const (
	msgnSlotArmor msgnSlot = iota
	msgnSlotPlinth
	msgnSlotCoil
	msgnSlotCore
	msgnSlotCable
	msgnSlotHazard
	msgnSlotCount
)

type msgnVec3 struct {
	x, y, z float64
}

func msgnAdd3(a, b msgnVec3) msgnVec3         { return msgnVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msgnSub3(a, b msgnVec3) msgnVec3         { return msgnVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msgnMul3(a msgnVec3, s float64) msgnVec3 { return msgnVec3{a.x * s, a.y * s, a.z * s} }
func msgnDot3(a, b msgnVec3) float64          { return a.x*b.x + a.y*b.y + a.z*b.z }

func msgnCross3(a, b msgnVec3) msgnVec3 {
	return msgnVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func msgnLen3(a msgnVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func msgnNorm3(a msgnVec3) msgnVec3 {
	l := msgnLen3(a)
	if l <= 1e-12 {
		return msgnVec3{0, 1, 0}
	}
	return msgnVec3{a.x / l, a.y / l, a.z / l}
}

func msgnRotateEuler(v msgnVec3, rx, ry, rz float64) msgnVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = msgnVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = msgnVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = msgnVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

func msgnOrthoBasis(axis msgnVec3) (msgnVec3, msgnVec3, msgnVec3) {
	w := msgnNorm3(axis)
	ref := msgnVec3{0, 1, 0}
	if math.Abs(msgnDot3(w, ref)) > 0.95 {
		ref = msgnVec3{1, 0, 0}
	}
	u := msgnNorm3(msgnCross3(ref, w))
	v := msgnCross3(w, u)
	return u, v, w
}

type msgnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msgnSubmesh) addVertex(p, n msgnVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	nn := msgnNorm3(n)
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msgnSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *msgnSubmesh) addFlatQuad(p0, p1, p2, p3 msgnVec3) {
	n := msgnNorm3(msgnCross3(msgnSub3(p1, p0), msgnSub3(p2, p0)))
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func msgnAddBox(sub *msgnSubmesh, center, size msgnVec3) {
	msgnAddOrientedBox(sub, center, msgnVec3{size.x * 0.5, size.y * 0.5, size.z * 0.5}, 0, 0, 0)
}

func msgnAddOrientedBox(sub *msgnSubmesh, center, half msgnVec3, rx, ry, rz float64) {
	corners := [8]msgnVec3{
		{-half.x, -half.y, -half.z},
		{half.x, -half.y, -half.z},
		{half.x, half.y, -half.z},
		{-half.x, half.y, -half.z},
		{-half.x, -half.y, half.z},
		{half.x, -half.y, half.z},
		{half.x, half.y, half.z},
		{-half.x, half.y, half.z},
	}
	for i := range corners {
		corners[i] = msgnAdd3(center, msgnRotateEuler(corners[i], rx, ry, rz))
	}
	sub.addFlatQuad(corners[4], corners[5], corners[6], corners[7]) // +Z
	sub.addFlatQuad(corners[1], corners[0], corners[3], corners[2]) // -Z
	sub.addFlatQuad(corners[5], corners[1], corners[2], corners[6]) // +X
	sub.addFlatQuad(corners[0], corners[4], corners[7], corners[3]) // -X
	sub.addFlatQuad(corners[7], corners[6], corners[2], corners[3]) // +Y
	sub.addFlatQuad(corners[0], corners[1], corners[5], corners[4]) // -Y
}

// msgnAddPrism builds a flat-faceted N-sided vertical frustum/prism from y0 to y1.
func msgnAddPrism(sub *msgnSubmesh, cx, cz, y0, y1, r0, r1 float64, sides int, yaw float64, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	for i := 0; i < sides; i++ {
		a0 := yaw + 2.0*math.Pi*float64(i)/float64(sides)
		a1 := yaw + 2.0*math.Pi*float64(i+1)/float64(sides)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p0 := msgnVec3{cx + r0*c0, y0, cz + r0*s0}
		p1 := msgnVec3{cx + r0*c1, y0, cz + r0*s1}
		p2 := msgnVec3{cx + r1*c1, y1, cz + r1*s1}
		p3 := msgnVec3{cx + r1*c0, y1, cz + r1*s0}
		// Outward CCW around +Y: p0 -> p3 -> p2 -> p1.
		sub.addFlatQuad(p0, p3, p2, p1)
	}
	if cap0 && r0 > 1e-6 {
		n0 := msgnVec3{0, -1, 0}
		cIdx := sub.addVertex(msgnVec3{cx, y0, cz}, n0, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= sides; i++ {
			ang := yaw + 2.0*math.Pi*float64(i)/float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(msgnVec3{cx + r0*ca, y0, cz + r0*sa}, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			sub.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := msgnVec3{0, 1, 0}
		cIdx := sub.addVertex(msgnVec3{cx, y1, cz}, n1, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= sides; i++ {
			ang := yaw + 2.0*math.Pi*float64(i)/float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(msgnVec3{cx + r1*ca, y1, cz + r1*sa}, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			sub.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

func msgnAddCylinder(sub *msgnSubmesh, p0, p1 msgnVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := msgnSub3(p1, p0)
	length := msgnLen3(axis)
	if length <= 1e-9 {
		return
	}
	u, v, w := msgnOrthoBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := msgnAdd3(msgnMul3(u, ca), msgnMul3(v, sa))
		n := msgnNorm3(msgnAdd3(radial, msgnMul3(w, slope)))
		q0 := msgnAdd3(p0, msgnMul3(radial, r0))
		q1 := msgnAdd3(p1, msgnMul3(radial, r1))
		sub.addVertex(q0, n, t, 0)
		sub.addVertex(q1, n, t, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		sub.addTri(a, c, d)
		sub.addTri(a, d, b)
	}

	if cap0 && r0 > 1e-6 {
		n0 := msgnMul3(w, -1)
		cIdx := sub.addVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := msgnAdd3(msgnMul3(u, ca), msgnMul3(v, sa))
			sub.addVertex(msgnAdd3(p0, msgnMul3(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := w
		cIdx := sub.addVertex(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := msgnAdd3(msgnMul3(u, ca), msgnMul3(v, sa))
			sub.addVertex(msgnAdd3(p1, msgnMul3(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func msgnAddSphere(sub *msgnSubmesh, center msgnVec3, radius float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	baseIdx := uint32(len(sub.positions))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := math.Pi * v
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := 2.0 * math.Pi * u
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			n := msgnVec3{nx, ny, nz}
			p := msgnAdd3(center, msgnMul3(n, radius))
			sub.addVertex(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			if j > 0 {
				sub.addTri(a, b, c)
			}
			if j < rings-1 {
				sub.addTri(b, d, c)
			}
		}
	}
}

// msgnAddTorus builds a smooth torus centered at center, oriented by Euler angles (rx, ry, rz).
// In local space, the torus ring lies in the XZ plane with normal along +Y.
func msgnAddTorus(sub *msgnSubmesh, center msgnVec3, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			localP := msgnVec3{r * ct, minorR * sp, r * st}
			localN := msgnVec3{cp * ct, sp, cp * st}
			p := msgnAdd3(center, msgnRotateEuler(localP, rx, ry, rz))
			n := msgnRotateEuler(localN, rx, ry, rz)
			sub.addVertex(p, n, u, v)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride
			d := c + 1
			sub.addTri(a, b, c)
			sub.addTri(b, d, c)
		}
	}
}

// msgnAddTube sweeps a smooth circular tube along a polyline using parallel transport frames.
func msgnAddTube(sub *msgnSubmesh, pts []msgnVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	if segs < 5 {
		segs = 5
	}
	tangents := make([]msgnVec3, len(pts))
	for i := range pts {
		switch {
		case i == 0:
			tangents[i] = msgnNorm3(msgnSub3(pts[1], pts[0]))
		case i == len(pts)-1:
			tangents[i] = msgnNorm3(msgnSub3(pts[i], pts[i-1]))
		default:
			t := msgnSub3(pts[i+1], pts[i-1])
			if msgnLen3(t) <= 1e-9 {
				t = msgnSub3(pts[i], pts[i-1])
			}
			tangents[i] = msgnNorm3(t)
		}
	}

	u, v, _ := msgnOrthoBasis(tangents[0])
	baseIdx := uint32(len(sub.positions))
	for i, p := range pts {
		if i > 0 {
			// Parallel-transport frame along tangent change.
			tPrev, tCurr := tangents[i-1], tangents[i]
			rotAxis := msgnCross3(tPrev, tCurr)
			sinA := msgnLen3(rotAxis)
			if sinA > 1e-6 {
				u = msgnNorm3(msgnSub3(u, msgnMul3(tCurr, msgnDot3(u, tCurr))))
				v = msgnCross3(tCurr, u)
			}
		}
		vCoord := float64(i) / float64(len(pts)-1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := 2.0 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := msgnAdd3(msgnMul3(u, ca), msgnMul3(v, sa))
			pos := msgnAdd3(p, msgnMul3(n, radius))
			sub.addVertex(pos, n, uCoord, vCoord)
		}
	}
	stride := uint32(segs + 1)
	for i := 0; i < len(pts)-1; i++ {
		for j := 0; j < segs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride
			d := c + 1
			sub.addTri(a, d, c)
			sub.addTri(a, b, d)
		}
	}
}

// msgnAddDish builds a thick parabolic emitter dish oriented along local +Y, rotated by (rx, ry, rz).
func msgnAddDish(sub *msgnSubmesh, center msgnVec3, radius, depth, thickness float64, segs, rings int, rx, ry, rz float64) {
	if segs < 8 {
		segs = 8
	}
	if rings < 3 {
		rings = 3
	}
	// Front concave surface + back convex surface + rim band.
	addSurface := func(yOffset float64, flip bool) {
		baseIdx := uint32(len(sub.positions))
		for r := 0; r <= rings; r++ {
			t := float64(r) / float64(rings)
			rad := radius * t
			y := depth*t*t + yOffset
			slope := 2.0 * depth * t / math.Max(radius, 1e-6)
			for s := 0; s <= segs; s++ {
				u := float64(s) / float64(segs)
				ang := 2.0 * math.Pi * u
				ca, sa := math.Cos(ang), math.Sin(ang)
				lp := msgnVec3{rad * ca, y, rad * sa}
				ln := msgnNorm3(msgnVec3{-slope * ca, 1.0, -slope * sa})
				if flip {
					ln = msgnMul3(ln, -1)
				}
				p := msgnAdd3(center, msgnRotateEuler(lp, rx, ry, rz))
				n := msgnRotateEuler(ln, rx, ry, rz)
				sub.addVertex(p, n, u, t)
			}
		}
		stride := uint32(segs + 1)
		for r := 0; r < rings; r++ {
			for s := 0; s < segs; s++ {
				a := baseIdx + uint32(r)*stride + uint32(s)
				b := a + 1
				c := a + stride
				d := c + 1
				if flip {
					sub.addTri(a, c, b)
					sub.addTri(b, c, d)
				} else {
					sub.addTri(a, b, c)
					sub.addTri(b, d, c)
				}
			}
		}
	}
	addSurface(0, false)
	addSurface(-thickness, true)

	// Outer rim connecting front and back edges.
	rimStart := uint32(len(sub.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		ln := msgnVec3{ca, 0, sa}
		pTop := msgnAdd3(center, msgnRotateEuler(msgnVec3{radius * ca, depth, radius * sa}, rx, ry, rz))
		pBot := msgnAdd3(center, msgnRotateEuler(msgnVec3{radius * ca, depth - thickness, radius * sa}, rx, ry, rz))
		n := msgnRotateEuler(ln, rx, ry, rz)
		sub.addVertex(pBot, n, u, 0)
		sub.addVertex(pTop, n, u, 1)
	}
	for s := 0; s < segs; s++ {
		a := rimStart + uint32(2*s)
		b := a + 1
		c := a + 2
		d := a + 3
		sub.addTri(a, d, c)
		sub.addTri(a, b, d)
	}
}

// msgnBuildDome builds a heavy planetary/base energy shield projector dome:
// hexagonal concrete plinth, armored generator pedestal, cooling radiator fins,
// central plasma core sphere, rotating dual-ring gyroscopic emitter coils, and power conduits.
func msgnBuildDome(slots *[msgnSlotCount]*msgnSubmesh, coils, fins int, rng *msgnRNG) {
	armor := slots[msgnSlotArmor]
	plinth := slots[msgnSlotPlinth]
	coil := slots[msgnSlotCoil]
	core := slots[msgnSlotCore]
	cable := slots[msgnSlotCable]
	hazard := slots[msgnSlotHazard]

	// 1. Stepped hexagonal concrete plinth.
	msgnAddPrism(plinth, 0, 0, 0.0, 0.36, 2.38, 2.28, 6, 0, true, true)
	msgnAddPrism(plinth, 0, 0, 0.36, 0.68, 2.12, 1.98, 6, 0, false, true)

	// 6 heavy armored corner anchor buttresses + hazard bumper strips.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		dist := 2.02
		msgnAddOrientedBox(armor, msgnVec3{dist * ca, 0.42, dist * sa}, msgnVec3{0.22, 0.36, 0.24}, 0, -ang, 0.18)
		msgnAddOrientedBox(hazard, msgnVec3{(dist + 0.16) * ca, 0.22, (dist + 0.16) * sa}, msgnVec3{0.05, 0.12, 0.18}, 0, -ang, 0)
	}

	// 2. Central armored generator pedestal & deck collar.
	msgnAddPrism(armor, 0, 0, 0.68, 1.48, 1.48, 1.24, 6, math.Pi/6.0, false, true)
	msgnAddCylinder(armor, msgnVec3{0, 1.48, 0}, msgnVec3{0, 1.78, 0}, 1.26, 1.12, 24, false, true)
	msgnAddTorus(coil, msgnVec3{0, 1.68, 0}, 1.18, 0.08, 28, 10, 0, 0, 0)
	msgnAddTorus(core, msgnVec3{0, 1.80, 0}, 0.94, 0.055, 28, 8, 0, 0, 0)

	// 3. Radial cooling radiator fins (default 4) with copper heatsink louvers.
	for i := 0; i < fins; i++ {
		ang := float64(i)*2.0*math.Pi/float64(fins) + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Outer armored fin housing.
		msgnAddOrientedBox(armor, msgnVec3{1.42 * ca, 1.56, 1.42 * sa}, msgnVec3{0.46, 0.86, 0.14}, 0, -ang, -0.22)
		// Upper fin cowling cap.
		msgnAddOrientedBox(armor, msgnVec3{1.28 * ca, 2.38, 1.28 * sa}, msgnVec3{0.34, 0.11, 0.18}, 0, -ang, -0.35)
		// Stacked copper radiator vanes inside each fin.
		for v := 0; v < 5; v++ {
			vy := 0.96 + float64(v)*0.24
			vr := 1.48 - float64(v)*0.04
			msgnAddOrientedBox(coil, msgnVec3{vr * ca, vy, vr * sa}, msgnVec3{0.34, 0.045, 0.19}, 0, -ang, 0)
		}
		// Status vent glow strip on outer edge.
		msgnAddOrientedBox(core, msgnVec3{1.78 * ca, 1.56, 1.78 * sa}, msgnVec3{0.035, 0.52, 0.055}, 0, -ang, -0.22)
	}

	// 4. Lower and upper magnetic containment collars + 4 containment struts.
	coreY := 3.18
	msgnAddCylinder(armor, msgnVec3{0, 1.78, 0}, msgnVec3{0, 2.26, 0}, 0.72, 0.56, 20, false, true)
	msgnAddTorus(coil, msgnVec3{0, 2.26, 0}, 0.62, 0.07, 24, 10, 0, 0, 0)

	// Central glowing plasma core sphere.
	msgnAddSphere(core, msgnVec3{0, coreY, 0}, 0.68, 24, 16)
	// Equatorial energy belt around core.
	msgnAddTorus(core, msgnVec3{0, coreY, 0}, 0.78, 0.04, 24, 8, 0.25, 0, 0)

	// 5. Rotating dual-ring gyroscopic emitter coils.
	outerTiltX := 0.34 + (rng.float64()-0.5)*0.22
	outerTiltZ := -0.28 + (rng.float64()-0.5)*0.22
	outerYaw := rng.float64() * math.Pi * 2.0
	innerTiltX := -0.52 + (rng.float64()-0.5)*0.24
	innerTiltZ := 0.44 + (rng.float64()-0.5)*0.24
	innerYaw := outerYaw + math.Pi*0.42

	// Outer heavy armored gimbal ring + copper induction winding.
	msgnAddTorus(armor, msgnVec3{0, coreY, 0}, 1.46, 0.11, 36, 12, outerTiltX, outerYaw, outerTiltZ)
	msgnAddTorus(coil, msgnVec3{0, coreY, 0}, 1.35, 0.055, 36, 10, outerTiltX, outerYaw, outerTiltZ)

	// Inner counter-tilted copper emitter ring + emissive inner trace.
	msgnAddTorus(coil, msgnVec3{0, coreY, 0}, 1.06, 0.075, 32, 10, innerTiltX, innerYaw, innerTiltZ)
	msgnAddTorus(core, msgnVec3{0, coreY, 0}, 0.96, 0.035, 32, 8, innerTiltX, innerYaw, innerTiltZ)

	// Emitter nodes mounted around the outer gimbal ring.
	nodeCount := coils * 2
	if nodeCount < 4 {
		nodeCount = 4
	}
	for i := 0; i < nodeCount; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(nodeCount)
		localP := msgnVec3{1.46 * math.Cos(ang), 0, 1.46 * math.Sin(ang)}
		worldP := msgnAdd3(msgnVec3{0, coreY, 0}, msgnRotateEuler(localP, outerTiltX, outerYaw, outerTiltZ))
		msgnAddOrientedBox(armor, worldP, msgnVec3{0.14, 0.14, 0.14}, outerTiltX, outerYaw, outerTiltZ)
		innerP := msgnVec3{1.28 * math.Cos(ang), 0, 1.28 * math.Sin(ang)}
		worldIn := msgnAdd3(msgnVec3{0, coreY, 0}, msgnRotateEuler(innerP, outerTiltX, outerYaw, outerTiltZ))
		msgnAddSphere(core, worldIn, 0.07, 10, 8)
	}

	// 6. Heavy vertical gimbal support pylons (2 opposing A-frame arms) & upper projector crown.
	for _, side := range []float64{-1, 1} {
		// Lower arm from pedestal to gimbal trunnion.
		pBase := msgnVec3{side * 1.15, 1.56, 0}
		pMid := msgnVec3{side * 1.76, 2.38, 0}
		pTop := msgnVec3{side * 1.72, coreY, 0}
		msgnAddCylinder(armor, pBase, pMid, 0.16, 0.14, 10, true, true)
		msgnAddCylinder(armor, pMid, pTop, 0.14, 0.12, 10, true, true)
		// Trunnion hub connecting arm to outer gimbal zone.
		msgnAddCylinder(coil, msgnVec3{side * 1.76, coreY, 0}, msgnVec3{side * 1.42, coreY, 0}, 0.13, 0.10, 12, true, true)
		// Upper arch arm curving over the core to the projector crown.
		pCrown := msgnVec3{side * 0.62, 4.52, 0}
		msgnAddCylinder(armor, pTop, pCrown, 0.11, 0.09, 10, true, true)
	}

	// Upper projector crown assembly & focal spire.
	msgnAddPrism(armor, 0, 0, 4.38, 4.68, 0.72, 0.52, 6, 0, true, true)
	msgnAddTorus(coil, msgnVec3{0, 4.52, 0}, 0.68, 0.06, 24, 10, 0, 0, 0)
	msgnAddCylinder(armor, msgnVec3{0, 4.68, 0}, msgnVec3{0, 5.04, 0}, 0.18, 0.06, 12, false, true)
	msgnAddSphere(core, msgnVec3{0, 5.08, 0}, 0.12, 14, 10)

	// 7. Heavy power conduit cables looping from plinth junction boxes into the pedestal.
	cableCount := 6
	for i := 0; i < cableCount; i++ {
		ang := float64(i)*2.0*math.Pi/float64(cableCount) + 0.16*(rng.float64()-0.5)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Junction box on plinth edge.
		msgnAddOrientedBox(armor, msgnVec3{1.92 * ca, 0.78, 1.92 * sa}, msgnVec3{0.14, 0.12, 0.14}, 0, -ang, 0)
		// Sweeping conduit tube.
		pts := []msgnVec3{
			{1.86 * ca, 0.84, 1.86 * sa},
			{1.72 * ca, 1.08, 1.72 * sa},
			{1.54 * ca, 1.02, 1.54 * sa},
			{1.34 * ca, 1.18, 1.34 * sa},
			{1.16 * ca, 1.46, 1.16 * sa},
		}
		msgnAddTube(cable, pts, 0.055, 8)
		// Copper clamp collar mid-cable.
		msgnAddCylinder(coil, pts[2], msgnAdd3(pts[2], msgnVec3{0, 0.08, 0}), 0.075, 0.075, 8, true, true)
	}
}

// msgnBuildPylon builds a perimeter outpost hexagonal shield barrier pylon:
// armored hexagonal base housing, tall tri-fin projector spire, vertical energy emitter strips,
// accelerator coils, and warning beacon.
func msgnBuildPylon(slots *[msgnSlotCount]*msgnSubmesh, coils, fins int, rng *msgnRNG) {
	armor := slots[msgnSlotArmor]
	plinth := slots[msgnSlotPlinth]
	coil := slots[msgnSlotCoil]
	core := slots[msgnSlotCore]
	cable := slots[msgnSlotCable]
	hazard := slots[msgnSlotHazard]

	// 1. Hexagonal concrete pad + heavy armored base housing.
	msgnAddPrism(plinth, 0, 0, 0.0, 0.28, 1.02, 0.96, 6, 0, true, true)
	msgnAddPrism(armor, 0, 0, 0.28, 1.12, 0.88, 0.68, 6, 0, false, true)
	// Base collar & hazard safety strips.
	msgnAddPrism(armor, 0, 0, 1.12, 1.36, 0.72, 0.56, 6, math.Pi/6.0, false, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		msgnAddOrientedBox(hazard, msgnVec3{0.82 * ca, 0.44, 0.82 * sa}, msgnVec3{0.05, 0.14, 0.22}, 0, -ang, 0.18)
	}

	// Front armored control terminal box on base.
	msgnAddBox(armor, msgnVec3{0, 0.76, 0.80}, msgnVec3{0.42, 0.46, 0.24})
	msgnAddBox(core, msgnVec3{0, 0.84, 0.93}, msgnVec3{0.26, 0.16, 0.03})

	// 2. Central tapered hexagonal spire column.
	msgnAddPrism(armor, 0, 0, 1.36, 4.78, 0.42, 0.22, 6, 0, false, true)
	// Inner glowing plasma spine visible between fins.
	msgnAddCylinder(core, msgnVec3{0, 1.48, 0}, msgnVec3{0, 4.86, 0}, 0.24, 0.16, 16, false, true)

	// 3. Tall projector fins (default 3) with vertical energy emitter strips & copper ribs.
	yawOffset := rng.float64() * 0.25
	for i := 0; i < fins; i++ {
		ang := yawOffset + float64(i)*2.0*math.Pi/float64(fins)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Main lower fin blade.
		msgnAddOrientedBox(armor, msgnVec3{0.56 * ca, 2.38, 0.56 * sa}, msgnVec3{0.34, 1.12, 0.11}, 0, -ang, 0.06)
		// Upper tapered fin blade.
		msgnAddOrientedBox(armor, msgnVec3{0.46 * ca, 4.02, 0.46 * sa}, msgnVec3{0.26, 0.88, 0.09}, 0, -ang, 0.09)
		// Vertical glowing energy emitter strip running along the outer leading edge.
		msgnAddOrientedBox(core, msgnVec3{0.76 * ca, 2.42, 0.76 * sa}, msgnVec3{0.045, 0.98, 0.055}, 0, -ang, 0.06)
		msgnAddOrientedBox(core, msgnVec3{0.62 * ca, 4.04, 0.62 * sa}, msgnVec3{0.04, 0.76, 0.05}, 0, -ang, 0.09)
		// Copper inductive clamp brackets along each fin.
		for k := 0; k < 3; k++ {
			ky := 1.78 + float64(k)*0.96
			kr := 0.54 - float64(k)*0.05
			msgnAddOrientedBox(coil, msgnVec3{kr * ca, ky, kr * sa}, msgnVec3{0.28, 0.07, 0.16}, 0, -ang, 0)
		}
		// Power conduit looping from base housing into the fin root.
		pts := []msgnVec3{
			{0.74 * ca, 0.96, 0.74 * sa},
			{0.82 * ca, 1.24, 0.82 * sa},
			{0.72 * ca, 1.52, 0.72 * sa},
			{0.58 * ca, 1.66, 0.58 * sa},
		}
		msgnAddTube(cable, pts, 0.04, 8)
	}

	// 4. Horizontal copper accelerator coil rings around the upper spire.
	for i := 0; i < coils; i++ {
		t := float64(i) / float64(max(coils-1, 1))
		y := 2.25 + t*2.25
		r := 0.52 - t*0.14
		msgnAddTorus(coil, msgnVec3{0, y, 0}, r, 0.045, 24, 8, 0, 0, 0)
	}

	// 5. Flared projector crown & top dipole prongs.
	msgnAddPrism(armor, 0, 0, 4.78, 5.14, 0.34, 0.54, 6, 0, true, true)
	msgnAddTorus(coil, msgnVec3{0, 5.06, 0}, 0.56, 0.05, 24, 10, 0, 0, 0)
	msgnAddSphere(core, msgnVec3{0, 5.36, 0}, 0.24, 18, 12)
	for i := 0; i < fins; i++ {
		ang := yawOffset + float64(i)*2.0*math.Pi/float64(fins)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := msgnVec3{0.44 * ca, 5.12, 0.44 * sa}
		p1 := msgnVec3{0.22 * ca, 5.76, 0.22 * sa}
		msgnAddCylinder(armor, p0, p1, 0.055, 0.025, 8, true, true)
		msgnAddSphere(core, p1, 0.045, 8, 6)
	}

	// 6. Side-mounted industrial warning beacon on base shoulder.
	beaconAng := yawOffset + math.Pi/3.0
	bc, bs := math.Cos(beaconAng), math.Sin(beaconAng)
	bBase := msgnVec3{0.68 * bc, 1.18, 0.68 * bs}
	bTop := msgnVec3{0.76 * bc, 1.62, 0.76 * bs}
	msgnAddCylinder(armor, bBase, bTop, 0.045, 0.035, 8, true, true)
	msgnAddCylinder(hazard, bTop, msgnAdd3(bTop, msgnVec3{0, 0.14, 0}), 0.065, 0.055, 12, true, true)
}

// msgnBuildPortable builds a tactical squad deployable tripod shield emitter:
// folding stabilizer legs, compact fusion battery pack, elevation yoke, and dish-array field projector head.
func msgnBuildPortable(slots *[msgnSlotCount]*msgnSubmesh, coils, fins int, rng *msgnRNG) {
	armor := slots[msgnSlotArmor]
	plinth := slots[msgnSlotPlinth]
	coil := slots[msgnSlotCoil]
	core := slots[msgnSlotCore]
	cable := slots[msgnSlotCable]
	hazard := slots[msgnSlotHazard]

	hubY := 0.76
	legCount := 3
	if fins > 3 && fins <= 4 {
		legCount = fins
	}
	yawOffset := rng.float64() * 0.35

	// 1. Central tripod hub & underslung compact fusion battery pack.
	msgnAddPrism(armor, 0, 0, hubY-0.10, hubY+0.12, 0.22, 0.20, 6, 0, true, true)

	// Compact fusion battery pack suspended below hub.
	msgnAddCylinder(armor, msgnVec3{0, 0.34, 0}, msgnVec3{0, 0.66, 0}, 0.17, 0.17, 16, true, true)
	msgnAddTorus(coil, msgnVec3{0, 0.42, 0}, 0.18, 0.025, 20, 8, 0, 0, 0)
	msgnAddTorus(coil, msgnVec3{0, 0.58, 0}, 0.18, 0.025, 20, 8, 0, 0, 0)
	// Emissive battery charge core strip.
	msgnAddCylinder(core, msgnVec3{0, 0.45, 0}, msgnVec3{0, 0.55, 0}, 0.175, 0.175, 16, false, false)
	// Bottom protective skid plate + hazard latches.
	msgnAddPrism(plinth, 0, 0, 0.30, 0.34, 0.19, 0.18, 6, 0, true, true)
	msgnAddBox(hazard, msgnVec3{0.18, 0.50, 0}, msgnVec3{0.03, 0.08, 0.08})
	msgnAddBox(hazard, msgnVec3{-0.18, 0.50, 0}, msgnVec3{0.03, 0.08, 0.08})

	// 2. Folding stabilizer tripod legs with knee knuckles, footpads, and damper braces.
	for i := 0; i < legCount; i++ {
		ang := yawOffset + float64(i)*2.0*math.Pi/float64(legCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		hip := msgnVec3{0.20 * ca, hubY, 0.20 * sa}
		knee := msgnVec3{0.46 * ca, 0.48, 0.46 * sa}
		foot := msgnVec3{0.64 * ca, 0.05, 0.64 * sa}

		// Hip hinge block.
		msgnAddOrientedBox(armor, hip, msgnVec3{0.06, 0.06, 0.05}, 0, -ang, 0)
		// Upper armored leg strut.
		msgnAddCylinder(armor, hip, knee, 0.045, 0.038, 8, true, true)
		// Knee knuckle cylinder.
		msgnAddSphere(coil, knee, 0.05, 10, 8)
		// Lower telescoping leg strut.
		msgnAddCylinder(armor, knee, foot, 0.034, 0.028, 8, true, true)
		// Cross-brace damper from battery pack collar to knee.
		msgnAddCylinder(coil, msgnVec3{0.16 * ca, 0.38, 0.16 * sa}, knee, 0.018, 0.018, 8, true, true)
		// Grounded rubberized stabilizer footpad.
		msgnAddPrism(cable, foot.x, foot.z, 0.0, 0.06, 0.11, 0.08, 6, ang, true, true)
		msgnAddOrientedBox(hazard, msgnVec3{foot.x + 0.06*ca, 0.04, foot.z + 0.06*sa}, msgnVec3{0.025, 0.025, 0.05}, 0, -ang, 0)
	}

	// 3. Telescoping elevation mast & gimbal yoke.
	msgnAddCylinder(armor, msgnVec3{0, hubY + 0.12, 0}, msgnVec3{0, 1.08, 0}, 0.085, 0.075, 14, false, true)
	msgnAddTorus(coil, msgnVec3{0, 0.96, 0}, 0.095, 0.022, 18, 8, 0, 0, 0)

	// U-shaped gimbal yoke arms.
	yokeY := 1.10
	msgnAddBox(armor, msgnVec3{0, yokeY, 0}, msgnVec3{0.44, 0.07, 0.10})
	msgnAddBox(armor, msgnVec3{-0.20, yokeY + 0.15, 0}, msgnVec3{0.06, 0.28, 0.09})
	msgnAddBox(armor, msgnVec3{0.20, yokeY + 0.15, 0}, msgnVec3{0.06, 0.28, 0.09})
	msgnAddCylinder(coil, msgnVec3{-0.24, yokeY + 0.25, 0}, msgnVec3{0.24, yokeY + 0.25, 0}, 0.035, 0.035, 10, true, true)

	// 4. Dish-array field projector head (tilted slightly upward along +Z).
	headCenter := msgnVec3{0, yokeY + 0.27, 0.06}
	pitch := 1.24 + (rng.float64()-0.5)*0.16 // tilted forward & slightly upward
	// Rear emitter housing behind dish.
	backDir := msgnRotateEuler(msgnVec3{0, -1, 0}, pitch, 0, 0)
	fwdDir := msgnRotateEuler(msgnVec3{0, 1, 0}, pitch, 0, 0)
	msgnAddCylinder(armor, msgnAdd3(headCenter, msgnMul3(backDir, 0.24)), headCenter, 0.14, 0.18, 14, true, true)
	// Parabolic armored dish.
	msgnAddDish(armor, headCenter, 0.44, 0.15, 0.035, 24, 6, pitch, 0, 0)

	// Concentric copper induction coil rings inside dish face.
	for i := 0; i < coils; i++ {
		t := float64(i+1) / float64(coils+1)
		rad := 0.40 * t
		yOff := 0.15*t*t + 0.015
		ringCenter := msgnAdd3(headCenter, msgnMul3(fwdDir, yOff))
		msgnAddTorus(coil, ringCenter, rad, 0.016, 24, 8, pitch, 0, 0)
	}

	// Emissive inner field ring & central focal emitter tip held by 3 tripod feed arms.
	tipPos := msgnAdd3(headCenter, msgnMul3(fwdDir, 0.34))
	msgnAddSphere(core, tipPos, 0.075, 14, 10)
	msgnAddTorus(core, msgnAdd3(headCenter, msgnMul3(fwdDir, 0.16)), 0.39, 0.018, 24, 8, pitch, 0, 0)

	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		rimLocal := msgnVec3{0.38 * math.Cos(ang), 0.14, 0.38 * math.Sin(ang)}
		rimWorld := msgnAdd3(headCenter, msgnRotateEuler(rimLocal, pitch, 0, 0))
		msgnAddCylinder(armor, rimWorld, tipPos, 0.018, 0.012, 6, true, true)
	}

	// Braided power cable from fusion battery pack to projector head rear housing.
	cableEnd := msgnAdd3(headCenter, msgnMul3(backDir, 0.22))
	pts := []msgnVec3{
		{0.14, 0.62, -0.10},
		{0.22, 0.82, -0.18},
		{0.18, 1.08, -0.22},
		cableEnd,
	}
	msgnAddTube(cable, pts, 0.022, 8)
}

// msgnBuildRelay builds a field relay repeater tower:
// octagonal capacitor base, vertical phase-array lattice mast, glowing relay core,
// dual dish transceivers, and aviation beacon crown.
func msgnBuildRelay(slots *[msgnSlotCount]*msgnSubmesh, coils, fins int, rng *msgnRNG) {
	armor := slots[msgnSlotArmor]
	plinth := slots[msgnSlotPlinth]
	coil := slots[msgnSlotCoil]
	core := slots[msgnSlotCore]
	cable := slots[msgnSlotCable]
	hazard := slots[msgnSlotHazard]

	// 1. Octagonal concrete pad + armored transformer housing.
	msgnAddPrism(plinth, 0, 0, 0.0, 0.30, 1.18, 1.10, 8, 0, true, true)
	msgnAddPrism(armor, 0, 0, 0.30, 1.18, 0.96, 0.78, 8, 0, false, true)

	// Radial high-voltage capacitor banks around the base.
	for i := 0; i < fins; i++ {
		ang := float64(i)*2.0*math.Pi/float64(fins) + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		cx, cz := 0.88*ca, 0.88*sa
		msgnAddCylinder(armor, msgnVec3{cx, 0.30, cz}, msgnVec3{cx, 1.12, cz}, 0.17, 0.16, 12, false, true)
		msgnAddTorus(coil, msgnVec3{cx, 0.56, cz}, 0.18, 0.03, 16, 8, 0, 0, 0)
		msgnAddTorus(coil, msgnVec3{cx, 0.88, cz}, 0.18, 0.03, 16, 8, 0, 0, 0)
		msgnAddSphere(core, msgnVec3{cx, 1.16, cz}, 0.08, 10, 8)
		// Cable into central core.
		msgnAddTube(cable, []msgnVec3{
			{cx, 1.06, cz},
			{0.68 * ca, 1.24, 0.68 * sa},
			{0.46 * ca, 1.22, 0.46 * sa},
		}, 0.035, 8)
	}

	// 2. Vertical phase-array lattice mast (4 corner columns + diagonal braces).
	mastCols := 4
	baseR := 0.46
	topR := 0.24
	mastY0 := 1.18
	mastY1 := 5.45
	tiers := 5
	for i := 0; i < mastCols; i++ {
		ang := float64(i)*2.0*math.Pi/float64(mastCols) + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := msgnVec3{baseR * ca, mastY0, baseR * sa}
		p1 := msgnVec3{topR * ca, mastY1, topR * sa}
		msgnAddCylinder(armor, p0, p1, 0.065, 0.045, 8, true, true)
	}
	for t := 0; t < tiers; t++ {
		f0 := float64(t) / float64(tiers)
		f1 := float64(t+1) / float64(tiers)
		y0 := mastY0 + f0*(mastY1-mastY0)
		y1 := mastY0 + f1*(mastY1-mastY0)
		r0 := baseR + f0*(topR-baseR)
		r1 := baseR + f1*(topR-baseR)
		for i := 0; i < mastCols; i++ {
			a0 := float64(i)*2.0*math.Pi/float64(mastCols) + math.Pi/4.0
			a1 := float64(i+1)*2.0*math.Pi/float64(mastCols) + math.Pi/4.0
			q0 := msgnVec3{r0 * math.Cos(a0), y0, r0 * math.Sin(a0)}
			q1 := msgnVec3{r1 * math.Cos(a1), y1, r1 * math.Sin(a1)}
			q2 := msgnVec3{r1 * math.Cos(a0), y1, r1 * math.Sin(a0)}
			msgnAddCylinder(armor, q0, q1, 0.025, 0.025, 6, true, true)
			msgnAddCylinder(armor, q2, q1, 0.03, 0.03, 6, true, true)
		}
	}

	// 3. Central glowing plasma relay core column + copper phase-sync rings.
	msgnAddCylinder(core, msgnVec3{0, 1.38, 0}, msgnVec3{0, 5.38, 0}, 0.14, 0.10, 16, true, true)
	for i := 0; i < coils; i++ {
		f := float64(i) / float64(max(coils-1, 1))
		y := 1.75 + f*3.25
		r := 0.44 - f*0.16
		msgnAddTorus(coil, msgnVec3{0, y, 0}, r, 0.04, 24, 8, 0, 0, 0)
	}

	// 4. Opposed dual dish transceivers mounted on upper side booms.
	dishYaw := (rng.float64() - 0.5) * 0.4
	for _, side := range []float64{-1, 1} {
		ang := dishYaw
		if side < 0 {
			ang += math.Pi
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		boomY := 4.35
		boomStart := msgnVec3{0.24 * ca, boomY, 0.24 * sa}
		boomEnd := msgnVec3{0.72 * ca, boomY, 0.72 * sa}
		msgnAddCylinder(armor, boomStart, boomEnd, 0.06, 0.055, 8, true, true)
		// Dish facing outward along (ca, 0, sa).
		dishCenter := msgnVec3{0.76 * ca, boomY, 0.76 * sa}
		msgnAddDish(armor, dishCenter, 0.48, 0.16, 0.035, 20, 5, 0, -ang, -math.Pi/2.0)
		msgnAddTorus(coil, msgnVec3{0.84 * ca, boomY, 0.84 * sa}, 0.34, 0.022, 20, 8, 0, -ang, -math.Pi/2.0)
		msgnAddSphere(core, msgnVec3{0.98 * ca, boomY, 0.98 * sa}, 0.07, 10, 8)
	}

	// 5. Crown emitter cap, tri-prong spire, and aviation hazard beacon.
	msgnAddPrism(armor, 0, 0, mastY1, mastY1+0.26, 0.36, 0.26, 8, 0, true, true)
	msgnAddCylinder(armor, msgnVec3{0, mastY1 + 0.26, 0}, msgnVec3{0, 6.26, 0}, 0.06, 0.025, 10, false, true)
	msgnAddSphere(hazard, msgnVec3{0, 6.32, 0}, 0.09, 12, 8)
}

func msgnBuild(opts msgnOptions) (*scenemodel.Built, msgnReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msgnDefaultStyle
	}
	defW, defD, defH, defCoils, defFins := msgnStyleDefaults(style)
	if opts.Width <= 0 {
		opts.Width = defW
	}
	if opts.Depth <= 0 {
		opts.Depth = defD
	}
	if opts.Height <= 0 {
		opts.Height = defH
	}
	if opts.Coils <= 0 {
		opts.Coils = defCoils
	}
	if opts.Fins <= 0 {
		opts.Fins = defFins
	}
	if strings.TrimSpace(opts.ArmorColor) == "" {
		opts.ArmorColor = msgnDefaultArmorColor
	}
	if strings.TrimSpace(opts.CoilColor) == "" {
		opts.CoilColor = msgnDefaultCoilColor
	}
	if strings.TrimSpace(opts.CoreColor) == "" {
		opts.CoreColor = msgnDefaultCoreColor
	}

	armorLin, err := msgnParseHexLinear(opts.ArmorColor)
	if err != nil {
		return nil, msgnReport{}, diag.Usagef("-armor-color: %v", err)
	}
	coilLin, err := msgnParseHexLinear(opts.CoilColor)
	if err != nil {
		return nil, msgnReport{}, diag.Usagef("-coil-color: %v", err)
	}
	coreLin, err := msgnParseHexLinear(opts.CoreColor)
	if err != nil {
		return nil, msgnReport{}, diag.Usagef("-core-color: %v", err)
	}

	var slots [msgnSlotCount]*msgnSubmesh
	for i := range slots {
		slots[i] = &msgnSubmesh{}
	}

	rng := msgnNewRNG(opts.Seed)
	switch style {
	case "dome":
		msgnBuildDome(&slots, opts.Coils, opts.Fins, rng)
	case "pylon":
		msgnBuildPylon(&slots, opts.Coils, opts.Fins, rng)
	case "portable":
		msgnBuildPortable(&slots, opts.Coils, opts.Fins, rng)
	case "relay":
		msgnBuildRelay(&slots, opts.Coils, opts.Fins, rng)
	default:
		return nil, msgnReport{}, fmt.Errorf("gen mesh shieldgen: unsupported style %q", style)
	}

	// Measure raw bounds and rescale cleanly to requested (Width, Depth, Height), grounded at y = 0.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range slots {
		for _, v := range sub.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if rawD > 1e-6 {
		sz = opts.Depth / rawD
	}
	centerX := 0.5 * (rawMin[0] + rawMax[0])
	centerZ := 0.5 * (rawMin[2] + rawMax[2])
	minY := rawMin[1]
	if math.IsInf(minY, 1) {
		minY = 0
	}

	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sub := range slots {
		for i, v := range sub.positions {
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - centerX) * sx),
				Y: float32((float64(v.Y) - minY) * sy),
				Z: float32((float64(v.Z) - centerZ) * sz),
			}
			n := sub.normals[i]
			nn := msgnNorm3(msgnVec3{
				x: float64(n.X) * invSX,
				y: float64(n.Y) * invSY,
				z: float64(n.Z) * invSZ,
			})
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}

	materials := msgnMaterials(armorLin, coilLin, coreLin, opts.Active)
	parts := make([]scenemodel.Part, 0, int(msgnSlotCount))
	matNames := make([]string, 0, int(msgnSlotCount))
	for s := msgnSlot(0); s < msgnSlotCount; s++ {
		sub := slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.WithArea(sub.positions, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   materials[s],
		})
		matNames = append(matNames, materials[s].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("shieldgen_" + style)
	if err := root.AddChild(node); err != nil {
		return nil, msgnReport{}, fmt.Errorf("gen mesh shieldgen: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shieldgen": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shieldgen",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := msgnReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Coils:     opts.Coils,
		Fins:      opts.Fins,
		Active:    opts.Active,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msgnCleanVec3(bMin),
		BoundsMax: msgnCleanVec3(bMax),
	}
	return built, rep, nil
}

func msgnWriteGLB(outPath string, opts msgnOptions) (msgnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msgnReport{}, errors.New("gen mesh shieldgen: output path is required")
	}
	built, rep, err := msgnBuild(opts)
	if err != nil {
		return msgnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msgnReport{}, fmt.Errorf("gen mesh shieldgen: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msgnReport{}, fmt.Errorf("gen mesh shieldgen: mkdir: %w", err)
	}
	if err := msgnWriteFileAtomic(outPath, glbBytes); err != nil {
		return msgnReport{}, fmt.Errorf("gen mesh shieldgen: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func msgnMaterials(armorLin, coilLin, coreLin [3]float64, active bool) [msgnSlotCount]scenemodel.Material {
	plinthLin, _ := msgnParseHexLinear("#5b6066")
	cableLin, _ := msgnParseHexLinear("#1f2328")
	hazardLin, _ := msgnParseHexLinear("#e6a822")

	var coreEmissive math3d.Vec3
	var hazardEmissive math3d.Vec3
	coreBase := coreLin
	if active {
		coreEmissive = math3d.Vec3{
			X: float32(coreLin[0] * 2.4),
			Y: float32(coreLin[1] * 2.4),
			Z: float32(coreLin[2] * 2.4),
		}
		hazardEmissive = math3d.Vec3{
			X: float32(hazardLin[0] * 0.65),
			Y: float32(hazardLin[1] * 0.65),
			Z: float32(hazardLin[2] * 0.65),
		}
	} else {
		coreBase = [3]float64{coreLin[0] * 0.25, coreLin[1] * 0.25, coreLin[2] * 0.25}
	}

	return [msgnSlotCount]scenemodel.Material{
		msgnSlotArmor: {
			Name:      "shieldgen_armor_gunmetal",
			BaseColor: math3d.Vec4{X: float32(armorLin[0]), Y: float32(armorLin[1]), Z: float32(armorLin[2]), W: 1},
			Roughness: 0.42,
			Metallic:  0.78,
		},
		msgnSlotPlinth: {
			Name:      "shieldgen_concrete_plinth",
			BaseColor: math3d.Vec4{X: float32(plinthLin[0]), Y: float32(plinthLin[1]), Z: float32(plinthLin[2]), W: 1},
			Roughness: 0.86,
			Metallic:  0.05,
		},
		msgnSlotCoil: {
			Name:      "shieldgen_copper_coil",
			BaseColor: math3d.Vec4{X: float32(coilLin[0]), Y: float32(coilLin[1]), Z: float32(coilLin[2]), W: 1},
			Roughness: 0.28,
			Metallic:  0.88,
		},
		msgnSlotCore: {
			Name:      "shieldgen_energy_core",
			BaseColor: math3d.Vec4{X: float32(coreBase[0]), Y: float32(coreBase[1]), Z: float32(coreBase[2]), W: 1},
			Roughness: 0.15,
			Metallic:  0.08,
			Emissive:  coreEmissive,
		},
		msgnSlotCable: {
			Name:      "shieldgen_dark_cable",
			BaseColor: math3d.Vec4{X: float32(cableLin[0]), Y: float32(cableLin[1]), Z: float32(cableLin[2]), W: 1},
			Roughness: 0.78,
			Metallic:  0.12,
		},
		msgnSlotHazard: {
			Name:      "shieldgen_hazard_accent",
			BaseColor: math3d.Vec4{X: float32(hazardLin[0]), Y: float32(hazardLin[1]), Z: float32(hazardLin[2]), W: 1},
			Roughness: 0.36,
			Metallic:  0.22,
			Emissive:  hazardEmissive,
		},
	}
}

type msgnRNG struct {
	state uint64
}

func msgnNewRNG(seed int64) *msgnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msgnRNG{state: s}
}

func (r *msgnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msgnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func msgnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msgnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msgnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msgnCleanZero(v[0]), msgnCleanZero(v[1]), msgnCleanZero(v[2])}
}

func msgnParseHexLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	r, err := strconv.ParseUint(s[0:2], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", raw)
	}
	g, err := strconv.ParseUint(s[2:4], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", raw)
	}
	b, err := strconv.ParseUint(s[4:6], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", raw)
	}
	return [3]float64{
		msgnSRGBToLinear(float64(r) / 255.0),
		msgnSRGBToLinear(float64(g) / 255.0),
		msgnSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msgnSRGBToLinear(c float64) float64 {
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

func msgnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshshieldgen-*.tmp")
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
