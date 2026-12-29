package meshe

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mextsStyleAmerican   = "american"
	mextsStyleRunningMan = "runningman"
	mextsStyleSciFi      = "scifi"

	mextsMountCeiling = "ceiling"
	mextsMountWall    = "wall"
	mextsMountChain   = "chain"

	mextsArrowNone  = "none"
	mextsArrowLeft  = "left"
	mextsArrowRight = "right"
	mextsArrowBoth  = "both"

	mextsMatAuto       = "auto"
	mextsMatWhite      = "white"
	mextsMatAluminum   = "aluminum"
	mextsMatBlack      = "black"
	mextsMatIndustrial = "industrial"

	mextsDefaultStyle    = mextsStyleAmerican
	mextsDefaultMount    = mextsMountCeiling
	mextsDefaultArrow    = mextsArrowRight
	mextsDefaultMaterial = mextsMatAuto
	mextsDefaultWidth    = 0.36
	mextsDefaultDepth    = 0.10
	mextsDefaultHeight   = 0.24
	mextsDefaultLit      = true
	mextsDefaultLamps    = true
	mextsDefaultSeed     = int64(1)
)

var MeshexitsignCommand = &clikit.Command{
	Name:    "meshexitsign",
	Summary: "Generate procedural illuminated emergency exit sign and corridor safety beacon GLBs",
	Define:  mextsDefine,
}

type mextsOptions struct {
	Style    string
	Mount    string
	Arrow    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Lit      bool
	Lamps    bool
	Seed     int64
}

type mextsReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Mount     string     `json:"mount"`
	Arrow     string     `json:"arrow"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Lamps     bool       `json:"lamps"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mextsResult struct {
	clikit.Result
	mextsReport
}

func mextsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		mount    string
		arrow    string
		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
		lamps    bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mextsDefaultStyle, "exit sign `style`: american, runningman, or scifi")
	fs.StringVar(&mount, "mount", mextsDefaultMount, "mounting hardware `type`: ceiling, wall, or chain")
	fs.StringVar(&arrow, "arrow", mextsDefaultArrow, "directional chevron `arrow`: none, left, right, or both")
	fs.StringVar(&material, "material", mextsDefaultMaterial, "housing `material` preset: auto, white, aluminum, black, or industrial")
	fs.Float64Var(&width, "width", mextsDefaultWidth, "overall sign `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mextsDefaultDepth, "overall sign `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mextsDefaultHeight, "overall sign `height` in meters (> 0)")
	fs.BoolVar(&lit, "lit", mextsDefaultLit, "enable glowing backlit sign face, chevron arrow, charge LED, and floodlight lenses")
	fs.BoolVar(&lamps, "lamps", mextsDefaultLamps, "include twin articulated side emergency spotlight heads")
	fs.Int64Var(&seed, "seed", mextsDefaultSeed, "deterministic PRNG `seed` for lamp aim and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh exitsign takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh exitsign needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mextsStyleAmerican, mextsStyleRunningMan, mextsStyleSciFi:
		default:
			return clikit.Usagef("-style must be american, runningman, or scifi, got %q", style)
		}

		mount = strings.ToLower(strings.TrimSpace(mount))
		switch mount {
		case mextsMountCeiling, mextsMountWall, mextsMountChain:
		default:
			return clikit.Usagef("-mount must be ceiling, wall, or chain, got %q", mount)
		}

		arrow = strings.ToLower(strings.TrimSpace(arrow))
		switch arrow {
		case mextsArrowNone, mextsArrowLeft, mextsArrowRight, mextsArrowBoth:
		default:
			return clikit.Usagef("-arrow must be none, left, right, or both, got %q", arrow)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mextsMatAuto
		}
		switch material {
		case mextsMatAuto, mextsMatWhite, mextsMatAluminum, mextsMatBlack, mextsMatIndustrial:
		default:
			return clikit.Usagef("-material must be auto, white, aluminum, black, or industrial, got %q", material)
		}
		resolvedMat := mextsResolveMaterial(style, material)

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mextsOptions{
			Style:    style,
			Mount:    mount,
			Arrow:    arrow,
			Material: resolvedMat,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Lit:      lit,
			Lamps:    lamps,
			Seed:     seed,
		}

		rep, err := mextsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mextsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshexitsign"},
			mextsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, mount=%s, arrow=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, lamps=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Mount, rep.Arrow, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Lamps, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mextsResolveMaterial(style, mat string) string {
	if mat != mextsMatAuto && mat != "" {
		return mat
	}
	switch style {
	case mextsStyleRunningMan:
		return mextsMatAluminum
	case mextsStyleSciFi:
		return mextsMatIndustrial
	default:
		return mextsMatWhite
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mextsRNG struct {
	state uint64
}

func mextsNewRNG(seed int64) *mextsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mextsRNG{state: s}
}

func (r *mextsRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mextsRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mextsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mextsVec3 struct {
	x, y, z float64
}

func (v mextsVec3) add(o mextsVec3) mextsVec3 { return mextsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mextsVec3) sub(o mextsVec3) mextsVec3 { return mextsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mextsVec3) scale(s float64) mextsVec3 { return mextsVec3{v.x * s, v.y * s, v.z * s} }
func (v mextsVec3) cross(o mextsVec3) mextsVec3 {
	return mextsVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mextsVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mextsVec3) norm() mextsVec3 {
	l := v.len()
	if l < 1e-12 {
		return mextsVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mextsOrthoBasis(dir mextsVec3) (mextsVec3, mextsVec3) {
	d := dir.norm()
	ref := mextsVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mextsVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mextsRotateEuler(p mextsVec3, yaw, pitch, roll float64) mextsVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mextsVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mextsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Submesh & Geometry Primitives
// ---------------------------------------------------------------------------

type mextsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mextsSubmesh) addVert(p, n mextsVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mextsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mextsSubmesh) addQuad(p0, p1, p2, p3, n mextsVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mextsSubmesh) addBox(center, size mextsVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mextsSubmesh) addOrientedBox(center, size mextsVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mextsVec3
		n   mextsVec3
		u   float64
		v   float64
	}
	faces := []face{
		{
			pts: [4]mextsVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mextsVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mextsVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mextsVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mextsVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mextsVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mextsVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mextsVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mextsVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mextsVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		{
			pts: [4]mextsVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mextsVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mextsRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mextsVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mextsRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mextsSubmesh) addBeam(p0, p1 mextsVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mextsOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mextsVec3) [4]mextsVec3 {
		return [4]mextsVec3{
			base.add(u.scale(-hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(hh)),
			base.add(u.scale(-hw)).add(v.scale(hh)),
		}
	}
	c0 := corners(p0)
	c1 := corners(p1)

	s.addQuad(c0[0], c0[1], c1[1], c1[0], v.scale(-1), 0, 0, w, length)
	s.addQuad(c0[1], c0[2], c1[2], c1[1], u, 0, 0, h, length)
	s.addQuad(c0[2], c0[3], c1[3], c1[2], v, 0, 0, w, length)
	s.addQuad(c0[3], c0[0], c1[0], c1[3], u.scale(-1), 0, 0, h, length)
	s.addQuad(c0[3], c0[2], c0[1], c0[0], d.scale(-1), 0, 0, w, h)
	s.addQuad(c1[0], c1[1], c1[2], c1[3], d, 0, 0, w, h)
}

func (s *mextsSubmesh) addCylinder(p0, p1 mextsVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mextsOrthoBasis(d)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		n := rad.add(d.scale(slope)).norm()
		ring0[i] = s.addVert(p0.add(rad.scale(r0)), n, t, 0)
		ring1[i] = s.addVert(p1.add(rad.scale(r1)), n, t, length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := d.scale(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.scale(ca).add(v.scale(sa))
			capVerts[i] = s.addVert(p0.add(rad.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := s.addVert(p1, d, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.scale(ca).add(v.scale(sa))
			capVerts[i] = s.addVert(p1.add(rad.scale(r1)), d, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func (s *mextsSubmesh) addTorus(center, axis mextsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax := axis.norm()
	u, v := mextsOrthoBasis(ax)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := u.scale(cp).add(v.scale(sp))
		ringCenter := center.add(radDir.scale(majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := radDir.scale(ct).add(ax.scale(st)).norm()
			p := ringCenter.add(n.scale(minorR))
			row[j] = s.addVert(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

func (s *mextsSubmesh) addSphere(center mextsVec3, radius float64, latSegs, lonSegs int) {
	if latSegs < 4 || lonSegs < 6 || radius <= 0 {
		return
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			n := mextsVec3{sp * ct, cp, sp * st}
			p := center.add(n.scale(radius))
			row[j] = s.addVert(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				s.addTri(a, d, b)
			}
			if i < latSegs-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Material Buckets
// ---------------------------------------------------------------------------

type mextsMats struct {
	housing  *mextsSubmesh
	trim     *mextsSubmesh
	metal    *mextsSubmesh
	face     *mextsSubmesh
	glow     *mextsSubmesh
	acrylic  *mextsSubmesh
	lampLens *mextsSubmesh
	led      *mextsSubmesh
	rubber   *mextsSubmesh
}

func mextsNewMats() *mextsMats {
	return &mextsMats{
		housing:  &mextsSubmesh{},
		trim:     &mextsSubmesh{},
		metal:    &mextsSubmesh{},
		face:     &mextsSubmesh{},
		glow:     &mextsSubmesh{},
		acrylic:  &mextsSubmesh{},
		lampLens: &mextsSubmesh{},
		led:      &mextsSubmesh{},
		rubber:   &mextsSubmesh{},
	}
}

func (m *mextsMats) all() []*mextsSubmesh {
	return []*mextsSubmesh{
		m.housing,
		m.trim,
		m.metal,
		m.face,
		m.glow,
		m.acrylic,
		m.lampLens,
		m.led,
		m.rubber,
	}
}

// ---------------------------------------------------------------------------
// Shared Sign Graphics & Hardware Builders
// ---------------------------------------------------------------------------

// mextsAddExitText builds extruded 3D block letters "EXIT" centered at (cx, cy)
// on the plane zFace with thickness t extruded along +zDir (+1 or -1).
func mextsAddExitText(sub *mextsSubmesh, cx, cy, zFace, zDir, totalW, letterH, stroke, depth float64) {
	zMid := zFace + zDir*depth*0.5
	letterW := totalW * 0.19
	gap := (totalW - 4.0*letterW) / 3.0
	startX := cx - totalW*0.5 + letterW*0.5

	// Mirror X on the rear face so "EXIT" reads left-to-right from behind too.
	mapX := func(lx float64) float64 {
		if zDir < 0 {
			return cx - (lx - cx)
		}
		return lx
	}
	bar := func(x0, y0, w, h float64) {
		sub.addBox(mextsVec3{mapX(x0), y0, zMid}, mextsVec3{w, h, depth})
	}
	diag := func(x0, y0, x1, y1 float64) {
		p0 := mextsVec3{mapX(x0), y0, zMid}
		p1 := mextsVec3{mapX(x1), y1, zMid}
		sub.addBeam(p0, p1, stroke*0.95, depth)
	}

	// E
	ex := startX
	bar(ex-letterW*0.5+stroke*0.5, cy, stroke, letterH)
	bar(ex, cy+letterH*0.5-stroke*0.5, letterW, stroke)
	bar(ex-letterW*0.08, cy, letterW*0.84, stroke)
	bar(ex, cy-letterH*0.5+stroke*0.5, letterW, stroke)

	// X
	xx := startX + letterW + gap
	hx := letterW*0.5 - stroke*0.35
	hy := letterH*0.5 - stroke*0.35
	diag(xx-hx, cy-hy, xx+hx, cy+hy)
	diag(xx-hx, cy+hy, xx+hx, cy-hy)

	// I
	ix := startX + 2.0*(letterW+gap)
	bar(ix, cy, stroke, letterH)
	bar(ix, cy+letterH*0.5-stroke*0.45, letterW*0.62, stroke*0.85)
	bar(ix, cy-letterH*0.5+stroke*0.45, letterW*0.62, stroke*0.85)

	// T
	tx := startX + 3.0*(letterW+gap)
	bar(tx, cy+letterH*0.5-stroke*0.5, letterW, stroke)
	bar(tx, cy-stroke*0.2, stroke, letterH-stroke*0.4)
}

// mextsAddChevron builds a crisp 3D V-shaped directional chevron pointing toward
// dirX (+1 right, -1 left) on plane zFace extruded along zDir.
func mextsAddChevron(sub *mextsSubmesh, cx, cy, zFace, zDir, dirX, size, stroke, depth float64) {
	zMid := zFace + zDir*depth*0.5
	tipX := cx + dirX*size*0.42
	tailX := cx - dirX*size*0.42
	halfH := size * 0.52

	pTip := mextsVec3{tipX, cy, zMid}
	pTop := mextsVec3{tailX, cy + halfH, zMid}
	pBot := mextsVec3{tailX, cy - halfH, zMid}
	sub.addBeam(pTop, pTip, stroke, depth)
	sub.addBeam(pBot, pTip, stroke, depth)
}

// mextsAddArrows places left/right directional chevrons according to opts.Arrow.
func mextsAddArrows(sub *mextsSubmesh, arrow string, offsetX, cy, zFace, zDir, size, stroke, depth float64) {
	if arrow == mextsArrowNone {
		return
	}
	wantLeft := arrow == mextsArrowLeft || arrow == mextsArrowBoth
	wantRight := arrow == mextsArrowRight || arrow == mextsArrowBoth
	if wantLeft {
		mextsAddChevron(sub, -offsetX, cy, zFace, zDir, -1, size, stroke, depth)
	}
	if wantRight {
		mextsAddChevron(sub, offsetX, cy, zFace, zDir, 1, size, stroke, depth)
	}
}

// mextsAddRunningMan builds an ISO 7010 stylized running-man & doorway pictogram.
func mextsAddRunningMan(sub *mextsSubmesh, cx, cy, zFace, zDir, w, h, depth float64) {
	zMid := zFace + zDir*depth*0.5
	stroke := h * 0.085
	mapX := func(lx float64) float64 {
		if zDir < 0 {
			return cx - (lx - cx)
		}
		return lx
	}
	seg := func(x0, y0, x1, y1, sw float64) {
		sub.addBeam(mextsVec3{mapX(x0), y0, zMid}, mextsVec3{mapX(x1), y1, zMid}, sw, depth)
	}

	// Open doorway outline on the right side of the pictogram.
	doorX := cx + w*0.28
	doorW := w * 0.34
	doorH := h * 0.86
	sub.addBox(mextsVec3{mapX(doorX), cy + doorH*0.5 - stroke*0.45, zMid}, mextsVec3{doorW, stroke * 0.9, depth})
	sub.addBox(mextsVec3{mapX(doorX + doorW*0.5 - stroke*0.45), cy, zMid}, mextsVec3{stroke * 0.9, doorH, depth})
	sub.addBox(mextsVec3{mapX(doorX - doorW*0.5 + stroke*0.45), cy + doorH*0.18, zMid}, mextsVec3{stroke * 0.9, doorH * 0.64, depth})

	// Running figure positioned to the left of the doorway, striding right.
	fx := cx - w*0.16
	// Head
	headC := mextsVec3{mapX(fx + w*0.05), cy + h*0.30, zMid}
	sub.addCylinder(
		mextsVec3{headC.x, headC.y, zFace},
		mextsVec3{headC.x, headC.y, zFace + zDir*depth},
		h*0.085, h*0.085, 14, true, true,
	)
	// Leaning torso
	seg(fx-w*0.02, cy-h*0.03, fx+w*0.04, cy+h*0.19, stroke*1.35)
	// Forward arm reaching toward door
	seg(fx+w*0.04, cy+h*0.16, fx+w*0.16, cy+h*0.14, stroke*0.85)
	seg(fx+w*0.16, cy+h*0.14, fx+w*0.21, cy+h*0.05, stroke*0.80)
	// Trailing arm bent back
	seg(fx+w*0.02, cy+h*0.15, fx-w*0.10, cy+h*0.11, stroke*0.85)
	seg(fx-w*0.10, cy+h*0.11, fx-w*0.16, cy+h*0.01, stroke*0.80)
	// Leading leg striding forward
	seg(fx-w*0.01, cy-h*0.04, fx+w*0.11, cy-h*0.17, stroke*0.95)
	seg(fx+w*0.11, cy-h*0.17, fx+w*0.19, cy-h*0.36, stroke*0.90)
	// Trailing leg pushing off behind
	seg(fx-w*0.03, cy-h*0.04, fx-w*0.13, cy-h*0.21, stroke*0.95)
	seg(fx-w*0.13, cy-h*0.21, fx-w*0.23, cy-h*0.32, stroke*0.90)
}

// mextsAddTestPanel adds the recessed push-to-test button and red charge status LED.
func mextsAddTestPanel(m *mextsMats, pos mextsVec3, faceDown bool) {
	if faceDown {
		// Underside service plate
		m.trim.addBox(pos, mextsVec3{0.052, 0.004, 0.024})
		// Push-to-test button (left)
		btnPos := pos.add(mextsVec3{-0.013, -0.002, 0})
		m.metal.addCylinder(btnPos, btnPos.add(mextsVec3{0, -0.004, 0}), 0.0065, 0.0060, 12, true, true)
		m.rubber.addCylinder(btnPos.add(mextsVec3{0, -0.003, 0}), btnPos.add(mextsVec3{0, -0.0085, 0}), 0.0046, 0.0042, 12, true, true)
		// Red charge indicator LED (right)
		ledPos := pos.add(mextsVec3{0.013, -0.002, 0})
		m.metal.addCylinder(ledPos, ledPos.add(mextsVec3{0, -0.0035, 0}), 0.0048, 0.0042, 12, true, true)
		m.led.addSphere(ledPos.add(mextsVec3{0, -0.0045, 0}), 0.0034, 8, 12)
		return
	}
	// Front-facing diagnostic plate (used on sci-fi bulkhead lower bezel)
	m.trim.addBox(pos, mextsVec3{0.050, 0.020, 0.005})
	btnPos := pos.add(mextsVec3{-0.012, 0, 0.0025})
	m.metal.addCylinder(btnPos, btnPos.add(mextsVec3{0, 0, 0.0045}), 0.0062, 0.0058, 12, true, true)
	m.rubber.addCylinder(btnPos.add(mextsVec3{0, 0, 0.0035}), btnPos.add(mextsVec3{0, 0, 0.008}), 0.0044, 0.0040, 12, true, true)
	ledPos := pos.add(mextsVec3{0.013, 0, 0.0025})
	m.metal.addCylinder(ledPos, ledPos.add(mextsVec3{0, 0, 0.0035}), 0.0046, 0.0040, 12, true, true)
	m.led.addSphere(ledPos.add(mextsVec3{0, 0, 0.0045}), 0.0034, 8, 12)
}

// mextsAddSpotlights adds twin articulated side emergency floodlight heads.
func mextsAddSpotlights(m *mextsMats, style string, halfW, attachY, attachZ float64, rng *mextsRNG) {
	for _, side := range []float64{-1.0, 1.0} {
		// Deterministic subtle aim variation per lamp head
		yaw := side*(0.30+rng.rangeF(-0.07, 0.09)) + rng.rangeF(-0.04, 0.04)
		pitch := 0.24 + rng.rangeF(-0.06, 0.08)

		base := mextsVec3{side * halfW, attachY, attachZ}
		outDir := mextsVec3{side, 0, 0}

		// Rubber mounting gasket & metal collar
		m.rubber.addCylinder(base, base.add(outDir.scale(0.005)), 0.016, 0.015, 14, true, true)
		stemEnd := base.add(outDir.scale(0.026))
		m.metal.addCylinder(base.add(outDir.scale(0.004)), stemEnd, 0.0075, 0.0065, 12, true, true)

		// Ball-joint gimbal knuckle + thumbscrew
		m.metal.addSphere(stemEnd, 0.010, 8, 12)
		m.metal.addCylinder(
			stemEnd.add(mextsVec3{0, 0.008, 0}),
			stemEnd.add(mextsVec3{0, 0.018, 0}),
			0.0032, 0.0032, 8, true, true,
		)
		m.trim.addCylinder(
			stemEnd.add(mextsVec3{0, 0.016, 0}),
			stemEnd.add(mextsVec3{0, 0.021, 0}),
			0.006, 0.006, 10, true, true,
		)

		// Aimed lamp axis (+Z rotated by yaw/pitch)
		aimDir := mextsRotateEuler(mextsVec3{0, 0, 1}, yaw, pitch, 0).norm()
		headCenter := stemEnd.add(outDir.scale(0.020)).add(mextsVec3{0, 0.006, 0})

		// Articulated yoke arm from ball joint to lamp body
		m.metal.addCylinder(stemEnd, headCenter, 0.0052, 0.0052, 10, true, true)

		switch style {
		case mextsStyleRunningMan:
			// Sleek cylindrical architectural LED mini-spotlight
			pBack := headCenter.sub(aimDir.scale(0.022))
			pFront := headCenter.add(aimDir.scale(0.032))
			m.housing.addCylinder(pBack, pFront, 0.018, 0.024, 16, true, false)
			m.trim.addCylinder(pFront.sub(aimDir.scale(0.006)), pFront.add(aimDir.scale(0.003)), 0.025, 0.026, 16, false, true)
			m.lampLens.addCylinder(pFront.sub(aimDir.scale(0.003)), pFront.add(aimDir.scale(0.002)), 0.020, 0.020, 16, false, true)
		case mextsStyleSciFi:
			// Armored faceted floodlight pod with top brow hood
			m.housing.addOrientedBox(headCenter, mextsVec3{0.054, 0.044, 0.056}, yaw, pitch, 0)
			// Brow visor
			browOff := mextsRotateEuler(mextsVec3{0, 0.023, 0.024}, yaw, pitch, 0)
			m.trim.addOrientedBox(headCenter.add(browOff), mextsVec3{0.058, 0.006, 0.026}, yaw, pitch, 0)
			// Bezel + glowing emitter lens
			lensOff := mextsRotateEuler(mextsVec3{0, 0, 0.029}, yaw, pitch, 0)
			m.metal.addOrientedBox(headCenter.add(lensOff), mextsVec3{0.048, 0.036, 0.005}, yaw, pitch, 0)
			m.lampLens.addOrientedBox(headCenter.add(mextsRotateEuler(mextsVec3{0, 0, 0.031}, yaw, pitch, 0)), mextsVec3{0.040, 0.028, 0.004}, yaw, pitch, 0)
		default:
			// Classic American bug-eye parabolic emergency floodlight head
			pBack := headCenter.sub(aimDir.scale(0.024))
			pMid := headCenter.add(aimDir.scale(0.010))
			pFront := headCenter.add(aimDir.scale(0.034))
			m.housing.addCylinder(pBack, pMid, 0.016, 0.030, 18, true, false)
			m.housing.addCylinder(pMid, pFront, 0.030, 0.034, 18, false, false)
			m.trim.addTorus(pFront, aimDir, 0.032, 0.0042, 18, 8)
			m.lampLens.addCylinder(pFront.sub(aimDir.scale(0.005)), pFront.add(aimDir.scale(0.003)), 0.029, 0.028, 18, false, true)
		}
	}
}

// mextsAddMount adds ceiling canopy, wall bracket, or suspension chains.
func mextsAddMount(m *mextsMats, mount string, topY, backZ, spanW float64, rng *mextsRNG) {
	switch mount {
	case mextsMountCeiling:
		// Threaded central stem + locknut
		m.metal.addCylinder(mextsVec3{0, topY - 0.002, 0}, mextsVec3{0, topY + 0.022, 0}, 0.010, 0.010, 14, true, true)
		m.metal.addCylinder(mextsVec3{0, topY + 0.002, 0}, mextsVec3{0, topY + 0.009, 0}, 0.015, 0.015, 6, true, true)
		// Stepped rectangular ceiling canopy
		m.housing.addBox(mextsVec3{0, topY + 0.028, 0}, mextsVec3{0.135, 0.018, 0.072})
		m.trim.addBox(mextsVec3{0, topY + 0.039, 0}, mextsVec3{0.148, 0.007, 0.082})
		m.rubber.addBox(mextsVec3{0, topY + 0.044, 0}, mextsVec3{0.150, 0.003, 0.084})
		// Four corner ceiling anchor screws
		for _, sx := range []float64{-0.056, 0.056} {
			for _, sz := range []float64{-0.026, 0.026} {
				m.metal.addCylinder(
					mextsVec3{sx, topY + 0.020, sz},
					mextsVec3{sx, topY + 0.036, sz},
					0.0038, 0.0038, 8, true, true,
				)
			}
		}

	case mextsMountWall:
		// Rear flush-mount standoff bracket extending toward -Z
		plateZ := backZ - 0.028
		m.housing.addBox(mextsVec3{0, topY - 0.065, plateZ}, mextsVec3{spanW * 0.72, 0.095, 0.012})
		m.rubber.addBox(mextsVec3{0, topY - 0.065, plateZ - 0.007}, mextsVec3{spanW * 0.74, 0.098, 0.003})
		// Twin standoff gusset arms from wall plate to housing back
		for _, sx := range []float64{-spanW * 0.24, spanW * 0.24} {
			m.trim.addBox(mextsVec3{sx, topY - 0.065, backZ - 0.014}, mextsVec3{0.018, 0.068, 0.028})
			for _, sy := range []float64{-0.032, 0.032} {
				m.metal.addCylinder(
					mextsVec3{sx * 1.18, topY - 0.065 + sy, plateZ + 0.006},
					mextsVec3{sx * 1.18, topY - 0.065 + sy, plateZ + 0.011},
					0.0045, 0.0045, 6, true, true,
				)
			}
		}
		// Central cable conduit gland
		m.metal.addCylinder(
			mextsVec3{0, topY - 0.065, plateZ},
			mextsVec3{0, topY - 0.065, backZ + 0.002},
			0.011, 0.011, 12, true, true,
		)

	case mextsMountChain:
		chainSpan := spanW * 0.36
		chainH := 0.145
		linkCount := 7
		linkStep := chainH / float64(linkCount)

		for _, side := range []float64{-1.0, 1.0} {
			cx := side * chainSpan
			// Bottom eyelet lug on sign top
			m.metal.addCylinder(mextsVec3{cx, topY - 0.002, 0}, mextsVec3{cx, topY + 0.008, 0}, 0.008, 0.006, 10, true, true)
			m.metal.addTorus(mextsVec3{cx, topY + 0.013, 0}, mextsVec3{0, 0, 1}, 0.0075, 0.0024, 12, 6)

			// Alternating chain links
			for i := 0; i < linkCount; i++ {
				ly := topY + 0.021 + float64(i)*linkStep
				axis := mextsVec3{0, 0, 1}
				if i%2 == 1 {
					axis = mextsVec3{1, 0, 0}
				}
				twist := rng.rangeF(-0.12, 0.12)
				axis = mextsRotateEuler(axis, twist, 0, 0).norm()
				m.metal.addTorus(mextsVec3{cx, ly, 0}, axis, 0.0095, 0.0024, 12, 6)
			}

			// Ceiling anchor escutcheon plate + eyebolt
			ceilY := topY + chainH + 0.024
			m.metal.addTorus(mextsVec3{cx, ceilY - 0.006, 0}, mextsVec3{0, 0, 1}, 0.0075, 0.0024, 12, 6)
			m.housing.addCylinder(mextsVec3{cx, ceilY, 0}, mextsVec3{cx, ceilY + 0.008, 0}, 0.024, 0.026, 14, true, true)
			m.rubber.addCylinder(mextsVec3{cx, ceilY + 0.008, 0}, mextsVec3{cx, ceilY + 0.011, 0}, 0.027, 0.027, 14, true, true)
		}

		// Central ceiling power drop cord + strain relief grommet
		m.rubber.addCylinder(mextsVec3{0, topY, 0}, mextsVec3{0, topY + 0.014, 0}, 0.008, 0.0055, 10, true, true)
		m.rubber.addCylinder(mextsVec3{0, topY + 0.012, 0}, mextsVec3{0, topY + chainH + 0.024, 0}, 0.0038, 0.0038, 10, true, true)
		m.housing.addCylinder(mextsVec3{0, topY + chainH + 0.022, 0}, mextsVec3{0, topY + chainH + 0.032, 0}, 0.032, 0.034, 14, true, true)
	}
}

// ---------------------------------------------------------------------------
// Style Builders
// ---------------------------------------------------------------------------

// mextsBuildAmerican builds the classic North American boxed red EXIT sign.
func mextsBuildAmerican(m *mextsMats, opts mextsOptions, rng *mextsRNG) {
	boxW := 0.34
	boxH := 0.21
	boxD := 0.068
	cy := 0.105

	// Main enclosure shell
	m.housing.addBox(mextsVec3{0, cy, 0}, mextsVec3{boxW, boxH, boxD})

	// Chamfered top/bottom cornice lips
	m.trim.addBox(mextsVec3{0, cy + boxH*0.5 + 0.004, 0}, mextsVec3{boxW - 0.012, 0.008, boxD - 0.008})
	m.trim.addBox(mextsVec3{0, cy - boxH*0.5 - 0.003, 0}, mextsVec3{boxW - 0.016, 0.006, boxD - 0.010})

	// Perimeter front & back bezel frames
	sides := []float64{1.0}
	if opts.Mount != mextsMountWall {
		sides = append(sides, -1.0)
	}
	frameT := 0.016
	for _, zDir := range sides {
		zOut := zDir * (boxD*0.5 + 0.004)
		// Top & bottom frame rails
		m.trim.addBox(mextsVec3{0, cy + boxH*0.5 - frameT*0.5, zOut}, mextsVec3{boxW + 0.004, frameT, 0.010})
		m.trim.addBox(mextsVec3{0, cy - boxH*0.5 + frameT*0.5, zOut}, mextsVec3{boxW + 0.004, frameT, 0.010})
		// Left & right frame rails
		m.trim.addBox(mextsVec3{-boxW*0.5 + frameT*0.5, cy, zOut}, mextsVec3{frameT, boxH - frameT*2.0, 0.010})
		m.trim.addBox(mextsVec3{boxW*0.5 - frameT*0.5, cy, zOut}, mextsVec3{frameT, boxH - frameT*2.0, 0.010})

		// Recessed stencil face plate + thin protective acrylic diffuser
		m.face.addBox(mextsVec3{0, cy, zDir * (boxD*0.5 + 0.001)}, mextsVec3{boxW - frameT*2.0, boxH - frameT*2.0, 0.003})
		m.acrylic.addBox(mextsVec3{0, cy, zDir * (boxD*0.5 + 0.0035)}, mextsVec3{boxW - frameT*2.1, boxH - frameT*2.1, 0.002})

		// Extruded glowing "EXIT" block letters + directional chevron arrows
		zGlyph := zDir * (boxD*0.5 + 0.0045)
		mextsAddExitText(m.glow, 0, cy, zGlyph, zDir, 0.195, 0.115, 0.017, 0.0065)
		mextsAddArrows(m.glow, opts.Arrow, 0.128, cy, zGlyph, zDir, 0.042, 0.010, 0.0065)

		// Four corner bezel snap-fasteners
		for _, sx := range []float64{-boxW*0.5 + 0.008, boxW*0.5 - 0.008} {
			for _, sy := range []float64{cy - boxH*0.5 + 0.008, cy + boxH*0.5 - 0.008} {
				m.metal.addCylinder(
					mextsVec3{sx, sy, zDir * (boxD*0.5 + 0.007)},
					mextsVec3{sx, sy, zDir * (boxD*0.5 + 0.011)},
					0.0032, 0.0032, 8, true, true,
				)
			}
		}
	}

	// Bottom cooling louver slots
	for i := -3; i <= 3; i++ {
		lx := float64(i) * 0.022
		if math.Abs(lx) < 0.032 {
			continue
		}
		m.trim.addBox(mextsVec3{lx, cy - boxH*0.5 - 0.005, 0}, mextsVec3{0.012, 0.004, 0.028})
	}

	// Test push-button & red charge LED on underside
	mextsAddTestPanel(m, mextsVec3{0, cy - boxH*0.5 - 0.006, 0}, true)

	// Optional twin articulated side emergency spotlights
	if opts.Lamps {
		mextsAddSpotlights(m, opts.Style, boxW*0.5, cy+0.020, 0.004, rng)
	}

	// Mounting hardware
	mextsAddMount(m, opts.Mount, cy+boxH*0.5+0.008, -boxD*0.5, boxW, rng)
}

// mextsBuildRunningMan builds the European / Japanese ISO 7010 green acrylic edge-lit sign.
func mextsBuildRunningMan(m *mextsMats, opts mextsOptions, rng *mextsRNG) {
	barW := 0.34
	barH := 0.056
	barD := 0.052
	barY := 0.215

	// Sleek extruded aluminum upper ballast housing
	m.housing.addBox(mextsVec3{0, barY, 0}, mextsVec3{barW, barH, barD})
	// Rounded/chamfered upper ridge & end-cap plates
	m.trim.addBox(mextsVec3{0, barY + barH*0.5 + 0.004, 0}, mextsVec3{barW - 0.008, 0.008, barD * 0.80})
	for _, side := range []float64{-1.0, 1.0} {
		m.trim.addBox(mextsVec3{side * (barW*0.5 + 0.004), barY, 0}, mextsVec3{0.008, barH * 0.96, barD * 0.96})
		// End-cap hex screws
		for _, sy := range []float64{-0.014, 0.014} {
			m.metal.addCylinder(
				mextsVec3{side * (barW*0.5 + 0.007), barY + sy, 0},
				mextsVec3{side * (barW*0.5 + 0.011), barY + sy, 0},
				0.0032, 0.0032, 6, true, true,
			)
		}
	}

	// Bottom slotted acrylic clamp channel
	clampY := barY - barH*0.5 - 0.008
	m.metal.addBox(mextsVec3{0, clampY, 0}, mextsVec3{barW - 0.020, 0.016, 0.024})
	for _, cx := range []float64{-0.11, 0.0, 0.11} {
		m.metal.addCylinder(
			mextsVec3{cx, clampY, -0.014},
			mextsVec3{cx, clampY, 0.014},
			0.0035, 0.0035, 8, true, true,
		)
	}

	// Suspended vertical clear acrylic edge-lit blade panel
	panelW := 0.31
	panelH := 0.165
	panelD := 0.014
	panelY := clampY - 0.006 - panelH*0.5
	m.acrylic.addBox(mextsVec3{0, panelY, 0}, mextsVec3{panelW, panelH, panelD})

	// Thin inner green-tinted backing film & glowing bottom edge-lit strip
	m.face.addBox(mextsVec3{0, panelY, 0}, mextsVec3{panelW - 0.012, panelH - 0.014, 0.004})
	m.glow.addBox(mextsVec3{0, panelY - panelH*0.5 - 0.002, 0}, mextsVec3{panelW - 0.004, 0.005, panelD * 0.92})

	// ISO 7010 Running-Man pictogram + directional chevron on front (and back unless wall-mounted)
	sides := []float64{1.0}
	if opts.Mount != mextsMountWall {
		sides = append(sides, -1.0)
	}
	for _, zDir := range sides {
		zGlyph := zDir * (panelD*0.5 + 0.0008)
		picOffsetX := 0.0
		if opts.Arrow == mextsArrowRight {
			picOffsetX = -0.032
		} else if opts.Arrow == mextsArrowLeft {
			picOffsetX = 0.032
		}
		mextsAddRunningMan(m.glow, picOffsetX, panelY, zGlyph, zDir, 0.155, 0.115, 0.0045)
		mextsAddArrows(m.glow, opts.Arrow, 0.115, panelY, zGlyph, zDir, 0.044, 0.010, 0.0045)
	}

	// Test push-button & red charge LED tucked under right end of ballast bar
	mextsAddTestPanel(m, mextsVec3{0.115, barY - barH*0.5 - 0.003, 0}, true)

	// Optional twin sleek LED spotlights mounted on upper ballast bar ends
	if opts.Lamps {
		mextsAddSpotlights(m, opts.Style, barW*0.5+0.008, barY, 0.002, rng)
	}

	// Mounting hardware
	mextsAddMount(m, opts.Mount, barY+barH*0.5+0.008, -barD*0.5, barW, rng)
}

// mextsBuildSciFi builds the armored Sci-Fi Bulkhead Hazard Evacuation Lightbox.
func mextsBuildSciFi(m *mextsMats, opts mextsOptions, rng *mextsRNG) {
	boxW := 0.38
	boxH := 0.22
	boxD := 0.088
	cy := 0.115

	// Heavy armored bulkhead core housing
	m.housing.addBox(mextsVec3{0, cy, 0}, mextsVec3{boxW, boxH, boxD})

	// Beveled top and bottom armor cowls
	m.housing.addOrientedBox(mextsVec3{0, cy + boxH*0.5 + 0.008, 0}, mextsVec3{boxW - 0.036, 0.018, boxD * 0.82}, 0, 0, 0)
	m.housing.addOrientedBox(mextsVec3{0, cy - boxH*0.5 - 0.007, 0}, mextsVec3{boxW - 0.036, 0.015, boxD * 0.82}, 0, 0, 0)

	// Armored angled side cheek plates with hazard accent ribs
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * (boxW*0.5 + 0.008)
		m.trim.addBox(mextsVec3{cx, cy, 0}, mextsVec3{0.016, boxH * 0.84, boxD * 0.90})
		for _, sy := range []float64{-0.055, 0.0, 0.055} {
			m.metal.addBox(mextsVec3{cx + side*0.007, cy + sy, 0}, mextsVec3{0.006, 0.016, boxD * 0.72})
		}
	}

	// Protective tubular steel crash-guard roll bars across top & bottom front edges
	sides := []float64{1.0}
	if opts.Mount != mextsMountWall {
		sides = append(sides, -1.0)
	}
	for _, zDir := range sides {
		zFront := zDir * (boxD * 0.5)
		// Heavy bolted viewport bezel
		m.trim.addBox(mextsVec3{0, cy + boxH*0.5 - 0.016, zFront + zDir*0.007}, mextsVec3{boxW - 0.012, 0.022, 0.014})
		m.trim.addBox(mextsVec3{0, cy - boxH*0.5 + 0.016, zFront + zDir*0.007}, mextsVec3{boxW - 0.012, 0.022, 0.014})
		m.trim.addBox(mextsVec3{-boxW*0.5 + 0.016, cy, zFront + zDir*0.007}, mextsVec3{0.022, boxH - 0.032, 0.014})
		m.trim.addBox(mextsVec3{boxW*0.5 - 0.016, cy, zFront + zDir*0.007}, mextsVec3{0.022, boxH - 0.032, 0.014})

		// Recessed dark emitter bay + thick blast-shield polycarbonate lens
		m.face.addBox(mextsVec3{0, cy, zFront + zDir*0.001}, mextsVec3{boxW - 0.044, boxH - 0.044, 0.003})
		m.acrylic.addBox(mextsVec3{0, cy, zFront + zDir*0.006}, mextsVec3{boxW - 0.048, boxH - 0.048, 0.004})

		// Glowing upper & lower bulkhead hazard accent strips
		m.glow.addBox(mextsVec3{0, cy + boxH*0.5 - 0.031, zFront + zDir*0.009}, mextsVec3{boxW - 0.068, 0.008, 0.004})
		m.glow.addBox(mextsVec3{0, cy - boxH*0.5 + 0.031, zFront + zDir*0.009}, mextsVec3{boxW - 0.068, 0.008, 0.004})

		// Bold backlit EXIT text + directional chevrons
		zGlyph := zFront + zDir*0.0085
		mextsAddExitText(m.glow, 0, cy, zGlyph, zDir, 0.185, 0.095, 0.016, 0.0055)
		mextsAddArrows(m.glow, opts.Arrow, 0.132, cy, zGlyph, zDir, 0.044, 0.010, 0.0055)

		// Protective tubular crash-guard bars
		for _, sy := range []float64{cy + boxH*0.5 - 0.012, cy - boxH*0.5 + 0.012} {
			barZ := zFront + zDir*0.022
			m.metal.addCylinder(mextsVec3{-boxW * 0.42, sy, barZ}, mextsVec3{boxW * 0.42, sy, barZ}, 0.0045, 0.0045, 10, true, true)
			for _, sx := range []float64{-boxW * 0.42, boxW * 0.42} {
				m.metal.addCylinder(mextsVec3{sx, sy, zFront + zDir*0.008}, mextsVec3{sx, sy, barZ}, 0.0045, 0.0045, 10, true, true)
			}
		}

		// Heavy hex perimeter bolts
		for _, sx := range []float64{-boxW*0.5 + 0.014, 0, boxW*0.5 - 0.014} {
			for _, sy := range []float64{cy - boxH*0.5 + 0.014, cy + boxH*0.5 - 0.014} {
				m.metal.addCylinder(
					mextsVec3{sx, sy, zFront + zDir*0.012},
					mextsVec3{sx, sy, zFront + zDir*0.018},
					0.0042, 0.0042, 6, true, true,
				)
			}
		}
	}

	// Front-mounted armored diagnostic test button & red charge LED on lower bezel
	mextsAddTestPanel(m, mextsVec3{0, cy - boxH*0.5 + 0.014, boxD*0.5 + 0.012}, false)

	// Optional twin armored floodlight pods
	if opts.Lamps {
		mextsAddSpotlights(m, opts.Style, boxW*0.5+0.016, cy+0.018, 0.004, rng)
	}

	// Mounting hardware
	mextsAddMount(m, opts.Mount, cy+boxH*0.5+0.017, -boxD*0.5, boxW, rng)
}

// ---------------------------------------------------------------------------
// Normalization, Materials & Scene Assembly
// ---------------------------------------------------------------------------

func mextsNormalizeAndScale(m *mextsMats, targetW, targetD, targetH float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, sub := range m.all() {
		for _, p := range sub.positions {
			hasVerts = true
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	if !hasVerts {
		return
	}

	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}

	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sub := range m.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nx := float64(n.X) * invX
			ny := float64(n.Y) * invY
			nz := float64(n.Z) * invZ
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l < 1e-12 {
				nx, ny, nz = 0, 1, 0
			} else {
				nx /= l
				ny /= l
				nz /= l
			}
			sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

func mextsHousingPalette(material, style string) (housingColor, trimColor math3d.Vec4, housingMet, housingRough float32) {
	switch material {
	case mextsMatAluminum:
		return math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1.0},
			math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.29, W: 1.0},
			0.82, 0.30
	case mextsMatBlack:
		return math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
			math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1.0},
			0.45, 0.42
	case mextsMatIndustrial:
		trim := math3d.Vec4{X: 0.86, Y: 0.62, Z: 0.08, W: 1.0} // hazard yellow-amber trim
		if style != mextsStyleSciFi {
			trim = math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.27, W: 1.0}
		}
		return math3d.Vec4{X: 0.26, Y: 0.29, Z: 0.32, W: 1.0},
			trim,
			0.68, 0.46
	default: // white thermoplastic
		return math3d.Vec4{X: 0.90, Y: 0.90, Z: 0.88, W: 1.0},
			math3d.Vec4{X: 0.80, Y: 0.81, Z: 0.80, W: 1.0},
			0.06, 0.36
	}
}

func mextsBuildScene(opts mextsOptions) (*scenemodel.Built, mextsReport, error) {
	resolvedMat := mextsResolveMaterial(opts.Style, opts.Material)
	opts.Material = resolvedMat

	mats := mextsNewMats()
	rng := mextsNewRNG(opts.Seed)

	switch opts.Style {
	case mextsStyleAmerican:
		mextsBuildAmerican(mats, opts, rng)
	case mextsStyleRunningMan:
		mextsBuildRunningMan(mats, opts, rng)
	case mextsStyleSciFi:
		mextsBuildSciFi(mats, opts, rng)
	default:
		return nil, mextsReport{}, fmt.Errorf("gen mesh exitsign: unsupported style %q", opts.Style)
	}

	mextsNormalizeAndScale(mats, opts.Width, opts.Depth, opts.Height)

	housingColor, trimColor, housingMet, housingRough := mextsHousingPalette(opts.Material, opts.Style)

	// Faceplate backing color per style
	faceColor := math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.15, W: 1.0}
	if opts.Style == mextsStyleAmerican && opts.Material == mextsMatWhite {
		faceColor = math3d.Vec4{X: 0.86, Y: 0.86, Z: 0.84, W: 1.0}
	} else if opts.Style == mextsStyleRunningMan {
		faceColor = math3d.Vec4{X: 0.06, Y: 0.36, Z: 0.20, W: 1.0}
	}

	// Sign glow material (backlit letters/pictogram/chevrons)
	glowMat := scenemodel.Material{
		Name:      "exitsign_glow",
		Metallic:  0.04,
		Roughness: 0.22,
	}
	acrylicMat := scenemodel.Material{
		Name:      "exitsign_acrylic",
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.82, Z: 0.86, W: 1.0},
		Metallic:  0.08,
		Roughness: 0.10,
	}
	lampLensMat := scenemodel.Material{
		Name:      "exitsign_lamp_lens",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0},
		Metallic:  0.14,
		Roughness: 0.14,
	}
	ledMat := scenemodel.Material{
		Name:      "exitsign_charge_led",
		BaseColor: math3d.Vec4{X: 0.42, Y: 0.06, Z: 0.06, W: 1.0},
		Metallic:  0.05,
		Roughness: 0.18,
	}

	switch opts.Style {
	case mextsStyleRunningMan:
		glowMat.BaseColor = math3d.Vec4{X: 0.12, Y: 0.56, Z: 0.30, W: 1.0}
		acrylicMat.BaseColor = math3d.Vec4{X: 0.62, Y: 0.88, Z: 0.74, W: 1.0}
		if opts.Lit {
			glowMat.BaseColor = math3d.Vec4{X: 0.34, Y: 0.98, Z: 0.56, W: 1.0}
			glowMat.Emissive = math3d.Vec3{X: 0.24, Y: 0.96, Z: 0.46}
			acrylicMat.Emissive = math3d.Vec3{X: 0.04, Y: 0.18, Z: 0.10}
		}
	case mextsStyleSciFi:
		glowMat.BaseColor = math3d.Vec4{X: 0.62, Y: 0.34, Z: 0.08, W: 1.0}
		acrylicMat.BaseColor = math3d.Vec4{X: 0.54, Y: 0.66, Z: 0.72, W: 1.0}
		if opts.Lit {
			glowMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.66, Z: 0.14, W: 1.0}
			glowMat.Emissive = math3d.Vec3{X: 0.98, Y: 0.54, Z: 0.08}
		}
	default: // american red
		glowMat.BaseColor = math3d.Vec4{X: 0.54, Y: 0.07, Z: 0.07, W: 1.0}
		if opts.Lit {
			glowMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.14, Z: 0.10, W: 1.0}
			glowMat.Emissive = math3d.Vec3{X: 0.96, Y: 0.10, Z: 0.06}
		}
	}

	if opts.Lit {
		lampLensMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.86, W: 1.0}
		lampLensMat.Emissive = math3d.Vec3{X: 0.96, Y: 0.92, Z: 0.76}
		ledMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.12, Z: 0.08, W: 1.0}
		ledMat.Emissive = math3d.Vec3{X: 0.95, Y: 0.08, Z: 0.05}
	}

	type mextsMatDef struct {
		sub *mextsSubmesh
		mat scenemodel.Material
	}
	matDefs := []mextsMatDef{
		{
			sub: mats.housing,
			mat: scenemodel.Material{
				Name:      "exitsign_housing",
				BaseColor: housingColor,
				Metallic:  housingMet,
				Roughness: housingRough,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "exitsign_trim",
				BaseColor: trimColor,
				Metallic:  0.26,
				Roughness: 0.40,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      "exitsign_metal",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0},
				Metallic:  0.88,
				Roughness: 0.24,
			},
		},
		{
			sub: mats.face,
			mat: scenemodel.Material{
				Name:      "exitsign_face",
				BaseColor: faceColor,
				Metallic:  0.06,
				Roughness: 0.44,
			},
		},
		{sub: mats.glow, mat: glowMat},
		{sub: mats.acrylic, mat: acrylicMat},
		{sub: mats.lampLens, mat: lampLensMat},
		{sub: mats.led, mat: ledMat},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "exitsign_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   md.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "exitsign_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mextsReport{}, fmt.Errorf("gen mesh exitsign: build scene graph: %w", err)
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
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mextsReport{
		Style:     opts.Style,
		Mount:     opts.Mount,
		Arrow:     opts.Arrow,
		Material:  opts.Material,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lit:       opts.Lit,
		Lamps:     opts.Lamps,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mextsCleanVec3(bMin),
		BoundsMax: mextsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mextsWriteGLB(outPath string, opts mextsOptions) (mextsReport, error) {
	built, rep, err := mextsBuildScene(opts)
	if err != nil {
		return mextsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mextsReport{}, fmt.Errorf("gen mesh exitsign: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mextsReport{}, fmt.Errorf("gen mesh exitsign: mkdir: %w", err)
	}
	if err := mextsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mextsReport{}, fmt.Errorf("gen mesh exitsign: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mextsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshexitsign-*.tmp")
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
