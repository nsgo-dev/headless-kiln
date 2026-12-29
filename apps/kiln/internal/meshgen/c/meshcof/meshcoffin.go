package meshcof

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
	mcffnDefaultStyle = "vampire"
	mcffnDefaultOpen  = 0.3
	mcffnDefaultSeed  = int64(1)
)

var MeshcoffinCommand = &clikit.Command{
	Name:    "meshcoffin",
	Summary: "Generate procedural gothic and crypt coffin GLBs (vampire, pine, cursed)",
	Define:  mcffnDefine,
}

type mcffnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Seed   int64
}

type mcffnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcffnResult struct {
	clikit.Result
	mcffnReport
}

func mcffnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcffnDefaultStyle, "coffin `style`: vampire, pine, or cursed")
	fs.Float64Var(&width, "width", 0, "overall target width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall target depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall target height in `metres` (0 uses style default)")
	fs.Float64Var(&openAmt, "open", mcffnDefaultOpen, "lid ajar/open `factor` in [0.0, 1.0] (0 closed, 1 wide open)")
	fs.Int64Var(&seed, "seed", mcffnDefaultSeed, "deterministic PRNG `seed` for plank and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh coffin takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh coffin needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mcffnValidStyle(styleNorm) {
			return clikit.Usagef("-style must be vampire, pine, or cursed, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < 0 || openAmt > 1 {
			return clikit.Usagef("-open must be finite and between 0 and 1, got %v", openAmt)
		}

		opts := mcffnOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Seed:   seed,
		}

		rep, err := mcffnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcffnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcoffin"},
			mcffnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcffnValidStyle(s string) bool {
	switch s {
	case "vampire", "pine", "cursed":
		return true
	default:
		return false
	}
}

// Deterministic xorshift64* PRNG.
type mcffnRNG struct {
	state uint64
}

func mcffnNewRNG(seed int64) *mcffnRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	s ^= s >> 12
	s ^= s << 25
	s ^= s >> 27
	return &mcffnRNG{state: s}
}

func (r *mcffnRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mcffnRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcffnRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mcffnVec2 struct {
	x, z float64
}

type mcffnVec3 struct {
	x, y, z float64
}

func mcffnAdd(a, b mcffnVec3) mcffnVec3         { return mcffnVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcffnSub(a, b mcffnVec3) mcffnVec3         { return mcffnVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcffnMul(a mcffnVec3, s float64) mcffnVec3 { return mcffnVec3{a.x * s, a.y * s, a.z * s} }
func mcffnDot(a, b mcffnVec3) float64           { return a.x*b.x + a.y*b.y + a.z*b.z }
func mcffnCross(a, b mcffnVec3) mcffnVec3 {
	return mcffnVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mcffnLen(a mcffnVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mcffnNorm(a mcffnVec3) mcffnVec3 {
	l := mcffnLen(a)
	if l < 1e-12 {
		return mcffnVec3{0, 1, 0}
	}
	return mcffnVec3{a.x / l, a.y / l, a.z / l}
}

func mcffnRotX(v mcffnVec3, rad float64) mcffnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcffnVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mcffnRotY(v mcffnVec3, rad float64) mcffnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcffnVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mcffnRotZ(v mcffnVec3, rad float64) mcffnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcffnVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func mcffnRotAxis(v, axis mcffnVec3, rad float64) mcffnVec3 {
	k := mcffnNorm(axis)
	c, s := math.Cos(rad), math.Sin(rad)
	term1 := mcffnMul(v, c)
	term2 := mcffnMul(mcffnCross(k, v), s)
	term3 := mcffnMul(k, mcffnDot(k, v)*(1-c))
	return mcffnAdd(mcffnAdd(term1, term2), term3)
}

func mcffnBasisFromAxis(axis mcffnVec3) (u, v, w mcffnVec3) {
	w = mcffnNorm(axis)
	ref := mcffnVec3{0, 1, 0}
	if math.Abs(mcffnDot(w, ref)) > 0.92 {
		ref = mcffnVec3{1, 0, 0}
	}
	u = mcffnNorm(mcffnCross(ref, w))
	v = mcffnCross(w, u)
	return u, v, w
}

type mcffnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcffnSubmesh) addVert(p, n mcffnVec3, u, v float64) uint32 {
	nn := mcffnNorm(n)
	id := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (s *mcffnSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcffnSubmesh) addQuadFlat(p0, p1, p2, p3 mcffnVec3, u0, v0, u1, v1 float64) {
	n := mcffnNorm(mcffnCross(mcffnSub(p1, p0), mcffnSub(p2, p0)))
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mcffnSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBoxCenter(
		mcffnVec3{cx, cy, cz},
		mcffnVec3{1, 0, 0},
		mcffnVec3{0, 1, 0},
		mcffnVec3{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

func (s *mcffnSubmesh) addOrientedBoxCenter(center, axX, axY, axZ mcffnVec3, hx, hy, hz float64) {
	p := func(dx, dy, dz float64) mcffnVec3 {
		return mcffnAdd(center, mcffnAdd(mcffnMul(axX, dx), mcffnAdd(mcffnMul(axY, dy), mcffnMul(axZ, dz))))
	}
	v000 := p(-hx, -hy, -hz)
	v100 := p(hx, -hy, -hz)
	v110 := p(hx, hy, -hz)
	v010 := p(-hx, hy, -hz)
	v001 := p(-hx, -hy, hz)
	v101 := p(hx, -hy, hz)
	v111 := p(hx, hy, hz)
	v011 := p(-hx, hy, hz)

	s.addQuadFlat(v001, v101, v111, v011, 0, 0, 1, 1) // +Z
	s.addQuadFlat(v100, v000, v010, v110, 0, 0, 1, 1) // -Z
	s.addQuadFlat(v101, v100, v110, v111, 0, 0, 1, 1) // +X
	s.addQuadFlat(v000, v001, v011, v010, 0, 0, 1, 1) // -X
	s.addQuadFlat(v011, v111, v110, v010, 0, 0, 1, 1) // +Y
	s.addQuadFlat(v000, v100, v101, v001, 0, 0, 1, 1) // -Y
}

func (s *mcffnSubmesh) addBeam(pA, pB mcffnVec3, width, height float64) {
	dir := mcffnSub(pB, pA)
	length := mcffnLen(dir)
	if length < 1e-6 {
		return
	}
	u, v, w := mcffnBasisFromAxis(dir)
	center := mcffnMul(mcffnAdd(pA, pB), 0.5)
	s.addOrientedBoxCenter(center, u, v, w, width*0.5, height*0.5, length*0.5)
}

func (s *mcffnSubmesh) addCylinder(pA, pB mcffnVec3, rA, rB float64, segs int, capA, capB bool) {
	dir := mcffnSub(pB, pA)
	length := mcffnLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, w := mcffnBasisFromAxis(dir)
	slope := (rA - rB) / length

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcffnAdd(mcffnMul(u, ca), mcffnMul(v, sa))
		nrm := mcffnNorm(mcffnAdd(radial, mcffnMul(w, slope)))
		posA := mcffnAdd(pA, mcffnMul(radial, rA))
		posB := mcffnAdd(pB, mcffnMul(radial, rB))
		ringA[i] = s.addVert(posA, nrm, t, 0)
		ringB[i] = s.addVert(posB, nrm, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ringA[i], ringA[i+1], ringB[i+1])
		s.addTri(ringA[i], ringB[i+1], ringB[i])
	}

	if capA && rA > 1e-6 {
		nA := mcffnMul(w, -1)
		cIdx := s.addVert(pA, nA, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcffnAdd(mcffnMul(u, ca), mcffnMul(v, sa))
			capVerts[i] = s.addVert(mcffnAdd(pA, mcffnMul(radial, rA)), nA, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[(i+1)%segs], capVerts[i])
		}
	}
	if capB && rB > 1e-6 {
		nB := w
		cIdx := s.addVert(pB, nB, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcffnAdd(mcffnMul(u, ca), mcffnMul(v, sa))
			capVerts[i] = s.addVert(mcffnAdd(pB, mcffnMul(radial, rB)), nB, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

func (s *mcffnSubmesh) addSphere(center mcffnVec3, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for k := 0; k <= segs; k++ {
			u := float64(k) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mcffnVec3{center.x + rx*nx, center.y + ry*ny, center.z + rz*nz}
			n := mcffnNorm(mcffnVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)})
			grid[r][k] = s.addVert(p, n, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for k := 0; k < segs; k++ {
			a := grid[r][k]
			b := grid[r+1][k]
			c := grid[r+1][k+1]
			d := grid[r][k+1]
			if r > 0 {
				s.addTri(a, d, b)
			}
			if r < rings-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

// addTorus adds a torus or oval ring centered at center with local basis (axU, axV, axN),
// where the ring lies in the (axU, axV) plane with major radii majU, majV and tube radius minorR.
func (s *mcffnSubmesh) addOvalTorus(center, axU, axV, axN mcffnVec3, majU, majV, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 {
		return
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		a := u * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)

		ringPt := mcffnAdd(center, mcffnAdd(mcffnMul(axU, majU*ca), mcffnMul(axV, majV*sa)))
		tang := mcffnNorm(mcffnAdd(mcffnMul(axU, -majU*sa), mcffnMul(axV, majV*ca)))
		radOut := mcffnNorm(mcffnCross(tang, axN))

		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			b := v * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			nrm := mcffnNorm(mcffnAdd(mcffnMul(radOut, cb), mcffnMul(axN, sb)))
			pos := mcffnAdd(ringPt, mcffnMul(nrm, minorR))
			grid[i][j] = s.addVert(pos, nrm, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// addTubePath sweeps a circular tube along a 3D polyline.
func (s *mcffnSubmesh) addTubePath(pts []mcffnVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || segs < 4 {
		return
	}
	rings := make([][]uint32, len(pts))
	var prevU mcffnVec3
	for i, p := range pts {
		var tang mcffnVec3
		switch {
		case i == 0:
			tang = mcffnSub(pts[1], pts[0])
		case i == len(pts)-1:
			tang = mcffnSub(pts[i], pts[i-1])
		default:
			tang = mcffnSub(pts[i+1], pts[i-1])
		}
		w := mcffnNorm(tang)
		var u, v mcffnVec3
		if i == 0 {
			u, v, _ = mcffnBasisFromAxis(w)
		} else {
			proj := mcffnSub(prevU, mcffnMul(w, mcffnDot(prevU, w)))
			if mcffnLen(proj) < 1e-4 {
				u, v, _ = mcffnBasisFromAxis(w)
			} else {
				u = mcffnNorm(proj)
				v = mcffnCross(w, u)
			}
		}
		prevU = u

		rings[i] = make([]uint32, segs+1)
		vCoord := float64(i) / float64(len(pts)-1)
		for k := 0; k <= segs; k++ {
			uCoord := float64(k) / float64(segs)
			ang := uCoord * 2 * math.Pi
			nrm := mcffnAdd(mcffnMul(u, math.Cos(ang)), mcffnMul(v, math.Sin(ang)))
			pos := mcffnAdd(p, mcffnMul(nrm, radius))
			rings[i][k] = s.addVert(pos, nrm, uCoord, vCoord)
		}
	}
	for i := 0; i < len(pts)-1; i++ {
		for k := 0; k < segs; k++ {
			s.addTri(rings[i][k], rings[i][k+1], rings[i+1][k+1])
			s.addTri(rings[i][k], rings[i+1][k+1], rings[i+1][k])
		}
	}
	if capEnds {
		s.addSphere(pts[0], radius, radius, radius, 4, segs)
		s.addSphere(pts[len(pts)-1], radius, radius, radius, 4, segs)
	}
}

// Transform all vertices/normals added starting at startIdx via a rigid transform function.
func (s *mcffnSubmesh) transformFrom(startIdx int, xformPos func(mcffnVec3) mcffnVec3, xformNorm func(mcffnVec3) mcffnVec3) {
	for i := startIdx; i < len(s.positions); i++ {
		p := s.positions[i]
		tp := xformPos(mcffnVec3{float64(p.X), float64(p.Y), float64(p.Z)})
		s.positions[i] = math3d.Vec3{X: float32(tp.x), Y: float32(tp.y), Z: float32(tp.z)}
		n := s.normals[i]
		tn := mcffnNorm(xformNorm(mcffnVec3{float64(n.X), float64(n.Y), float64(n.Z)}))
		s.normals[i] = math3d.Vec3{X: float32(tn.x), Y: float32(tn.y), Z: float32(tn.z)}
	}
}

// Hexagonal toe-pincher coffin 2D profile in XZ plane (CCW from +Y).
// Index order:
// 0: head-left, 1: shoulder-left, 2: foot-left, 3: foot-right, 4: shoulder-right, 5: head-right.
type mcffnHexSpec struct {
	halfLen   float64
	zShoulder float64
	wHead     float64
	wShoulder float64
	wFoot     float64
}

func (h mcffnHexSpec) ring(scaleX, scaleZ float64) [6]mcffnVec2 {
	return [6]mcffnVec2{
		{x: -h.wHead * scaleX, z: -h.halfLen * scaleZ},
		{x: -h.wShoulder * scaleX, z: h.zShoulder * scaleZ},
		{x: -h.wFoot * scaleX, z: h.halfLen * scaleZ},
		{x: h.wFoot * scaleX, z: h.halfLen * scaleZ},
		{x: h.wShoulder * scaleX, z: h.zShoulder * scaleZ},
		{x: h.wHead * scaleX, z: -h.halfLen * scaleZ},
	}
}

// insetRing shrinks the hexagonal profile inward by wall thickness inset (approximate perpendicular offset).
func (h mcffnHexSpec) insetRing(inset float64) [6]mcffnVec2 {
	r := h.ring(1, 1)
	var out [6]mcffnVec2
	for i := 0; i < 6; i++ {
		prev := r[(i+5)%6]
		curr := r[i]
		next := r[(i+1)%6]

		e1 := mcffnVec2{curr.x - prev.x, curr.z - prev.z}
		e2 := mcffnVec2{next.x - curr.x, next.z - curr.z}
		l1 := math.Hypot(e1.x, e1.z)
		l2 := math.Hypot(e2.x, e2.z)
		// Inward normal for CCW polygon (viewed from +Y): (dz, -dx) normalized.
		n1 := mcffnVec2{e1.z / l1, -e1.x / l1}
		n2 := mcffnVec2{e2.z / l2, -e2.x / l2}
		bis := mcffnVec2{n1.x + n2.x, n1.z + n2.z}
		bl := math.Hypot(bis.x, bis.z)
		if bl < 1e-6 {
			out[i] = curr
			continue
		}
		bis.x /= bl
		bis.z /= bl
		denom := bis.x*n1.x + bis.z*n1.z
		if denom < 0.35 {
			denom = 0.35
		}
		d := inset / denom
		out[i] = mcffnVec2{curr.x + bis.x*d, curr.z + bis.z*d}
	}
	return out
}

// halfWidthAtZ returns the half-width of the hex profile at a given z in [-halfLen, +halfLen].
func (h mcffnHexSpec) halfWidthAtZ(z float64) float64 {
	if z <= -h.halfLen {
		return h.wHead
	}
	if z >= h.halfLen {
		return h.wFoot
	}
	if z <= h.zShoulder {
		t := (z - (-h.halfLen)) / (h.zShoulder - (-h.halfLen))
		return h.wHead + t*(h.wShoulder-h.wHead)
	}
	t := (z - h.zShoulder) / (h.halfLen - h.zShoulder)
	return h.wShoulder + t*(h.wFoot-h.wShoulder)
}

func mcffnAddHexWallBand(s *mcffnSubmesh, bot, top [6]mcffnVec2, yBot, yTop float64, inward bool) {
	for i := 0; i < 6; i++ {
		j := (i + 1) % 6
		b0 := mcffnVec3{bot[i].x, yBot, bot[i].z}
		b1 := mcffnVec3{bot[j].x, yBot, bot[j].z}
		t1 := mcffnVec3{top[j].x, yTop, top[j].z}
		t0 := mcffnVec3{top[i].x, yTop, top[i].z}
		if inward {
			s.addQuadFlat(b1, b0, t0, t1, 0, 0, 1, 1)
		} else {
			s.addQuadFlat(b0, b1, t1, t0, 0, 0, 1, 1)
		}
	}
}

func mcffnAddHexCap(s *mcffnSubmesh, ring [6]mcffnVec2, y float64, faceUp bool) {
	n := mcffnVec3{0, 1, 0}
	if !faceUp {
		n = mcffnVec3{0, -1, 0}
	}
	var cx, cz float64
	for i := 0; i < 6; i++ {
		cx += ring[i].x
		cz += ring[i].z
	}
	cx /= 6
	cz /= 6
	cIdx := s.addVert(mcffnVec3{cx, y, cz}, n, 0.5, 0.5)
	vIdx := make([]uint32, 6)
	for i := 0; i < 6; i++ {
		vIdx[i] = s.addVert(mcffnVec3{ring[i].x, y, ring[i].z}, n, 0.5+ring[i].x, 0.5+ring[i].z)
	}
	for i := 0; i < 6; i++ {
		j := (i + 1) % 6
		if faceUp {
			s.addTri(cIdx, vIdx[i], vIdx[j])
		} else {
			s.addTri(cIdx, vIdx[j], vIdx[i])
		}
	}
}

func mcffnAddHexRim(s *mcffnSubmesh, outer, inner [6]mcffnVec2, y float64, faceUp bool) {
	for i := 0; i < 6; i++ {
		j := (i + 1) % 6
		o0 := mcffnVec3{outer[i].x, y, outer[i].z}
		o1 := mcffnVec3{outer[j].x, y, outer[j].z}
		in1 := mcffnVec3{inner[j].x, y, inner[j].z}
		in0 := mcffnVec3{inner[i].x, y, inner[i].z}
		if faceUp {
			s.addQuadFlat(o0, o1, in1, in0, 0, 0, 1, 1)
		} else {
			s.addQuadFlat(o1, o0, in0, in1, 0, 0, 1, 1)
		}
	}
}

type mcffnSubmeshes struct {
	woodPrimary   *mcffnSubmesh
	woodSecondary *mcffnSubmesh
	metalPrimary  *mcffnSubmesh
	metalAccent   *mcffnSubmesh
	liningPrimary *mcffnSubmesh
	liningTrim    *mcffnSubmesh
	emissiveRune  *mcffnSubmesh
}

func mcffnNewSubmeshes() *mcffnSubmeshes {
	return &mcffnSubmeshes{
		woodPrimary:   &mcffnSubmesh{},
		woodSecondary: &mcffnSubmesh{},
		metalPrimary:  &mcffnSubmesh{},
		metalAccent:   &mcffnSubmesh{},
		liningPrimary: &mcffnSubmesh{},
		liningTrim:    &mcffnSubmesh{},
		emissiveRune:  &mcffnSubmesh{},
	}
}

func (m *mcffnSubmeshes) all() []*mcffnSubmesh {
	return []*mcffnSubmesh{
		m.woodPrimary,
		m.woodSecondary,
		m.metalPrimary,
		m.metalAccent,
		m.liningPrimary,
		m.liningTrim,
		m.emissiveRune,
	}
}

func (m *mcffnSubmeshes) snapshotCounts() [7]int {
	all := m.all()
	var counts [7]int
	for i, s := range all {
		counts[i] = len(s.positions)
	}
	return counts
}

func (m *mcffnSubmeshes) transformSince(snap [7]int, xformPos func(mcffnVec3) mcffnVec3, xformNorm func(mcffnVec3) mcffnVec3) {
	all := m.all()
	for i, s := range all {
		s.transformFrom(snap[i], xformPos, xformNorm)
	}
}

// mcffnAddInteriorLining builds the tufted satin/velvet mattress, pleated inner wall lining, and head pillow.
func mcffnAddInteriorLining(ms *mcffnSubmeshes, hex mcffnHexSpec, wallThick, yFloor, yRim float64, tuftedButtons bool) {
	inner := hex.insetRing(wallThick)
	liningRing := hex.insetRing(wallThick + 0.006)
	padH := 0.036
	yPadTop := yFloor + padH

	// Interior floor mattress base.
	mcffnAddHexCap(ms.liningPrimary, liningRing, yPadTop, true)
	mcffnAddHexWallBand(ms.liningPrimary, liningRing, liningRing, yFloor, yPadTop, false)

	// Diamond-tufted quilt puffs across the interior bed.
	zStart := -hex.halfLen + 0.34
	zEnd := hex.halfLen - 0.14
	rows := 7
	for r := 0; r < rows; r++ {
		t := float64(r) / float64(rows-1)
		z := zStart + t*(zEnd-zStart)
		hw := hex.halfWidthAtZ(z) - wallThick - 0.045
		if hw < 0.07 {
			continue
		}
		cols := 3
		if hw < 0.15 {
			cols = 2
		}
		for c := 0; c < cols; c++ {
			var x float64
			if cols == 1 {
				x = 0
			} else {
				u := float64(c)/float64(cols-1)*2 - 1
				x = u * (hw - 0.035)
			}
			ms.liningPrimary.addSphere(mcffnVec3{x, yPadTop - 0.004, z}, 0.055, 0.017, 0.085, 5, 8)
			if tuftedButtons {
				ms.metalAccent.addSphere(mcffnVec3{x, yPadTop + 0.012, z}, 0.007, 0.005, 0.007, 4, 6)
			}
		}
	}

	// Pleated inner wall drapes around all 6 interior faces.
	yWallTop := yRim - 0.014
	for i := 0; i < 6; i++ {
		j := (i + 1) % 6
		p0 := inner[i]
		p1 := inner[j]
		dx, dz := p1.x-p0.x, p1.z-p0.z
		segLen := math.Hypot(dx, dz)
		if segLen < 1e-4 {
			continue
		}
		// Inward normal for CCW polygon.
		inN := mcffnVec3{dz / segLen, 0, -dx / segLen}
		pleats := int(math.Max(4, math.Round(segLen/0.055)))
		for k := 0; k < pleats; k++ {
			f := (float64(k) + 0.5) / float64(pleats)
			px := p0.x + dx*f + inN.x*0.008
			pz := p0.z + dz*f + inN.z*0.008
			pA := mcffnVec3{px, yPadTop, pz}
			pB := mcffnVec3{px, yWallTop, pz}
			ms.liningPrimary.addCylinder(pA, pB, 0.011, 0.009, 6, false, true)
		}
		// Trim cord along top inner edge.
		cA := mcffnVec3{p0.x + inN.x*0.008, yWallTop, p0.z + inN.z*0.008}
		cB := mcffnVec3{p1.x + inN.x*0.008, yWallTop, p1.z + inN.z*0.008}
		ms.liningTrim.addCylinder(cA, cB, 0.008, 0.008, 6, true, true)
	}

	// Plush contoured head pillow near -Z end.
	pillowZ := -hex.halfLen + 0.21
	pillowW := math.Min(hex.halfWidthAtZ(pillowZ)-wallThick-0.028, 0.19)
	if pillowW < 0.09 {
		pillowW = 0.09
	}
	pillowY := yPadTop + 0.038
	ms.liningPrimary.addSphere(mcffnVec3{0, pillowY, pillowZ}, pillowW, 0.048, 0.125, 8, 14)
	// Side bolsters for puffed pillow silhouette.
	ms.liningPrimary.addSphere(mcffnVec3{-pillowW * 0.55, pillowY - 0.004, pillowZ}, pillowW*0.42, 0.040, 0.105, 6, 10)
	ms.liningPrimary.addSphere(mcffnVec3{pillowW * 0.55, pillowY - 0.004, pillowZ}, pillowW*0.42, 0.040, 0.105, 6, 10)
	// Pillow trim piping & corner tassels.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.liningTrim.addSphere(
				mcffnVec3{sx * pillowW * 0.88, pillowY - 0.008, pillowZ + sz*0.098},
				0.016, 0.014, 0.016, 5, 8,
			)
		}
	}
}

// mcffnAddHexCoffinBody builds a beveled, flared, hollowed hexagonal coffin body.
func mcffnAddHexCoffinBody(
	ms *mcffnSubmeshes,
	hex mcffnHexSpec,
	yBase, bodyH, wallThick, flareBottom float64,
	addMolding bool,
) (yFloor, yRim float64) {
	yRim = yBase + bodyH
	yFloor = yBase + 0.048

	botOuter := hex.ring(flareBottom, 0.985)
	midOuter := hex.ring(1.0, 1.0)
	topInner := hex.insetRing(wallThick)
	botInner := hex.insetRing(wallThick + (1.0-flareBottom)*hex.wShoulder*0.5)

	// Base plinth molding tiers.
	if addMolding {
		plinthOuter := hex.ring(flareBottom+0.055, 1.022)
		plinthStep := hex.ring(flareBottom+0.032, 1.012)
		yP1 := yBase + 0.032
		yP2 := yBase + 0.062

		mcffnAddHexCap(ms.woodSecondary, plinthOuter, yBase, false)
		mcffnAddHexWallBand(ms.woodSecondary, plinthOuter, plinthOuter, yBase, yP1, false)
		mcffnAddHexWallBand(ms.woodSecondary, plinthOuter, plinthStep, yP1, yP2, false)
		mcffnAddHexWallBand(ms.woodSecondary, plinthStep, botOuter, yP2, yP2+0.016, false)

		// Main tapered outer wall.
		mcffnAddHexWallBand(ms.woodPrimary, botOuter, midOuter, yP2+0.016, yRim-0.038, false)

		// Upper rim lip molding.
		lipOuter := hex.ring(1.045, 1.018)
		mcffnAddHexWallBand(ms.woodSecondary, midOuter, lipOuter, yRim-0.038, yRim-0.018, false)
		mcffnAddHexWallBand(ms.woodSecondary, lipOuter, lipOuter, yRim-0.018, yRim, false)
		mcffnAddHexRim(ms.woodSecondary, lipOuter, topInner, yRim, true)
	} else {
		mcffnAddHexCap(ms.woodPrimary, botOuter, yBase, false)
		mcffnAddHexWallBand(ms.woodPrimary, botOuter, midOuter, yBase, yRim, false)
		mcffnAddHexRim(ms.woodPrimary, midOuter, topInner, yRim, true)
	}

	// Hollow interior walls and bottom floor.
	mcffnAddHexWallBand(ms.woodPrimary, botInner, topInner, yFloor, yRim, true)
	mcffnAddHexCap(ms.woodPrimary, botInner, yFloor, true)

	return yFloor, yRim
}

// mcffnAddHexCoffinLid builds a beveled stepped hexagonal lid in local space starting at y = yBase.
func mcffnAddHexCoffinLid(
	ms *mcffnSubmeshes,
	hex mcffnHexSpec,
	yBase, lidH float64,
	overhang, crownScale float64,
	stepped bool,
) (yTop float64, crownRing [6]mcffnVec2) {
	outer := hex.ring(overhang, 1.0+0.4*(overhang-1.0))
	innerLip := hex.insetRing(0.042)
	yTop = yBase + lidH

	// Underside rim and recessed inner panel.
	mcffnAddHexRim(ms.woodSecondary, outer, innerLip, yBase, false)
	mcffnAddHexWallBand(ms.woodPrimary, innerLip, innerLip, yBase, yBase+0.022, true)
	mcffnAddHexCap(ms.woodPrimary, innerLip, yBase+0.022, false)

	if stepped {
		yStep1 := yBase + lidH*0.26
		yStep2 := yBase + lidH*0.48
		yBevel := yBase + lidH*0.86
		midRing := hex.ring(overhang*0.97, 1.0+0.3*(overhang-1.0))
		bevelRing := hex.ring(crownScale+0.06, 0.94)
		crownRing = hex.ring(crownScale, 0.89)

		mcffnAddHexWallBand(ms.woodSecondary, outer, outer, yBase, yStep1, false)
		mcffnAddHexWallBand(ms.woodSecondary, outer, midRing, yStep1, yStep2, false)
		mcffnAddHexWallBand(ms.woodPrimary, midRing, bevelRing, yStep2, yBevel, false)
		mcffnAddHexWallBand(ms.woodSecondary, bevelRing, crownRing, yBevel, yTop, false)
		mcffnAddHexCap(ms.woodPrimary, crownRing, yTop, true)
	} else {
		yEdge := yBase + lidH*0.45
		crownRing = hex.ring(crownScale, 0.94)
		mcffnAddHexWallBand(ms.woodPrimary, outer, outer, yBase, yEdge, false)
		mcffnAddHexWallBand(ms.woodPrimary, outer, crownRing, yEdge, yTop, false)
		mcffnAddHexCap(ms.woodPrimary, crownRing, yTop, true)
	}

	return yTop, crownRing
}

// mcffnSideMountPoints returns 6 side handle anchor points + outward normals + edge tangents
// (3 on left side, 3 on right side) on the coffin body wall at height yMount.
type mcffnWallMount struct {
	pos  mcffnVec3
	outN mcffnVec3
	tang mcffnVec3
}

func mcffnSideMounts(hex mcffnHexSpec, yBase, bodyH, flareBottom, yFrac float64) []mcffnWallMount {
	scale := flareBottom + yFrac*(1.0-flareBottom)
	r := hex.ring(scale, 0.985+yFrac*0.015)
	y := yBase + bodyH*yFrac

	// Side edges in ring:
	// Left head-to-shoulder: edge 0->1 (1 handle near midpoint)
	// Left shoulder-to-foot: edge 1->2 (2 handles at 0.30 and 0.72)
	// Right foot-to-shoulder: edge 3->4 (2 handles at 0.28 and 0.70)
	// Right shoulder-to-head: edge 4->5 (1 handle near midpoint)
	type spec struct {
		edge int
		t    float64
	}
	specs := []spec{
		{0, 0.52},
		{1, 0.28},
		{1, 0.72},
		{3, 0.28},
		{3, 0.72},
		{4, 0.48},
	}

	mounts := make([]mcffnWallMount, 0, len(specs))
	for _, sp := range specs {
		p0 := r[sp.edge]
		p1 := r[(sp.edge+1)%6]
		dx, dz := p1.x-p0.x, p1.z-p0.z
		segLen := math.Hypot(dx, dz)
		if segLen < 1e-5 {
			continue
		}
		tang := mcffnVec3{dx / segLen, 0, dz / segLen}
		// Outward normal for CCW polygon (viewed from +Y): (-dz, dx).
		outN := mcffnVec3{-dz / segLen, 0, dx / segLen}
		pos := mcffnVec3{p0.x + dx*sp.t, y, p0.z + dz*sp.t}
		mounts = append(mounts, mcffnWallMount{pos: pos, outN: outN, tang: tang})
	}
	return mounts
}

// =============================================================================
// Style 1: VAMPIRE — Glossy Dark-Mahogany & Gilded-Brass Gothic Coffin
// =============================================================================

func mcffnBuildVampire(ms *mcffnSubmeshes, opts mcffnOptions, rng *mcffnRNG) {
	hex := mcffnHexSpec{
		halfLen:   1.05,
		zShoulder: -0.36,
		wHead:     0.21,
		wShoulder: 0.39,
		wFoot:     0.155,
	}

	footH := 0.088
	bodyH := 0.40
	wallThick := 0.048
	flareBottom := 0.87

	// 1. Clawed lion-paw feet (6 corners resting at y = 0).
	mcffnAddClawedFeet(ms, hex, footH, flareBottom)

	// 2. Stepped, molded mahogany coffin body.
	yFloor, yRim := mcffnAddHexCoffinBody(ms, hex, footH, bodyH, wallThick, flareBottom, true)

	// Decorative brass corner molding strips on all 6 vertical body ridges.
	botOuter := hex.ring(flareBottom, 0.985)
	midOuter := hex.ring(1.0, 1.0)
	for i := 0; i < 6; i++ {
		pA := mcffnVec3{botOuter[i].x * 1.008, footH + 0.075, botOuter[i].z * 1.006}
		pB := mcffnVec3{midOuter[i].x * 1.008, yRim - 0.036, midOuter[i].z * 1.006}
		ms.metalPrimary.addCylinder(pA, pB, 0.011, 0.012, 6, true, true)
	}

	// 3. Plush crimson-velvet tufted interior & pillow.
	mcffnAddInteriorLining(ms, hex, wallThick, yFloor, yRim, true)

	// 4. Ornate gilded-brass drop-bail carrying handles (6 total).
	for _, m := range mcffnSideMounts(hex, footH, bodyH, flareBottom, 0.56) {
		mcffnAddBrassBailHandle(ms, m)
	}

	// Brass barrel hinges along the right shoulder-to-foot edge (edge 3->4).
	hingeRing := hex.ring(1.045, 1.018)
	hp0 := hingeRing[3]
	hp1 := hingeRing[4]
	hingeDir := mcffnNorm(mcffnVec3{hp1.x - hp0.x, 0, hp1.z - hp0.z})
	for _, f := range []float64{0.20, 0.52, 0.84} {
		hx := hp0.x + (hp1.x-hp0.x)*f
		hz := hp0.z + (hp1.z-hp0.z)*f
		hPos := mcffnVec3{hx, yRim, hz}
		ms.metalPrimary.addCylinder(
			mcffnSub(hPos, mcffnMul(hingeDir, 0.035)),
			mcffnAdd(hPos, mcffnMul(hingeDir, 0.035)),
			0.012, 0.012, 8, true, true,
		)
	}

	// 5. Stepped vaulted mahogany lid with brass gothic filigree & crucifix crest.
	lidSnap := ms.snapshotCounts()
	lidH := 0.135
	yLidTop, crownRing := mcffnAddHexCoffinLid(ms, hex, yRim, lidH, 1.06, 0.72, true)

	// Brass inlay trim outlining the lid crown.
	for i := 0; i < 6; i++ {
		j := (i + 1) % 6
		pA := mcffnVec3{crownRing[i].x, yLidTop + 0.006, crownRing[i].z}
		pB := mcffnVec3{crownRing[j].x, yLidTop + 0.006, crownRing[j].z}
		ms.metalPrimary.addBeam(pA, pB, 0.016, 0.012)
		// Corner filigree studs.
		ms.metalAccent.addSphere(mcffnVec3{crownRing[i].x, yLidTop + 0.012, crownRing[i].z}, 0.014, 0.009, 0.014, 5, 8)
	}

	// Ornate gothic brass cross & filigree emblem on lid crown.
	mcffnAddGothicBrassCrest(ms, yLidTop, hex.zShoulder, rng)

	// Apply lid open transform: hinge open around right shoulder-to-foot edge.
	if opts.Open > 1e-4 {
		pivot := mcffnVec3{0.5 * (hp0.x + hp1.x), yRim, 0.5 * (hp0.z + hp1.z)}
		// Hinge axis points from shoulder (idx 4) toward foot (idx 3) so positive angle lifts the -X side up.
		axis := mcffnNorm(mcffnVec3{hp0.x - hp1.x, 0, hp0.z - hp1.z})
		ang := -opts.Open * (50.0 * math.Pi / 180.0)
		ms.transformSince(
			lidSnap,
			func(p mcffnVec3) mcffnVec3 {
				rel := mcffnSub(p, pivot)
				rot := mcffnRotAxis(rel, axis, ang)
				return mcffnAdd(pivot, rot)
			},
			func(n mcffnVec3) mcffnVec3 {
				return mcffnRotAxis(n, axis, ang)
			},
		)
	}
}

func mcffnAddClawedFeet(ms *mcffnSubmeshes, hex mcffnHexSpec, footH, flareBottom float64) {
	r := hex.ring(flareBottom+0.035, 1.005)
	for i := 0; i < 6; i++ {
		c := r[i]
		outDir := mcffnNorm(mcffnVec3{c.x, 0, c.z * 0.45})
		sideDir := mcffnNorm(mcffnCross(mcffnVec3{0, 1, 0}, outDir))

		// Upper scrolled bracket ankle.
		ms.metalPrimary.addCylinder(
			mcffnVec3{c.x, footH, c.z},
			mcffnVec3{c.x + outDir.x*0.025, footH * 0.42, c.z + outDir.z*0.025},
			0.032, 0.024, 8, true, true,
		)
		// Paw pad ball resting on floor.
		pawCenter := mcffnVec3{c.x + outDir.x*0.038, 0.026, c.z + outDir.z*0.038}
		ms.metalPrimary.addSphere(pawCenter, 0.032, 0.026, 0.032, 6, 10)

		// Three sculpted lion-paw toes/claws fanning outward.
		for _, spread := range []float64{-0.42, 0.0, 0.42} {
			toeDir := mcffnNorm(mcffnAdd(outDir, mcffnMul(sideDir, spread)))
			toeBase := mcffnAdd(pawCenter, mcffnMul(toeDir, 0.018))
			toeTip := mcffnVec3{pawCenter.x + toeDir.x*0.048, 0.008, pawCenter.z + toeDir.z*0.048}
			ms.metalAccent.addCylinder(toeBase, toeTip, 0.011, 0.005, 6, true, true)
		}
	}
}

func mcffnAddBrassBailHandle(ms *mcffnSubmeshes, m mcffnWallMount) {
	up := mcffnVec3{0, 1, 0}
	// Ornate backplate escutcheon.
	plateC := mcffnAdd(m.pos, mcffnMul(m.outN, 0.008))
	ms.metalPrimary.addOrientedBoxCenter(plateC, m.tang, up, m.outN, 0.072, 0.026, 0.008)
	// Twin mounting rosettes & posts.
	for _, s := range []float64{-0.052, 0.052} {
		postBase := mcffnAdd(plateC, mcffnMul(m.tang, s))
		postTip := mcffnAdd(postBase, mcffnMul(m.outN, 0.026))
		ms.metalAccent.addSphere(postBase, 0.016, 0.016, 0.016, 5, 8)
		ms.metalPrimary.addCylinder(postBase, postTip, 0.009, 0.008, 6, true, true)
	}
	// Curved bail drop-handle hanging from posts.
	pts := make([]mcffnVec3, 9)
	for i := 0; i < 9; i++ {
		t := float64(i)/8.0*2 - 1 // -1..1
		ang := t * math.Pi * 0.5
		along := math.Sin(ang) * 0.056
		drop := -math.Cos(ang) * 0.048
		out := 0.028 + math.Cos(ang)*0.012
		pts[i] = mcffnAdd(plateC, mcffnAdd(mcffnMul(m.tang, along), mcffnAdd(mcffnMul(up, drop), mcffnMul(m.outN, out))))
	}
	ms.metalAccent.addTubePath(pts, 0.0085, 6, true)
}

func mcffnAddGothicBrassCrest(ms *mcffnSubmeshes, yLidTop, zShoulder float64, rng *mcffnRNG) {
	y := yLidTop + 0.013
	// Vertical spine of gothic cross.
	ms.metalPrimary.addBox(0, y, 0.06, 0.042, 0.018, 1.08)
	ms.metalAccent.addBox(0, y+0.009, 0.06, 0.020, 0.010, 1.02)
	// Horizontal crossbar aligned near shoulder.
	ms.metalPrimary.addBox(0, y, zShoulder+0.12, 0.34, 0.018, 0.042)
	ms.metalAccent.addBox(0, y+0.009, zShoulder+0.12, 0.30, 0.010, 0.020)

	// Central medallion diamond + ruby-like/brass boss.
	cZ := zShoulder + 0.12
	ms.metalPrimary.addOrientedBoxCenter(
		mcffnVec3{0, y + 0.006, cZ},
		mcffnNorm(mcffnVec3{1, 0, 1}),
		mcffnVec3{0, 1, 0},
		mcffnNorm(mcffnVec3{-1, 0, 1}),
		0.056, 0.012, 0.056,
	)
	ms.metalAccent.addSphere(mcffnVec3{0, y + 0.016, cZ}, 0.024, 0.014, 0.024, 6, 10)

	// Trefoil finials at all 4 cross tips.
	tips := []mcffnVec3{
		{0, y + 0.004, -0.49},
		{0, y + 0.004, 0.61},
		{-0.18, y + 0.004, cZ},
		{0.18, y + 0.004, cZ},
	}
	for _, tp := range tips {
		rJitter := rng.rangeF(-0.001, 0.001)
		ms.metalAccent.addSphere(tp, 0.022+rJitter, 0.011, 0.022+rJitter, 5, 8)
	}
}

// =============================================================================
// Style 2: PINE — Rough-Hewn Nailed Weathered Frontier Pine Burial Coffin
// =============================================================================

func mcffnBuildPine(ms *mcffnSubmeshes, opts mcffnOptions, rng *mcffnRNG) {
	hex := mcffnHexSpec{
		halfLen:   1.01,
		zShoulder: -0.34,
		wHead:     0.20,
		wShoulder: 0.37,
		wFoot:     0.145,
	}

	// Two rough wooden resting skids underneath so the pine box sits slightly off damp ground.
	skidH := 0.032
	for _, z := range []float64{-0.52, 0.48} {
		w := hex.halfWidthAtZ(z) * 1.75
		ms.woodSecondary.addBox(0, skidH*0.5, z, w, skidH, 0.075)
	}

	bodyH := 0.38
	wallThick := 0.034
	flareBottom := 0.91

	// 1. Plain rough-hewn hexagonal pine box body.
	yFloor, yRim := mcffnAddHexCoffinBody(ms, hex, skidH, bodyH, wallThick, flareBottom, false)

	// Rough horizontal plank siding strips & square iron nail heads on all 6 outer walls.
	plankRows := 3
	for r := 0; r < plankRows; r++ {
		f0 := float64(r) / float64(plankRows)
		f1 := float64(r+1) / float64(plankRows)
		yMid := skidH + bodyH*(f0+f1)*0.5
		sMid := flareBottom + (f0+f1)*0.5*(1.0-flareBottom)
		ring := hex.ring(sMid, 0.985+(f0+f1)*0.5*0.015)

		for i := 0; i < 6; i++ {
			j := (i + 1) % 6
			p0, p1 := ring[i], ring[j]
			dx, dz := p1.x-p0.x, p1.z-p0.z
			segLen := math.Hypot(dx, dz)
			if segLen < 1e-4 {
				continue
			}
			tang := mcffnVec3{dx / segLen, 0, dz / segLen}
			outN := mcffnVec3{-dz / segLen, 0, dx / segLen}
			jitter := rng.rangeF(0.002, 0.006)
			sub := ms.woodPrimary
			if (r+i)%2 == 1 {
				sub = ms.woodSecondary
			}
			center := mcffnAdd(
				mcffnVec3{0.5 * (p0.x + p1.x), yMid, 0.5 * (p0.z + p1.z)},
				mcffnMul(outN, jitter),
			)
			sub.addOrientedBoxCenter(center, tang, mcffnVec3{0, 1, 0}, outN, segLen*0.492, (bodyH/float64(plankRows))*0.45, 0.006)

			// Square iron nails near each plank end.
			for _, endF := range []float64{0.08, 0.92} {
				nPos := mcffnAdd(
					mcffnVec3{p0.x + dx*endF, yMid + rng.rangeF(-0.008, 0.008), p0.z + dz*endF},
					mcffnMul(outN, jitter+0.008),
				)
				ms.metalPrimary.addOrientedBoxCenter(nPos, tang, mcffnVec3{0, 1, 0}, outN, 0.007, 0.007, 0.006)
			}
		}
	}

	// 2. Simple humble burlap/linen interior & stitched pillow.
	mcffnAddInteriorLining(ms, hex, wallThick, yFloor, yRim, false)

	// 3. Rustic hemp rope handles threaded through iron staple rings (6 total).
	for _, m := range mcffnSideMounts(hex, skidH, bodyH, flareBottom, 0.55) {
		mcffnAddRopeHandle(ms, m)
	}

	// 4. Rough-hewn nailed pine plank lid with rustic cross slats and iron nail heads.
	lidSnap := ms.snapshotCounts()
	lidH := 0.055
	yLidTop, _ := mcffnAddHexCoffinLid(ms, hex, yRim, lidH, 1.03, 0.96, false)

	// Longitudinal rough-hewn lid planks with slight height jitter.
	plankXs := []float64{-0.22, -0.075, 0.075, 0.22}
	for idx, px := range plankXs {
		// Clamp plank Z span to stay within hex lid outline.
		zMin := -hex.halfLen + 0.05
		zMax := hex.halfLen - 0.05
		if math.Abs(px) > hex.wFoot+0.01 {
			zMax = hex.zShoulder + (hex.halfLen-hex.zShoulder)*0.55
		}
		if math.Abs(px) > hex.wHead+0.01 {
			zMin = hex.zShoulder - (hex.zShoulder-(-hex.halfLen))*0.55
		}
		pLen := zMax - zMin
		if pLen < 0.25 {
			continue
		}
		sub := ms.woodPrimary
		if idx%2 == 1 {
			sub = ms.woodSecondary
		}
		yOff := rng.rangeF(0.002, 0.007)
		sub.addBox(px, yLidTop+yOff, 0.5*(zMin+zMax), 0.132, 0.014, pLen)
	}

	// Transverse rustic cross-slat battens across the lid + protruding nail heads.
	battenZs := []float64{-0.68, hex.zShoulder, 0.18, 0.68}
	for _, bz := range battenZs {
		bw := hex.halfWidthAtZ(bz) * 1.88
		ms.woodSecondary.addBox(0, yLidTop+0.022, bz, bw, 0.022, 0.078)
		// Nails along each batten.
		for _, frac := range []float64{-0.40, -0.15, 0.15, 0.40} {
			nx := bw * frac
			ms.metalPrimary.addBox(nx, yLidTop+0.036, bz+rng.rangeF(-0.012, 0.012), 0.013, 0.010, 0.013)
		}
	}

	// Simple nailed plank cross on lid.
	ms.woodSecondary.addBox(0, yLidTop+0.044, -0.06, 0.072, 0.022, 0.86)
	ms.woodSecondary.addBox(0, yLidTop+0.056, hex.zShoulder+0.08, 0.36, 0.020, 0.068)
	ms.metalPrimary.addBox(0, yLidTop+0.069, hex.zShoulder+0.08, 0.016, 0.010, 0.016)

	// Apply lid open transform: rustic crooked slide & yaw ajar.
	if opts.Open > 1e-4 {
		dx := 0.16 * opts.Open
		dz := 0.09 * opts.Open
		yaw := -opts.Open * (18.0 * math.Pi / 180.0)
		ms.transformSince(
			lidSnap,
			func(p mcffnVec3) mcffnVec3 {
				rot := mcffnRotY(p, yaw)
				return mcffnVec3{rot.x + dx, rot.y + 0.004*opts.Open, rot.z + dz}
			},
			func(n mcffnVec3) mcffnVec3 {
				return mcffnRotY(n, yaw)
			},
		)
	}
}

func mcffnAddRopeHandle(ms *mcffnSubmeshes, m mcffnWallMount) {
	up := mcffnVec3{0, 1, 0}
	// Wooden cleat backing strip.
	cleatC := mcffnAdd(m.pos, mcffnMul(m.outN, 0.010))
	ms.woodSecondary.addOrientedBoxCenter(cleatC, m.tang, up, m.outN, 0.075, 0.022, 0.010)

	// Twin iron staple rings.
	for _, s := range []float64{-0.052, 0.052} {
		sp := mcffnAdd(cleatC, mcffnAdd(mcffnMul(m.tang, s), mcffnMul(m.outN, 0.014)))
		ms.metalPrimary.addOvalTorus(sp, m.outN, up, m.tang, 0.014, 0.014, 0.0045, 10, 6)
	}

	// Hanging hemp rope loop.
	pts := make([]mcffnVec3, 11)
	for i := 0; i < 11; i++ {
		t := float64(i)/10.0*2 - 1 // -1..1
		ang := t * math.Pi * 0.5
		along := math.Sin(ang) * 0.055
		drop := -math.Cos(ang) * 0.062
		out := 0.024 + math.Cos(ang)*0.014
		pts[i] = mcffnAdd(cleatC, mcffnAdd(mcffnMul(m.tang, along), mcffnAdd(mcffnMul(up, drop), mcffnMul(m.outN, out))))
	}
	ms.metalAccent.addTubePath(pts, 0.011, 7, true)
}

// =============================================================================
// Style 3: CURSED — Blackened Charred-Oak Crypt Coffin with Chains, Padlock & Glowing Runes
// =============================================================================

func mcffnBuildCursed(ms *mcffnSubmeshes, opts mcffnOptions, rng *mcffnRNG) {
	hex := mcffnHexSpec{
		halfLen:   1.08,
		zShoulder: -0.37,
		wHead:     0.22,
		wShoulder: 0.41,
		wFoot:     0.165,
	}

	plinthH := 0.055
	bodyH := 0.42
	wallThick := 0.054
	flareBottom := 0.89

	// Heavy iron-shod stone/charred plinth blocks at the 6 corners.
	pRing := hex.ring(flareBottom+0.03, 1.005)
	for i := 0; i < 6; i++ {
		ms.metalPrimary.addBox(pRing[i].x, plinthH*0.5, pRing[i].z, 0.095, plinthH, 0.095)
	}

	// 1. Charred-oak heavy crypt coffin body with beveled base molding.
	yFloor, yRim := mcffnAddHexCoffinBody(ms, hex, plinthH, bodyH, wallThick, flareBottom, true)

	// Riveted wrought-iron corner armor straps on all 6 vertical ridges.
	botOuter := hex.ring(flareBottom, 0.985)
	midOuter := hex.ring(1.0, 1.0)
	for i := 0; i < 6; i++ {
		pA := mcffnVec3{botOuter[i].x * 1.012, plinthH + 0.065, botOuter[i].z * 1.008}
		pB := mcffnVec3{midOuter[i].x * 1.012, yRim - 0.032, midOuter[i].z * 1.008}
		ms.metalPrimary.addBeam(pA, pB, 0.036, 0.020)
	}

	// 2. Dark crypt velvet lining & pillow.
	mcffnAddInteriorLining(ms, hex, wallThick, yFloor, yRim, false)

	// 3. Heavy forged-iron ring handles on diamond backplates (6 total).
	for _, m := range mcffnSideMounts(hex, plinthH, bodyH, flareBottom, 0.52) {
		mcffnAddIronRingHandle(ms, m)
	}

	// Glowing-rune iron seal brackets on the two long shoulder-to-foot sides.
	for _, side := range []float64{-1, 1} {
		z := 0.16
		x := side * (hex.halfWidthAtZ(z)*0.96 + 0.015)
		y := plinthH + bodyH*0.55
		outN := mcffnNorm(mcffnVec3{side, 0, -0.18})
		tang := mcffnNorm(mcffnCross(mcffnVec3{0, 1, 0}, outN))
		mcffnAddRuneSealBracket(ms, mcffnVec3{x, y, z}, tang, mcffnVec3{0, 1, 0}, outN, 0.14, 0.09)
	}

	// 4. Charred-oak lid with iron strapping & glowing-rune central seal medallion.
	lidSnap := ms.snapshotCounts()
	lidH := 0.125
	yLidTop, _ := mcffnAddHexCoffinLid(ms, hex, yRim, lidH, 1.05, 0.76, true)

	// Heavy iron seal brackets & glowing runes across the lid crown.
	for _, bz := range []float64{-0.52, 0.44} {
		bw := hex.halfWidthAtZ(bz) * 1.56
		ms.metalPrimary.addBox(0, yLidTop+0.012, bz, bw, 0.022, 0.085)
		// Rivets along bracket.
		for _, rf := range []float64{-0.42, 0.42} {
			ms.metalPrimary.addSphere(mcffnVec3{bw * rf, yLidTop + 0.025, bz}, 0.012, 0.008, 0.012, 4, 6)
		}
		// Glowing arcane rune bars embedded in each iron bracket.
		mcffnAddRuneGlyphTop(ms, 0, yLidTop+0.024, bz, bw*0.52, 0.044)
	}

	// Central cursed iron octagon medallion with glowing rune sigil.
	cZ := -0.04
	ms.metalPrimary.addCylinder(
		mcffnVec3{0, yLidTop, cZ},
		mcffnVec3{0, yLidTop + 0.026, cZ},
		0.135, 0.122, 8, false, true,
	)
	mcffnAddRuneGlyphTop(ms, 0, yLidTop+0.028, cZ, 0.16, 0.16)

	// Apply lid open transform: strained partial lift/yaw ajar against the chains.
	if opts.Open > 1e-4 {
		dx := 0.085 * opts.Open
		dy := 0.028 * opts.Open
		yaw := -opts.Open * (11.0 * math.Pi / 180.0)
		roll := opts.Open * (9.0 * math.Pi / 180.0)
		ms.transformSince(
			lidSnap,
			func(p mcffnVec3) mcffnVec3 {
				rel := mcffnVec3{p.x, p.y - yRim, p.z}
				rot := mcffnRotY(mcffnRotZ(rel, roll), yaw)
				return mcffnVec3{rot.x + dx, rot.y + yRim + dy, rot.z}
			},
			func(n mcffnVec3) mcffnVec3 {
				return mcffnRotY(mcffnRotZ(n, roll), yaw)
			},
		)
	}

	// 5. Heavy wrought-iron link chains wrapping around the coffin & lid (2 loops + floor tails).
	yChainTop := yRim + lidH + 0.042 + 0.028*opts.Open
	yChainBot := plinthH + 0.02
	for _, cz := range []float64{-0.26, 0.28} {
		hw := hex.halfWidthAtZ(cz)*1.07 + 0.03 + 0.04*opts.Open
		mcffnAddWrappingChainLoop(ms, cz, hw, yChainBot, yChainTop, rng)
	}

	// Massive wrought-iron padlock hanging at the front-left shoulder chain junction.
	lockZ := -0.26
	lockX := -(hex.halfWidthAtZ(lockZ)*1.07 + 0.042)
	lockY := plinthH + bodyH*0.68
	mcffnAddMassivePadlock(ms, mcffnVec3{lockX, lockY, lockZ}, mcffnVec3{-1, 0, 0})
}

func mcffnAddIronRingHandle(ms *mcffnSubmeshes, m mcffnWallMount) {
	up := mcffnVec3{0, 1, 0}
	plateC := mcffnAdd(m.pos, mcffnMul(m.outN, 0.008))
	// Diamond-rotated forged iron backplate.
	d1 := mcffnNorm(mcffnAdd(m.tang, up))
	d2 := mcffnNorm(mcffnSub(up, m.tang))
	ms.metalPrimary.addOrientedBoxCenter(plateC, d1, d2, m.outN, 0.044, 0.044, 0.009)
	// Central eye boss.
	boss := mcffnAdd(plateC, mcffnMul(m.outN, 0.016))
	ms.metalPrimary.addSphere(boss, 0.016, 0.016, 0.016, 5, 8)
	// Heavy hanging iron ring.
	ringC := mcffnAdd(boss, mcffnAdd(mcffnMul(up, -0.042), mcffnMul(m.outN, 0.012)))
	ms.metalPrimary.addOvalTorus(ringC, m.tang, up, m.outN, 0.044, 0.044, 0.009, 14, 7)
}

func mcffnAddRuneSealBracket(ms *mcffnSubmeshes, center, tang, up, outN mcffnVec3, w, h float64) {
	// Iron bracket plate.
	ms.metalPrimary.addOrientedBoxCenter(center, tang, up, outN, w*0.5, h*0.5, 0.011)
	// Glowing rune lines on the face of the bracket.
	face := mcffnAdd(center, mcffnMul(outN, 0.013))
	ms.emissiveRune.addOrientedBoxCenter(face, tang, up, outN, w*0.34, 0.007, 0.004)
	ms.emissiveRune.addOrientedBoxCenter(face, tang, up, outN, 0.007, h*0.34, 0.004)
	diagA := mcffnNorm(mcffnAdd(tang, up))
	diagB := mcffnNorm(mcffnSub(up, tang))
	ms.emissiveRune.addOrientedBoxCenter(face, diagA, diagB, outN, w*0.20, 0.006, 0.004)
}

func mcffnAddRuneGlyphTop(ms *mcffnSubmeshes, cx, y, cz, w, d float64) {
	// Stylized angular rune bars (horizontal, vertical, diagonal strokes) in emissive submesh.
	ms.emissiveRune.addBox(cx, y, cz, w*0.78, 0.007, 0.011)
	ms.emissiveRune.addBox(cx, y, cz, 0.011, 0.007, d*0.78)
	ms.emissiveRune.addOrientedBoxCenter(
		mcffnVec3{cx, y, cz},
		mcffnNorm(mcffnVec3{1, 0, 1}),
		mcffnVec3{0, 1, 0},
		mcffnNorm(mcffnVec3{-1, 0, 1}),
		math.Min(w, d)*0.36, 0.0035, 0.006,
	)
	ms.emissiveRune.addOrientedBoxCenter(
		mcffnVec3{cx, y, cz},
		mcffnNorm(mcffnVec3{-1, 0, 1}),
		mcffnVec3{0, 1, 0},
		mcffnNorm(mcffnVec3{1, 0, 1}),
		math.Min(w, d)*0.36, 0.0035, 0.006,
	)
}

func mcffnAddWrappingChainLoop(ms *mcffnSubmeshes, z, halfW, yBot, yTop float64, rng *mcffnRNG) {
	// Build a rectangular rounded path around the coffin cross-section at z.
	corners := []mcffnVec3{
		{-halfW, yBot, z},
		{-halfW, yTop, z},
		{halfW, yTop, z},
		{halfW, yBot, z},
		{-halfW, yBot, z},
	}

	linkStep := 0.056
	linkIdx := 0
	for seg := 0; seg < len(corners)-1; seg++ {
		a := corners[seg]
		b := corners[seg+1]
		dir := mcffnSub(b, a)
		dist := mcffnLen(dir)
		nLinks := int(math.Max(2, math.Round(dist/linkStep)))
		tang := mcffnNorm(dir)
		u, v, _ := mcffnBasisFromAxis(tang)

		for k := 0; k < nLinks; k++ {
			f := (float64(k) + 0.5) / float64(nLinks)
			pos := mcffnAdd(a, mcffnMul(dir, f))
			pos.z += rng.rangeF(-0.004, 0.004)
			// Alternate link plane 90 degrees so consecutive links interlock.
			if linkIdx%2 == 0 {
				ms.metalPrimary.addOvalTorus(pos, tang, u, v, 0.032, 0.017, 0.0075, 10, 6)
			} else {
				ms.metalPrimary.addOvalTorus(pos, tang, v, u, 0.032, 0.017, 0.0075, 10, 6)
			}
			linkIdx++
		}
	}
}

func mcffnAddMassivePadlock(ms *mcffnSubmeshes, pos, outN mcffnVec3) {
	up := mcffnVec3{0, 1, 0}
	tang := mcffnNorm(mcffnCross(up, outN))

	// Heavy iron padlock body.
	ms.metalPrimary.addOrientedBoxCenter(pos, tang, up, outN, 0.052, 0.064, 0.028)
	// Reinforced brass/iron rim band and keyhole escutcheon.
	face := mcffnAdd(pos, mcffnMul(outN, 0.030))
	ms.metalAccent.addOrientedBoxCenter(face, tang, up, outN, 0.018, 0.028, 0.005)
	// Curved shackle loop above padlock body.
	shackleC := mcffnAdd(pos, mcffnMul(up, 0.068))
	ms.metalPrimary.addOvalTorus(shackleC, tang, up, outN, 0.034, 0.042, 0.010, 12, 6)
}

// =============================================================================
// Bounds, Grounding, Materials, GLB Export
// =============================================================================

func mcffnComputeBounds(subs []*mcffnSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, s := range subs {
		for _, p := range s.positions {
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
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mcffnNormalizeAndScale(subs []*mcffnSubmesh, targetW, targetD, targetH float64) {
	bMin, bMax := mcffnComputeBounds(subs)
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	if curW < 1e-6 || curH < 1e-6 || curD < 1e-6 {
		return
	}

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 {
		sx = targetW / curW
	}
	if targetH > 0 {
		sy = targetH / curH
	}
	if targetD > 0 {
		sz = targetD / curD
	}

	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nn := mcffnNorm(mcffnVec3{float64(n.X) * invX, float64(n.Y) * invY, float64(n.Z) * invZ})
			s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}
}

type mcffnMatEntry struct {
	sub *mcffnSubmesh
	mat scenemodel.Material
}

func mcffnMaterialsForStyle(style string, ms *mcffnSubmeshes) []mcffnMatEntry {
	switch style {
	case "pine":
		return []mcffnMatEntry{
			{
				sub: ms.woodPrimary,
				mat: scenemodel.Material{
					Name:      "coffin_weathered_pine",
					BaseColor: math3d.Vec4{X: 0.56, Y: 0.44, Z: 0.30, W: 1},
					Metallic:  0.0,
					Roughness: 0.84,
				},
			},
			{
				sub: ms.woodSecondary,
				mat: scenemodel.Material{
					Name:      "coffin_pine_dark_plank",
					BaseColor: math3d.Vec4{X: 0.42, Y: 0.32, Z: 0.21, W: 1},
					Metallic:  0.0,
					Roughness: 0.88,
				},
			},
			{
				sub: ms.metalPrimary,
				mat: scenemodel.Material{
					Name:      "coffin_rusted_iron",
					BaseColor: math3d.Vec4{X: 0.24, Y: 0.19, Z: 0.17, W: 1},
					Metallic:  0.76,
					Roughness: 0.64,
				},
			},
			{
				sub: ms.metalAccent,
				mat: scenemodel.Material{
					Name:      "coffin_hemp_rope",
					BaseColor: math3d.Vec4{X: 0.62, Y: 0.53, Z: 0.37, W: 1},
					Metallic:  0.0,
					Roughness: 0.92,
				},
			},
			{
				sub: ms.liningPrimary,
				mat: scenemodel.Material{
					Name:      "coffin_burlap_lining",
					BaseColor: math3d.Vec4{X: 0.68, Y: 0.62, Z: 0.51, W: 1},
					Metallic:  0.0,
					Roughness: 0.90,
				},
			},
			{
				sub: ms.liningTrim,
				mat: scenemodel.Material{
					Name:      "coffin_linen_trim",
					BaseColor: math3d.Vec4{X: 0.54, Y: 0.48, Z: 0.38, W: 1},
					Metallic:  0.0,
					Roughness: 0.88,
				},
			},
		}
	case "cursed":
		return []mcffnMatEntry{
			{
				sub: ms.woodPrimary,
				mat: scenemodel.Material{
					Name:      "coffin_charred_oak",
					BaseColor: math3d.Vec4{X: 0.09, Y: 0.08, Z: 0.09, W: 1},
					Metallic:  0.0,
					Roughness: 0.86,
				},
			},
			{
				sub: ms.woodSecondary,
				mat: scenemodel.Material{
					Name:      "coffin_charred_molding",
					BaseColor: math3d.Vec4{X: 0.13, Y: 0.11, Z: 0.12, W: 1},
					Metallic:  0.04,
					Roughness: 0.78,
				},
			},
			{
				sub: ms.metalPrimary,
				mat: scenemodel.Material{
					Name:      "coffin_wrought_iron",
					BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1},
					Metallic:  0.86,
					Roughness: 0.52,
				},
			},
			{
				sub: ms.metalAccent,
				mat: scenemodel.Material{
					Name:      "coffin_aged_brass_lock",
					BaseColor: math3d.Vec4{X: 0.52, Y: 0.42, Z: 0.24, W: 1},
					Metallic:  0.84,
					Roughness: 0.44,
				},
			},
			{
				sub: ms.liningPrimary,
				mat: scenemodel.Material{
					Name:      "coffin_crypt_lining",
					BaseColor: math3d.Vec4{X: 0.18, Y: 0.11, Z: 0.22, W: 1},
					Metallic:  0.0,
					Roughness: 0.85,
				},
			},
			{
				sub: ms.liningTrim,
				mat: scenemodel.Material{
					Name:      "coffin_crypt_trim",
					BaseColor: math3d.Vec4{X: 0.28, Y: 0.24, Z: 0.30, W: 1},
					Metallic:  0.15,
					Roughness: 0.72,
				},
			},
			{
				sub: ms.emissiveRune,
				mat: scenemodel.Material{
					Name:      "coffin_rune_glow",
					BaseColor: math3d.Vec4{X: 0.22, Y: 0.92, Z: 0.78, W: 1},
					Metallic:  0.10,
					Roughness: 0.25,
					Emissive:  math3d.Vec3{X: 0.28, Y: 1.65, Z: 1.35},
				},
			},
		}
	default: // vampire
		return []mcffnMatEntry{
			{
				sub: ms.woodPrimary,
				mat: scenemodel.Material{
					Name:      "coffin_mahogany_wood",
					BaseColor: math3d.Vec4{X: 0.20, Y: 0.06, Z: 0.05, W: 1},
					Metallic:  0.02,
					Roughness: 0.28,
				},
			},
			{
				sub: ms.woodSecondary,
				mat: scenemodel.Material{
					Name:      "coffin_mahogany_molding",
					BaseColor: math3d.Vec4{X: 0.14, Y: 0.04, Z: 0.035, W: 1},
					Metallic:  0.04,
					Roughness: 0.24,
				},
			},
			{
				sub: ms.metalPrimary,
				mat: scenemodel.Material{
					Name:      "coffin_gilded_brass",
					BaseColor: math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.26, W: 1},
					Metallic:  0.92,
					Roughness: 0.26,
				},
			},
			{
				sub: ms.metalAccent,
				mat: scenemodel.Material{
					Name:      "coffin_brass_filigree",
					BaseColor: math3d.Vec4{X: 0.90, Y: 0.74, Z: 0.34, W: 1},
					Metallic:  0.94,
					Roughness: 0.22,
				},
			},
			{
				sub: ms.liningPrimary,
				mat: scenemodel.Material{
					Name:      "coffin_crimson_velvet",
					BaseColor: math3d.Vec4{X: 0.46, Y: 0.04, Z: 0.06, W: 1},
					Metallic:  0.0,
					Roughness: 0.82,
				},
			},
			{
				sub: ms.liningTrim,
				mat: scenemodel.Material{
					Name:      "coffin_gold_braid_trim",
					BaseColor: math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.22, W: 1},
					Metallic:  0.65,
					Roughness: 0.40,
				},
			},
		}
	}
}

func mcffnBuild(opts mcffnOptions) (*scenemodel.Built, mcffnReport, error) {
	if !mcffnValidStyle(opts.Style) {
		return nil, mcffnReport{}, fmt.Errorf("gen mesh coffin: unknown style %q", opts.Style)
	}
	if math.IsNaN(opts.Open) || math.IsInf(opts.Open, 0) || opts.Open < 0 || opts.Open > 1 {
		return nil, mcffnReport{}, fmt.Errorf("gen mesh coffin: open must be in [0, 1], got %v", opts.Open)
	}

	rng := mcffnNewRNG(opts.Seed)
	ms := mcffnNewSubmeshes()

	switch opts.Style {
	case "vampire":
		mcffnBuildVampire(ms, opts, rng)
	case "pine":
		mcffnBuildPine(ms, opts, rng)
	case "cursed":
		mcffnBuildCursed(ms, opts, rng)
	}

	allSubs := ms.all()
	mcffnNormalizeAndScale(allSubs, opts.Width, opts.Depth, opts.Height)

	entries := mcffnMaterialsForStyle(opts.Style, ms)
	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("coffin")
	if err := root.AddChild(node); err != nil {
		return nil, mcffnReport{}, fmt.Errorf("gen mesh coffin: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"coffin": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "coffin",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mcffnComputeBounds(allSubs)

	rep := mcffnReport{
		Style:     opts.Style,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcffnCleanVec3(bMin),
		BoundsMax: mcffnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcffnWriteGLB(outPath string, opts mcffnOptions) (mcffnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcffnReport{}, errors.New("gen mesh coffin: output path is required")
	}

	built, rep, err := mcffnBuild(opts)
	if err != nil {
		return mcffnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcffnReport{}, fmt.Errorf("gen mesh coffin: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcffnReport{}, fmt.Errorf("gen mesh coffin: mkdir: %w", err)
	}
	if err := mcffnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcffnReport{}, fmt.Errorf("gen mesh coffin: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcffnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcffnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcffnCleanZero(v[0]), mcffnCleanZero(v[1]), mcffnCleanZero(v[2])}
}

func mcffnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcoffin-*.tmp")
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
