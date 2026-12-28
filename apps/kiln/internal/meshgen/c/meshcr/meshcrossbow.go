package meshcr

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshcrossbowCommand = &clikit.Command{
	Name:    "meshcrossbow",
	Summary: "Generate procedural medieval arbalest, repeating chu-ko-nu, tactical compound, pistol, gothic, and mounted crossbow GLBs",
	Define:  mxcbDefine,
}

type mxcbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Bolt      bool       `json:"bolt"`
	Scope     bool       `json:"scope"`
	Drawn     bool       `json:"drawn"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mxcbResult struct {
	clikit.Result
	mxcbReport
}

type mxcbOptions struct {
	Preset string
	Finish string
	Scale  float64
	Bolt   bool
	Scope  bool
	Drawn  bool
	Seed   int64
}

func mxcbDefaultOptions() mxcbOptions {
	return mxcbOptions{
		Preset: "arbalest",
		Finish: "",
		Scale:  1.0,
		Bolt:   true,
		Scope:  false,
		Drawn:  false,
		Seed:   42,
	}
}

func mxcbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mxcbDefaultOptions()
	var (
		outPath string
		preset  string
		scale   float64
		bolt    bool
		scope   bool
		drawn   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "crossbow `style`: arbalest, repeating, tactical, pistol, gothic, or mounted")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform world `scale` multiplier (> 0)")
	fs.BoolVar(&bolt, "bolt", defaults.Bolt, "include a loaded bolt on the flight rail")
	fs.BoolVar(&scope, "scope", defaults.Scope, "mount an optical scope or aperture sight on the upper rail")
	fs.BoolVar(&drawn, "drawn", defaults.Drawn, "draw the bowstring back to the latch (false = braced rest pose)")
	fs.StringVar(&finish, "finish", defaults.Finish, "material `finish`: medieval, tactical, gothic, or hunter (default: style-matched)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crossbow takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crossbow needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "arbalest", "repeating", "tactical", "pistol", "gothic", "mounted":
		default:
			return clikit.Usagef("-style must be arbalest, repeating, tactical, pistol, gothic, or mounted, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "medieval", "tactical", "gothic", "hunter":
			default:
				return clikit.Usagef("-finish must be medieval, tactical, gothic, or hunter, got %q", finish)
			}
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := mxcbOptions{
			Preset: preset,
			Finish: finish,
			Scale:  scale,
			Bolt:   bolt,
			Scope:  scope,
			Drawn:  drawn,
			Seed:   seed,
		}

		rep, err := mxcbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mxcbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcrossbow"},
			mxcbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, bolt=%t, scope=%t, drawn=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Bolt, rep.Scope, rep.Drawn, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Vector & Mesh Builder Primitives ---

type mxcbVec3 struct {
	x, y, z float64
}

func (v mxcbVec3) add(o mxcbVec3) mxcbVec3 { return mxcbVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mxcbVec3) sub(o mxcbVec3) mxcbVec3 { return mxcbVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mxcbVec3) scale(s float64) mxcbVec3 {
	return mxcbVec3{v.x * s, v.y * s, v.z * s}
}
func (v mxcbVec3) dot(o mxcbVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mxcbVec3) cross(o mxcbVec3) mxcbVec3 {
	return mxcbVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mxcbVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mxcbVec3) norm() mxcbVec3 {
	l := v.length()
	if l < 1e-12 {
		return mxcbVec3{0, 1, 0}
	}
	return mxcbVec3{v.x / l, v.y / l, v.z / l}
}
func mxcbLerp3(a, b mxcbVec3, t float64) mxcbVec3 {
	return mxcbVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

type mxcbBuf struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mxcbBuf) addVert(p, n mxcbVec3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mxcbBuf) addTri(p0, p1, p2 mxcbVec3, uv0, uv1, uv2 [2]float64) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	c := e1.cross(e2)
	if c.length() < 1e-12 {
		return
	}
	n := c.norm()
	i0 := b.addVert(p0, n, uv0[0], uv0[1])
	i1 := b.addVert(p1, n, uv1[0], uv1[1])
	i2 := b.addVert(p2, n, uv2[0], uv2[1])
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mxcbBuf) addQuad(p0, p1, p2, p3 mxcbVec3, u0, v0, u1, v1 float64) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	c := e1.cross(e2)
	if c.length() < 1e-12 {
		c = p2.sub(p0).cross(p3.sub(p0))
		if c.length() < 1e-12 {
			return
		}
	}
	n := c.norm()
	i0 := b.addVert(p0, n, u0, v0)
	i1 := b.addVert(p1, n, u1, v0)
	i2 := b.addVert(p2, n, u1, v1)
	i3 := b.addVert(p3, n, u0, v1)
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

// mxcbAddBox adds an axis-aligned box with outward normals and box UVs.
func (b *mxcbBuf) addBox(cx, cy, cz, sx, sy, sz float64) {
	b.addOrientedBox(
		mxcbVec3{cx, cy, cz},
		mxcbVec3{1, 0, 0},
		mxcbVec3{0, 1, 0},
		mxcbVec3{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

// mxcbAddOrientedBox adds an oriented box given center, orthonormal axes (right, up, fwd), and half-extents.
func (b *mxcbBuf) addOrientedBox(center, right, up, fwd mxcbVec3, hx, hy, hz float64) {
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	r := right.norm().scale(hx)
	u := up.norm().scale(hy)
	f := fwd.norm().scale(hz)

	c000 := center.sub(r).sub(u).sub(f)
	c100 := center.add(r).sub(u).sub(f)
	c110 := center.add(r).add(u).sub(f)
	c010 := center.sub(r).add(u).sub(f)
	c001 := center.sub(r).sub(u).add(f)
	c101 := center.add(r).sub(u).add(f)
	c111 := center.add(r).add(u).add(f)
	c011 := center.sub(r).add(u).add(f)

	// +Z front
	b.addQuad(c001, c101, c111, c011, 0, 0, 1, 1)
	// -Z back
	b.addQuad(c100, c000, c010, c110, 0, 0, 1, 1)
	// +X right
	b.addQuad(c101, c100, c110, c111, 0, 0, 1, 1)
	// -X left
	b.addQuad(c000, c001, c011, c010, 0, 0, 1, 1)
	// +Y top
	b.addQuad(c011, c111, c110, c010, 0, 0, 1, 1)
	// -Y bottom
	b.addQuad(c000, c100, c101, c001, 0, 0, 1, 1)
}

// mxcbOrthoFrame returns two orthonormal vectors perpendicular to tangent t.
func mxcbOrthoFrame(t mxcbVec3) (mxcbVec3, mxcbVec3) {
	ref := mxcbVec3{0, 1, 0}
	if math.Abs(t.dot(ref)) > 0.92 {
		ref = mxcbVec3{1, 0, 0}
	}
	u := ref.cross(t).norm()
	v := t.cross(u).norm()
	return u, v
}

// mxcbAddCylinder adds a closed cylinder or frustum between p0 (radius r0) and p1 (radius r1).
func (b *mxcbBuf) addCylinder(p0, p1 mxcbVec3, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-7 {
		return
	}
	t := axis.scale(1.0 / length)
	u, v := mxcbOrthoFrame(t)

	ring0 := make([]mxcbVec3, segs)
	ring1 := make([]mxcbVec3, segs)
	norms := make([]mxcbVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := u.scale(ca).add(v.scale(sa))
		ring0[i] = p0.add(dir.scale(r0))
		ring1[i] = p1.add(dir.scale(r1))
		norms[i] = dir.norm()
	}

	// Side wall with smooth radial normals.
	baseIdx := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		k := i % segs
		uf := float64(i) / float64(segs)
		b.addVert(ring0[k], norms[k], uf, 0)
		b.addVert(ring1[k], norms[k], uf, 1)
	}
	for i := 0; i < segs; i++ {
		a0 := baseIdx + uint32(i*2)
		a1 := a0 + 1
		b0 := a0 + 2
		b1 := a0 + 3
		b.idx = append(b.idx, a0, b0, b1, a0, b1, a1)
	}

	// Bottom cap (-t normal).
	if r0 > 1e-7 {
		nt := t.scale(-1)
		c0 := b.addVert(p0, nt, 0.5, 0.5)
		capStart := uint32(len(b.pos))
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			b.addVert(ring0[i], nt, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			b.idx = append(b.idx, c0, capStart+uint32(ni), capStart+uint32(i))
		}
	}

	// Top cap (+t normal).
	if r1 > 1e-7 {
		c1 := b.addVert(p1, t, 0.5, 0.5)
		capStart := uint32(len(b.pos))
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			b.addVert(ring1[i], t, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			b.idx = append(b.idx, c1, capStart+uint32(i), capStart+uint32(ni))
		}
	}
}

// mxcbAddTube sweeps a circular tube along a 3D polyline with optional end caps.
func (b *mxcbBuf) addTube(pts []mxcbVec3, radii []float64, segs int, capped bool) {
	if len(pts) < 2 || len(radii) != len(pts) {
		return
	}
	if segs < 3 {
		segs = 3
	}

	n := len(pts)
	tangents := make([]mxcbVec3, n)
	for i := 0; i < n; i++ {
		switch i {
		case 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case n - 1:
			tangents[i] = pts[n-1].sub(pts[n-2]).norm()
		default:
			t0 := pts[i].sub(pts[i-1]).norm()
			t1 := pts[i+1].sub(pts[i]).norm()
			sum := t0.add(t1)
			if sum.length() < 1e-9 {
				tangents[i] = t0
			} else {
				tangents[i] = sum.norm()
			}
		}
	}

	u, v := mxcbOrthoFrame(tangents[0])
	rings := make([][]mxcbVec3, n)
	ringNrms := make([][]mxcbVec3, n)
	for i := 0; i < n; i++ {
		if i > 0 {
			// Parallel transport u onto plane perpendicular to tangents[i].
			u = u.sub(tangents[i].scale(u.dot(tangents[i])))
			if u.length() < 1e-6 {
				u, v = mxcbOrthoFrame(tangents[i])
			} else {
				u = u.norm()
				v = tangents[i].cross(u).norm()
			}
		}
		r := radii[i]
		rings[i] = make([]mxcbVec3, segs)
		ringNrms[i] = make([]mxcbVec3, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			dir := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
			rings[i][j] = pts[i].add(dir.scale(r))
			ringNrms[i][j] = dir.norm()
		}
	}

	ringStride := segs + 1
	baseIdx := uint32(len(b.pos))
	for i := 0; i < n; i++ {
		vf := float64(i) / float64(n-1)
		for j := 0; j <= segs; j++ {
			k := j % segs
			uf := float64(j) / float64(segs)
			b.addVert(rings[i][k], ringNrms[i][k], uf, vf)
		}
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			a0 := baseIdx + uint32(i*ringStride+j)
			a1 := a0 + 1
			b0 := a0 + uint32(ringStride)
			b1 := b0 + 1
			b.idx = append(b.idx, a0, a1, b1, a0, b1, b0)
		}
	}

	if capped {
		if radii[0] > 1e-7 {
			nt := tangents[0].scale(-1)
			c0 := b.addVert(pts[0], nt, 0.5, 0.5)
			start := uint32(len(b.pos))
			for j := 0; j < segs; j++ {
				b.addVert(rings[0][j], nt, 0.5, 0.5)
			}
			for j := 0; j < segs; j++ {
				nj := (j + 1) % segs
				b.idx = append(b.idx, c0, start+uint32(nj), start+uint32(j))
			}
		}
		if radii[n-1] > 1e-7 {
			nt := tangents[n-1]
			c1 := b.addVert(pts[n-1], nt, 0.5, 0.5)
			start := uint32(len(b.pos))
			for j := 0; j < segs; j++ {
				b.addVert(rings[n-1][j], nt, 0.5, 0.5)
			}
			for j := 0; j < segs; j++ {
				nj := (j + 1) % segs
				b.idx = append(b.idx, c1, start+uint32(j), start+uint32(nj))
			}
		}
	}
}

// mxcbLoftSection describes a chamfered-rectangle cross section along a lofted spine.
type mxcbLoftSection struct {
	center mxcbVec3
	right  mxcbVec3
	up     mxcbVec3
	hw     float64 // half-width along right
	hh     float64 // half-height along up
	chamf  float64 // chamfer ratio in [0, 0.45]
}

// mxcbAddLoft sweeps chamfered-rectangle profiles along ordered sections and caps both ends.
func (b *mxcbBuf) addLoft(secs []mxcbLoftSection) {
	if len(secs) < 2 {
		return
	}
	rings := make([][8]mxcbVec3, len(secs))
	for i, s := range secs {
		c := math.Max(0.02, math.Min(0.45, s.chamf))
		r := s.right.norm()
		u := s.up.norm()
		hw, hh := s.hw, s.hh
		cw, ch := hw*(1-c), hh*(1-c)
		// 8-point CCW loop when viewed from +fwd (where right x up = fwd).
		pts2D := [8][2]float64{
			{cw, hh},
			{hw, ch},
			{hw, -ch},
			{cw, -hh},
			{-cw, -hh},
			{-hw, -ch},
			{-hw, ch},
			{-cw, hh},
		}
		for k := 0; k < 8; k++ {
			rings[i][k] = s.center.add(r.scale(pts2D[k][0])).add(u.scale(pts2D[k][1]))
		}
	}

	for i := 0; i < len(secs)-1; i++ {
		v0 := float64(i) / float64(len(secs)-1)
		v1 := float64(i+1) / float64(len(secs)-1)
		for k := 0; k < 8; k++ {
			nk := (k + 1) % 8
			u0 := float64(k) / 8.0
			u1 := float64(k+1) / 8.0
			b.addQuad(rings[i][nk], rings[i][k], rings[i+1][k], rings[i+1][nk], u1, v0, u0, v1)
		}
	}

	// Start cap (facing -fwd).
	s0 := secs[0]
	for k := 0; k < 8; k++ {
		nk := (k + 1) % 8
		b.addTri(s0.center, rings[0][nk], rings[0][k], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
	}
	// End cap (facing +fwd).
	sn := secs[len(secs)-1]
	last := len(secs) - 1
	for k := 0; k < 8; k++ {
		nk := (k + 1) % 8
		b.addTri(sn.center, rings[last][k], rings[last][nk], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
	}
}

// --- Material Finishes & Palettes ---

type mxcbMatSpec struct {
	name      string
	color     [3]float32
	metallic  float32
	roughness float32
	emissive  math3d.Vec3
}

type mxcbPalette struct {
	stock     mxcbMatSpec
	limbs     mxcbMatSpec
	str       mxcbMatSpec
	hardware  mxcbMatSpec
	scopeLens mxcbMatSpec
	boltShaft mxcbMatSpec
	boltHead  mxcbMatSpec
	boltVane  mxcbMatSpec
}

func mxcbSRGB(r, g, b uint8) [3]float32 {
	conv := func(c uint8) float32 {
		x := float64(c) / 255.0
		if x <= 0.04045 {
			return float32(x / 12.92)
		}
		return float32(math.Pow((x+0.055)/1.055, 2.4))
	}
	return [3]float32{conv(r), conv(g), conv(b)}
}

func mxcbDefaultFinishFor(preset string) string {
	switch preset {
	case "tactical":
		return "tactical"
	case "gothic":
		return "gothic"
	case "pistol":
		return "hunter"
	default:
		return "medieval"
	}
}

func mxcbPaletteFor(finish string) mxcbPalette {
	switch finish {
	case "tactical":
		return mxcbPalette{
			stock:     mxcbMatSpec{name: "crossbow_stock", color: mxcbSRGB(34, 37, 42), metallic: 0.08, roughness: 0.62},
			limbs:     mxcbMatSpec{name: "crossbow_limbs", color: mxcbSRGB(48, 52, 58), metallic: 0.25, roughness: 0.38},
			str:       mxcbMatSpec{name: "crossbow_string", color: mxcbSRGB(210, 74, 48), metallic: 0.0, roughness: 0.70},
			hardware:  mxcbMatSpec{name: "crossbow_hardware", color: mxcbSRGB(78, 84, 92), metallic: 0.88, roughness: 0.32},
			scopeLens: mxcbMatSpec{name: "crossbow_scope_glass", color: mxcbSRGB(36, 158, 128), metallic: 0.15, roughness: 0.08, emissive: math3d.Vec3{X: 0.02, Y: 0.10, Z: 0.07}},
			boltShaft: mxcbMatSpec{name: "crossbow_bolt_shaft", color: mxcbSRGB(40, 42, 46), metallic: 0.15, roughness: 0.36},
			boltHead:  mxcbMatSpec{name: "crossbow_bolt_head", color: mxcbSRGB(185, 192, 200), metallic: 0.94, roughness: 0.20},
			boltVane:  mxcbMatSpec{name: "crossbow_bolt_fletching", color: mxcbSRGB(226, 86, 36), metallic: 0.0, roughness: 0.52},
		}
	case "gothic":
		return mxcbPalette{
			stock:     mxcbMatSpec{name: "crossbow_stock", color: mxcbSRGB(44, 30, 32), metallic: 0.05, roughness: 0.50},
			limbs:     mxcbMatSpec{name: "crossbow_limbs", color: mxcbSRGB(54, 58, 68), metallic: 0.85, roughness: 0.28},
			str:       mxcbMatSpec{name: "crossbow_string", color: mxcbSRGB(186, 188, 196), metallic: 0.12, roughness: 0.58},
			hardware:  mxcbMatSpec{name: "crossbow_hardware", color: mxcbSRGB(206, 210, 218), metallic: 0.95, roughness: 0.22},
			scopeLens: mxcbMatSpec{name: "crossbow_scope_glass", color: mxcbSRGB(175, 38, 54), metallic: 0.12, roughness: 0.08, emissive: math3d.Vec3{X: 0.14, Y: 0.02, Z: 0.03}},
			boltShaft: mxcbMatSpec{name: "crossbow_bolt_shaft", color: mxcbSRGB(56, 36, 32), metallic: 0.05, roughness: 0.55},
			boltHead:  mxcbMatSpec{name: "crossbow_bolt_head", color: mxcbSRGB(232, 236, 244), metallic: 0.96, roughness: 0.14},
			boltVane:  mxcbMatSpec{name: "crossbow_bolt_fletching", color: mxcbSRGB(148, 26, 36), metallic: 0.0, roughness: 0.68},
		}
	case "hunter":
		return mxcbPalette{
			stock:     mxcbMatSpec{name: "crossbow_stock", color: mxcbSRGB(92, 66, 44), metallic: 0.04, roughness: 0.58},
			limbs:     mxcbMatSpec{name: "crossbow_limbs", color: mxcbSRGB(74, 82, 62), metallic: 0.30, roughness: 0.44},
			str:       mxcbMatSpec{name: "crossbow_string", color: mxcbSRGB(198, 178, 138), metallic: 0.0, roughness: 0.76},
			hardware:  mxcbMatSpec{name: "crossbow_hardware", color: mxcbSRGB(138, 114, 72), metallic: 0.84, roughness: 0.34},
			scopeLens: mxcbMatSpec{name: "crossbow_scope_glass", color: mxcbSRGB(54, 120, 196), metallic: 0.15, roughness: 0.08, emissive: math3d.Vec3{X: 0.02, Y: 0.05, Z: 0.10}},
			boltShaft: mxcbMatSpec{name: "crossbow_bolt_shaft", color: mxcbSRGB(146, 114, 76), metallic: 0.04, roughness: 0.56},
			boltHead:  mxcbMatSpec{name: "crossbow_bolt_head", color: mxcbSRGB(152, 158, 166), metallic: 0.90, roughness: 0.26},
			boltVane:  mxcbMatSpec{name: "crossbow_bolt_fletching", color: mxcbSRGB(64, 126, 62), metallic: 0.0, roughness: 0.65},
		}
	default: // medieval
		return mxcbPalette{
			stock:     mxcbMatSpec{name: "crossbow_stock", color: mxcbSRGB(106, 66, 38), metallic: 0.02, roughness: 0.60},
			limbs:     mxcbMatSpec{name: "crossbow_limbs", color: mxcbSRGB(98, 104, 114), metallic: 0.88, roughness: 0.30},
			str:       mxcbMatSpec{name: "crossbow_string", color: mxcbSRGB(214, 198, 166), metallic: 0.0, roughness: 0.80},
			hardware:  mxcbMatSpec{name: "crossbow_hardware", color: mxcbSRGB(156, 126, 68), metallic: 0.86, roughness: 0.34},
			scopeLens: mxcbMatSpec{name: "crossbow_scope_glass", color: mxcbSRGB(92, 154, 188), metallic: 0.10, roughness: 0.09, emissive: math3d.Vec3{X: 0.02, Y: 0.04, Z: 0.06}},
			boltShaft: mxcbMatSpec{name: "crossbow_bolt_shaft", color: mxcbSRGB(154, 118, 76), metallic: 0.02, roughness: 0.62},
			boltHead:  mxcbMatSpec{name: "crossbow_bolt_head", color: mxcbSRGB(168, 174, 182), metallic: 0.92, roughness: 0.24},
			boltVane:  mxcbMatSpec{name: "crossbow_bolt_fletching", color: mxcbSRGB(168, 44, 38), metallic: 0.0, roughness: 0.72},
		}
	}
}

type mxcbBuffers struct {
	stock     mxcbBuf
	limbs     mxcbBuf
	str       mxcbBuf
	hardware  mxcbBuf
	scopeLens mxcbBuf
	boltShaft mxcbBuf
	boltHead  mxcbBuf
	boltVane  mxcbBuf
}

func (mb *mxcbBuffers) all() []*mxcbBuf {
	return []*mxcbBuf{
		&mb.stock, &mb.limbs, &mb.str, &mb.hardware,
		&mb.scopeLens, &mb.boltShaft, &mb.boltHead, &mb.boltVane,
	}
}

// --- Shared Component Builders ---

// mxcbAddStirrup adds a U/D-shaped foot stirrup protruding forward (+Z) from zBase.
func mxcbAddStirrup(buf *mxcbBuf, zBase, yCenter, halfW, depth, tubeR float64, pointed bool) {
	var pts []mxcbVec3
	if pointed {
		pts = []mxcbVec3{
			{-halfW * 0.65, yCenter, zBase},
			{-halfW, yCenter - 0.008, zBase + depth*0.42},
			{-halfW * 0.65, yCenter - 0.012, zBase + depth*0.80},
			{0, yCenter - 0.014, zBase + depth*1.08},
			{halfW * 0.65, yCenter - 0.012, zBase + depth*0.80},
			{halfW, yCenter - 0.008, zBase + depth*0.42},
			{halfW * 0.65, yCenter, zBase},
		}
	} else {
		pts = []mxcbVec3{
			{-halfW * 0.65, yCenter, zBase},
			{-halfW, yCenter - 0.006, zBase + depth*0.36},
			{-halfW * 0.88, yCenter - 0.010, zBase + depth*0.86},
			{-halfW * 0.35, yCenter - 0.012, zBase + depth},
			{halfW * 0.35, yCenter - 0.012, zBase + depth},
			{halfW * 0.88, yCenter - 0.010, zBase + depth*0.86},
			{halfW, yCenter - 0.006, zBase + depth*0.36},
			{halfW * 0.65, yCenter, zBase},
		}
	}
	radii := make([]float64, len(pts))
	for i := range radii {
		radii[i] = tubeR
	}
	buf.addTube(pts, radii, 8, true)
	// Mounting collar into front of stock.
	buf.addBox(0, yCenter, zBase-0.012, halfW*1.45, tubeR*2.4, 0.024)
}

// mxcbAddBowString adds a taut bowstring from leftTip to rightTip, optionally drawn back to latchPos.
func mxcbAddBowString(buf *mxcbBuf, leftTip, rightTip, latchPos mxcbVec3, drawn bool, radius float64) mxcbVec3 {
	if drawn {
		midL := mxcbLerp3(leftTip, latchPos, 0.5)
		midR := mxcbLerp3(latchPos, rightTip, 0.5)
		pts := []mxcbVec3{leftTip, midL, latchPos, midR, rightTip}
		radii := []float64{radius, radius, radius * 1.25, radius, radius}
		buf.addTube(pts, radii, 8, true)
		return latchPos
	}
	mid := mxcbLerp3(leftTip, rightTip, 0.5)
	pts := []mxcbVec3{leftTip, mid, rightTip}
	radii := []float64{radius, radius * 1.15, radius}
	buf.addTube(pts, radii, 8, true)
	return mid
}

// mxcbAddBolt adds a crossbow bolt (quarrel) along +Z starting at tailPos.
func mxcbAddBolt(mb *mxcbBuffers, tailPos mxcbVec3, length, shaftR float64, vaneCount int, gothicHead bool) {
	headLen := length * 0.14
	shaftEnd := mxcbVec3{tailPos.x, tailPos.y, tailPos.z + length - headLen}

	// Cylindrical shaft.
	mb.boltShaft.addCylinder(tailPos, shaftEnd, shaftR, shaftR*0.95, 10)
	// Nock collar at tail.
	mb.hardware.addCylinder(
		mxcbVec3{tailPos.x, tailPos.y, tailPos.z - shaftR*1.2},
		mxcbVec3{tailPos.x, tailPos.y, tailPos.z + shaftR*1.4},
		shaftR*1.25, shaftR*1.15, 8,
	)

	// Broadhead ferrule and faceted diamond tip.
	ferruleEnd := mxcbVec3{shaftEnd.x, shaftEnd.y, shaftEnd.z + headLen*0.25}
	tipPos := mxcbVec3{shaftEnd.x, shaftEnd.y, shaftEnd.z + headLen}
	mb.boltHead.addCylinder(shaftEnd, ferruleEnd, shaftR*1.15, shaftR*1.30, 8)

	bladeW := shaftR * 3.1
	bladeH := shaftR * 1.6
	if gothicHead {
		bladeW = shaftR * 3.6
		bladeH = shaftR * 2.4
	}
	shoulderZ := ferruleEnd.z + headLen*0.18
	left := mxcbVec3{shaftEnd.x - bladeW, shaftEnd.y, shoulderZ}
	right := mxcbVec3{shaftEnd.x + bladeW, shaftEnd.y, shoulderZ}
	top := mxcbVec3{shaftEnd.x, shaftEnd.y + bladeH, shoulderZ}
	bot := mxcbVec3{shaftEnd.x, shaftEnd.y - bladeH, shoulderZ}
	base := ferruleEnd

	// Forward faces to tip.
	mb.boltHead.addTri(top, right, tipPos, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	mb.boltHead.addTri(right, bot, tipPos, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	mb.boltHead.addTri(bot, left, tipPos, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	mb.boltHead.addTri(left, top, tipPos, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	// Rear bevels to ferrule.
	mb.boltHead.addTri(right, top, base, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	mb.boltHead.addTri(bot, right, base, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	mb.boltHead.addTri(left, bot, base, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	mb.boltHead.addTri(top, left, base, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})

	// Fletching vanes near tail.
	if vaneCount < 2 {
		vaneCount = 2
	}
	vaneLen := length * 0.22
	vaneH := shaftR * 3.0
	vaneThick := math.Max(0.0014, shaftR*0.32)
	zStart := tailPos.z + length*0.04
	zMid := zStart + vaneLen*0.5

	for i := 0; i < vaneCount; i++ {
		var ang float64
		if vaneCount == 2 {
			// Horizontal quarrel vanes clear the rail groove.
			if i == 0 {
				ang = 0.22
			} else {
				ang = math.Pi - 0.22
			}
		} else {
			// 3-vane tactical layout (top-left, top-right, bottom-cocked).
			ang = math.Pi/6 + float64(i)*2*math.Pi/3
		}
		radDir := mxcbVec3{math.Cos(ang), math.Sin(ang), 0}
		sideDir := mxcbVec3{-math.Sin(ang), math.Cos(ang), 0}
		center := mxcbVec3{tailPos.x, tailPos.y, zMid}.add(radDir.scale(shaftR + vaneH*0.48))
		mb.boltVane.addOrientedBox(center, sideDir, radDir, mxcbVec3{0, 0, 1}, vaneThick*0.5, vaneH*0.5, vaneLen*0.5)
	}
}

// mxcbAddOpticalScope mounts a tubular optical scope with rings, turrets, and glass lenses.
func mxcbAddOpticalScope(mb *mxcbBuffers, zCenter, yBase, scale float64) {
	railH := 0.012 * scale
	ringH := 0.026 * scale
	tubeY := yBase + railH + ringH
	tubeLen := 0.22 * scale
	tubeR := 0.014 * scale
	objR := 0.022 * scale
	ocuR := 0.019 * scale

	// Base rail riser.
	mb.hardware.addBox(0, yBase+railH*0.5, zCenter, 0.022*scale, railH, tubeLen*0.72)

	// Front and rear scope rings.
	for _, dz := range []float64{-tubeLen * 0.22, tubeLen * 0.22} {
		z := zCenter + dz
		mb.hardware.addBox(0, yBase+railH+ringH*0.45, z, 0.024*scale, ringH*0.9, 0.016*scale)
		mb.hardware.addCylinder(
			mxcbVec3{0, tubeY, z - 0.010*scale},
			mxcbVec3{0, tubeY, z + 0.010*scale},
			tubeR*1.22, tubeR*1.22, 12,
		)
	}

	// Main scope tube, objective bell (+Z), and ocular bell (-Z).
	mb.hardware.addCylinder(
		mxcbVec3{0, tubeY, zCenter - tubeLen*0.32},
		mxcbVec3{0, tubeY, zCenter + tubeLen*0.28},
		tubeR, tubeR, 14,
	)
	mb.hardware.addCylinder(
		mxcbVec3{0, tubeY, zCenter + tubeLen*0.28},
		mxcbVec3{0, tubeY, zCenter + tubeLen*0.50},
		tubeR, objR, 14,
	)
	mb.hardware.addCylinder(
		mxcbVec3{0, tubeY, zCenter - tubeLen*0.50},
		mxcbVec3{0, tubeY, zCenter - tubeLen*0.32},
		ocuR, tubeR, 14,
	)

	// Elevation (top) and windage (right) adjustment turrets.
	mb.hardware.addCylinder(
		mxcbVec3{0, tubeY + tubeR*0.85, zCenter},
		mxcbVec3{0, tubeY + tubeR*1.75, zCenter},
		0.0085*scale, 0.0085*scale, 10,
	)
	mb.hardware.addCylinder(
		mxcbVec3{tubeR * 0.85, tubeY, zCenter},
		mxcbVec3{tubeR * 1.75, tubeY, zCenter},
		0.0085*scale, 0.0085*scale, 10,
	)

	// Objective and ocular optical glass lenses.
	mb.scopeLens.addCylinder(
		mxcbVec3{0, tubeY, zCenter + tubeLen*0.48},
		mxcbVec3{0, tubeY, zCenter + tubeLen*0.51},
		objR*0.86, objR*0.84, 14,
	)
	mb.scopeLens.addCylinder(
		mxcbVec3{0, tubeY, zCenter - tubeLen*0.51},
		mxcbVec3{0, tubeY, zCenter - tubeLen*0.48},
		ocuR*0.84, ocuR*0.86, 14,
	)
}

// mxcbAddSolidProd builds a symmetric left/right tapered recurve bow prod (steel or composite).
// Returns the left and right bowstring nock tip positions.
func mxcbAddSolidProd(mb *mxcbBuffers, zMount, yMount, halfSpan, sweepBack, rootW, rootH, tipW, tipH float64, drawn bool) (mxcbVec3, mxcbVec3) {
	flex := 0.0
	if drawn {
		flex = halfSpan * 0.14
	}
	const steps = 10
	var leftTip, rightTip mxcbVec3

	for _, side := range []float64{-1, 1} {
		secs := make([]mxcbLoftSection, steps+1)
		pts := make([]mxcbVec3, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			x := side * (0.02 + t*(halfSpan-0.02))
			// Smooth parabolic sweep with subtle recurve tip reflex.
			z := zMount - (sweepBack+flex)*t*t + (sweepBack*0.18)*math.Pow(t, 4)
			y := yMount + 0.004*math.Sin(t*math.Pi)
			pts[i] = mxcbVec3{x, y, z}
		}
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			var tan mxcbVec3
			switch i {
			case 0:
				tan = pts[1].sub(pts[0]).norm()
			case steps:
				tan = pts[steps].sub(pts[steps-1]).norm()
			default:
				tan = pts[i+1].sub(pts[i-1]).norm()
			}
			up := mxcbVec3{0, 1, 0}
			thickDir := up.cross(tan).norm()
			if side < 0 {
				// Keep consistent winding for mirrored limb.
				thickDir = tan.cross(up).norm()
			}
			hw := (rootW*(1-t) + tipW*t) * 0.5
			hh := (rootH*(1-t) + tipH*t) * 0.5
			secs[i] = mxcbLoftSection{
				center: pts[i],
				right:  thickDir,
				up:     up,
				hw:     hw,
				hh:     hh,
				chamf:  0.22,
			}
		}
		mb.limbs.addLoft(secs)

		// Limb tip nock cap.
		tip := pts[steps]
		mb.hardware.addBox(tip.x, tip.y, tip.z, 0.014, tipH*1.35, tipW*1.35)
		if side < 0 {
			leftTip = mxcbVec3{tip.x, tip.y, tip.z - tipW*0.6}
		} else {
			rightTip = mxcbVec3{tip.x, tip.y, tip.z - tipW*0.6}
		}
	}
	return leftTip, rightTip
}

// mxcbAddFlightTrack adds a grooved top bolt rail along Z from zBack to zFront.
func mxcbAddFlightTrack(mb *mxcbBuffers, zBack, zFront, yTop, railW, railH float64) {
	length := zFront - zBack
	zMid := (zBack + zFront) * 0.5
	sideW := railW * 0.34
	// Left and right raised cheeks forming a central flight groove.
	mb.hardware.addBox(-railW*0.33, yTop+railH*0.5, zMid, sideW, railH, length)
	mb.hardware.addBox(railW*0.33, yTop+railH*0.5, zMid, sideW, railH, length)
	// Groove floor.
	mb.hardware.addBox(0, yTop+railH*0.18, zMid, railW*0.42, railH*0.36, length)
}

// mxcbAddRollingNutAndTrigger adds a medieval rolling nut and under-tiller tickler lever.
func mxcbAddRollingNutAndTrigger(mb *mxcbBuffers, zNut, yTop, stockH float64, ornateGuard bool) {
	// Rolling nut cylinder recessed into upper tiller.
	mb.hardware.addCylinder(
		mxcbVec3{-0.017, yTop - 0.002, zNut},
		mxcbVec3{0.017, yTop - 0.002, zNut},
		0.015, 0.015, 12,
	)
	// String-retaining twin prongs on top of the nut.
	mb.hardware.addBox(-0.009, yTop+0.012, zNut, 0.006, 0.014, 0.012)
	mb.hardware.addBox(0.009, yTop+0.012, zNut, 0.006, 0.014, 0.012)

	// Under-tiller tickler lever.
	yBot := yTop - stockH
	leverPts := []mxcbVec3{
		{0, yBot + 0.005, zNut + 0.01},
		{0, yBot - 0.022, zNut - 0.03},
		{0, yBot - 0.036, zNut - 0.11},
		{0, yBot - 0.028, zNut - 0.17},
	}
	mb.hardware.addTube(leverPts, []float64{0.005, 0.0055, 0.005, 0.004}, 8, true)

	if ornateGuard {
		guardPts := []mxcbVec3{
			{0, yBot + 0.002, zNut + 0.04},
			{0, yBot - 0.052, zNut + 0.01},
			{0, yBot - 0.058, zNut - 0.07},
			{0, yBot - 0.044, zNut - 0.14},
			{0, yBot + 0.002, zNut - 0.16},
		}
		mb.hardware.addTube(guardPts, []float64{0.0045, 0.0045, 0.005, 0.0045, 0.0045}, 8, true)
	}
}

// --- Preset Builders ---

func mxcbBuildArbalest(mb *mxcbBuffers, opts mxcbOptions, rng *rand.Rand) {
	jitter := (rng.Float64() - 0.5) * 0.012
	// Sculpted walnut tiller stock from buttstock (-0.44) to prod nose (+0.42).
	secs := []mxcbLoftSection{
		{center: mxcbVec3{0, -0.055, -0.44}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.024, hh: 0.052, chamf: 0.25},
		{center: mxcbVec3{0, -0.036, -0.28}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.022, hh: 0.036, chamf: 0.28},
		{center: mxcbVec3{0, -0.016, -0.14}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.023, hh: 0.028, chamf: 0.24},
		{center: mxcbVec3{0, -0.008, 0.08}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.026, hh: 0.030, chamf: 0.20},
		{center: mxcbVec3{0, -0.006, 0.34}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.028, hh: 0.034, chamf: 0.18},
		{center: mxcbVec3{0, -0.008, 0.43}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.024, hh: 0.028, chamf: 0.20},
	}
	mb.stock.addLoft(secs)

	// Buttplate & brass binding bands.
	mb.hardware.addBox(0, -0.055, -0.446, 0.050, 0.106, 0.012)
	mb.hardware.addBox(0, -0.006, 0.36, 0.062, 0.074, 0.036)
	mb.hardware.addBox(0, -0.008, 0.18, 0.056, 0.064, 0.016)

	// Grooved flight track on top of forend.
	yRail := 0.026
	mxcbAddFlightTrack(mb, -0.08, 0.42, yRail, 0.036, 0.010)

	// Heavy steel prod limbs & iron lashing straps.
	halfSpan := 0.37 + jitter
	leftTip, rightTip := mxcbAddSolidProd(mb, 0.36, 0.006, halfSpan, 0.125, 0.022, 0.036, 0.010, 0.016, opts.Drawn)
	mb.hardware.addBox(0, 0.006, 0.36, 0.076, 0.052, 0.054)

	// Front iron foot stirrup.
	mxcbAddStirrup(&mb.hardware, 0.43, -0.008, 0.072, 0.115, 0.0075, false)

	// Rolling nut and trigger tickler lever.
	zNut := -0.04
	mxcbAddRollingNutAndTrigger(mb, zNut, yRail, 0.060, false)

	// Bowstring.
	latchPos := mxcbVec3{0, yRail + 0.008, zNut}
	nockPos := mxcbAddBowString(&mb.str, leftTip, rightTip, latchPos, opts.Drawn, 0.0032)

	// Optional bolt.
	if opts.Bolt {
		boltTail := mxcbVec3{0, yRail + 0.009, nockPos.z + 0.005}
		mxcbAddBolt(mb, boltTail, 0.42, 0.0055, 2, false)
	}

	// Optional optical scope.
	if opts.Scope {
		mxcbAddOpticalScope(mb, -0.04, yRail+0.010, 0.95)
	}
}

func mxcbBuildRepeating(mb *mxcbBuffers, opts mxcbOptions, rng *rand.Rand) {
	jitter := (rng.Float64() - 0.5) * 0.010
	// Chu-ko-nu lower wooden stock and rear grip.
	secs := []mxcbLoftSection{
		{center: mxcbVec3{0, -0.036, -0.36}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.020, hh: 0.038, chamf: 0.22},
		{center: mxcbVec3{0, -0.018, -0.18}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.021, hh: 0.026, chamf: 0.20},
		{center: mxcbVec3{0, -0.010, 0.10}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.024, hh: 0.026, chamf: 0.16},
		{center: mxcbVec3{0, -0.010, 0.36}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.026, hh: 0.028, chamf: 0.16},
	}
	mb.stock.addLoft(secs)

	// Lower pistol-style rear handgrip.
	mb.stock.addOrientedBox(
		mxcbVec3{0, -0.088, -0.26},
		mxcbVec3{1, 0, 0},
		mxcbVec3{0, 0.94, 0.34},
		mxcbVec3{0, -0.34, 0.94},
		0.018, 0.056, 0.020,
	)

	yRail := 0.018
	mxcbAddFlightTrack(mb, -0.14, 0.35, yRail, 0.034, 0.008)

	// Bamboo/composite recurve prod.
	halfSpan := 0.35 + jitter
	leftTip, rightTip := mxcbAddSolidProd(mb, 0.30, 0.004, halfSpan, 0.115, 0.018, 0.032, 0.009, 0.014, opts.Drawn)
	mb.hardware.addBox(0, 0.004, 0.30, 0.068, 0.044, 0.044)

	// Top wooden bolt magazine box (open-topped hopper walls + front/rear plates).
	magZBack, magZFront := -0.16, 0.20
	magLen := magZFront - magZBack
	magZMid := (magZBack + magZFront) * 0.5
	magYBase := yRail + 0.010
	magH := 0.095
	magW := 0.046
	wallT := 0.007

	// Left and right magazine side walls.
	mb.stock.addBox(-magW*0.5+wallT*0.5, magYBase+magH*0.5, magZMid, wallT, magH, magLen)
	mb.stock.addBox(magW*0.5-wallT*0.5, magYBase+magH*0.5, magZMid, wallT, magH, magLen)
	// Front and rear end plates (with lower exit slot).
	mb.stock.addBox(0, magYBase+magH*0.58, magZFront-wallT*0.5, magW, magH*0.84, wallT)
	mb.stock.addBox(0, magYBase+magH*0.56, magZBack+wallT*0.5, magW, magH*0.88, wallT)
	// Brass reinforcement straps around magazine.
	for _, zBand := range []float64{magZBack + 0.03, magZFront - 0.03} {
		mb.hardware.addBox(0, magYBase+magH*0.86, zBand, magW+0.006, 0.010, 0.014)
	}

	// Stacked spare bolts visible inside the magazine hopper.
	for i := 0; i < 4; i++ {
		by := magYBase + 0.024 + float64(i)*0.014
		mb.boltShaft.addCylinder(
			mxcbVec3{0, by, magZBack + 0.018},
			mxcbVec3{0, by, magZFront - 0.018},
			0.0045, 0.0045, 8,
		)
	}

	// Pivoting cocking lever arm and side linkage bars.
	leverAngle := 0.35
	if opts.Drawn {
		leverAngle = 0.08
	}
	pivot := mxcbVec3{0, magYBase + 0.030, magZBack - 0.01}
	handleEnd := mxcbVec3{
		0,
		pivot.y + math.Sin(leverAngle)*0.18 + 0.05,
		pivot.z - math.Cos(leverAngle)*0.19,
	}
	for _, side := range []float64{-1, 1} {
		px := side * (magW*0.5 + 0.006)
		p0 := mxcbVec3{px, pivot.y, pivot.z}
		p1 := mxcbVec3{px, handleEnd.y, handleEnd.z}
		// Side lever arm.
		mb.hardware.addCylinder(p0, p1, 0.005, 0.005, 8)
		// Pivot bolt.
		mb.hardware.addCylinder(
			mxcbVec3{px - side*0.008, pivot.y, pivot.z},
			mxcbVec3{px + side*0.008, pivot.y, pivot.z},
			0.009, 0.009, 8,
		)
		// Lower linkage rod to stock pivot.
		stockPivot := mxcbVec3{px, yRail - 0.016, magZBack - 0.07}
		mb.hardware.addCylinder(stockPivot, mxcbLerp3(p0, p1, 0.45), 0.0045, 0.0045, 8)
	}
	// Wooden crossbar handle at end of cocking lever.
	mb.stock.addCylinder(
		mxcbVec3{-0.055, handleEnd.y, handleEnd.z},
		mxcbVec3{0.055, handleEnd.y, handleEnd.z},
		0.011, 0.011, 10,
	)

	// Bowstring.
	latchPos := mxcbVec3{0, yRail + 0.008, magZBack + 0.02}
	nockPos := mxcbAddBowString(&mb.str, leftTip, rightTip, latchPos, opts.Drawn, 0.0030)

	if opts.Bolt {
		boltTail := mxcbVec3{0, yRail + 0.009, nockPos.z + 0.005}
		mxcbAddBolt(mb, boltTail, 0.34, 0.0048, 2, false)
	}
	if opts.Scope {
		mxcbAddOpticalScope(mb, magZMid, magYBase+magH, 0.85)
	}
}

func mxcbBuildTactical(mb *mxcbBuffers, opts mxcbOptions, rng *rand.Rand) {
	jitter := (rng.Float64() - 0.5) * 0.008
	// Skeletonized tactical buttstock (upper comb, lower strut, buttpad, thumbhole opening).
	mb.stock.addBox(0, -0.004, -0.26, 0.034, 0.032, 0.30)  // upper comb
	mb.stock.addBox(0, -0.095, -0.30, 0.028, 0.022, 0.22)  // lower strut
	mb.stock.addBox(0, -0.048, -0.41, 0.038, 0.118, 0.022) // rubberized buttpad
	mb.stock.addOrientedBox(
		mxcbVec3{0, -0.052, -0.29},
		mxcbVec3{1, 0, 0},
		mxcbVec3{0, 0.86, -0.51},
		mxcbVec3{0, 0.51, 0.86},
		0.012, 0.052, 0.012,
	)

	// Ergonomic pistol grip + trigger guard.
	mb.stock.addOrientedBox(
		mxcbVec3{0, -0.072, -0.14},
		mxcbVec3{1, 0, 0},
		mxcbVec3{0, 0.92, 0.39},
		mxcbVec3{0, -0.39, 0.92},
		0.018, 0.058, 0.022,
	)
	mb.hardware.addBox(0, -0.052, -0.06, 0.016, 0.006, 0.085)  // guard bottom
	mb.hardware.addBox(0, -0.034, -0.02, 0.016, 0.040, 0.008)  // guard front
	mb.hardware.addBox(0, -0.034, -0.085, 0.007, 0.028, 0.009) // trigger blade

	// Machined receiver & vented forend rail.
	mb.stock.addBox(0, -0.004, 0.14, 0.042, 0.046, 0.52)
	// Ergonomic angled foregrip under rail.
	mb.stock.addOrientedBox(
		mxcbVec3{0, -0.046, 0.16},
		mxcbVec3{1, 0, 0},
		mxcbVec3{0, 0.96, -0.28},
		mxcbVec3{0, 0.28, 0.96},
		0.019, 0.030, 0.075,
	)

	// Flight track + Picatinny accessory rail with notched teeth.
	yRail := 0.020
	mxcbAddFlightTrack(mb, -0.09, 0.39, yRail, 0.036, 0.009)
	// Elevated bridge Picatinny rail behind the bolt track.
	picaY := yRail + 0.028
	mb.hardware.addBox(0, picaY, -0.06, 0.022, 0.008, 0.18)
	mb.hardware.addBox(0, yRail+0.014, -0.13, 0.020, 0.024, 0.020)
	mb.hardware.addBox(0, yRail+0.014, 0.01, 0.020, 0.024, 0.020)
	for i := 0; i < 8; i++ {
		zTooth := -0.135 + float64(i)*0.021
		mb.hardware.addBox(0, picaY+0.006, zTooth, 0.022, 0.005, 0.011)
	}

	// Machined riser & split quad-limbs + twin eccentric pulley cams.
	mb.hardware.addBox(0, 0.002, 0.38, 0.125, 0.056, 0.050)
	halfSpan := 0.28 + jitter
	flex := 0.0
	if opts.Drawn {
		flex = 0.045
	}

	var leftCamPos, rightCamPos mxcbVec3
	for _, side := range []float64{-1, 1} {
		// Split upper and lower carbon limbs per side.
		for _, yOff := range []float64{-0.018, 0.018} {
			secs := make([]mxcbLoftSection, 7)
			for i := 0; i <= 6; i++ {
				t := float64(i) / 6.0
				x := side * (0.045 + t*(halfSpan-0.045))
				z := 0.38 - (0.14+flex)*t*t
				y := yOff * (1.0 - 0.15*t)
				secs[i] = mxcbLoftSection{
					center: mxcbVec3{x, y, z},
					right:  mxcbVec3{0, 0, 1},
					up:     mxcbVec3{0, 1, 0},
					hw:     0.012*(1-t) + 0.008*t,
					hh:     0.0075*(1-t) + 0.0055*t,
					chamf:  0.20,
				}
			}
			mb.limbs.addLoft(secs)
		}

		// Eccentric pulley cam + axle pin at limb tip.
		camPos := mxcbVec3{side * halfSpan, 0.0, 0.38 - (0.14 + flex)}
		mb.hardware.addCylinder(
			mxcbVec3{camPos.x, camPos.y - 0.022, camPos.z},
			mxcbVec3{camPos.x, camPos.y + 0.022, camPos.z},
			0.005, 0.005, 8,
		)
		mb.hardware.addCylinder(
			mxcbVec3{camPos.x, camPos.y - 0.008, camPos.z - 0.005},
			mxcbVec3{camPos.x, camPos.y + 0.008, camPos.z - 0.005},
			0.036, 0.036, 14,
		)
		if side < 0 {
			leftCamPos = mxcbVec3{camPos.x, camPos.y + 0.006, camPos.z - 0.034}
		} else {
			rightCamPos = mxcbVec3{camPos.x, camPos.y + 0.006, camPos.z - 0.034}
		}
	}

	// Cross-cables between cams and opposite limb mounts (passing under the rail).
	mb.str.addTube(
		[]mxcbVec3{
			{leftCamPos.x, leftCamPos.y - 0.014, leftCamPos.z + 0.028},
			{0, -0.012, 0.27},
			{rightCamPos.x * 0.85, rightCamPos.y - 0.014, rightCamPos.z + 0.036},
		},
		[]float64{0.0022, 0.0022, 0.0022}, 6, true,
	)
	mb.str.addTube(
		[]mxcbVec3{
			{rightCamPos.x, rightCamPos.y - 0.018, rightCamPos.z + 0.028},
			{0, -0.016, 0.27},
			{leftCamPos.x * 0.85, leftCamPos.y - 0.018, leftCamPos.z + 0.036},
		},
		[]float64{0.0022, 0.0022, 0.0022}, 6, true,
	)

	// Front tactical stirrup.
	mxcbAddStirrup(&mb.hardware, 0.405, -0.004, 0.070, 0.110, 0.0065, false)

	// Main bowstring.
	latchPos := mxcbVec3{0, yRail + 0.008, -0.02}
	nockPos := mxcbAddBowString(&mb.str, leftCamPos, rightCamPos, latchPos, opts.Drawn, 0.0028)

	if opts.Bolt {
		boltTail := mxcbVec3{0, yRail + 0.009, nockPos.z + 0.005}
		mxcbAddBolt(mb, boltTail, 0.41, 0.0048, 3, false)
	}
	if opts.Scope {
		mxcbAddOpticalScope(mb, -0.06, picaY+0.008, 1.0)
	}
}

func mxcbBuildPistol(mb *mxcbBuffers, opts mxcbOptions, rng *rand.Rand) {
	jitter := (rng.Float64() - 0.5) * 0.006
	// Compact one-handed body / receiver.
	secs := []mxcbLoftSection{
		{center: mxcbVec3{0, 0.0, -0.15}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.016, hh: 0.020, chamf: 0.24},
		{center: mxcbVec3{0, 0.002, 0.02}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.018, hh: 0.022, chamf: 0.22},
		{center: mxcbVec3{0, 0.002, 0.18}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.020, hh: 0.022, chamf: 0.20},
	}
	mb.stock.addLoft(secs)

	// Angled pistol grip & trigger guard.
	mb.stock.addOrientedBox(
		mxcbVec3{0, -0.062, -0.10},
		mxcbVec3{1, 0, 0},
		mxcbVec3{0, 0.90, 0.44},
		mxcbVec3{0, -0.44, 0.90},
		0.016, 0.056, 0.020,
	)
	mb.hardware.addBox(0, -0.044, -0.032, 0.014, 0.005, 0.065)
	mb.hardware.addBox(0, -0.028, 0.0, 0.014, 0.032, 0.006)
	mb.hardware.addBox(0, -0.026, -0.048, 0.006, 0.022, 0.008)

	yRail := 0.024
	mxcbAddFlightTrack(mb, -0.10, 0.17, yRail, 0.028, 0.007)

	// Swept compact limbs.
	halfSpan := 0.19 + jitter
	leftTip, rightTip := mxcbAddSolidProd(mb, 0.16, 0.006, halfSpan, 0.090, 0.014, 0.022, 0.007, 0.011, opts.Drawn)
	mb.hardware.addBox(0, 0.006, 0.16, 0.052, 0.034, 0.034)

	// Compact front cocking loop.
	mxcbAddStirrup(&mb.hardware, 0.18, 0.0, 0.038, 0.058, 0.0048, false)

	// Bowstring.
	latchPos := mxcbVec3{0, yRail + 0.006, -0.06}
	nockPos := mxcbAddBowString(&mb.str, leftTip, rightTip, latchPos, opts.Drawn, 0.0024)

	if opts.Bolt {
		boltTail := mxcbVec3{0, yRail + 0.007, nockPos.z + 0.004}
		mxcbAddBolt(mb, boltTail, 0.22, 0.0038, 2, false)
	}
	if opts.Scope {
		mxcbAddOpticalScope(mb, -0.04, yRail+0.008, 0.68)
	}
}

func mxcbBuildGothic(mb *mxcbBuffers, opts mxcbOptions, rng *rand.Rand) {
	jitter := (rng.Float64() - 0.5) * 0.010
	// Sculpted dark gothic stock with curved heel and slender waist.
	secs := []mxcbLoftSection{
		{center: mxcbVec3{0, -0.062, -0.45}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.022, hh: 0.056, chamf: 0.30},
		{center: mxcbVec3{0, -0.032, -0.26}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.019, hh: 0.030, chamf: 0.30},
		{center: mxcbVec3{0, -0.012, -0.10}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.022, hh: 0.026, chamf: 0.26},
		{center: mxcbVec3{0, -0.006, 0.16}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.025, hh: 0.030, chamf: 0.22},
		{center: mxcbVec3{0, -0.004, 0.40}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.028, hh: 0.034, chamf: 0.20},
	}
	mb.stock.addLoft(secs)

	// Silver gothic filigree bands & pointed buttcap finial.
	mb.hardware.addBox(0, -0.062, -0.456, 0.048, 0.116, 0.014)
	for _, zBand := range []float64{-0.18, 0.08, 0.28} {
		mb.hardware.addBox(0, -0.008, zBand, 0.056, 0.064, 0.014)
	}

	yRail := 0.026
	mxcbAddFlightTrack(mb, -0.09, 0.39, yRail, 0.036, 0.010)

	// Twin-layered gothic recurve steel limbs.
	halfSpan := 0.38 + jitter
	leftTip, rightTip := mxcbAddSolidProd(mb, 0.34, 0.008, halfSpan, 0.135, 0.020, 0.034, 0.009, 0.015, opts.Drawn)

	// Winged riser guard framing the front prod.
	mb.hardware.addBox(0, 0.008, 0.34, 0.078, 0.054, 0.052)
	for _, side := range []float64{-1, 1} {
		// Swept upper wing blade.
		mb.hardware.addOrientedBox(
			mxcbVec3{side * 0.095, 0.048, 0.355},
			mxcbVec3{side * 0.88, 0.47, 0},
			mxcbVec3{-side * 0.47, 0.88, 0},
			mxcbVec3{0, 0, 1},
			0.068, 0.014, 0.010,
		)
		// Swept lower wing spur.
		mb.hardware.addOrientedBox(
			mxcbVec3{side * 0.078, -0.034, 0.355},
			mxcbVec3{side * 0.90, -0.43, 0},
			mxcbVec3{side * 0.43, 0.90, 0},
			mxcbVec3{0, 0, 1},
			0.052, 0.011, 0.009,
		)
	}

	// Pointed gothic stirrup.
	mxcbAddStirrup(&mb.hardware, 0.40, -0.004, 0.074, 0.125, 0.0072, true)

	// Rolling nut + ornate scrolled trigger guard.
	zNut := -0.05
	mxcbAddRollingNutAndTrigger(mb, zNut, yRail, 0.058, true)

	// Bowstring.
	latchPos := mxcbVec3{0, yRail + 0.008, zNut}
	nockPos := mxcbAddBowString(&mb.str, leftTip, rightTip, latchPos, opts.Drawn, 0.0030)

	if opts.Bolt {
		boltTail := mxcbVec3{0, yRail + 0.009, nockPos.z + 0.005}
		mxcbAddBolt(mb, boltTail, 0.43, 0.0054, 3, true)
	}
	if opts.Scope {
		mxcbAddOpticalScope(mb, -0.04, yRail+0.010, 0.95)
	}
}

func mxcbBuildMounted(mb *mxcbBuffers, opts mxcbOptions, rng *rand.Rand) {
	jitter := (rng.Float64() - 0.5) * 0.014
	// Heavy parapet swivel crossbow elevated on a timber pintle stand.
	yStock := 0.86

	// Timber pintle stand grounded below yStock.
	// Heavy splayed tripod/quad timber base + central post.
	postBot := mxcbVec3{0, 0.06, 0.04}
	postTop := mxcbVec3{0, yStock - 0.13, 0.04}
	mb.stock.addCylinder(postBot, postTop, 0.055, 0.046, 12)
	// Iron reinforcement collars on pintle post.
	mb.hardware.addCylinder(mxcbVec3{0, 0.14, 0.04}, mxcbVec3{0, 0.18, 0.04}, 0.060, 0.058, 12)
	mb.hardware.addCylinder(mxcbVec3{0, yStock - 0.18, 0.04}, mxcbVec3{0, yStock - 0.13, 0.04}, 0.052, 0.052, 12)

	// Four angled timber legs and cross-braces.
	for i := 0; i < 4; i++ {
		ang := math.Pi/4 + float64(i)*math.Pi/2
		ca, sa := math.Cos(ang), math.Sin(ang)
		foot := mxcbVec3{ca * 0.36, 0.0, 0.04 + sa*0.36}
		knee := mxcbVec3{ca * 0.04, 0.38, 0.04 + sa*0.04}
		mb.stock.addCylinder(foot, knee, 0.036, 0.030, 8)
		// Foot iron shoe.
		mb.hardware.addBox(foot.x, 0.018, foot.z, 0.085, 0.036, 0.085)
		// Horizontal lower stretcher to central hub.
		mb.stock.addCylinder(mxcbVec3{0, 0.12, 0.04}, mxcbVec3{ca * 0.25, 0.12, 0.04 + sa*0.25}, 0.022, 0.022, 8)
	}

	// Swivel U-fork yoke & elevation trunnion pin.
	mb.hardware.addCylinder(postTop, mxcbVec3{0, yStock - 0.07, 0.04}, 0.026, 0.026, 10)
	mb.hardware.addBox(0, yStock-0.07, 0.04, 0.115, 0.022, 0.036)
	mb.hardware.addBox(-0.048, yStock-0.022, 0.04, 0.018, 0.095, 0.036)
	mb.hardware.addBox(0.048, yStock-0.022, 0.04, 0.018, 0.095, 0.036)
	mb.hardware.addCylinder(mxcbVec3{-0.068, yStock - 0.005, 0.04}, mxcbVec3{0.068, yStock - 0.005, 0.04}, 0.012, 0.012, 10)

	// Oversized heavy wall-arbalest tiller beam.
	secs := []mxcbLoftSection{
		{center: mxcbVec3{0, yStock - 0.020, -0.52}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.032, hh: 0.042, chamf: 0.18},
		{center: mxcbVec3{0, yStock - 0.005, -0.10}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.036, hh: 0.042, chamf: 0.16},
		{center: mxcbVec3{0, yStock, 0.48}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.040, hh: 0.046, chamf: 0.16},
		{center: mxcbVec3{0, yStock, 0.58}, right: mxcbVec3{1, 0, 0}, up: mxcbVec3{0, 1, 0}, hw: 0.036, hh: 0.040, chamf: 0.16},
	}
	mb.stock.addLoft(secs)

	// Rear windlass crank assembly (drum + dual crank handles).
	mb.hardware.addBox(0, yStock-0.015, -0.53, 0.092, 0.094, 0.055)
	mb.hardware.addCylinder(mxcbVec3{-0.095, yStock - 0.015, -0.53}, mxcbVec3{0.095, yStock - 0.015, -0.53}, 0.012, 0.012, 10)
	for _, side := range []float64{-1, 1} {
		mb.hardware.addBox(side*0.092, yStock+0.030, -0.53, 0.014, 0.095, 0.018)
		mb.stock.addCylinder(
			mxcbVec3{side * 0.095, yStock + 0.072, -0.53},
			mxcbVec3{side * 0.165, yStock + 0.072, -0.53},
			0.012, 0.012, 8,
		)
	}

	yRail := yStock + 0.044
	mxcbAddFlightTrack(mb, -0.22, 0.56, yRail, 0.052, 0.014)

	// Massive steel siege prod.
	halfSpan := 0.56 + jitter
	leftTip, rightTip := mxcbAddSolidProd(mb, 0.50, yStock+0.012, halfSpan, 0.170, 0.030, 0.050, 0.014, 0.022, opts.Drawn)
	mb.hardware.addBox(0, yStock+0.012, 0.50, 0.110, 0.074, 0.072)

	// Heavy front bumper stirrup.
	mxcbAddStirrup(&mb.hardware, 0.58, yStock, 0.088, 0.125, 0.010, false)

	// Heavy nut & trigger lever.
	zNut := -0.14
	mxcbAddRollingNutAndTrigger(mb, zNut, yRail, 0.086, false)

	// Bowstring.
	latchPos := mxcbVec3{0, yRail + 0.010, zNut}
	nockPos := mxcbAddBowString(&mb.str, leftTip, rightTip, latchPos, opts.Drawn, 0.0046)

	if opts.Bolt {
		boltTail := mxcbVec3{0, yRail + 0.012, nockPos.z + 0.008}
		mxcbAddBolt(mb, boltTail, 0.62, 0.0082, 2, false)
	}
	if opts.Scope {
		mxcbAddOpticalScope(mb, -0.10, yRail+0.014, 1.15)
	}
}

// --- Assembly, Grounding, and GLB Export ---

func mxcbBuildScene(opts mxcbOptions) (*scenemodel.Built, mxcbReport, error) {
	if opts.Finish == "" {
		opts.Finish = mxcbDefaultFinishFor(opts.Preset)
	}
	if opts.Scale <= 0 || math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) {
		return nil, mxcbReport{}, fmt.Errorf("gen mesh crossbow: scale must be finite and > 0")
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var mb mxcbBuffers

	switch opts.Preset {
	case "arbalest":
		mxcbBuildArbalest(&mb, opts, rng)
	case "repeating":
		mxcbBuildRepeating(&mb, opts, rng)
	case "tactical":
		mxcbBuildTactical(&mb, opts, rng)
	case "pistol":
		mxcbBuildPistol(&mb, opts, rng)
	case "gothic":
		mxcbBuildGothic(&mb, opts, rng)
	case "mounted":
		mxcbBuildMounted(&mb, opts, rng)
	default:
		return nil, mxcbReport{}, fmt.Errorf("gen mesh crossbow: unknown style %q", opts.Preset)
	}

	// Apply uniform scale and ground cleanly onto y = 0.
	minY := math.Inf(1)
	scaleF := float32(opts.Scale)
	for _, buf := range mb.all() {
		for i := range buf.pos {
			buf.pos[i].X *= scaleF
			buf.pos[i].Y *= scaleF
			buf.pos[i].Z *= scaleF
			if float64(buf.pos[i].Y) < minY {
				minY = float64(buf.pos[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shiftY := float32(-minY)
		for _, buf := range mb.all() {
			for i := range buf.pos {
				buf.pos[i].Y += shiftY
			}
		}
	}

	pal := mxcbPaletteFor(opts.Finish)
	type slotEntry struct {
		spec mxcbMatSpec
		buf  *mxcbBuf
	}
	slots := []slotEntry{
		{spec: pal.stock, buf: &mb.stock},
		{spec: pal.limbs, buf: &mb.limbs},
		{spec: pal.str, buf: &mb.str},
		{spec: pal.hardware, buf: &mb.hardware},
		{spec: pal.scopeLens, buf: &mb.scopeLens},
		{spec: pal.boltShaft, buf: &mb.boltShaft},
		{spec: pal.boltHead, buf: &mb.boltHead},
		{spec: pal.boltVane, buf: &mb.boltVane},
	}

	var (
		parts      []scenemodel.Part
		matNames   = make(map[uint32]string)
		usedMats   []string
		nextID     uint32 = 1
		totalVerts int
		totalTris  int
		minB       = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		maxB       = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	)

	for _, sl := range slots {
		if len(sl.buf.pos) == 0 || len(sl.buf.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.buf.pos,
			Normals:   sl.buf.nrm,
			UVs:       sl.buf.uv,
			Indices:   authorwinding.FaceOutward(sl.buf.pos, sl.buf.nrm, sl.buf.idx),
		})
		for _, p := range mesh.Positions {
			minB[0] = min(minB[0], float64(p.X))
			minB[1] = min(minB[1], float64(p.Y))
			minB[2] = min(minB[2], float64(p.Z))
			maxB[0] = max(maxB[0], float64(p.X))
			maxB[1] = max(maxB[1], float64(p.Y))
			maxB[2] = max(maxB[2], float64(p.Z))
		}
		mat := scenemodel.Material{
			Name:      sl.spec.name,
			BaseColor: math3d.Vec4{X: sl.spec.color[0], Y: sl.spec.color[1], Z: sl.spec.color[2], W: 1},
			Metallic:  sl.spec.metallic,
			Roughness: sl.spec.roughness,
			Emissive:  sl.spec.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sl.spec.name
		usedMats = append(usedMats, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_crossbow_" + opts.Preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mxcbReport{}, err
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

	rep := mxcbReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Bolt:      opts.Bolt,
		Scope:     opts.Scope,
		Drawn:     opts.Drawn,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: usedMats,
		BoundsMin: minB,
		BoundsMax: maxB,
	}
	return built, rep, nil
}

func mxcbWriteGLB(outPath string, opts mxcbOptions) (mxcbReport, error) {
	built, rep, err := mxcbBuildScene(opts)
	if err != nil {
		return mxcbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mxcbReport{}, fmt.Errorf("gen mesh crossbow: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mxcbReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mxcbReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
