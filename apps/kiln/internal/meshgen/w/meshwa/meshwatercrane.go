package meshwa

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
	mwcrDefaultStyle  = "column"
	mwcrDefaultWidth  = 2.2
	mwcrDefaultDepth  = 2.6
	mwcrDefaultHeight = 4.8
	mwcrDefaultSwing  = 0.0
	mwcrDefaultLit    = true
	mwcrDefaultSeed   = int64(1)
)

var MeshwatercraneCommand = &clikit.Command{
	Name:    "meshwatercrane",
	Summary: "Generate procedural steam-railway trackside water column crane and booster tank GLBs (column, american, depot)",
	Define:  mwcrDefine,
}

type mwcrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Swing  float64
	Lit    bool
	Seed   int64
}

type mwcrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Swing     float64    `json:"swing"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwcrResult struct {
	clikit.Result
	mwcrReport
}

func mwcrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		swing   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwcrDefaultStyle, "water crane `style`: column, american, or depot")
	fs.Float64Var(&width, "width", mwcrDefaultWidth, "base footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mwcrDefaultDepth, "spout reach and footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mwcrDefaultHeight, "overall crane or tank `height` in meters (> 0)")
	fs.Float64Var(&swing, "swing", mwcrDefaultSwing, "spout arm swivel `angle` in degrees around vertical axis")
	fs.BoolVar(&lit, "lit", mwcrDefaultLit, "enable emissive coal brazier embers or top signal lantern")
	fs.Int64Var(&seed, "seed", mwcrDefaultSeed, "deterministic PRNG `seed` for hose sway and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh watercrane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh watercrane needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mwcrValidStyle(style) {
			return clikit.Usagef("-style must be column, american, or depot, got %q", style)
		}

		if !mwcrIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mwcrIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mwcrIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if !mwcrIsFinite(swing) {
			return clikit.Usagef("-swing must be finite, got %v", swing)
		}

		opts := mwcrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Swing:  swing,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mwcrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwcrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwatercrane"},
			mwcrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, swing=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Swing, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwcrValidStyle(s string) bool {
	switch s {
	case "column", "american", "depot":
		return true
	default:
		return false
	}
}

type mwcrVec3 struct {
	x, y, z float64
}

func mwcrV3(x, y, z float64) mwcrVec3 {
	return mwcrVec3{x: x, y: y, z: z}
}

func (v mwcrVec3) add(o mwcrVec3) mwcrVec3 {
	return mwcrVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mwcrVec3) sub(o mwcrVec3) mwcrVec3 {
	return mwcrVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mwcrVec3) mul(s float64) mwcrVec3 {
	return mwcrVec3{v.x * s, v.y * s, v.z * s}
}

func (v mwcrVec3) dot(o mwcrVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mwcrVec3) cross(o mwcrVec3) mwcrVec3 {
	return mwcrVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mwcrVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mwcrVec3) norm() mwcrVec3 {
	l := v.len()
	if l < 1e-12 {
		return mwcrVec3{0, 1, 0}
	}
	return mwcrVec3{v.x / l, v.y / l, v.z / l}
}

func mwcrRotateY(p, pivot mwcrVec3, rad float64) mwcrVec3 {
	if math.Abs(rad) < 1e-12 {
		return p
	}
	c := math.Cos(rad)
	s := math.Sin(rad)
	dx := p.x - pivot.x
	dz := p.z - pivot.z
	return mwcrVec3{
		x: pivot.x + dx*c + dz*s,
		y: p.y,
		z: pivot.z - dx*s + dz*c,
	}
}

func mwcrRotateDirY(d mwcrVec3, rad float64) mwcrVec3 {
	if math.Abs(rad) < 1e-12 {
		return d
	}
	c := math.Cos(rad)
	s := math.Sin(rad)
	return mwcrVec3{
		x: d.x*c + d.z*s,
		y: d.y,
		z: -d.x*s + d.z*c,
	}
}

type mwcrRNG struct {
	state uint64
}

func mwcrNewRNG(seed int64) *mwcrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mwcrRNG{state: s}
}

func (r *mwcrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwcrRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mwcrRNG) rangef(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mwcrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwcrSubmesh) addVert(p, n mwcrVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mwcrSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mwcrSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

type mwcrParts struct {
	iron     *mwcrSubmesh
	steel    *mwcrSubmesh
	canvas   *mwcrSubmesh
	concrete *mwcrSubmesh
	signal   *mwcrSubmesh
	white    *mwcrSubmesh
	emissive *mwcrSubmesh
}

func mwcrNewParts() *mwcrParts {
	return &mwcrParts{
		iron:     &mwcrSubmesh{},
		steel:    &mwcrSubmesh{},
		canvas:   &mwcrSubmesh{},
		concrete: &mwcrSubmesh{},
		signal:   &mwcrSubmesh{},
		white:    &mwcrSubmesh{},
		emissive: &mwcrSubmesh{},
	}
}

func (p *mwcrParts) all() []*mwcrSubmesh {
	return []*mwcrSubmesh{
		p.iron, p.steel, p.canvas, p.concrete, p.signal, p.white, p.emissive,
	}
}

// mwcrAddBox appends an axis-aligned box with outward flat normals and clean UVs.
func mwcrAddBox(s *mwcrSubmesh, center, size mwcrVec3) {
	mwcrAddOrientedBox(s, center, mwcrV3(1, 0, 0), mwcrV3(0, 1, 0), mwcrV3(0, 0, 1), size)
}

// mwcrAddOrientedBox appends an oriented box defined by orthonormal axes and full extents.
func mwcrAddOrientedBox(s *mwcrSubmesh, center, ax, ay, az, size mwcrVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	ux := ax.norm()
	uy := ay.norm()
	uz := az.norm()

	faces := []struct {
		n     mwcrVec3
		uAxis mwcrVec3
		vAxis mwcrVec3
		du    float64
		dv    float64
		dn    float64
	}{
		{ux, uz.mul(-1), uy, hz, hy, hx},
		{ux.mul(-1), uz, uy, hz, hy, hx},
		{uy, ux, uz.mul(-1), hx, hz, hy},
		{uy.mul(-1), ux, uz, hx, hz, hy},
		{uz, ux, uy, hx, hy, hz},
		{uz.mul(-1), ux.mul(-1), uy, hx, hy, hz},
	}

	for _, f := range faces {
		fc := center.add(f.n.mul(f.dn))
		p0 := fc.add(f.uAxis.mul(-f.du)).add(f.vAxis.mul(-f.dv))
		p1 := fc.add(f.uAxis.mul(f.du)).add(f.vAxis.mul(-f.dv))
		p2 := fc.add(f.uAxis.mul(f.du)).add(f.vAxis.mul(f.dv))
		p3 := fc.add(f.uAxis.mul(-f.du)).add(f.vAxis.mul(f.dv))
		uMax := f.du * 2
		vMax := f.dv * 2
		i0 := s.addVert(p0, f.n, 0, 0)
		i1 := s.addVert(p1, f.n, uMax, 0)
		i2 := s.addVert(p2, f.n, uMax, vMax)
		i3 := s.addVert(p3, f.n, 0, vMax)
		s.addQuad(i0, i1, i2, i3)
	}
}

func mwcrOrthoFrame(axis mwcrVec3) (mwcrVec3, mwcrVec3) {
	a := axis.norm()
	ref := mwcrV3(0, 1, 0)
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mwcrV3(1, 0, 0)
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

// mwcrAddCylinder appends a tapered cylinder/frustum between p0 and p1.
func mwcrAddCylinder(s *mwcrSubmesh, p0, p1 mwcrVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-9 {
		return
	}
	axis := diff.mul(1.0 / length)
	u, v := mwcrOrthoFrame(axis)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.mul(ca).add(v.mul(sa))
		n := radDir.add(axis.mul(slope)).norm()
		q0 := p0.add(radDir.mul(r0))
		q1 := p1.add(radDir.mul(r1))
		ring0[i] = s.addVert(q0, n, t, 0)
		ring1[i] = s.addVert(q1, n, t, length)
	}

	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := axis.mul(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.mul(ca).add(v.mul(sa))
			rim[i] = s.addVert(p0.add(radDir.mul(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, rim[next], rim[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := axis
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.mul(ca).add(v.mul(sa))
			rim[i] = s.addVert(p1.add(radDir.mul(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, rim[i], rim[next])
		}
	}
}

// mwcrAddTube sweeps a circular cross-section along pts with parallel-transport frames.
func mwcrAddTube(s *mwcrSubmesh, pts []mwcrVec3, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 4 {
		segs = 4
	}

	tangents := make([]mwcrVec3, nPts)
	for i := 0; i < nPts; i++ {
		switch i {
		case 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case nPts - 1:
			tangents[i] = pts[nPts-1].sub(pts[nPts-2]).norm()
		default:
			t := pts[i+1].sub(pts[i-1])
			if t.len() < 1e-9 {
				t = pts[i+1].sub(pts[i])
			}
			tangents[i] = t.norm()
		}
	}

	uFrames := make([]mwcrVec3, nPts)
	vFrames := make([]mwcrVec3, nPts)
	uFrames[0], vFrames[0] = mwcrOrthoFrame(tangents[0])
	for i := 1; i < nPts; i++ {
		prevU := uFrames[i-1]
		t := tangents[i]
		// Project previous U orthogonal to new tangent (parallel transport).
		proj := prevU.sub(t.mul(prevU.dot(t)))
		if proj.len() < 1e-6 {
			uFrames[i], vFrames[i] = mwcrOrthoFrame(t)
		} else {
			uFrames[i] = proj.norm()
			vFrames[i] = t.cross(uFrames[i]).norm()
		}
	}

	rings := make([][]uint32, nPts)
	arcLen := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			arcLen += pts[i].sub(pts[i-1]).len()
		}
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			frac := float64(j) / float64(segs)
			ang := frac * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := uFrames[i].mul(ca).add(vFrames[i].mul(sa))
			pos := pts[i].add(dir.mul(radii[i]))
			ring[j] = s.addVert(pos, dir, frac, arcLen)
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			s.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart && radii[0] > 1e-6 {
		n0 := tangents[0].mul(-1)
		cIdx := s.addVert(pts[0], n0, 0.5, 0.5)
		rim := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := uFrames[0].mul(ca).add(vFrames[0].mul(sa))
			rim[j] = s.addVert(pts[0].add(dir.mul(radii[0])), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			next := (j + 1) % segs
			s.addTri(cIdx, rim[next], rim[j])
		}
	}

	if capEnd && radii[nPts-1] > 1e-6 {
		last := nPts - 1
		n1 := tangents[last]
		cIdx := s.addVert(pts[last], n1, 0.5, 0.5)
		rim := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := uFrames[last].mul(ca).add(vFrames[last].mul(sa))
			rim[j] = s.addVert(pts[last].add(dir.mul(radii[last])), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			next := (j + 1) % segs
			s.addTri(cIdx, rim[j], rim[next])
		}
	}
}

// mwcrAddTorus appends a torus centered at center with symmetry axis normal.
func mwcrAddTorus(s *mwcrSubmesh, center, normal mwcrVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := normal.norm()
	u, v := mwcrOrthoFrame(ax)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := u.mul(cp).add(v.mul(sp))
		ringCenter := center.add(rad.mul(majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := rad.mul(ct).add(ax.mul(st)).norm()
			p := ringCenter.add(n.mul(minorR))
			row[j] = s.addVert(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			s.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mwcrAddSphere appends a UV ellipsoid centered at center.
func mwcrAddSphere(s *mwcrSubmesh, center mwcrVec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			pos := mwcrV3(center.x+rx*dx, center.y+ry*dy, center.z+rz*dz)
			n := mwcrV3(dx/math.Max(rx, 1e-6), dy/math.Max(ry, 1e-6), dz/math.Max(rz, 1e-6)).norm()
			row[j] = s.addVert(pos, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			s.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

// mwcrAddDiscSector appends a solid pie-sector plate (for split red/white signal target discs).
func mwcrAddDiscSector(s *mwcrSubmesh, center, right, up, forward mwcrVec3, radius, thickness, startAng, endAng float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	r := right.norm()
	u := up.norm()
	f := forward.norm()
	ht := thickness * 0.5

	cFront := center.add(f.mul(ht))
	cBack := center.add(f.mul(-ht))
	cfIdx := s.addVert(cFront, f, 0.5, 0.5)
	cbIdx := s.addVert(cBack, f.mul(-1), 0.5, 0.5)

	frontRim := make([]uint32, segs+1)
	backRim := make([]uint32, segs+1)
	sideFront := make([]uint32, segs+1)
	sideBack := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := startAng + (endAng-startAng)*t
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := r.mul(ca).add(u.mul(sa))
		pf := cFront.add(dir.mul(radius))
		pb := cBack.add(dir.mul(radius))
		frontRim[i] = s.addVert(pf, f, 0.5+0.5*ca, 0.5+0.5*sa)
		backRim[i] = s.addVert(pb, f.mul(-1), 0.5+0.5*ca, 0.5+0.5*sa)
		sideFront[i] = s.addVert(pf, dir, t, 1)
		sideBack[i] = s.addVert(pb, dir, t, 0)
	}

	for i := 0; i < segs; i++ {
		s.addTri(cfIdx, frontRim[i], frontRim[i+1])
		s.addTri(cbIdx, backRim[i+1], backRim[i])
		s.addQuad(sideBack[i], sideBack[i+1], sideFront[i+1], sideFront[i])
	}
}

// mwcrAddBoltRing places hexagonal bolt heads evenly around a horizontal ring.
func mwcrAddBoltRing(s *mwcrSubmesh, center mwcrVec3, ringR, boltR, boltH float64, count int) {
	for i := 0; i < count; i++ {
		ang := float64(i) / float64(count) * 2 * math.Pi
		bx := center.x + math.Cos(ang)*ringR
		bz := center.z + math.Sin(ang)*ringR
		mwcrAddCylinder(s, mwcrV3(bx, center.y, bz), mwcrV3(bx, center.y+boltH, bz), boltR, boltR, 6, true, true)
	}
}

// mwcrAddChain appends an alternating-link hanging iron chain along a polyline.
func mwcrAddChain(s *mwcrSubmesh, pts []mwcrVec3, linkR, wireR float64) {
	for i := 0; i < len(pts)-1; i++ {
		a := pts[i]
		b := pts[i+1]
		seg := b.sub(a)
		segLen := seg.len()
		if segLen < 1e-6 {
			continue
		}
		dir := seg.mul(1.0 / segLen)
		u, v := mwcrOrthoFrame(dir)
		step := linkR * 1.45
		nLinks := int(math.Max(1, math.Round(segLen/step)))
		for k := 0; k < nLinks; k++ {
			t := (float64(k) + 0.5) / float64(nLinks)
			c := a.add(seg.mul(t))
			norm := u
			if (i+k)%2 == 1 {
				norm = v
			}
			mwcrAddTorus(s, c, norm, linkR, wireR, 10, 5)
		}
	}
}

// mwcrAddHandwheel appends a spoked railway valve handwheel centered at center with axle normal.
func mwcrAddHandwheel(rimMesh, hubMesh *mwcrSubmesh, center, axis mwcrVec3, radius float64, spokes int) {
	ax := axis.norm()
	u, v := mwcrOrthoFrame(ax)
	tubeR := radius * 0.10
	mwcrAddTorus(rimMesh, center, ax, radius, tubeR, 20, 8)
	mwcrAddCylinder(hubMesh, center.add(ax.mul(-tubeR*1.4)), center.add(ax.mul(tubeR*1.4)), radius*0.22, radius*0.22, 12, true, true)
	for i := 0; i < spokes; i++ {
		ang := float64(i) / float64(spokes) * 2 * math.Pi
		dir := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		mwcrAddCylinder(rimMesh, center.add(dir.mul(radius*0.18)), center.add(dir.mul(radius*0.96)), tubeR*0.65, tubeR*0.58, 8, false, false)
	}
}

// mwcrAddLantern appends a four-post railway signal lantern at baseCenter.
func mwcrAddLantern(iron, steel, signal, emissive *mwcrSubmesh, baseCenter mwcrVec3, radius, height float64) {
	// Base collar and rim.
	mwcrAddCylinder(iron, baseCenter, baseCenter.add(mwcrV3(0, height*0.16, 0)), radius*1.12, radius*1.02, 12, true, true)
	// Glowing glass lens globe.
	lensY0 := baseCenter.y + height*0.16
	lensY1 := baseCenter.y + height*0.66
	mwcrAddCylinder(emissive, mwcrV3(baseCenter.x, lensY0, baseCenter.z), mwcrV3(baseCenter.x, lensY1, baseCenter.z), radius*0.78, radius*0.78, 14, true, true)
	// Four vertical brass/steel guard posts.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := baseCenter.x + math.Cos(ang)*radius*0.92
		pz := baseCenter.z + math.Sin(ang)*radius*0.92
		mwcrAddCylinder(steel, mwcrV3(px, lensY0, pz), mwcrV3(px, lensY1, pz), radius*0.08, radius*0.08, 6, false, false)
	}
	// Red signal hood + ventilator cap.
	mwcrAddCylinder(signal, mwcrV3(baseCenter.x, lensY1, baseCenter.z), mwcrV3(baseCenter.x, baseCenter.y+height*0.86, baseCenter.z), radius*1.18, radius*0.52, 12, true, true)
	mwcrAddCylinder(iron, mwcrV3(baseCenter.x, baseCenter.y+height*0.86, baseCenter.z), mwcrV3(baseCenter.x, baseCenter.y+height, baseCenter.z), radius*0.42, radius*0.14, 10, true, true)
	mwcrAddTorus(steel, mwcrV3(baseCenter.x, baseCenter.y+height+radius*0.18, baseCenter.z), mwcrV3(0, 0, 1), radius*0.22, radius*0.05, 10, 5)
}

// mwcrBuildColumn builds Style 1: Classic British/European cast-iron swiveling steam-locomotive water column
// with grated concrete drain pit, bolted flange collar, curved overhead gooseneck, hanging canvas hose bag,
// side pull-chain, spoked handwheel valve, and frost-prevention coal brazier basket.
func mwcrBuildColumn(parts *mwcrParts, opts mwcrOptions, rng *mwcrRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	swingRad := opts.Swing * math.Pi / 180.0

	colR := math.Min(w, h*0.35) * 0.11
	colR = math.Max(0.11, math.Min(colR, 0.34))
	pivot := mwcrV3(0, 0, -d*0.18)

	// 1. Concrete drain pit curb & apron grounded at y=0.
	pitW := w * 0.96
	pitD := d * 0.92
	pitCenter := mwcrV3(0, 0, d*0.06)
	pitH := math.Max(0.12, h*0.032)
	mwcrAddBox(parts.concrete, mwcrV3(pitCenter.x, pitH*0.45, pitCenter.z), mwcrV3(pitW, pitH*0.9, pitD))
	// Raised curb borders around the drain pit.
	curbT := math.Max(0.10, pitW*0.075)
	curbH := pitH * 0.45
	curbY := pitH*0.9 + curbH*0.5
	mwcrAddBox(parts.concrete, mwcrV3(pitCenter.x, curbY, pitCenter.z+pitD*0.5-curbT*0.5), mwcrV3(pitW, curbH, curbT))
	mwcrAddBox(parts.concrete, mwcrV3(pitCenter.x, curbY, pitCenter.z-pitD*0.5+curbT*0.5), mwcrV3(pitW, curbH, curbT))
	mwcrAddBox(parts.concrete, mwcrV3(pitCenter.x-pitW*0.5+curbT*0.5, curbY, pitCenter.z), mwcrV3(curbT, curbH, pitD-curbT*2))
	mwcrAddBox(parts.concrete, mwcrV3(pitCenter.x+pitW*0.5-curbT*0.5, curbY, pitCenter.z), mwcrV3(curbT, curbH, pitD-curbT*2))

	// Iron drain grate in front of the column under the default spout zone.
	grateW := pitW * 0.56
	grateD := pitD * 0.42
	grateCenter := mwcrV3(0, pitH*0.93, pitCenter.z+pitD*0.16)
	mwcrAddBox(parts.iron, grateCenter, mwcrV3(grateW, 0.03, grateD))
	nBars := 8
	for i := 0; i < nBars; i++ {
		frac := (float64(i) + 0.5) / float64(nBars)
		bx := grateCenter.x - grateW*0.44 + frac*grateW*0.88
		mwcrAddBox(parts.steel, mwcrV3(bx, grateCenter.y+0.022, grateCenter.z), mwcrV3(0.022, 0.024, grateD*0.90))
	}
	// Cross bars on grate.
	for _, zOff := range []float64{-0.26, 0.0, 0.26} {
		mwcrAddBox(parts.steel, mwcrV3(grateCenter.x, grateCenter.y+0.02, grateCenter.z+grateD*zOff), mwcrV3(grateW*0.92, 0.018, 0.026))
	}

	// 2. Bolted octagonal cast-iron plinth & standpipe column.
	baseY := pitH * 0.90
	plinthH := h * 0.09
	mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, baseY, pivot.z), mwcrV3(pivot.x, baseY+plinthH*0.42, pivot.z), colR*2.05, colR*1.92, 8, true, true)
	mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, baseY+plinthH*0.42, pivot.z), mwcrV3(pivot.x, baseY+plinthH, pivot.z), colR*1.75, colR*1.28, 12, true, true)
	mwcrAddBoltRing(parts.steel, mwcrV3(pivot.x, baseY+plinthH*0.42, pivot.z), colR*1.78, colR*0.10, colR*0.16, 8)

	// Main vertical cast-iron standpipe with decorative stiffening collars.
	colY0 := baseY + plinthH
	swivelY := h * 0.74
	mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, colY0, pivot.z), mwcrV3(pivot.x, swivelY, pivot.z), colR*1.08, colR*0.96, 16, true, true)

	for _, frac := range []float64{0.28, 0.56, 0.86} {
		ry := colY0 + (swivelY-colY0)*frac
		mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, ry-0.05, pivot.z), mwcrV3(pivot.x, ry+0.05, pivot.z), colR*1.26, colR*1.26, 16, true, true)
		mwcrAddTorus(parts.iron, mwcrV3(pivot.x, ry, pivot.z), mwcrV3(0, 1, 0), colR*1.24, colR*0.12, 16, 6)
	}

	// Swivel stuffing-box gland & bolted collar.
	mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, swivelY-0.08, pivot.z), mwcrV3(pivot.x, swivelY+0.12, pivot.z), colR*1.48, colR*1.42, 16, true, true)
	mwcrAddBoltRing(parts.steel, mwcrV3(pivot.x, swivelY+0.12, pivot.z), colR*1.28, colR*0.08, colR*0.13, 8)

	// 3. Side shut-off valve housing & spoked red handwheel on -X side.
	valveY := colY0 + (swivelY-colY0)*0.24
	valveX := pivot.x - colR*1.05
	mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, valveY, pivot.z), mwcrV3(valveX-colR*0.75, valveY, pivot.z), colR*0.46, colR*0.36, 10, true, true)
	mwcrAddCylinder(parts.steel, mwcrV3(valveX-colR*0.75, valveY, pivot.z), mwcrV3(valveX-colR*1.35, valveY, pivot.z), colR*0.13, colR*0.13, 8, true, true)
	wheelR := math.Max(0.18, colR*1.35)
	mwcrAddHandwheel(parts.signal, parts.steel, mwcrV3(valveX-colR*1.42, valveY, pivot.z), mwcrV3(-1, 0, 0), wheelR, 6)

	// 4. Frost-prevention coal brazier basket at the base (+X side of column).
	brazR := math.Max(0.16, math.Min(w*0.10, 0.26))
	brazCenter := mwcrV3(pivot.x+colR*2.35+brazR*0.65, baseY, pivot.z-d*0.02)
	brazLegH := brazR * 0.95
	brazBodyH := brazR * 1.85
	// Four wrought-iron legs.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		lx0 := brazCenter.x + math.Cos(ang)*brazR*1.05
		lz0 := brazCenter.z + math.Sin(ang)*brazR*1.05
		lx1 := brazCenter.x + math.Cos(ang)*brazR*0.82
		lz1 := brazCenter.z + math.Sin(ang)*brazR*0.82
		mwcrAddCylinder(parts.iron, mwcrV3(lx0, baseY, lz0), mwcrV3(lx1, baseY+brazLegH, lz1), brazR*0.09, brazR*0.08, 6, true, true)
	}
	// Fire-basket base pan & slatted vertical bars.
	mwcrAddCylinder(parts.iron, mwcrV3(brazCenter.x, baseY+brazLegH-0.02, brazCenter.z), mwcrV3(brazCenter.x, baseY+brazLegH+0.04, brazCenter.z), brazR*0.86, brazR*0.92, 12, true, true)
	mwcrAddTorus(parts.iron, mwcrV3(brazCenter.x, baseY+brazLegH+brazBodyH*0.5, brazCenter.z), mwcrV3(0, 1, 0), brazR*1.02, brazR*0.06, 16, 6)
	mwcrAddTorus(parts.iron, mwcrV3(brazCenter.x, baseY+brazLegH+brazBodyH, brazCenter.z), mwcrV3(0, 1, 0), brazR*1.08, brazR*0.07, 16, 6)
	for i := 0; i < 10; i++ {
		ang := float64(i) / 10.0 * 2 * math.Pi
		p0 := mwcrV3(brazCenter.x+math.Cos(ang)*brazR*0.88, baseY+brazLegH, brazCenter.z+math.Sin(ang)*brazR*0.88)
		p1 := mwcrV3(brazCenter.x+math.Cos(ang)*brazR*1.06, baseY+brazLegH+brazBodyH, brazCenter.z+math.Sin(ang)*brazR*1.06)
		mwcrAddCylinder(parts.iron, p0, p1, brazR*0.055, brazR*0.055, 6, false, false)
	}
	// Glowing coal/ember mound inside brazier.
	emberY := baseY + brazLegH + brazBodyH*0.72
	mwcrAddSphere(parts.emissive, mwcrV3(brazCenter.x, emberY, brazCenter.z), brazR*0.84, brazR*0.52, brazR*0.84, 8, 12)
	for i := 0; i < 6; i++ {
		ang := float64(i)/6.0*2*math.Pi + rng.rangef(-0.2, 0.2)
		dist := brazR * rng.rangef(0.25, 0.58)
		er := brazR * rng.rangef(0.22, 0.34)
		mwcrAddSphere(parts.emissive, mwcrV3(brazCenter.x+math.Cos(ang)*dist, emberY+brazR*0.26, brazCenter.z+math.Sin(ang)*dist), er, er*0.72, er, 6, 8)
	}
	// Conical rain hood & flue pipe warming the column base.
	hoodY0 := baseY + brazLegH + brazBodyH + brazR*0.55
	mwcrAddCylinder(parts.iron, mwcrV3(brazCenter.x, hoodY0, brazCenter.z), mwcrV3(brazCenter.x, hoodY0+brazR*0.85, brazCenter.z), brazR*1.18, brazR*0.32, 12, true, true)
	mwcrAddCylinder(parts.iron, mwcrV3(brazCenter.x, hoodY0+brazR*0.80, brazCenter.z), mwcrV3(pivot.x+colR*0.95, hoodY0+brazR*1.45, pivot.z), brazR*0.26, brazR*0.24, 8, true, true)

	// 5. Swiveling overhead gooseneck arm, tie-rod, canvas hose bag, and pull-chain.
	rot := func(p mwcrVec3) mwcrVec3 { return mwcrRotateY(p, pivot, swingRad) }
	rotDir := func(dir mwcrVec3) mwcrVec3 { return mwcrRotateDirY(dir, swingRad) }

	reach := d * 0.68
	topY := h * 0.93
	neckPts := make([]mwcrVec3, 0, 12)
	neckRad := make([]float64, 0, 12)

	// Smooth 90-degree arched gooseneck from swivel joint up and out along +Z.
	const neckSteps = 11
	pStart := mwcrV3(pivot.x, swivelY+0.10, pivot.z)
	pCtrl1 := mwcrV3(pivot.x, topY+h*0.04, pivot.z+reach*0.06)
	pCtrl2 := mwcrV3(pivot.x, topY+h*0.03, pivot.z+reach*0.88)
	pEnd := mwcrV3(pivot.x, swivelY+h*0.11, pivot.z+reach)
	for i := 0; i <= neckSteps; i++ {
		t := float64(i) / float64(neckSteps)
		mt := 1.0 - t
		// Cubic Bezier.
		bx := mt*mt*mt*pStart.x + 3*mt*mt*t*pCtrl1.x + 3*mt*t*t*pCtrl2.x + t*t*t*pEnd.x
		by := mt*mt*mt*pStart.y + 3*mt*mt*t*pCtrl1.y + 3*mt*t*t*pCtrl2.y + t*t*t*pEnd.y
		bz := mt*mt*mt*pStart.z + 3*mt*mt*t*pCtrl1.z + 3*mt*t*t*pCtrl2.z + t*t*t*pEnd.z
		neckPts = append(neckPts, rot(mwcrV3(bx, by, bz)))
		neckRad = append(neckRad, colR*(0.96-0.14*t))
	}
	mwcrAddTube(parts.iron, neckPts, neckRad, 14, true, true)

	// Decorative finial post above swivel elbow + tie-rod to gooseneck tip.
	finialBase := rot(mwcrV3(pivot.x, topY-h*0.02, pivot.z))
	finialTop := rot(mwcrV3(pivot.x, h*0.985, pivot.z))
	mwcrAddCylinder(parts.iron, finialBase, finialTop, colR*0.42, colR*0.22, 10, true, true)
	mwcrAddSphere(parts.iron, finialTop, colR*0.36, colR*0.42, colR*0.36, 8, 10)

	// Tie-rod bracing from finial to spout collar.
	tieAnchor := rot(mwcrV3(pivot.x, h*0.965, pivot.z+colR*0.2))
	spoutCollar := rot(mwcrV3(pivot.x, swivelY+h*0.14, pivot.z+reach*0.92))
	mwcrAddCylinder(parts.steel, tieAnchor, spoutCollar, colR*0.10, colR*0.10, 8, true, true)

	// Small cast-iron lamp/vane signal fin on swivel top.
	vaneCenter := rot(mwcrV3(pivot.x, h*0.955, pivot.z-colR*0.85))
	mwcrAddOrientedBox(parts.signal, vaneCenter, rotDir(mwcrV3(1, 0, 0)), mwcrV3(0, 1, 0), rotDir(mwcrV3(0, 0, 1)), mwcrV3(0.03, h*0.055, colR*1.4))
	mwcrAddOrientedBox(parts.white, rot(mwcrV3(pivot.x, h*0.955, pivot.z-colR*0.85)), rotDir(mwcrV3(1, 0, 0)), mwcrV3(0, 1, 0), rotDir(mwcrV3(0, 0, 1)), mwcrV3(0.038, h*0.020, colR*1.1))

	// Nozzle clamp collar & heavy pleated canvas water-hose bag hanging down.
	nozzleTop := rot(pEnd)
	mwcrAddCylinder(parts.steel, nozzleTop.add(mwcrV3(0, 0.06, 0)), nozzleTop.add(mwcrV3(0, -0.06, 0)), colR*0.98, colR*0.96, 14, true, true)

	hoseLen := h * 0.34
	swayX := rng.rangef(-0.06, 0.06) * w
	swayZ := rng.rangef(-0.04, 0.07) * d
	hosePts := make([]mwcrVec3, 0, 10)
	hoseRad := make([]float64, 0, 10)
	for i := 0; i <= 9; i++ {
		t := float64(i) / 9.0
		localPt := mwcrV3(
			pEnd.x+swayX*t*t,
			pEnd.y-hoseLen*t,
			pEnd.z+swayZ*t*t,
		)
		hosePts = append(hosePts, rot(localPt))
		// Subtle pleated canvas ripples along hose.
		pleat := 1.0 + 0.08*math.Sin(t*6*math.Pi)
		hoseRad = append(hoseRad, colR*0.84*pleat*(1.0-0.08*t))
	}
	mwcrAddTube(parts.canvas, hosePts, hoseRad, 14, true, true)
	// Clamping leather/steel bands on canvas hose.
	for _, bandIdx := range []int{1, 5, 8} {
		mwcrAddTorus(parts.steel, hosePts[bandIdx], mwcrV3(0, 1, 0), hoseRad[bandIdx]*1.02, colR*0.08, 14, 6)
	}

	// Side iron pull-chain hanging from spout-tip ring down toward a hook on the column.
	chainPts := []mwcrVec3{
		rot(mwcrV3(pivot.x+colR*0.75, pEnd.y+0.02, pivot.z+reach*0.96)),
		rot(mwcrV3(pivot.x+colR*0.95, pEnd.y-hoseLen*0.58, pivot.z+reach*0.64)),
		rot(mwcrV3(pivot.x+colR*1.08, colY0+(swivelY-colY0)*0.48, pivot.z+reach*0.24)),
		rot(mwcrV3(pivot.x+colR*1.05, colY0+(swivelY-colY0)*0.42, pivot.z+colR*0.6)),
	}
	mwcrAddChain(parts.steel, chainPts, colR*0.14, colR*0.045)
}

// mwcrBuildAmerican builds Style 2: Old West / Industrial Sheffield-style standpipe water column
// with counterweighted pivoting steel spout, pull-rope wheel, red-and-white target disc & top lantern.
func mwcrBuildAmerican(parts *mwcrParts, opts mwcrOptions, rng *mwcrRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	swingRad := opts.Swing * math.Pi / 180.0

	colR := math.Min(w, h*0.34) * 0.115
	colR = math.Max(0.12, math.Min(colR, 0.36))
	pivot := mwcrV3(0, 0, -d*0.08)

	// 1. Square concrete valve pit slab + steel inspection hatch grounded at y=0.
	pitW := w * 0.94
	pitD := d * 0.80
	pitH := math.Max(0.14, h*0.036)
	mwcrAddBox(parts.concrete, mwcrV3(pivot.x, pitH*0.5, pivot.z+d*0.06), mwcrV3(pitW, pitH, pitD))
	// Steel valve-pit inspection hatch with lifting ring.
	hatchCenter := mwcrV3(pivot.x+pitW*0.24, pitH+0.02, pivot.z+pitD*0.24)
	mwcrAddBox(parts.steel, hatchCenter, mwcrV3(pitW*0.30, 0.04, pitD*0.28))
	mwcrAddTorus(parts.iron, hatchCenter.add(mwcrV3(0, 0.035, 0)), mwcrV3(0, 1, 0), 0.06, 0.014, 10, 5)

	// 2. Heavy bolted octagonal pedestal & vertical riveted steel standpipe.
	baseY := pitH
	pedH := h * 0.10
	mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, baseY, pivot.z), mwcrV3(pivot.x, baseY+pedH*0.4, pivot.z), colR*2.15, colR*2.05, 8, true, true)
	mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, baseY+pedH*0.4, pivot.z), mwcrV3(pivot.x, baseY+pedH, pivot.z), colR*1.80, colR*1.32, 12, true, true)
	mwcrAddBoltRing(parts.steel, mwcrV3(pivot.x, baseY+pedH*0.4, pivot.z), colR*1.86, colR*0.10, colR*0.15, 8)

	// Four triangular stiffening gusset ribs at pedestal base.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dir := mwcrV3(math.Cos(ang), 0, math.Sin(ang))
		side := mwcrV3(-math.Sin(ang), 0, math.Cos(ang))
		mwcrAddOrientedBox(parts.iron, mwcrV3(pivot.x, baseY+pedH*0.62, pivot.z).add(dir.mul(colR*1.35)), dir, mwcrV3(0, 1, 0), side, mwcrV3(colR*0.68, pedH*0.85, colR*0.16))
	}

	colY0 := baseY + pedH
	swivelY := h * 0.66
	mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, colY0, pivot.z), mwcrV3(pivot.x, swivelY, pivot.z), colR*1.12, colR*1.00, 16, true, true)

	// Riveted steel seam bands along standpipe.
	for _, frac := range []float64{0.25, 0.52, 0.78} {
		ry := colY0 + (swivelY-colY0)*frac
		mwcrAddCylinder(parts.steel, mwcrV3(pivot.x, ry-0.035, pivot.z), mwcrV3(pivot.x, ry+0.035, pivot.z), colR*1.18, colR*1.18, 16, true, true)
	}

	// Lower operating valve-rod box & lever on -X side.
	leverY := colY0 + (swivelY-colY0)*0.22
	mwcrAddBox(parts.iron, mwcrV3(pivot.x-colR*1.35, leverY, pivot.z), mwcrV3(colR*0.85, colR*1.1, colR*0.75))
	mwcrAddCylinder(parts.steel, mwcrV3(pivot.x-colR*1.45, leverY, pivot.z), mwcrV3(pivot.x-colR*1.45, swivelY-0.08, pivot.z), colR*0.11, colR*0.11, 8, true, true)
	mwcrAddHandwheel(parts.signal, parts.steel, mwcrV3(pivot.x-colR*1.92, leverY, pivot.z), mwcrV3(-1, 0, 0), colR*1.15, 5)

	// Heavy turntable collar housing.
	mwcrAddCylinder(parts.iron, mwcrV3(pivot.x, swivelY-0.10, pivot.z), mwcrV3(pivot.x, swivelY+0.18, pivot.z), colR*1.58, colR*1.50, 16, true, true)
	mwcrAddBoltRing(parts.steel, mwcrV3(pivot.x, swivelY+0.18, pivot.z), colR*1.34, colR*0.09, colR*0.14, 10)

	// 3. Swiveling Sheffield-style pivoting spout, rear counterweight, pull-rope wheel, target disc & top lantern.
	rot := func(p mwcrVec3) mwcrVec3 { return mwcrRotateY(p, pivot, swingRad) }
	rotDir := func(dir mwcrVec3) mwcrVec3 { return mwcrRotateDirY(dir, swingRad) }

	// Swivel elbow casting.
	elbowCenter := mwcrV3(pivot.x, swivelY+colR*1.25, pivot.z)
	mwcrAddSphere(parts.iron, rot(elbowCenter), colR*1.25, colR*1.25, colR*1.25, 10, 14)

	// Pivoting tapered steel delivery spout extending along +Z with slight downward pitch.
	spoutLen := d * 0.72
	spoutStart := mwcrV3(pivot.x, elbowCenter.y, pivot.z+colR*0.55)
	spoutEnd := mwcrV3(pivot.x, elbowCenter.y-h*0.055, pivot.z+spoutLen)
	mwcrAddCylinder(parts.iron, rot(spoutStart), rot(spoutEnd), colR*0.96, colR*0.66, 16, true, true)
	// Reinforcing bands on spout.
	for _, frac := range []float64{0.35, 0.72} {
		bp := mwcrV3(
			spoutStart.x+(spoutEnd.x-spoutStart.x)*frac,
			spoutStart.y+(spoutEnd.y-spoutStart.y)*frac,
			spoutStart.z+(spoutEnd.z-spoutStart.z)*frac,
		)
		bp2 := mwcrV3(
			spoutStart.x+(spoutEnd.x-spoutStart.x)*(frac+0.04),
			spoutStart.y+(spoutEnd.y-spoutStart.y)*(frac+0.04),
			spoutStart.z+(spoutEnd.z-spoutStart.z)*(frac+0.04),
		)
		rBand := colR * (0.96 - 0.30*frac) * 1.12
		mwcrAddCylinder(parts.steel, rot(bp), rot(bp2), rBand, rBand, 14, true, true)
	}

	// Curved downward steel discharge nozzle + short heavy canvas/rubber drip cuff.
	nozMid := mwcrV3(pivot.x, spoutEnd.y-h*0.04, spoutEnd.z+colR*0.55)
	nozBot := mwcrV3(pivot.x, spoutEnd.y-h*0.14, spoutEnd.z+colR*0.72)
	mwcrAddTube(parts.iron, []mwcrVec3{rot(spoutEnd), rot(nozMid), rot(nozBot)}, []float64{colR * 0.66, colR * 0.62, colR * 0.58}, 14, true, true)
	cuffBot := mwcrV3(pivot.x+rng.rangef(-0.03, 0.03), nozBot.y-h*0.10, nozBot.z+rng.rangef(-0.02, 0.03))
	mwcrAddCylinder(parts.canvas, rot(nozBot), rot(cuffBot), colR*0.60, colR*0.54, 14, true, true)
	mwcrAddTorus(parts.steel, rot(nozBot), mwcrV3(0, 1, 0), colR*0.62, colR*0.07, 14, 6)

	// Rear counterweight lever arms extending along -Z with stacked cast-iron discs.
	cwLen := d * 0.34
	cwZ := pivot.z - cwLen
	cwY := elbowCenter.y + h*0.035
	for _, xSign := range []float64{-1, 1} {
		xOff := xSign * colR * 0.82
		mwcrAddCylinder(parts.steel, rot(mwcrV3(pivot.x+xOff, elbowCenter.y, pivot.z-colR*0.4)), rot(mwcrV3(pivot.x+xOff, cwY, cwZ)), colR*0.14, colR*0.14, 8, true, true)
	}
	// Counterweight axle bar & stacked iron weight discs.
	mwcrAddCylinder(parts.steel, rot(mwcrV3(pivot.x-colR*1.1, cwY, cwZ)), rot(mwcrV3(pivot.x+colR*1.1, cwY, cwZ)), colR*0.12, colR*0.12, 8, true, true)
	for _, xOff := range []float64{-0.65, -0.22, 0.22, 0.65} {
		p0 := rot(mwcrV3(pivot.x+colR*(xOff-0.14), cwY, cwZ))
		p1 := rot(mwcrV3(pivot.x+colR*(xOff+0.14), cwY, cwZ))
		mwcrAddCylinder(parts.iron, p0, p1, colR*1.05, colR*1.05, 14, true, true)
	}

	// Overhead A-frame yoke & pull-rope pulley wheel.
	yokeTopY := elbowCenter.y + h*0.14
	for _, xSign := range []float64{-1, 1} {
		mwcrAddCylinder(parts.iron,
			rot(mwcrV3(pivot.x+xSign*colR*0.95, elbowCenter.y+colR*0.2, pivot.z)),
			rot(mwcrV3(pivot.x+xSign*colR*0.32, yokeTopY, pivot.z)),
			colR*0.15, colR*0.12, 8, true, true)
	}
	pulleyCenter := rot(mwcrV3(pivot.x, yokeTopY, pivot.z))
	pulleyR := math.Max(0.14, colR*0.95)
	mwcrAddTorus(parts.steel, pulleyCenter, rotDir(mwcrV3(1, 0, 0)), pulleyR, colR*0.13, 18, 6)
	mwcrAddCylinder(parts.iron,
		rot(mwcrV3(pivot.x-colR*0.42, yokeTopY, pivot.z)),
		rot(mwcrV3(pivot.x+colR*0.42, yokeTopY, pivot.z)),
		colR*0.14, colR*0.14, 8, true, true)

	// Pull-cable from spout tip over pulley wheel and hanging down with pull-ring.
	cableSpout := rot(mwcrV3(pivot.x, spoutEnd.y+colR*0.72, spoutEnd.z-colR*0.3))
	cableTop := rot(mwcrV3(pivot.x, yokeTopY+pulleyR*0.85, pivot.z+pulleyR*0.2))
	cableBack := rot(mwcrV3(pivot.x, yokeTopY+pulleyR*0.5, pivot.z-pulleyR*0.85))
	cableHang := rot(mwcrV3(pivot.x, colY0+(swivelY-colY0)*0.40, pivot.z-pulleyR*1.05))
	mwcrAddCylinder(parts.steel, cableSpout, cableTop, colR*0.06, colR*0.06, 6, false, false)
	mwcrAddChain(parts.steel, []mwcrVec3{cableBack, cableHang}, colR*0.12, colR*0.04)
	mwcrAddTorus(parts.signal, cableHang.add(mwcrV3(0, -colR*0.42, 0)), rotDir(mwcrV3(0, 0, 1)), colR*0.36, colR*0.07, 12, 5)

	// Red-and-white circular railway target disc on vertical mast above yoke.
	mastTopY := h * 0.90
	mwcrAddCylinder(parts.iron, rot(mwcrV3(pivot.x, yokeTopY, pivot.z)), rot(mwcrV3(pivot.x, mastTopY, pivot.z)), colR*0.20, colR*0.16, 10, true, true)
	targetR := math.Max(0.22, math.Min(w*0.15, h*0.085))
	targetCenter := rot(mwcrV3(pivot.x, yokeTopY+(mastTopY-yokeTopY)*0.54, pivot.z))
	tRight := rotDir(mwcrV3(1, 0, 0))
	tUp := mwcrV3(0, 1, 0)
	tFwd := rotDir(mwcrV3(0, 0, 1))
	tThick := 0.032
	// Alternating red and white quadrants.
	mwcrAddDiscSector(parts.signal, targetCenter, tRight, tUp, tFwd, targetR, tThick, 0, math.Pi*0.5, 8)
	mwcrAddDiscSector(parts.white, targetCenter, tRight, tUp, tFwd, targetR, tThick, math.Pi*0.5, math.Pi, 8)
	mwcrAddDiscSector(parts.signal, targetCenter, tRight, tUp, tFwd, targetR, tThick, math.Pi, math.Pi*1.5, 8)
	mwcrAddDiscSector(parts.white, targetCenter, tRight, tUp, tFwd, targetR, tThick, math.Pi*1.5, math.Pi*2.0, 8)
	mwcrAddTorus(parts.iron, targetCenter, tFwd, targetR, 0.024, 20, 6)

	// Top signal lantern sitting at mastTopY up to h.
	lanternH := h - mastTopY
	lanternR := math.Max(0.11, colR*0.62)
	mwcrAddLantern(parts.iron, parts.steel, parts.signal, parts.emissive, rot(mwcrV3(pivot.x, mastTopY, pivot.z)), lanternR, lanternH)
}

// mwcrBuildDepot builds Style 3: Elevated riveted steel cylindrical trackside booster tank
// on four braced steel legs with hinged counterweighted spout chute, access ladder, and roof lantern.
func mwcrBuildDepot(parts *mwcrParts, opts mwcrOptions, rng *mwcrRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	swingRad := opts.Swing * math.Pi / 180.0

	tankR := math.Min(w*0.42, d*0.36)
	tankR = math.Max(0.55, tankR)
	tankCenterZ := -d * 0.14
	towerH := h * 0.46
	tankH := h * 0.34
	roofH := h * 0.12

	// 1. Four reinforced concrete pier footings + central drain splash pad grounded at y=0.
	legSpread := tankR * 0.82
	pierW := math.Max(0.28, tankR*0.34)
	pierH := math.Max(0.16, h*0.042)
	legR := math.Max(0.065, tankR*0.085)

	legBasePts := make([]mwcrVec3, 4)
	legTopPts := make([]mwcrVec3, 4)
	for i := 0; i < 4; i++ {
		sx := -1.0
		if i == 1 || i == 2 {
			sx = 1.0
		}
		sz := -1.0
		if i >= 2 {
			sz = 1.0
		}
		bx := sx * legSpread
		bz := tankCenterZ + sz*legSpread
		tx := sx * legSpread * 0.86
		tz := tankCenterZ + sz*legSpread*0.86
		mwcrAddBox(parts.concrete, mwcrV3(bx, pierH*0.5, bz), mwcrV3(pierW, pierH, pierW))
		mwcrAddBox(parts.steel, mwcrV3(bx, pierH+0.02, bz), mwcrV3(pierW*0.72, 0.04, pierW*0.72))
		legBasePts[i] = mwcrV3(bx, pierH+0.04, bz)
		legTopPts[i] = mwcrV3(tx, towerH, tz)
		// Battered square/octagonal steel leg.
		mwcrAddCylinder(parts.iron, legBasePts[i], legTopPts[i], legR*1.12, legR*0.95, 8, true, true)
	}

	// Concrete splash pad under spout zone.
	padW := w * 0.62
	padD := d * 0.34
	mwcrAddBox(parts.concrete, mwcrV3(0, pierH*0.32, tankCenterZ+tankR+padD*0.35), mwcrV3(padW, pierH*0.64, padD))

	// Horizontal perimeter tie-beams and X-bracing diagonal struts on all four bays.
	midFrac := 0.50
	braceR := legR * 0.42
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		b0, b1 := legBasePts[i], legBasePts[j]
		t0, t1 := legTopPts[i], legTopPts[j]
		m0 := b0.add(t0.sub(b0).mul(midFrac))
		m1 := b1.add(t1.sub(b1).mul(midFrac))
		// Mid & top horizontal girders.
		mwcrAddCylinder(parts.iron, m0, m1, braceR*1.3, braceR*1.3, 6, true, true)
		mwcrAddCylinder(parts.iron, t0, t1, braceR*1.5, braceR*1.5, 6, true, true)
		// Lower bay X-bracing.
		mwcrAddCylinder(parts.steel, b0, m1, braceR*0.85, braceR*0.85, 6, false, false)
		mwcrAddCylinder(parts.steel, b1, m0, braceR*0.85, braceR*0.85, 6, false, false)
		// Upper bay X-bracing.
		mwcrAddCylinder(parts.steel, m0, t1, braceR*0.85, braceR*0.85, 6, false, false)
		mwcrAddCylinder(parts.steel, m1, t0, braceR*0.85, braceR*0.85, 6, false, false)
	}

	// Central insulated frost-box riser pipe from ground to tank belly.
	riserR := tankR * 0.24
	mwcrAddCylinder(parts.iron, mwcrV3(0, 0, tankCenterZ), mwcrV3(0, towerH+0.08, tankCenterZ), riserR, riserR, 12, true, true)
	mwcrAddCylinder(parts.concrete, mwcrV3(0, 0, tankCenterZ), mwcrV3(0, pierH*0.85, tankCenterZ), riserR*1.55, riserR*1.45, 12, true, true)

	// 2. Elevated riveted steel cylindrical tank + conical roof + catwalk rim.
	tankY0 := towerH
	tankY1 := towerH + tankH
	// Tank support ring deck & conical dish underside.
	mwcrAddCylinder(parts.iron, mwcrV3(0, tankY0-0.12, tankCenterZ), mwcrV3(0, tankY0, tankCenterZ), tankR*0.88, tankR*1.04, 20, true, true)
	// Main cylindrical tank wall.
	mwcrAddCylinder(parts.iron, mwcrV3(0, tankY0, tankCenterZ), mwcrV3(0, tankY1, tankCenterZ), tankR, tankR, 24, true, true)
	// Riveted circumferential steel hoop bands.
	for _, frac := range []float64{0.12, 0.38, 0.65, 0.90} {
		hy := tankY0 + tankH*frac
		mwcrAddTorus(parts.steel, mwcrV3(0, hy, tankCenterZ), mwcrV3(0, 1, 0), tankR*1.01, tankR*0.028, 24, 6)
	}

	// Upper catwalk rim & safety handrail posts.
	walkR := tankR * 1.14
	mwcrAddCylinder(parts.steel, mwcrV3(0, tankY0-0.02, tankCenterZ), mwcrV3(0, tankY0+0.04, tankCenterZ), walkR, walkR, 24, true, true)
	mwcrAddTorus(parts.steel, mwcrV3(0, tankY0+0.42, tankCenterZ), mwcrV3(0, 1, 0), walkR*0.98, 0.020, 24, 6)
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2 * math.Pi
		px := math.Cos(ang) * walkR * 0.98
		pz := tankCenterZ + math.Sin(ang)*walkR*0.98
		mwcrAddCylinder(parts.steel, mwcrV3(px, tankY0+0.02, pz), mwcrV3(px, tankY0+0.44, pz), 0.020, 0.020, 6, true, true)
	}

	// Conical riveted steel roof & top signal lantern cupola.
	roofTopY := tankY1 + roofH
	mwcrAddCylinder(parts.iron, mwcrV3(0, tankY1, tankCenterZ), mwcrV3(0, roofTopY, tankCenterZ), tankR*1.08, tankR*0.18, 24, true, true)
	lanternH := math.Max(0.28, h-roofTopY)
	mwcrAddLantern(parts.iron, parts.steel, parts.signal, parts.emissive, mwcrV3(0, roofTopY, tankCenterZ), math.Max(0.11, tankR*0.14), lanternH)

	// Water-level gauge board on +X/+Z tank wall.
	gaugeAng := math.Pi * 0.28
	gDir := mwcrV3(math.Cos(gaugeAng), 0, math.Sin(gaugeAng))
	gSide := mwcrV3(-math.Sin(gaugeAng), 0, math.Cos(gaugeAng))
	gPos := mwcrV3(0, tankY0+tankH*0.5, tankCenterZ).add(gDir.mul(tankR + 0.03))
	mwcrAddOrientedBox(parts.white, gPos, gSide, mwcrV3(0, 1, 0), gDir, mwcrV3(tankR*0.20, tankH*0.82, 0.03))
	// Red sliding float indicator marker.
	floatFrac := rng.rangef(0.35, 0.75)
	fPos := mwcrV3(0, tankY0+tankH*floatFrac, tankCenterZ).add(gDir.mul(tankR + 0.055))
	mwcrAddOrientedBox(parts.signal, fPos, gSide, mwcrV3(0, 1, 0), gDir, mwcrV3(tankR*0.24, tankH*0.09, 0.035))

	// 3. Side steel access ladder on -X side from ground to tank rim.
	ladX := -tankR * 1.12
	ladW := math.Max(0.32, tankR*0.36)
	ladTopY := tankY1 + 0.25
	for _, zSign := range []float64{-0.5, 0.5} {
		rz := tankCenterZ + zSign*ladW
		mwcrAddCylinder(parts.steel, mwcrV3(ladX, 0, rz), mwcrV3(ladX, ladTopY, rz), 0.024, 0.024, 6, true, true)
		// Standoff brackets into tank/tower.
		for _, by := range []float64{towerH * 0.5, towerH, tankY0 + tankH*0.65} {
			mwcrAddCylinder(parts.steel, mwcrV3(ladX, by, rz), mwcrV3(ladX+tankR*0.22, by, rz), 0.018, 0.018, 6, false, false)
		}
	}
	nRungs := int(math.Max(8, math.Round(ladTopY/0.32)))
	for i := 1; i < nRungs; i++ {
		ry := float64(i) * (ladTopY / float64(nRungs))
		mwcrAddCylinder(parts.steel, mwcrV3(ladX, ry, tankCenterZ-ladW*0.5), mwcrV3(ladX, ry, tankCenterZ+ladW*0.5), 0.016, 0.016, 6, false, false)
	}

	// 4. Hinged counterweighted spout chute & pulleys on track-facing (+Z) side (rotates by swing).
	spoutPivot := mwcrV3(0, tankY0+tankH*0.18, tankCenterZ+tankR*0.96)
	rot := func(p mwcrVec3) mwcrVec3 { return mwcrRotateY(p, spoutPivot, swingRad) }
	rotDir := func(dir mwcrVec3) mwcrVec3 { return mwcrRotateDirY(dir, swingRad) }

	// Outlet swivel valve collar on tank wall.
	mwcrAddCylinder(parts.iron,
		mwcrV3(0, spoutPivot.y, tankCenterZ+tankR*0.75),
		mwcrV3(0, spoutPivot.y, spoutPivot.z+0.12),
		tankR*0.22, tankR*0.20, 12, true, true)

	// Tapered hinged steel spout chute extending forward along +Z and angled downward.
	chuteLen := d * 0.48
	chuteStart := mwcrV3(0, spoutPivot.y, spoutPivot.z+0.08)
	chuteEnd := mwcrV3(0, spoutPivot.y-h*0.14, spoutPivot.z+chuteLen)
	mwcrAddCylinder(parts.steel, rot(chuteStart), rot(chuteEnd), tankR*0.17, tankR*0.12, 14, true, true)
	// Red-painted hinged cuff & canvas nozzle sock at spout end.
	mwcrAddCylinder(parts.signal, rot(chuteStart), rot(chuteStart.add(chuteEnd.sub(chuteStart).mul(0.18))), tankR*0.19, tankR*0.18, 14, true, true)
	sockEnd := mwcrV3(rng.rangef(-0.03, 0.03), chuteEnd.y-h*0.12, chuteEnd.z+0.05)
	mwcrAddCylinder(parts.canvas, rot(chuteEnd), rot(sockEnd), tankR*0.13, tankR*0.11, 12, true, true)

	// Twin overhead pulley brackets, sheaves, suspension chains & hanging cylindrical counterweights.
	pulleyY := tankY1 - tankH*0.12
	for _, xSign := range []float64{-1, 1} {
		px := xSign * tankR * 0.36
		pBase := mwcrV3(px, pulleyY, tankCenterZ+tankR*0.94)
		pTip := mwcrV3(px, pulleyY, spoutPivot.z+chuteLen*0.36)
		mwcrAddCylinder(parts.iron, rot(pBase), rot(pTip), 0.035, 0.030, 8, true, true)
		mwcrAddTorus(parts.steel, rot(pTip), rotDir(mwcrV3(1, 0, 0)), 0.11, 0.025, 14, 6)

		// Suspension chain from pulley sheave to spout tip.
		chuteHook := mwcrV3(xSign*tankR*0.13, chuteEnd.y+0.05, chuteEnd.z-0.06)
		mwcrAddChain(parts.steel, []mwcrVec3{rot(pTip.add(mwcrV3(0, 0.08, 0))), rot(chuteHook)}, 0.028, 0.009)

		// Counterweight cable & cylindrical cast-iron counterweight hanging along tank side.
		cwTop := mwcrV3(px, pulleyY-0.10, tankCenterZ+tankR*1.04)
		cwWeightTop := mwcrV3(px, tankY0+tankH*0.34, tankCenterZ+tankR*1.04)
		cwWeightBot := mwcrV3(px, tankY0+tankH*0.08, tankCenterZ+tankR*1.04)
		mwcrAddCylinder(parts.steel, rot(cwTop), rot(cwWeightTop), 0.012, 0.012, 6, false, false)
		mwcrAddCylinder(parts.iron, rot(cwWeightBot), rot(cwWeightTop), tankR*0.095, tankR*0.095, 10, true, true)
	}
}

func mwcrMaterialsForStyle(style string, lit bool) (iron, steel, canvas, concrete, signal, white, emissive scenemodel.Material) {
	ironColor := math3d.Vec4{X: 0.12, Y: 0.21, Z: 0.16, W: 1} // dark British railway green cast iron
	ironRough := float32(0.46)
	ironMetal := float32(0.74)
	emColor := math3d.Vec4{X: 1.0, Y: 0.42, Z: 0.10, W: 1}
	emVec := math3d.Vec3{X: 2.2, Y: 0.72, Z: 0.14}

	switch style {
	case "american":
		ironColor = math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.19, W: 1} // dark charcoal iron
		ironRough = 0.48
		ironMetal = 0.78
		emColor = math3d.Vec4{X: 1.0, Y: 0.75, Z: 0.28, W: 1}
		emVec = math3d.Vec3{X: 2.4, Y: 1.55, Z: 0.45}
	case "depot":
		ironColor = math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.24, W: 1} // riveted industrial steel
		ironRough = 0.50
		ironMetal = 0.80
		emColor = math3d.Vec4{X: 1.0, Y: 0.75, Z: 0.28, W: 1}
		emVec = math3d.Vec3{X: 2.4, Y: 1.55, Z: 0.45}
	}

	if !lit {
		emColor = math3d.Vec4{X: 0.22, Y: 0.21, Z: 0.20, W: 1}
		emVec = math3d.Vec3{X: 0, Y: 0, Z: 0}
	}

	iron = scenemodel.Material{
		Name:      "watercrane_iron",
		BaseColor: ironColor,
		Metallic:  ironMetal,
		Roughness: ironRough,
	}
	steel = scenemodel.Material{
		Name:      "watercrane_steel",
		BaseColor: math3d.Vec4{X: 0.54, Y: 0.57, Z: 0.60, W: 1},
		Metallic:  0.88,
		Roughness: 0.34,
	}
	canvas = scenemodel.Material{
		Name:      "watercrane_canvas",
		BaseColor: math3d.Vec4{X: 0.55, Y: 0.49, Z: 0.40, W: 1},
		Metallic:  0.0,
		Roughness: 0.88,
	}
	concrete = scenemodel.Material{
		Name:      "watercrane_concrete",
		BaseColor: math3d.Vec4{X: 0.44, Y: 0.43, Z: 0.40, W: 1},
		Metallic:  0.04,
		Roughness: 0.86,
	}
	signal = scenemodel.Material{
		Name:      "watercrane_signal",
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.16, Z: 0.13, W: 1},
		Metallic:  0.16,
		Roughness: 0.42,
	}
	white = scenemodel.Material{
		Name:      "watercrane_white",
		BaseColor: math3d.Vec4{X: 0.89, Y: 0.88, Z: 0.84, W: 1},
		Metallic:  0.08,
		Roughness: 0.36,
	}
	emissive = scenemodel.Material{
		Name:      "watercrane_emissive",
		BaseColor: emColor,
		Emissive:  emVec,
		Metallic:  0.05,
		Roughness: 0.28,
	}
	return
}

func mwcrGroundParts(parts *mwcrParts) {
	minY := math.Inf(1)
	for _, sub := range parts.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, sub := range parts.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

func mwcrBuildScene(opts mwcrOptions) (*scenemodel.Built, mwcrReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mwcrDefaultStyle
	}
	if !mwcrValidStyle(style) {
		return nil, mwcrReport{}, fmt.Errorf("gen mesh watercrane: invalid style %q", opts.Style)
	}
	if !mwcrIsFinite(opts.Width) || opts.Width <= 0 {
		return nil, mwcrReport{}, fmt.Errorf("gen mesh watercrane: width must be > 0, got %v", opts.Width)
	}
	if !mwcrIsFinite(opts.Depth) || opts.Depth <= 0 {
		return nil, mwcrReport{}, fmt.Errorf("gen mesh watercrane: depth must be > 0, got %v", opts.Depth)
	}
	if !mwcrIsFinite(opts.Height) || opts.Height <= 0 {
		return nil, mwcrReport{}, fmt.Errorf("gen mesh watercrane: height must be > 0, got %v", opts.Height)
	}
	if !mwcrIsFinite(opts.Swing) {
		return nil, mwcrReport{}, fmt.Errorf("gen mesh watercrane: swing must be finite, got %v", opts.Swing)
	}

	parts := mwcrNewParts()
	rng := mwcrNewRNG(opts.Seed)

	switch style {
	case "column":
		mwcrBuildColumn(parts, opts, rng)
	case "american":
		mwcrBuildAmerican(parts, opts, rng)
	case "depot":
		mwcrBuildDepot(parts, opts, rng)
	}

	mwcrGroundParts(parts)

	mIron, mSteel, mCanvas, mConcrete, mSignal, mWhite, mEmissive := mwcrMaterialsForStyle(style, opts.Lit)
	matDefs := []struct {
		sub *mwcrSubmesh
		mat scenemodel.Material
	}{
		{parts.iron, mIron},
		{parts.steel, mSteel},
		{parts.canvas, mCanvas},
		{parts.concrete, mConcrete},
		{parts.signal, mSignal},
		{parts.white, mWhite},
		{parts.emissive, mEmissive},
	}

	modelParts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(modelParts))
		modelParts = append(modelParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("water_crane")
	if err := root.AddChild(node); err != nil {
		return nil, mwcrReport{}, fmt.Errorf("gen mesh watercrane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"water_crane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "water_crane",
			Parts:  modelParts,
		}},
		Meshes:    len(modelParts),
		Materials: len(modelParts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range modelParts {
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

	rep := mwcrReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Swing:     opts.Swing,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(modelParts),
		Materials: matNames,
		BoundsMin: mwcrCleanVec3(bMin),
		BoundsMax: mwcrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwcrWriteGLB(outPath string, opts mwcrOptions) (mwcrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwcrReport{}, errors.New("gen mesh watercrane: output path is required")
	}
	built, rep, err := mwcrBuildScene(opts)
	if err != nil {
		return mwcrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwcrReport{}, fmt.Errorf("gen mesh watercrane: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwcrReport{}, fmt.Errorf("gen mesh watercrane: mkdir: %w", err)
	}
	if err := mwcrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwcrReport{}, fmt.Errorf("gen mesh watercrane: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwcrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwcrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwcrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwcrCleanZero(v[0]), mwcrCleanZero(v[1]), mwcrCleanZero(v[2])}
}

func mwcrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwatercrane-*.tmp")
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
