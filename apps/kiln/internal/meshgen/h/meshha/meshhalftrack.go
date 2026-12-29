package meshha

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
	mhlftDefaultStyle  = "transport"
	mhlftDefaultTurret = 0.0
	mhlftDefaultLit    = true
	mhlftDefaultSeed   = int64(1)

	mhlftMinDim    = 1.0
	mhlftMaxDim    = 18.0
	mhlftMinTurret = -180.0
	mhlftMaxTurret = 180.0
)

var MeshhalftrackCommand = &clikit.Command{
	Name:    "meshhalftrack",
	Summary: "Generate procedural WWII armored half-track vehicle GLBs (transport, recon, antiair)",
	Define:  mhlftDefine,
}

type mhlftOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Turret float64
	Lit    bool
	Seed   int64
}

type mhlftReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Turret    float64    `json:"turret"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhlftResult struct {
	clikit.Result
	mhlftReport
}

func mhlftDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		turret  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhlftDefaultStyle, "half-track `style`: transport, recon, or antiair")
	fs.Float64Var(&width, "width", 0, "vehicle `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "vehicle `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "vehicle `height` in meters (0 uses style default)")
	fs.Float64Var(&turret, "turret", mhlftDefaultTurret, "pintle or AA turret yaw `angle` in degrees (-180..180)")
	fs.BoolVar(&lit, "lit", mhlftDefaultLit, "illuminate shielded blackout headlights and rear convoy taillights")
	fs.Int64Var(&seed, "seed", mhlftDefaultSeed, "deterministic PRNG `seed` for stowage and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh halftrack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh halftrack needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhlftValidStyle(style) {
			return clikit.Usagef("-style must be transport, recon, or antiair, got %q", style)
		}

		if err := mhlftValidateDim("width", width); err != nil {
			return err
		}
		if err := mhlftValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mhlftValidateDim("height", height); err != nil {
			return err
		}
		if math.IsNaN(turret) || math.IsInf(turret, 0) || turret < mhlftMinTurret || turret > mhlftMaxTurret {
			return clikit.Usagef("-turret must be in [%v, %v], got %v", mhlftMinTurret, mhlftMaxTurret, turret)
		}

		opts := mhlftOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Turret: turret,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mhlftWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhlftResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhalftrack"},
			mhlftReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, turret=%.1fdeg, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Turret, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhlftValidStyle(style string) bool {
	switch style {
	case "transport", "recon", "antiair":
		return true
	default:
		return false
	}
}

func mhlftValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v != 0 && (v < mhlftMinDim || v > mhlftMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mhlftMinDim, mhlftMaxDim, v)
	}
	return nil
}

func mhlftDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "recon":
		return 2.12, 5.85, 2.18
	case "antiair":
		return 2.26, 6.40, 2.68
	default:
		return 2.22, 6.18, 2.32
	}
}

func mhlftResolveOptions(opts mhlftOptions) mhlftOptions {
	if opts.Style == "" {
		opts.Style = mhlftDefaultStyle
	}
	dw, dd, dh := mhlftDefaultDims(opts.Style)
	if opts.Width <= 0 {
		opts.Width = dw
	}
	if opts.Depth <= 0 {
		opts.Depth = dd
	}
	if opts.Height <= 0 {
		opts.Height = dh
	}
	if opts.Turret < mhlftMinTurret {
		opts.Turret = mhlftMinTurret
	}
	if opts.Turret > mhlftMaxTurret {
		opts.Turret = mhlftMaxTurret
	}
	return opts
}

// mhlftRNG is a deterministic splitmix64 PRNG so geometry is identical across platforms.
type mhlftRNG struct {
	state uint64
}

func mhlftNewRNG(seed int64) *mhlftRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhlftRNG{state: s}
}

func (r *mhlftRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhlftRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mhlftRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mhlftVec3 struct {
	x, y, z float64
}

func (v mhlftVec3) add(o mhlftVec3) mhlftVec3 { return mhlftVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mhlftVec3) sub(o mhlftVec3) mhlftVec3 { return mhlftVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mhlftVec3) mul(s float64) mhlftVec3   { return mhlftVec3{v.x * s, v.y * s, v.z * s} }
func (v mhlftVec3) dot(o mhlftVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mhlftVec3) cross(o mhlftVec3) mhlftVec3 {
	return mhlftVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mhlftVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mhlftVec3) norm() mhlftVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mhlftVec3{0, 1, 0}
	}
	return mhlftVec3{v.x / l, v.y / l, v.z / l}
}

func mhlftRotY(v mhlftVec3, rad float64) mhlftVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mhlftVec3{
		x: v.x*c + v.z*s,
		y: v.y,
		z: -v.x*s + v.z*c,
	}
}

type mhlftSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mhlftSubmesh) addVert(p, n mhlftVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mhlftSubmesh) addQuad(p0, p1, p2, p3 mhlftVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mhlftSubmesh) addTri(p0, p1, p2 mhlftVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v1)
	i2 := s.addVert(p2, n, u2, v2)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mhlftSubmesh) addBox(c mhlftVec3, sx, sy, sz float64) {
	s.addOrientedBox(c, mhlftVec3{1, 0, 0}, mhlftVec3{0, 1, 0}, mhlftVec3{0, 0, 1}, sx, sy, sz)
}

func (s *mhlftSubmesh) addOrientedBox(c, ux, uy, uz mhlftVec3, sx, sy, sz float64) {
	hx := ux.mul(sx * 0.5)
	hy := uy.mul(sy * 0.5)
	hz := uz.mul(sz * 0.5)

	p000 := c.sub(hx).sub(hy).sub(hz)
	p100 := c.add(hx).sub(hy).sub(hz)
	p110 := c.add(hx).add(hy).sub(hz)
	p010 := c.sub(hx).add(hy).sub(hz)
	p001 := c.sub(hx).sub(hy).add(hz)
	p101 := c.add(hx).sub(hy).add(hz)
	p111 := c.add(hx).add(hy).add(hz)
	p011 := c.sub(hx).add(hy).add(hz)

	// +Z front
	s.addQuad(p001, p101, p111, p011, 0, 0, sx, sy)
	// -Z back
	s.addQuad(p100, p000, p010, p110, 0, 0, sx, sy)
	// +X right
	s.addQuad(p101, p100, p110, p111, 0, 0, sz, sy)
	// -X left
	s.addQuad(p000, p001, p011, p010, 0, 0, sz, sy)
	// +Y top
	s.addQuad(p011, p111, p110, p010, 0, 0, sx, sz)
	// -Y bottom
	s.addQuad(p000, p100, p101, p001, 0, 0, sx, sz)
}

func (s *mhlftSubmesh) addBeam(a, b mhlftVec3, thick, depth float64) {
	dir := b.sub(a)
	length := dir.len()
	if length <= 1e-6 {
		return
	}
	ux := dir.mul(1.0 / length)
	ref := mhlftVec3{0, 1, 0}
	if math.Abs(ux.y) > 0.92 {
		ref = mhlftVec3{0, 0, 1}
	}
	uz := ux.cross(ref).norm()
	uy := uz.cross(ux).norm()
	mid := a.add(b).mul(0.5)
	s.addOrientedBox(mid, ux, uy, uz, length, thick, depth)
}

func (s *mhlftSubmesh) addCylinder(a, b mhlftVec3, r0, r1 float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 8
	}
	axis := b.sub(a)
	length := axis.len()
	if length <= 1e-6 {
		return
	}
	uAxis := axis.mul(1.0 / length)
	ref := mhlftVec3{1, 0, 0}
	if math.Abs(uAxis.x) > 0.9 {
		ref = mhlftVec3{0, 0, 1}
	}
	t1 := uAxis.cross(ref).norm()
	t2 := uAxis.cross(t1).norm()

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		d0 := t1.mul(math.Cos(a0)).add(t2.mul(math.Sin(a0)))
		d1 := t1.mul(math.Cos(a1)).add(t2.mul(math.Sin(a1)))

		p0 := a.add(d0.mul(r0))
		p1 := a.add(d1.mul(r0))
		p2 := b.add(d1.mul(r1))
		p3 := b.add(d0.mul(r1))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuad(p0, p1, p2, p3, u0, 0, u1, length)

		if capA && r0 > 1e-6 {
			s.addTri(a, p1, p0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
		if capB && r1 > 1e-6 {
			s.addTri(b, p3, p2, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}
}

// addTaperedBox appends a closed hexahedron connecting a bottom rectangle (y0, z00..z01, half-width hx0)
// to a top rectangle (y1, z10..z11, half-width hx1) symmetric around xCenter.
func (s *mhlftSubmesh) addTaperedBox(xCenter, y0, y1, zBack0, zFront0, zBack1, zFront1, hx0, hx1 float64) {
	b0 := mhlftVec3{xCenter - hx0, y0, zBack0}
	b1 := mhlftVec3{xCenter + hx0, y0, zBack0}
	b2 := mhlftVec3{xCenter + hx0, y0, zFront0}
	b3 := mhlftVec3{xCenter - hx0, y0, zFront0}

	t0 := mhlftVec3{xCenter - hx1, y1, zBack1}
	t1 := mhlftVec3{xCenter + hx1, y1, zBack1}
	t2 := mhlftVec3{xCenter + hx1, y1, zFront1}
	t3 := mhlftVec3{xCenter - hx1, y1, zFront1}

	h := math.Max(math.Abs(y1-y0), 0.01)
	wAvg := hx0 + hx1
	dAvg := 0.5 * ((zFront0 - zBack0) + (zFront1 - zBack1))

	// Front (+Z)
	s.addQuad(b3, b2, t2, t3, 0, 0, wAvg, h)
	// Back (-Z)
	s.addQuad(b1, b0, t0, t1, 0, 0, wAvg, h)
	// Right (+X)
	s.addQuad(b2, b1, t1, t2, 0, 0, dAvg, h)
	// Left (-X)
	s.addQuad(b0, b3, t3, t0, 0, 0, dAvg, h)
	// Top (+Y)
	s.addQuad(t3, t2, t1, t0, 0, 0, wAvg, dAvg)
	// Bottom (-Y)
	s.addQuad(b0, b1, b2, b3, 0, 0, wAvg, dAvg)
}

// addSlopedWall adds a thick armored wall panel between two 3D edges (a0..a1 at bottom, b0..b1 at top)
// extruded along its outward normal by thickness thick.
func (s *mhlftSubmesh) addSlopedWall(a0, a1, b1, b0 mhlftVec3, thick float64) {
	n := a1.sub(a0).cross(b1.sub(a0)).norm()
	off := n.mul(thick * 0.5)

	f0, f1, f2, f3 := a0.add(off), a1.add(off), b1.add(off), b0.add(off)
	k0, k1, k2, k3 := a0.sub(off), a1.sub(off), b1.sub(off), b0.sub(off)

	w := a1.sub(a0).len()
	h := b0.sub(a0).len()

	// Outer face
	s.addQuad(f0, f1, f2, f3, 0, 0, w, h)
	// Inner face
	s.addQuad(k1, k0, k3, k2, 0, 0, w, h)
	// Top edge
	s.addQuad(f3, f2, k2, k3, 0, 0, w, thick)
	// Bottom edge
	s.addQuad(k0, k1, f1, f0, 0, 0, w, thick)
	// Side edges
	s.addQuad(f1, k1, k2, f2, 0, 0, thick, h)
	s.addQuad(k0, f0, f3, k3, 0, 0, thick, h)
}

type mhlftMaterialSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mhlftPalette struct {
	armorPrimary  mhlftMaterialSpec
	armorDark     mhlftMaterialSpec
	gunmetal      mhlftMaterialSpec
	rubberTire    mhlftMaterialSpec
	steelTrim     mhlftMaterialSpec
	canvasStow    mhlftMaterialSpec
	woodTools     mhlftMaterialSpec
	visionGlass   mhlftMaterialSpec
	headlightGlow mhlftMaterialSpec
	taillightGlow mhlftMaterialSpec
}

func mhlftResolvePalette(style string, lit bool) mhlftPalette {
	headEmissive := [3]float32{0, 0, 0}
	tailEmissive := [3]float32{0, 0, 0}
	headColor := [3]float32{0.24, 0.24, 0.22}
	tailColor := [3]float32{0.26, 0.06, 0.05}
	if lit {
		headEmissive = [3]float32{2.35, 1.92, 1.05}
		tailEmissive = [3]float32{2.10, 0.22, 0.12}
		headColor = [3]float32{0.96, 0.88, 0.62}
		tailColor = [3]float32{0.85, 0.14, 0.10}
	}

	pal := mhlftPalette{
		armorPrimary: mhlftMaterialSpec{
			name:      "armor_olive_drab",
			color:     [3]float32{0.26, 0.30, 0.19},
			roughness: 0.68,
			metallic:  0.18,
		},
		armorDark: mhlftMaterialSpec{
			name:      "chassis_dark_steel",
			color:     [3]float32{0.16, 0.18, 0.13},
			roughness: 0.74,
			metallic:  0.32,
		},
		gunmetal: mhlftMaterialSpec{
			name:      "gunmetal_hardware",
			color:     [3]float32{0.15, 0.16, 0.17},
			roughness: 0.42,
			metallic:  0.82,
		},
		rubberTire: mhlftMaterialSpec{
			name:      "rubber_tire_track",
			color:     [3]float32{0.08, 0.08, 0.09},
			roughness: 0.88,
			metallic:  0.03,
		},
		steelTrim: mhlftMaterialSpec{
			name:      "steel_roller_trim",
			color:     [3]float32{0.44, 0.46, 0.48},
			roughness: 0.36,
			metallic:  0.86,
		},
		canvasStow: mhlftMaterialSpec{
			name:      "canvas_stowage",
			color:     [3]float32{0.43, 0.39, 0.28},
			roughness: 0.90,
			metallic:  0.0,
		},
		woodTools: mhlftMaterialSpec{
			name:      "wood_pioneer_tools",
			color:     [3]float32{0.37, 0.25, 0.14},
			roughness: 0.82,
			metallic:  0.0,
		},
		visionGlass: mhlftMaterialSpec{
			name:      "armored_vision_glass",
			color:     [3]float32{0.09, 0.15, 0.18},
			roughness: 0.14,
			metallic:  0.12,
		},
		headlightGlow: mhlftMaterialSpec{
			name:      "headlight_blackout",
			color:     headColor,
			emissive:  headEmissive,
			roughness: 0.20,
			metallic:  0.05,
		},
		taillightGlow: mhlftMaterialSpec{
			name:      "taillight_convoy",
			color:     tailColor,
			emissive:  tailEmissive,
			roughness: 0.22,
			metallic:  0.05,
		},
	}

	switch style {
	case "recon":
		pal.armorPrimary = mhlftMaterialSpec{
			name:      "armor_panzer_gray",
			color:     [3]float32{0.25, 0.27, 0.30},
			roughness: 0.64,
			metallic:  0.24,
		}
		pal.armorDark = mhlftMaterialSpec{
			name:      "chassis_panzer_dark",
			color:     [3]float32{0.15, 0.16, 0.18},
			roughness: 0.72,
			metallic:  0.34,
		}
		pal.canvasStow.color = [3]float32{0.36, 0.37, 0.33}
	case "antiair":
		pal.armorPrimary = mhlftMaterialSpec{
			name:      "armor_desert_tan",
			color:     [3]float32{0.54, 0.46, 0.32},
			roughness: 0.72,
			metallic:  0.14,
		}
		pal.armorDark = mhlftMaterialSpec{
			name:      "chassis_desert_umber",
			color:     [3]float32{0.32, 0.27, 0.19},
			roughness: 0.78,
			metallic:  0.24,
		}
		pal.canvasStow.color = [3]float32{0.48, 0.43, 0.31}
	}

	return pal
}

type mhlftBuilder struct {
	armorPrimary  *mhlftSubmesh
	armorDark     *mhlftSubmesh
	gunmetal      *mhlftSubmesh
	rubberTire    *mhlftSubmesh
	steelTrim     *mhlftSubmesh
	canvasStow    *mhlftSubmesh
	woodTools     *mhlftSubmesh
	visionGlass   *mhlftSubmesh
	headlightGlow *mhlftSubmesh
	taillightGlow *mhlftSubmesh
	rng           *mhlftRNG
}

func mhlftNewBuilder(seed int64) *mhlftBuilder {
	return &mhlftBuilder{
		armorPrimary:  &mhlftSubmesh{},
		armorDark:     &mhlftSubmesh{},
		gunmetal:      &mhlftSubmesh{},
		rubberTire:    &mhlftSubmesh{},
		steelTrim:     &mhlftSubmesh{},
		canvasStow:    &mhlftSubmesh{},
		woodTools:     &mhlftSubmesh{},
		visionGlass:   &mhlftSubmesh{},
		headlightGlow: &mhlftSubmesh{},
		taillightGlow: &mhlftSubmesh{},
		rng:           mhlftNewRNG(seed),
	}
}

// buildChassisAndRunningGear constructs the grounded front steering wheels, axle, rear bogie crawler tracks,
// chassis rails, front fenders, and exhaust system. Front tires and bottom track cleats rest at y = 0.
func (b *mhlftBuilder) buildChassisAndRunningGear(opts mhlftOptions, overlappedBogies bool) (frontAxleZ, trackFrontZ, trackRearZ, deckY float64) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	halfW := w * 0.5
	halfD := d * 0.5

	// Wheel & track proportions scaled to requested dimensions.
	wheelR := math.Min(h*0.21, d*0.078)
	wheelW := math.Min(w*0.145, wheelR*0.68)
	trackW := math.Min(w*0.18, wheelW*1.22)
	trackH := wheelR * 1.48

	frontAxleZ = halfD * 0.56
	trackFrontZ = halfD * 0.04
	trackRearZ = -halfD * 0.78
	deckY = wheelR*1.46 + h*0.06

	// Longitudinal chassis frame rails and crossmembers.
	railX := halfW * 0.44
	railY := wheelR * 1.08
	railH := h * 0.075
	railW := w * 0.055
	railLen := d * 0.86
	railMidZ := -d * 0.01
	for _, sign := range []float64{-1, 1} {
		b.armorDark.addBox(mhlftVec3{sign * railX, railY, railMidZ}, railW, railH, railLen)
	}
	for i := 0; i < 5; i++ {
		t := float64(i) / 4.0
		cz := (railMidZ - railLen*0.46) + t*(railLen*0.92)
		b.armorDark.addBox(mhlftVec3{0, railY, cz}, railX*2.0, railH*0.8, w*0.05)
	}

	// Front solid axle beam, differential pumpkin, and leaf springs.
	wheelCenterX := halfW - wheelW*0.52
	b.gunmetal.addCylinder(
		mhlftVec3{-wheelCenterX, wheelR, frontAxleZ},
		mhlftVec3{wheelCenterX, wheelR, frontAxleZ},
		wheelR*0.13, wheelR*0.13, 10, true, true,
	)
	b.gunmetal.addCylinder(
		mhlftVec3{-wheelR * 0.16, wheelR, frontAxleZ},
		mhlftVec3{wheelR * 0.16, wheelR, frontAxleZ},
		wheelR*0.24, wheelR*0.24, 12, true, true,
	)
	for _, sign := range []float64{-1, 1} {
		// Leaf spring pack linking axle to frame rail
		b.gunmetal.addBox(mhlftVec3{sign * railX, wheelR + railH*0.35, frontAxleZ}, railW*0.9, railH*0.35, wheelR*1.55)
		b.buildFrontWheel(sign*wheelCenterX, wheelR, frontAxleZ, wheelR, wheelW, sign)
	}

	// Rear continuous crawler track assemblies (left and right).
	trackCenterX := halfW - trackW*0.56
	for _, sign := range []float64{-1, 1} {
		b.buildTrackAssembly(sign*trackCenterX, trackFrontZ, trackRearZ, trackW, trackH, sign, overlappedBogies)
	}

	// Exhaust muffler & tailpipe on right flank underneath hull.
	mufflerZ := (frontAxleZ + trackFrontZ) * 0.5
	b.steelTrim.addCylinder(
		mhlftVec3{railX + railW*0.9, railY - railH*0.25, mufflerZ + d*0.06},
		mhlftVec3{railX + railW*0.9, railY - railH*0.25, mufflerZ - d*0.12},
		railH*0.42, railH*0.42, 10, true, true,
	)
	b.steelTrim.addCylinder(
		mhlftVec3{railX + railW*0.9, railY - railH*0.25, mufflerZ - d*0.12},
		mhlftVec3{railX + railW*1.35, railY - railH*0.35, mufflerZ - d*0.19},
		railH*0.18, railH*0.18, 8, true, true,
	)

	// Front swept steel fenders over front steering wheels.
	fenderY := wheelR*2.0 + h*0.045
	for _, sign := range []float64{-1, 1} {
		fx := sign * (wheelCenterX - wheelW*0.06)
		fw := wheelW * 1.18
		// Top crown over tire
		b.armorDark.addBox(mhlftVec3{fx, fenderY, frontAxleZ}, fw, h*0.024, wheelR*1.65)
		// Forward sloping apron
		b.addFenderSlope(fx, fw, h*0.024,
			mhlftVec3{fx, fenderY, frontAxleZ + wheelR*0.80},
			mhlftVec3{fx, wheelR * 1.32, frontAxleZ + wheelR*1.34},
		)
		// Rear step running board linking front fender to track sponson
		b.addFenderSlope(fx, fw, h*0.024,
			mhlftVec3{fx, fenderY, frontAxleZ - wheelR*0.80},
			mhlftVec3{fx, railY + railH*0.65, frontAxleZ - wheelR*1.52},
		)
		b.armorDark.addBox(
			mhlftVec3{fx, railY + railH*0.65, (frontAxleZ - wheelR*1.52 + trackFrontZ) * 0.5},
			fw*0.92, h*0.024, math.Abs((frontAxleZ-wheelR*1.52)-trackFrontZ)+0.08,
		)
	}

	return frontAxleZ, trackFrontZ, trackRearZ, deckY
}

func (b *mhlftBuilder) addFenderSlope(fx, fw, thick float64, a, c mhlftVec3) {
	dir := c.sub(a)
	length := dir.len()
	if length <= 1e-5 {
		return
	}
	uz := dir.mul(1.0 / length)
	ux := mhlftVec3{1, 0, 0}
	uy := uz.cross(ux).norm()
	mid := a.add(c).mul(0.5)
	b.armorDark.addOrientedBox(mid, ux, uy, uz, fw, thick, length)
}

func (b *mhlftBuilder) buildFrontWheel(cx, cy, cz, radius, width, sideSign float64) {
	halfW := width * 0.5
	innerX := cx - sideSign*halfW
	outerX := cx + sideSign*halfW

	// Tire carcass cylinder (slightly inset so tread lugs touch y = 0).
	tireR := radius * 0.96
	b.rubberTire.addCylinder(
		mhlftVec3{innerX, cy, cz},
		mhlftVec3{outerX, cy, cz},
		tireR, tireR, 20, true, true,
	)

	// Deep off-road tread lugs around the tire circumference, extending to full radius (resting at y = 0).
	const lugCount = 16
	lugH := radius - tireR
	lugArc := 2.0 * math.Pi * radius / float64(lugCount) * 0.52
	for i := 0; i < lugCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(lugCount)
		// Align bottom lug squarely at ang = -pi/2 so tire rests cleanly on y = 0.
		rad := ang - math.Pi*0.5
		ny := math.Sin(rad)
		nz := math.Cos(rad)
		ur := mhlftVec3{0, ny, nz}
		ut := mhlftVec3{0, nz, -ny}
		ux := mhlftVec3{1, 0, 0}
		center := mhlftVec3{cx, cy + ny*(tireR+lugH*0.5), cz + nz*(tireR+lugH*0.5)}
		b.rubberTire.addOrientedBox(center, ux, ur, ut, width*0.94, lugH, lugArc)
	}

	// Steel wheel rim & bolted hub.
	rimR := radius * 0.56
	b.armorPrimary.addCylinder(
		mhlftVec3{innerX - sideSign*0.008, cy, cz},
		mhlftVec3{outerX + sideSign*0.008, cy, cz},
		rimR, rimR, 14, true, true,
	)
	hubR := radius * 0.22
	b.gunmetal.addCylinder(
		mhlftVec3{outerX + sideSign*0.004, cy, cz},
		mhlftVec3{outerX + sideSign*0.042, cy, cz},
		hubR, hubR*0.78, 10, false, true,
	)
	// Lug bolts around hub
	boltRingR := rimR * 0.62
	for i := 0; i < 6; i++ {
		a := 2.0 * math.Pi * float64(i) / 6.0
		bx := outerX + sideSign*0.016
		by := cy + math.Sin(a)*boltRingR
		bz := cz + math.Cos(a)*boltRingR
		b.steelTrim.addCylinder(
			mhlftVec3{bx - sideSign*0.012, by, bz},
			mhlftVec3{bx + sideSign*0.012, by, bz},
			radius*0.042, radius*0.042, 6, false, true,
		)
	}
}

func (b *mhlftBuilder) buildTrackAssembly(cx, frontZ, rearZ, trackW, trackH, sideSign float64, overlappedBogies bool) {
	halfW := trackW * 0.5
	innerX := cx - sideSign*halfW
	outerX := cx + sideSign*halfW

	beltThick := trackH * 0.085
	cleatH := trackH * 0.045
	beltBottomY := cleatH

	sprocketR := trackH * 0.34
	idlerR := trackH * 0.30
	sprocketY := beltBottomY + beltThick + sprocketR*1.12
	idlerY := beltBottomY + beltThick + idlerR*1.08

	// Drive sprocket (front) and rear idler wheel.
	b.gunmetal.addCylinder(
		mhlftVec3{innerX, sprocketY, frontZ},
		mhlftVec3{outerX, sprocketY, frontZ},
		sprocketR, sprocketR, 16, true, true,
	)
	// Sprocket teeth ring
	for i := 0; i < 12; i++ {
		ang := 2.0 * math.Pi * float64(i) / 12.0
		ny, nz := math.Sin(ang), math.Cos(ang)
		ur := mhlftVec3{0, ny, nz}
		ut := mhlftVec3{0, nz, -ny}
		ux := mhlftVec3{1, 0, 0}
		p := mhlftVec3{cx, sprocketY + ny*(sprocketR+beltThick*0.4), frontZ + nz*(sprocketR+beltThick*0.4)}
		b.steelTrim.addOrientedBox(p, ux, ur, ut, trackW*0.86, beltThick*0.7, sprocketR*0.18)
	}

	b.gunmetal.addCylinder(
		mhlftVec3{innerX, idlerY, rearZ},
		mhlftVec3{outerX, idlerY, rearZ},
		idlerR, idlerR, 14, true, true,
	)
	b.armorDark.addCylinder(
		mhlftVec3{outerX, idlerY, rearZ},
		mhlftVec3{outerX + sideSign*0.03, idlerY, rearZ},
		idlerR*0.45, idlerR*0.38, 10, false, true,
	)

	// Road-wheel bogies between front sprocket and rear idler.
	span := frontZ - rearZ
	groundFrontZ := frontZ - sprocketR*0.85
	groundRearZ := rearZ + idlerR*0.85
	groundSpan := groundFrontZ - groundRearZ

	if overlappedBogies {
		// Hanomag-style large interleaved/overlapped dished road wheels.
		const count = 5
		roadR := trackH * 0.31
		roadY := beltBottomY + beltThick + roadR
		for i := 0; i < count; i++ {
			t := float64(i) / float64(count-1)
			rz := groundRearZ + t*groundSpan
			offset := sideSign * trackW * 0.14
			if i%2 == 1 {
				offset = -offset
			}
			wx0 := cx + offset - trackW*0.18
			wx1 := cx + offset + trackW*0.18
			b.rubberTire.addCylinder(mhlftVec3{wx0, roadY, rz}, mhlftVec3{wx1, roadY, rz}, roadR, roadR, 14, true, true)
			b.armorPrimary.addCylinder(mhlftVec3{wx0 - 0.006, roadY, rz}, mhlftVec3{wx1 + 0.006, roadY, rz}, roadR*0.78, roadR*0.78, 12, true, true)
			b.gunmetal.addCylinder(mhlftVec3{wx0 - 0.014, roadY, rz}, mhlftVec3{wx1 + 0.014, roadY, rz}, roadR*0.26, roadR*0.26, 8, true, true)
		}
		// Longitudinal torsion-bar bogie frame behind wheels
		b.armorDark.addBox(mhlftVec3{innerX + sideSign*trackW*0.22, roadY + roadR*0.42, (frontZ + rearZ) * 0.5}, trackW*0.22, trackH*0.16, span*0.78)
	} else {
		// M3-style paired bogie trucks with vertical volute spring housing.
		roadR := trackH * 0.21
		roadY := beltBottomY + beltThick + roadR
		const wheelCount = 4
		for i := 0; i < wheelCount; i++ {
			t := float64(i) / float64(wheelCount-1)
			rz := groundRearZ + 0.08*groundSpan + t*(groundSpan*0.84)
			b.rubberTire.addCylinder(
				mhlftVec3{innerX + sideSign*trackW*0.08, roadY, rz},
				mhlftVec3{outerX - sideSign*trackW*0.08, roadY, rz},
				roadR, roadR, 12, true, true,
			)
			b.gunmetal.addCylinder(
				mhlftVec3{innerX + sideSign*trackW*0.05, roadY, rz},
				mhlftVec3{outerX - sideSign*trackW*0.05, roadY, rz},
				roadR*0.64, roadR*0.64, 10, true, true,
			)
		}
		// Central bogie volute spring suspension unit & bogie beam
		midZ := (groundFrontZ + groundRearZ) * 0.5
		b.armorDark.addBox(mhlftVec3{cx, roadY + roadR*0.78, midZ}, trackW*0.58, trackH*0.24, groundSpan*0.88)
		b.gunmetal.addCylinder(
			mhlftVec3{cx, roadY + roadR*0.65, midZ},
			mhlftVec3{cx, sprocketY + sprocketR*0.35, midZ},
			trackW*0.22, trackW*0.22, 10, true, true,
		)
	}

	// Top return roller supporting the upper track run.
	retR := trackH * 0.11
	retY := math.Max(sprocketY+sprocketR, idlerY+idlerR) - beltThick - retR
	b.gunmetal.addCylinder(
		mhlftVec3{innerX, retY, (frontZ + rearZ) * 0.5},
		mhlftVec3{outerX, retY, (frontZ + rearZ) * 0.5},
		retR, retR, 10, true, true,
	)

	// Continuous track belt loop defined by 6 perimeter waypoints (YZ plane).
	topFrontY := sprocketY + sprocketR + beltThick*0.5
	topRearY := idlerY + idlerR + beltThick*0.5
	midBottomY := beltBottomY + beltThick*0.5

	pts := []mhlftVec3{
		{cx, midBottomY, groundRearZ},
		{cx, midBottomY, groundFrontZ},
		{cx, sprocketY - sprocketR*0.18, frontZ + sprocketR + beltThick*0.4},
		{cx, topFrontY, frontZ},
		{cx, topRearY, rearZ},
		{cx, idlerY - idlerR*0.18, rearZ - idlerR - beltThick*0.4},
	}

	for i := 0; i < len(pts); i++ {
		a := pts[i]
		c := pts[(i+1)%len(pts)]
		seg := c.sub(a)
		segLen := seg.len()
		if segLen <= 1e-5 {
			continue
		}
		ut := seg.mul(1.0 / segLen)
		ux := mhlftVec3{1, 0, 0}
		// Outward normal in YZ plane: points away from track loop interior.
		// Track waypoints go CCW in (Z, Y): bottom rear->front (+Z), front up (+Y), top front->rear (-Z), rear down (-Y).
		// Wait: ut = (0,0,+1) on bottom -> outward is (0,-1,0) = ux.cross(ut) = (1,0,0)x(0,0,1) = (0,-1,0).
		outN := ux.cross(ut).norm()
		mid := a.add(c).mul(0.5)
		b.rubberTire.addOrientedBox(mid, ux, outN, ut, trackW, beltThick, segLen+beltThick*0.35)

		// Add raised steel/rubber track cleats along each segment.
		nCleats := int(math.Max(2, math.Round(segLen/(trackW*0.52))))
		for k := 0; k < nCleats; k++ {
			f := (float64(k) + 0.5) / float64(nCleats)
			cp := a.add(seg.mul(f)).add(outN.mul(beltThick*0.5 + cleatH*0.5))
			b.gunmetal.addOrientedBox(cp, ux, outN, ut, trackW*0.96, cleatH, segLen/float64(nCleats)*0.42)
		}
	}

	// Track upper armored mudguard / sponson shelf.
	guardY := math.Max(topFrontY, topRearY) + beltThick*0.85
	b.armorDark.addBox(mhlftVec3{cx, guardY, (frontZ + rearZ) * 0.5}, trackW*1.12, trackH*0.06, span+sprocketR+idlerR+0.12)
}

// buildHeadlightsAndTaillights adds hooded blackout headlights on front fenders and rear convoy taillights.
func (b *mhlftBuilder) buildHeadlightsAndTaillights(opts mhlftOptions, frontAxleZ, hoodHalfW, deckY float64) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	halfW := w * 0.5
	halfD := d * 0.5

	lampR := math.Min(w*0.048, h*0.046)
	lampY := deckY + h*0.14
	lampZ := frontAxleZ + d*0.095
	lampX := math.Min(halfW*0.74, hoodHalfW+lampR*2.2)

	for _, sign := range []float64{-1, 1} {
		lx := sign * lampX
		// Mounting bracket stem
		b.gunmetal.addBox(mhlftVec3{lx, lampY - lampR*1.15, lampZ - lampR*0.35}, lampR*0.45, lampR*1.2, lampR*0.45)
		// Cylindrical headlight bucket
		b.armorDark.addCylinder(
			mhlftVec3{lx, lampY, lampZ - lampR*1.25},
			mhlftVec3{lx, lampY, lampZ + lampR*0.45},
			lampR*0.78, lampR, 12, true, false,
		)
		// Blackout top hood visor
		b.gunmetal.addBox(mhlftVec3{lx, lampY + lampR*0.82, lampZ + lampR*0.58}, lampR*1.75, lampR*0.26, lampR*0.95)
		// Glowing lens disc
		b.headlightGlow.addCylinder(
			mhlftVec3{lx, lampY, lampZ + lampR*0.38},
			mhlftVec3{lx, lampY, lampZ + lampR*0.52},
			lampR*0.84, lampR*0.80, 12, false, true,
		)
		// Wire brush guard arch
		b.gunmetal.addBox(mhlftVec3{lx, lampY, lampZ + lampR*0.85}, lampR*2.1, lampR*0.14, lampR*0.14)
	}

	// Rear convoy taillights on rear hull corners.
	tailR := lampR * 0.58
	tailY := deckY + h*0.11
	tailZ := -halfD * 0.90
	tailX := halfW * 0.64
	for _, sign := range []float64{-1, 1} {
		tx := sign * tailX
		b.gunmetal.addBox(mhlftVec3{tx, tailY, tailZ}, tailR*2.4, tailR*1.8, tailR*1.3)
		b.taillightGlow.addCylinder(
			mhlftVec3{tx, tailY, tailZ - tailR*0.62},
			mhlftVec3{tx, tailY, tailZ - tailR*0.84},
			tailR*0.65, tailR*0.60, 10, false, true,
		)
	}
}

// buildUnditchingRoller adds the iconic M3 front bumper and cylindrical unditching roller.
func (b *mhlftBuilder) buildUnditchingRoller(opts mhlftOptions, deckY float64) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	halfW := w * 0.5
	halfD := d * 0.5

	rollerZ := halfD * 0.90
	rollerY := deckY * 0.72
	rollerR := math.Min(h*0.082, d*0.032)
	rollerHalfW := halfW * 0.78

	// Heavy bumper channel beam behind roller
	b.armorDark.addBox(mhlftVec3{0, rollerY + rollerR*0.15, rollerZ - rollerR*1.65}, halfW*1.76, rollerR*1.25, rollerR*0.85)
	// Mounting clevis arms
	for _, sign := range []float64{-1, 1} {
		ax := sign * (rollerHalfW + rollerR*0.28)
		b.gunmetal.addBox(mhlftVec3{ax, rollerY, rollerZ - rollerR*0.85}, rollerR*0.48, rollerR*1.1, rollerR*2.2)
		// Tow shackle loops
		b.steelTrim.addBox(mhlftVec3{sign * halfW * 0.42, rollerY + rollerR*0.95, rollerZ - rollerR*1.65}, rollerR*0.42, rollerR*0.65, rollerR*0.42)
	}
	// Steel unditching roller drum with end flanges
	b.steelTrim.addCylinder(
		mhlftVec3{-rollerHalfW, rollerY, rollerZ},
		mhlftVec3{rollerHalfW, rollerY, rollerZ},
		rollerR, rollerR, 14, true, true,
	)
	for _, sign := range []float64{-1, 1} {
		b.gunmetal.addCylinder(
			mhlftVec3{sign * (rollerHalfW - rollerR*0.15), rollerY, rollerZ},
			mhlftVec3{sign * (rollerHalfW + rollerR*0.45), rollerY, rollerZ},
			rollerR*0.42, rollerR*0.42, 10, true, true,
		)
	}
}

// buildPioneerStowage adds stowed pioneer tools (shovel/axe), canvas bedroll, and ammo boxes with seed variation.
func (b *mhlftBuilder) buildPioneerStowage(opts mhlftOptions, hullHalfW, deckY, rearZ, midZ float64) {
	h := opts.Height
	d := opts.Depth

	toolY := deckY + h*0.18
	toolLen := d * 0.17
	// Left flank: wooden-handled shovel + strapped canvas bedroll.
	lx := -(hullHalfW + 0.045)
	b.woodTools.addCylinder(
		mhlftVec3{lx, toolY, midZ + toolLen*0.35},
		mhlftVec3{lx, toolY, midZ - toolLen*0.55},
		0.018, 0.018, 8, true, true,
	)
	b.gunmetal.addBox(mhlftVec3{lx, toolY, midZ + toolLen*0.48}, 0.025, 0.14, 0.18)
	// Straps
	b.gunmetal.addBox(mhlftVec3{lx + 0.01, toolY, midZ + toolLen*0.05}, 0.045, 0.055, 0.03)
	b.gunmetal.addBox(mhlftVec3{lx + 0.01, toolY, midZ - toolLen*0.35}, 0.045, 0.055, 0.03)

	// Right flank: pioneer axe & stowed jerrycan / ammo box.
	rx := hullHalfW + 0.045
	b.woodTools.addCylinder(
		mhlftVec3{rx, toolY, midZ + toolLen*0.25},
		mhlftVec3{rx, toolY, midZ - toolLen*0.45},
		0.018, 0.018, 8, true, true,
	)
	b.steelTrim.addBox(mhlftVec3{rx, toolY + 0.03, midZ + toolLen*0.32}, 0.028, 0.13, 0.09)

	// Seed-varied canvas bedroll mounted along rear or side stowage rack.
	rollTilt := b.rng.rangeFloat(-0.04, 0.04)
	rollShiftZ := b.rng.rangeFloat(-0.08, 0.08)
	rollR := math.Min(h*0.068, 0.15)
	rollLen := hullHalfW * b.rng.rangeFloat(0.95, 1.32)
	rollY := deckY + h*0.34
	rollZ := rearZ - 0.08 - rollR*0.75 + rollShiftZ*0.15
	b.canvasStow.addCylinder(
		mhlftVec3{-rollLen * 0.5, rollY - rollTilt, rollZ},
		mhlftVec3{rollLen * 0.5, rollY + rollTilt, rollZ},
		rollR, rollR*0.95, 12, true, true,
	)
	// Canvas roll leather/webbing straps
	for _, sx := range []float64{-rollLen * 0.30, rollLen * 0.30} {
		b.gunmetal.addCylinder(
			mhlftVec3{sx - 0.025, rollY, rollZ},
			mhlftVec3{sx + 0.025, rollY, rollZ},
			rollR*1.06, rollR*1.06, 10, true, true,
		)
	}

	// Extra stowed wooden supply crate on one side sponson, position varied by seed.
	crateSide := 1.0
	if b.rng.float64() < 0.5 {
		crateSide = -1.0
	}
	crateZ := rearZ + d*b.rng.rangeFloat(0.10, 0.20)
	crateW := 0.24
	crateH := 0.20
	crateL := 0.42
	b.woodTools.addBox(mhlftVec3{crateSide * (hullHalfW + crateW*0.48), deckY + crateH*0.65, crateZ}, crateW, crateH, crateL)
	b.gunmetal.addBox(mhlftVec3{crateSide * (hullHalfW + crateW*0.48), deckY + crateH*0.65, crateZ}, crateW*1.04, crateH*0.14, crateL*1.04)
}

// buildLouveredHoodAndCab builds the classic M3 armored engine hood, louvered radiator shutters,
// hinged slotted windshield armor visor, and armored cab doors.
func (b *mhlftBuilder) buildLouveredHoodAndCab(opts mhlftOptions, frontAxleZ, deckY float64) (cabBackZ, hullHalfW, cabTopY float64) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	halfW := w * 0.5
	halfD := d * 0.5
	hullHalfW = halfW * 0.84

	hoodFrontZ := halfD * 0.78
	hoodBackZ := frontAxleZ - d*0.14
	hoodLen := hoodFrontZ - hoodBackZ
	hoodW := w * 0.48
	hoodH := h * 0.32
	hoodBaseY := deckY - h*0.02
	hoodTopY := hoodBaseY + hoodH

	// Engine hood main armored box & slightly sloped top bonnet.
	b.armorPrimary.addTaperedBox(0, hoodBaseY, hoodTopY, hoodBackZ, hoodFrontZ, hoodBackZ, hoodFrontZ-d*0.015, hoodW*0.52, hoodW*0.46)

	// Recessed radiator frame & angled horizontal armored radiator louvers.
	radW := hoodW * 0.78
	radH := hoodH * 0.78
	radY := hoodBaseY + hoodH*0.50
	b.armorDark.addBox(mhlftVec3{0, radY, hoodFrontZ - 0.01}, radW, radH, 0.05)
	const louverCount = 7
	for i := 0; i < louverCount; i++ {
		t := (float64(i) + 0.5) / float64(louverCount)
		ly := (radY - radH*0.44) + t*(radH*0.88)
		uz := mhlftVec3{0, 0.38, 0.925}.norm()
		ux := mhlftVec3{1, 0, 0}
		uy := uz.cross(ux).norm()
		b.gunmetal.addOrientedBox(mhlftVec3{0, ly, hoodFrontZ + 0.012}, ux, uy, uz, radW*0.92, 0.016, 0.055)
	}

	// Side engine cooling louvers along hood flanks.
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < 6; i++ {
			lz := hoodBackZ + hoodLen*(0.18+0.12*float64(i))
			b.armorDark.addBox(mhlftVec3{sign * (hoodW * 0.50), hoodBaseY + hoodH*0.56, lz}, 0.024, hoodH*0.44, 0.032)
		}
	}

	// Cab cowl & armored windshield frame with hinged slotted armor visor.
	cabFrontZ := hoodBackZ
	cabBackZ = cabFrontZ - d*0.21
	cabH := h * 0.36
	cabTopY = hoodTopY + cabH*0.72
	wallT := math.Max(0.045, w*0.024)

	// Cab floor & front firewall bulkhead
	b.armorDark.addBox(mhlftVec3{0, deckY, (cabFrontZ + cabBackZ) * 0.5}, hullHalfW*2.0, wallT*1.2, cabFrontZ-cabBackZ)
	b.armorPrimary.addBox(mhlftVec3{0, hoodBaseY + hoodH*0.5, cabFrontZ}, hullHalfW*2.0, hoodH, wallT*1.3)

	// Cab side doors with lower armored panels & upper hinged window shutters.
	doorLen := cabFrontZ - cabBackZ
	doorMidZ := (cabFrontZ + cabBackZ) * 0.5
	for _, sign := range []float64{-1, 1} {
		dx := sign * (hullHalfW - wallT*0.5)
		b.armorPrimary.addBox(mhlftVec3{dx, deckY + hoodH*0.52, doorMidZ}, wallT, hoodH*0.96, doorLen)
		// Door hinges & handle
		b.gunmetal.addBox(mhlftVec3{dx + sign*wallT*0.65, deckY + hoodH*0.72, cabFrontZ - 0.05}, 0.03, 0.06, 0.05)
		b.gunmetal.addBox(mhlftVec3{dx + sign*wallT*0.65, deckY + hoodH*0.28, cabFrontZ - 0.05}, 0.03, 0.06, 0.05)
		b.gunmetal.addBox(mhlftVec3{dx + sign*wallT*0.65, deckY + hoodH*0.68, cabBackZ + 0.10}, 0.03, 0.03, 0.11)
	}

	// Slotted armored windshield visor (angled slightly backward from top of cowl).
	visorH := cabTopY - hoodTopY
	visorTilt := 0.22 // radians tilted back
	visorMidY := hoodTopY + visorH*0.5
	visorMidZ := cabFrontZ - math.Sin(visorTilt)*visorH*0.5
	ux := mhlftVec3{1, 0, 0}
	uy := mhlftVec3{0, math.Cos(visorTilt), -math.Sin(visorTilt)}.norm()
	uz := ux.cross(uy).norm()

	// Main armored windshield shutter plate
	b.armorPrimary.addOrientedBox(mhlftVec3{0, visorMidY, visorMidZ}, ux, uy, uz, hullHalfW*1.92, visorH, wallT*1.1)
	// Twin rectangular armored vision slits with vision glass & top rain hoods
	for _, sign := range []float64{-1, 1} {
		slitX := sign * hullHalfW * 0.44
		slitW := hullHalfW * 0.56
		slitH := visorH * 0.24
		slitCenter := mhlftVec3{slitX, visorMidY + visorH*0.04, visorMidZ}.add(uz.mul(wallT * 0.62))
		b.visionGlass.addOrientedBox(slitCenter, ux, uy, uz, slitW, slitH, 0.018)
		// Armored slit frame / raised flap visor
		flapCenter := slitCenter.add(uy.mul(slitH * 0.62)).add(uz.mul(0.035))
		b.gunmetal.addOrientedBox(flapCenter, ux, uy, uz, slitW*1.08, 0.022, 0.085)
	}
	// Cab side A-pillars
	for _, sign := range []float64{-1, 1} {
		b.armorDark.addBeam(
			mhlftVec3{sign * (hullHalfW - wallT*0.5), hoodTopY, cabFrontZ},
			mhlftVec3{sign * (hullHalfW - wallT*0.5), cabTopY, cabFrontZ - math.Sin(visorTilt)*visorH},
			wallT*1.1, wallT*1.1,
		)
	}

	// Driver & co-driver cab seats + steering wheel.
	seatY := deckY + h*0.13
	for _, sign := range []float64{-1, 1} {
		sx := sign * hullHalfW * 0.44
		b.canvasStow.addBox(mhlftVec3{sx, seatY, doorMidZ - 0.04}, hullHalfW*0.58, 0.09, 0.42)
		b.canvasStow.addBox(mhlftVec3{sx, seatY + 0.24, cabBackZ + 0.14}, hullHalfW*0.58, 0.42, 0.08)
	}
	// Steering column and wheel on left side (-X)
	wheelCenter := mhlftVec3{-hullHalfW * 0.44, hoodTopY - 0.04, cabFrontZ - 0.22}
	b.gunmetal.addCylinder(
		mhlftVec3{-hullHalfW * 0.44, deckY + 0.08, cabFrontZ - 0.04},
		wheelCenter,
		0.022, 0.022, 8, true, true,
	)
	b.rubberTire.addCylinder(
		wheelCenter.add(mhlftVec3{0, -0.02, -0.02}),
		wheelCenter.add(mhlftVec3{0, 0.02, 0.02}),
		0.17, 0.17, 12, true, true,
	)

	// Rivet strips along hood & cab beltline.
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < 6; i++ {
			rz := cabBackZ + float64(i)*((cabFrontZ-cabBackZ)/5.0)
			b.steelTrim.addBox(mhlftVec3{sign * (hullHalfW + 0.008), hoodTopY - 0.04, rz}, 0.016, 0.016, 0.016)
		}
	}

	return cabBackZ, hullHalfW, cabTopY
}

// buildPintleMG builds a rotating pedestal pintle heavy machine gun at pivot (px, py, pz) rotated by yawRad.
func (b *mhlftBuilder) buildPintleMG(pivot mhlftVec3, yawRad, scale float64, withShield bool) {
	ux := mhlftRotY(mhlftVec3{1, 0, 0}, yawRad)
	uy := mhlftVec3{0, 1, 0}
	uz := mhlftRotY(mhlftVec3{0, 0, 1}, yawRad)

	// Pedestal post & tripod collar
	postH := 0.56 * scale
	b.gunmetal.addCylinder(pivot, pivot.add(uy.mul(postH)), 0.042*scale, 0.036*scale, 10, true, true)
	b.gunmetal.addCylinder(pivot, pivot.add(uy.mul(0.06*scale)), 0.11*scale, 0.09*scale, 10, true, true)

	// Cradle & pintle yoke
	cradle := pivot.add(uy.mul(postH + 0.08*scale))
	b.gunmetal.addOrientedBox(cradle, ux, uy, uz, 0.13*scale, 0.12*scale, 0.16*scale)

	// Machine gun receiver body
	gunY := cradle.add(uy.mul(0.08 * scale))
	b.gunmetal.addOrientedBox(gunY.add(uz.mul(0.06*scale)), ux, uy, uz, 0.11*scale, 0.13*scale, 0.52*scale)

	// Perforated barrel cooling jacket & heavy barrel
	barrelStart := gunY.add(uz.mul(0.32 * scale))
	barrelMid := gunY.add(uz.mul(0.68 * scale))
	barrelEnd := gunY.add(uz.mul(1.04 * scale))
	b.gunmetal.addCylinder(barrelStart, barrelMid, 0.036*scale, 0.034*scale, 10, true, true)
	b.steelTrim.addCylinder(barrelMid, barrelEnd, 0.022*scale, 0.019*scale, 10, true, true)
	// Conical flash hider
	b.gunmetal.addCylinder(barrelEnd, barrelEnd.add(uz.mul(0.08*scale)), 0.019*scale, 0.030*scale, 8, false, true)

	// Side-mounted ammunition box
	b.armorDark.addOrientedBox(gunY.add(ux.mul(-0.14*scale)).add(uz.mul(0.08*scale)), ux, uy, uz, 0.14*scale, 0.18*scale, 0.24*scale)

	// Rear spade grips
	for _, sign := range []float64{-1, 1} {
		gripBase := gunY.add(uz.mul(-0.22 * scale)).add(ux.mul(sign * 0.07 * scale))
		b.woodTools.addCylinder(gripBase.add(uy.mul(-0.07*scale)), gripBase.add(uy.mul(0.07*scale)), 0.016*scale, 0.016*scale, 8, true, true)
	}

	if withShield {
		// Sloped armored gun shield mounted forward of receiver
		shieldC := gunY.add(uz.mul(0.28 * scale)).add(uy.mul(0.07 * scale))
		sUy := uy.mul(0.95).add(uz.mul(-0.31)).norm()
		sUz := ux.cross(sUy).norm()
		b.armorPrimary.addOrientedBox(shieldC, ux, sUy, sUz, 0.56*scale, 0.42*scale, 0.028*scale)
		// Wing side plates on shield
		for _, sign := range []float64{-1, 1} {
			wingC := shieldC.add(ux.mul(sign * 0.30 * scale)).add(uz.mul(-0.06 * scale))
			wUx := ux.mul(0.75).add(uz.mul(-sign * 0.66)).norm()
			wUz := wUx.cross(sUy).norm()
			b.armorPrimary.addOrientedBox(wingC, wUx, sUy, wUz, 0.16*scale, 0.40*scale, 0.026*scale)
		}
	}
}

// buildTransport constructs the classic WWII M3 open-top armored personnel carrier half-track.
func (b *mhlftBuilder) buildTransport(opts mhlftOptions) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	halfD := d * 0.5

	frontAxleZ, _, trackRearZ, deckY := b.buildChassisAndRunningGear(opts, false)
	b.buildUnditchingRoller(opts, deckY)
	cabBackZ, hullHalfW, _ := b.buildLouveredHoodAndCab(opts, frontAxleZ, deckY)
	b.buildHeadlightsAndTaillights(opts, frontAxleZ, w*0.24, deckY)

	// Open-top armored troop compartment extending from cabBackZ to rearZ.
	rearZ := -halfD * 0.88
	bayLen := cabBackZ - rearZ
	bayMidZ := (cabBackZ + rearZ) * 0.5
	wallH := h * 0.42
	wallT := math.Max(0.045, w*0.024)
	wallTopY := deckY + wallH

	// Troop bay floor deck with anti-slip ribs
	b.armorDark.addBox(mhlftVec3{0, deckY, bayMidZ}, hullHalfW*2.0, wallT*1.2, bayLen)
	for i := 0; i < 5; i++ {
		rz := rearZ + bayLen*(0.15+0.17*float64(i))
		b.gunmetal.addBox(mhlftVec3{0, deckY + wallT*0.7, rz}, hullHalfW*1.65, 0.015, 0.04)
	}

	// Left & right armored side walls
	for _, sign := range []float64{-1, 1} {
		wx := sign * (hullHalfW - wallT*0.5)
		b.armorPrimary.addBox(mhlftVec3{wx, deckY + wallH*0.5, bayMidZ}, wallT, wallH, bayLen)
		// Top perimeter skate rail for MG mount
		b.steelTrim.addBox(mhlftVec3{wx - sign*wallT*0.75, wallTopY - 0.04, bayMidZ}, 0.032, 0.045, bayLen*0.94)
		// Interior troop benches (wooden slats + canvas seat cushions)
		benchX := sign * (hullHalfW - wallT - 0.21)
		b.woodTools.addBox(mhlftVec3{benchX, deckY + 0.34, bayMidZ + 0.05}, 0.34, 0.045, bayLen*0.80)
		b.canvasStow.addBox(mhlftVec3{benchX, deckY + 0.38, bayMidZ + 0.05}, 0.31, 0.042, bayLen*0.76)
		// Bench support legs
		for _, f := range []float64{-0.32, 0.0, 0.32} {
			b.gunmetal.addBox(mhlftVec3{benchX - sign*0.11, deckY + 0.17, bayMidZ + f*bayLen}, 0.035, 0.32, 0.035)
		}
		// Exterior armor rivet line
		for i := 0; i < 8; i++ {
			rz := rearZ + bayLen*(0.08+0.12*float64(i))
			b.steelTrim.addBox(mhlftVec3{sign * (hullHalfW + 0.008), wallTopY - 0.06, rz}, 0.016, 0.016, 0.016)
		}
	}

	// Rear armored wall with central troop access door, hinges, and rear tow pintle.
	doorW := hullHalfW * 0.72
	sidePanelW := hullHalfW - doorW*0.5
	for _, sign := range []float64{-1, 1} {
		px := sign * (doorW*0.5 + sidePanelW*0.5)
		b.armorPrimary.addBox(mhlftVec3{px, deckY + wallH*0.5, rearZ}, sidePanelW, wallH, wallT)
	}
	// Recessed rear armored door with hinges and latch
	b.armorPrimary.addBox(mhlftVec3{0, deckY + wallH*0.48, rearZ - 0.012}, doorW*0.96, wallH*0.92, wallT*0.95)
	b.gunmetal.addBox(mhlftVec3{doorW * 0.48, deckY + wallH*0.72, rearZ - wallT*0.7}, 0.06, 0.05, 0.03)
	b.gunmetal.addBox(mhlftVec3{doorW * 0.48, deckY + wallH*0.26, rearZ - wallT*0.7}, 0.06, 0.05, 0.03)
	b.steelTrim.addBox(mhlftVec3{-doorW * 0.34, deckY + wallH*0.52, rearZ - wallT*0.7}, 0.04, 0.12, 0.03)
	// Rear tow pintle hook
	b.gunmetal.addBox(mhlftVec3{0, deckY - 0.08, rearZ - 0.09}, 0.14, 0.12, 0.16)

	// Pedestal pintle machine gun behind the cab, rotated by -turret yaw.
	yawRad := opts.Turret * math.Pi / 180.0
	mgPivot := mhlftVec3{0, wallTopY - 0.36, cabBackZ - bayLen*0.18}
	b.buildPintleMG(mgPivot, yawRad, h/2.32, false)

	// Side stowage & pioneer tools.
	b.buildPioneerStowage(opts, hullHalfW, deckY, rearZ, (cabBackZ+trackRearZ)*0.5)
}

// buildRecon constructs the faceted sloped-armor Hanomag-style reconnaissance half-track.
func (b *mhlftBuilder) buildRecon(opts mhlftOptions) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	halfW := w * 0.5
	halfD := d * 0.5

	frontAxleZ, _, trackRearZ, deckY := b.buildChassisAndRunningGear(opts, true)

	// Heavy angled armored front bumper with tow shackles & width indicator poles.
	bumperZ := halfD * 0.87
	bumperY := deckY * 0.72
	b.armorDark.addBox(mhlftVec3{0, bumperY, bumperZ}, halfW*1.68, h*0.075, d*0.035)
	for _, sign := range []float64{-1, 1} {
		// Tow shackle
		b.gunmetal.addBox(mhlftVec3{sign * halfW * 0.45, bumperY, bumperZ + 0.09}, 0.07, 0.08, 0.12)
		// Width indicator pole with ball tip
		poleBase := mhlftVec3{sign * halfW * 0.82, bumperY + 0.04, bumperZ}
		poleTop := poleBase.add(mhlftVec3{0, h * 0.24, 0})
		b.steelTrim.addCylinder(poleBase, poleTop, 0.011, 0.009, 6, true, true)
		b.steelTrim.addCylinder(poleTop, poleTop.add(mhlftVec3{0, 0.035, 0}), 0.024, 0.018, 8, true, true)
	}

	// Faceted hexagonal / boat-shaped sloped armor hull.
	// Lower hull flares outward from chassis deckY up to mid-belt Y; upper hull slopes inward to rim Y.
	noseTipZ := halfD * 0.82
	glacisTopZ := frontAxleZ - d*0.06
	cabFrontZ := glacisTopZ - d*0.04
	rearBottomZ := -halfD * 0.86
	rearTopZ := -halfD * 0.76

	beltY := deckY + h*0.20
	rimY := deckY + h*0.44
	noseTopY := deckY + h*0.30

	lowerHalfW := halfW * 0.58
	beltHalfW := halfW * 0.86
	topHalfW := halfW * 0.64
	noseBeltHalfW := halfW * 0.42
	noseTopHalfW := halfW * 0.30

	// Sloped faceted engine nose compartment (tapered hexagonal prow).
	b.armorPrimary.addTaperedBox(0, deckY-0.06, beltY, cabFrontZ, noseTipZ, cabFrontZ, noseTipZ+0.04, lowerHalfW*0.72, noseBeltHalfW)
	b.armorPrimary.addTaperedBox(0, beltY, noseTopY, cabFrontZ, noseTipZ+0.04, cabFrontZ, noseTipZ-d*0.08, noseBeltHalfW, noseTopHalfW)
	// Armored engine air-intake slats on sloped nose flanks
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < 4; i++ {
			iz := cabFrontZ + (noseTipZ-cabFrontZ)*(0.22+0.16*float64(i))
			b.armorDark.addBox(mhlftVec3{sign * (noseBeltHalfW*0.85 + 0.02), beltY + (noseTopY-beltY)*0.35, iz}, 0.03, 0.07, 0.09)
		}
	}

	// Main lower hull tub (flaring outward from lowerHalfW to beltHalfW).
	b.armorPrimary.addTaperedBox(0, deckY-0.06, beltY, rearBottomZ, cabFrontZ, rearBottomZ-0.04, cabFrontZ, lowerHalfW, beltHalfW)

	// Open-top upper sloped armor walls (leaning inward from beltHalfW to topHalfW).
	wallT := math.Max(0.042, w*0.022)
	// Left & right upper sloped armor plates
	b.armorPrimary.addSlopedWall(
		mhlftVec3{-beltHalfW, beltY, cabFrontZ},
		mhlftVec3{-beltHalfW, beltY, rearBottomZ - 0.04},
		mhlftVec3{-topHalfW, rimY, rearTopZ},
		mhlftVec3{-topHalfW, rimY, cabFrontZ - d*0.08},
		wallT,
	)
	b.armorPrimary.addSlopedWall(
		mhlftVec3{beltHalfW, beltY, rearBottomZ - 0.04},
		mhlftVec3{beltHalfW, beltY, cabFrontZ},
		mhlftVec3{topHalfW, rimY, cabFrontZ - d*0.08},
		mhlftVec3{topHalfW, rimY, rearTopZ},
		wallT,
	)

	// Sloped front cab visor plate (from noseTopY up to rimY).
	visorBotZ := cabFrontZ
	visorTopZ := cabFrontZ - d*0.08
	b.armorPrimary.addSlopedWall(
		mhlftVec3{-beltHalfW * 0.94, beltY, visorBotZ},
		mhlftVec3{beltHalfW * 0.94, beltY, visorBotZ},
		mhlftVec3{topHalfW * 0.98, rimY, visorTopZ},
		mhlftVec3{-topHalfW * 0.98, rimY, visorTopZ},
		wallT*1.15,
	)
	// Overhead forward cab armor roof strip (characteristic Hanomag partial roof)
	roofBackZ := visorTopZ - d*0.18
	b.armorPrimary.addBox(mhlftVec3{0, rimY, (visorTopZ + roofBackZ) * 0.5}, topHalfW*1.96, wallT, visorTopZ-roofBackZ)

	// Twin hooded driver/commander vision ports on the sloped cab front plate.
	vDir := mhlftVec3{0, rimY - beltY, visorTopZ - visorBotZ}.norm()
	vN := mhlftVec3{1, 0, 0}.cross(vDir).norm()
	for _, sign := range []float64{-1, 1} {
		vp := mhlftVec3{sign * topHalfW * 0.44, beltY + (rimY-beltY)*0.58, visorBotZ + (visorTopZ-visorBotZ)*0.58}.add(vN.mul(wallT * 0.65))
		b.visionGlass.addOrientedBox(vp, mhlftVec3{1, 0, 0}, vDir, vN, topHalfW*0.44, 0.065, 0.018)
		b.gunmetal.addOrientedBox(vp.add(vDir.mul(0.045)).add(vN.mul(0.03)), mhlftVec3{1, 0, 0}, vDir, vN, topHalfW*0.50, 0.024, 0.075)
	}

	// Sloped rear armored hull plate with twin rear entry doors.
	b.armorPrimary.addSlopedWall(
		mhlftVec3{beltHalfW * 0.94, beltY, rearBottomZ - 0.04},
		mhlftVec3{-beltHalfW * 0.94, beltY, rearBottomZ - 0.04},
		mhlftVec3{-topHalfW * 0.98, rimY, rearTopZ},
		mhlftVec3{topHalfW * 0.98, rimY, rearTopZ},
		wallT,
	)
	// Rear door seam & handles
	b.gunmetal.addBeam(
		mhlftVec3{0, beltY + 0.04, rearBottomZ - 0.06},
		mhlftVec3{0, rimY - 0.04, rearTopZ - 0.03},
		0.03, 0.03,
	)

	// Side fender stowage lockers (classic Hanomag triangular/boxy fender bins).
	for _, sign := range []float64{-1, 1} {
		b.armorDark.addBox(mhlftVec3{sign * (beltHalfW - 0.06), beltY - 0.02, (cabFrontZ + rearBottomZ) * 0.46}, 0.22, 0.22, d*0.24)
	}

	// Interior floor, bench seats, and radio transceiver rack.
	b.armorDark.addBox(mhlftVec3{0, deckY + 0.03, (cabFrontZ + rearBottomZ) * 0.5}, lowerHalfW*1.8, 0.04, cabFrontZ-rearBottomZ-0.12)
	for _, sign := range []float64{-1, 1} {
		b.canvasStow.addBox(mhlftVec3{sign * lowerHalfW * 0.62, deckY + 0.30, (roofBackZ + rearTopZ) * 0.5}, 0.28, 0.07, (roofBackZ-rearTopZ)*0.72)
	}
	// Radio rack inside left-rear corner
	b.gunmetal.addBox(mhlftVec3{-lowerHalfW * 0.52, deckY + 0.36, roofBackZ - 0.35}, 0.26, 0.34, 0.32)

	// Tall radio whip antenna with armored ceramic base pot (seed-varied lean).
	antLeanX := b.rng.rangeFloat(-0.08, 0.08)
	antLeanZ := b.rng.rangeFloat(-0.14, -0.04)
	antBase := mhlftVec3{-topHalfW * 0.86, rimY + 0.02, roofBackZ - 0.22}
	b.gunmetal.addCylinder(antBase, antBase.add(mhlftVec3{0, 0.12, 0}), 0.055, 0.038, 8, true, true)
	antTip := antBase.add(mhlftVec3{antLeanX, h * 0.62, antLeanZ})
	b.steelTrim.addCylinder(antBase.add(mhlftVec3{0, 0.11, 0}), antTip, 0.012, 0.005, 6, true, true)

	// Forward shielded pintle MG on cab roof edge, rotated by -turret yaw.
	yawRad := opts.Turret * math.Pi / 180.0
	mgPivot := mhlftVec3{0, rimY - 0.24, roofBackZ + 0.06}
	b.buildPintleMG(mgPivot, yawRad, h/2.20, true)

	b.buildHeadlightsAndTaillights(opts, frontAxleZ, noseBeltHalfW, deckY)
	b.buildPioneerStowage(opts, beltHalfW*0.92, deckY, rearBottomZ, (cabFrontZ+trackRearZ)*0.5)
}

// buildAntiAir constructs the self-propelled anti-aircraft half-track with rear rotating armored tub turret
// and quad elevated autocannon barrels with side drum magazines.
func (b *mhlftBuilder) buildAntiAir(opts mhlftOptions) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	halfD := d * 0.5

	frontAxleZ, _, trackRearZ, deckY := b.buildChassisAndRunningGear(opts, false)
	b.buildUnditchingRoller(opts, deckY)
	cabBackZ, hullHalfW, _ := b.buildLouveredHoodAndCab(opts, frontAxleZ, deckY)
	b.buildHeadlightsAndTaillights(opts, frontAxleZ, w*0.24, deckY)

	// Rear flatbed gun platform with low-profile / folded-down armored side panels for 360-degree AA traverse.
	rearZ := -halfD * 0.88
	bayLen := cabBackZ - rearZ
	bayMidZ := (cabBackZ + rearZ) * 0.5
	wallT := math.Max(0.045, w*0.024)
	lowWallH := h * 0.16

	// Heavy steel gun deck
	b.armorDark.addBox(mhlftVec3{0, deckY, bayMidZ}, hullHalfW*2.04, wallT*1.4, bayLen)
	// Low side rails & folded-down drop-side armor panels
	for _, sign := range []float64{-1, 1} {
		wx := sign * (hullHalfW - wallT*0.5)
		b.armorPrimary.addBox(mhlftVec3{wx, deckY + lowWallH*0.5, bayMidZ}, wallT, lowWallH, bayLen)
		// Folded-out armored flap hanging alongside sponson
		b.armorPrimary.addBox(mhlftVec3{sign * (hullHalfW + wallT*0.75), deckY - lowWallH*0.35, bayMidZ}, wallT*0.85, lowWallH*1.15, bayLen*0.88)
	}
	// Rear low tailgate
	b.armorPrimary.addBox(mhlftVec3{0, deckY + lowWallH*0.5, rearZ}, hullHalfW*2.0, lowWallH, wallT)

	// Turret ring & rotating Maxson-style quad autocannon armored tub turret.
	turretCenter := mhlftVec3{0, deckY + wallT*0.8, bayMidZ - bayLen*0.04}
	scale := math.Min(w/2.26, h/2.68)
	ringR := hullHalfW * 0.74
	b.gunmetal.addCylinder(
		turretCenter,
		turretCenter.add(mhlftVec3{0, 0.14 * scale, 0}),
		ringR, ringR*0.95, 18, true, true,
	)

	yawRad := opts.Turret * math.Pi / 180.0
	ux := mhlftRotY(mhlftVec3{1, 0, 0}, yawRad)
	uy := mhlftVec3{0, 1, 0}
	uz := mhlftRotY(mhlftVec3{0, 0, 1}, yawRad)

	tubBase := turretCenter.add(uy.mul(0.14 * scale))
	tubH := 0.78 * scale
	tubR := ringR * 0.84

	// Faceted open-back armored gunner's tub (front + angled side shields).
	b.armorPrimary.addOrientedBox(tubBase.add(uy.mul(0.06*scale)), ux, uy, uz, tubR*1.55, 0.10*scale, tubR*1.45)
	// Front sloped armor shield
	sUy := uy.mul(0.94).add(uz.mul(-0.34)).norm()
	sUz := ux.cross(sUy).norm()
	b.armorPrimary.addOrientedBox(tubBase.add(uz.mul(tubR*0.64)).add(uy.mul(tubH*0.52)), ux, sUy, sUz, tubR*1.16, tubH, 0.045*scale)
	// Angled side armor cheeks
	for _, sign := range []float64{-1, 1} {
		cheekC := tubBase.add(ux.mul(sign * tubR * 0.68)).add(uz.mul(tubR * 0.10)).add(uy.mul(tubH * 0.46))
		cUx := ux.mul(0.88).add(uz.mul(-sign * 0.47)).norm()
		cUz := cUx.cross(uy).norm()
		b.armorPrimary.addOrientedBox(cheekC, cUx, uy, cUz, 0.045*scale, tubH*0.88, tubR*1.12)
	}

	// Gunner seat & reflex sight ring inside tub.
	b.canvasStow.addOrientedBox(tubBase.add(uz.mul(-tubR*0.26)).add(uy.mul(0.28*scale)), ux, uy, uz, 0.34*scale, 0.08*scale, 0.34*scale)
	b.canvasStow.addOrientedBox(tubBase.add(uz.mul(-tubR*0.44)).add(uy.mul(0.50*scale)), ux, uy, uz, 0.32*scale, 0.38*scale, 0.07*scale)
	// Sight post & optics ring
	sightPos := tubBase.add(uz.mul(tubR * 0.46)).add(uy.mul(tubH + 0.14*scale))
	b.gunmetal.addCylinder(tubBase.add(uz.mul(tubR*0.46)).add(uy.mul(tubH*0.8)), sightPos, 0.018*scale, 0.018*scale, 8, true, true)
	b.visionGlass.addCylinder(sightPos.add(uz.mul(-0.03*scale)), sightPos.add(uz.mul(0.03*scale)), 0.065*scale, 0.065*scale, 10, true, true)

	// Elevation trunnion axle & quad elevated autocannon barrels + large round drum magazines.
	elevDeg := 32.0 + b.rng.rangeFloat(-4.0, 6.0)
	elevRad := elevDeg * math.Pi / 180.0
	gunFwd := uz.mul(math.Cos(elevRad)).add(uy.mul(math.Sin(elevRad))).norm()
	gunUp := ux.cross(gunFwd).norm()

	trunnionY := tubBase.add(uy.mul(tubH * 0.72)).add(uz.mul(tubR * 0.12))
	b.gunmetal.addCylinder(
		trunnionY.add(ux.mul(-tubR*1.18)),
		trunnionY.add(ux.mul(tubR*1.18)),
		0.055*scale, 0.055*scale, 12, true, true,
	)

	// Two pairs of stacked autocannons (left & right of the armored tub).
	for _, side := range []float64{-1, 1} {
		bankX := side * (tubR * 0.94)
		// Drum magazine ("tombstone" ammo chest) mounted outboard of each gun pair
		drumCenter := trunnionY.add(ux.mul(bankX + side*0.24*scale)).add(gunFwd.mul(0.08 * scale))
		b.armorDark.addCylinder(
			drumCenter.add(ux.mul(-0.09*scale)),
			drumCenter.add(ux.mul(0.09*scale)),
			0.22*scale, 0.22*scale, 14, true, true,
		)
		b.steelTrim.addCylinder(
			drumCenter.add(ux.mul(side*0.09*scale)),
			drumCenter.add(ux.mul(side*0.12*scale)),
			0.09*scale, 0.08*scale, 10, false, true,
		)

		for _, tier := range []float64{-1, 1} {
			gunOrigin := trunnionY.add(ux.mul(bankX)).add(gunUp.mul(tier * 0.13 * scale))
			// Receiver block
			b.gunmetal.addOrientedBox(gunOrigin.add(gunFwd.mul(0.05*scale)), ux, gunUp, gunFwd, 0.12*scale, 0.12*scale, 0.58*scale)
			// Perforated cooling shroud
			b.gunmetal.addCylinder(
				gunOrigin.add(gunFwd.mul(0.32*scale)),
				gunOrigin.add(gunFwd.mul(0.76*scale)),
				0.042*scale, 0.038*scale, 10, true, true,
			)
			// Long heavy autocannon barrel
			b.steelTrim.addCylinder(
				gunOrigin.add(gunFwd.mul(0.74*scale)),
				gunOrigin.add(gunFwd.mul(1.52*scale)),
				0.026*scale, 0.020*scale, 10, true, true,
			)
			// Flared AA flash suppressor cone
			b.gunmetal.addCylinder(
				gunOrigin.add(gunFwd.mul(1.50*scale)),
				gunOrigin.add(gunFwd.mul(1.64*scale)),
				0.020*scale, 0.036*scale, 10, false, true,
			)
		}
	}

	b.buildPioneerStowage(opts, hullHalfW, deckY, rearZ, (cabBackZ+trackRearZ)*0.5)
}

func mhlftBuild(opts mhlftOptions) (*scenemodel.Built, mhlftReport, error) {
	opts = mhlftResolveOptions(opts)
	b := mhlftNewBuilder(opts.Seed)

	switch opts.Style {
	case "recon":
		b.buildRecon(opts)
	case "antiair":
		b.buildAntiAir(opts)
	default:
		b.buildTransport(opts)
	}

	pal := mhlftResolvePalette(opts.Style, opts.Lit)
	slots := []struct {
		sub  *mhlftSubmesh
		spec mhlftMaterialSpec
	}{
		{b.armorPrimary, pal.armorPrimary},
		{b.armorDark, pal.armorDark},
		{b.gunmetal, pal.gunmetal},
		{b.rubberTire, pal.rubberTire},
		{b.steelTrim, pal.steelTrim},
		{b.canvasStow, pal.canvasStow},
		{b.woodTools, pal.woodTools},
		{b.visionGlass, pal.visionGlass},
		{b.headlightGlow, pal.headlightGlow},
		{b.taillightGlow, pal.taillightGlow},
	}

	// Ground geometry cleanly at y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.sub.positions {
				sl.sub.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:      sl.spec.name,
				BaseColor: math3d.Vec4{X: sl.spec.color[0], Y: sl.spec.color[1], Z: sl.spec.color[2], W: 1},
				Emissive:  math3d.Vec3{X: sl.spec.emissive[0], Y: sl.spec.emissive[1], Z: sl.spec.emissive[2]},
				Roughness: sl.spec.roughness,
				Metallic:  sl.spec.metallic,
			},
		})
		matNames = append(matNames, sl.spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("halftrack")
	if err := root.AddChild(node); err != nil {
		return nil, mhlftReport{}, fmt.Errorf("gen mesh halftrack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"halftrack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "halftrack",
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

	rep := mhlftReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Turret:    opts.Turret,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhlftCleanVec3(bMin),
		BoundsMax: mhlftCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhlftCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mhlftWriteGLB(outPath string, opts mhlftOptions) (mhlftReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhlftReport{}, errors.New("gen mesh halftrack: output path is required")
	}

	built, rep, err := mhlftBuild(opts)
	if err != nil {
		return mhlftReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhlftReport{}, fmt.Errorf("gen mesh halftrack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhlftReport{}, fmt.Errorf("gen mesh halftrack: mkdir: %w", err)
	}
	if err := mhlftWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhlftReport{}, fmt.Errorf("gen mesh halftrack: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mhlftWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhalftrack-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
