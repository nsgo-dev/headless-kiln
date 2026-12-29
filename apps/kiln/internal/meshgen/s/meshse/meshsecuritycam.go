package meshse

import (
	"errors"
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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	msccmDefaultStyle    = "bullet"
	msccmDefaultMaterial = "auto"
	msccmDefaultScale    = 1.0
	msccmDefaultWidth    = 0.24
	msccmDefaultDepth    = 0.42
	msccmDefaultHeight   = 0.26
	msccmDefaultYaw      = 0.0
	msccmDefaultPitch    = -18.0
	msccmDefaultLit      = true
	msccmDefaultSeed     = int64(1)

	msccmMinScale = 0.1
	msccmMaxScale = 20.0
	msccmMinDim   = 0.05
	msccmMaxDim   = 5.0
	msccmMinYaw   = -180.0
	msccmMaxYaw   = 180.0
	msccmMinPitch = -90.0
	msccmMaxPitch = 90.0
	msccmBaseW    = 0.24
	msccmBaseD    = 0.42
	msccmBaseH    = 0.26
)

var MeshsecuritycamCommand = &clikit.Command{
	Name:    "meshsecuritycam",
	Summary: "Generate procedural wall and ceiling security CCTV camera GLBs (bullet, dome, cyber)",
	Define:  msccmDefine,
}

type msccmOptions struct {
	Style    string
	Material string
	Scale    float64
	Width    float64
	Depth    float64
	Height   float64
	Yaw      float64
	Pitch    float64
	Lit      bool
	Seed     int64
}

type msccmReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Scale       float64    `json:"scale"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Yaw         float64    `json:"yaw"`
	Pitch       float64    `json:"pitch"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msccmResult struct {
	clikit.Result
	msccmReport
}

func msccmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		scale    float64
		width    float64
		depth    float64
		height   float64
		yaw      float64
		pitch    float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msccmDefaultStyle, "camera `style`: bullet, dome, or cyber")
	fs.StringVar(&material, "material", msccmDefaultMaterial, "surface `material` preset: auto, white, charcoal, industrial, tactical, or cyber")
	fs.Float64Var(&scale, "scale", msccmDefaultScale, "uniform `scale` multiplier (0.1..20)")
	fs.Float64Var(&width, "width", msccmDefaultWidth, "camera assembly `width` in meters (0.05..5)")
	fs.Float64Var(&depth, "depth", msccmDefaultDepth, "camera assembly `depth` in meters (0.05..5)")
	fs.Float64Var(&height, "height", msccmDefaultHeight, "camera assembly `height` in meters (0.05..5)")
	fs.Float64Var(&yaw, "yaw", msccmDefaultYaw, "camera head pan `yaw` angle in degrees (-180..180)")
	fs.Float64Var(&pitch, "pitch", msccmDefaultPitch, "camera head tilt `pitch` angle in degrees (-90..90)")
	fs.BoolVar(&lit, "lit", msccmDefaultLit, "enable glowing red recording tally LED, infrared LED ring, and status indicators")
	fs.Int64Var(&seed, "seed", msccmDefaultSeed, "deterministic PRNG `seed` for conduit drape, fastener orientation, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh securitycam takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh securitycam needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "bullet", "dome", "cyber":
		default:
			return clikit.Usagef("-style must be bullet, dome, or cyber, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "auto", "white", "charcoal", "industrial", "tactical", "cyber":
		default:
			return clikit.Usagef("-material must be auto, white, charcoal, industrial, tactical, or cyber, got %q", material)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < msccmMinScale || scale > msccmMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.0f], got %v", msccmMinScale, msccmMaxScale, scale)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < msccmMinDim || width > msccmMaxDim {
			return clikit.Usagef("-width must be finite and in [%.2f, %.0f], got %v", msccmMinDim, msccmMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msccmMinDim || depth > msccmMaxDim {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.0f], got %v", msccmMinDim, msccmMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < msccmMinDim || height > msccmMaxDim {
			return clikit.Usagef("-height must be finite and in [%.2f, %.0f], got %v", msccmMinDim, msccmMaxDim, height)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < msccmMinYaw || yaw > msccmMaxYaw {
			return clikit.Usagef("-yaw must be finite and in [%.0f, %.0f], got %v", msccmMinYaw, msccmMaxYaw, yaw)
		}
		if math.IsNaN(pitch) || math.IsInf(pitch, 0) || pitch < msccmMinPitch || pitch > msccmMaxPitch {
			return clikit.Usagef("-pitch must be finite and in [%.0f, %.0f], got %v", msccmMinPitch, msccmMaxPitch, pitch)
		}

		opts := msccmOptions{
			Style:    style,
			Material: material,
			Scale:    scale,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Yaw:      yaw,
			Pitch:    pitch,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := msccmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msccmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsecuritycam"},
			msccmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, yaw=%.1f, pitch=%.1f, lit=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Yaw, rep.Pitch, rep.Lit, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// Deterministic xorshift64* PRNG.
type msccmRNG struct {
	state uint64
}

func msccmNewRNG(seed int64) *msccmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msccmRNG{state: s}
}

func (r *msccmRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msccmRNG) nextFloat() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msccmRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextFloat()
}

type msccmVec3 struct {
	x, y, z float64
}

func msccmAdd(a, b msccmVec3) msccmVec3 { return msccmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msccmSub(a, b msccmVec3) msccmVec3 { return msccmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msccmScale(a msccmVec3, s float64) msccmVec3 {
	return msccmVec3{a.x * s, a.y * s, a.z * s}
}
func msccmDot(a, b msccmVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func msccmCross(a, b msccmVec3) msccmVec3 {
	return msccmVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func msccmLen(a msccmVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func msccmNorm(a msccmVec3) msccmVec3 {
	l := msccmLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return msccmVec3{0, 1, 0}
	}
	return msccmVec3{a.x / l, a.y / l, a.z / l}
}

func msccmOrthoBasis(axis msccmVec3) (msccmVec3, msccmVec3, msccmVec3) {
	n := msccmNorm(axis)
	ref := msccmVec3{0, 1, 0}
	if math.Abs(msccmDot(n, ref)) > 0.92 {
		ref = msccmVec3{1, 0, 0}
	}
	u := msccmNorm(msccmCross(ref, n))
	v := msccmNorm(msccmCross(n, u))
	return u, v, n
}

func msccmSRGB(r, g, b float64) [3]float64 {
	toLin := func(c float64) float64 {
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return [3]float64{toLin(r), toLin(g), toLin(b)}
}

// Rigid transform for articulating the camera head around its pivot.
type msccmXform struct {
	pivot    msccmVec3
	yawRad   float64
	pitchRad float64
}

func msccmIdentityXform() msccmXform {
	return msccmXform{}
}

func (xf msccmXform) applyDir(v msccmVec3) msccmVec3 {
	// Pitch around X: positive pitch tilts +Z upward (+Y).
	cp, sp := math.Cos(-xf.pitchRad), math.Sin(-xf.pitchRad)
	y1 := v.y*cp - v.z*sp
	z1 := v.y*sp + v.z*cp
	x1 := v.x

	// Yaw around Y: positive yaw pans +Z toward +X.
	cy, sy := math.Cos(xf.yawRad), math.Sin(xf.yawRad)
	x2 := x1*cy + z1*sy
	z2 := -x1*sy + z1*cy
	return msccmVec3{x2, y1, z2}
}

func (xf msccmXform) applyPoint(p msccmVec3) msccmVec3 {
	return msccmAdd(xf.pivot, xf.applyDir(p))
}

type msccmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msccmSubmesh) addVertex(p, n msccmVec3, u, v float64) uint32 {
	nn := msccmNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msccmSubmesh) addQuad(a, b, c, d msccmVec3, u0, v0, u1, v1 float64) {
	n := msccmNorm(msccmCross(msccmSub(b, a), msccmSub(c, a)))
	ia := s.addVertex(a, n, u0, v0)
	ib := s.addVertex(b, n, u1, v0)
	ic := s.addVertex(c, n, u1, v1)
	id := s.addVertex(d, n, u0, v1)
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

func (s *msccmSubmesh) addQuadSmooth(a, b, c, d, na, nb, nc, nd msccmVec3, u0, v0, u1, v1 float64) {
	ia := s.addVertex(a, na, u0, v0)
	ib := s.addVertex(b, nb, u1, v0)
	ic := s.addVertex(c, nc, u1, v1)
	id := s.addVertex(d, nd, u0, v1)
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

// Geometry builder holding named material submeshes and an active rigid transform.
type msccmBuilder struct {
	order []string
	subs  map[string]*msccmSubmesh
	xf    msccmXform
}

func msccmNewBuilder() *msccmBuilder {
	return &msccmBuilder{
		subs: make(map[string]*msccmSubmesh),
	}
}

func (b *msccmBuilder) sub(mat string) *msccmSubmesh {
	s, ok := b.subs[mat]
	if !ok {
		s = &msccmSubmesh{}
		b.subs[mat] = s
		b.order = append(b.order, mat)
	}
	return s
}

func (b *msccmBuilder) pt(p msccmVec3) msccmVec3 {
	return b.xf.applyPoint(p)
}

func (b *msccmBuilder) dir(d msccmVec3) msccmVec3 {
	return b.xf.applyDir(d)
}

func (b *msccmBuilder) addBox(mat string, center, size msccmVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	c := center
	p000 := b.pt(msccmVec3{c.x - hx, c.y - hy, c.z - hz})
	p100 := b.pt(msccmVec3{c.x + hx, c.y - hy, c.z - hz})
	p110 := b.pt(msccmVec3{c.x + hx, c.y + hy, c.z - hz})
	p010 := b.pt(msccmVec3{c.x - hx, c.y + hy, c.z - hz})
	p001 := b.pt(msccmVec3{c.x - hx, c.y - hy, c.z + hz})
	p101 := b.pt(msccmVec3{c.x + hx, c.y - hy, c.z + hz})
	p111 := b.pt(msccmVec3{c.x + hx, c.y + hy, c.z + hz})
	p011 := b.pt(msccmVec3{c.x - hx, c.y + hy, c.z + hz})

	s := b.sub(mat)
	s.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	s.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	s.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	s.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	s.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	s.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

// addTaperedBox creates a frustum box between z0 (with w0, h0) and z1 (with w1, h1), centered at (cx, cy).
func (b *msccmBuilder) addTaperedBoxZ(mat string, cx, cy, z0, z1, w0, h0, w1, h1 float64) {
	if math.Abs(z1-z0) < 1e-6 {
		return
	}
	if z1 < z0 {
		z0, z1 = z1, z0
		w0, w1 = w1, w0
		h0, h1 = h1, h0
	}
	hw0, hh0 := w0*0.5, h0*0.5
	hw1, hh1 := w1*0.5, h1*0.5

	p000 := b.pt(msccmVec3{cx - hw0, cy - hh0, z0})
	p100 := b.pt(msccmVec3{cx + hw0, cy - hh0, z0})
	p110 := b.pt(msccmVec3{cx + hw0, cy + hh0, z0})
	p010 := b.pt(msccmVec3{cx - hw0, cy + hh0, z0})

	p001 := b.pt(msccmVec3{cx - hw1, cy - hh1, z1})
	p101 := b.pt(msccmVec3{cx + hw1, cy - hh1, z1})
	p111 := b.pt(msccmVec3{cx + hw1, cy + hh1, z1})
	p011 := b.pt(msccmVec3{cx - hw1, cy + hh1, z1})

	s := b.sub(mat)
	s.addQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	s.addQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	s.addQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	s.addQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	s.addQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	s.addQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

// addFrustum builds a smooth cylinder/frustum between p0 and p1 with optional end caps.
func (b *msccmBuilder) addFrustum(mat string, p0, p1 msccmVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := msccmSub(p1, p0)
	length := msccmLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, n := msccmOrthoBasis(axis)
	dr := r0 - r1
	s := b.sub(mat)

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := msccmAdd(msccmScale(u, c0), msccmScale(v, s0))
		rad1 := msccmAdd(msccmScale(u, c1), msccmScale(v, s1))

		q00 := b.pt(msccmAdd(p0, msccmScale(rad0, r0)))
		q10 := b.pt(msccmAdd(p0, msccmScale(rad1, r0)))
		q11 := b.pt(msccmAdd(p1, msccmScale(rad1, r1)))
		q01 := b.pt(msccmAdd(p1, msccmScale(rad0, r1)))

		sn0 := b.dir(msccmNorm(msccmAdd(msccmScale(rad0, length), msccmScale(n, dr))))
		sn1 := b.dir(msccmNorm(msccmAdd(msccmScale(rad1, length), msccmScale(n, dr))))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuadSmooth(q00, q10, q11, q01, sn0, sn1, sn1, sn0, u0, 0, u1, 1)
	}

	if cap0 && r0 > 1e-6 {
		cn := b.dir(msccmScale(n, -1))
		ctr := s.addVertex(b.pt(p0), cn, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, sn := math.Cos(a), math.Sin(a)
			rad := msccmAdd(msccmScale(u, c), msccmScale(v, sn))
			ring[i] = s.addVertex(b.pt(msccmAdd(p0, msccmScale(rad, r0))), cn, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, ctr, ring[next], ring[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		cn := b.dir(n)
		ctr := s.addVertex(b.pt(p1), cn, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, sn := math.Cos(a), math.Sin(a)
			rad := msccmAdd(msccmScale(u, c), msccmScale(v, sn))
			ring[i] = s.addVertex(b.pt(msccmAdd(p1, msccmScale(rad, r1))), cn, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, ctr, ring[i], ring[next])
		}
	}
}

// addRing builds a hollow cylindrical ring/bezel along axis p0->p1 with inner and outer radii.
func (b *msccmBuilder) addRing(mat string, p0, p1 msccmVec3, rIn, rOut float64, segs int) {
	axis := msccmSub(p1, p0)
	if msccmLen(axis) < 1e-6 || rOut <= rIn+1e-6 || segs < 3 {
		return
	}
	u, v, n := msccmOrthoBasis(axis)
	s := b.sub(mat)
	nNeg := b.dir(msccmScale(n, -1))
	nPos := b.dir(n)

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := msccmAdd(msccmScale(u, c0), msccmScale(v, s0))
		rad1 := msccmAdd(msccmScale(u, c1), msccmScale(v, s1))

		o00 := b.pt(msccmAdd(p0, msccmScale(rad0, rOut)))
		o10 := b.pt(msccmAdd(p0, msccmScale(rad1, rOut)))
		o11 := b.pt(msccmAdd(p1, msccmScale(rad1, rOut)))
		o01 := b.pt(msccmAdd(p1, msccmScale(rad0, rOut)))

		i00 := b.pt(msccmAdd(p0, msccmScale(rad0, rIn)))
		i10 := b.pt(msccmAdd(p0, msccmScale(rad1, rIn)))
		i11 := b.pt(msccmAdd(p1, msccmScale(rad1, rIn)))
		i01 := b.pt(msccmAdd(p1, msccmScale(rad0, rIn)))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		no0, no1 := b.dir(rad0), b.dir(rad1)
		ni0, ni1 := b.dir(msccmScale(rad0, -1)), b.dir(msccmScale(rad1, -1))

		// Outer wall
		s.addQuadSmooth(o00, o10, o11, o01, no0, no1, no1, no0, u0, 0, u1, 1)
		// Inner wall
		s.addQuadSmooth(i10, i00, i01, i11, ni1, ni0, ni0, ni1, u0, 0, u1, 1)
		// Front cap (p1)
		s.addQuadSmooth(i01, o01, o11, i11, nPos, nPos, nPos, nPos, u0, 0, u1, 1)
		// Back cap (p0)
		s.addQuadSmooth(o00, i00, i10, o10, nNeg, nNeg, nNeg, nNeg, u0, 0, u1, 1)
	}
}

// addSpherePart builds a full or partial UV sphere (phi in [phi0, phi1], 0 = +Y pole, pi = -Y pole).
func (b *msccmBuilder) addSpherePart(mat string, center msccmVec3, rx, ry, rz float64, phi0, phi1 float64, rings, segs int) {
	if rings < 2 || segs < 4 {
		return
	}
	s := b.sub(mat)
	for r := 0; r < rings; r++ {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		p0 := phi0 + (phi1-phi0)*t0
		p1 := phi0 + (phi1-phi0)*t1
		sp0, cp0 := math.Sin(p0), math.Cos(p0)
		sp1, cp1 := math.Sin(p1), math.Cos(p1)

		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			th0 := 2 * math.Pi * u0
			th1 := 2 * math.Pi * u1
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			d00 := msccmVec3{sp0 * ct0, cp0, sp0 * st0}
			d10 := msccmVec3{sp0 * ct1, cp0, sp0 * st1}
			d11 := msccmVec3{sp1 * ct1, cp1, sp1 * st1}
			d01 := msccmVec3{sp1 * ct0, cp1, sp1 * st0}

			pt := func(d msccmVec3) msccmVec3 {
				return b.pt(msccmVec3{center.x + d.x*rx, center.y + d.y*ry, center.z + d.z*rz})
			}
			nm := func(d msccmVec3) msccmVec3 {
				return b.dir(msccmNorm(msccmVec3{d.x / rx, d.y / ry, d.z / rz}))
			}

			// Avoid degenerate triangles at exact poles.
			if sp0 < 1e-5 {
				ia := s.addVertex(pt(d00), nm(d00), u0, t0)
				ib := s.addVertex(pt(d01), nm(d01), u0, t1)
				ic := s.addVertex(pt(d11), nm(d11), u1, t1)
				s.indices = append(s.indices, ia, ic, ib)
			} else if sp1 < 1e-5 {
				ia := s.addVertex(pt(d00), nm(d00), u0, t0)
				ib := s.addVertex(pt(d10), nm(d10), u1, t0)
				ic := s.addVertex(pt(d01), nm(d01), u0, t1)
				s.indices = append(s.indices, ia, ib, ic)
			} else {
				s.addQuadSmooth(pt(d00), pt(d10), pt(d11), pt(d01),
					nm(d00), nm(d10), nm(d11), nm(d01), u0, t0, u1, t1)
			}
		}
	}
}

// addLensCapZ builds a subtle convex spherical optical lens cap facing +Z.
func (b *msccmBuilder) addLensCapZ(mat string, center msccmVec3, radius, bulge float64, rings, segs int) {
	if radius <= 1e-6 || rings < 2 || segs < 6 {
		return
	}
	s := b.sub(mat)
	for r := 0; r < rings; r++ {
		f0 := float64(r) / float64(rings)
		f1 := float64(r+1) / float64(rings)
		rad0 := radius * f0
		rad1 := radius * f1
		z0 := bulge * (1.0 - f0*f0)
		z1 := bulge * (1.0 - f1*f1)
		slope0 := 2.0 * bulge * f0 / radius
		slope1 := 2.0 * bulge * f1 / radius

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := b.pt(msccmVec3{center.x + rad0*c0, center.y + rad0*s0, center.z + z0})
			p10 := b.pt(msccmVec3{center.x + rad0*c1, center.y + rad0*s1, center.z + z0})
			p11 := b.pt(msccmVec3{center.x + rad1*c1, center.y + rad1*s1, center.z + z1})
			p01 := b.pt(msccmVec3{center.x + rad1*c0, center.y + rad1*s0, center.z + z1})

			n00 := b.dir(msccmNorm(msccmVec3{c0 * slope0, s0 * slope0, 1}))
			n10 := b.dir(msccmNorm(msccmVec3{c1 * slope0, s1 * slope0, 1}))
			n11 := b.dir(msccmNorm(msccmVec3{c1 * slope1, s1 * slope1, 1}))
			n01 := b.dir(msccmNorm(msccmVec3{c0 * slope1, s0 * slope1, 1}))

			if r == 0 {
				ia := s.addVertex(p00, n00, 0.5, 0.5)
				ib := s.addVertex(p01, n01, 0.5+0.5*f1*c0, 0.5+0.5*f1*s0)
				ic := s.addVertex(p11, n11, 0.5+0.5*f1*c1, 0.5+0.5*f1*s1)
				s.indices = append(s.indices, ia, ib, ic)
			} else {
				s.addQuadSmooth(p00, p01, p11, p10, n00, n01, n11, n10,
					0.5+0.5*f0*c0, 0.5+0.5*f0*s0, 0.5+0.5*f1*c1, 0.5+0.5*f1*s1)
			}
		}
	}
}

// addTube sweeps a circular tube along a polyline, optionally corrugated for armored conduit.
func (b *msccmBuilder) addTube(mat string, pts []msccmVec3, radius float64, segs int, corrugated bool) {
	if len(pts) < 2 || radius <= 1e-6 || segs < 4 {
		return
	}
	s := b.sub(mat)
	nPts := len(pts)
	tangents := make([]msccmVec3, nPts)
	for i := 0; i < nPts; i++ {
		if i == 0 {
			tangents[i] = msccmNorm(msccmSub(pts[1], pts[0]))
		} else if i == nPts-1 {
			tangents[i] = msccmNorm(msccmSub(pts[nPts-1], pts[nPts-2]))
		} else {
			tangents[i] = msccmNorm(msccmSub(pts[i+1], pts[i-1]))
		}
	}

	u, v, _ := msccmOrthoBasis(tangents[0])
	rings := make([][]msccmVec3, nPts)
	norms := make([][]msccmVec3, nPts)

	for i := 0; i < nPts; i++ {
		t := tangents[i]
		// Parallel transport frame
		if i > 0 {
			u = msccmSub(u, msccmScale(t, msccmDot(u, t)))
			if msccmLen(u) < 1e-5 {
				u, v, _ = msccmOrthoBasis(t)
			} else {
				u = msccmNorm(u)
				v = msccmNorm(msccmCross(t, u))
			}
		}
		rad := radius
		if corrugated && i > 0 && i < nPts-1 {
			if i%2 == 0 {
				rad = radius * 1.14
			} else {
				rad = radius * 0.90
			}
		}
		rings[i] = make([]msccmVec3, segs)
		norms[i] = make([]msccmVec3, segs)
		for j := 0; j < segs; j++ {
			a := 2 * math.Pi * float64(j) / float64(segs)
			d := msccmAdd(msccmScale(u, math.Cos(a)), msccmScale(v, math.Sin(a)))
			rings[i][j] = b.pt(msccmAdd(pts[i], msccmScale(d, rad)))
			norms[i][j] = b.dir(d)
		}
	}

	for i := 0; i < nPts-1; i++ {
		v0 := float64(i) / float64(nPts-1)
		v1 := float64(i+1) / float64(nPts-1)
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			s.addQuadSmooth(
				rings[i][j], rings[i][jn], rings[i+1][jn], rings[i+1][j],
				norms[i][j], norms[i][jn], norms[i+1][jn], norms[i+1][j],
				u0, v0, u1, v1,
			)
		}
	}

	// End caps
	b.addFrustum(mat, pts[0], msccmAdd(pts[0], msccmScale(tangents[0], 0.0005)), radius, radius, segs, true, false)
	b.addFrustum(mat, msccmSub(pts[nPts-1], msccmScale(tangents[nPts-1], 0.0005)), pts[nPts-1], radius, radius, segs, false, true)
}

// addSunshieldZ builds a curved overarching sunshield hood along Z with thickness.
func (b *msccmBuilder) addSunshieldZ(outerMat, innerMat string, centerXY msccmVec3, z0, z1, rIn, rOut, angleHalf float64, segs int) {
	if z1 <= z0 || rOut <= rIn || segs < 4 {
		return
	}
	sOut := b.sub(outerMat)
	sIn := b.sub(innerMat)

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := math.Pi*0.5 - angleHalf + 2*angleHalf*t0
		a1 := math.Pi*0.5 - angleHalf + 2*angleHalf*t1

		// Slight forward peak at the top of the hood (rain visor).
		peak0 := 0.022 * math.Pow(math.Max(0, math.Sin(a0)), 1.5)
		peak1 := 0.022 * math.Pow(math.Max(0, math.Sin(a1)), 1.5)

		d0 := msccmVec3{math.Cos(a0), math.Sin(a0), 0}
		d1 := msccmVec3{math.Cos(a1), math.Sin(a1), 0}

		o00 := b.pt(msccmVec3{centerXY.x + d0.x*rOut, centerXY.y + d0.y*rOut, z0})
		o10 := b.pt(msccmVec3{centerXY.x + d1.x*rOut, centerXY.y + d1.y*rOut, z0})
		o11 := b.pt(msccmVec3{centerXY.x + d1.x*rOut, centerXY.y + d1.y*rOut, z1 + peak1})
		o01 := b.pt(msccmVec3{centerXY.x + d0.x*rOut, centerXY.y + d0.y*rOut, z1 + peak0})

		i00 := b.pt(msccmVec3{centerXY.x + d0.x*rIn, centerXY.y + d0.y*rIn, z0})
		i10 := b.pt(msccmVec3{centerXY.x + d1.x*rIn, centerXY.y + d1.y*rIn, z0})
		i11 := b.pt(msccmVec3{centerXY.x + d1.x*rIn, centerXY.y + d1.y*rIn, z1 + peak1})
		i01 := b.pt(msccmVec3{centerXY.x + d0.x*rIn, centerXY.y + d0.y*rIn, z1 + peak0})

		no0, no1 := b.dir(d0), b.dir(d1)
		ni0, ni1 := b.dir(msccmScale(d0, -1)), b.dir(msccmScale(d1, -1))

		// Outer hood shell
		sOut.addQuadSmooth(o00, o10, o11, o01, no0, no1, no1, no0, t0, 0, t1, 1)
		// Inner anti-glare underside
		sIn.addQuadSmooth(i10, i00, i01, i11, ni1, ni0, ni0, ni1, t0, 0, t1, 1)
		// Front rim
		sOut.addQuad(i01, o01, o11, i11, t0, 0, t1, 1)
		// Rear rim
		sOut.addQuad(o00, i00, i10, o10, t0, 0, t1, 1)

		// Side edge caps
		if i == 0 {
			sOut.addQuad(i00, o00, o01, i01, 0, 0, 1, 1)
		}
		if i == segs-1 {
			sOut.addQuad(o10, i10, i11, o11, 0, 0, 1, 1)
		}
	}
}

// addHexBolt places a stainless hex-head bolt with washer along axis p0 -> p1.
func (b *msccmBuilder) addHexBolt(boltMat, washerMat string, p0, axis msccmVec3, radius, headH float64) {
	n := msccmNorm(axis)
	pWasherEnd := msccmAdd(p0, msccmScale(n, headH*0.28))
	pHeadEnd := msccmAdd(pWasherEnd, msccmScale(n, headH))
	b.addFrustum(washerMat, p0, pWasherEnd, radius*1.32, radius*1.32, 12, false, true)
	b.addFrustum(boltMat, pWasherEnd, pHeadEnd, radius, radius*0.96, 6, false, true)
}

// addConduitPigtail builds a corrugated armored power conduit with waterproof coupler plug.
func (b *msccmBuilder) addConduitPigtail(pts []msccmVec3, radius float64) {
	if len(pts) < 2 {
		return
	}
	// Strain-relief rubber boot at start
	d0 := msccmNorm(msccmSub(pts[1], pts[0]))
	b.addFrustum("cam_rubber", pts[0], msccmAdd(pts[0], msccmScale(d0, radius*2.4)), radius*1.55, radius*1.2, 12, true, true)
	// Corrugated armored conduit
	b.addTube("cam_conduit", pts, radius, 10, true)
	// Waterproof RJ45/DC bayonet connector hood at tail end
	end := pts[len(pts)-1]
	dEnd := msccmNorm(msccmSub(end, pts[len(pts)-2]))
	p1 := msccmAdd(end, msccmScale(dEnd, radius*1.8))
	p2 := msccmAdd(p1, msccmScale(dEnd, radius*3.0))
	p3 := msccmAdd(p2, msccmScale(dEnd, radius*1.2))
	b.addFrustum("cam_rubber", end, p1, radius*1.25, radius*1.55, 12, true, true)
	b.addFrustum("cam_dark_metal", p1, p2, radius*1.60, radius*1.60, 12, true, true)
	b.addFrustum("cam_chrome", p2, p3, radius*1.25, radius*1.05, 12, false, true)
}

// addMultiElementLens builds a recessed multi-element camera lens, IR LED ring, and tally LED facing +Z.
func (b *msccmBuilder) addMultiElementLens(center msccmVec3, outerR, lensR float64, irCount int, withTally bool, tallyOffset msccmVec3) {
	z := center.z
	// Outer beveled bezel ring
	b.addRing("cam_dark_metal",
		msccmVec3{center.x, center.y, z - 0.010},
		msccmVec3{center.x, center.y, z + 0.005},
		outerR*0.82, outerR, 28)
	// Weatherproof rubber seal ring
	b.addRing("cam_rubber",
		msccmVec3{center.x, center.y, z - 0.004},
		msccmVec3{center.x, center.y, z + 0.002},
		outerR*0.80, outerR*0.85, 24)
	// Dark interior optical baffle plate
	b.addFrustum("cam_dark_metal",
		msccmVec3{center.x, center.y, z - 0.012},
		msccmVec3{center.x, center.y, z - 0.007},
		outerR*0.84, outerR*0.84, 24, false, true)

	// Stepped lens barrel + chrome retaining ring
	b.addRing("cam_dark_metal",
		msccmVec3{center.x, center.y, z - 0.008},
		msccmVec3{center.x, center.y, z + 0.008},
		lensR*0.78, lensR*1.08, 24)
	b.addRing("cam_chrome",
		msccmVec3{center.x, center.y, z + 0.005},
		msccmVec3{center.x, center.y, z + 0.009},
		lensR*0.86, lensR*0.98, 24)

	// Inner deep optical element + curved primary glass objective
	b.addLensCapZ("cam_sensor_optic", msccmVec3{center.x, center.y, z - 0.004}, lensR*0.50, lensR*0.10, 5, 16)
	b.addLensCapZ("cam_lens_inner", msccmVec3{center.x, center.y, z + 0.002}, lensR*0.80, lensR*0.24, 6, 20)

	// Protective outer optical glass cover
	b.addLensCapZ("cam_glass_outer", msccmVec3{center.x, center.y, z + 0.005}, outerR*0.80, outerR*0.04, 5, 24)

	// Infrared 850nm LED emitter ring around lens
	irRingR := (lensR*1.12 + outerR*0.78) * 0.5
	irDotR := math.Min(outerR*0.085, (irRingR*2*math.Pi/float64(irCount))*0.28)
	for i := 0; i < irCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(irCount)
		lx := center.x + math.Cos(ang)*irRingR
		ly := center.y + math.Sin(ang)*irRingR
		// Reflector cup + IR LED dome
		b.addRing("cam_chrome",
			msccmVec3{lx, ly, z - 0.007},
			msccmVec3{lx, ly, z - 0.002},
			irDotR*0.85, irDotR*1.25, 10)
		b.addLensCapZ("cam_ir_led", msccmVec3{lx, ly, z - 0.004}, irDotR, irDotR*0.85, 4, 10)
	}

	// Recording red tally LED with chrome bezel
	if withTally {
		tx := center.x + tallyOffset.x
		ty := center.y + tallyOffset.y
		tz := center.z + tallyOffset.z
		tr := outerR * 0.105
		b.addRing("cam_chrome",
			msccmVec3{tx, ty, tz - 0.003},
			msccmVec3{tx, ty, tz + 0.003},
			tr*0.82, tr*1.32, 12)
		b.addLensCapZ("cam_tally_led", msccmVec3{tx, ty, tz + 0.001}, tr, tr*0.9, 4, 12)
	}
}

// Style 1: Outdoor Weatherproof Bullet CCTV Camera with Sunshield & Wall Arm.
func msccmBuildBullet(b *msccmBuilder, opts msccmOptions, rng *msccmRNG) {
	b.xf = msccmIdentityXform()

	// 1. Bolted Wall Mounting Plate (back at z=0)
	plateR := 0.056
	// Rubber wall isolation gasket
	b.addFrustum("cam_rubber", msccmVec3{0, 0, 0}, msccmVec3{0, 0, 0.005}, plateR*1.03, plateR*1.03, 24, true, true)
	// Cast aluminum wall flange + stepped central boss
	b.addFrustum("cam_bracket", msccmVec3{0, 0, 0.005}, msccmVec3{0, 0, 0.015}, plateR, plateR*0.94, 24, false, true)
	b.addFrustum("cam_bracket", msccmVec3{0, 0, 0.015}, msccmVec3{0, 0, 0.024}, plateR*0.60, plateR*0.48, 20, false, true)

	// 4 stainless hex mounting bolts
	boltOff := rng.rangeF(-0.08, 0.08)
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5 + boltOff*0.15
		bx := math.Cos(ang) * plateR * 0.74
		by := math.Sin(ang) * plateR * 0.74
		b.addHexBolt("cam_chrome", "cam_dark_metal", msccmVec3{bx, by, 0.015}, msccmVec3{0, 0, 1}, 0.0055, 0.006)
	}

	// 2. Articulated Wall Arm & Knuckle Bracket
	armStart := msccmVec3{0, 0.002, 0.022}
	armElbow := msccmVec3{0, 0.022, 0.135}
	knucklePivot := msccmVec3{0, 0.058, 0.172}

	// Main tubular boom + under-gusset rib
	b.addFrustum("cam_bracket", armStart, armElbow, 0.017, 0.014, 16, true, true)
	b.addFrustum("cam_bracket", armElbow, knucklePivot, 0.014, 0.013, 16, true, true)
	b.addBox("cam_bracket", msccmVec3{0, -0.002, 0.068}, msccmVec3{0.010, 0.024, 0.085})
	// Elbow joint collar + lock screw
	b.addSpherePart("cam_bracket", armElbow, 0.018, 0.018, 0.018, 0, math.Pi, 10, 14)
	b.addHexBolt("cam_chrome", "cam_dark_metal", msccmVec3{0.016, armElbow.y, armElbow.z}, msccmVec3{1, 0, 0}, 0.005, 0.007)

	// Articulated knuckle yoke & chrome ball-joint
	b.addBox("cam_bracket", msccmVec3{-0.015, knucklePivot.y, knucklePivot.z}, msccmVec3{0.008, 0.032, 0.028})
	b.addBox("cam_bracket", msccmVec3{0.015, knucklePivot.y, knucklePivot.z}, msccmVec3{0.008, 0.032, 0.028})
	b.addSpherePart("cam_chrome", knucklePivot, 0.015, 0.015, 0.015, 0, math.Pi, 10, 16)
	// Knurled tension lock thumb-knob on side of knuckle
	b.addFrustum("cam_dark_metal",
		msccmVec3{0.019, knucklePivot.y, knucklePivot.z},
		msccmVec3{0.036, knucklePivot.y, knucklePivot.z},
		0.006, 0.006, 12, false, true)
	b.addFrustum("cam_dark_metal",
		msccmVec3{0.032, knucklePivot.y, knucklePivot.z},
		msccmVec3{0.044, knucklePivot.y, knucklePivot.z},
		0.012, 0.011, 14, true, true)

	// 3. Armored Power Conduit Pigtail hanging from wall flange & feeding camera
	drapeX := rng.rangeF(-0.012, 0.012)
	drapeY := rng.rangeF(-0.010, 0.008)
	conduitPts := []msccmVec3{
		{0.0, -0.026, 0.012},
		{0.004 + drapeX*0.3, -0.068 + drapeY*0.3, 0.024},
		{0.012 + drapeX*0.7, -0.102 + drapeY, 0.056},
		{0.016 + drapeX, -0.112 + drapeY, 0.098},
		{0.010 + drapeX*0.6, -0.095 + drapeY*0.6, 0.138},
	}
	b.addConduitPigtail(conduitPts, 0.0068)

	// 4. Articulated Camera Head (local origin at knucklePivot, +Z forward)
	b.xf = msccmXform{
		pivot:    knucklePivot,
		yawRad:   opts.Yaw * math.Pi / 180.0,
		pitchRad: opts.Pitch * math.Pi / 180.0,
	}

	headY := 0.052
	bodyR := 0.046
	bodyZ0 := -0.062
	bodyZ1 := 0.132

	// Swivel stem connecting knuckle to camera belly
	b.addFrustum("cam_bracket", msccmVec3{0, 0.008, 0}, msccmVec3{0, headY - bodyR + 0.006, 0}, 0.011, 0.013, 14, true, true)
	b.addBox("cam_dark_metal", msccmVec3{0, headY - bodyR + 0.002, 0.004}, msccmVec3{0.036, 0.010, 0.044})

	// Rear weatherproof cap + cable gland
	b.addFrustum("cam_dark_metal", msccmVec3{0, headY, bodyZ0 - 0.014}, msccmVec3{0, headY, bodyZ0}, bodyR*0.80, bodyR*0.96, 24, true, false)
	b.addFrustum("cam_rubber", msccmVec3{0, headY - 0.014, bodyZ0 - 0.030}, msccmVec3{0, headY - 0.014, bodyZ0 - 0.012}, 0.008, 0.011, 12, true, false)
	// Rear serial/caution plate + green status LED
	b.addBox("cam_caution", msccmVec3{0, headY + 0.010, bodyZ0 - 0.015}, msccmVec3{0.028, 0.012, 0.003})
	b.addLensCapZ("cam_status_led", msccmVec3{0.018, headY - 0.014, bodyZ0 - 0.014}, 0.004, -0.002, 4, 10)

	// Main cylindrical IP67 aluminum camera barrel
	b.addFrustum("cam_housing", msccmVec3{0, headY, bodyZ0}, msccmVec3{0, headY, bodyZ1}, bodyR, bodyR*1.03, 28, false, true)
	// Decorative dark accent band near front bezel
	b.addFrustum("cam_accent", msccmVec3{0, headY, bodyZ1 - 0.024}, msccmVec3{0, headY, bodyZ1 - 0.008}, bodyR*1.035, bodyR*1.045, 28, false, false)

	// Cooling heat-sink fins along lower-rear housing
	for i := 0; i < 6; i++ {
		fz := bodyZ0 + 0.014 + float64(i)*0.012
		b.addRing("cam_dark_metal",
			msccmVec3{0, headY, fz},
			msccmVec3{0, headY, fz + 0.004},
			bodyR*0.98, bodyR*1.09, 24)
	}

	// Side service screws
	for _, side := range []float64{-1, 1} {
		b.addHexBolt("cam_chrome", "cam_dark_metal",
			msccmVec3{side * bodyR * 0.98, headY, bodyZ0 + 0.024},
			msccmVec3{side, 0, 0}, 0.0035, 0.004)
	}

	// Overhanging weatherproof sunshield / rain hood + twin standoffs
	for _, sx := range []float64{-0.024, 0.024} {
		b.addFrustum("cam_dark_metal",
			msccmVec3{sx, headY + bodyR*0.86, 0.015},
			msccmVec3{sx, headY + bodyR*1.12, 0.015},
			0.005, 0.005, 10, false, false)
		b.addFrustum("cam_dark_metal",
			msccmVec3{sx, headY + bodyR*0.86, 0.088},
			msccmVec3{sx, headY + bodyR*1.12, 0.088},
			0.005, 0.005, 10, false, false)
	}
	b.addSunshieldZ("cam_housing", "cam_accent",
		msccmVec3{0, headY + 0.004, 0},
		bodyZ0+0.010, bodyZ1+0.056,
		bodyR*1.08, bodyR*1.17,
		math.Pi*0.44, 18)

	// Multi-element glass lens, 14-LED IR ring, glowing red tally LED, ambient photosensor
	b.addMultiElementLens(
		msccmVec3{0, headY, bodyZ1 + 0.004},
		bodyR*0.98, bodyR*0.42, 14, true,
		msccmVec3{bodyR * 0.42, bodyR * 0.56, 0.002},
	)
	// Bottom ambient day/night photosensor
	b.addLensCapZ("cam_sensor_optic", msccmVec3{0, headY - bodyR*0.62, bodyZ1 + 0.006}, 0.0055, 0.002, 4, 10)
}

// Style 2: Ceiling-Mounted Smoked-Glass PTZ Security Dome.
func msccmBuildDome(b *msccmBuilder, opts msccmOptions, rng *msccmRNG) {
	b.xf = msccmIdentityXform()

	// Dome hangs down from ceiling flange at y = 0.22 down to y ~ 0.0
	topY := 0.22
	flangeR := 0.118
	collarR := 0.104
	domeR := 0.088

	// 1. Ceiling Rubber Gasket & Bolted Mounting Flange
	b.addFrustum("cam_rubber", msccmVec3{0, topY, 0}, msccmVec3{0, topY - 0.006, 0}, flangeR*1.03, flangeR*1.03, 32, true, true)
	b.addFrustum("cam_bracket", msccmVec3{0, topY - 0.006, 0}, msccmVec3{0, topY - 0.026, 0}, flangeR, collarR*1.04, 32, false, true)

	// 4 perimeter mounting ears with stainless hex bolts
	boltJitter := rng.rangeF(-0.05, 0.05)
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5 + boltJitter
		ex := math.Cos(ang) * flangeR * 0.94
		ez := math.Sin(ang) * flangeR * 0.94
		b.addFrustum("cam_bracket",
			msccmVec3{ex, topY - 0.006, ez},
			msccmVec3{ex, topY - 0.022, ez},
			0.015, 0.013, 12, false, true)
		b.addHexBolt("cam_chrome", "cam_dark_metal",
			msccmVec3{ex, topY - 0.022, ez},
			msccmVec3{0, -1, 0}, 0.0052, 0.0055)
	}

	// 2. Main Dome Housing Collar & Locking Bezel
	b.addFrustum("cam_housing", msccmVec3{0, topY - 0.026, 0}, msccmVec3{0, topY - 0.072, 0}, collarR*1.04, collarR*0.97, 32, false, true)
	// Lower accent clamping bezel with tamper-proof screws
	b.addRing("cam_accent",
		msccmVec3{0, topY - 0.070, 0},
		msccmVec3{0, topY - 0.090, 0},
		domeR*0.98, collarR*0.98, 32)
	b.addRing("cam_rubber",
		msccmVec3{0, topY - 0.088, 0},
		msccmVec3{0, topY - 0.093, 0},
		domeR*0.99, domeR*1.05, 28)

	// Caution/serial badge & external tally/status LEDs on front collar
	b.addBox("cam_caution", msccmVec3{0, topY - 0.050, -collarR * 1.00}, msccmVec3{0.036, 0.012, 0.004})
	b.addRing("cam_chrome",
		msccmVec3{0.024, topY - 0.062, collarR * 0.95},
		msccmVec3{0.024, topY - 0.062, collarR * 1.01},
		0.004, 0.0065, 12)
	b.addLensCapZ("cam_tally_led", msccmVec3{0.024, topY - 0.062, collarR * 0.995}, 0.0045, 0.0035, 4, 10)
	b.addLensCapZ("cam_status_led", msccmVec3{-0.024, topY - 0.062, collarR * 0.995}, 0.004, 0.003, 4, 10)

	// Side conduit entry port + armored power conduit pigtail
	cY := topY - 0.036
	b.addFrustum("cam_dark_metal", msccmVec3{collarR * 0.95, cY, 0}, msccmVec3{collarR * 1.18, cY, 0}, 0.013, 0.011, 14, false, true)
	drapeZ := rng.rangeF(-0.012, 0.012)
	conduitPts := []msccmVec3{
		{collarR * 1.16, cY, 0},
		{collarR * 1.44, cY - 0.010, 0.010 + drapeZ*0.4},
		{collarR * 1.62, cY - 0.038, 0.022 + drapeZ},
		{collarR * 1.56, cY - 0.072, 0.018 + drapeZ*0.8},
	}
	b.addConduitPigtail(conduitPts, 0.0065)

	// Interior matte-black ceiling baffle inside dome
	domeCenterY := topY - 0.088
	b.addFrustum("cam_dark_metal", msccmVec3{0, domeCenterY + 0.014, 0}, msccmVec3{0, domeCenterY + 0.002, 0}, domeR*0.95, domeR*0.95, 28, true, true)

	// 3. Internal Motorized PTZ Gimbal (Yaw turntable + U-yoke + Pitched camera core)
	// Yaw turntable (yaw only)
	b.xf = msccmXform{
		pivot:    msccmVec3{0, domeCenterY, 0},
		yawRad:   opts.Yaw * math.Pi / 180.0,
		pitchRad: 0,
	}
	b.addFrustum("cam_dark_metal", msccmVec3{0, 0.002, 0}, msccmVec3{0, -0.012, 0}, 0.056, 0.052, 24, true, true)
	// Twin vertical tilt yoke arms
	for _, side := range []float64{-1, 1} {
		b.addBox("cam_bracket", msccmVec3{side * 0.046, -0.026, 0}, msccmVec3{0.010, 0.044, 0.024})
		b.addFrustum("cam_chrome",
			msccmVec3{side * 0.051, -0.036, 0},
			msccmVec3{side * 0.057, -0.036, 0},
			0.008, 0.008, 12, false, true)
	}

	// Pitched internal camera module (both yaw & pitch around gimbal axis)
	gimbalPivot := msccmVec3{0, domeCenterY - 0.036, 0}
	b.xf = msccmXform{
		pivot:    gimbalPivot,
		yawRad:   opts.Yaw * math.Pi / 180.0,
		pitchRad: opts.Pitch * math.Pi / 180.0,
	}
	// Compact internal spherical/cylindrical PTZ camera core
	b.addSpherePart("cam_dark_metal", msccmVec3{0, 0, -0.004}, 0.036, 0.034, 0.036, 0, math.Pi, 12, 20)
	b.addFrustum("cam_housing", msccmVec3{0, 0, -0.010}, msccmVec3{0, 0, 0.026}, 0.033, 0.031, 22, true, true)
	// Internal multi-element lens, IR ring, and internal red tally LED
	b.addMultiElementLens(
		msccmVec3{0, 0, 0.028},
		0.030, 0.014, 10, true,
		msccmVec3{0.015, 0.016, 0.001},
	)

	// 4. Translucent Smoked-Glass PTZ Dome Hemisphere (back to world space)
	b.xf = msccmIdentityXform()
	b.addSpherePart("cam_glass_outer",
		msccmVec3{0, domeCenterY, 0},
		domeR, domeR*0.96, domeR,
		math.Pi*0.5, math.Pi,
		16, 32)
}

// Style 3: Sci-Fi Cyberpunk Armored Multi-Optic Surveillance Pod.
func msccmBuildCyber(b *msccmBuilder, opts msccmOptions, rng *msccmRNG) {
	b.xf = msccmIdentityXform()

	// 1. Armored Hexagonal Bulkhead Mounting Plate (back at z=0)
	plateR := 0.068
	b.addFrustum("cam_rubber", msccmVec3{0, 0, 0}, msccmVec3{0, 0, 0.006}, plateR*1.04, plateR*1.04, 6, true, true)
	b.addFrustum("cam_bracket", msccmVec3{0, 0, 0.006}, msccmVec3{0, 0, 0.020}, plateR, plateR*0.90, 6, false, true)
	b.addBox("cam_caution", msccmVec3{0, -plateR * 0.52, 0.021}, msccmVec3{0.052, 0.012, 0.004})
	b.addBox("cam_dark_metal", msccmVec3{0, 0, 0.022}, msccmVec3{0.048, 0.056, 0.016})

	// 6 heavy perimeter hex bolts
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		bx := math.Cos(ang) * plateR * 0.76
		by := math.Sin(ang) * plateR * 0.76
		b.addHexBolt("cam_chrome", "cam_dark_metal", msccmVec3{bx, by, 0.020}, msccmVec3{0, 0, 1}, 0.0052, 0.0065)
	}

	// 2. Twin Gusseted Boom Arms + Hydraulic Damper + Heavy Knuckle
	knucklePivot := msccmVec3{0, 0.036, 0.142}
	for _, side := range []float64{-1, 1} {
		p0 := msccmVec3{side * 0.022, 0.008, 0.024}
		p1 := msccmVec3{side * 0.026, knucklePivot.y, knucklePivot.z}
		b.addFrustum("cam_bracket", p0, p1, 0.011, 0.010, 8, true, true)
		// Knuckle clevis cheek + oversized hex axle
		b.addBox("cam_accent", msccmVec3{side * 0.028, knucklePivot.y, knucklePivot.z}, msccmVec3{0.010, 0.034, 0.034})
		b.addHexBolt("cam_chrome", "cam_dark_metal",
			msccmVec3{side * 0.033, knucklePivot.y, knucklePivot.z},
			msccmVec3{side, 0, 0}, 0.008, 0.007)
	}
	// Central hydraulic piston damper underneath boom
	b.addFrustum("cam_dark_metal", msccmVec3{0, -0.022, 0.026}, msccmVec3{0, 0.004, 0.088}, 0.010, 0.010, 12, true, true)
	b.addFrustum("cam_chrome", msccmVec3{0, 0.004, 0.088}, msccmVec3{0, 0.026, 0.136}, 0.006, 0.006, 12, false, true)
	// Knuckle drum
	b.addFrustum("cam_dark_metal",
		msccmVec3{-0.026, knucklePivot.y, knucklePivot.z},
		msccmVec3{0.026, knucklePivot.y, knucklePivot.z},
		0.016, 0.016, 14, true, true)

	// 3. Dual Braided Armored Power & Fiber-Optic Conduit Pigtails
	drape := rng.rangeF(-0.010, 0.010)
	b.addConduitPigtail([]msccmVec3{
		{-0.026, -0.036, 0.016},
		{-0.034 + drape*0.4, -0.074, 0.034},
		{-0.028 + drape, -0.098, 0.074},
		{-0.020 + drape*0.6, -0.084, 0.114},
	}, 0.0062)
	b.addConduitPigtail([]msccmVec3{
		{0.026, -0.036, 0.016},
		{0.036 - drape*0.4, -0.068, 0.036},
		{0.030 - drape, -0.088, 0.078},
	}, 0.0054)

	// 4. Armored Multi-Optic Surveillance Pod Head
	b.xf = msccmXform{
		pivot:    knucklePivot,
		yawRad:   opts.Yaw * math.Pi / 180.0,
		pitchRad: opts.Pitch * math.Pi / 180.0,
	}

	hy := 0.032
	// Gimbal neck mount
	b.addBox("cam_dark_metal", msccmVec3{0, 0.008, 0.0}, msccmVec3{0.036, 0.022, 0.040})

	// Faceted main armored core (tapered front-to-back stealth profile)
	b.addTaperedBoxZ("cam_housing", 0, hy, -0.082, 0.082, 0.118, 0.074, 0.148, 0.082)
	// Sloped upper reactive armor cowling & overhang visor
	b.addTaperedBoxZ("cam_accent", 0, hy+0.046, -0.074, 0.120, 0.098, 0.016, 0.132, 0.012)
	// Lower armored chin plate
	b.addTaperedBoxZ("cam_dark_metal", 0, hy-0.042, -0.066, 0.094, 0.088, 0.012, 0.116, 0.010)

	// Side cheek armor plates + caution stripes + cyan telemetry light bars
	for _, side := range []float64{-1, 1} {
		b.addBox("cam_accent", msccmVec3{side * 0.074, hy + 0.004, 0.012}, msccmVec3{0.014, 0.048, 0.124})
		b.addBox("cam_caution", msccmVec3{side * 0.082, hy - 0.012, -0.016}, msccmVec3{0.003, 0.010, 0.048})
		b.addBox("cam_status_led", msccmVec3{side * 0.082, hy + 0.014, 0.026}, msccmVec3{0.003, 0.006, 0.056})
	}

	// Rear ribbed thermal radiator heat-sink fins
	for i := 0; i < 6; i++ {
		fx := -0.040 + float64(i)*0.016
		b.addBox("cam_dark_metal", msccmVec3{fx, hy, -0.092}, msccmVec3{0.006, 0.056, 0.022})
	}

	// Side telemetry antenna stub
	antX := 0.078
	b.addFrustum("cam_dark_metal", msccmVec3{antX, hy + 0.022, -0.044}, msccmVec3{antX + 0.008, hy + 0.096, -0.054}, 0.005, 0.0025, 10, true, true)
	b.addSpherePart("cam_chrome", msccmVec3{antX + 0.008, hy + 0.098, -0.054}, 0.0045, 0.0045, 0.0045, 0, math.Pi, 6, 10)

	// Multi-Optic Tri-Sensor Front Faceplate (z = 0.084)
	frontZ := 0.084
	b.addBox("cam_dark_metal", msccmVec3{0, hy, frontZ - 0.002}, msccmVec3{0.136, 0.068, 0.008})

	// Center Primary Telephoto Lens + 12-LED IR Ring + Tally LED
	b.addMultiElementLens(
		msccmVec3{0, hy - 0.002, frontZ + 0.006},
		0.032, 0.016, 12, false, msccmVec3{},
	)

	// Left Secondary Thermal/FLIR Optic Module
	b.addRing("cam_dark_metal",
		msccmVec3{-0.048, hy + 0.002, frontZ},
		msccmVec3{-0.048, hy + 0.002, frontZ + 0.012},
		0.011, 0.016, 18)
	b.addRing("cam_chrome",
		msccmVec3{-0.048, hy + 0.002, frontZ + 0.010},
		msccmVec3{-0.048, hy + 0.002, frontZ + 0.013},
		0.012, 0.0145, 18)
	b.addLensCapZ("cam_sensor_optic", msccmVec3{-0.048, hy + 0.002, frontZ + 0.008}, 0.0115, 0.0035, 5, 16)

	// Right Tertiary LiDAR / Laser Rangefinder Emitter + Cyan Scanner Slit
	b.addBox("cam_dark_metal", msccmVec3{0.048, hy + 0.002, frontZ + 0.005}, msccmVec3{0.026, 0.032, 0.010})
	b.addLensCapZ("cam_sensor_optic", msccmVec3{0.048, hy + 0.009, frontZ + 0.010}, 0.0075, 0.002, 4, 12)
	b.addBox("cam_status_led", msccmVec3{0.048, hy - 0.008, frontZ + 0.010}, msccmVec3{0.018, 0.005, 0.003})

	// Prominent Glowing Red Recording Tally LED Bar on Armored Brow
	b.addBox("cam_dark_metal", msccmVec3{0, hy + 0.034, frontZ + 0.006}, msccmVec3{0.042, 0.011, 0.008})
	b.addBox("cam_tally_led", msccmVec3{0, hy + 0.034, frontZ + 0.011}, msccmVec3{0.034, 0.006, 0.003})
}

func msccmResolveMaterialPreset(style, material string) string {
	if material != "auto" {
		return material
	}
	switch style {
	case "cyber":
		return "cyber"
	default:
		return "white"
	}
}

func msccmBuildMaterials(style, preset string, lit bool) map[string]scenemodel.Material {
	var housingCol, accentCol, bracketCol, cautionCol [3]float64
	var housingMetal, housingRough, bracketMetal, bracketRough float32

	switch preset {
	case "charcoal":
		housingCol = msccmSRGB(0.14, 0.15, 0.17)
		accentCol = msccmSRGB(0.08, 0.09, 0.11)
		bracketCol = msccmSRGB(0.16, 0.17, 0.19)
		cautionCol = msccmSRGB(0.76, 0.56, 0.12)
		housingMetal, housingRough = 0.28, 0.42
		bracketMetal, bracketRough = 0.62, 0.46
	case "industrial":
		housingCol = msccmSRGB(0.46, 0.49, 0.50)
		accentCol = msccmSRGB(0.20, 0.22, 0.24)
		bracketCol = msccmSRGB(0.36, 0.39, 0.41)
		cautionCol = msccmSRGB(0.92, 0.66, 0.10)
		housingMetal, housingRough = 0.45, 0.50
		bracketMetal, bracketRough = 0.72, 0.48
	case "tactical":
		housingCol = msccmSRGB(0.34, 0.35, 0.28)
		accentCol = msccmSRGB(0.14, 0.15, 0.13)
		bracketCol = msccmSRGB(0.18, 0.19, 0.17)
		cautionCol = msccmSRGB(0.74, 0.50, 0.16)
		housingMetal, housingRough = 0.20, 0.64
		bracketMetal, bracketRough = 0.55, 0.56
	case "cyber":
		housingCol = msccmSRGB(0.13, 0.15, 0.19)
		accentCol = msccmSRGB(0.07, 0.08, 0.11)
		bracketCol = msccmSRGB(0.19, 0.22, 0.26)
		cautionCol = msccmSRGB(0.94, 0.58, 0.08)
		housingMetal, housingRough = 0.68, 0.34
		bracketMetal, bracketRough = 0.78, 0.38
	default: // "white"
		housingCol = msccmSRGB(0.90, 0.91, 0.92)
		accentCol = msccmSRGB(0.13, 0.14, 0.16)
		bracketCol = msccmSRGB(0.80, 0.82, 0.84)
		cautionCol = msccmSRGB(0.85, 0.64, 0.12)
		housingMetal, housingRough = 0.12, 0.34
		bracketMetal, bracketRough = 0.42, 0.42
	}

	opaque := func(name string, c [3]float64, metal, rough float32) scenemodel.Material {
		return scenemodel.Material{
			Name:        name,
			DoubleSided: name == "cam_housing",
			BaseColor:   math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0},
			Metallic:    metal,
			Roughness:   rough,
			IOR:         1.5,
			AlphaMode:   render3d.AlphaOpaque,
		}
	}

	ledMat := func(name string, col [3]float64, intensity float32) scenemodel.Material {
		m := scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(col[0]), Y: float32(col[1]), Z: float32(col[2]), W: 1.0},
			Metallic:  0.05,
			Roughness: 0.12,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		}
		if lit {
			m.Emissive = math3d.Vec3{
				X: float32(col[0]) * intensity,
				Y: float32(col[1]) * intensity,
				Z: float32(col[2]) * intensity,
			}
		} else {
			m.BaseColor = math3d.Vec4{
				X: float32(col[0]) * 0.24,
				Y: float32(col[1]) * 0.24,
				Z: float32(col[2]) * 0.24,
				W: 1.0,
			}
			m.Roughness = 0.28
		}
		return m
	}

	// Smoked translucent dome vs clear protective lens glass
	glassCol := msccmSRGB(0.08, 0.12, 0.16)
	glassAlpha := float32(0.32)
	if style == "dome" {
		glassCol = msccmSRGB(0.05, 0.06, 0.08)
		glassAlpha = 0.56
	}

	statusCol := msccmSRGB(0.12, 0.92, 0.36)
	if style == "cyber" || preset == "cyber" {
		statusCol = msccmSRGB(0.08, 0.86, 0.98)
	}

	sensorCol := msccmSRGB(0.10, 0.26, 0.38)
	if style == "cyber" {
		sensorCol = msccmSRGB(0.42, 0.24, 0.08) // Germanium thermal optic sheen
	}

	return map[string]scenemodel.Material{
		"cam_housing":    opaque("cam_housing", housingCol, housingMetal, housingRough),
		"cam_accent":     opaque("cam_accent", accentCol, 0.32, 0.44),
		"cam_bracket":    opaque("cam_bracket", bracketCol, bracketMetal, bracketRough),
		"cam_dark_metal": opaque("cam_dark_metal", msccmSRGB(0.10, 0.11, 0.13), 0.78, 0.38),
		"cam_chrome":     opaque("cam_chrome", msccmSRGB(0.82, 0.84, 0.86), 0.94, 0.18),
		"cam_rubber":     opaque("cam_rubber", msccmSRGB(0.07, 0.075, 0.08), 0.02, 0.86),
		"cam_conduit":    opaque("cam_conduit", msccmSRGB(0.18, 0.19, 0.21), 0.58, 0.52),
		"cam_caution":    opaque("cam_caution", cautionCol, 0.12, 0.46),
		"cam_glass_outer": {
			Name:        "cam_glass_outer",
			BaseColor:   math3d.Vec4{X: float32(glassCol[0]), Y: float32(glassCol[1]), Z: float32(glassCol[2]), W: glassAlpha},
			Metallic:    0.10,
			Roughness:   0.06,
			IOR:         1.52,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		},
		"cam_lens_inner":   opaque("cam_lens_inner", msccmSRGB(0.06, 0.14, 0.28), 0.18, 0.05),
		"cam_sensor_optic": opaque("cam_sensor_optic", sensorCol, 0.36, 0.08),
		"cam_ir_led":       ledMat("cam_ir_led", msccmSRGB(0.86, 0.06, 0.08), 1.8),
		"cam_tally_led":    ledMat("cam_tally_led", msccmSRGB(1.0, 0.08, 0.06), 3.4),
		"cam_status_led":   ledMat("cam_status_led", statusCol, 2.4),
	}
}

func msccmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func msccmBuild(opts msccmOptions) (*scenemodel.Built, msccmReport, error) {
	rng := msccmNewRNG(opts.Seed)
	b := msccmNewBuilder()

	switch opts.Style {
	case "bullet":
		msccmBuildBullet(b, opts, rng)
	case "dome":
		msccmBuildDome(b, opts, rng)
	case "cyber":
		msccmBuildCyber(b, opts, rng)
	default:
		return nil, msccmReport{}, fmt.Errorf("gen mesh securitycam: unknown style %q", opts.Style)
	}

	resolvedMat := msccmResolveMaterialPreset(opts.Style, opts.Material)
	mats := msccmBuildMaterials(opts.Style, resolvedMat, opts.Lit)

	// Apply requested width/depth/height ratios and uniform scale.
	sx := (opts.Width / msccmBaseW) * opts.Scale
	sy := (opts.Height / msccmBaseH) * opts.Scale
	sz := (opts.Depth / msccmBaseD) * opts.Scale

	minY := math.Inf(1)
	for _, name := range b.order {
		sub := b.subs[name]
		for i := range sub.positions {
			p := sub.positions[i]
			p.X = float32(float64(p.X) * sx)
			p.Y = float32(float64(p.Y) * sy)
			p.Z = float32(float64(p.Z) * sz)
			sub.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}

			n := sub.normals[i]
			nx := float64(n.X) / sx
			ny := float64(n.Y) / sy
			nz := float64(n.Z) / sz
			nn := msccmNorm(msccmVec3{nx, ny, nz})
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}

	// Ground mesh so boundsMin.y == 0.
	if !math.IsInf(minY, 0) && !math.IsNaN(minY) {
		shiftY := float32(-minY)
		for _, name := range b.order {
			sub := b.subs[name]
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(b.order))
	matNames := make([]string, 0, len(b.order))
	hasEmissive := false

	for _, name := range b.order {
		sub := b.subs[name]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		mat, ok := mats[name]
		if !ok {
			return nil, msccmReport{}, fmt.Errorf("gen mesh securitycam: missing material %q", name)
		}
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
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
		matNames = append(matNames, name)
	}

	nodeName := "securitycam_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, msccmReport{}, fmt.Errorf("gen mesh securitycam: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := msccmReport{
		Style:       opts.Style,
		Material:    resolvedMat,
		Scale:       opts.Scale,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Yaw:         opts.Yaw,
		Pitch:       opts.Pitch,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   msccmCleanVec3(bMin),
		BoundsMax:   msccmCleanVec3(bMax),
	}
	return built, rep, nil
}

func msccmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsecuritycam-*.glb")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func msccmWriteGLB(outPath string, opts msccmOptions) (msccmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msccmReport{}, errors.New("gen mesh securitycam: output path is required")
	}

	built, rep, err := msccmBuild(opts)
	if err != nil {
		return msccmReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msccmReport{}, fmt.Errorf("gen mesh securitycam: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msccmReport{}, fmt.Errorf("gen mesh securitycam: mkdir: %w", err)
	}
	if err := msccmWriteFileAtomic(outPath, glbBytes); err != nil {
		return msccmReport{}, fmt.Errorf("gen mesh securitycam: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
