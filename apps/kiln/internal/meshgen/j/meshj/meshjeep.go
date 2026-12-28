package meshj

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshjeepCommand = &clikit.Command{
	Name:    "meshjeep",
	Summary: "Generate a procedural off-road jeep GLB (military Willys, lifted trail 4x4, or safari canopy)",
	Define:  mjeepDefine,
}

const (
	mjeepStyleMilitary = "military"
	mjeepStyleTrail    = "trail"
	mjeepStyleSafari   = "safari"

	mjeepDefaultStyle = mjeepStyleMilitary
	mjeepDefaultSeed  = int64(1)

	mjeepMinWidth  = 0.8
	mjeepMaxWidth  = 6.0
	mjeepMinDepth  = 1.5
	mjeepMaxDepth  = 10.0
	mjeepMinHeight = 0.8
	mjeepMaxHeight = 5.0
	mjeepEps       = 1e-12
)

type mjeepOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Top    bool
	Lit    bool
	Seed   int64
}

type mjeepReport struct {
	Output      string         `json:"output,omitempty"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Top         bool           `json:"top"`
	Lit         bool           `json:"lit"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mjeepResult struct {
	clikit.Result
	mjeepReport
}

func mjeepDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		top     bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mjeepDefaultStyle, "jeep `style`: military (WWII Willys MB), trail (lifted 4x4 Wrangler), or safari (open-air wildlife canopy)")
	fs.Float64Var(&width, "width", 0, "target width in `meters` (0 uses style default; range [0.8, 6.0])")
	fs.Float64Var(&depth, "depth", 0, "target length/depth in `meters` (0 uses style default; range [1.5, 10.0])")
	fs.Float64Var(&height, "height", 0, "target height in `meters` (0 uses style default; range [0.8, 5.0])")
	fs.BoolVar(&top, "top", true, "include canvas canopy roof or roll-cage soft top")
	fs.BoolVar(&lit, "lit", true, "enable glowing twin round headlamps, off-road lightbar, and red taillights")
	fs.Int64Var(&seed, "seed", mjeepDefaultSeed, "deterministic PRNG `seed` for wheel rotation and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh jeep takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh jeep needs -o <output.glb>")
		}

		opts := mjeepOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Top:    top,
			Lit:    lit,
			Seed:   seed,
		}
		norm, err := mjeepNormalizeOptions(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := mjeepWriteGLB(outPath, norm)
		if err != nil {
			return err
		}

		doc := mjeepResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshjeep"},
			mjeepReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, top=%t, lit=%t, seed=%d, %d verts, %d tris, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Top, rep.Lit, rep.Seed,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mjeepNormalizeOptions(opts mjeepOptions) (mjeepOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mjeepDefaultStyle
	}
	switch style {
	case mjeepStyleMilitary, mjeepStyleTrail, mjeepStyleSafari:
	default:
		return mjeepOptions{}, fmt.Errorf("-style must be military, trail, or safari, got %q", opts.Style)
	}

	if err := mjeepCheckDim("width", opts.Width, mjeepMinWidth, mjeepMaxWidth); err != nil {
		return mjeepOptions{}, err
	}
	if err := mjeepCheckDim("depth", opts.Depth, mjeepMinDepth, mjeepMaxDepth); err != nil {
		return mjeepOptions{}, err
	}
	if err := mjeepCheckDim("height", opts.Height, mjeepMinHeight, mjeepMaxHeight); err != nil {
		return mjeepOptions{}, err
	}

	return mjeepOptions{
		Style:  style,
		Width:  opts.Width,
		Depth:  opts.Depth,
		Height: opts.Height,
		Top:    opts.Top,
		Lit:    opts.Lit,
		Seed:   opts.Seed,
	}, nil
}

func mjeepCheckDim(name string, v, minV, maxV float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("-%s must be finite, got %v", name, v)
	}
	if v == 0 {
		return nil
	}
	if v < minV || v > maxV {
		return fmt.Errorf("-%s must be 0 or in [%g, %g], got %v", name, minV, maxV, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mjeepRNG struct {
	state uint64
}

func mjeepNewRNG(seed int64) *mjeepRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mjeepRNG{state: s}
}

func (r *mjeepRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mjeepRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mjeepRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Geometry Accumulator
// -----------------------------------------------------------------------------

type mjeepMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mjeepMatSpec struct {
	name        string
	color       math3d.Vec4
	emissive    math3d.Vec3
	metallic    float32
	roughness   float32
	clearcoat   float32
	ior         float32
	alphaMode   render3d.AlphaMode
	doubleSided bool
	mesh        *mjeepMesh
}

func mjeepV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mjeepV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mjeepNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < mjeepEps {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mjeepCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mjeepUnit(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < mjeepEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func (m *mjeepMesh) addVert(p, n math3d.Vec3, u, v float64) uint32 {
	id := uint32(len(m.pos))
	m.pos = append(m.pos, p)
	m.nrm = append(m.nrm, n)
	m.uv = append(m.uv, mjeepV2(u, v))
	return id
}

func (m *mjeepMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mjeepMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

func (m *mjeepMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= mjeepEps || sy <= mjeepEps || sz <= mjeepEps {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n    math3d.Vec3
		p    [4][3]float64
		u, v float64
	}{
		// +Z front
		{mjeepV3(0, 0, 1), [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, sx, sy},
		// -Z back
		{mjeepV3(0, 0, -1), [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, sx, sy},
		// +X right
		{mjeepV3(1, 0, 0), [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, sz, sy},
		// -X left
		{mjeepV3(-1, 0, 0), [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, sz, sy},
		// +Y top
		{mjeepV3(0, 1, 0), [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, sx, sz},
		// -Y bottom
		{mjeepV3(0, -1, 0), [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, sx, sz},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			ids[i] = m.addVert(
				mjeepV3(cx+f.p[i][0], cy+f.p[i][1], cz+f.p[i][2]),
				f.n,
				uvs[i][0]*f.u,
				uvs[i][1]*f.v,
			)
		}
		m.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (m *mjeepMesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	start := len(m.pos)
	m.addBox(0, 0, 0, sx, sy, sz)
	cxR, sxR := math.Cos(rx), math.Sin(rx)
	cyR, syR := math.Cos(ry), math.Sin(ry)
	czR, szR := math.Cos(rz), math.Sin(rz)
	rot := func(v math3d.Vec3) math3d.Vec3 {
		x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
		y1 := y*cxR - z*sxR
		z1 := y*sxR + z*cxR
		x2 := x*cyR + z1*syR
		z2 := -x*syR + z1*cyR
		x3 := x2*czR - y1*szR
		y3 := x2*szR + y1*czR
		return mjeepV3(x3, y3, z2)
	}
	for i := start; i < len(m.pos); i++ {
		p := rot(m.pos[i])
		m.pos[i] = math3d.Vec3{X: p.X + float32(cx), Y: p.Y + float32(cy), Z: p.Z + float32(cz)}
		n := rot(m.nrm[i])
		m.nrm[i] = mjeepNorm3(float64(n.X), float64(n.Y), float64(n.Z))
	}
}

// addTaperedBox adds a box whose +Z (front) width/height can differ from its -Z (back) width/height.
func (m *mjeepMesh) addTaperedBox(cx, cy, cz, wBack, hBack, wFront, hFront, length float64) {
	hz := length * 0.5
	wb, hb := wBack*0.5, hBack*0.5
	wf, hf := wFront*0.5, hFront*0.5

	// 8 corners: b = back (-Z), f = front (+Z)
	bBL := [3]float64{cx - wb, cy - hb, cz - hz}
	bBR := [3]float64{cx + wb, cy - hb, cz - hz}
	bTR := [3]float64{cx + wb, cy + hb, cz - hz}
	bTL := [3]float64{cx - wb, cy + hb, cz - hz}

	fBL := [3]float64{cx - wf, cy - hf, cz + hz}
	fBR := [3]float64{cx + wf, cy - hf, cz + hz}
	fTR := [3]float64{cx + wf, cy + hf, cz + hz}
	fTL := [3]float64{cx - wf, cy + hf, cz + hz}

	addFace := func(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
		nc := mjeepCross(e1, e2)
		n := mjeepNorm3(nc[0], nc[1], nc[2])
		i0 := m.addVert(mjeepV3(p0[0], p0[1], p0[2]), n, 0, 0)
		i1 := m.addVert(mjeepV3(p1[0], p1[1], p1[2]), n, uScale, 0)
		i2 := m.addVert(mjeepV3(p2[0], p2[1], p2[2]), n, uScale, vScale)
		i3 := m.addVert(mjeepV3(p3[0], p3[1], p3[2]), n, 0, vScale)
		m.addQuad(i0, i1, i2, i3)
	}

	addFace(fBL, fBR, fTR, fTL, wFront, hFront) // +Z front
	addFace(bBR, bBL, bTL, bTR, wBack, hBack)   // -Z back
	addFace(fBR, bBR, bTR, fTR, length, hBack)  // +X right
	addFace(bBL, fBL, fTL, bTL, length, hBack)  // -X left
	addFace(fTL, fTR, bTR, bTL, wBack, length)  // +Y top
	addFace(bBL, bBR, fBR, fBL, wBack, length)  // -Y bottom
}

// addCylinder adds a frustum/cylinder between p0 and p1 with radii r0 and r1.
func (m *mjeepMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < mjeepEps {
		return
	}
	up := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(up[1]) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mjeepUnit(mjeepCross(ref, up))
	vAxis := mjeepUnit(mjeepCross(up, uAxis))

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := uAxis[0]*ca + vAxis[0]*sa
		ry := uAxis[1]*ca + vAxis[1]*sa
		rz := uAxis[2]*ca + vAxis[2]*sa
		n := mjeepNorm3(rx+up[0]*slope, ry+up[1]*slope, rz+up[2]*slope)
		ring0[i] = m.addVert(mjeepV3(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0), n, t, 0)
		ring1[i] = m.addVert(mjeepV3(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1), n, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > mjeepEps {
		n0 := mjeepNorm3(-up[0], -up[1], -up[2])
		center := m.addVert(mjeepV3(p0[0], p0[1], p0[2]), n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uAxis[0]*ca + vAxis[0]*sa
			ry := uAxis[1]*ca + vAxis[1]*sa
			rz := uAxis[2]*ca + vAxis[2]*sa
			capVerts[i] = m.addVert(mjeepV3(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > mjeepEps {
		n1 := mjeepNorm3(up[0], up[1], up[2])
		center := m.addVert(mjeepV3(p1[0], p1[1], p1[2]), n1, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uAxis[0]*ca + vAxis[0]*sa
			ry := uAxis[1]*ca + vAxis[1]*sa
			rz := uAxis[2]*ca + vAxis[2]*sa
			capVerts[i] = m.addVert(mjeepV3(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capVerts[i], capVerts[i+1])
		}
	}
}

// addTube sweeps a circular cross-section along pts with constant radius r using parallel transport.
func (m *mjeepMesh) addTube(pts [][3]float64, r float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || r <= mjeepEps || segs < 4 {
		return
	}
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		var d [3]float64
		if i == 0 {
			d = [3]float64{pts[1][0] - pts[0][0], pts[1][1] - pts[0][1], pts[1][2] - pts[0][2]}
		} else if i == nPts-1 {
			d = [3]float64{pts[i][0] - pts[i-1][0], pts[i][1] - pts[i-1][1], pts[i][2] - pts[i-1][2]}
		} else {
			d = [3]float64{pts[i+1][0] - pts[i-1][0], pts[i+1][1] - pts[i-1][1], pts[i+1][2] - pts[i-1][2]}
		}
		tangents[i] = mjeepUnit(d)
	}

	ref := [3]float64{0, 1, 0}
	if math.Abs(tangents[0][1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uVec := mjeepUnit(mjeepCross(ref, tangents[0]))
	vVec := mjeepUnit(mjeepCross(tangents[0], uVec))

	rings := make([][]uint32, nPts)
	arcLen := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			dx := pts[i][0] - pts[i-1][0]
			dy := pts[i][1] - pts[i-1][1]
			dz := pts[i][2] - pts[i-1][2]
			arcLen += math.Sqrt(dx*dx + dy*dy + dz*dz)
			dot := uVec[0]*tangents[i][0] + uVec[1]*tangents[i][1] + uVec[2]*tangents[i][2]
			uVec = mjeepUnit([3]float64{
				uVec[0] - dot*tangents[i][0],
				uVec[1] - dot*tangents[i][1],
				uVec[2] - dot*tangents[i][2],
			})
			vVec = mjeepUnit(mjeepCross(tangents[i], uVec))
		}
		rings[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			t := float64(j) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uVec[0]*ca + vVec[0]*sa
			ry := uVec[1]*ca + vVec[1]*sa
			rz := uVec[2]*ca + vVec[2]*sa
			p := mjeepV3(pts[i][0]+rx*r, pts[i][1]+ry*r, pts[i][2]+rz*r)
			n := mjeepNorm3(rx, ry, rz)
			rings[i][j] = m.addVert(p, n, t, arcLen)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			m.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart {
		n0 := mjeepNorm3(-tangents[0][0], -tangents[0][1], -tangents[0][2])
		c0 := m.addVert(mjeepV3(pts[0][0], pts[0][1], pts[0][2]), n0, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(c0, rings[0][j+1], rings[0][j])
		}
	}
	if capEnd {
		last := nPts - 1
		n1 := mjeepNorm3(tangents[last][0], tangents[last][1], tangents[last][2])
		c1 := m.addVert(mjeepV3(pts[last][0], pts[last][1], pts[last][2]), n1, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(c1, rings[last][j], rings[last][j+1])
		}
	}
}

// addTorusAxis adds a torus centered at center with symmetry axis along axis ("x", "y", or "z").
func (m *mjeepMesh) addTorusAxis(cx, cy, cz, majorR, minorR float64, segsMaj, segsMin int, axis string) {
	if segsMaj < 8 {
		segsMaj = 8
	}
	if segsMin < 6 {
		segsMin = 6
	}
	grid := make([][]uint32, segsMaj+1)
	for i := 0; i <= segsMaj; i++ {
		u := float64(i) / float64(segsMaj)
		phi := u * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, segsMin+1)
		for j := 0; j <= segsMin; j++ {
			v := float64(j) / float64(segsMin)
			theta := v * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			r := majorR + minorR*ct
			var lx, ly, lz, nx, ny, nz float64
			switch axis {
			case "x":
				lx, ly, lz = minorR*st, r*cp, r*sp
				nx, ny, nz = st, ct*cp, ct*sp
			case "z":
				lx, ly, lz = r*cp, r*sp, minorR*st
				nx, ny, nz = ct*cp, ct*sp, st
			default: // "y"
				lx, ly, lz = r*cp, minorR*st, r*sp
				nx, ny, nz = ct*cp, st, ct*sp
			}
			grid[i][j] = m.addVert(mjeepV3(cx+lx, cy+ly, cz+lz), mjeepNorm3(nx, ny, nz), u, v)
		}
	}
	for i := 0; i < segsMaj; i++ {
		for j := 0; j < segsMin; j++ {
			if axis == "y" {
				m.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
			} else {
				m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
			}
		}
	}
}

// addSphere adds a UV sphere (or ellipsoid) centered at (cx, cy, cz).
func (m *mjeepMesh) addSphere(cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 6 {
		segsU = 6
	}
	if segsV < 4 {
		segsV = 4
	}
	grid := make([][]uint32, segsV+1)
	for iv := 0; iv <= segsV; iv++ {
		v := float64(iv) / float64(segsV)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[iv] = make([]uint32, segsU+1)
		for iu := 0; iu <= segsU; iu++ {
			u := float64(iu) / float64(segsU)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := cy + ry*sp
			pz := cz + rz*cp*st
			nx := cp * ct / math.Max(rx, mjeepEps)
			ny := sp / math.Max(ry, mjeepEps)
			nz := cp * st / math.Max(rz, mjeepEps)
			grid[iv][iu] = m.addVert(mjeepV3(px, py, pz), mjeepNorm3(nx, ny, nz), u, v)
		}
	}
	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			m.addQuad(grid[iv][iu], grid[iv+1][iu], grid[iv+1][iu+1], grid[iv][iu+1])
		}
	}
}

// addCurvedCanopy adds an arched canopy sheet spanning [zBack, zFront] with arch height archH.
func (m *mjeepMesh) addCurvedCanopy(xHalf, yBase, archH, zBack, zFront, thickness float64, segsX, segsZ int) {
	if segsX < 4 {
		segsX = 4
	}
	if segsZ < 2 {
		segsZ = 2
	}
	topGrid := make([][]uint32, segsZ+1)
	botGrid := make([][]uint32, segsZ+1)
	for iz := 0; iz <= segsZ; iz++ {
		tz := float64(iz) / float64(segsZ)
		z := zBack + (zFront-zBack)*tz
		// Slight longitudinal crown droop at front/back edges.
		zCrown := math.Sin(tz*math.Pi) * archH * 0.14
		topGrid[iz] = make([]uint32, segsX+1)
		botGrid[iz] = make([]uint32, segsX+1)
		for ix := 0; ix <= segsX; ix++ {
			tx := float64(ix) / float64(segsX)
			u := tx*2.0 - 1.0 // -1 .. +1
			x := u * xHalf
			y := yBase + archH*(1.0-u*u) + zCrown
			// Derivative dy/dx = -2*archH*u / xHalf
			dydx := -2.0 * archH * u / math.Max(xHalf, mjeepEps)
			nTop := mjeepNorm3(-dydx, 1.0, 0)
			nBot := mjeepNorm3(dydx, -1.0, 0)
			topGrid[iz][ix] = m.addVert(mjeepV3(x, y, z), nTop, tx, tz)
			botGrid[iz][ix] = m.addVert(mjeepV3(x, y-thickness, z), nBot, tx, tz)
		}
	}
	for iz := 0; iz < segsZ; iz++ {
		for ix := 0; ix < segsX; ix++ {
			// Top surface (+Y outward)
			m.addQuad(topGrid[iz][ix], topGrid[iz+1][ix], topGrid[iz+1][ix+1], topGrid[iz][ix+1])
			// Bottom surface (-Y outward)
			m.addQuad(botGrid[iz][ix], botGrid[iz][ix+1], botGrid[iz+1][ix+1], botGrid[iz+1][ix])
		}
	}
}

// -----------------------------------------------------------------------------
// Material Palette & Style Parameters
// -----------------------------------------------------------------------------

type mjeepPalette struct {
	bodyPaint       *mjeepMesh
	bodyAccent      *mjeepMesh
	frameSteel      *mjeepMesh
	metalChrome     *mjeepMesh
	rubberTire      *mjeepMesh
	canvasFabric    *mjeepMesh
	canvasStripe    *mjeepMesh
	jerrycanSteel   *mjeepMesh
	windshieldGlass *mjeepMesh
	headlampLight   *mjeepMesh
	taillampLight   *mjeepMesh
	specs           []mjeepMatSpec
}

func mjeepNewPalette(opts mjeepOptions) *mjeepPalette {
	p := &mjeepPalette{
		bodyPaint:       &mjeepMesh{},
		bodyAccent:      &mjeepMesh{},
		frameSteel:      &mjeepMesh{},
		metalChrome:     &mjeepMesh{},
		rubberTire:      &mjeepMesh{},
		canvasFabric:    &mjeepMesh{},
		canvasStripe:    &mjeepMesh{},
		jerrycanSteel:   &mjeepMesh{},
		windshieldGlass: &mjeepMesh{},
		headlampLight:   &mjeepMesh{},
		taillampLight:   &mjeepMesh{},
	}

	var (
		paintColor   math3d.Vec4
		paintMetal   float32
		paintRough   float32
		paintClear   float32
		accentColor  math3d.Vec4
		accentRough  float32
		canvasColor  math3d.Vec4
		stripeColor  math3d.Vec4
		jerryColor   math3d.Vec4
		headEmissive math3d.Vec3
		headColor    math3d.Vec4
		tailEmissive math3d.Vec3
		tailColor    math3d.Vec4
	)

	switch opts.Style {
	case mjeepStyleTrail:
		paintColor = math3d.Vec4{X: 0.72, Y: 0.10, Z: 0.08, W: 1.0}
		paintMetal = 0.22
		paintRough = 0.24
		paintClear = 0.75
		accentColor = math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0}
		accentRough = 0.55
		canvasColor = math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.18, W: 1.0}
		stripeColor = math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.26, W: 1.0}
		jerryColor = math3d.Vec4{X: 0.68, Y: 0.12, Z: 0.09, W: 1.0}
	case mjeepStyleSafari:
		paintColor = math3d.Vec4{X: 0.68, Y: 0.60, Z: 0.43, W: 1.0}
		paintMetal = 0.06
		paintRough = 0.58
		paintClear = 0.12
		accentColor = math3d.Vec4{X: 0.14, Y: 0.12, Z: 0.10, W: 1.0}
		accentRough = 0.62
		canvasColor = math3d.Vec4{X: 0.58, Y: 0.52, Z: 0.37, W: 1.0}
		stripeColor = math3d.Vec4{X: 0.86, Y: 0.82, Z: 0.71, W: 1.0}
		jerryColor = math3d.Vec4{X: 0.62, Y: 0.15, Z: 0.10, W: 1.0}
	default: // military
		paintColor = math3d.Vec4{X: 0.27, Y: 0.31, Z: 0.19, W: 1.0}
		paintMetal = 0.08
		paintRough = 0.78
		paintClear = 0.0
		accentColor = math3d.Vec4{X: 0.20, Y: 0.23, Z: 0.14, W: 1.0}
		accentRough = 0.82
		canvasColor = math3d.Vec4{X: 0.36, Y: 0.35, Z: 0.24, W: 1.0}
		stripeColor = math3d.Vec4{X: 0.30, Y: 0.29, Z: 0.20, W: 1.0}
		jerryColor = math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.15, W: 1.0}
	}

	if opts.Lit {
		if opts.Style == mjeepStyleTrail {
			headColor = math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.00, W: 1.0}
			headEmissive = math3d.Vec3{X: 2.8, Y: 2.9, Z: 3.1}
		} else {
			headColor = math3d.Vec4{X: 0.99, Y: 0.95, Z: 0.82, W: 1.0}
			headEmissive = math3d.Vec3{X: 2.6, Y: 2.3, Z: 1.6}
		}
		tailColor = math3d.Vec4{X: 0.94, Y: 0.12, Z: 0.08, W: 1.0}
		tailEmissive = math3d.Vec3{X: 2.2, Y: 0.18, Z: 0.10}
	} else {
		headColor = math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0}
		tailColor = math3d.Vec4{X: 0.42, Y: 0.06, Z: 0.05, W: 1.0}
	}

	p.specs = []mjeepMatSpec{
		{
			name:      "body_paint",
			color:     paintColor,
			metallic:  paintMetal,
			roughness: paintRough,
			clearcoat: paintClear,
			mesh:      p.bodyPaint,
		},
		{
			name:      "body_accent",
			color:     accentColor,
			metallic:  0.12,
			roughness: accentRough,
			mesh:      p.bodyAccent,
		},
		{
			name:      "frame_steel",
			color:     math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.15, W: 1.0},
			metallic:  0.72,
			roughness: 0.42,
			mesh:      p.frameSteel,
		},
		{
			name:      "metal_chrome",
			color:     math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.78, W: 1.0},
			metallic:  0.88,
			roughness: 0.24,
			mesh:      p.metalChrome,
		},
		{
			name:      "rubber_tire",
			color:     math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
			metallic:  0.02,
			roughness: 0.88,
			mesh:      p.rubberTire,
		},
		{
			name:        "canvas_fabric",
			color:       canvasColor,
			metallic:    0.0,
			roughness:   0.90,
			doubleSided: true,
			mesh:        p.canvasFabric,
		},
		{
			name:        "canvas_stripe",
			color:       stripeColor,
			metallic:    0.0,
			roughness:   0.88,
			doubleSided: true,
			mesh:        p.canvasStripe,
		},
		{
			name:      "jerrycan_steel",
			color:     jerryColor,
			metallic:  0.35,
			roughness: 0.48,
			mesh:      p.jerrycanSteel,
		},
		{
			name:        "windshield_glass",
			color:       math3d.Vec4{X: 0.24, Y: 0.34, Z: 0.38, W: 0.42},
			metallic:    0.05,
			roughness:   0.08,
			ior:         1.52,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
			mesh:        p.windshieldGlass,
		},
		{
			name:      "headlamp_light",
			color:     headColor,
			emissive:  headEmissive,
			metallic:  0.05,
			roughness: 0.14,
			mesh:      p.headlampLight,
		},
		{
			name:      "taillamp_light",
			color:     tailColor,
			emissive:  tailEmissive,
			metallic:  0.05,
			roughness: 0.18,
			mesh:      p.taillampLight,
		},
	}
	return p
}

// -----------------------------------------------------------------------------
// Shared Jeep Sub-Assemblies
// -----------------------------------------------------------------------------

type mjeepDim struct {
	frontAxleZ     float64
	rearAxleZ      float64
	trackHalfX     float64
	tireR          float64
	tireW          float64
	rimR           float64
	treadDepth     float64
	chassisY       float64
	tubHalfW       float64
	tubFrontZ      float64 // firewall / cowl
	tubRearZ       float64 // tailgate
	tubFloorY      float64
	tubTopY        float64
	hoodFrontZ     float64 // 7-slot grille front
	hoodHalfW      float64
	hoodTopY       float64
	fenderY        float64
	windshieldH    float64
	windshieldTilt float64
}

func mjeepAddWheelX(p *mjeepPalette, cx, cy, cz, tireR, tireW, rimR, treadDepth, rotPhase float64, treadBlocks int, side float64) {
	// Tire carcass: torus around X axis + sidewall fill cylinder.
	minorR := tireW * 0.44
	majorR := tireR - minorR
	if majorR < rimR+0.02 {
		majorR = rimR + 0.02
	}
	p.rubberTire.addTorusAxis(cx, cy, cz, majorR, minorR, 24, 12, "x")
	p.rubberTire.addCylinder(
		[3]float64{cx - tireW*0.42, cy, cz},
		[3]float64{cx + tireW*0.42, cy, cz},
		tireR-treadDepth*0.2, tireR-treadDepth*0.2, 24, true, true,
	)

	// Deep mud-terrain tread lugs around circumference.
	if treadBlocks < 12 {
		treadBlocks = 12
	}
	lugW := tireW * 0.44
	lugLen := (2 * math.Pi * tireR / float64(treadBlocks)) * 0.56
	for i := 0; i < treadBlocks; i++ {
		ang := rotPhase + float64(i)/float64(treadBlocks)*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rMid := tireR - treadDepth*0.25
		ly := cy + rMid*ca
		lz := cz + rMid*sa
		// Alternating shoulder offset for chevron off-road tread pattern.
		xOff := tireW * 0.24
		if i%2 == 1 {
			xOff = -xOff
		}
		p.rubberTire.addRotatedBox(cx+xOff, ly, lz, lugW, treadDepth*1.15, lugLen, ang, 0, 0)
		// Center rib block.
		p.rubberTire.addRotatedBox(cx, ly, lz, tireW*0.24, treadDepth*0.95, lugLen*0.75, ang, 0, 0)
	}

	// Steel/alloy wheel rim & recessed face.
	rimHalf := tireW * 0.46
	p.metalChrome.addCylinder(
		[3]float64{cx - rimHalf, cy, cz},
		[3]float64{cx + rimHalf, cy, cz},
		rimR, rimR, 20, true, true,
	)
	// Outer beadlock / rim lip ring.
	outerX := cx + side*(rimHalf+0.006)
	p.frameSteel.addTorusAxis(outerX, cy, cz, rimR*0.92, rimR*0.09, 20, 8, "x")
	// Center locking hub & 5 lug nuts.
	p.frameSteel.addCylinder(
		[3]float64{cx + side*rimHalf*0.85, cy, cz},
		[3]float64{cx + side*(rimHalf+0.038), cy, cz},
		rimR*0.28, rimR*0.24, 12, true, true,
	)
	for k := 0; k < 5; k++ {
		ang := rotPhase + float64(k)/5.0*2*math.Pi
		ny := cy + rimR*0.52*math.Cos(ang)
		nz := cz + rimR*0.52*math.Sin(ang)
		p.metalChrome.addCylinder(
			[3]float64{cx + side*rimHalf*0.95, ny, nz},
			[3]float64{cx + side*(rimHalf+0.022), ny, nz},
			0.015, 0.014, 6, true, true,
		)
	}
}

// mjeepAddSpareWheelZ adds a rear-mounted spare tire oriented around the Z axis.
func mjeepAddSpareWheelZ(p *mjeepPalette, cx, cy, cz, tireR, tireW, rimR, treadDepth, rotPhase float64, treadBlocks int) {
	minorR := tireW * 0.44
	majorR := tireR - minorR
	if majorR < rimR+0.02 {
		majorR = rimR + 0.02
	}
	p.rubberTire.addTorusAxis(cx, cy, cz, majorR, minorR, 24, 12, "z")
	p.rubberTire.addCylinder(
		[3]float64{cx, cy, cz - tireW*0.42},
		[3]float64{cx, cy, cz + tireW*0.42},
		tireR-treadDepth*0.2, tireR-treadDepth*0.2, 24, true, true,
	)

	if treadBlocks < 12 {
		treadBlocks = 12
	}
	lugW := tireW * 0.44
	lugLen := (2 * math.Pi * tireR / float64(treadBlocks)) * 0.56
	for i := 0; i < treadBlocks; i++ {
		ang := rotPhase + float64(i)/float64(treadBlocks)*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rMid := tireR - treadDepth*0.25
		lx := cx + rMid*ca
		ly := cy + rMid*sa
		zOff := tireW * 0.24
		if i%2 == 1 {
			zOff = -zOff
		}
		p.rubberTire.addRotatedBox(lx, ly, cz+zOff, treadDepth*1.15, lugLen, lugW, 0, 0, ang)
	}

	rimHalf := tireW * 0.46
	p.metalChrome.addCylinder(
		[3]float64{cx, cy, cz - rimHalf},
		[3]float64{cx, cy, cz + rimHalf},
		rimR, rimR, 20, true, true,
	)
	outerZ := cz - (rimHalf + 0.006)
	p.frameSteel.addTorusAxis(cx, cy, outerZ, rimR*0.92, rimR*0.09, 20, 8, "z")
	p.frameSteel.addCylinder(
		[3]float64{cx, cy, cz - rimHalf*0.85},
		[3]float64{cx, cy, cz - (rimHalf + 0.036)},
		rimR*0.28, rimR*0.24, 12, true, true,
	)
	for k := 0; k < 5; k++ {
		ang := rotPhase + float64(k)/5.0*2*math.Pi
		nx := cx + rimR*0.52*math.Cos(ang)
		ny := cy + rimR*0.52*math.Sin(ang)
		p.metalChrome.addCylinder(
			[3]float64{nx, ny, cz - rimHalf*0.95},
			[3]float64{nx, ny, cz - (rimHalf + 0.020)},
			0.015, 0.014, 6, true, true,
		)
	}
}

// mjeepAddChassisAndSuspension builds the ladder frame, solid axles, differentials, shocks & coil springs.
func mjeepAddChassisAndSuspension(p *mjeepPalette, d mjeepDim, isLifted bool) {
	railX := d.tubHalfW * 0.52
	frameLen := (d.hoodFrontZ - d.tubRearZ) + 0.16
	frameMidZ := (d.hoodFrontZ + d.tubRearZ) * 0.5
	railH := 0.10
	railW := 0.065

	// Twin longitudinal ladder-frame rails.
	for _, side := range []float64{-1, 1} {
		p.frameSteel.addBox(side*railX, d.chassisY, frameMidZ, railW, railH, frameLen)
	}
	// Crossmembers & central skid plate.
	for _, f := range []float64{0.08, 0.34, 0.66, 0.92} {
		z := d.tubRearZ + f*(d.hoodFrontZ-d.tubRearZ)
		p.frameSteel.addBox(0, d.chassisY, z, railX*2.0, railH*0.8, 0.08)
	}
	p.frameSteel.addBox(0, d.chassisY-0.04, (d.frontAxleZ+d.rearAxleZ)*0.5, railX*1.3, 0.03, 0.65)

	// Solid front and rear axles + differential pumpkins.
	axleY := d.tireR
	for idx, az := range []float64{d.frontAxleZ, d.rearAxleZ} {
		p.frameSteel.addCylinder(
			[3]float64{-d.trackHalfX, axleY, az},
			[3]float64{d.trackHalfX, axleY, az},
			0.042, 0.042, 12, true, true,
		)
		diffX := 0.14
		if idx == 1 {
			diffX = -0.10
		}
		p.frameSteel.addSphere(diffX, axleY, az, 0.10, 0.10, 0.11, 12, 8)

		// Suspension springs & shock absorbers at each corner.
		for _, side := range []float64{-1, 1} {
			sx := side * railX
			topY := d.chassisY - 0.02
			botY := axleY + 0.04
			if topY > botY+0.04 {
				// Shock absorber rod & body.
				p.metalChrome.addCylinder(
					[3]float64{sx + side*0.04, botY, az - 0.05},
					[3]float64{sx - side*0.02, topY, az - 0.05},
					0.018, 0.018, 8, true, true,
				)
				// Coil spring rings (for lifted/safari) or leaf spring pack (for military).
				if isLifted {
					coils := 6
					for c := 0; c < coils; c++ {
						cy := botY + (topY-botY)*(float64(c)+0.5)/float64(coils)
						p.frameSteel.addTorusAxis(sx, cy, az+0.03, 0.048, 0.011, 12, 6, "y")
					}
				} else {
					p.frameSteel.addBox(sx, (botY+topY)*0.5, az, 0.055, 0.04, 0.58)
				}
			}
		}
	}

	// Drive shafts connecting transfer case to front & rear differentials.
	midY := d.chassisY - 0.03
	midZ := (d.frontAxleZ + d.rearAxleZ) * 0.5
	p.frameSteel.addCylinder([3]float64{0, midY, midZ}, [3]float64{0.14, axleY, d.frontAxleZ}, 0.024, 0.024, 8, false, false)
	p.frameSteel.addCylinder([3]float64{0, midY, midZ}, [3]float64{-0.10, axleY, d.rearAxleZ}, 0.024, 0.024, 8, false, false)

	// Exhaust tailpipe exiting behind rear-left wheel.
	p.metalChrome.addCylinder(
		[3]float64{-railX * 0.65, d.chassisY - 0.06, d.rearAxleZ + 0.25},
		[3]float64{-railX * 0.85, d.chassisY - 0.08, d.tubRearZ - 0.08},
		0.026, 0.026, 10, true, true,
	)
}

// mjeepAddSevenSlotGrille builds the iconic 7-slot vertical Jeep front grille and twin round headlamps.
func mjeepAddSevenSlotGrille(p *mjeepPalette, d mjeepDim, lampR float64) {
	grilleW := d.hoodHalfW * 2.02
	grilleBotY := d.chassisY + 0.06
	grilleTopY := d.hoodTopY - 0.02
	grilleH := grilleTopY - grilleBotY
	grilleMidY := (grilleBotY + grilleTopY) * 0.5
	grilleZ := d.hoodFrontZ

	// Recessed dark radiator backing plate.
	p.frameSteel.addBox(0, grilleMidY, grilleZ-0.05, grilleW*0.92, grilleH*0.90, 0.04)

	// Top and bottom header bars of the grille mask.
	barH := grilleH * 0.16
	p.bodyPaint.addBox(0, grilleTopY-barH*0.5, grilleZ, grilleW, barH, 0.055)
	p.bodyPaint.addBox(0, grilleBotY+barH*0.5, grilleZ, grilleW, barH, 0.055)

	// Outer left and right cheek panels (housing the twin round headlamps).
	slotZoneW := grilleW * 0.58
	cheekW := (grilleW - slotZoneW) * 0.5
	slotH := grilleH - 2*barH
	for _, side := range []float64{-1, 1} {
		cx := side * (slotZoneW*0.5 + cheekW*0.5)
		p.bodyPaint.addBox(cx, grilleMidY, grilleZ, cheekW, slotH+0.01, 0.055)
	}

	// 8 vertical slats creating 7 iconic vertical slots!
	slatCount := 8
	slatW := (slotZoneW / float64(slatCount)) * 0.44
	for i := 0; i < slatCount; i++ {
		t := float64(i) / float64(slatCount-1) // 0 .. 1
		sx := -slotZoneW*0.5 + t*slotZoneW
		p.bodyPaint.addBox(sx, grilleMidY, grilleZ+0.004, slatW, slotH+0.01, 0.052)
	}

	// Twin round headlamps flanking the 7-slot grille.
	lampX := slotZoneW*0.5 + cheekW*0.52
	lampY := grilleMidY + grilleH*0.08
	for _, side := range []float64{-1, 1} {
		lx := side * lampX
		// Chrome bezel ring.
		p.metalChrome.addTorusAxis(lx, lampY, grilleZ+0.028, lampR, lampR*0.18, 20, 8, "z")
		// Recessed reflector housing.
		p.frameSteel.addCylinder(
			[3]float64{lx, lampY, grilleZ - 0.01},
			[3]float64{lx, lampY, grilleZ + 0.024},
			lampR*0.95, lampR*0.95, 18, true, true,
		)
		// Domed headlamp lens (emissive when -lit=true).
		p.headlampLight.addSphere(lx, lampY, grilleZ+0.022, lampR*0.86, lampR*0.86, lampR*0.30, 16, 8)

		// Small amber/white marker lamp below each headlamp.
		p.taillampLight.addCylinder(
			[3]float64{lx, grilleBotY + barH*0.55, grilleZ + 0.020},
			[3]float64{lx, grilleBotY + barH*0.55, grilleZ + 0.042},
			lampR*0.30, lampR*0.28, 12, true, true,
		)
	}
}

// mjeepAddWindshield builds the rectangular fold-down windshield with hinges, wipers & tinted glass.
func mjeepAddWindshield(p *mjeepPalette, d mjeepDim, splitCenter bool) {
	wsW := d.tubHalfW * 1.92
	wsBaseY := d.hoodTopY + 0.01
	wsBaseZ := d.tubFrontZ - 0.04
	frameT := 0.048
	tilt := d.windshieldTilt // radians tilting back (-Z)

	// Center of windshield plane.
	midY := wsBaseY + math.Cos(tilt)*d.windshieldH*0.5
	midZ := wsBaseZ - math.Sin(tilt)*d.windshieldH*0.5

	// Bottom and top frame rails.
	p.bodyPaint.addRotatedBox(0, wsBaseY+math.Cos(tilt)*frameT*0.5, wsBaseZ-math.Sin(tilt)*frameT*0.5, wsW, frameT, frameT, -tilt, 0, 0)
	topY := wsBaseY + math.Cos(tilt)*(d.windshieldH-frameT*0.5)
	topZ := wsBaseZ - math.Sin(tilt)*(d.windshieldH-frameT*0.5)
	p.bodyPaint.addRotatedBox(0, topY, topZ, wsW, frameT, frameT, -tilt, 0, 0)

	// Left and right A-pillar frame posts.
	for _, side := range []float64{-1, 1} {
		px := side * (wsW*0.5 - frameT*0.5)
		p.bodyPaint.addRotatedBox(px, midY, midZ, frameT, d.windshieldH, frameT, -tilt, 0, 0)
		// External fold-down hinge bracket at cowl.
		p.frameSteel.addBox(side*(wsW*0.5+0.012), wsBaseY, wsBaseZ+0.015, 0.036, 0.065, 0.055)
	}

	// Optional WWII split-windshield center mullion.
	if splitCenter {
		p.bodyPaint.addRotatedBox(0, midY, midZ, 0.032, d.windshieldH-frameT, frameT*0.85, -tilt, 0, 0)
	}

	// Tinted rectangular windshield glass pane.
	p.windshieldGlass.addRotatedBox(0, midY, midZ, wsW-frameT*1.9, d.windshieldH-frameT*1.9, 0.012, -tilt, 0, 0)

	// Twin windshield wipers resting near base of glass.
	for _, side := range []float64{-0.26, 0.24} {
		wx := side * wsW
		wy := wsBaseY + math.Cos(tilt)*0.09
		wz := wsBaseZ - math.Sin(tilt)*0.09 + 0.028
		p.frameSteel.addRotatedBox(wx+0.09, wy+0.02, wz, 0.28, 0.014, 0.014, -tilt, 0, 0.18)
	}
}

// mjeepAddJerryCan adds a strapped steel 20L jerry can on the rear body panel.
func mjeepAddJerryCan(p *mjeepPalette, cx, cy, cz float64) {
	// Main rectangular fuel can body.
	w, h, depth := 0.33, 0.45, 0.165
	p.jerrycanSteel.addBox(cx, cy, cz, w, h, depth)
	// Iconic X-shaped structural reinforcement ribs on back face (-Z).
	p.jerrycanSteel.addRotatedBox(cx, cy, cz-depth*0.5-0.008, w*0.72, 0.028, 0.016, 0, 0, 0.72)
	p.jerrycanSteel.addRotatedBox(cx, cy, cz-depth*0.5-0.008, w*0.72, 0.028, 0.016, 0, 0, -0.72)
	// Triple top carry handles.
	for _, zOff := range []float64{-0.045, 0, 0.045} {
		p.jerrycanSteel.addBox(cx-0.03, cy+h*0.5+0.032, cz+zOff, 0.17, 0.018, 0.018)
	}
	p.jerrycanSteel.addBox(cx-0.11, cy+h*0.5+0.018, cz, 0.02, 0.038, 0.11)
	p.jerrycanSteel.addBox(cx+0.05, cy+h*0.5+0.018, cz, 0.02, 0.038, 0.11)
	// Angled pouring spout & cap.
	p.metalChrome.addCylinder(
		[3]float64{cx + 0.10, cy + h*0.5, cz},
		[3]float64{cx + 0.13, cy + h*0.5 + 0.06, cz},
		0.026, 0.028, 10, true, true,
	)
	// Mounting bracket tray & canvas hold-down strap.
	p.frameSteel.addBox(cx, cy-h*0.5-0.015, cz+0.01, w+0.03, 0.03, depth+0.03)
	p.canvasFabric.addBox(cx, cy+0.02, cz-depth*0.5-0.014, w+0.03, 0.042, 0.014)
	p.canvasFabric.addBox(cx, cy+0.02, cz, 0.042, h+0.03, depth+0.028)
}

// mjeepAddSeat adds a game-ready Jeep bucket seat with cushion, backrest, and tubular steel frame.
func mjeepAddSeat(p *mjeepPalette, cx, floorY, cz, seatW float64) {
	frameH := 0.20
	cushionH := 0.09
	cushionD := 0.44
	// Tubular legs.
	for _, sx := range []float64{-seatW * 0.42, seatW * 0.42} {
		for _, sz := range []float64{-cushionD * 0.40, cushionD * 0.40} {
			p.frameSteel.addCylinder(
				[3]float64{cx + sx, floorY, cz + sz},
				[3]float64{cx + sx, floorY + frameH, cz + sz},
				0.016, 0.016, 8, false, false,
			)
		}
	}
	// Seat cushion.
	seatY := floorY + frameH + cushionH*0.5
	p.canvasFabric.addBox(cx, seatY, cz, seatW, cushionH, cushionD)
	// Side bolsters.
	for _, side := range []float64{-1, 1} {
		p.canvasStripe.addBox(cx+side*(seatW*0.46), seatY+0.025, cz, 0.055, cushionH*0.9, cushionD*0.92)
	}
	// Reclined backrest.
	backH := 0.48
	backY := seatY + cushionH*0.3 + backH*0.48
	backZ := cz - cushionD*0.44 - 0.04
	p.canvasFabric.addRotatedBox(cx, backY, backZ, seatW*0.96, backH, 0.09, -0.18, 0, 0)
	// Tubular backrest frame.
	p.frameSteel.addTube([][3]float64{
		{cx - seatW*0.48, seatY, cz - cushionD*0.42},
		{cx - seatW*0.48, backY + backH*0.48, backZ - 0.05},
		{cx + seatW*0.48, backY + backH*0.48, backZ - 0.05},
		{cx + seatW*0.48, seatY, cz - cushionD*0.42},
	}, 0.015, 8, false, false)
}

// mjeepAddBenchSeat adds a full-width rear bench seat.
func mjeepAddBenchSeat(p *mjeepPalette, floorY, cz, width, riserH float64) {
	if riserH > 0.02 {
		p.frameSteel.addBox(0, floorY+riserH*0.5, cz, width*0.92, riserH, 0.40)
	}
	seatY := floorY + riserH + 0.06
	p.canvasFabric.addBox(0, seatY, cz, width, 0.10, 0.42)
	p.canvasFabric.addRotatedBox(0, seatY+0.26, cz-0.21, width, 0.42, 0.085, -0.15, 0, 0)
	p.frameSteel.addBox(0, seatY+0.47, cz-0.25, width+0.02, 0.028, 0.028)
}

// mjeepAddCockpitControls adds the dashboard, steering wheel, gauges, and gear/transfer-case shifters.
func mjeepAddCockpitControls(p *mjeepPalette, d mjeepDim) {
	dashY := d.tubTopY - 0.06
	dashZ := d.tubFrontZ - 0.10
	p.bodyPaint.addBox(0, dashY, dashZ, d.tubHalfW*1.86, 0.20, 0.14)

	// Instrument gauge bezels.
	for _, gx := range []float64{-0.30, -0.18, -0.06} {
		p.metalChrome.addCylinder(
			[3]float64{gx, dashY + 0.02, dashZ - 0.07},
			[3]float64{gx, dashY + 0.02, dashZ - 0.085},
			0.036, 0.036, 12, true, true,
		)
	}

	// Driver steering column & steering wheel (-X left-hand drive).
	steerX := -d.tubHalfW * 0.46
	colStart := [3]float64{steerX, d.tubFloorY + 0.22, d.tubFrontZ - 0.02}
	colEnd := [3]float64{steerX, dashY + 0.10, dashZ - 0.36}
	p.frameSteel.addCylinder(colStart, colEnd, 0.024, 0.022, 10, true, true)
	p.frameSteel.addTorusAxis(colEnd[0], colEnd[1], colEnd[2], 0.17, 0.018, 20, 8, "z")
	// 3 steering wheel spokes.
	for k := 0; k < 3; k++ {
		ang := float64(k)*2*math.Pi/3.0 + math.Pi*0.5
		p.frameSteel.addCylinder(
			colEnd,
			[3]float64{colEnd[0] + 0.16*math.Cos(ang), colEnd[1] + 0.16*math.Sin(ang), colEnd[2]},
			0.011, 0.011, 6, false, false,
		)
	}

	// Main transmission shifter + 4WD transfer-case lever.
	p.frameSteel.addCylinder(
		[3]float64{0.02, d.tubFloorY, dashZ - 0.18},
		[3]float64{0.04, d.tubFloorY + 0.42, dashZ - 0.28},
		0.011, 0.010, 8, true, true,
	)
	p.frameSteel.addSphere(0.04, d.tubFloorY+0.44, dashZ-0.28, 0.026, 0.026, 0.026, 10, 6)

	p.frameSteel.addCylinder(
		[3]float64{0.11, d.tubFloorY, dashZ - 0.16},
		[3]float64{0.13, d.tubFloorY + 0.32, dashZ - 0.22},
		0.010, 0.009, 8, true, true,
	)
	p.frameSteel.addSphere(0.13, d.tubFloorY+0.34, dashZ-0.22, 0.022, 0.022, 0.022, 10, 6)
}

// mjeepAddTaillights adds twin rear red taillights on the rear corners.
func mjeepAddTaillights(p *mjeepPalette, d mjeepDim, wide bool) {
	tx := d.tubHalfW * 0.84
	ty := d.tubFloorY + 0.28
	tz := d.tubRearZ - 0.025
	for _, side := range []float64{-1, 1} {
		if wide {
			// Modern rectangular Trail/Safari taillight housing.
			p.frameSteel.addBox(side*tx, ty, tz, 0.11, 0.16, 0.05)
			p.taillampLight.addBox(side*tx, ty+0.015, tz-0.026, 0.085, 0.11, 0.016)
		} else {
			// Classic round WWII Willys taillight.
			p.frameSteel.addCylinder(
				[3]float64{side * tx, ty, tz + 0.02},
				[3]float64{side * tx, ty, tz - 0.025},
				0.045, 0.045, 12, true, true,
			)
			p.taillampLight.addCylinder(
				[3]float64{side * tx, ty, tz - 0.022},
				[3]float64{side * tx, ty, tz - 0.036},
				0.036, 0.034, 12, true, true,
			)
		}
	}
}

// mjeepAddCoreBody builds the shared floor pan, hood, firewall, rear tub walls, tailgate, and 7-slot grille.
func mjeepAddCoreBody(p *mjeepPalette, d mjeepDim, doorMode string) {
	tubLen := d.tubFrontZ - d.tubRearZ
	tubMidZ := (d.tubFrontZ + d.tubRearZ) * 0.5
	wallH := d.tubTopY - d.tubFloorY
	wallMidY := (d.tubFloorY + d.tubTopY) * 0.5
	wallT := 0.06

	// Floor pan.
	p.bodyPaint.addBox(0, d.tubFloorY, tubMidZ, d.tubHalfW*2.0, 0.06, tubLen)

	// Engine firewall / cowl bulkhead.
	cowlH := d.hoodTopY - d.tubFloorY
	p.bodyPaint.addBox(0, d.tubFloorY+cowlH*0.5, d.tubFrontZ, d.tubHalfW*2.0, cowlH, 0.08)

	// Slightly tapered flat-top Jeep hood from firewall (+Z) to 7-slot grille.
	hoodLen := d.hoodFrontZ - d.tubFrontZ
	hoodMidZ := (d.hoodFrontZ + d.tubFrontZ) * 0.5
	hoodH := d.hoodTopY - (d.chassisY + 0.08)
	hoodMidY := (d.hoodTopY + d.chassisY + 0.08) * 0.5
	p.bodyPaint.addTaperedBox(0, hoodMidY, hoodMidZ, d.hoodHalfW*2.18, hoodH, d.hoodHalfW*1.96, hoodH*0.95, hoodLen)
	// Hood center spine trim & side hood latches.
	p.bodyAccent.addBox(0, d.hoodTopY+0.008, hoodMidZ, 0.04, 0.016, hoodLen*0.92)
	for _, side := range []float64{-1, 1} {
		p.frameSteel.addBox(side*(d.hoodHalfW*1.02), d.hoodTopY-0.14, d.hoodFrontZ-0.22, 0.032, 0.09, 0.04)
	}

	// Rear tailgate wall.
	p.bodyPaint.addBox(0, wallMidY, d.tubRearZ, d.tubHalfW*2.0, wallH, wallT)

	// Side body walls: doorway cutout (military), half-doors (trail), or open safari sill.
	doorFrontZ := d.tubFrontZ - 0.06
	doorRearZ := d.tubFrontZ - 0.72
	rearWallLen := doorRearZ - d.tubRearZ
	rearWallMidZ := (doorRearZ + d.tubRearZ) * 0.5

	for _, side := range []float64{-1, 1} {
		wx := side * (d.tubHalfW - wallT*0.5)
		// Rear quarter side panels.
		if rearWallLen > 0.05 {
			p.bodyPaint.addBox(wx, wallMidY, rearWallMidZ, wallT, wallH, rearWallLen)
		}
		// Doorway sill / half-door.
		doorMidZ := (doorFrontZ + doorRearZ) * 0.5
		doorLen := doorFrontZ - doorRearZ
		switch doorMode {
		case "half":
			halfH := wallH * 0.76
			p.bodyPaint.addBox(wx, d.tubFloorY+halfH*0.5, doorMidZ, wallT, halfH, doorLen)
			// Door handle & side mirror.
			p.frameSteel.addBox(side*(d.tubHalfW+0.012), d.tubFloorY+halfH*0.72, doorRearZ+0.12, 0.024, 0.032, 0.11)
			p.frameSteel.addCylinder(
				[3]float64{side * d.tubHalfW, d.tubTopY + 0.04, doorFrontZ - 0.06},
				[3]float64{side * (d.tubHalfW + 0.15), d.tubTopY + 0.12, doorFrontZ - 0.04},
				0.012, 0.012, 8, false, false,
			)
			p.frameSteel.addBox(side*(d.tubHalfW+0.16), d.tubTopY+0.14, doorFrontZ-0.04, 0.035, 0.13, 0.09)
		case "safari":
			sillH := wallH * 0.42
			p.bodyPaint.addBox(wx, d.tubFloorY+sillH*0.5, doorMidZ, wallT, sillH, doorLen)
		default: // open Willys doorway cutout
			sillH := wallH * 0.34
			p.bodyPaint.addBox(wx, d.tubFloorY+sillH*0.5, doorMidZ, wallT, sillH, doorLen)
		}

		// Inner rear wheelhouse boxes.
		p.bodyPaint.addBox(side*(d.tubHalfW-0.18), d.tubFloorY+0.16, d.rearAxleZ, 0.30, 0.28, d.tireR*1.65)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Military (Classic WWII Willys MB Utility Jeep)
// -----------------------------------------------------------------------------

func mjeepBuildMilitary(opts mjeepOptions, rng *mjeepRNG) *mjeepPalette {
	p := mjeepNewPalette(opts)
	d := mjeepDim{
		frontAxleZ:     1.02,
		rearAxleZ:      -1.01,
		trackHalfX:     0.64,
		tireR:          0.36,
		tireW:          0.175,
		rimR:           0.20,
		treadDepth:     0.022,
		chassisY:       0.40,
		tubHalfW:       0.66,
		tubFrontZ:      0.42,
		tubRearZ:       -1.46,
		tubFloorY:      0.48,
		tubTopY:        0.98,
		hoodFrontZ:     1.42,
		hoodHalfW:      0.45,
		hoodTopY:       1.02,
		fenderY:        0.79,
		windshieldH:    0.54,
		windshieldTilt: 0.22,
	}

	mjeepAddChassisAndSuspension(p, d, false)
	mjeepAddCoreBody(p, d, "open")
	mjeepAddSevenSlotGrille(p, d, 0.092)
	mjeepAddWindshield(p, d, true)
	mjeepAddCockpitControls(p, d)
	mjeepAddTaillights(p, d, false)

	// Classic WWII flat horizontal front fenders with sloped rear splash aprons.
	fenderW := d.tubHalfW - d.hoodHalfW + 0.14
	for _, side := range []float64{-1, 1} {
		fx := side * (d.hoodHalfW + fenderW*0.46)
		p.bodyPaint.addBox(fx, d.fenderY, d.frontAxleZ+0.02, fenderW, 0.042, 0.78)
		p.bodyPaint.addRotatedBox(fx, d.fenderY-0.15, d.frontAxleZ-0.44, fenderW, 0.042, 0.34, 0.76, 0, 0)
		// Front fender blackout marker light on left fender.
		if side < 0 {
			p.frameSteel.addCylinder(
				[3]float64{fx, d.fenderY + 0.055, d.frontAxleZ + 0.16},
				[3]float64{fx, d.fenderY + 0.055, d.frontAxleZ + 0.24},
				0.036, 0.032, 10, true, true,
			)
		}
		// Side axe/shovel pioneer tool mount on left tub.
		if side < 0 {
			p.frameSteel.addCylinder(
				[3]float64{-d.tubHalfW - 0.025, d.tubFloorY + 0.24, -0.05},
				[3]float64{-d.tubHalfW - 0.025, d.tubFloorY + 0.32, -0.82},
				0.016, 0.016, 8, true, true,
			)
		}
	}

	// Front steel channel bumper with tow shackles & rear bumperettes.
	bumpZ := d.hoodFrontZ + 0.14
	p.frameSteel.addBox(0, d.chassisY+0.02, bumpZ, d.tubHalfW*2.24, 0.11, 0.075)
	for _, side := range []float64{-1, 1} {
		p.frameSteel.addBox(side*0.36, d.chassisY+0.02, d.hoodFrontZ+0.05, 0.06, 0.08, 0.18)
		p.metalChrome.addTorusAxis(side*0.46, d.chassisY+0.02, bumpZ+0.05, 0.032, 0.010, 12, 6, "x")
		// Rear bumperettes.
		p.frameSteel.addBox(side*0.48, d.chassisY+0.02, d.tubRearZ-0.06, 0.26, 0.11, 0.07)
	}
	// Rear pintle tow hitch.
	p.frameSteel.addTorusAxis(0, d.chassisY+0.02, d.tubRearZ-0.08, 0.038, 0.014, 12, 6, "x")

	// Four grounded military mud-grip wheels.
	for _, az := range []float64{d.frontAxleZ, d.rearAxleZ} {
		for _, side := range []float64{-1, 1} {
			phase := rng.rangeF(0, 2*math.Pi)
			mjeepAddWheelX(p, side*d.trackHalfX, d.tireR, az, d.tireR, d.tireW, d.rimR, d.treadDepth, phase, 18, side)
		}
	}

	// Rear-right spare tire + rear-left strapped steel jerry can.
	mjeepAddSpareWheelZ(p, 0.24, d.tubFloorY+0.36, d.tubRearZ-d.tireW*0.58-0.04, d.tireR*0.96, d.tireW*0.95, d.rimR*0.96, d.treadDepth, rng.rangeF(0, 2*math.Pi), 16)
	p.frameSteel.addCylinder([3]float64{0.24, d.tubFloorY + 0.36, d.tubRearZ}, [3]float64{0.24, d.tubFloorY + 0.36, d.tubRearZ - 0.12}, 0.04, 0.04, 10, true, true)
	mjeepAddJerryCan(p, -0.34, d.tubFloorY+0.34, d.tubRearZ-0.11)

	// Canvas bucket front seats + rear bench seat.
	mjeepAddSeat(p, -0.31, d.tubFloorY+0.03, -0.10, 0.46)
	mjeepAddSeat(p, 0.31, d.tubFloorY+0.03, -0.10, 0.46)
	mjeepAddBenchSeat(p, d.tubFloorY+0.03, -0.96, d.tubHalfW*1.45, 0.16)

	// Rear whip radio antenna with slight seed-driven flex.
	antLean := rng.rangeF(-0.08, 0.04)
	p.frameSteel.addCylinder(
		[3]float64{-d.tubHalfW + 0.03, d.tubTopY, d.tubRearZ + 0.12},
		[3]float64{-d.tubHalfW + 0.03, d.tubTopY + 1.05, d.tubRearZ + 0.12 + antLean},
		0.010, 0.004, 6, true, true,
	)

	// Optional WWII canvas soft top & steel hoop bows.
	if opts.Top {
		wsTopY := d.hoodTopY + math.Cos(d.windshieldTilt)*d.windshieldH
		wsTopZ := d.tubFrontZ - 0.04 - math.Sin(d.windshieldTilt)*d.windshieldH
		roofY := wsTopY + 0.06
		// Two curved steel canopy bows.
		for _, bz := range []float64{-0.46, d.tubRearZ + 0.08} {
			p.frameSteel.addTube([][3]float64{
				{-d.tubHalfW + 0.03, d.tubTopY, bz},
				{-d.tubHalfW + 0.05, roofY - 0.04, bz},
				{0, roofY + 0.06, bz},
				{d.tubHalfW - 0.05, roofY - 0.04, bz},
				{d.tubHalfW - 0.03, d.tubTopY, bz},
			}, 0.016, 8, true, true)
		}
		// Longitudinal bow spacer rods.
		for _, side := range []float64{-1, 1} {
			p.frameSteel.addCylinder(
				[3]float64{side * (d.tubHalfW - 0.06), wsTopY - 0.02, wsTopZ},
				[3]float64{side * (d.tubHalfW - 0.06), roofY - 0.03, d.tubRearZ + 0.08},
				0.014, 0.014, 8, false, false,
			)
		}
		// Curved olive-drab canvas roof sheet.
		mjeepAddArchedCanopy(p.canvasFabric, d.tubHalfW-0.02, roofY-0.02, 0.08, d.tubRearZ+0.04, wsTopZ+0.03, 0.022, 10, 6)
		// Rear drop canvas curtain panel.
		p.canvasFabric.addBox(0, (roofY+d.tubTopY)*0.5, d.tubRearZ+0.04, (d.tubHalfW-0.04)*2.0, roofY-d.tubTopY, 0.02)
	}

	return p
}

// -----------------------------------------------------------------------------
// Style 2: Trail (Modern Lifted Off-Road 4x4 Wrangler)
// -----------------------------------------------------------------------------

func mjeepBuildTrail(opts mjeepOptions, rng *mjeepRNG) *mjeepPalette {
	p := mjeepNewPalette(opts)
	d := mjeepDim{
		frontAxleZ:     1.22,
		rearAxleZ:      -1.23,
		trackHalfX:     0.79,
		tireR:          0.45,
		tireW:          0.275,
		rimR:           0.23,
		treadDepth:     0.032,
		chassisY:       0.56,
		tubHalfW:       0.78,
		tubFrontZ:      0.56,
		tubRearZ:       -1.74,
		tubFloorY:      0.66,
		tubTopY:        1.20,
		hoodFrontZ:     1.68,
		hoodHalfW:      0.56,
		hoodTopY:       1.28,
		fenderY:        1.08,
		windshieldH:    0.58,
		windshieldTilt: 0.24,
	}

	mjeepAddChassisAndSuspension(p, d, true)
	mjeepAddCoreBody(p, d, "half")
	mjeepAddSevenSlotGrille(p, d, 0.108)
	mjeepAddWindshield(p, d, false)
	mjeepAddCockpitControls(p, d)
	mjeepAddTaillights(p, d, true)

	// Wide satin-black off-road trapezoidal fender flares (front & rear) + rock-slider side steps.
	for _, side := range []float64{-1, 1} {
		// Front high-clearance fender flare.
		fx := side * (d.hoodHalfW + 0.22)
		p.bodyAccent.addBox(fx, d.fenderY, d.frontAxleZ+0.04, 0.34, 0.055, 0.92)
		p.bodyAccent.addRotatedBox(fx, d.fenderY-0.16, d.frontAxleZ-0.52, 0.34, 0.055, 0.36, 0.85, 0, 0)
		p.bodyAccent.addRotatedBox(fx, d.fenderY-0.11, d.frontAxleZ+0.54, 0.34, 0.055, 0.26, -0.78, 0, 0)
		// Rear fender flare.
		rx := side * (d.tubHalfW + 0.11)
		p.bodyAccent.addBox(rx, d.fenderY-0.02, d.rearAxleZ, 0.24, 0.055, 0.88)
		p.bodyAccent.addRotatedBox(rx, d.fenderY-0.16, d.rearAxleZ+0.52, 0.24, 0.055, 0.32, -0.82, 0, 0)
		p.bodyAccent.addRotatedBox(rx, d.fenderY-0.16, d.rearAxleZ-0.52, 0.24, 0.055, 0.32, 0.82, 0, 0)

		// Heavy tubular rock-slider side step under rocker panel.
		p.frameSteel.addCylinder(
			[3]float64{side * (d.tubHalfW + 0.09), d.chassisY + 0.02, d.frontAxleZ - 0.58},
			[3]float64{side * (d.tubHalfW + 0.09), d.chassisY + 0.02, d.rearAxleZ + 0.58},
			0.034, 0.034, 10, true, true,
		)
	}

	// Front heavy steel winch bull-bar bumper + integrated winch drum + recovery D-rings + fog lights.
	bumpZ := d.hoodFrontZ + 0.18
	p.frameSteel.addBox(0, d.chassisY+0.08, bumpZ, d.tubHalfW*2.08, 0.16, 0.16)
	// Angled bull-bar stinger hoop.
	p.frameSteel.addTube([][3]float64{
		{-0.46, d.chassisY + 0.14, bumpZ + 0.02},
		{-0.36, d.chassisY + 0.44, bumpZ + 0.10},
		{0.36, d.chassisY + 0.44, bumpZ + 0.10},
		{0.46, d.chassisY + 0.14, bumpZ + 0.02},
	}, 0.028, 10, true, true)
	// Electric winch drum & steel cable fairlead.
	p.frameSteel.addBox(0, d.chassisY+0.20, bumpZ-0.02, 0.38, 0.14, 0.15)
	p.metalChrome.addCylinder(
		[3]float64{-0.13, d.chassisY + 0.20, bumpZ - 0.01},
		[3]float64{0.13, d.chassisY + 0.20, bumpZ - 0.01},
		0.058, 0.058, 14, true, true,
	)
	p.metalChrome.addBox(0, d.chassisY+0.12, bumpZ+0.09, 0.22, 0.06, 0.025)
	for _, side := range []float64{-1, 1} {
		// D-ring recovery shackles.
		p.bodyPaint.addTorusAxis(side*0.42, d.chassisY+0.08, bumpZ+0.11, 0.042, 0.014, 12, 6, "x")
		// Bumper fog lamps.
		p.headlampLight.addCylinder(
			[3]float64{side * 0.62, d.chassisY + 0.08, bumpZ + 0.075},
			[3]float64{side * 0.62, d.chassisY + 0.08, bumpZ + 0.095},
			0.048, 0.046, 12, true, true,
		)
	}

	// Rear heavy steel off-road bumper.
	p.frameSteel.addBox(0, d.chassisY+0.06, d.tubRearZ-0.10, d.tubHalfW*2.04, 0.15, 0.14)

	// Right A-pillar raised snorkel air intake.
	p.bodyAccent.addTube([][3]float64{
		{d.tubHalfW + 0.03, d.hoodTopY - 0.18, d.tubFrontZ + 0.16},
		{d.tubHalfW + 0.06, d.hoodTopY + 0.02, d.tubFrontZ + 0.02},
		{d.tubHalfW + 0.06, d.hoodTopY + 0.56, d.tubFrontZ - 0.12},
	}, 0.042, 10, true, true)
	p.bodyAccent.addBox(d.tubHalfW+0.06, d.hoodTopY+0.60, d.tubFrontZ-0.10, 0.10, 0.09, 0.14)

	// Heavy dark powder-coated tubular full roll cage (A/B/C pillars + diagonal braces).
	wsTopY := d.hoodTopY + math.Cos(d.windshieldTilt)*d.windshieldH
	wsTopZ := d.tubFrontZ - 0.04 - math.Sin(d.windshieldTilt)*d.windshieldH
	cageTopY := wsTopY + 0.06
	cageX := d.tubHalfW - 0.07
	// Main B-pillar hoop.
	p.frameSteel.addTube([][3]float64{
		{-cageX, d.tubTopY - 0.02, -0.36},
		{-cageX, cageTopY, -0.36},
		{cageX, cageTopY, -0.36},
		{cageX, d.tubTopY - 0.02, -0.36},
	}, 0.032, 10, true, true)
	// Rear C-pillar sloped sport bars + front longitudinal roof bars.
	for _, side := range []float64{-1, 1} {
		// Front overhead bar from windshield header to B-hoop.
		p.frameSteel.addCylinder(
			[3]float64{side * cageX, wsTopY - 0.01, wsTopZ - 0.02},
			[3]float64{side * cageX, cageTopY, -0.36},
			0.030, 0.030, 10, true, true,
		)
		// Rear sloped sport bar from B-hoop down to rear tub corner.
		p.frameSteel.addCylinder(
			[3]float64{side * cageX, cageTopY, -0.36},
			[3]float64{side * cageX, d.tubTopY - 0.02, d.tubRearZ + 0.14},
			0.030, 0.030, 10, true, true,
		)
		// Diagonal gusset bar.
		p.frameSteel.addCylinder(
			[3]float64{side * cageX, cageTopY - 0.04, -0.36},
			[3]float64{side * (cageX - 0.16), d.tubTopY + 0.04, -0.96},
			0.022, 0.022, 8, false, false,
		)
	}
	// Overhead soundbar / cross-brace.
	p.frameSteel.addBox(0, cageTopY-0.01, -0.36, cageX*1.92, 0.08, 0.12)

	// Roof-mounted LED off-road lightbar above the windshield header!
	lbY := wsTopY + 0.09
	lbZ := wsTopZ + 0.04
	lbW := d.tubHalfW * 1.56
	p.frameSteel.addBox(0, lbY, lbZ, lbW, 0.075, 0.085)
	for _, side := range []float64{-1, 1} {
		p.frameSteel.addBox(side*(lbW*0.5+0.02), lbY-0.045, lbZ-0.02, 0.03, 0.11, 0.05)
	}
	// Individual glowing LED pods across the lightbar.
	podCount := 8
	for i := 0; i < podCount; i++ {
		t := (float64(i)+0.5)/float64(podCount)*2.0 - 1.0
		px := t * (lbW * 0.44)
		p.headlampLight.addBox(px, lbY, lbZ+0.044, lbW/float64(podCount)*0.72, 0.048, 0.018)
	}

	// Four oversized chunky mud-terrain tires.
	for _, az := range []float64{d.frontAxleZ, d.rearAxleZ} {
		for _, side := range []float64{-1, 1} {
			phase := rng.rangeF(0, 2*math.Pi)
			mjeepAddWheelX(p, side*d.trackHalfX, d.tireR, az, d.tireR, d.tireW, d.rimR, d.treadDepth, phase, 20, side)
		}
	}

	// Oversized rear-mounted spare tire on swing-out carrier + strapped red jerry can.
	mjeepAddSpareWheelZ(p, 0.18, d.tubFloorY+0.44, d.tubRearZ-d.tireW*0.58-0.06, d.tireR*0.95, d.tireW*0.92, d.rimR*0.95, d.treadDepth, rng.rangeF(0, 2*math.Pi), 18)
	p.frameSteel.addBox(0.18, d.tubFloorY+0.32, d.tubRearZ-0.06, 0.24, 0.22, 0.12)
	mjeepAddJerryCan(p, -0.46, d.tubFloorY+0.38, d.tubRearZ-0.12)

	// Bucket front seats + rear bench.
	mjeepAddSeat(p, -0.36, d.tubFloorY+0.03, -0.08, 0.50)
	mjeepAddSeat(p, 0.36, d.tubFloorY+0.03, -0.08, 0.50)
	mjeepAddBenchSeat(p, d.tubFloorY+0.03, -1.16, d.tubHalfW*1.48, 0.18)

	// Optional fastback trail soft top over the roll cage.
	if opts.Top {
		mjeepAddArchedCanopy(p.canvasFabric, cageX+0.02, cageTopY+0.03, 0.05, -0.40, wsTopZ+0.02, 0.024, 10, 5)
		// Sloped fastback rear canvas deck.
		rearLen := math.Hypot(cageTopY-d.tubTopY, -0.38-(d.tubRearZ+0.06))
		slopeAng := math.Atan2(cageTopY-d.tubTopY, -0.38-(d.tubRearZ+0.06))
		p.canvasFabric.addRotatedBox(
			0,
			(cageTopY+d.tubTopY)*0.5+0.02,
			(-0.38+d.tubRearZ+0.06)*0.5,
			(cageX+0.01)*2.0,
			0.024,
			rearLen,
			slopeAng, 0, 0,
		)
	}

	return p
}

// -----------------------------------------------------------------------------
// Style 3: Safari (Open-Air Wildlife Park 4x4 Canopy Jeep)
// -----------------------------------------------------------------------------

func mjeepBuildSafari(opts mjeepOptions, rng *mjeepRNG) *mjeepPalette {
	p := mjeepNewPalette(opts)
	d := mjeepDim{
		frontAxleZ:     1.42,
		rearAxleZ:      -1.43,
		trackHalfX:     0.77,
		tireR:          0.42,
		tireW:          0.24,
		rimR:           0.22,
		treadDepth:     0.026,
		chassisY:       0.50,
		tubHalfW:       0.77,
		tubFrontZ:      0.74,
		tubRearZ:       -2.12,
		tubFloorY:      0.58,
		tubTopY:        1.10,
		hoodFrontZ:     1.86,
		hoodHalfW:      0.54,
		hoodTopY:       1.20,
		fenderY:        0.98,
		windshieldH:    0.58,
		windshieldTilt: 0.20,
	}

	mjeepAddChassisAndSuspension(p, d, true)
	mjeepAddCoreBody(p, d, "safari")
	mjeepAddSevenSlotGrille(p, d, 0.102)
	mjeepAddWindshield(p, d, false)
	mjeepAddCockpitControls(p, d)
	mjeepAddTaillights(p, d, true)

	// Zebra expedition livery stripes along the hood and side body panels!
	for i := 0; i < 6; i++ {
		zPos := d.tubRearZ + 0.30 + float64(i)*0.42
		tilt := 0.24
		if i%2 == 1 {
			tilt = -0.22
		}
		for _, side := range []float64{-1, 1} {
			p.bodyAccent.addRotatedBox(side*(d.tubHalfW+0.008), d.tubFloorY+0.26, zPos, 0.016, 0.34, 0.11, tilt, 0, 0)
		}
	}
	// Hood zebra stripes.
	for i := 0; i < 4; i++ {
		zPos := d.tubFrontZ + 0.18 + float64(i)*0.24
		p.bodyAccent.addBox(0, d.hoodTopY+0.006, zPos, d.hoodHalfW*1.82, 0.014, 0.075)
	}

	// Fenders + full-length running boards for safari passenger boarding.
	for _, side := range []float64{-1, 1} {
		fx := side * (d.hoodHalfW + 0.20)
		p.bodyPaint.addBox(fx, d.fenderY, d.frontAxleZ+0.02, 0.30, 0.05, 0.88)
		p.bodyPaint.addRotatedBox(fx, d.fenderY-0.14, d.frontAxleZ-0.48, 0.30, 0.05, 0.32, 0.82, 0, 0)
		rx := side * (d.tubHalfW + 0.09)
		p.bodyAccent.addBox(rx, d.fenderY-0.02, d.rearAxleZ, 0.20, 0.05, 0.84)

		// Running board step.
		p.frameSteel.addBox(side*(d.tubHalfW+0.11), d.chassisY-0.02, -0.05, 0.18, 0.04, 1.92)
	}

	// Heavy wrap-around front brush guard & twin auxiliary safari spotlights.
	bumpZ := d.hoodFrontZ + 0.18
	p.frameSteel.addBox(0, d.chassisY+0.06, bumpZ, d.tubHalfW*2.14, 0.14, 0.14)
	// Vertical upright brush-guard stanchions + horizontal grille guard rails.
	for _, xOff := range []float64{-0.76, -0.34, 0.34, 0.76} {
		p.frameSteel.addCylinder(
			[3]float64{xOff, d.chassisY + 0.10, bumpZ + 0.02},
			[3]float64{xOff, d.hoodTopY - 0.04, bumpZ + 0.02},
			0.024, 0.024, 8, true, true,
		)
	}
	for _, yOff := range []float64{d.chassisY + 0.34, d.hoodTopY - 0.06} {
		p.frameSteel.addCylinder(
			[3]float64{-0.76, yOff, bumpZ + 0.02},
			[3]float64{0.76, yOff, bumpZ + 0.02},
			0.022, 0.022, 8, true, true,
		)
	}
	// Twin auxiliary safari spotlights mounted on brush guard.
	for _, side := range []float64{-1, 1} {
		sx := side * 0.22
		sy := d.chassisY + 0.42
		p.frameSteel.addCylinder([3]float64{sx, sy, bumpZ - 0.01}, [3]float64{sx, sy, bumpZ + 0.05}, 0.072, 0.072, 14, true, true)
		p.headlampLight.addSphere(sx, sy, bumpZ+0.048, 0.062, 0.062, 0.024, 12, 6)
	}

	// Rear bumper.
	p.frameSteel.addBox(0, d.chassisY+0.04, d.tubRearZ-0.09, d.tubHalfW*2.04, 0.13, 0.12)

	// Four grounded safari all-terrain wheels.
	for _, az := range []float64{d.frontAxleZ, d.rearAxleZ} {
		for _, side := range []float64{-1, 1} {
			phase := rng.rangeF(0, 2*math.Pi)
			mjeepAddWheelX(p, side*d.trackHalfX, d.tireR, az, d.tireR, d.tireW, d.rimR, d.treadDepth, phase, 18, side)
		}
	}

	// Rear spare tire (center-right) + twin strapped expedition jerry cans (left & side).
	mjeepAddSpareWheelZ(p, 0.24, d.tubFloorY+0.42, d.tubRearZ-d.tireW*0.58-0.05, d.tireR*0.95, d.tireW*0.92, d.rimR*0.95, d.treadDepth, rng.rangeF(0, 2*math.Pi), 16)
	p.frameSteel.addBox(0.24, d.tubFloorY+0.34, d.tubRearZ-0.05, 0.20, 0.18, 0.10)
	mjeepAddJerryCan(p, -0.44, d.tubFloorY+0.36, d.tubRearZ-0.11)

	// Front driver/guide seats + TWO tiered stadium viewing benches!
	mjeepAddSeat(p, -0.35, d.tubFloorY+0.03, 0.14, 0.48)
	mjeepAddSeat(p, 0.35, d.tubFloorY+0.03, 0.14, 0.48)
	mjeepAddBenchSeat(p, d.tubFloorY+0.03, -0.72, d.tubHalfW*1.52, 0.20)
	mjeepAddBenchSeat(p, d.tubFloorY+0.03, -1.56, d.tubHalfW*1.52, 0.34)

	// Tall perimeter tubular canopy stanchions + passenger safety side grab rails.
	wsTopY := d.hoodTopY + math.Cos(d.windshieldTilt)*d.windshieldH
	wsTopZ := d.tubFrontZ - 0.04 - math.Sin(d.windshieldTilt)*d.windshieldH
	canopyY := wsTopY + 0.28
	postX := d.tubHalfW - 0.05
	postZs := []float64{wsTopZ - 0.04, -0.46, -1.26, d.tubRearZ + 0.08}
	for _, side := range []float64{-1, 1} {
		for idx, pz := range postZs {
			baseY := d.tubTopY - 0.02
			if idx == 0 {
				baseY = wsTopY - 0.02
			}
			p.frameSteel.addCylinder(
				[3]float64{side * postX, baseY, pz},
				[3]float64{side * postX, canopyY, pz},
				0.022, 0.022, 8, true, true,
			)
		}
		// Top longitudinal canopy rail.
		p.frameSteel.addCylinder(
			[3]float64{side * postX, canopyY, wsTopZ + 0.02},
			[3]float64{side * postX, canopyY, d.tubRearZ + 0.04},
			0.022, 0.022, 8, true, true,
		)
		// Mid-height passenger safety grab rail along rear viewing deck.
		p.frameSteel.addCylinder(
			[3]float64{side * postX, d.tubTopY + 0.26, -0.46},
			[3]float64{side * postX, d.tubTopY + 0.26, d.tubRearZ + 0.08},
			0.018, 0.018, 8, true, true,
		)
	}
	// Crossbars at each stanchion pair.
	for _, pz := range postZs {
		p.frameSteel.addCylinder(
			[3]float64{-postX, canopyY, pz},
			[3]float64{postX, canopyY, pz},
			0.020, 0.020, 8, false, false,
		)
	}

	// Optional striped khaki/cream canvas sun-canopy roof with rolled side valances.
	if opts.Top {
		stripeCount := 7
		zStart := d.tubRearZ
		zEnd := wsTopZ + 0.08
		stripLen := (zEnd - zStart) / float64(stripeCount)
		for i := 0; i < stripeCount; i++ {
			zb := zStart + float64(i)*stripLen
			zf := zb + stripLen + 0.002
			target := p.canvasFabric
			if i%2 == 1 {
				target = p.canvasStripe
			}
			mjeepAddArchedCanopy(target, postX+0.07, canopyY+0.01, 0.09, zb, zf, 0.022, 10, 2)
			// Side sun-valance flaps.
			for _, side := range []float64{-1, 1} {
				target.addBox(side*(postX+0.07), canopyY-0.06, (zb+zf)*0.5, 0.020, 0.14, stripLen)
			}
		}
	}

	return p
}

func mjeepAddArchedCanopy(m *mjeepMesh, xHalf, yBase, archH, zBack, zFront, thickness float64, segsX, segsZ int) {
	m.addCurvedCanopy(xHalf, yBase, archH, zBack, zFront, thickness, segsX, segsZ)
}

// -----------------------------------------------------------------------------
// Scaling, Grounding, Tangent Calculation & GLB Export
// -----------------------------------------------------------------------------

func mjeepComputeBounds(specs []mjeepMatSpec) scenecore4.Box {
	b := scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	for _, sp := range specs {
		for _, p := range sp.mesh.pos {
			b.Min[0] = min(b.Min[0], float64(p.X))
			b.Min[1] = min(b.Min[1], float64(p.Y))
			b.Min[2] = min(b.Min[2], float64(p.Z))
			b.Max[0] = max(b.Max[0], float64(p.X))
			b.Max[1] = max(b.Max[1], float64(p.Y))
			b.Max[2] = max(b.Max[2], float64(p.Z))
		}
	}
	return b
}

func mjeepTransformAndGround(specs []mjeepMatSpec, opts mjeepOptions) scenecore4.Box {
	raw := mjeepComputeBounds(specs)
	natW := raw.Max[0] - raw.Min[0]
	natH := raw.Max[1] - raw.Min[1]
	natD := raw.Max[2] - raw.Min[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && natW > mjeepEps {
		sx = opts.Width / natW
	}
	if opts.Height > 0 && natH > mjeepEps {
		sy = opts.Height / natH
	}
	if opts.Depth > 0 && natD > mjeepEps {
		sz = opts.Depth / natD
	}

	cx := (raw.Min[0] + raw.Max[0]) * 0.5
	cz := (raw.Min[2] + raw.Max[2]) * 0.5
	minY := raw.Min[1]

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sp := range specs {
		for i := range sp.mesh.pos {
			p := sp.mesh.pos[i]
			sp.mesh.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sp.mesh.nrm[i]
			sp.mesh.nrm[i] = mjeepNorm3(float64(n.X)*invX, float64(n.Y)*invY, float64(n.Z)*invZ)
		}
	}
	return mjeepComputeBounds(specs)
}

func mjeepComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && scenemesh.MikkTSpaceTangents(mesh) == nil {
		return
	}
	nVerts := len(mesh.Positions)
	if nVerts == 0 || len(mesh.Normals) != nVerts || len(mesh.UVs) != nVerts {
		return
	}
	tan1 := make([][3]float64, nVerts)
	tan2 := make([][3]float64, nVerts)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		u0, u1, u2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(u1.X - u0.X)
		t1 := float64(u1.Y - u0.Y)
		s2 := float64(u2.X - u0.X)
		t2 := float64(u2.Y - u0.Y)

		denom := s1*t2 - s2*t1
		if math.Abs(denom) < mjeepEps {
			continue
		}
		r := 1.0 / denom
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, idx := range [3]uint32{i0, i1, i2} {
			tan1[idx][0] += sdir[0]
			tan1[idx][1] += sdir[1]
			tan1[idx][2] += sdir[2]
			tan2[idx][0] += tdir[0]
			tan2[idx][1] += tdir[1]
			tan2[idx][2] += tdir[2]
		}
	}

	tangents := make([]math3d.Vec4, nVerts)
	for i := 0; i < nVerts; i++ {
		n := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		dot := n[0]*t[0] + n[1]*t[1] + n[2]*t[2]
		tx, ty, tz := t[0]-n[0]*dot, t[1]-n[1]*dot, t[2]-n[2]*dot
		l := math.Sqrt(tx*tx + ty*ty + tz*tz)
		if l < mjeepEps {
			ref := [3]float64{1, 0, 0}
			if math.Abs(n[0]) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			ortho := mjeepUnit(mjeepCross(n, ref))
			tangents[i] = math3d.Vec4{X: float32(ortho[0]), Y: float32(ortho[1]), Z: float32(ortho[2]), W: 1}
			continue
		}
		tx, ty, tz = tx/l, ty/l, tz/l
		c := mjeepCross(n, [3]float64{tx, ty, tz})
		w := float32(1.0)
		if c[0]*tan2[i][0]+c[1]*tan2[i][1]+c[2]*tan2[i][2] < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{X: float32(tx), Y: float32(ty), Z: float32(tz), W: w}
	}
	mesh.Tangents = tangents
}

func mjeepBuildScene(opts mjeepOptions) (*scenemodel.Built, mjeepReport, error) {
	cfg, err := mjeepNormalizeOptions(opts)
	if err != nil {
		return nil, mjeepReport{}, err
	}
	rng := mjeepNewRNG(cfg.Seed)

	var pal *mjeepPalette
	switch cfg.Style {
	case mjeepStyleMilitary:
		pal = mjeepBuildMilitary(cfg, rng)
	case mjeepStyleTrail:
		pal = mjeepBuildTrail(cfg, rng)
	case mjeepStyleSafari:
		pal = mjeepBuildSafari(cfg, rng)
	default:
		return nil, mjeepReport{}, fmt.Errorf("unsupported style %q", cfg.Style)
	}

	bounds := mjeepTransformAndGround(pal.specs, cfg)

	var (
		parts       []scenemodel.Part
		usedMats    []string
		matNames    = make(map[uint32]string)
		totalVerts  int
		totalTris   int
		nextID      uint32
		hasUVs      = true
		hasTangents = true
	)

	for _, sp := range pal.specs {
		if len(sp.mesh.pos) == 0 || len(sp.mesh.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.mesh.pos,
			Normals:   sp.mesh.nrm,
			UVs:       sp.mesh.uv,
			Indices:   authorwinding.WithArea(sp.mesh.pos, sp.mesh.idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mjeepComputeTangents(&mesh)
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}

		mat := scenemodel.Material{
			Name:        sp.name,
			BaseColor:   sp.color,
			Emissive:    sp.emissive,
			Metallic:    sp.metallic,
			Roughness:   sp.roughness,
			Clearcoat:   sp.clearcoat,
			IOR:         sp.ior,
			AlphaMode:   sp.alphaMode,
			DoubleSided: sp.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sp.name
		usedMats = append(usedMats, sp.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_jeep_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mjeepReport{}, err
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

	rep := mjeepReport{
		Style:       cfg.Style,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Top:         cfg.Top,
		Lit:         cfg.Lit,
		Seed:        cfg.Seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, rep, nil
}

func mjeepWriteGLB(outPath string, opts mjeepOptions) (mjeepReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return mjeepReport{}, fmt.Errorf("gen mesh jeep: output path is empty")
	}
	built, rep, err := mjeepBuildScene(opts)
	if err != nil {
		return mjeepReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mjeepReport{}, fmt.Errorf("gen mesh jeep: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mjeepReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mjeepReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
