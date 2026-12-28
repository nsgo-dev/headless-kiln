package meshdr

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mdrpDefaultStyle  = "charging"
	mdrpDefaultWidth  = 3.2
	mdrpDefaultDepth  = 3.2
	mdrpDefaultHeight = 0.32
	mdrpDefaultOpen   = 0.35
	mdrpDefaultLights = true
	mdrpDefaultSeed   = int64(1)
)

var MeshdronepadCommand = &clikit.Command{
	Name:    "meshdronepad",
	Summary: "Generate procedural autonomous drone landing pad, clamshell nest hangar, and cargo drone helipad GLBs (charging, nest, cargo)",
	Define:  mdrpDefine,
}

type mdrpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lights bool
	Seed   int64
}

type mdrpReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lights      bool       `json:"lights"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mdrpResult struct {
	clikit.Result
	mdrpReport
}

func mdrpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		lights  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdrpDefaultStyle, "drone pad `style`: charging, nest, or cargo")
	fs.Float64Var(&width, "width", mdrpDefaultWidth, "pad footprint `width` along X in meters (> 0; defaults per style when unset)")
	fs.Float64Var(&depth, "depth", mdrpDefaultDepth, "pad footprint `depth` along Z in meters (> 0; defaults per style when unset)")
	fs.Float64Var(&height, "height", mdrpDefaultHeight, "base deck or housing `height` along Y in meters (> 0; defaults per style when unset)")
	fs.Float64Var(&open, "open", mdrpDefaultOpen, "clamshell roof door `open` fraction for nest style (0..1)")
	fs.BoolVar(&lights, "lit", mdrpDefaultLights, "enable emissive approach guide LEDs and status beacons")
	fs.Int64Var(&seed, "seed", mdrpDefaultSeed, "deterministic PRNG `seed` for sensor heading and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dronepad takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dronepad needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mdrpValidStyle(style) {
			return clikit.Usagef("-style must be charging, nest, or cargo, got %q", style)
		}

		explicit := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			explicit[f.Name] = true
		})

		defW, defD, defH := mdrpStyleDefaults(style)
		if !explicit["width"] {
			width = defW
		}
		if !explicit["depth"] {
			depth = defD
		}
		if !explicit["height"] {
			height = defH
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mdrpOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lights: lights,
			Seed:   seed,
		}

		rep, err := mdrpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdrpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdronepad"},
			mdrpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lights=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lights, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdrpValidStyle(s string) bool {
	switch s {
	case "charging", "nest", "cargo":
		return true
	default:
		return false
	}
}

func mdrpStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "nest":
		return 2.4, 2.4, 1.25
	case "cargo":
		return 4.8, 4.8, 0.45
	default:
		return mdrpDefaultWidth, mdrpDefaultDepth, mdrpDefaultHeight
	}
}

// mdrpRNG is a deterministic splitmix64 PRNG for procedural pad detail variation.
type mdrpRNG struct {
	state uint64
}

func mdrpNewRNG(seed int64) *mdrpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mdrpRNG{state: s}
}

func (r *mdrpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdrpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mdrpRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// mdrpVec3 is a float64 3D vector for intermediate geometry construction.
type mdrpVec3 struct {
	x, y, z float64
}

func mdrpV(x, y, z float64) mdrpVec3 { return mdrpVec3{x: x, y: y, z: z} }

func (v mdrpVec3) add(o mdrpVec3) mdrpVec3 { return mdrpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mdrpVec3) sub(o mdrpVec3) mdrpVec3 { return mdrpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mdrpVec3) mul(s float64) mdrpVec3  { return mdrpVec3{v.x * s, v.y * s, v.z * s} }
func (v mdrpVec3) dot(o mdrpVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mdrpVec3) len() float64            { return math.Sqrt(v.dot(v)) }

func (v mdrpVec3) cross(o mdrpVec3) mdrpVec3 {
	return mdrpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mdrpVec3) norm() mdrpVec3 {
	l := v.len()
	if l < 1e-12 {
		return mdrpVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}

func (v mdrpVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// mdrpBasis returns an orthonormal (right, forward, up) basis aligned with axis.
func mdrpBasis(axis mdrpVec3) (mdrpVec3, mdrpVec3, mdrpVec3) {
	u := axis.norm()
	ref := mdrpV(1, 0, 0)
	if math.Abs(u.dot(ref)) > 0.9 {
		ref = mdrpV(0, 0, 1)
	}
	right := ref.cross(u).norm()
	forward := u.cross(right).norm()
	return right, forward, u
}

type mdrpSubmesh struct {
	name      string
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mdrpSubmesh) addVert(p, n mdrpVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p.to32())
	s.normals = append(s.normals, n.norm().to32())
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mdrpSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mdrpSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

// mdrpAddFace appends a flat-shaded quad with outward normal computed from its winding.
func (s *mdrpSubmesh) addFace(p0, p1, p2, p3 mdrpVec3, uScale, vScale float64) {
	n := p1.sub(p0).cross(p3.sub(p0)).norm()
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, uScale, 0)
	i2 := s.addVert(p2, n, uScale, vScale)
	i3 := s.addVert(p3, n, 0, vScale)
	s.addQuad(i0, i1, i2, i3)
}

type mdrpSlots struct {
	deck      *mdrpSubmesh
	curb      *mdrpSubmesh
	aluminum  *mdrpSubmesh
	composite *mdrpSubmesh
	accent    *mdrpSubmesh
	ledCyan   *mdrpSubmesh
	ledGreen  *mdrpSubmesh
	ledAmber  *mdrpSubmesh
}

func mdrpNewSlots() *mdrpSlots {
	return &mdrpSlots{
		deck:      &mdrpSubmesh{name: "dronepad_deck"},
		curb:      &mdrpSubmesh{name: "dronepad_curb"},
		aluminum:  &mdrpSubmesh{name: "dronepad_aluminum"},
		composite: &mdrpSubmesh{name: "dronepad_composite"},
		accent:    &mdrpSubmesh{name: "dronepad_accent"},
		ledCyan:   &mdrpSubmesh{name: "dronepad_led_cyan"},
		ledGreen:  &mdrpSubmesh{name: "dronepad_led_green"},
		ledAmber:  &mdrpSubmesh{name: "dronepad_led_amber"},
	}
}

func (sl *mdrpSlots) all() []*mdrpSubmesh {
	return []*mdrpSubmesh{
		sl.deck,
		sl.curb,
		sl.aluminum,
		sl.composite,
		sl.accent,
		sl.ledCyan,
		sl.ledGreen,
		sl.ledAmber,
	}
}

// mdrpMaterials defines the PBR material palette for drone pads.
func mdrpMaterials(style string, lights bool) map[string]scenemodel.Material {
	accentColor := math3d.Vec4{X: 0.72, Y: 0.42, Z: 0.22, W: 1.0} // copper induction coil
	accentMetal := float32(0.86)
	accentRough := float32(0.28)
	accentCoat := float32(0.20)
	if style == "nest" {
		// Dark photovoltaic silicon cell array for solar trickle panel.
		accentColor = math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.26, W: 1.0}
		accentMetal = 0.25
		accentRough = 0.14
		accentCoat = 0.75
	}

	ledCyan := scenemodel.Material{
		Name:      "dronepad_led_cyan",
		BaseColor: math3d.Vec4{X: 0.10, Y: 0.18, Z: 0.22, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.08,
	}
	ledGreen := scenemodel.Material{
		Name:      "dronepad_led_green",
		BaseColor: math3d.Vec4{X: 0.10, Y: 0.20, Z: 0.12, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.08,
	}
	ledAmber := scenemodel.Material{
		Name:      "dronepad_led_amber",
		BaseColor: math3d.Vec4{X: 0.22, Y: 0.15, Z: 0.06, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.08,
	}
	if lights {
		ledCyan.BaseColor = math3d.Vec4{X: 0.18, Y: 0.90, Z: 1.00, W: 1.0}
		ledCyan.Emissive = math3d.Vec3{X: 0.25, Y: 1.65, Z: 2.00}
		ledCyan.Roughness = 0.16

		ledGreen.BaseColor = math3d.Vec4{X: 0.18, Y: 0.96, Z: 0.42, W: 1.0}
		ledGreen.Emissive = math3d.Vec3{X: 0.28, Y: 1.75, Z: 0.65}
		ledGreen.Roughness = 0.16

		ledAmber.BaseColor = math3d.Vec4{X: 1.00, Y: 0.68, Z: 0.12, W: 1.0}
		ledAmber.Emissive = math3d.Vec3{X: 1.95, Y: 1.15, Z: 0.14}
		ledAmber.Roughness = 0.16
	}

	return map[string]scenemodel.Material{
		"dronepad_deck": {
			Name:      "dronepad_deck",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0},
			Metallic:  0.68,
			Roughness: 0.44,
		},
		"dronepad_curb": {
			Name:      "dronepad_curb",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.67, Z: 0.10, W: 1.0},
			Metallic:  0.08,
			Roughness: 0.42,
		},
		"dronepad_aluminum": {
			Name:      "dronepad_aluminum",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.80, W: 1.0},
			Metallic:  0.88,
			Roughness: 0.28,
		},
		"dronepad_composite": {
			Name:      "dronepad_composite",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.29, W: 1.0},
			Metallic:  0.14,
			Roughness: 0.68,
		},
		"dronepad_accent": {
			Name:               "dronepad_accent",
			BaseColor:          accentColor,
			Metallic:           accentMetal,
			Roughness:          accentRough,
			Clearcoat:          accentCoat,
			ClearcoatRoughness: 0.12,
		},
		"dronepad_led_cyan":  ledCyan,
		"dronepad_led_green": ledGreen,
		"dronepad_led_amber": ledAmber,
	}
}

// mdrpAddOrientedBox appends a box centered at center with local right/up/forward axes and full extents sx, sy, sz.
func mdrpAddOrientedBox(s *mdrpSubmesh, center, right, up, forward mdrpVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	rx := right.norm().mul(sx * 0.5)
	uy := up.norm().mul(sy * 0.5)
	fz := forward.norm().mul(sz * 0.5)

	c000 := center.sub(rx).sub(uy).sub(fz)
	c100 := center.add(rx).sub(uy).sub(fz)
	c110 := center.add(rx).add(uy).sub(fz)
	c010 := center.sub(rx).add(uy).sub(fz)
	c001 := center.sub(rx).sub(uy).add(fz)
	c101 := center.add(rx).sub(uy).add(fz)
	c111 := center.add(rx).add(uy).add(fz)
	c011 := center.sub(rx).add(uy).add(fz)

	// +Y top
	s.addFace(c011, c111, c110, c010, sx, sz)
	// -Y bottom
	s.addFace(c000, c100, c101, c001, sx, sz)
	// +Z front
	s.addFace(c001, c101, c111, c011, sx, sy)
	// -Z back
	s.addFace(c100, c000, c010, c110, sx, sy)
	// +X right
	s.addFace(c101, c100, c110, c111, sz, sy)
	// -X left
	s.addFace(c000, c001, c011, c010, sz, sy)
}

// mdrpAddBox appends an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func mdrpAddBox(s *mdrpSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mdrpAddOrientedBox(s, mdrpV(cx, cy, cz), mdrpV(1, 0, 0), mdrpV(0, 1, 0), mdrpV(0, 0, 1), sx, sy, sz)
}

// mdrpAddTaperedBox appends a vertical frustum box from y0 (wx0, dz0) to y1 (wx1, dz1) centered at (cx, cz).
func mdrpAddTaperedBox(s *mdrpSubmesh, cx, cz, y0, y1, wx0, dz0, wx1, dz1 float64) {
	if y1-y0 <= 1e-8 || wx0 <= 1e-8 || dz0 <= 1e-8 || wx1 <= 1e-8 || dz1 <= 1e-8 {
		return
	}
	hx0, hz0 := wx0*0.5, dz0*0.5
	hx1, hz1 := wx1*0.5, dz1*0.5

	b0 := mdrpV(cx-hx0, y0, cz-hz0)
	b1 := mdrpV(cx+hx0, y0, cz-hz0)
	b2 := mdrpV(cx+hx0, y0, cz+hz0)
	b3 := mdrpV(cx-hx0, y0, cz+hz0)

	t0 := mdrpV(cx-hx1, y1, cz-hz1)
	t1 := mdrpV(cx+hx1, y1, cz-hz1)
	t2 := mdrpV(cx+hx1, y1, cz+hz1)
	t3 := mdrpV(cx-hx1, y1, cz+hz1)

	h := y1 - y0
	s.addFace(t3, t2, t1, t0, wx1, dz1) // top
	s.addFace(b0, b1, b2, b3, wx0, dz0) // bottom
	s.addFace(b3, b2, t2, t3, wx0, h)   // +Z
	s.addFace(b1, b0, t0, t1, wx0, h)   // -Z
	s.addFace(b2, b1, t1, t2, dz0, h)   // +X
	s.addFace(b0, b3, t3, t0, dz0, h)   // -X
}

// mdrpAddCylinder appends a tapered cylinder between p0 and p1 with radii r0, r1.
func mdrpAddCylinder(s *mdrpSubmesh, p0, p1 mdrpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-8 {
		return
	}
	right, forward, up := mdrpBasis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := right.mul(ca).add(forward.mul(sa))
		n := radial.add(up.mul(slope)).norm()
		ring0[i] = s.addVert(p0.add(radial.mul(r0)), n, u, 0)
		ring1[i] = s.addVert(p1.add(radial.mul(r1)), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		nBot := up.mul(-1)
		center := s.addVert(p0, nBot, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.mul(ca).add(forward.mul(sa))
			capRing[i] = s.addVert(p0.add(radial.mul(r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, capRing[i+1], capRing[i])
		}
	}

	if cap1 && r1 > 1e-7 {
		nTop := up
		center := s.addVert(p1, nTop, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.mul(ca).add(forward.mul(sa))
			capRing[i] = s.addVert(p1.add(radial.mul(r1)), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, capRing[i], capRing[i+1])
		}
	}
}

// mdrpAddPrism appends a flat-shaded N-sided vertical frustum prism (elliptical footprint rx, rz).
func mdrpAddPrism(s *mdrpSubmesh, cx, cz, y0, y1, rx0, rz0, rx1, rz1 float64, sides int, phase float64) {
	if sides < 3 || y1-y0 <= 1e-8 {
		return
	}
	bot := make([]mdrpVec3, sides)
	top := make([]mdrpVec3, sides)
	for i := 0; i < sides; i++ {
		ang := phase + (float64(i)/float64(sides))*2.0*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = mdrpV(cx+rx0*ca, y0, cz+rz0*sa)
		top[i] = mdrpV(cx+rx1*ca, y1, cz+rz1*sa)
	}
	h := y1 - y0
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		edgeLen := bot[j].sub(bot[i]).len()
		// Outward winding around +Y: p0=bot[j], p1=bot[i], p2=top[i], p3=top[j]
		s.addFace(bot[j], bot[i], top[i], top[j], edgeLen, h)
	}

	// Top cap (+Y)
	nTop := mdrpV(0, 1, 0)
	cTop := s.addVert(mdrpV(cx, y1, cz), nTop, 0.5, 0.5)
	topIdx := make([]uint32, sides)
	for i := 0; i < sides; i++ {
		ang := phase + (float64(i)/float64(sides))*2.0*math.Pi
		topIdx[i] = s.addVert(top[i], nTop, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		s.addTri(cTop, topIdx[j], topIdx[i])
	}

	// Bottom cap (-Y)
	nBot := mdrpV(0, -1, 0)
	cBot := s.addVert(mdrpV(cx, y0, cz), nBot, 0.5, 0.5)
	botIdx := make([]uint32, sides)
	for i := 0; i < sides; i++ {
		ang := phase + (float64(i)/float64(sides))*2.0*math.Pi
		botIdx[i] = s.addVert(bot[i], nBot, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		s.addTri(cBot, botIdx[i], botIdx[j])
	}
}

// mdrpAddRing appends a hollow annular ring in the XZ plane between y0 and y1.
func mdrpAddRing(s *mdrpSubmesh, cx, cz, y0, y1, rInner, rOuter float64, segs int) {
	if segs < 6 || y1-y0 <= 1e-8 || rOuter <= rInner+1e-7 {
		return
	}
	h := y1 - y0
	for i := 0; i < segs; i++ {
		a0 := (float64(i) / float64(segs)) * 2.0 * math.Pi
		a1 := (float64(i+1) / float64(segs)) * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ob0 := mdrpV(cx+rOuter*c0, y0, cz+rOuter*s0)
		ob1 := mdrpV(cx+rOuter*c1, y0, cz+rOuter*s1)
		ot0 := mdrpV(cx+rOuter*c0, y1, cz+rOuter*s0)
		ot1 := mdrpV(cx+rOuter*c1, y1, cz+rOuter*s1)

		ib0 := mdrpV(cx+rInner*c0, y0, cz+rInner*s0)
		ib1 := mdrpV(cx+rInner*c1, y0, cz+rInner*s1)
		it0 := mdrpV(cx+rInner*c0, y1, cz+rInner*s0)
		it1 := mdrpV(cx+rInner*c1, y1, cz+rInner*s1)

		arcO := ob1.sub(ob0).len()
		arcI := ib1.sub(ib0).len()
		radW := rOuter - rInner

		// Outer wall
		s.addFace(ob1, ob0, ot0, ot1, arcO, h)
		// Inner wall
		s.addFace(ib0, ib1, it1, it0, arcI, h)
		// Top face
		s.addFace(it0, it1, ot1, ot0, arcO, radW)
		// Bottom face
		s.addFace(ob0, ob1, ib1, ib0, arcO, radW)
	}
}

// mdrpAddTargetH appends a raised beveled "H" landing emblem centered at (cx, cz) on surface yBase.
func mdrpAddTargetH(s *mdrpSubmesh, cx, cz, yBase, scale, thickness float64) {
	hLen := scale * 0.85
	barW := scale * 0.16
	span := scale * 0.36
	yTop := yBase + thickness
	taper := 0.86

	// Left and right vertical bars
	mdrpAddTaperedBox(s, cx-span, cz, yBase, yTop, barW, hLen, barW*taper, hLen*0.95)
	mdrpAddTaperedBox(s, cx+span, cz, yBase, yTop, barW, hLen, barW*taper, hLen*0.95)
	// Horizontal crossbar
	crossW := span*2.0 - barW*0.4
	mdrpAddTaperedBox(s, cx, cz, yBase, yTop, crossW, barW*0.95, crossW*0.96, barW*0.80)
}

// mdrpAddChevron appends an inward-pointing V-shaped approach chevron at radial distance r along angle ang.
func mdrpAddChevron(s *mdrpSubmesh, cx, cz, yBase, r, ang, size, thickness float64) {
	dir := mdrpV(math.Cos(ang), 0, math.Sin(ang))
	perp := mdrpV(-math.Sin(ang), 0, math.Cos(ang))
	up := mdrpV(0, 1, 0)

	// Two angled legs meeting at an inward-pointing tip.
	legLen := size * 0.72
	legW := size * 0.22
	tip := mdrpV(cx, yBase+thickness*0.5, cz).add(dir.mul(r - size*0.18))

	for _, side := range []float64{-1.0, 1.0} {
		legAxis := dir.mul(0.7071).add(perp.mul(side * 0.7071)).norm()
		legSide := up.cross(legAxis).norm()
		center := tip.add(legAxis.mul(legLen * 0.45))
		mdrpAddOrientedBox(s, center, legAxis, up, legSide, legLen, thickness, legW)
	}
}

// mdrpBuildCharging builds an octagonal sci-fi autonomous drone charging pad.
func mdrpBuildCharging(slots *mdrpSlots, opts mdrpOptions, rng *mdrpRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	h := opts.Height
	rMin := math.Min(rx, rz)
	phase := math.Pi / 8.0 // flat edges aligned with X and Z axes

	// 1. Octagonal grounded plinth & beveled base skirt.
	plinthH := h * 0.42
	deckH := h * 0.58
	mdrpAddPrism(slots.composite, 0, 0, 0, plinthH, rx*1.02, rz*1.02, rx*0.97, rz*0.97, 8, phase)
	mdrpAddPrism(slots.deck, 0, 0, plinthH, h, rx*0.95, rz*0.95, rx*0.91, rz*0.91, 8, phase)

	// 8 structural bumper feet around the octagonal corners.
	for i := 0; i < 8; i++ {
		ang := phase + (float64(i)/8.0)*2.0*math.Pi
		fx := math.Cos(ang) * rx * 0.99
		fz := math.Sin(ang) * rz * 0.99
		dir := mdrpV(math.Cos(ang), 0, math.Sin(ang))
		side := mdrpV(-math.Sin(ang), 0, math.Cos(ang))
		mdrpAddOrientedBox(slots.aluminum, mdrpV(fx, plinthH*0.55, fz), dir, mdrpV(0, 1, 0), side, rMin*0.10, plinthH*0.95, rMin*0.11)
	}

	// 8 perimeter hazard yellow curb bumper strips along the octagonal flats.
	for i := 0; i < 8; i++ {
		ang := (float64(i) / 8.0) * 2.0 * math.Pi
		edgeDist := math.Cos(math.Pi/8.0) * 0.90
		px := math.Cos(ang) * rx * edgeDist
		pz := math.Sin(ang) * rz * edgeDist
		rad := mdrpV(math.Cos(ang), 0, math.Sin(ang))
		tan := mdrpV(-math.Sin(ang), 0, math.Cos(ang))
		stripLen := rMin * 0.52
		stripW := rMin * 0.075
		stripH := math.Max(0.025, h*0.11)
		mdrpAddOrientedBox(slots.curb, mdrpV(px, h+stripH*0.45, pz), rad, mdrpV(0, 1, 0), tan, stripW, stripH, stripLen)

		// Cooling vent louvers on the 4 diagonal side faces.
		if i%2 == 1 {
			vx := math.Cos(ang) * rx * (edgeDist + 0.055)
			vz := math.Sin(ang) * rz * (edgeDist + 0.055)
			for k := -1; k <= 1; k++ {
				vy := plinthH*0.52 + float64(k)*plinthH*0.20
				mdrpAddOrientedBox(slots.aluminum, mdrpV(vx, vy, vz), rad, mdrpV(0, 1, 0), tan, rMin*0.035, plinthH*0.09, rMin*0.36)
			}
		}
	}

	// 2. Recessed magnetic induction ring assembly on the deck.
	rRingOut := rMin * 0.62
	rRingIn := rMin * 0.44
	collarH := math.Max(0.02, h*0.08)
	// Outer brushed aluminum collar
	mdrpAddRing(slots.aluminum, 0, 0, h, h+collarH, rRingOut-rMin*0.045, rRingOut, 32)
	// Recessed composite channel base
	mdrpAddRing(slots.composite, 0, 0, h, h+collarH*0.45, rRingIn, rRingOut-rMin*0.045, 32)
	// Copper magnetic induction coil ring
	mdrpAddRing(slots.accent, 0, 0, h+collarH*0.45, h+collarH*0.85, rRingIn+rMin*0.035, rRingOut-rMin*0.075, 32)
	// Inner glowing cyan induction status ring
	mdrpAddRing(slots.ledCyan, 0, 0, h+collarH*0.2, h+collarH*0.95, rRingIn-rMin*0.025, rRingIn+rMin*0.015, 32)

	// 4 radial power bus ribs crossing the induction collar.
	for i := 0; i < 4; i++ {
		ang := (float64(i) * math.Pi * 0.5) + math.Pi*0.25
		rad := mdrpV(math.Cos(ang), 0, math.Sin(ang))
		tan := mdrpV(-math.Sin(ang), 0, math.Cos(ang))
		midR := (rRingIn + rRingOut) * 0.5
		mdrpAddOrientedBox(slots.aluminum, mdrpV(rad.x*midR, h+collarH*0.65, rad.z*midR), rad, mdrpV(0, 1, 0), tan, rRingOut-rRingIn+rMin*0.04, collarH*0.85, rMin*0.045)
	}

	// 3. Raised beveled landing target H & 4 cardinal approach chevrons.
	targetScale := rMin * 0.56
	mdrpAddTargetH(slots.curb, 0, 0, h, targetScale, math.Max(0.018, h*0.065))

	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		mdrpAddChevron(slots.ledCyan, 0, 0, h, rMin*0.74, ang, rMin*0.18, math.Max(0.015, h*0.05))
	}

	// 4. Four corner approach guide light pods on the diagonal corners.
	podR := rMin * 0.80
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		rad := mdrpV(math.Cos(ang), 0, math.Sin(ang))
		tan := mdrpV(-math.Sin(ang), 0, math.Cos(ang))
		px, pz := rad.x*podR, rad.z*podR
		podH := math.Max(0.08, h*0.30)
		// Composite hood housing
		mdrpAddOrientedBox(slots.composite, mdrpV(px, h+podH*0.5, pz), rad, mdrpV(0, 1, 0), tan, rMin*0.11, podH, rMin*0.14)
		// Brushed aluminum top visor
		mdrpAddOrientedBox(slots.aluminum, mdrpV(px, h+podH+0.012, pz), rad, mdrpV(0, 1, 0), tan, rMin*0.13, 0.022, rMin*0.15)
		// Inward-facing approach guide LED lens
		ledPos := mdrpV(px, h+podH*0.55, pz).sub(rad.mul(rMin * 0.058))
		if i%2 == 0 {
			mdrpAddOrientedBox(slots.ledCyan, ledPos, rad, mdrpV(0, 1, 0), tan, 0.02, podH*0.46, rMin*0.095)
		} else {
			mdrpAddOrientedBox(slots.ledGreen, ledPos, rad, mdrpV(0, 1, 0), tan, 0.02, podH*0.46, rMin*0.095)
		}
	}

	// 5. Side telemetry battery pedestal & wind sensor mast.
	pedW := math.Max(0.38, rMin*0.28)
	pedD := math.Max(0.42, rMin*0.32)
	pedH := math.Max(0.95, h*2.8)
	pedX := rx*0.92 + pedW*0.72
	pedZ := -rz * 0.24

	// Armored power conduit connecting pad to pedestal.
	mdrpAddBox(slots.deck, (rx*0.86+pedX)*0.5, plinthH*0.45, pedZ, pedX-rx*0.80, plinthH*0.55, pedD*0.34)
	mdrpAddBox(slots.curb, (rx*0.86+pedX)*0.5, plinthH*0.75, pedZ, pedX-rx*0.84, 0.022, pedD*0.20)

	// Pedestal plinth and main battery cabinet.
	mdrpAddTaperedBox(slots.deck, pedX, pedZ, 0, pedH*0.14, pedW*1.12, pedD*1.12, pedW*1.04, pedD*1.04)
	mdrpAddTaperedBox(slots.composite, pedX, pedZ, pedH*0.14, pedH*0.92, pedW, pedD, pedW*0.94, pedD*0.94)
	mdrpAddBox(slots.aluminum, pedX, pedH*0.96, pedZ, pedW*0.98, pedH*0.08, pedD*0.98)

	// Side heat-sink fins on +X face of pedestal.
	for i := 0; i < 5; i++ {
		fz := pedZ - pedD*0.32 + float64(i)*(pedD*0.16)
		mdrpAddBox(slots.aluminum, pedX+pedW*0.50, pedH*0.52, fz, 0.03, pedH*0.52, 0.018)
	}

	// Front telemetry charge status LED bar (facing -X toward landing pad).
	for i := 0; i < 4; i++ {
		by := pedH*0.64 + float64(i)*pedH*0.055
		mdrpAddBox(slots.ledGreen, pedX-pedW*0.495, by, pedZ, 0.018, pedH*0.032, pedD*0.46)
	}

	// Wind sensor mast rising from pedestal top.
	mastX := pedX + pedW*0.18
	mastZ := pedZ - pedD*0.18
	mastTop := pedH + math.Max(0.85, rMin*0.65)
	mastR := math.Max(0.022, rMin*0.015)
	mdrpAddCylinder(slots.aluminum, mdrpV(mastX, pedH, mastZ), mdrpV(mastX, mastTop, mastZ), mastR*1.25, mastR*0.85, 12, true, true)

	// Anemometer 3-cup spinner cross-arms (phase driven by seed).
	anemY := mastTop - 0.14
	anemPhase := rng.rangeFloat(0, 2.0*math.Pi)
	armLen := math.Max(0.14, rMin*0.10)
	for i := 0; i < 3; i++ {
		ang := anemPhase + float64(i)*(2.0*math.Pi/3.0)
		p0 := mdrpV(mastX, anemY, mastZ)
		p1 := mdrpV(mastX+math.Cos(ang)*armLen, anemY, mastZ+math.Sin(ang)*armLen)
		mdrpAddCylinder(slots.aluminum, p0, p1, mastR*0.32, mastR*0.32, 8, false, true)
		cupDir := mdrpV(-math.Sin(ang), 0, math.Cos(ang))
		mdrpAddCylinder(slots.curb, p1.sub(cupDir.mul(0.02)), p1.add(cupDir.mul(0.035)), 0.032, 0.016, 10, true, true)
	}

	// Wind vane arrow below anemometer (heading driven by seed).
	vaneY := mastTop - 0.34
	vaneAng := rng.rangeFloat(0, 2.0*math.Pi)
	vDir := mdrpV(math.Cos(vaneAng), 0, math.Sin(vaneAng))
	vSide := mdrpV(-math.Sin(vaneAng), 0, math.Cos(vaneAng))
	mdrpAddCylinder(slots.aluminum, mdrpV(mastX, vaneY, mastZ).sub(vDir.mul(armLen*0.9)), mdrpV(mastX, vaneY, mastZ).add(vDir.mul(armLen*0.9)), mastR*0.28, mastR*0.28, 8, true, true)
	mdrpAddOrientedBox(slots.curb, mdrpV(mastX, vaneY, mastZ).sub(vDir.mul(armLen*0.78)), vDir, mdrpV(0, 1, 0), vSide, armLen*0.42, 0.085, 0.012)

	// Top aviation obstruction beacon.
	mdrpAddCylinder(slots.composite, mdrpV(mastX, mastTop, mastZ), mdrpV(mastX, mastTop+0.04, mastZ), mastR*1.6, mastR*1.4, 12, true, true)
	mdrpAddCylinder(slots.ledAmber, mdrpV(mastX, mastTop+0.04, mastZ), mdrpV(mastX, mastTop+0.11, mastZ), mastR*1.25, mastR*0.9, 12, true, true)

	// Ensure deckH is referenced cleanly if needed.
	_ = deckH
}

// mdrpBuildNest builds an armored weatherproof clamshell drone hive hangar box.
func mdrpBuildNest(slots *mdrpSlots, opts mdrpOptions, rng *mdrpRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	hw, hd := w*0.5, d*0.5
	wallT := math.Max(0.09, math.Min(w, d)*0.055)
	skidH := math.Max(0.08, h*0.09)
	bodyBot := skidH
	bodyTop := h * 0.84
	bodyH := bodyTop - bodyBot

	// 1. Heavy steel skid frame and 4 corner leveling feet.
	skidW := math.Max(0.14, w*0.10)
	for _, sx := range []float64{-hw + skidW*0.55, hw - skidW*0.55} {
		mdrpAddBox(slots.deck, sx, skidH*0.5, 0, skidW, skidH, d*0.98)
	}
	for _, sz := range []float64{-hd * 0.68, hd * 0.68} {
		mdrpAddBox(slots.deck, 0, skidH*0.42, sz, w*0.92, skidH*0.72, skidW*0.85)
	}
	for _, sx := range []float64{-hw * 0.94, hw * 0.94} {
		for _, sz := range []float64{-hd * 0.94, hd * 0.94} {
			mdrpAddCylinder(slots.aluminum, mdrpV(sx, 0, sz), mdrpV(sx, skidH*0.85, sz), skidW*0.42, skidW*0.36, 10, true, true)
		}
	}

	// 2. Armored enclosure floor & 4 perimeter walls (hollow bay inside).
	floorT := math.Max(0.08, bodyH*0.10)
	mdrpAddBox(slots.deck, 0, bodyBot+floorT*0.5, 0, w-wallT*0.4, floorT, d-wallT*0.4)

	// Left (-X) & Right (+X) walls
	mdrpAddBox(slots.composite, -hw+wallT*0.5, bodyBot+bodyH*0.5, 0, wallT, bodyH, d)
	mdrpAddBox(slots.composite, hw-wallT*0.5, bodyBot+bodyH*0.5, 0, wallT, bodyH, d)
	// Front (+Z) & Back (-Z) walls
	mdrpAddBox(slots.composite, 0, bodyBot+bodyH*0.5, hd-wallT*0.5, w-wallT*2.0, bodyH, wallT)
	mdrpAddBox(slots.composite, 0, bodyBot+bodyH*0.5, -hd+wallT*0.5, w-wallT*2.0, bodyH, wallT)

	// Vertical armor stiffening ribs and corner hazard bumper guards.
	ribW := math.Max(0.05, w*0.03)
	for _, sz := range []float64{-hd * 0.55, 0, hd * 0.55} {
		mdrpAddBox(slots.deck, -hw-ribW*0.35, bodyBot+bodyH*0.5, sz, ribW*0.8, bodyH*0.86, ribW*1.3)
		mdrpAddBox(slots.deck, hw+ribW*0.35, bodyBot+bodyH*0.5, sz, ribW*0.8, bodyH*0.86, ribW*1.3)
	}
	for _, sx := range []float64{-hw, hw} {
		for _, sz := range []float64{-hd, hd} {
			mdrpAddBox(slots.curb, sx*0.99, bodyBot+bodyH*0.5, sz*0.99, wallT*0.75, bodyH*0.94, wallT*0.75)
		}
	}

	// Front (+Z) maintenance access hatch with brushed aluminum handle & status LED strip.
	hatchW := w * 0.44
	hatchH := bodyH * 0.58
	mdrpAddBox(slots.deck, 0, bodyBot+bodyH*0.46, hd+0.015, hatchW, hatchH, 0.03)
	mdrpAddBox(slots.aluminum, hatchW*0.34, bodyBot+bodyH*0.46, hd+0.038, 0.03, hatchH*0.24, 0.025)
	mdrpAddBox(slots.ledGreen, -hatchW*0.25, bodyBot+bodyH*0.66, hd+0.035, hatchW*0.24, 0.032, 0.016)

	// Rear (-Z) HVAC louver bank.
	for i := 0; i < 4; i++ {
		ly := bodyBot + bodyH*0.26 + float64(i)*bodyH*0.13
		mdrpAddBox(slots.aluminum, 0, ly, -hd-0.018, w*0.48, bodyH*0.045, 0.032)
	}

	// 3. Internal lift tray & telescoping column (rises with opts.Open).
	innerW := w - wallT*2.2
	innerD := d - wallT*2.2
	trayT := math.Max(0.055, bodyH*0.065)
	trayMinY := bodyBot + floorT + 0.08
	trayMaxY := bodyTop - trayT*0.25
	trayY := trayMinY + opts.Open*(trayMaxY-trayMinY)

	// Central telescoping hydraulic lift column.
	colR := math.Max(0.08, math.Min(innerW, innerD)*0.09)
	mdrpAddCylinder(slots.deck, mdrpV(0, bodyBot+floorT, 0), mdrpV(0, trayY-trayT*0.5, 0), colR*1.25, colR, 14, true, true)
	mdrpAddCylinder(slots.aluminum, mdrpV(0, bodyBot+floorT+(trayY-bodyBot-floorT)*0.35, 0), mdrpV(0, trayY, 0), colR*0.75, colR*0.72, 14, true, true)

	// Lift tray deck + recessed copper induction pad + 4 centering alignment rails.
	mdrpAddBox(slots.deck, 0, trayY, 0, innerW*0.92, trayT, innerD*0.92)
	mdrpAddRing(slots.accent, 0, 0, trayY+trayT*0.5, trayY+trayT*0.5+0.016, math.Min(innerW, innerD)*0.18, math.Min(innerW, innerD)*0.29, 24)
	mdrpAddTargetH(slots.curb, 0, 0, trayY+trayT*0.5, math.Min(innerW, innerD)*0.36, 0.014)

	railH := math.Max(0.04, trayT*0.9)
	for _, sx := range []float64{-1.0, 1.0} {
		mdrpAddBox(slots.curb, sx*innerW*0.41, trayY+trayT*0.5+railH*0.5, 0, 0.04, railH, innerD*0.64)
		mdrpAddBox(slots.ledCyan, sx*innerW*0.385, trayY+trayT*0.5+railH*0.65, 0, 0.014, railH*0.35, innerD*0.52)
	}

	// 4. Hinged split clamshell roof doors (left -X, right +X).
	doorH := math.Max(0.10, h-bodyTop)
	doorHalfW := hw - 0.012
	openAng := opts.Open * (102.0 * math.Pi / 180.0)

	for _, side := range []float64{-1.0, 1.0} {
		hingeX := side * hw
		hingeY := bodyTop

		// Hinge barrels along the outer top edge.
		for _, hz := range []float64{-hd * 0.62, 0, hd * 0.62} {
			mdrpAddCylinder(slots.aluminum, mdrpV(hingeX, hingeY, hz-0.08), mdrpV(hingeX, hingeY, hz+0.08), 0.036, 0.036, 10, true, true)
		}

		// Local rotated frame for this clamshell leaf.
		// At openAng=0, inward points toward center (-side, 0, 0) and up points (0, 1, 0).
		// Opening rotates the leaf outward and upward around the Z-aligned hinge axis.
		inward := mdrpV(-side*math.Cos(openAng), math.Sin(openAng), 0).norm()
		leafUp := mdrpV(side*math.Sin(openAng), math.Cos(openAng), 0).norm()
		fwd := mdrpV(0, 0, 1)

		hingePos := mdrpV(hingeX, hingeY, 0)
		// Main outer armored shell of the door leaf.
		leafCenter := hingePos.add(inward.mul(doorHalfW * 0.5)).add(leafUp.mul(doorH * 0.5))
		mdrpAddOrientedBox(slots.composite, leafCenter, inward, leafUp, fwd, doorHalfW, doorH, d*0.99)
		// Inner dark steel structural liner.
		linerCenter := hingePos.add(inward.mul(doorHalfW * 0.5)).add(leafUp.mul(doorH * 0.14))
		mdrpAddOrientedBox(slots.deck, linerCenter, inward, leafUp, fwd, doorHalfW*0.92, doorH*0.24, d*0.90)
		// Hazard yellow seam lip along the meeting edge.
		lipCenter := hingePos.add(inward.mul(doorHalfW - 0.035)).add(leafUp.mul(doorH * 0.52))
		mdrpAddOrientedBox(slots.curb, lipCenter, inward, leafUp, fwd, 0.065, doorH*0.86, d*0.96)

		// Hydraulic door actuator strut connecting inner wall to leaf underside.
		wallAnchor := mdrpV(side*(hw-wallT*1.15), bodyBot+bodyH*0.65, hd*0.72)
		leafAnchor := hingePos.add(inward.mul(doorHalfW * 0.42)).add(leafUp.mul(doorH * 0.08)).add(fwd.mul(hd * 0.72))
		mdrpAddCylinder(slots.aluminum, wallAnchor, leafAnchor, 0.022, 0.018, 8, true, true)
		wallAnchorB := mdrpV(side*(hw-wallT*1.15), bodyBot+bodyH*0.65, -hd*0.72)
		leafAnchorB := hingePos.add(inward.mul(doorHalfW * 0.42)).add(leafUp.mul(doorH * 0.08)).sub(fwd.mul(hd * 0.72))
		mdrpAddCylinder(slots.aluminum, wallAnchorB, leafAnchorB, 0.022, 0.018, 8, true, true)
	}

	// 5. Four external corner status beacons on top of the enclosure rim.
	for _, sx := range []float64{-hw + 0.06, hw - 0.06} {
		for _, sz := range []float64{-hd - 0.04, hd + 0.04} {
			mdrpAddBox(slots.aluminum, sx, bodyTop-0.04, sz, 0.09, 0.06, 0.08)
			if sz > 0 {
				mdrpAddCylinder(slots.ledGreen, mdrpV(sx, bodyTop-0.01, sz), mdrpV(sx, bodyTop+0.065, sz), 0.032, 0.024, 10, true, true)
			} else {
				mdrpAddCylinder(slots.ledAmber, mdrpV(sx, bodyTop-0.01, sz), mdrpV(sx, bodyTop+0.065, sz), 0.032, 0.024, 10, true, true)
			}
		}
	}

	// 6. Side-mounted tilted solar trickle panel & compact telemetry antenna.
	solarX := hw + math.Max(0.32, w*0.16)
	solarZ := 0.0
	poleTop := bodyBot + bodyH*0.88
	mdrpAddCylinder(slots.aluminum, mdrpV(hw, bodyBot+bodyH*0.35, solarZ), mdrpV(solarX, bodyBot+bodyH*0.35, solarZ), 0.032, 0.032, 10, true, true)
	mdrpAddCylinder(slots.aluminum, mdrpV(solarX, 0, solarZ), mdrpV(solarX, poleTop, solarZ), 0.036, 0.032, 10, true, true)

	tilt := rng.rangeFloat(0.42, 0.58) // ~24-33 deg solar tilt
	panelUp := mdrpV(math.Sin(tilt), math.Cos(tilt), 0).norm()
	panelRight := mdrpV(math.Cos(tilt), -math.Sin(tilt), 0).norm()
	panelFwd := mdrpV(0, 0, 1)
	panelW := math.Max(0.55, w*0.26)
	panelD := math.Max(0.75, d*0.42)
	panelCenter := mdrpV(solarX, poleTop+0.04, solarZ)

	// Aluminum frame + dark photovoltaic glass face + grid bars.
	mdrpAddOrientedBox(slots.aluminum, panelCenter, panelRight, panelUp, panelFwd, panelW, 0.036, panelD)
	mdrpAddOrientedBox(slots.accent, panelCenter.add(panelUp.mul(0.012)), panelRight, panelUp, panelFwd, panelW*0.92, 0.020, panelD*0.92)
	for i := -1; i <= 1; i++ {
		divPos := panelCenter.add(panelUp.mul(0.022)).add(panelFwd.mul(float64(i) * panelD * 0.24))
		mdrpAddOrientedBox(slots.aluminum, divPos, panelRight, panelUp, panelFwd, panelW*0.92, 0.008, 0.012)
	}

	// Telemetry whip antenna on opposite (-X, -Z) corner.
	antX := -hw - 0.06
	antZ := -hd * 0.72
	mdrpAddCylinder(slots.composite, mdrpV(antX, bodyBot+bodyH*0.65, antZ), mdrpV(antX, bodyTop+0.06, antZ), 0.032, 0.024, 10, true, true)
	mdrpAddCylinder(slots.aluminum, mdrpV(antX, bodyTop+0.06, antZ), mdrpV(antX, bodyTop+0.68, antZ), 0.012, 0.006, 8, true, true)
	mdrpAddCylinder(slots.ledAmber, mdrpV(antX, bodyTop+0.68, antZ), mdrpV(antX, bodyTop+0.74, antZ), 0.016, 0.012, 8, true, true)
}

// mdrpBuildCargo builds a heavy industrial logistics cargo-drone helipad platform.
func mdrpBuildCargo(slots *mdrpSlots, opts mdrpOptions, rng *mdrpRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	hw, hd := w*0.5, d*0.5
	minSpan := math.Min(w, d)

	// 1. Corner foundation piers and structural steel underframe girders.
	pierW := math.Max(0.45, minSpan*0.14)
	pierH := h * 0.62
	deckBot := pierH
	deckT := h - deckBot
	for _, sx := range []float64{-hw + pierW*0.55, hw - pierW*0.55} {
		for _, sz := range []float64{-hd + pierW*0.55, hd - pierW*0.55} {
			mdrpAddTaperedBox(slots.composite, sx, sz, 0, pierH, pierW*1.08, pierW*1.08, pierW*0.94, pierW*0.94)
		}
	}

	// Perimeter underframe I-beams & cross girders.
	beamH := pierH * 0.52
	beamW := math.Max(0.14, minSpan*0.045)
	for _, sz := range []float64{-hd + pierW*0.55, 0, hd - pierW*0.55} {
		mdrpAddBox(slots.deck, 0, pierH-beamH*0.5, sz, w-pierW*0.4, beamH, beamW)
	}
	for _, sx := range []float64{-hw + pierW*0.55, 0, hw - pierW*0.55} {
		mdrpAddBox(slots.deck, sx, pierH-beamH*0.5, 0, beamW, beamH, d-pierW*0.4)
	}

	// 2. Grated steel deck: recessed composite sub-deck + structural steel grating ribs + central touchdown plate.
	mdrpAddBox(slots.composite, 0, deckBot+deckT*0.32, 0, w*0.96, deckT*0.64, d*0.96)

	// Longitudinal and transverse grating bars over the sub-deck.
	grateY := deckBot + deckT*0.80
	grateH := deckT * 0.36
	barPitch := math.Max(0.28, minSpan/14.0)
	barW := math.Max(0.032, barPitch*0.18)
	nX := int(math.Floor((w * 0.86) / barPitch))
	if nX < 4 {
		nX = 4
	}
	for i := 0; i <= nX; i++ {
		gx := -w*0.43 + (float64(i)/float64(nX))*(w*0.86)
		mdrpAddBox(slots.deck, gx, grateY, 0, barW, grateH, d*0.86)
	}
	nZ := int(math.Floor((d * 0.86) / barPitch))
	if nZ < 4 {
		nZ = 4
	}
	for i := 0; i <= nZ; i++ {
		gz := -d*0.43 + (float64(i)/float64(nZ))*(d*0.86)
		mdrpAddBox(slots.deck, 0, grateY, gz, w*0.86, grateH*0.75, barW)
	}

	// Solid reinforced central touchdown plate + aiming ring + bold H marking.
	plateW := minSpan * 0.56
	mdrpAddTaperedBox(slots.deck, 0, 0, deckBot+deckT*0.62, h+0.012, plateW*1.04, plateW*1.04, plateW, plateW)
	mdrpAddRing(slots.curb, 0, 0, h+0.012, h+0.032, plateW*0.37, plateW*0.44, 32)
	mdrpAddTargetH(slots.curb, 0, 0, h+0.012, plateW*0.54, 0.022)

	// 3. Hazard yellow perimeter curbing with drainage gaps & embedded LED approach strips.
	curbW := math.Max(0.16, minSpan*0.045)
	curbH := math.Max(0.08, h*0.24)
	curbY0 := h - 0.01
	curbY1 := h + curbH

	// Left & Right curbs (two segments each, leaving center drainage scupper)
	segLenZ := d*0.42 - curbW
	for _, sx := range []float64{-hw + curbW*0.5, hw - curbW*0.5} {
		for _, sideZ := range []float64{-1.0, 1.0} {
			cz := sideZ * (hd - curbW - segLenZ*0.5)
			mdrpAddTaperedBox(slots.curb, sx, cz, curbY0, curbY1, curbW, segLenZ, curbW*0.78, segLenZ*0.96)
			mdrpAddBox(slots.ledAmber, sx-math.Copysign(curbW*0.46, sx), h+curbH*0.42, cz, 0.018, curbH*0.28, segLenZ*0.68)
		}
	}
	// Front & Back curbs
	segLenX := w*0.42 - curbW
	for _, sz := range []float64{-hd + curbW*0.5, hd - curbW*0.5} {
		for _, sideX := range []float64{-1.0, 1.0} {
			cx := sideX * (hw - curbW - segLenX*0.5)
			mdrpAddTaperedBox(slots.curb, cx, sz, curbY0, curbY1, segLenX, curbW, segLenX*0.96, curbW*0.78)
			mdrpAddBox(slots.ledCyan, cx, h+curbH*0.42, sz-math.Copysign(curbW*0.46, sz), segLenX*0.68, curbH*0.28, 0.018)
		}
	}

	// Short industrial access ramp on the +Z center edge.
	rampW := math.Max(0.95, w*0.24)
	rampL := math.Max(0.65, h*1.65)
	rampSteps := 4
	for i := 0; i < rampSteps; i++ {
		t := float64(i) / float64(rampSteps)
		stepH := h * (1.0 - t)
		stepZ := hd + (float64(i)+0.5)*(rampL/float64(rampSteps))
		mdrpAddBox(slots.deck, 0, stepH*0.5, stepZ, rampW, stepH, rampL/float64(rampSteps)+0.01)
		mdrpAddBox(slots.curb, 0, stepH+0.01, stepZ, rampW*0.92, 0.016, 0.04)
	}

	// 4. Four corner floodlight stanchions aimed inward toward pad center.
	stanchionH := math.Max(1.65, minSpan*0.42)
	postR := math.Max(0.042, minSpan*0.012)
	for _, sx := range []float64{-1.0, 1.0} {
		for _, sz := range []float64{-1.0, 1.0} {
			px := sx * (hw - curbW*0.65)
			pz := sz * (hd - curbW*0.65)
			// Base flange + vertical stanchion mast + top crossbar.
			mdrpAddTaperedBox(slots.deck, px, pz, h, h+0.12, postR*4.5, postR*4.5, postR*3.2, postR*3.2)
			mdrpAddCylinder(slots.aluminum, mdrpV(px, h+0.12, pz), mdrpV(px, h+stanchionH, pz), postR*1.15, postR*0.85, 10, true, true)

			// Aim vector inward and slightly downward toward pad center.
			inDir := mdrpV(-sx, -0.35, -sz).norm()
			sideDir := mdrpV(0, 1, 0).cross(inDir).norm()
			headUp := inDir.cross(sideDir).norm()

			headCenter := mdrpV(px, h+stanchionH-0.06, pz)
			// Twin floodlight crossbar + housings + emissive faces.
			mdrpAddOrientedBox(slots.deck, headCenter, sideDir, mdrpV(0, 1, 0), inDir, 0.42, 0.05, 0.05)
			for _, offset := range []float64{-0.14, 0.14} {
				lampPos := headCenter.add(sideDir.mul(offset)).add(inDir.mul(0.06))
				mdrpAddOrientedBox(slots.composite, lampPos, sideDir, headUp, inDir, 0.16, 0.11, 0.10)
				mdrpAddOrientedBox(slots.ledCyan, lampPos.add(inDir.mul(0.052)), sideDir, headUp, inDir, 0.13, 0.08, 0.018)
			}

			// Top obstruction beacon on each stanchion.
			mdrpAddCylinder(slots.ledAmber, mdrpV(px, h+stanchionH, pz), mdrpV(px, h+stanchionH+0.09, pz), postR*1.1, postR*0.75, 10, true, true)
		}
	}

	// 5. Eight heavy tie-down cleats arranged symmetrically around the deck perimeter.
	cleatOffsets := [][2]float64{
		{-hw * 0.72, -hd * 0.78},
		{hw * 0.72, -hd * 0.78},
		{-hw * 0.72, hd * 0.78},
		{hw * 0.72, hd * 0.78},
		{-hw * 0.78, -hd * 0.30},
		{-hw * 0.78, hd * 0.30},
		{hw * 0.78, -hd * 0.30},
		{hw * 0.78, hd * 0.30},
	}
	for _, pt := range cleatOffsets {
		cx, cz := pt[0], pt[1]
		yaw := rng.rangeFloat(-0.08, 0.08)
		rAxis := mdrpV(math.Cos(yaw), 0, math.Sin(yaw))
		fAxis := mdrpV(-math.Sin(yaw), 0, math.Cos(yaw))
		mdrpAddOrientedBox(slots.deck, mdrpV(cx, h+0.02, cz), rAxis, mdrpV(0, 1, 0), fAxis, 0.18, 0.036, 0.12)
		mdrpAddCylinder(slots.aluminum, mdrpV(cx, h+0.035, cz), mdrpV(cx, h+0.11, cz), 0.026, 0.026, 8, true, true)
		mdrpAddOrientedBox(slots.aluminum, mdrpV(cx, h+0.115, cz), rAxis, mdrpV(0, 1, 0), fAxis, 0.22, 0.032, 0.042)
	}

	// 6. Side-mounted industrial control kiosk on the +X edge.
	kioskW := math.Max(0.58, minSpan*0.14)
	kioskD := math.Max(0.74, minSpan*0.18)
	kioskH := math.Max(1.38, h*2.8)
	kioskX := hw + kioskW*0.72
	kioskZ := -hd * 0.32

	// Conduit bridge from platform underframe to kiosk.
	mdrpAddBox(slots.deck, (hw+kioskX)*0.5, pierH*0.5, kioskZ, kioskX-hw+0.1, pierH*0.45, kioskD*0.32)

	// Kiosk plinth, cabinet body, rain hood, angled display console, and radio mast.
	mdrpAddBox(slots.deck, kioskX, 0.08, kioskZ, kioskW*1.12, 0.16, kioskD*1.12)
	mdrpAddBox(slots.composite, kioskX, 0.16+kioskH*0.46, kioskZ, kioskW, kioskH*0.92, kioskD)
	// Protective overhead rain hood overhanging the -X operator face.
	mdrpAddBox(slots.curb, kioskX-kioskW*0.14, 0.16+kioskH*0.94, kioskZ, kioskW*1.28, 0.08, kioskD*1.06)

	// Operator console shelf + telemetry screen + emergency-stop button (facing -X).
	mdrpAddBox(slots.aluminum, kioskX-kioskW*0.58, 0.16+kioskH*0.52, kioskZ, kioskW*0.24, 0.07, kioskD*0.86)
	mdrpAddBox(slots.ledGreen, kioskX-kioskW*0.505, 0.16+kioskH*0.72, kioskZ-kioskD*0.08, 0.022, kioskH*0.20, kioskD*0.46)
	mdrpAddCylinder(slots.ledAmber, mdrpV(kioskX-kioskW*0.58, 0.16+kioskH*0.555, kioskZ+kioskD*0.28), mdrpV(kioskX-kioskW*0.58, 0.16+kioskH*0.605, kioskZ+kioskD*0.28), 0.036, 0.032, 10, true, true)

	// Kiosk side radio mast.
	radioX := kioskX + kioskW*0.34
	radioZ := kioskZ - kioskD*0.34
	radioTop := 0.16 + kioskH + 0.92
	mdrpAddCylinder(slots.aluminum, mdrpV(radioX, 0.16+kioskH*0.88, radioZ), mdrpV(radioX, radioTop, radioZ), 0.022, 0.014, 8, true, true)
	mdrpAddCylinder(slots.ledAmber, mdrpV(radioX, radioTop, radioZ), mdrpV(radioX, radioTop+0.07, radioZ), 0.024, 0.018, 8, true, true)
}

func mdrpCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 || math.IsInf(v[i], 0) || math.IsNaN(v[i]) {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return out
}

// mdrpBuild constructs the procedural drone pad scene model and returns its report.
func mdrpBuild(opts mdrpOptions) (*scenemodel.Built, mdrpReport, error) {
	slots := mdrpNewSlots()
	rng := mdrpNewRNG(opts.Seed)

	switch opts.Style {
	case "charging":
		mdrpBuildCharging(slots, opts, rng)
	case "nest":
		mdrpBuildNest(slots, opts, rng)
	case "cargo":
		mdrpBuildCargo(slots, opts, rng)
	default:
		return nil, mdrpReport{}, fmt.Errorf("gen mesh dronepad: unsupported style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := float32(math.Inf(1))
	for _, sub := range slots.all() {
		for _, p := range sub.positions {
			if p.Y < minY {
				minY = p.Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && minY != 0 {
		for _, sub := range slots.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	mats := mdrpMaterials(opts.Style, opts.Lights)
	parts := make([]scenemodel.Part, 0, len(slots.all()))
	matNames := make([]string, 0, len(slots.all()))
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sub := range slots.all() {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := mats[sub.name]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sub.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dronepad")
	if err := root.AddChild(node); err != nil {
		return nil, mdrpReport{}, fmt.Errorf("gen mesh dronepad: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dronepad": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dronepad",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mdrpReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Open:        opts.Open,
		Lights:      opts.Lights,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mdrpCleanVec3(bMin),
		BoundsMax:   mdrpCleanVec3(bMax),
	}
	return built, rep, nil
}

// mdrpWriteGLB generates a procedural drone landing pad GLB and writes it to outPath.
func mdrpWriteGLB(outPath string, opts mdrpOptions) (mdrpReport, error) {
	built, rep, err := mdrpBuild(opts)
	if err != nil {
		return mdrpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdrpReport{}, fmt.Errorf("gen mesh dronepad: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdrpReport{}, fmt.Errorf("gen mesh dronepad: mkdir: %w", err)
	}
	if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
		return mdrpReport{}, fmt.Errorf("gen mesh dronepad: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}
