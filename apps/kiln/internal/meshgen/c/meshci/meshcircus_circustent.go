package meshci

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcctDefaultStyle   = "bigtop"
	mcctDefaultWidth   = 14.0
	mcctDefaultDepth   = 10.0
	mcctDefaultHeight  = 8.5
	mcctDefaultStripes = 16
	mcctDefaultLit     = true
	mcctDefaultSeed    = int64(1)
	mcctMinStripes     = 6
	mcctMaxStripes     = 36
)

// mcctCommand builds the bigtop-arch, pavilion and sideshow styles of kiln gen mesh circus, the models kiln gen mesh circustent made before it was merged into circus.
var mcctCommand = &clikit.Command{
	Name:   "meshcircus",
	Define: mcctDefine,
}

type mcctReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stripes   int        `json:"stripes"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mcctResult struct {
	clikit.Result
	mcctReport
}

type mcctOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Stripes int
	Lit     bool
	Seed    int64
}

func mcctStyles() []string {
	return []string{"bigtop", "pavilion", "sideshow"}
}

func mcctDefaultDimsForStyle(style string) (width, depth, height float64, stripes int) {
	switch style {
	case "pavilion":
		return 6.4, 6.4, 6.0, 12
	case "sideshow":
		return 8.0, 4.6, 4.2, 12
	default: // bigtop
		return mcctDefaultWidth, mcctDefaultDepth, mcctDefaultHeight, mcctDefaultStripes
	}
}

func mcctDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		stripes int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcctDefaultStyle,
		fmt.Sprintf("tent `style`: %s", strings.Join(mcctStyles(), ", ")))
	fs.Float64Var(&width, "width", mcctDefaultWidth, "tent footprint `width` in meters (> 0; defaults per style when unset)")
	fs.Float64Var(&depth, "depth", mcctDefaultDepth, "tent footprint `depth` in meters (> 0; defaults per style when unset)")
	fs.Float64Var(&height, "height", mcctDefaultHeight, "overall tent `height` to finial tip in meters (> 0; defaults per style when unset)")
	fs.IntVar(&stripes, "stripes", mcctDefaultStripes, "alternating canvas `stripes` count (6..36; defaults per style when unset)")
	fs.BoolVar(&lit, "lit", mcctDefaultLit, "illuminate warm emissive marquee archway and string bulbs")
	fs.Int64Var(&seed, "seed", mcctDefaultSeed, "deterministic PRNG `seed` for pennant flutter, rope sag, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh circus takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh circus needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "bigtop", "pavilion", "sideshow":
		default:
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(mcctStyles(), ", "), style)
		}

		widthSet, depthSet, heightSet, stripesSet := false, false, false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			case "stripes":
				stripesSet = true
			}
		})

		defW, defD, defH, defS := mcctDefaultDimsForStyle(style)
		if !widthSet {
			width = defW
		}
		if !depthSet {
			depth = defD
		}
		if !heightSet {
			height = defH
		}
		if !stripesSet {
			stripes = defS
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
		if stripes < mcctMinStripes || stripes > mcctMaxStripes {
			return clikit.Usagef("-stripes must be in [%d, %d], got %d", mcctMinStripes, mcctMaxStripes, stripes)
		}

		opts := mcctOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Stripes: stripes,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mcctWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcctResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcircus"},
			mcctReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, stripes=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Stripes, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Math & deterministic PRNG helpers
// ---------------------------------------------------------------------------

type mcctVec3 struct {
	x, y, z float64
}

func mcctV(x, y, z float64) mcctVec3 {
	return mcctVec3{x, y, z}
}

func (v mcctVec3) add(o mcctVec3) mcctVec3 {
	return mcctVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mcctVec3) sub(o mcctVec3) mcctVec3 {
	return mcctVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mcctVec3) scale(s float64) mcctVec3 {
	return mcctVec3{v.x * s, v.y * s, v.z * s}
}

func (v mcctVec3) dot(o mcctVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mcctVec3) cross(o mcctVec3) mcctVec3 {
	return mcctVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mcctVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mcctVec3) norm() mcctVec3 {
	l := v.length()
	if l < 1e-12 || math.IsNaN(l) {
		return mcctVec3{0, 1, 0}
	}
	return mcctVec3{v.x / l, v.y / l, v.z / l}
}

func (v mcctVec3) lerp(o mcctVec3, t float64) mcctVec3 {
	return mcctVec3{
		v.x + (o.x-v.x)*t,
		v.y + (o.y-v.y)*t,
		v.z + (o.z-v.z)*t,
	}
}

func (v mcctVec3) toF32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mcctRNG struct {
	state uint64
}

func mcctNewRNG(seed int64) *mcctRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcctRNG{state: s}
}

func (r *mcctRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mcctRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcctRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Submesh containers & PBR materials
// ---------------------------------------------------------------------------

type mcctSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcctMeshes struct {
	canvasPrimary   *mcctSubmesh
	canvasSecondary *mcctSubmesh
	canvasAccent    *mcctSubmesh
	timber          *mcctSubmesh
	rope            *mcctSubmesh
	goldMetal       *mcctSubmesh
	darkIron        *mcctSubmesh
	marqueeBulb     *mcctSubmesh
}

func mcctNewMeshes() *mcctMeshes {
	return &mcctMeshes{
		canvasPrimary:   &mcctSubmesh{},
		canvasSecondary: &mcctSubmesh{},
		canvasAccent:    &mcctSubmesh{},
		timber:          &mcctSubmesh{},
		rope:            &mcctSubmesh{},
		goldMetal:       &mcctSubmesh{},
		darkIron:        &mcctSubmesh{},
		marqueeBulb:     &mcctSubmesh{},
	}
}

func (m *mcctMeshes) all() []*mcctSubmesh {
	return []*mcctSubmesh{
		m.canvasPrimary,
		m.canvasSecondary,
		m.canvasAccent,
		m.timber,
		m.rope,
		m.goldMetal,
		m.darkIron,
		m.marqueeBulb,
	}
}

func (m *mcctMeshes) stripe(idx int) *mcctSubmesh {
	if idx%2 == 0 {
		return m.canvasPrimary
	}
	return m.canvasSecondary
}

func mcctBuildMaterials(opts mcctOptions) [8]scenemodel.Material {
	var primCol, secCol, accCol [3]float32
	var primRough, secRough, accRough float32
	var secMetal float32

	switch opts.Style {
	case "pavilion":
		// Royal tournament blue & gold with crimson heraldry.
		primCol = [3]float32{0.11, 0.21, 0.56}
		primRough = 0.82
		secCol = [3]float32{0.86, 0.68, 0.20}
		secRough = 0.78
		secMetal = 0.06
		accCol = [3]float32{0.68, 0.10, 0.12}
		accRough = 0.80
	case "sideshow":
		// Vintage carnival vermilion & cream with teal-green bunting.
		primCol = [3]float32{0.74, 0.16, 0.12}
		primRough = 0.86
		secCol = [3]float32{0.92, 0.87, 0.76}
		secRough = 0.88
		secMetal = 0.0
		accCol = [3]float32{0.12, 0.44, 0.42}
		accRough = 0.84
	default: // bigtop
		// Iconic grand crimson & warm cream with deep burgundy curtains.
		primCol = [3]float32{0.76, 0.11, 0.10}
		primRough = 0.86
		secCol = [3]float32{0.93, 0.89, 0.79}
		secRough = 0.88
		secMetal = 0.0
		accCol = [3]float32{0.48, 0.06, 0.08}
		accRough = 0.84
	}

	bulbMat := scenemodel.Material{
		Name:      "tent_marquee_bulb",
		BaseColor: math3d.Vec4{X: 0.82, Y: 0.80, Z: 0.74, W: 1},
		Roughness: 0.30,
		Metallic:  0.0,
	}
	if opts.Lit {
		bulbMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.92, Z: 0.70, W: 1}
		bulbMat.Emissive = math3d.Vec3{X: 2.4, Y: 1.75, Z: 0.75}
		bulbMat.Roughness = 0.18
	}

	return [8]scenemodel.Material{
		{
			Name:      "tent_canvas_primary",
			BaseColor: math3d.Vec4{X: primCol[0], Y: primCol[1], Z: primCol[2], W: 1},
			Roughness: primRough,
			Metallic:  0.0,
		},
		{
			Name:      "tent_canvas_secondary",
			BaseColor: math3d.Vec4{X: secCol[0], Y: secCol[1], Z: secCol[2], W: 1},
			Roughness: secRough,
			Metallic:  secMetal,
		},
		{
			Name:      "tent_canvas_accent",
			BaseColor: math3d.Vec4{X: accCol[0], Y: accCol[1], Z: accCol[2], W: 1},
			Roughness: accRough,
			Metallic:  0.0,
		},
		{
			Name:      "tent_timber",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.27, Z: 0.15, W: 1},
			Roughness: 0.78,
			Metallic:  0.02,
		},
		{
			Name:      "tent_rope",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.62, Z: 0.44, W: 1},
			Roughness: 0.92,
			Metallic:  0.0,
		},
		{
			Name:      "tent_gold_metal",
			BaseColor: math3d.Vec4{X: 0.85, Y: 0.67, Z: 0.22, W: 1},
			Roughness: 0.28,
			Metallic:  0.86,
		},
		{
			Name:      "tent_dark_iron",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.18, Z: 0.20, W: 1},
			Roughness: 0.48,
			Metallic:  0.78,
		},
		bulbMat,
	}
}

// ---------------------------------------------------------------------------
// Low-level geometry builders
// ---------------------------------------------------------------------------

func mcctAddTri(sm *mcctSubmesh, p0, p1, p2 mcctVec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-10 {
		return
	}
	nu := n.norm().toF32()
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0.toF32(), p1.toF32(), p2.toF32())
	sm.normals = append(sm.normals, nu, nu, nu)
	sm.uvs = append(sm.uvs, uv0, uv1, uv2)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mcctAddQuad(sm *mcctSubmesh, p0, p1, p2, p3 mcctVec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n1 := p1.sub(p0).cross(p2.sub(p0))
	n2 := p2.sub(p0).cross(p3.sub(p0))
	n := n1.add(n2)
	if n.length() < 1e-10 {
		return
	}
	nu := n.norm().toF32()
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0.toF32(), p1.toF32(), p2.toF32(), p3.toF32())
	sm.normals = append(sm.normals, nu, nu, nu, nu)
	sm.uvs = append(sm.uvs, uv0, uv1, uv2, uv3)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mcctAddDoubleSidedTri(sm *mcctSubmesh, p0, p1, p2 mcctVec3, uv0, uv1, uv2 math3d.Vec2) {
	mcctAddTri(sm, p0, p1, p2, uv0, uv1, uv2)
	mcctAddTri(sm, p0, p2, p1, uv0, uv2, uv1)
}

func mcctAddDoubleSidedQuad(sm *mcctSubmesh, p0, p1, p2, p3 mcctVec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	mcctAddQuad(sm, p0, p1, p2, p3, uv0, uv1, uv2, uv3)
	mcctAddQuad(sm, p0, p3, p2, p1, uv0, uv3, uv2, uv1)
}

func mcctBasis(dir mcctVec3) (u, v mcctVec3) {
	ref := mcctV(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = mcctV(1, 0, 0)
	}
	u = ref.cross(dir).norm()
	v = dir.cross(u).norm()
	return u, v
}

func mcctAddCylinder(sm *mcctSubmesh, a, b mcctVec3, rA, rB float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 3
	}
	axis := b.sub(a)
	h := axis.length()
	if h < 1e-7 {
		return
	}
	dir := axis.scale(1.0 / h)
	u, v := mcctBasis(dir)

	baseIdx := uint32(len(sm.positions))
	slope := (rA - rB) / h

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(dir.scale(slope)).norm().toF32()
		pA := a.add(radial.scale(rA))
		pB := b.add(radial.scale(rB))
		sm.positions = append(sm.positions, pA.toF32(), pB.toF32())
		sm.normals = append(sm.normals, n, n)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(t), Y: 0}, math3d.Vec2{X: float32(t), Y: float32(h)})
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.indices = append(sm.indices, i0, i2, i3, i0, i3, i1)
	}

	if capA && rA > 1e-6 {
		nA := dir.scale(-1).toF32()
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, a.toF32())
		sm.normals = append(sm.normals, nA)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := a.add(u.scale(ca * rA)).add(v.scale(sa * rA))
			sm.positions = append(sm.positions, p.toF32())
			sm.normals = append(sm.normals, nA)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	if capB && rB > 1e-6 {
		nB := dir.toF32()
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, b.toF32())
		sm.normals = append(sm.normals, nB)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := b.add(u.scale(ca * rB)).add(v.scale(sa * rB))
			sm.positions = append(sm.positions, p.toF32())
			sm.normals = append(sm.normals, nB)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func mcctAddSphere(sm *mcctSubmesh, center mcctVec3, radius float64, latSegs, lonSegs int) {
	if radius <= 1e-6 {
		return
	}
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	baseIdx := uint32(len(sm.positions))
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mcctV(center.x+radius*nx, center.y+radius*ny, center.z+radius*nz)
			n := mcctV(nx, ny, nz).norm().toF32()
			sm.positions = append(sm.positions, p.toF32())
			sm.normals = append(sm.normals, n)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(lonSegs + 1)
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			if j > 0 {
				sm.indices = append(sm.indices, a, b, c)
			}
			if j < latSegs-1 {
				sm.indices = append(sm.indices, b, d, c)
			}
		}
	}
}

func mcctAddBox(sm *mcctSubmesh, center, halfExtents mcctVec3, yaw float64) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) mcctVec3 {
		return mcctV(
			center.x+lx*cy-lz*sy,
			center.y+ly,
			center.z+lx*sy+lz*cy,
		)
	}
	hx, hy, hz := halfExtents.x, halfExtents.y, halfExtents.z
	c000 := xf(-hx, -hy, -hz)
	c100 := xf(hx, -hy, -hz)
	c110 := xf(hx, hy, -hz)
	c010 := xf(-hx, hy, -hz)
	c001 := xf(-hx, -hy, hz)
	c101 := xf(hx, -hy, hz)
	c111 := xf(hx, hy, hz)
	c011 := xf(-hx, hy, hz)

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	mcctAddQuad(sm, c001, c101, c111, c011, u00, u10, u11, u01) // +Z
	mcctAddQuad(sm, c100, c000, c010, c110, u00, u10, u11, u01) // -Z
	mcctAddQuad(sm, c101, c100, c110, c111, u00, u10, u11, u01) // +X
	mcctAddQuad(sm, c000, c001, c011, c010, u00, u10, u11, u01) // -X
	mcctAddQuad(sm, c011, c111, c110, c010, u00, u10, u11, u01) // +Y
	mcctAddQuad(sm, c000, c100, c101, c001, u00, u10, u11, u01) // -Y
}

func mcctAddRope(sm *mcctSubmesh, a, b mcctVec3, sag, radius float64, steps, radSegs int) {
	if steps < 2 {
		steps = 2
	}
	if radSegs < 4 {
		radSegs = 4
	}
	pts := make([]mcctVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := a.lerp(b, t)
		p.y -= sag * 4.0 * t * (1.0 - t)
		pts[i] = p
	}

	baseIdx := uint32(len(sm.positions))
	stride := uint32(radSegs + 1)
	for i := 0; i <= steps; i++ {
		var tangent mcctVec3
		switch {
		case i == 0:
			tangent = pts[1].sub(pts[0]).norm()
		case i == steps:
			tangent = pts[steps].sub(pts[steps-1]).norm()
		default:
			tangent = pts[i+1].sub(pts[i-1]).norm()
		}
		u, v := mcctBasis(tangent)
		vCoord := float32(i) / float32(steps)
		for j := 0; j <= radSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radSegs)
			radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
			p := pts[i].add(radial.scale(radius))
			sm.positions = append(sm.positions, p.toF32())
			sm.normals = append(sm.normals, radial.norm().toF32())
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(j) / float32(radSegs), Y: vCoord})
		}
	}
	for i := 0; i < steps; i++ {
		for j := 0; j < radSegs; j++ {
			a0 := baseIdx + uint32(i)*stride + uint32(j)
			a1 := a0 + 1
			b0 := a0 + stride
			b1 := b0 + 1
			sm.indices = append(sm.indices, a0, a1, b1, a0, b1, b0)
		}
	}
}

func mcctAddPennant(sm *mcctSubmesh, attach mcctVec3, length, baseHeight, yaw float64, rng *mcctRNG) {
	segs := 6
	phase := rng.rangeF(0, 2*math.Pi)
	amp := length * 0.08
	dir := mcctV(math.Cos(yaw), 0, math.Sin(yaw))
	side := mcctV(-math.Sin(yaw), 0, math.Cos(yaw))

	topPts := make([]mcctVec3, segs+1)
	botPts := make([]mcctVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		wave := math.Sin(phase+t*2.2*math.Pi) * amp * t
		droop := -t * t * baseHeight * 0.14
		halfH := baseHeight * 0.5 * (1.0 - t)
		center := attach.add(dir.scale(length * t)).add(side.scale(wave))
		center.y += droop
		topPts[i] = mcctV(center.x, center.y+halfH, center.z)
		botPts[i] = mcctV(center.x, center.y-halfH, center.z)
	}
	for i := 0; i < segs; i++ {
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		if i == segs-1 {
			tip := topPts[segs].lerp(botPts[segs], 0.5)
			mcctAddDoubleSidedTri(sm, botPts[i], tip, topPts[i],
				math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: u0, Y: 1})
		} else {
			mcctAddDoubleSidedQuad(sm, botPts[i], botPts[i+1], topPts[i+1], topPts[i],
				math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		}
	}
}

func mcctAddStakeAndGuyRope(ms *mcctMeshes, eaveAnchor, groundOutDir mcctVec3, stakeDist, stakeLen float64, rng *mcctRNG) {
	outDir := mcctV(groundOutDir.x, 0, groundOutDir.z).norm()
	stakeBase := mcctV(eaveAnchor.x+outDir.x*stakeDist, 0, eaveAnchor.z+outDir.z*stakeDist)
	tilt := 0.28 + rng.rangeF(-0.04, 0.04)
	stakeTop := stakeBase.add(outDir.scale(stakeLen * math.Sin(tilt))).add(mcctV(0, stakeLen*math.Cos(tilt), 0))
	mcctAddCylinder(ms.timber, stakeBase, stakeTop, 0.038, 0.048, 7, false, true)
	capBot := stakeTop.sub(stakeTop.sub(stakeBase).norm().scale(0.055))
	mcctAddCylinder(ms.darkIron, capBot, stakeTop.add(mcctV(0, 0.01, 0)), 0.052, 0.052, 7, true, true)

	knot := stakeBase.lerp(stakeTop, 0.72)
	sag := 0.07 + rng.rangeF(0.0, 0.04)
	mcctAddRope(ms.rope, eaveAnchor, knot, sag, 0.014, 7, 5)
}

func mcctAddBulb(ms *mcctMeshes, pos mcctVec3, bulbRadius float64, socketDir mcctVec3) {
	dir := socketDir.norm()
	sockA := pos.add(dir.scale(bulbRadius * 0.7))
	sockB := pos.add(dir.scale(bulbRadius * 1.9))
	mcctAddCylinder(ms.darkIron, sockA, sockB, bulbRadius*0.58, bulbRadius*0.48, 6, true, true)
	mcctAddSphere(ms.marqueeBulb, pos, bulbRadius, 6, 8)
}

func mcctAddScallopSegment(sm *mcctSubmesh, a, b mcctVec3, drop float64, lobes int) {
	if lobes < 1 {
		lobes = 1
	}
	sub := lobes * 5
	for i := 0; i < sub; i++ {
		t0 := float64(i) / float64(sub)
		t1 := float64(i+1) / float64(sub)
		top0 := a.lerp(b, t0)
		top1 := a.lerp(b, t1)
		l0 := math.Abs(math.Sin(t0 * float64(lobes) * math.Pi))
		l1 := math.Abs(math.Sin(t1 * float64(lobes) * math.Pi))
		d0 := drop * (0.45 + 0.55*l0)
		d1 := drop * (0.45 + 0.55*l1)
		bot0 := mcctV(top0.x, top0.y-d0, top0.z)
		bot1 := mcctV(top1.x, top1.y-d1, top1.z)
		mcctAddDoubleSidedQuad(sm, bot0, bot1, top1, top0,
			math3d.Vec2{X: float32(t0), Y: 0},
			math3d.Vec2{X: float32(t1), Y: 0},
			math3d.Vec2{X: float32(t1), Y: 1},
			math3d.Vec2{X: float32(t0), Y: 1})
	}
}

func mcctAddFinial(sm *mcctSubmesh, base mcctVec3, scale float64) {
	// Turned gold ferrule collar, orb, and tapered spire.
	mcctAddCylinder(sm, base, base.add(mcctV(0, 0.14*scale, 0)), 0.095*scale, 0.075*scale, 10, true, true)
	orbCenter := base.add(mcctV(0, 0.28*scale, 0))
	mcctAddSphere(sm, orbCenter, 0.145*scale, 8, 12)
	spireBase := orbCenter.add(mcctV(0, 0.12*scale, 0))
	spireTip := spireBase.add(mcctV(0, 0.42*scale, 0))
	mcctAddCylinder(sm, spireBase, spireTip, 0.055*scale, 0.008*scale, 8, true, true)
}

// ---------------------------------------------------------------------------
// Style 1: Big-Top Circus Tent
// ---------------------------------------------------------------------------

func mcctBuildBigTop(ms *mcctMeshes, opts mcctOptions, rng *mcctRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	eaveY := opts.Height * 0.34
	peakY := opts.Height * 0.85
	finialTopY := opts.Height

	// Twin king-pole masts along X axis (collapsed to 1 if footprint is nearly circular).
	ridgeHalf := math.Max(0, (rx-rz)*0.65)
	if ridgeHalf < rx*0.18 {
		ridgeHalf = rx * 0.22
	}

	stripes := opts.Stripes
	if stripes%2 != 0 {
		stripes++
	}
	subPerStripe := 2
	totalSegs := stripes * subPerStripe
	roofRings := 10

	// Compute perimeter point and corresponding ridge target point for angle theta.
	perimAt := func(theta float64) mcctVec3 {
		return mcctV(rx*math.Cos(theta), eaveY, rz*math.Sin(theta))
	}
	ridgeAt := func(theta float64) mcctVec3 {
		cx := math.Cos(theta)
		return mcctV(ridgeHalf*cx, peakY, 0)
	}

	// Sweeping catenary striped roof canopy.
	sagAmp := (peakY - eaveY) * 0.15
	for i := 0; i < totalSegs; i++ {
		stripeIdx := i / subPerStripe
		sm := ms.stripe(stripeIdx)
		t0 := 2.0 * math.Pi * float64(i) / float64(totalSegs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(totalSegs)
		p0Eave, p1Eave := perimAt(t0), perimAt(t1)
		p0Top, p1Top := ridgeAt(t0), ridgeAt(t1)

		for r := 0; r < roofRings; r++ {
			f0 := float64(r) / float64(roofRings)
			f1 := float64(r+1) / float64(roofRings)
			s0 := math.Sin(f0*math.Pi) * sagAmp
			s1 := math.Sin(f1*math.Pi) * sagAmp

			a := p0Eave.lerp(p0Top, f0)
			b := p1Eave.lerp(p1Top, f0)
			c := p1Eave.lerp(p1Top, f1)
			d := p0Eave.lerp(p0Top, f1)
			a.y -= s0
			b.y -= s0
			c.y -= s1
			d.y -= s1

			u0 := float32(i%subPerStripe) / float32(subPerStripe)
			u1 := float32((i%subPerStripe)+1) / float32(subPerStripe)
			mcctAddDoubleSidedQuad(sm, a, b, c, d,
				math3d.Vec2{X: u0, Y: float32(f0)},
				math3d.Vec2{X: u1, Y: float32(f0)},
				math3d.Vec2{X: u1, Y: float32(f1)},
				math3d.Vec2{X: u0, Y: float32(f1)})
		}
	}

	// Ridge saddle trim bar connecting the twin king poles.
	mcctAddCylinder(ms.goldMetal, mcctV(-ridgeHalf, peakY+0.04, 0), mcctV(ridgeHalf, peakY+0.04, 0), 0.065, 0.065, 8, true, true)

	// Side walls & scalloped valance skirt around perimeter, leaving front (+Z) entry archway open.
	entryHalfAng := math.Atan2(math.Min(rx*0.30, 1.85), rz)
	valanceDrop := math.Min(0.48, eaveY*0.18)

	for i := 0; i < totalSegs; i++ {
		stripeIdx := i / subPerStripe
		sm := ms.stripe(stripeIdx)
		t0 := 2.0 * math.Pi * float64(i) / float64(totalSegs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(totalSegs)
		tMid := 0.5 * (t0 + t1)

		e0, e1 := perimAt(t0), perimAt(t1)
		// Scalloped valance skirt runs all around the eave.
		mcctAddScallopSegment(sm, e0, e1, valanceDrop, 2)
		// Gold tassel bead at each stripe seam along eave.
		if i%subPerStripe == 0 {
			mcctAddSphere(ms.goldMetal, mcctV(e0.x, e0.y-valanceDrop*0.62, e0.z), 0.055, 5, 7)
		}

		// Skip front entrance opening centered at theta = pi/2 (+Z).
		angDiff := math.Abs(math.Atan2(math.Sin(tMid-math.Pi*0.5), math.Cos(tMid-math.Pi*0.5)))
		if angDiff < entryHalfAng {
			continue
		}

		b0 := mcctV(e0.x, 0, e0.z)
		b1 := mcctV(e1.x, 0, e1.z)
		mcctAddDoubleSidedQuad(sm, b0, b1, e1, e0,
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
	}

	// Twin king-pole masts, gold finials, and fluttering pennants.
	finialScale := math.Max(0.65, opts.Height/8.5)
	poleRadius := math.Max(0.08, opts.Height*0.015)
	for idx, sx := range []float64{-ridgeHalf, ridgeHalf} {
		mastTop := mcctV(sx, finialTopY-0.82*finialScale, 0)
		mcctAddCylinder(ms.timber, mcctV(sx, 0, 0), mastTop, poleRadius*1.25, poleRadius*0.78, 10, true, true)
		mcctAddCylinder(ms.darkIron, mcctV(sx, 0, 0), mcctV(sx, 0.25, 0), poleRadius*1.45, poleRadius*1.35, 10, true, true)
		mcctAddFinial(ms.goldMetal, mastTop, finialScale)

		pennantYaw := 0.25 + rng.rangeF(-0.18, 0.18)
		if idx == 1 {
			pennantYaw = -0.15 + rng.rangeF(-0.18, 0.18)
		}
		pennantMesh := ms.canvasPrimary
		if idx == 1 {
			pennantMesh = ms.canvasAccent
		}
		mcctAddPennant(pennantMesh, mastTop.add(mcctV(0, 0.08*finialScale, 0)),
			1.65*finialScale, 0.42*finialScale, pennantYaw, rng)
	}

	// Perimeter quarter poles, guy-ropes, and wooden stakes.
	stakeDist := math.Max(0.95, math.Min(rx, rz)*0.24)
	stakeLen := 0.62
	for s := 0; s < stripes; s++ {
		theta := 2.0 * math.Pi * float64(s) / float64(stripes)
		angDiff := math.Abs(math.Atan2(math.Sin(theta-math.Pi*0.5), math.Cos(theta-math.Pi*0.5)))
		if angDiff < entryHalfAng*1.15 {
			continue
		}
		eaveP := perimAt(theta)
		poleBase := mcctV(eaveP.x*0.97, 0, eaveP.z*0.97)
		poleTop := mcctV(eaveP.x*0.985, eaveY+0.12, eaveP.z*0.985)
		mcctAddCylinder(ms.timber, poleBase, poleTop, 0.055, 0.045, 7, true, true)
		mcctAddSphere(ms.goldMetal, poleTop.add(mcctV(0, 0.04, 0)), 0.06, 5, 7)

		outDir := mcctV(math.Cos(theta)/rx, 0, math.Sin(theta)/rz).norm()
		mcctAddStakeAndGuyRope(ms, eaveP, outDir, stakeDist, stakeLen, rng)
	}

	// Parted curtain entry archway + glowing marquee bulb arch + ticket barrel at +Z.
	mcctBuildBigTopEntrance(ms, rx, rz, eaveY, entryHalfAng, rng)
}

func mcctBuildBigTopEntrance(ms *mcctMeshes, rx, rz, eaveY, entryHalfAng float64, rng *mcctRNG) {
	halfSpan := math.Max(1.1, rx*math.Sin(entryHalfAng)*0.96)
	entryZ := rz * math.Cos(entryHalfAng)
	archZ := entryZ + 0.55
	archTopY := eaveY * 0.96

	// Flanking timber entry columns with gold rings & iron bases.
	for _, sign := range []float64{-1, 1} {
		px := sign * halfSpan
		mcctAddCylinder(ms.timber, mcctV(px, 0, archZ), mcctV(px, archTopY+0.35, archZ), 0.11, 0.095, 10, true, true)
		mcctAddCylinder(ms.darkIron, mcctV(px, 0, archZ), mcctV(px, 0.22, archZ), 0.13, 0.125, 10, true, true)
		mcctAddFinial(ms.goldMetal, mcctV(px, archTopY+0.35, archZ), 0.45)

		// Tie-back beam connecting entry post to tent eave.
		mcctAddCylinder(ms.timber, mcctV(px, archTopY, entryZ-0.1), mcctV(px, archTopY, archZ), 0.065, 0.065, 8, true, true)
	}

	// Curved marquee archway header board & glowing marquee bulbs.
	archSegs := 14
	archRise := math.Min(0.85, eaveY*0.30)
	bandH := 0.42
	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		x0 := -halfSpan + 2*halfSpan*t0
		x1 := -halfSpan + 2*halfSpan*t1
		y0 := archTopY - 0.15 + archRise*math.Sin(t0*math.Pi)
		y1 := archTopY - 0.15 + archRise*math.Sin(t1*math.Pi)

		// Front and back marquee arch faces.
		f0 := mcctV(x0, y0, archZ+0.09)
		f1 := mcctV(x1, y1, archZ+0.09)
		f2 := mcctV(x1, y1+bandH, archZ+0.09)
		f3 := mcctV(x0, y0+bandH, archZ+0.09)
		b0 := mcctV(x0, y0, archZ-0.09)
		b1 := mcctV(x1, y1, archZ-0.09)
		b2 := mcctV(x1, y1+bandH, archZ-0.09)
		b3 := mcctV(x0, y0+bandH, archZ-0.09)

		u00, u10, u11, u01 := math3d.Vec2{X: float32(t0), Y: 0}, math3d.Vec2{X: float32(t1), Y: 0}, math3d.Vec2{X: float32(t1), Y: 1}, math3d.Vec2{X: float32(t0), Y: 1}
		mcctAddQuad(ms.canvasAccent, f0, f1, f2, f3, u00, u10, u11, u01)
		mcctAddQuad(ms.canvasAccent, b1, b0, b3, b2, u00, u10, u11, u01)
		mcctAddQuad(ms.goldMetal, f3, f2, b2, b3, u00, u10, u11, u01) // top gold rim
		mcctAddQuad(ms.goldMetal, b0, b1, f1, f0, u00, u10, u11, u01) // bottom gold rim

		// Emissive marquee bulbs along the front of the arch.
		tm := 0.5 * (t0 + t1)
		xm := -halfSpan + 2*halfSpan*tm
		ym := archTopY - 0.15 + archRise*math.Sin(tm*math.Pi) + bandH*0.5
		mcctAddBulb(ms, mcctV(xm, ym, archZ+0.15), 0.068, mcctV(0, 0, -1))
	}

	// Parted burgundy velvet curtains sweeping from top center to both sides.
	curtSegsY := 10
	curtSegsX := 5
	for _, sign := range []float64{-1, 1} {
		for iy := 0; iy < curtSegsY; iy++ {
			v0 := float64(iy) / float64(curtSegsY)
			v1 := float64(iy+1) / float64(curtSegsY)
			y0 := archTopY * (1.0 - v0)
			y1 := archTopY * (1.0 - v1)

			// Inner edge sweeps outward from x=0 at top, pinched at tie-back (v=0.62).
			innerAt := func(v float64) float64 {
				pinch := math.Sin(math.Min(1.0, v/0.65) * math.Pi * 0.5)
				flare := 0.0
				if v > 0.65 {
					flare = -0.16 * (v - 0.65) / 0.35
				}
				return sign * halfSpan * math.Max(0.02, 0.78*pinch+flare)
			}
			in0, in1 := innerAt(v0), innerAt(v1)
			outX := sign * (halfSpan - 0.06)

			for ix := 0; ix < curtSegsX; ix++ {
				u0 := float64(ix) / float64(curtSegsX)
				u1 := float64(ix+1) / float64(curtSegsX)
				x00 := in0 + (outX-in0)*u0
				x10 := in0 + (outX-in0)*u1
				x01 := in1 + (outX-in1)*u0
				x11 := in1 + (outX-in1)*u1

				fold0 := 0.055 * math.Sin(u0*3.0*math.Pi)
				fold1 := 0.055 * math.Sin(u1*3.0*math.Pi)
				p00 := mcctV(x00, y0, archZ-0.14+fold0)
				p10 := mcctV(x10, y0, archZ-0.14+fold1)
				p11 := mcctV(x11, y1, archZ-0.14+fold1)
				p01 := mcctV(x01, y1, archZ-0.14+fold0)
				mcctAddDoubleSidedQuad(ms.canvasAccent, p00, p10, p11, p01,
					math3d.Vec2{X: float32(u0), Y: float32(v0)},
					math3d.Vec2{X: float32(u1), Y: float32(v0)},
					math3d.Vec2{X: float32(u1), Y: float32(v1)},
					math3d.Vec2{X: float32(u0), Y: float32(v1)})
			}
		}

		// Gold/hemp curtain tie-back sash at v=0.62.
		tieY := archTopY * 0.38
		mcctAddRope(ms.rope, mcctV(sign*(halfSpan-0.02), tieY, archZ-0.02),
			mcctV(sign*(halfSpan*0.76), tieY-0.05, archZ-0.22), 0.04, 0.028, 5, 5)
	}

	// Classic wooden ticket barrel beside the entrance archway.
	barrelX := halfSpan + 0.85 + rng.rangeF(-0.08, 0.08)
	barrelZ := archZ + 0.45 + rng.rangeF(-0.08, 0.08)
	mcctAddTicketBarrel(ms, mcctV(barrelX, 0, barrelZ))
}

func mcctAddTicketBarrel(ms *mcctMeshes, base mcctVec3) {
	h := 1.02
	rBot, rMid, rTop := 0.32, 0.39, 0.34
	mcctAddCylinder(ms.timber, base, base.add(mcctV(0, h*0.5, 0)), rBot, rMid, 12, true, false)
	mcctAddCylinder(ms.timber, base.add(mcctV(0, h*0.5, 0)), base.add(mcctV(0, h, 0)), rMid, rTop, 12, false, true)
	// Burnished gold hoops.
	for _, frac := range []float64{0.18, 0.50, 0.82} {
		y := h * frac
		r := rMid
		if frac < 0.5 {
			r = rBot + (rMid-rBot)*(frac/0.5)
		} else {
			r = rMid + (rTop-rMid)*((frac-0.5)/0.5)
		}
		mcctAddCylinder(ms.goldMetal, base.add(mcctV(0, y-0.025, 0)), base.add(mcctV(0, y+0.025, 0)), r+0.014, r+0.014, 12, true, true)
	}
	// Small brass ticket roll spindle on top of the barrel.
	mcctAddBox(ms.timber, base.add(mcctV(0, h+0.04, 0)), mcctV(0.18, 0.04, 0.14), 0.25)
	mcctAddCylinder(ms.goldMetal, base.add(mcctV(-0.08, h+0.13, 0)), base.add(mcctV(0.08, h+0.13, 0)), 0.065, 0.065, 10, true, true)
}

// ---------------------------------------------------------------------------
// Style 2: Medieval Royal Jousting Tournament Pavilion
// ---------------------------------------------------------------------------

func mcctBuildPavilion(ms *mcctMeshes, opts mcctOptions, rng *mcctRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	eaveY := opts.Height * 0.42
	peakY := opts.Height * 0.84
	finialTopY := opts.Height

	// Regular hexagonal footprint oriented so flat face faces +Z (front entrance).
	const hexSides = 6
	corners := make([]mcctVec3, hexSides)
	for i := 0; i < hexSides; i++ {
		// Offset by pi/6 so edge between corner 1 and corner 2 sits squarely at +Z.
		ang := math.Pi/6.0 + float64(i)*(math.Pi/3.0)
		corners[i] = mcctV(rx*math.Cos(ang), eaveY, rz*math.Sin(ang))
	}

	// Striped hexagonal conical roof (2 or more stripes per hexagonal face).
	stripesPerFace := opts.Stripes / hexSides
	if stripesPerFace < 2 {
		stripesPerFace = 2
	}
	if stripesPerFace%2 != 0 {
		stripesPerFace++
	}
	roofRings := 8
	sagAmp := (peakY - eaveY) * 0.11
	peak := mcctV(0, peakY, 0)
	valanceDrop := math.Min(0.46, eaveY*0.19)

	for side := 0; side < hexSides; side++ {
		c0 := corners[side]
		c1 := corners[(side+1)%hexSides]

		// Striped roof gores for this hexagonal face.
		for st := 0; st < stripesPerFace; st++ {
			sm := ms.stripe(side*stripesPerFace + st)
			f0 := float64(st) / float64(stripesPerFace)
			f1 := float64(st+1) / float64(stripesPerFace)
			e0 := c0.lerp(c1, f0)
			e1 := c0.lerp(c1, f1)

			for r := 0; r < roofRings; r++ {
				t0 := float64(r) / float64(roofRings)
				t1 := float64(r+1) / float64(roofRings)
				s0 := math.Sin(t0*math.Pi) * sagAmp
				s1 := math.Sin(t1*math.Pi) * sagAmp

				a := e0.lerp(peak, t0)
				b := e1.lerp(peak, t0)
				c := e1.lerp(peak, t1)
				d := e0.lerp(peak, t1)
				a.y -= s0
				b.y -= s0
				c.y -= s1
				d.y -= s1

				if r == roofRings-1 {
					mcctAddDoubleSidedTri(sm, a, b, peak,
						math3d.Vec2{X: 0, Y: float32(t0)},
						math3d.Vec2{X: 1, Y: float32(t0)},
						math3d.Vec2{X: 0.5, Y: 1})
				} else {
					mcctAddDoubleSidedQuad(sm, a, b, c, d,
						math3d.Vec2{X: 0, Y: float32(t0)},
						math3d.Vec2{X: 1, Y: float32(t0)},
						math3d.Vec2{X: 1, Y: float32(t1)},
						math3d.Vec2{X: 0, Y: float32(t1)})
				}
			}

			// Heraldic scalloped valance along eave.
			valSm := ms.canvasAccent
			if (side*stripesPerFace+st)%2 == 1 {
				valSm = ms.canvasSecondary
			}
			mcctAddScallopSegment(valSm, e0, e1, valanceDrop, 2)

			// Side == 1 is the front (+Z) face; leave open for draped entry flaps.
			if side == 1 {
				continue
			}

			// Vertical striped wall panel.
			b0 := mcctV(e0.x, 0, e0.z)
			b1 := mcctV(e1.x, 0, e1.z)
			mcctAddDoubleSidedQuad(sm, b0, b1, e1, e0,
				math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0},
				math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
		}
	}

	// Front (+Z) draped parted entry flaps (side 1: corners[1] is +X,+Z; corners[2] is -X,+Z).
	frontRight := corners[1]
	frontLeft := corners[2]
	frontMidTop := frontLeft.lerp(frontRight, 0.5)
	for idx, corner := range []mcctVec3{frontLeft, frontRight} {
		flapSm := ms.canvasPrimary
		if idx == 1 {
			flapSm = ms.canvasSecondary
		}
		tiePt := mcctV(corner.x, eaveY*0.42, corner.z+0.12)
		botPt := mcctV(corner.x, 0, corner.z+0.06)
		innerBot := frontLeft.lerp(frontRight, 0.14)
		if idx == 1 {
			innerBot = frontLeft.lerp(frontRight, 0.86)
		}
		innerBot.y = 0
		innerBot.z += 0.08
		// Upper draped triangle from center top to corner & tie-back.
		mcctAddDoubleSidedQuad(flapSm, tiePt, corner, frontMidTop, tiePt.lerp(frontMidTop, 0.45).add(mcctV(0, -0.08, 0.08)),
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
		// Lower skirt flare from tie-back to ground.
		mcctAddDoubleSidedQuad(flapSm, botPt, innerBot, tiePt.lerp(mcctV(innerBot.x, tiePt.y, innerBot.z), 0.35), tiePt,
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
		// Braided hemp tie-back rope.
		mcctAddRope(ms.rope, mcctV(corner.x, eaveY*0.44, corner.z-0.05), tiePt.add(mcctV(0, -0.02, 0.04)), 0.03, 0.022, 5, 5)
	}

	// Central timber king pole, gilded finial & summit pennant.
	finialScale := math.Max(0.65, opts.Height/6.0)
	mastTop := mcctV(0, finialTopY-0.82*finialScale, 0)
	mcctAddCylinder(ms.timber, mcctV(0, 0, 0), mastTop, 0.10, 0.075, 10, true, true)
	mcctAddCylinder(ms.goldMetal, mcctV(0, peakY-0.12, 0), mcctV(0, peakY+0.12, 0), 0.18, 0.13, 12, true, true)
	mcctAddFinial(ms.goldMetal, mastTop, finialScale)
	mcctAddPennant(ms.canvasAccent, mastTop.add(mcctV(0, 0.05*finialScale, 0)),
		1.55*finialScale, 0.38*finialScale, 0.12+rng.rangeF(-0.15, 0.15), rng)

	// Corner poles, gold caps, guy-ropes, and stakes at all 6 corners.
	stakeDist := math.Max(0.85, math.Min(rx, rz)*0.32)
	for i := 0; i < hexSides; i++ {
		c := corners[i]
		mcctAddCylinder(ms.timber, mcctV(c.x*0.97, 0, c.z*0.97), mcctV(c.x*0.97, eaveY+0.18, c.z*0.97), 0.055, 0.048, 8, true, true)
		mcctAddSphere(ms.goldMetal, mcctV(c.x*0.97, eaveY+0.23, c.z*0.97), 0.068, 6, 8)
		mcctAddStakeAndGuyRope(ms, c, mcctV(c.x, 0, c.z), stakeDist, 0.56, rng)
	}

	// Flanking heraldic tournament banner standards + hanging lanterns outside the front entrance.
	for _, sign := range []float64{-1, 1} {
		bx := sign * (rx*0.62 + 0.55)
		bz := rz*0.86 + 0.72
		stdH := eaveY * 1.42
		mcctAddCylinder(ms.timber, mcctV(bx, 0, bz), mcctV(bx, stdH, bz), 0.055, 0.042, 8, true, true)
		mcctAddCylinder(ms.darkIron, mcctV(bx, 0, bz), mcctV(bx, 0.18, bz), 0.08, 0.065, 8, true, true)
		mcctAddFinial(ms.goldMetal, mcctV(bx, stdH, bz), 0.42)

		// Horizontal gold banner crossbar.
		barY := stdH - 0.16
		mcctAddCylinder(ms.goldMetal, mcctV(bx-0.42, barY, bz), mcctV(bx+0.42, barY, bz), 0.022, 0.022, 8, true, true)
		mcctAddSphere(ms.goldMetal, mcctV(bx-0.44, barY, bz), 0.038, 5, 7)
		mcctAddSphere(ms.goldMetal, mcctV(bx+0.44, barY, bz), 0.038, 5, 7)

		// Swallowtail heraldic banner hanging from the crossbar.
		banTop := barY - 0.03
		banMid := barY - 1.18
		banTip := barY - 1.56
		sway := rng.rangeF(-0.04, 0.04)
		pTL := mcctV(bx-0.34, banTop, bz+0.02)
		pTR := mcctV(bx+0.34, banTop, bz+0.02)
		pML := mcctV(bx-0.34, banMid, bz+0.04+sway)
		pMR := mcctV(bx+0.34, banMid, bz+0.04+sway)
		pMC := mcctV(bx, banMid+0.08, bz+0.04+sway)
		pBL := mcctV(bx-0.34, banTip, bz+0.06+sway*1.5)
		pBR := mcctV(bx+0.34, banTip, bz+0.06+sway*1.5)

		mcctAddDoubleSidedQuad(ms.canvasAccent, pML, pMR, pTR, pTL,
			math3d.Vec2{X: 0, Y: 0.25}, math3d.Vec2{X: 1, Y: 0.25},
			math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
		mcctAddDoubleSidedTri(ms.canvasAccent, pML, pBL, pMC,
			math3d.Vec2{X: 0, Y: 0.25}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.25})
		mcctAddDoubleSidedTri(ms.canvasAccent, pMC, pBR, pMR,
			math3d.Vec2{X: 0.5, Y: 0.25}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 1, Y: 0.25})

		// Gold heraldic crest diamond on banner center.
		cY := 0.5 * (banTop + banMid)
		mcctAddDoubleSidedQuad(ms.canvasSecondary,
			mcctV(bx, cY-0.22, bz+0.05),
			mcctV(bx+0.16, cY, bz+0.05),
			mcctV(bx, cY+0.22, bz+0.05),
			mcctV(bx-0.16, cY, bz+0.05),
			math3d.Vec2{X: 0.5, Y: 0}, math3d.Vec2{X: 1, Y: 0.5},
			math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 0, Y: 0.5})

		// Hanging iron lantern with glowing warm bulb on inner side of crossbar.
		lanX := bx - sign*0.30
		lanY := barY - 0.36
		mcctAddCylinder(ms.darkIron, mcctV(lanX, barY, bz), mcctV(lanX, lanY+0.14, bz), 0.012, 0.012, 5, true, true)
		mcctAddCylinder(ms.darkIron, mcctV(lanX, lanY+0.10, bz), mcctV(lanX, lanY+0.16, bz), 0.11, 0.06, 6, true, true)
		mcctAddCylinder(ms.darkIron, mcctV(lanX, lanY-0.12, bz), mcctV(lanX, lanY-0.08, bz), 0.08, 0.10, 6, true, true)
		mcctAddBulb(ms, mcctV(lanX, lanY, bz), 0.075, mcctV(0, 1, 0))
	}
}

// ---------------------------------------------------------------------------
// Style 3: Vintage Carnival Sideshow / Midway Marquee Tent
// ---------------------------------------------------------------------------

func mcctBuildSideshow(ms *mcctMeshes, opts mcctOptions, rng *mcctRNG) {
	hw := opts.Width * 0.5
	hd := opts.Depth * 0.5
	eaveY := opts.Height * 0.56
	peakY := opts.Height * 0.90
	finialTopY := opts.Height

	stripes := opts.Stripes
	if stripes%2 != 0 {
		stripes++
	}
	roofRings := 6
	sagAmp := (peakY - eaveY) * 0.08
	overhang := 0.32
	valanceDrop := math.Min(0.36, eaveY*0.16)

	// Pitched striped ridge roof (front +Z slope and back -Z slope).
	for i := 0; i < stripes; i++ {
		sm := ms.stripe(i)
		x0 := -hw - overhang + (opts.Width+2*overhang)*float64(i)/float64(stripes)
		x1 := -hw - overhang + (opts.Width+2*overhang)*float64(i+1)/float64(stripes)

		for _, zSign := range []float64{1, -1} {
			e0 := mcctV(x0, eaveY, zSign*(hd+overhang))
			e1 := mcctV(x1, eaveY, zSign*(hd+overhang))
			r0 := mcctV(x0, peakY, 0)
			r1 := mcctV(x1, peakY, 0)

			for r := 0; r < roofRings; r++ {
				f0 := float64(r) / float64(roofRings)
				f1 := float64(r+1) / float64(roofRings)
				s0 := math.Sin(f0*math.Pi) * sagAmp
				s1 := math.Sin(f1*math.Pi) * sagAmp
				a := e0.lerp(r0, f0)
				b := e1.lerp(r1, f0)
				c := e1.lerp(r1, f1)
				d := e0.lerp(r0, f1)
				a.y -= s0
				b.y -= s0
				c.y -= s1
				d.y -= s1
				mcctAddDoubleSidedQuad(sm, a, b, c, d,
					math3d.Vec2{X: 0, Y: float32(f0)}, math3d.Vec2{X: 1, Y: float32(f0)},
					math3d.Vec2{X: 1, Y: float32(f1)}, math3d.Vec2{X: 0, Y: float32(f1)})
			}

			// Scalloped awning valance along front & back eaves.
			mcctAddScallopSegment(sm, e0, e1, valanceDrop, 1)
		}

		// Striped back wall (-Z).
		bx0 := -hw + opts.Width*float64(i)/float64(stripes)
		bx1 := -hw + opts.Width*float64(i+1)/float64(stripes)
		mcctAddDoubleSidedQuad(sm,
			mcctV(bx0, 0, -hd), mcctV(bx1, 0, -hd),
			mcctV(bx1, eaveY, -hd), mcctV(bx0, eaveY, -hd),
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
	}

	// Striped side walls and gable triangles (-X and +X).
	sideStripes := 6
	for _, xSign := range []float64{-1, 1} {
		x := xSign * hw
		for j := 0; j < sideStripes; j++ {
			sm := ms.stripe(j)
			z0 := -hd + opts.Depth*float64(j)/float64(sideStripes)
			z1 := -hd + opts.Depth*float64(j+1)/float64(sideStripes)
			mcctAddDoubleSidedQuad(sm,
				mcctV(x, 0, z0), mcctV(x, 0, z1),
				mcctV(x, eaveY, z1), mcctV(x, eaveY, z0),
				math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0},
				math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
		}
		// Gable end triangle.
		mcctAddDoubleSidedTri(ms.canvasPrimary,
			mcctV(x, eaveY, -hd), mcctV(x, eaveY, hd), mcctV(x, peakY, 0),
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
		// Side eave valance.
		mcctAddScallopSegment(ms.canvasAccent,
			mcctV(xSign*(hw+overhang), eaveY, -hd-overhang),
			mcctV(xSign*(hw+overhang), eaveY, hd+overhang),
			valanceDrop*0.85, 6)
	}

	// Ridge beam, twin ridge finial masts, and fluttering pennants.
	mcctAddCylinder(ms.timber, mcctV(-hw-overhang, peakY-0.04, 0), mcctV(hw+overhang, peakY-0.04, 0), 0.065, 0.065, 8, true, true)
	finialScale := math.Max(0.45, (finialTopY-peakY)/0.85)
	for idx, xSign := range []float64{-1, 1} {
		px := xSign * hw
		mastTop := mcctV(px, finialTopY-0.82*finialScale, 0)
		mcctAddCylinder(ms.timber, mcctV(px, 0, 0), mastTop, 0.065, 0.052, 8, true, true)
		mcctAddFinial(ms.goldMetal, mastTop, finialScale)
		penSm := ms.canvasPrimary
		if idx == 1 {
			penSm = ms.canvasAccent
		}
		mcctAddPennant(penSm, mastTop.add(mcctV(0, 0.04*finialScale, 0)),
			1.05*finialScale, 0.28*finialScale, 0.15*xSign+rng.rangeF(-0.12, 0.12), rng)
	}

	// Corner timber posts, eave crossbeams, iron brackets, and rear/side guy-ropes.
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			px := xSign * hw
			pz := zSign * hd
			mcctAddCylinder(ms.timber, mcctV(px, 0, pz), mcctV(px, eaveY, pz), 0.068, 0.060, 8, true, true)
			mcctAddCylinder(ms.darkIron, mcctV(px, 0, pz), mcctV(px, 0.16, pz), 0.085, 0.082, 8, true, true)
			mcctAddBox(ms.darkIron, mcctV(px, eaveY-0.06, pz), mcctV(0.09, 0.09, 0.09), 0)

			// Guy-ropes anchored outward at all 4 corners.
			outDir := mcctV(xSign*0.85, 0, zSign*0.52).norm()
			mcctAddStakeAndGuyRope(ms, mcctV(xSign*(hw+overhang), eaveY, zSign*(hd+overhang)), outDir, 1.05, 0.52, rng)
		}
	}

	// Overhead carnival marquee header sign board under the front eave.
	signW := opts.Width * 0.72
	signH := math.Min(0.52, eaveY*0.22)
	signY := eaveY - signH*0.55
	signZ := hd + 0.06
	mcctAddBox(ms.canvasAccent, mcctV(0, signY, signZ), mcctV(signW*0.5, signH*0.5, 0.05), 0)
	// Burnished gold frame molding around the marquee board.
	mcctAddBox(ms.goldMetal, mcctV(0, signY+signH*0.5+0.03, signZ), mcctV(signW*0.5+0.05, 0.035, 0.07), 0)
	mcctAddBox(ms.goldMetal, mcctV(0, signY-signH*0.5-0.03, signZ), mcctV(signW*0.5+0.05, 0.035, 0.07), 0)
	mcctAddBox(ms.goldMetal, mcctV(-signW*0.5-0.03, signY, signZ), mcctV(0.035, signH*0.5+0.06, 0.07), 0)
	mcctAddBox(ms.goldMetal, mcctV(signW*0.5+0.03, signY, signZ), mcctV(0.035, signH*0.5+0.06, 0.07), 0)

	// Wooden midway game counter along the open front (+Z).
	counterH := math.Min(0.96, eaveY*0.42)
	counterD := 0.68
	counterZ := hd - counterD*0.35
	// Countertop slab.
	mcctAddBox(ms.timber, mcctV(0, counterH, counterZ), mcctV(hw-0.06, 0.045, counterD*0.5+0.06), 0)
	// Solid wooden front apron & striped bunting skirt on counter front.
	mcctAddBox(ms.timber, mcctV(0, counterH*0.48, counterZ+counterD*0.42), mcctV(hw-0.10, counterH*0.48, 0.045), 0)
	mcctAddBox(ms.canvasAccent, mcctV(0, counterH*0.48, counterZ+counterD*0.475), mcctV(hw-0.28, counterH*0.36, 0.015), 0)
	// Counter support legs & interior prize shelf against back wall.
	for _, lx := range []float64{-hw + 0.18, 0, hw - 0.18} {
		mcctAddBox(ms.timber, mcctV(lx, counterH*0.48, counterZ-counterD*0.36), mcctV(0.055, counterH*0.48, 0.055), 0)
	}
	mcctAddBox(ms.timber, mcctV(0, counterH*1.12, -hd+0.34), mcctV(hw-0.24, 0.035, 0.24), 0)
	mcctAddBox(ms.timber, mcctV(0, counterH*0.64, -hd+0.34), mcctV(hw-0.24, 0.035, 0.24), 0)

	// Festive pennant bunting line + glowing carnival string bulbs across the front eave.
	buntA := mcctV(-hw-overhang, eaveY-0.08, hd+overhang+0.08)
	buntB := mcctV(hw+overhang, eaveY-0.08, hd+overhang+0.08)
	buntSag := 0.34 + rng.rangeF(-0.04, 0.04)
	mcctAddRope(ms.rope, buntA, buntB, buntSag, 0.014, 16, 5)

	numFlags := 14
	for i := 0; i < numFlags; i++ {
		t0 := float64(i) / float64(numFlags)
		t1 := float64(i+1) / float64(numFlags)
		tm := 0.5 * (t0 + t1)
		p0 := buntA.lerp(buntB, t0)
		p1 := buntA.lerp(buntB, t1)
		pm := buntA.lerp(buntB, tm)
		p0.y -= buntSag * 4.0 * t0 * (1.0 - t0)
		p1.y -= buntSag * 4.0 * t1 * (1.0 - t1)
		pm.y -= buntSag * 4.0 * tm * (1.0 - tm)

		tip := mcctV(pm.x, pm.y-0.28, pm.z+0.03)
		var flagSm *mcctSubmesh
		switch i % 3 {
		case 0:
			flagSm = ms.canvasPrimary
		case 1:
			flagSm = ms.canvasSecondary
		default:
			flagSm = ms.canvasAccent
		}
		mcctAddDoubleSidedTri(flagSm, p0, p1, tip,
			math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0.5, Y: 0})
	}

	// String bulbs along the front eave and framing the marquee sign.
	numBulbs := 11
	for i := 0; i < numBulbs; i++ {
		t := (float64(i) + 0.5) / float64(numBulbs)
		p := buntA.lerp(buntB, t)
		p.y -= buntSag*4.0*t*(1.0-t) + 0.08
		mcctAddBulb(ms, p, 0.056, mcctV(0, 1, 0))
	}
	signBulbs := 9
	for i := 0; i < signBulbs; i++ {
		t := float64(i) / float64(signBulbs-1)
		bx := -signW*0.46 + signW*0.92*t
		mcctAddBulb(ms, mcctV(bx, signY+signH*0.5+0.03, signZ+0.09), 0.044, mcctV(0, 0, -1))
		mcctAddBulb(ms, mcctV(bx, signY-signH*0.5-0.03, signZ+0.09), 0.044, mcctV(0, 0, -1))
	}
}

// ---------------------------------------------------------------------------
// Scene assembly & GLB export
// ---------------------------------------------------------------------------

func mcctBuild(opts mcctOptions) (*scenemodel.Built, mcctReport, error) {
	ms := mcctNewMeshes()
	rng := mcctNewRNG(opts.Seed)

	switch opts.Style {
	case "bigtop":
		mcctBuildBigTop(ms, opts, rng)
	case "pavilion":
		mcctBuildPavilion(ms, opts, rng)
	case "sideshow":
		mcctBuildSideshow(ms, opts, rng)
	default:
		return nil, mcctReport{}, fmt.Errorf("gen mesh circus: unknown style %q", opts.Style)
	}

	// Ground cleanly at Y=0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range ms.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mcctBuildMaterials(opts)
	type mcctGroup struct {
		mesh *mcctSubmesh
		mat  scenemodel.Material
	}
	groups := []mcctGroup{
		{ms.canvasPrimary, mats[0]},
		{ms.canvasSecondary, mats[1]},
		{ms.canvasAccent, mats[2]},
		{ms.timber, mats[3]},
		{ms.rope, mats[4]},
		{ms.goldMetal, mats[5]},
		{ms.darkIron, mats[6]},
		{ms.marqueeBulb, mats[7]},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("circustent")
	if err := root.AddChild(node); err != nil {
		return nil, mcctReport{}, fmt.Errorf("gen mesh circus: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"circustent": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "circustent",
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
	for i := 0; i < 3; i++ {
		if math.Abs(bMin[i]) < 1e-9 {
			bMin[i] = 0
		}
		if math.Abs(bMax[i]) < 1e-9 {
			bMax[i] = 0
		}
	}

	rep := mcctReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Stripes:   opts.Stripes,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mcctWriteGLB(outPath string, opts mcctOptions) (mcctReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcctReport{}, errors.New("gen mesh circus: output path is required")
	}

	built, rep, err := mcctBuild(opts)
	if err != nil {
		return mcctReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcctReport{}, fmt.Errorf("gen mesh circus: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mcctReport{}, fmt.Errorf("gen mesh circus: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshcircus-*.tmp")
	if err != nil {
		return mcctReport{}, fmt.Errorf("gen mesh circus: temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return mcctReport{}, fmt.Errorf("gen mesh circus: write %s: %w", outPath, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return mcctReport{}, fmt.Errorf("gen mesh circus: close %s: %w", outPath, err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		_ = os.Remove(tmpName)
		return mcctReport{}, fmt.Errorf("gen mesh circus: rename %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
