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

var MeshhammockCommand = &clikit.Command{
	Name:    "meshhammock",
	Summary: "Generate procedural hammock prop GLBs (stand, pirate, camp)",
	Define:  mhmkDefine,
}

const (
	mhmkDefaultStyle  = "stand"
	mhmkDefaultWidth  = 3.2
	mhmkDefaultDepth  = 1.25
	mhmkDefaultHeight = 1.45
	mhmkDefaultSeed   = int64(1)

	mhmkMinWidth  = 1.6
	mhmkMaxWidth  = 6.0
	mhmkMinDepth  = 0.6
	mhmkMaxDepth  = 2.8
	mhmkMinHeight = 0.8
	mhmkMaxHeight = 3.0
)

type mhmkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Pillow bool
	Seed   int64
}

type mhmkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Pillow    bool       `json:"pillow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhmkResult struct {
	clikit.Result
	mhmkReport
}

func mhmkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		pillow  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhmkDefaultStyle, "hammock `style`: stand, pirate, or camp")
	fs.Float64Var(&width, "width", mhmkDefaultWidth, "overall span length along X in `metres` (1.6..6.0)")
	fs.Float64Var(&depth, "depth", mhmkDefaultDepth, "overall footprint width along Z in `metres` (0.6..2.8)")
	fs.Float64Var(&height, "height", mhmkDefaultHeight, "overall support height along Y in `metres` (0.8..3.0)")
	fs.BoolVar(&pillow, "pillow", true, "include bolster pillow (stand), rolled blanket (pirate), or sleeping pad (camp)")
	fs.Int64Var(&seed, "seed", mhmkDefaultSeed, "deterministic PRNG `seed` for subtle cloth drape and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hammock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hammock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhmkValidStyle(style) {
			return clikit.Usagef("-style must be stand, pirate, or camp, got %q", style)
		}
		if !mhmkInRange(width, mhmkMinWidth, mhmkMaxWidth) {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mhmkMinWidth, mhmkMaxWidth, width)
		}
		if !mhmkInRange(depth, mhmkMinDepth, mhmkMaxDepth) {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mhmkMinDepth, mhmkMaxDepth, depth)
		}
		if !mhmkInRange(height, mhmkMinHeight, mhmkMaxHeight) {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mhmkMinHeight, mhmkMaxHeight, height)
		}

		opts := mhmkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Pillow: pillow,
			Seed:   seed,
		}

		rep, err := mhmkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhmkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhammock"},
			mhmkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, pillow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Pillow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhmkValidStyle(style string) bool {
	switch style {
	case "stand", "pirate", "camp":
		return true
	default:
		return false
	}
}

func mhmkInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mhmkRNG struct {
	state uint64
}

func mhmkNewRNG(seed int64) *mhmkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhmkRNG{state: s}
}

func (r *mhmkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhmkRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mhmkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// PBR Materials
// -----------------------------------------------------------------------------

type mhmkMatSpec struct {
	name      string
	color     [3]float32
	roughness float32
	metallic  float32
}

type mhmkPalette struct {
	wood          mhmkMatSpec
	canvasPrimary mhmkMatSpec
	canvasStripe  mhmkMatSpec
	rope          mhmkMatSpec
	iron          mhmkMatSpec
	bedding       mhmkMatSpec
	tarp          mhmkMatSpec
}

func mhmkPaletteForStyle(style string) mhmkPalette {
	switch style {
	case "pirate":
		return mhmkPalette{
			wood:          mhmkMatSpec{name: "oak_timber", color: [3]float32{0.27, 0.19, 0.12}, roughness: 0.78, metallic: 0.0},
			canvasPrimary: mhmkMatSpec{name: "hemp_canvas", color: [3]float32{0.68, 0.61, 0.48}, roughness: 0.90, metallic: 0.0},
			canvasStripe:  mhmkMatSpec{name: "nautical_trim", color: [3]float32{0.18, 0.25, 0.34}, roughness: 0.86, metallic: 0.0},
			rope:          mhmkMatSpec{name: "braided_hemp_rope", color: [3]float32{0.56, 0.45, 0.28}, roughness: 0.92, metallic: 0.0},
			iron:          mhmkMatSpec{name: "forged_iron", color: [3]float32{0.19, 0.20, 0.22}, roughness: 0.48, metallic: 0.84},
			bedding:       mhmkMatSpec{name: "wool_blanket", color: [3]float32{0.46, 0.17, 0.15}, roughness: 0.93, metallic: 0.0},
			tarp:          mhmkMatSpec{name: "ripstop_tarp", color: [3]float32{0.24, 0.31, 0.20}, roughness: 0.54, metallic: 0.05},
		}
	case "camp":
		return mhmkPalette{
			wood:          mhmkMatSpec{name: "camp_pole", color: [3]float32{0.34, 0.26, 0.17}, roughness: 0.72, metallic: 0.05},
			canvasPrimary: mhmkMatSpec{name: "expedition_nylon", color: [3]float32{0.23, 0.34, 0.24}, roughness: 0.68, metallic: 0.04},
			canvasStripe:  mhmkMatSpec{name: "mosquito_mesh_trim", color: [3]float32{0.16, 0.18, 0.17}, roughness: 0.82, metallic: 0.0},
			rope:          mhmkMatSpec{name: "paracord_rope", color: [3]float32{0.64, 0.56, 0.36}, roughness: 0.84, metallic: 0.0},
			iron:          mhmkMatSpec{name: "forged_iron", color: [3]float32{0.26, 0.28, 0.30}, roughness: 0.38, metallic: 0.88},
			bedding:       mhmkMatSpec{name: "sleeping_pad", color: [3]float32{0.72, 0.36, 0.16}, roughness: 0.70, metallic: 0.02},
			tarp:          mhmkMatSpec{name: "olive_ripstop_tarp", color: [3]float32{0.22, 0.29, 0.18}, roughness: 0.46, metallic: 0.06},
		}
	default: // stand
		return mhmkPalette{
			wood:          mhmkMatSpec{name: "laminated_teak", color: [3]float32{0.56, 0.34, 0.16}, roughness: 0.46, metallic: 0.0},
			canvasPrimary: mhmkMatSpec{name: "cotton_canvas_coral", color: [3]float32{0.76, 0.31, 0.22}, roughness: 0.88, metallic: 0.0},
			canvasStripe:  mhmkMatSpec{name: "cotton_canvas_cream", color: [3]float32{0.91, 0.87, 0.78}, roughness: 0.88, metallic: 0.0},
			rope:          mhmkMatSpec{name: "braided_hemp_rope", color: [3]float32{0.74, 0.65, 0.47}, roughness: 0.90, metallic: 0.0},
			iron:          mhmkMatSpec{name: "forged_iron", color: [3]float32{0.22, 0.23, 0.25}, roughness: 0.42, metallic: 0.86},
			bedding:       mhmkMatSpec{name: "headrest_pillow", color: [3]float32{0.18, 0.48, 0.52}, roughness: 0.86, metallic: 0.0},
			tarp:          mhmkMatSpec{name: "ripstop_tarp", color: [3]float32{0.24, 0.31, 0.20}, roughness: 0.50, metallic: 0.05},
		}
	}
}

// -----------------------------------------------------------------------------
// Vector Math & Mesh Builder
// -----------------------------------------------------------------------------

type mhmkV3 [3]float64

func mhmkAdd(a, b mhmkV3) mhmkV3           { return mhmkV3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mhmkSub(a, b mhmkV3) mhmkV3           { return mhmkV3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mhmkScale(a mhmkV3, s float64) mhmkV3 { return mhmkV3{a[0] * s, a[1] * s, a[2] * s} }
func mhmkDot(a, b mhmkV3) float64          { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func mhmkCross(a, b mhmkV3) mhmkV3 {
	return mhmkV3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}
func mhmkLen(a mhmkV3) float64 { return math.Sqrt(mhmkDot(a, a)) }
func mhmkNorm(a mhmkV3) mhmkV3 {
	l := mhmkLen(a)
	if l < 1e-12 {
		return mhmkV3{0, 1, 0}
	}
	return mhmkScale(a, 1.0/l)
}
func mhmkLerp(a, b mhmkV3, t float64) mhmkV3 {
	return mhmkV3{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

type mhmkMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhmkParts struct {
	wood          *mhmkMesh
	canvasPrimary *mhmkMesh
	canvasStripe  *mhmkMesh
	rope          *mhmkMesh
	iron          *mhmkMesh
	bedding       *mhmkMesh
	tarp          *mhmkMesh
}

func mhmkNewParts() *mhmkParts {
	return &mhmkParts{
		wood:          &mhmkMesh{},
		canvasPrimary: &mhmkMesh{},
		canvasStripe:  &mhmkMesh{},
		rope:          &mhmkMesh{},
		iron:          &mhmkMesh{},
		bedding:       &mhmkMesh{},
		tarp:          &mhmkMesh{},
	}
}

func (m *mhmkMesh) addVert(p, n mhmkV3, u, v float64) uint32 {
	n = mhmkNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhmkMesh) addQuadFlat(p0, p1, p2, p3 mhmkV3, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := mhmkSub(p1, p0)
	e2 := mhmkSub(p2, p0)
	n := mhmkCross(e1, e2)
	if mhmkLen(n) < 1e-12 {
		e2 = mhmkSub(p3, p0)
		n = mhmkCross(e1, e2)
		if mhmkLen(n) < 1e-12 {
			return
		}
	}
	n = mhmkNorm(n)
	i0 := m.addVert(p0, n, uv0[0], uv0[1])
	i1 := m.addVert(p1, n, uv1[0], uv1[1])
	i2 := m.addVert(p2, n, uv2[0], uv2[1])
	i3 := m.addVert(p3, n, uv3[0], uv3[1])
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mhmkMesh) addBox(center, halfExt mhmkV3) {
	m.addOrientedBox(center, mhmkV3{1, 0, 0}, mhmkV3{0, 1, 0}, mhmkV3{0, 0, 1}, halfExt)
}

func (m *mhmkMesh) addOrientedBox(center, ax, ay, az, halfExt mhmkV3) {
	ax = mhmkNorm(ax)
	ay = mhmkNorm(ay)
	az = mhmkNorm(az)
	hx, hy, hz := halfExt[0], halfExt[1], halfExt[2]
	pt := func(sx, sy, sz float64) mhmkV3 {
		return mhmkAdd(center, mhmkAdd(mhmkScale(ax, sx*hx), mhmkAdd(mhmkScale(ay, sy*hy), mhmkScale(az, sz*hz))))
	}
	c000 := pt(-1, -1, -1)
	c100 := pt(1, -1, -1)
	c110 := pt(1, 1, -1)
	c010 := pt(-1, 1, -1)
	c001 := pt(-1, -1, 1)
	c101 := pt(1, -1, 1)
	c111 := pt(1, 1, 1)
	c011 := pt(-1, 1, 1)

	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// +Z
	m.addQuadFlat(c001, c101, c111, c011, u00, u10, u11, u01)
	// -Z
	m.addQuadFlat(c100, c000, c010, c110, u00, u10, u11, u01)
	// +X
	m.addQuadFlat(c101, c100, c110, c111, u00, u10, u11, u01)
	// -X
	m.addQuadFlat(c000, c001, c011, c010, u00, u10, u11, u01)
	// +Y
	m.addQuadFlat(c011, c111, c110, c010, u00, u10, u11, u01)
	// -Y
	m.addQuadFlat(c000, c100, c101, c001, u00, u10, u11, u01)
}

func (m *mhmkMesh) addCylinder(p0, p1 mhmkV3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 6
	}
	axis := mhmkSub(p1, p0)
	length := mhmkLen(axis)
	if length < 1e-9 {
		return
	}
	t := mhmkScale(axis, 1.0/length)
	ref := mhmkV3{0, 1, 0}
	if math.Abs(mhmkDot(t, ref)) > 0.92 {
		ref = mhmkV3{1, 0, 0}
	}
	u := mhmkNorm(mhmkCross(t, ref))
	v := mhmkNorm(mhmkCross(t, u))

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mhmkAdd(mhmkScale(u, ca), mhmkScale(v, sa))
		q0 := mhmkAdd(p0, mhmkScale(dir, r0))
		q1 := mhmkAdd(p1, mhmkScale(dir, r1))
		uCoord := float64(i) / float64(segs)
		m.addVert(q0, dir, uCoord, 0)
		m.addVert(q1, dir, uCoord, length)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		m.indices = append(m.indices, a, c, d, a, d, b)
	}

	if capEnds {
		// Bottom cap (normal = -t)
		nBot := mhmkScale(t, -1)
		cBot := m.addVert(p0, nBot, 0.5, 0.5)
		ringBot := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mhmkAdd(mhmkScale(u, ca), mhmkScale(v, sa))
			q := mhmkAdd(p0, mhmkScale(dir, r0))
			m.addVert(q, nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cBot, ringBot+uint32(i+1), ringBot+uint32(i))
		}

		// Top cap (normal = +t)
		cTop := m.addVert(p1, t, 0.5, 0.5)
		ringTop := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mhmkAdd(mhmkScale(u, ca), mhmkScale(v, sa))
			q := mhmkAdd(p1, mhmkScale(dir, r1))
			m.addVert(q, t, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cTop, ringTop+uint32(i), ringTop+uint32(i+1))
		}
	}
}

// addTube sweeps a circular tube along a 3D polyline using parallel-transport frames.
func (m *mhmkMesh) addTube(pts []mhmkV3, radius float64, radialSegs int, capEnds bool) {
	nPts := len(pts)
	if nPts < 2 || radialSegs < 3 {
		return
	}
	tangents := make([]mhmkV3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = mhmkNorm(mhmkSub(pts[1], pts[0]))
		case i == nPts-1:
			tangents[i] = mhmkNorm(mhmkSub(pts[nPts-1], pts[nPts-2]))
		default:
			tangents[i] = mhmkNorm(mhmkSub(pts[i+1], pts[i-1]))
		}
	}

	normals := make([]mhmkV3, nPts)
	binormals := make([]mhmkV3, nPts)
	ref := mhmkV3{0, 1, 0}
	if math.Abs(mhmkDot(tangents[0], ref)) > 0.92 {
		ref = mhmkV3{0, 0, 1}
	}
	normals[0] = mhmkNorm(mhmkCross(tangents[0], ref))
	binormals[0] = mhmkNorm(mhmkCross(tangents[0], normals[0]))
	for i := 1; i < nPts; i++ {
		proj := mhmkSub(normals[i-1], mhmkScale(tangents[i], mhmkDot(normals[i-1], tangents[i])))
		if mhmkLen(proj) < 1e-6 {
			ref2 := mhmkV3{0, 1, 0}
			if math.Abs(mhmkDot(tangents[i], ref2)) > 0.92 {
				ref2 = mhmkV3{0, 0, 1}
			}
			normals[i] = mhmkNorm(mhmkCross(tangents[i], ref2))
		} else {
			normals[i] = mhmkNorm(proj)
		}
		binormals[i] = mhmkNorm(mhmkCross(tangents[i], normals[i]))
	}

	base := uint32(len(m.positions))
	stride := uint32(radialSegs + 1)
	arcLen := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			arcLen += mhmkLen(mhmkSub(pts[i], pts[i-1]))
		}
		for j := 0; j <= radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mhmkAdd(mhmkScale(normals[i], ca), mhmkScale(binormals[i], sa))
			p := mhmkAdd(pts[i], mhmkScale(dir, radius))
			m.addVert(p, dir, float64(j)/float64(radialSegs), arcLen*4.0)
		}
	}
	for i := 0; i < nPts-1; i++ {
		r0 := base + uint32(i)*stride
		r1 := r0 + stride
		for j := 0; j < radialSegs; j++ {
			a := r0 + uint32(j)
			b := a + 1
			c := r1 + uint32(j)
			d := c + 1
			m.indices = append(m.indices, a, c, d, a, d, b)
		}
	}

	if capEnds {
		// Start cap
		nStart := mhmkScale(tangents[0], -1)
		c0 := m.addVert(pts[0], nStart, 0.5, 0.5)
		ring0 := uint32(len(m.positions))
		for j := 0; j <= radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			dir := mhmkAdd(mhmkScale(normals[0], math.Cos(ang)), mhmkScale(binormals[0], math.Sin(ang)))
			m.addVert(mhmkAdd(pts[0], mhmkScale(dir, radius)), nStart, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < radialSegs; j++ {
			m.indices = append(m.indices, c0, ring0+uint32(j+1), ring0+uint32(j))
		}
		// End cap
		last := nPts - 1
		c1 := m.addVert(pts[last], tangents[last], 0.5, 0.5)
		ring1 := uint32(len(m.positions))
		for j := 0; j <= radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			dir := mhmkAdd(mhmkScale(normals[last], math.Cos(ang)), mhmkScale(binormals[last], math.Sin(ang)))
			m.addVert(mhmkAdd(pts[last], mhmkScale(dir, radius)), tangents[last], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < radialSegs; j++ {
			m.indices = append(m.indices, c1, ring1+uint32(j), ring1+uint32(j+1))
		}
	}
}

// addBeamAlongCurve sweeps a rectangular timber beam along a 3D curve whose lateral axis is sideAxis.
func (m *mhmkMesh) addBeamAlongCurve(pts []mhmkV3, sideAxis mhmkV3, widthZ, thickY float64) {
	nPts := len(pts)
	if nPts < 2 {
		return
	}
	sideAxis = mhmkNorm(sideAxis)
	hw := widthZ * 0.5
	ht := thickY * 0.5

	// Compute frame at each point: tangent along curve, up = sideAxis x tangent (or tangent x sideAxis).
	rings := make([][4]mhmkV3, nPts)
	for i := 0; i < nPts; i++ {
		var tan mhmkV3
		switch {
		case i == 0:
			tan = mhmkNorm(mhmkSub(pts[1], pts[0]))
		case i == nPts-1:
			tan = mhmkNorm(mhmkSub(pts[nPts-1], pts[nPts-2]))
		default:
			tan = mhmkNorm(mhmkSub(pts[i+1], pts[i-1]))
		}
		up := mhmkNorm(mhmkCross(sideAxis, tan))
		if up[1] < 0 {
			up = mhmkScale(up, -1)
		}
		s := mhmkNorm(mhmkCross(tan, up))
		p := pts[i]
		// 4 corners in CCW order looking down +tan: (-s,-up), (+s,-up), (+s,+up), (-s,+up)
		rings[i][0] = mhmkAdd(p, mhmkAdd(mhmkScale(s, -hw), mhmkScale(up, -ht)))
		rings[i][1] = mhmkAdd(p, mhmkAdd(mhmkScale(s, hw), mhmkScale(up, -ht)))
		rings[i][2] = mhmkAdd(p, mhmkAdd(mhmkScale(s, hw), mhmkScale(up, ht)))
		rings[i][3] = mhmkAdd(p, mhmkAdd(mhmkScale(s, -hw), mhmkScale(up, ht)))
	}

	arc := 0.0
	for i := 0; i < nPts-1; i++ {
		segLen := mhmkLen(mhmkSub(pts[i+1], pts[i]))
		v0, v1 := arc, arc+segLen
		arc = v1
		for k := 0; k < 4; k++ {
			kn := (k + 1) % 4
			p0 := rings[i][k]
			p1 := rings[i][kn]
			p2 := rings[i+1][kn]
			p3 := rings[i+1][k]
			m.addQuadFlat(p0, p3, p2, p1, [2]float64{0, v0}, [2]float64{0, v1}, [2]float64{1, v1}, [2]float64{1, v0})
		}
	}
	// End caps
	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	m.addQuadFlat(rings[0][0], rings[0][1], rings[0][2], rings[0][3], u00, u01, u11, u10)
	last := nPts - 1
	m.addQuadFlat(rings[last][0], rings[last][3], rings[last][2], rings[last][1], u00, u01, u11, u10)
}

func (m *mhmkMesh) addTorus(center, axis mhmkV3, majorR, minorR float64, majorSegs, minorSegs int) {
	axis = mhmkNorm(axis)
	ref := mhmkV3{0, 1, 0}
	if math.Abs(mhmkDot(axis, ref)) > 0.92 {
		ref = mhmkV3{1, 0, 0}
	}
	u := mhmkNorm(mhmkCross(axis, ref))
	v := mhmkNorm(mhmkCross(axis, u))

	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mhmkAdd(mhmkScale(u, ct), mhmkScale(v, st))
		ringCenter := mhmkAdd(center, mhmkScale(radDir, majorR))
		for j := 0; j <= minorSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mhmkAdd(mhmkScale(radDir, cp), mhmkScale(axis, sp))
			p := mhmkAdd(ringCenter, mhmkScale(n, minorR))
			m.addVert(p, n, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
		}
	}
	for i := 0; i < majorSegs; i++ {
		r0 := base + uint32(i)*stride
		r1 := r0 + stride
		for j := 0; j < minorSegs; j++ {
			a := r0 + uint32(j)
			b := a + 1
			c := r1 + uint32(j)
			d := c + 1
			m.indices = append(m.indices, a, c, d, a, d, b)
		}
	}
}

// addThickSurface builds a smooth double-sided solid cloth shell from a (nu+1) x (nv+1) grid of surface points.
// Optionally splits stripes across two meshes (primaryMesh and stripeMesh) along the V bands.
func mhmkAddThickCloth(primaryMesh, stripeMesh *mhmkMesh, grid [][]mhmkV3, thickness float64, stripes int) {
	nu := len(grid) - 1
	if nu < 1 {
		return
	}
	nv := len(grid[0]) - 1
	if nv < 1 {
		return
	}

	// Compute smooth per-vertex normals on the grid.
	normals := make([][]mhmkV3, nu+1)
	for i := 0; i <= nu; i++ {
		normals[i] = make([]mhmkV3, nv+1)
		for j := 0; j <= nv; j++ {
			i0, i1 := max(0, i-1), min(nu, i+1)
			j0, j1 := max(0, j-1), min(nv, j+1)
			du := mhmkSub(grid[i1][j], grid[i0][j])
			dv := mhmkSub(grid[i][j1], grid[i][j0])
			n := mhmkCross(dv, du)
			if mhmkLen(n) < 1e-10 {
				n = mhmkV3{0, 1, 0}
			}
			n = mhmkNorm(n)
			if n[1] < 0 {
				n = mhmkScale(n, -1)
			}
			normals[i][j] = n
		}
	}

	halfT := thickness * 0.5
	top := make([][]mhmkV3, nu+1)
	bot := make([][]mhmkV3, nu+1)
	for i := 0; i <= nu; i++ {
		top[i] = make([]mhmkV3, nv+1)
		bot[i] = make([]mhmkV3, nv+1)
		for j := 0; j <= nv; j++ {
			off := mhmkScale(normals[i][j], halfT)
			top[i][j] = mhmkAdd(grid[i][j], off)
			bot[i][j] = mhmkSub(grid[i][j], off)
		}
	}

	meshForBand := func(j int) *mhmkMesh {
		if stripeMesh == nil || stripes <= 1 {
			return primaryMesh
		}
		band := (j * stripes) / nv
		if band%2 == 1 {
			return stripeMesh
		}
		return primaryMesh
	}

	// Emit top and bottom quads band by band with smooth normals.
	for j := 0; j < nv; j++ {
		target := meshForBand(j)
		v0 := float64(j) / float64(nv)
		v1 := float64(j+1) / float64(nv)
		for i := 0; i < nu; i++ {
			u0 := float64(i) / float64(nu)
			u1 := float64(i+1) / float64(nu)

			// Top face (+normal)
			t00 := target.addVert(top[i][j], normals[i][j], u0, v0)
			t10 := target.addVert(top[i+1][j], normals[i+1][j], u1, v0)
			t11 := target.addVert(top[i+1][j+1], normals[i+1][j+1], u1, v1)
			t01 := target.addVert(top[i][j+1], normals[i][j+1], u0, v1)
			target.indices = append(target.indices, t00, t01, t11, t00, t11, t10)

			// Bottom face (-normal)
			b00 := target.addVert(bot[i][j], mhmkScale(normals[i][j], -1), u0, v0)
			b10 := target.addVert(bot[i+1][j], mhmkScale(normals[i+1][j], -1), u1, v0)
			b11 := target.addVert(bot[i+1][j+1], mhmkScale(normals[i+1][j+1], -1), u1, v1)
			b01 := target.addVert(bot[i][j+1], mhmkScale(normals[i][j+1], -1), u0, v1)
			target.indices = append(target.indices, b00, b10, b11, b00, b11, b01)
		}
	}

	// Stitch perimeter hems so the cloth is a watertight solid.
	for i := 0; i < nu; i++ {
		u0 := float64(i) / float64(nu)
		u1 := float64(i+1) / float64(nu)
		// j = 0 edge
		m0 := meshForBand(0)
		m0.addQuadFlat(bot[i][0], top[i][0], top[i+1][0], bot[i+1][0],
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// j = nv edge
		m1 := meshForBand(nv - 1)
		m1.addQuadFlat(top[i][nv], bot[i][nv], bot[i+1][nv], top[i+1][nv],
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
	for j := 0; j < nv; j++ {
		target := meshForBand(j)
		v0 := float64(j) / float64(nv)
		v1 := float64(j+1) / float64(nv)
		// i = 0 edge
		target.addQuadFlat(top[0][j], bot[0][j], bot[0][j+1], top[0][j+1],
			[2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1})
		// i = nu edge
		target.addQuadFlat(bot[nu][j], top[nu][j], top[nu][j+1], bot[nu][j+1],
			[2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1})
	}
}

// addBolsterPillow builds a soft pinched ellipsoid/bolster pillow oriented in a local frame.
func (m *mhmkMesh) addBolsterPillow(center, ax, ay, az mhmkV3, rx, ry, rz float64, uSegs, vSegs int) {
	ax = mhmkNorm(ax)
	ay = mhmkNorm(ay)
	az = mhmkNorm(az)
	base := uint32(len(m.positions))
	stride := uint32(vSegs + 1)
	for i := 0; i <= uSegs; i++ {
		theta := math.Pi * float64(i) / float64(uSegs) // 0..pi along az (length of bolster)
		st, ct := math.Sin(theta), math.Cos(theta)
		// Slight bolster flattening at ends
		profile := math.Pow(st, 0.72)
		for j := 0; j <= vSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(vSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			lx := rx * profile * cp
			ly := ry * profile * sp
			lz := rz * ct
			p := mhmkAdd(center, mhmkAdd(mhmkScale(ax, lx), mhmkAdd(mhmkScale(ay, ly), mhmkScale(az, lz))))
			nx := cp * st / math.Max(rx, 1e-4)
			ny := sp * st / math.Max(ry, 1e-4)
			nz := ct / math.Max(rz, 1e-4)
			n := mhmkNorm(mhmkAdd(mhmkScale(ax, nx), mhmkAdd(mhmkScale(ay, ny), mhmkScale(az, nz))))
			m.addVert(p, n, float64(i)/float64(uSegs), float64(j)/float64(vSegs))
		}
	}
	for i := 0; i < uSegs; i++ {
		r0 := base + uint32(i)*stride
		r1 := r0 + stride
		for j := 0; j < vSegs; j++ {
			a := r0 + uint32(j)
			b := a + 1
			c := r1 + uint32(j)
			d := c + 1
			m.indices = append(m.indices, a, c, d, a, d, b)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 1: Tropical Beach Canvas Hammock on Curved Laminated-Teak Stand
// -----------------------------------------------------------------------------

func mhmkBuildStand(p *mhmkParts, opts mhmkOptions, rng *mhmkRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	// 1. Curved laminated-teak central arc beam.
	arcSegs := 28
	arcPts := make([]mhmkV3, arcSegs+1)
	beamThickY := math.Max(0.065, H*0.055)
	beamWidthZ := math.Max(0.075, D*0.072)
	baseClearance := beamThickY*0.5 + 0.045
	tipY := H - beamThickY*0.5
	for i := 0; i <= arcSegs; i++ {
		t := -1.0 + 2.0*float64(i)/float64(arcSegs) // -1..+1
		x := t * halfW
		// Smooth upward sweeping laminated-wood arc
		y := baseClearance + (tipY-baseClearance)*math.Pow(math.Abs(t), 2.15)
		arcPts[i] = mhmkV3{x, y, 0}
	}
	p.wood.addBeamAlongCurve(arcPts, mhmkV3{0, 0, 1}, beamWidthZ, beamThickY)

	// 2. Twin flared lateral stabilizer skids with upturned ends & foot pads grounded at y=0.
	skidOffsetX := halfW * 0.62
	skidY := baseClearance + (tipY-baseClearance)*math.Pow(0.62, 2.15)
	skidW := math.Max(0.06, W*0.022)
	skidH := math.Max(0.055, H*0.042)
	for _, side := range []float64{-1, 1} {
		sx := side * skidOffsetX
		// Cross-skid sweeping along Z from -halfD to +halfD
		skidSegs := 14
		skidPts := make([]mhmkV3, skidSegs+1)
		for i := 0; i <= skidSegs; i++ {
			tz := -1.0 + 2.0*float64(i)/float64(skidSegs)
			z := tz * halfD
			// Slight arch in center, resting low near ends, with tiny upturned toes
			y := skidH*0.5 + 0.015 + 0.04*math.Pow(math.Abs(tz), 3.0) + (skidY-skidH*0.6-0.02)*math.Exp(-4.5*tz*tz)
			if y < skidH*0.5 {
				y = skidH * 0.5
			}
			skidPts[i] = mhmkV3{sx, y, z}
		}
		p.wood.addBeamAlongCurve(skidPts, mhmkV3{1, 0, 0}, skidW, skidH)

		// Grounded foot pads near the two ends of each skid
		for _, zSign := range []float64{-1, 1} {
			padZ := zSign * halfD * 0.82
			p.iron.addBox(mhmkV3{sx, 0.012, padZ}, mhmkV3{skidW * 0.65, 0.012, 0.065})
		}

		// Forged iron saddle bracket + bolts tying the skid to the main arc
		p.iron.addBox(mhmkV3{sx, skidY - beamThickY*0.15, 0}, mhmkV3{skidW * 0.78, beamThickY * 0.68, beamWidthZ * 0.72})
		for _, bz := range []float64{-1, 1} {
			p.iron.addCylinder(
				mhmkV3{sx, skidY + beamThickY*0.42, bz * beamWidthZ * 0.32},
				mhmkV3{sx, skidY + beamThickY*0.58, bz * beamWidthZ * 0.32},
				0.011, 0.011, 6, true,
			)
		}
	}

	// 3. Iron end-cap plates, hanging O-rings & S-hooks at the two upper arc tips.
	hookX := halfW * 0.90
	hookY := baseClearance + (tipY-baseClearance)*math.Pow(0.90, 2.15) - beamThickY*0.45
	ringR := math.Max(0.028, H*0.022)
	ringTube := math.Max(0.007, H*0.0055)
	for _, side := range []float64{-1, 1} {
		// Bracket collar around arc tip
		p.iron.addBox(mhmkV3{side * hookX, hookY + beamThickY*0.45, 0}, mhmkV3{0.055, beamThickY * 0.62, beamWidthZ * 0.65})
		// Eye pin hanging down
		p.iron.addCylinder(
			mhmkV3{side * hookX, hookY + 0.02, 0},
			mhmkV3{side * hookX, hookY - ringR*0.6, 0},
			ringTube*1.1, ringTube*1.1, 8, true,
		)
		// Forged iron O-ring
		ringCenter := mhmkV3{side * (hookX - ringR*0.5), hookY - ringR*1.2, 0}
		p.iron.addTorus(ringCenter, mhmkV3{0, 0, 1}, ringR, ringTube, 16, 8)
	}

	// 4. Twin hardwood spreader bars and fanned hemp suspension ropes.
	spreaderX := halfW * 0.61
	spreaderY := hookY - ringR*1.2 - H*0.14
	spreaderHalfZ := halfD * 0.74
	spreaderR := math.Max(0.018, D*0.016)
	ropeCount := 9
	ropeRad := math.Max(0.0045, W*0.0016)

	for _, side := range []float64{-1, 1} {
		// Hardwood spreader bar
		p.wood.addCylinder(
			mhmkV3{side * spreaderX, spreaderY, -spreaderHalfZ},
			mhmkV3{side * spreaderX, spreaderY, spreaderHalfZ},
			spreaderR, spreaderR, 10, true,
		)
		// Decorative end caps on spreader bar
		for _, zs := range []float64{-1, 1} {
			p.iron.addCylinder(
				mhmkV3{side * spreaderX, spreaderY, zs * (spreaderHalfZ - 0.015)},
				mhmkV3{side * spreaderX, spreaderY, zs * (spreaderHalfZ + 0.008)},
				spreaderR*1.08, spreaderR*1.08, 10, true,
			)
		}

		// Fanned hemp ropes from iron O-ring to spreader bar
		ringAnchor := mhmkV3{side * (hookX - ringR*1.25), hookY - ringR*1.2, 0}
		for k := 0; k < ropeCount; k++ {
			tz := -1.0 + 2.0*float64(k)/float64(ropeCount-1)
			zTarget := tz * spreaderHalfZ * 0.92
			endPt := mhmkV3{side * spreaderX, spreaderY, zTarget}
			midPt := mhmkLerp(ringAnchor, endPt, 0.5)
			midPt[1] -= H * 0.018
			p.rope.addTube([]mhmkV3{ringAnchor, midPt, endPt}, ropeRad, 6, true)
		}
		// Rope whipping knot around ring
		p.rope.addTorus(mhmkV3{side * (hookX - ringR*1.2), hookY - ringR*1.2, 0}, mhmkV3{1, 0, 0}, ringTube*1.8, ropeRad*1.3, 10, 6)
	}

	// 5. Catenary-draped striped cotton canvas sling between the spreader bars.
	nu, nv := 26, 18
	sagDepth := H * 0.27
	cradleRise := D * 0.055
	phase := rng.rangeF(0, 2*math.Pi)
	wrinkleAmp := rng.rangeF(0.002, 0.005)

	grid := make([][]mhmkV3, nu+1)
	for i := 0; i <= nu; i++ {
		u := float64(i) / float64(nu) // 0..1 along X
		t := -1.0 + 2.0*u             // -1..+1
		x := t * spreaderX
		// Catenary-like sag (0 at ends, sagDepth at center)
		sag := sagDepth * (1.0 - t*t) * (0.86 + 0.14*(1.0-t*t))
		// Slight natural pinch inward near the center of the sling
		widthScale := 1.0 - 0.06*(1.0-t*t)
		grid[i] = make([]mhmkV3, nv+1)
		for j := 0; j <= nv; j++ {
			v := float64(j) / float64(nv)
			tz := -1.0 + 2.0*v
			z := tz * spreaderHalfZ * 0.93 * widthScale
			// Gentle cradle curve along Z
			cradle := cradleRise * (tz*tz - 0.5) * (1.0 - 0.65*t*t)
			wrinkle := wrinkleAmp * math.Sin(u*7.0*math.Pi+phase) * math.Cos(v*3.0*math.Pi) * (1.0 - t*t)
			y := spreaderY - sag + cradle + wrinkle
			grid[i][j] = mhmkV3{x, y, z}
		}
	}
	mhmkAddThickCloth(p.canvasPrimary, p.canvasStripe, grid, 0.012, 9)

	// 6. Bolstered headrest pillow resting near the head spreader bar.
	if opts.Pillow {
		uP := 0.19 + rng.rangeF(-0.015, 0.015)
		tP := -1.0 + 2.0*uP
		px := tP * spreaderX
		sagP := sagDepth * (1.0 - tP*tP) * (0.86 + 0.14*(1.0-tP*tP))
		// Local slope dy/dx of the catenary
		dSagDt := sagDepth * (-2.0*tP*0.86 - 4.0*tP*(1.0-tP*tP)*0.14)
		dyDx := -dSagDt / spreaderX
		tanX := mhmkNorm(mhmkV3{1, dyDx, 0})
		upY := mhmkNorm(mhmkV3{-dyDx, 1, 0})

		pilRx := math.Max(0.11, W*0.042)
		pilRy := math.Max(0.065, H*0.052)
		pilRz := spreaderHalfZ * 0.64
		center := mhmkAdd(mhmkV3{px, spreaderY - sagP + 0.008, 0}, mhmkScale(upY, pilRy*0.82))
		p.bedding.addBolsterPillow(center, tanX, upY, mhmkV3{0, 0, 1}, pilRx, pilRy, pilRz, 14, 12)

		// Tie cords from pillow to head spreader bar
		for _, zs := range []float64{-0.45, 0.45} {
			zTie := zs * spreaderHalfZ
			p.rope.addTube([]mhmkV3{
				mhmkV3{-spreaderX, spreaderY, zTie},
				mhmkAdd(center, mhmkV3{-pilRx * 0.7, 0, zTie * 0.85}),
			}, ropeRad*0.75, 5, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Pirate Ship Below-Deck Rope Hammock
// -----------------------------------------------------------------------------

func mhmkBuildPirate(p *mhmkParts, opts mhmkOptions, rng *mhmkRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	// 1. Twin heavy weathered-oak ship stanchion posts with deck plinths & shipwright knees.
	postX := halfW * 0.90
	postHalf := math.Max(0.055, W*0.022)
	plinthH := math.Max(0.07, H*0.055)
	plinthW := postHalf * 2.4
	plinthD := math.Max(halfD*0.62, postHalf*3.2)

	hookY := H * 0.83
	ringR := math.Max(0.032, H*0.024)
	ringTube := math.Max(0.008, H*0.006)
	ropeRad := math.Max(0.005, W*0.0018)

	for _, side := range []float64{-1, 1} {
		px := side * postX
		// Heavy bolted deck-shoe plinth grounded at y=0
		p.wood.addBox(mhmkV3{px, plinthH * 0.5, 0}, mhmkV3{plinthW, plinthH * 0.5, plinthD})
		// Main vertical oak timber post
		p.wood.addBox(mhmkV3{px, H * 0.5, 0}, mhmkV3{postHalf, H * 0.5, postHalf})
		// Chamfered post cap
		p.wood.addBox(mhmkV3{px, H + 0.015, 0}, mhmkV3{postHalf * 1.15, 0.015, postHalf * 1.15})

		// Diagonal shipwright knee braces (along Z and inward X)
		for _, zs := range []float64{-1, 1} {
			b0 := mhmkV3{px, plinthH, zs * plinthD * 0.72}
			b1 := mhmkV3{px, H * 0.34, zs * postHalf * 0.8}
			p.wood.addBeamAlongCurve([]mhmkV3{b0, b1}, mhmkV3{1, 0, 0}, postHalf*1.1, postHalf*1.1)
		}
		// Iron reinforcement straps around post
		for _, sy := range []float64{H * 0.22, hookY, H * 0.93} {
			p.iron.addBox(mhmkV3{px, sy, 0}, mhmkV3{postHalf * 1.12, 0.022, postHalf * 1.12})
		}

		// Forged iron eyebolt + hanging O-ring facing inward
		inward := -side
		boltStart := mhmkV3{px + inward*postHalf, hookY, 0}
		boltEnd := mhmkV3{px + inward*(postHalf+0.045), hookY, 0}
		p.iron.addCylinder(boltStart, boltEnd, ringTube*1.2, ringTube*1.2, 8, true)
		ringCenter := mhmkV3{px + inward*(postHalf+0.045+ringR*0.85), hookY - ringR*0.2, 0}
		p.iron.addTorus(ringCenter, mhmkV3{0, 0, 1}, ringR, ringTube, 16, 8)
	}

	// 2. Cocoon-shaped weathered hemp-canvas sailor's hammock (gathered ends, no spreader bars).
	slingHalfX := halfW * 0.57
	slingEndY := hookY - H*0.18
	sagDepth := H * 0.33
	cradleRise := D * 0.14
	slingHalfZ := halfD * 0.62
	phase := rng.rangeF(0, 2*math.Pi)
	wrinkleAmp := rng.rangeF(0.003, 0.007)

	nu, nv := 28, 16
	grid := make([][]mhmkV3, nu+1)
	for i := 0; i <= nu; i++ {
		u := float64(i) / float64(nu)
		t := -1.0 + 2.0*u
		x := t * slingHalfX
		sag := sagDepth * (1.0 - t*t) * (0.82 + 0.18*(1.0-t*t))
		// Gathered taper toward both ends
		taper := 0.24 + 0.76*math.Pow(math.Sin(u*math.Pi), 0.62)
		grid[i] = make([]mhmkV3, nv+1)
		for j := 0; j <= nv; j++ {
			v := float64(j) / float64(nv)
			tz := -1.0 + 2.0*v
			z := tz * slingHalfZ * taper
			// Deep nautical cocoon cradle
			cradle := cradleRise * (tz * tz) * (0.35 + 0.65*taper)
			wrinkle := wrinkleAmp * math.Sin(u*9.0*math.Pi+phase) * math.Sin(v*4.0*math.Pi) * (1.0 - t*t)
			y := slingEndY - sag + cradle + wrinkle
			grid[i][j] = mhmkV3{x, y, z}
		}
	}
	// Primary hemp canvas with dark nautical trim edge bands (3 bands: trim, wide hemp center, trim)
	mhmkAddPirateCloth(p.canvasPrimary, p.canvasStripe, grid, 0.014)

	// 3. Braided hemp clew ropes (nettles) fanning from each iron ring to the gathered canvas ends.
	clewCount := 10
	for _, side := range []float64{-1, 1} {
		inward := -side
		ringPt := mhmkV3{side*postX + inward*(postHalf+0.045+ringR*1.65), hookY - ringR*0.2, 0}
		clewKnot := mhmkLerp(ringPt, mhmkV3{side * slingHalfX, slingEndY + cradleRise*0.18, 0}, 0.22)
		// Main suspension lanyard from ring to clew knot
		p.rope.addTube([]mhmkV3{ringPt, clewKnot}, ropeRad*1.75, 8, true)
		// Whipped binding collar at the clew knot
		p.rope.addTorus(clewKnot, mhmkV3{1, 0, 0}, ropeRad*2.4, ropeRad*1.1, 10, 6)

		endIdx := 0
		if side > 0 {
			endIdx = nu
		}
		for k := 0; k < clewCount; k++ {
			jIdx := (k * nv) / (clewCount - 1)
			dst := grid[endIdx][jIdx]
			mid := mhmkLerp(clewKnot, dst, 0.5)
			mid[1] -= H * 0.015
			p.rope.addTube([]mhmkV3{clewKnot, mid, dst}, ropeRad*0.85, 6, true)
		}
	}

	// 4. Rolled wool sailor's blanket resting inside the hammock trough.
	if opts.Pillow {
		uB := 0.28 + rng.rangeF(-0.04, 0.04)
		tB := -1.0 + 2.0*uB
		bx := tB * slingHalfX
		sagB := sagDepth * (1.0 - tB*tB) * (0.82 + 0.18*(1.0-tB*tB))
		rollR := math.Max(0.07, D*0.068)
		rollHalfLen := slingHalfZ * 0.44
		yaw := rng.rangeF(-0.22, 0.22)
		axis := mhmkNorm(mhmkV3{math.Sin(yaw), 0.08, math.Cos(yaw)})
		center := mhmkV3{bx, slingEndY - sagB + rollR + 0.015, 0}
		b0 := mhmkSub(center, mhmkScale(axis, rollHalfLen))
		b1 := mhmkAdd(center, mhmkScale(axis, rollHalfLen))
		p.bedding.addCylinder(b0, b1, rollR, rollR*0.97, 14, true)

		// Two hemp lashing rings around the rolled blanket
		for _, off := range []float64{-0.48, 0.48} {
			c := mhmkAdd(center, mhmkScale(axis, off*rollHalfLen))
			p.rope.addTorus(c, axis, rollR*1.02, ropeRad*1.1, 14, 6)
		}
	}
}

// mhmkAddPirateCloth emits a hammock cloth where the outer border strips use stripeMesh and the wide center uses primaryMesh.
func mhmkAddPirateCloth(primaryMesh, stripeMesh *mhmkMesh, grid [][]mhmkV3, thickness float64) {
	nu := len(grid) - 1
	nv := len(grid[0]) - 1
	if nu < 1 || nv < 1 {
		return
	}
	normals := make([][]mhmkV3, nu+1)
	for i := 0; i <= nu; i++ {
		normals[i] = make([]mhmkV3, nv+1)
		for j := 0; j <= nv; j++ {
			i0, i1 := max(0, i-1), min(nu, i+1)
			j0, j1 := max(0, j-1), min(nv, j+1)
			n := mhmkCross(mhmkSub(grid[i][j1], grid[i][j0]), mhmkSub(grid[i1][j], grid[i0][j]))
			if mhmkLen(n) < 1e-10 {
				n = mhmkV3{0, 1, 0}
			}
			n = mhmkNorm(n)
			if n[1] < 0 {
				n = mhmkScale(n, -1)
			}
			normals[i][j] = n
		}
	}
	halfT := thickness * 0.5
	top := make([][]mhmkV3, nu+1)
	bot := make([][]mhmkV3, nu+1)
	for i := 0; i <= nu; i++ {
		top[i] = make([]mhmkV3, nv+1)
		bot[i] = make([]mhmkV3, nv+1)
		for j := 0; j <= nv; j++ {
			off := mhmkScale(normals[i][j], halfT)
			top[i][j] = mhmkAdd(grid[i][j], off)
			bot[i][j] = mhmkSub(grid[i][j], off)
		}
	}
	meshFor := func(j int) *mhmkMesh {
		if j == 0 || j == nv-1 {
			return stripeMesh
		}
		return primaryMesh
	}
	for j := 0; j < nv; j++ {
		target := meshFor(j)
		v0, v1 := float64(j)/float64(nv), float64(j+1)/float64(nv)
		for i := 0; i < nu; i++ {
			u0, u1 := float64(i)/float64(nu), float64(i+1)/float64(nu)
			t00 := target.addVert(top[i][j], normals[i][j], u0, v0)
			t10 := target.addVert(top[i+1][j], normals[i+1][j], u1, v0)
			t11 := target.addVert(top[i+1][j+1], normals[i+1][j+1], u1, v1)
			t01 := target.addVert(top[i][j+1], normals[i][j+1], u0, v1)
			target.indices = append(target.indices, t00, t01, t11, t00, t11, t10)

			b00 := target.addVert(bot[i][j], mhmkScale(normals[i][j], -1), u0, v0)
			b10 := target.addVert(bot[i+1][j], mhmkScale(normals[i+1][j], -1), u1, v0)
			b11 := target.addVert(bot[i+1][j+1], mhmkScale(normals[i+1][j+1], -1), u1, v1)
			b01 := target.addVert(bot[i][j+1], mhmkScale(normals[i][j+1], -1), u0, v1)
			target.indices = append(target.indices, b00, b10, b11, b00, b11, b01)
		}
	}
	for i := 0; i < nu; i++ {
		u0, u1 := float64(i)/float64(nu), float64(i+1)/float64(nu)
		stripeMesh.addQuadFlat(bot[i][0], top[i][0], top[i+1][0], bot[i+1][0],
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		stripeMesh.addQuadFlat(top[i][nv], bot[i][nv], bot[i+1][nv], top[i+1][nv],
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
	for j := 0; j < nv; j++ {
		target := meshFor(j)
		v0, v1 := float64(j)/float64(nv), float64(j+1)/float64(nv)
		target.addQuadFlat(top[0][j], bot[0][j], bot[0][j+1], top[0][j+1],
			[2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1})
		target.addQuadFlat(bot[nu][j], top[nu][j], top[nu][j+1], bot[nu][j+1],
			[2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1})
	}
}

// -----------------------------------------------------------------------------
// Style 3: Survivalist Jungle Expedition Hammock with A-Frame Rainfly Tarp
// -----------------------------------------------------------------------------

func mhmkBuildCamp(p *mhmkParts, opts mhmkOptions, rng *mhmkRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	poleX := halfW * 0.91
	poleR := math.Max(0.032, W*0.012)
	ridgeY := H * 0.94
	strapY := H * 0.68
	ropeRad := math.Max(0.004, W*0.0014)

	// 1. Twin camp poles with base collars, tree-saver straps, and carabiner rings.
	for _, side := range []float64{-1, 1} {
		px := side * poleX
		// Grounded iron pole base socket
		p.iron.addCylinder(mhmkV3{px, 0, 0}, mhmkV3{px, 0.06, 0}, poleR*1.55, poleR*1.25, 10, true)
		// Main camp pole
		p.wood.addCylinder(mhmkV3{px, 0.04, 0}, mhmkV3{px, H, 0}, poleR*1.08, poleR*0.92, 12, true)
		// Pole top ferrule
		p.iron.addCylinder(mhmkV3{px, ridgeY - 0.02, 0}, mhmkV3{px, H + 0.01, 0}, poleR*1.06, poleR*1.0, 10, true)
		// Tree-saver webbing strap around pole
		p.canvasStripe.addCylinder(mhmkV3{px, strapY - 0.025, 0}, mhmkV3{px, strapY + 0.025, 0}, poleR*1.22, poleR*1.22, 12, true)
		// Forged carabiner O-ring
		ringCenter := mhmkV3{px - side*(poleR*1.3+0.024), strapY, 0}
		p.iron.addTorus(ringCenter, mhmkV3{0, 0, 1}, 0.022, 0.0055, 14, 8)
	}

	// 2. Structural ridgeline cord stretched between the two pole tops.
	ridgePts := make([]mhmkV3, 9)
	for i := 0; i < 9; i++ {
		t := -1.0 + 2.0*float64(i)/8.0
		sag := H * 0.015 * (1.0 - t*t)
		ridgePts[i] = mhmkV3{t * poleX, ridgeY - sag, 0}
	}
	p.rope.addTube(ridgePts, ropeRad*1.1, 6, true)

	// 3. Overhead A-frame ripstop rainfly tarp with catenary eaves & corner guy-lines to ground stakes.
	tarpHalfX := halfW * 0.84
	tarpHalfZ := halfD * 0.88
	eaveY := H * 0.63
	tarpNu, tarpNv := 16, 12
	tarpGrid := make([][]mhmkV3, tarpNu+1)
	for i := 0; i <= tarpNu; i++ {
		u := float64(i) / float64(tarpNu)
		tx := -1.0 + 2.0*u
		x := tx * tarpHalfX
		ridgeSag := H * 0.018 * (1.0 - tx*tx)
		tarpGrid[i] = make([]mhmkV3, tarpNv+1)
		for j := 0; j <= tarpNv; j++ {
			v := float64(j) / float64(tarpNv)
			tz := -1.0 + 2.0*v // -1..+1 across ridge
			az := math.Abs(tz)
			z := tz * tarpHalfZ
			// Crisp A-frame pitch with subtle wind-taut catenary curve along slope
			slopeY := (ridgeY - ridgeSag) + (eaveY-(ridgeY-ridgeSag))*math.Pow(az, 0.92)
			eaveCat := H * 0.028 * (1.0 - tx*tx) * az
			tarpGrid[i][j] = mhmkV3{x, slopeY - eaveCat, z}
		}
	}
	mhmkAddThickCloth(p.tarp, nil, tarpGrid, 0.007, 1)

	// Corner guy-lines & forged iron ground stakes
	for _, xs := range []float64{-1, 1} {
		for _, zs := range []float64{-1, 1} {
			corner := mhmkV3{xs * tarpHalfX, eaveY, zs * tarpHalfZ}
			stake := mhmkV3{xs * math.Min(halfW, tarpHalfX+0.16), 0.02, zs * math.Min(halfD*1.08, tarpHalfZ+0.24)}
			p.rope.addTube([]mhmkV3{corner, stake}, ropeRad*0.8, 5, true)
			// Angled iron tent stake grounded at y=0
			stakeTop := mhmkV3{stake[0] + xs*0.02, 0.11, stake[2] + zs*0.03}
			stakeBot := mhmkV3{stake[0] - xs*0.01, 0.0, stake[2] - zs*0.01}
			p.iron.addCylinder(stakeBot, stakeTop, 0.007, 0.007, 6, true)
		}
	}

	// 4. Jungle expedition hammock body slung from pole straps.
	slingHalfX := halfW * 0.62
	slingEndY := strapY - H*0.07
	sagDepth := H * 0.29
	cradleRise := D * 0.11
	slingHalfZ := halfD * 0.46
	phase := rng.rangeF(0, 2*math.Pi)
	wrinkleAmp := rng.rangeF(0.002, 0.005)

	nu, nv := 26, 14
	grid := make([][]mhmkV3, nu+1)
	for i := 0; i <= nu; i++ {
		u := float64(i) / float64(nu)
		t := -1.0 + 2.0*u
		x := t * slingHalfX
		sag := sagDepth * (1.0 - t*t) * (0.85 + 0.15*(1.0-t*t))
		taper := 0.22 + 0.78*math.Pow(math.Sin(u*math.Pi), 0.65)
		grid[i] = make([]mhmkV3, nv+1)
		for j := 0; j <= nv; j++ {
			v := float64(j) / float64(nv)
			tz := -1.0 + 2.0*v
			z := tz * slingHalfZ * taper
			cradle := cradleRise * (tz * tz) * (0.35 + 0.65*taper)
			wrinkle := wrinkleAmp * math.Sin(u*8.0*math.Pi+phase) * math.Cos(v*3.0*math.Pi) * (1.0 - t*t)
			y := slingEndY - sag + cradle + wrinkle
			grid[i][j] = mhmkV3{x, y, z}
		}
	}
	mhmkAddPirateCloth(p.canvasPrimary, p.canvasStripe, grid, 0.011)

	// Suspension paracords from carabiners to gathered hammock ends
	for _, side := range []float64{-1, 1} {
		carabiner := mhmkV3{side * (poleX - poleR*1.3 - 0.044), strapY, 0}
		endIdx := 0
		if side > 0 {
			endIdx = nu
		}
		for _, jIdx := range []int{0, nv / 3, (2 * nv) / 3, nv} {
			p.rope.addTube([]mhmkV3{carabiner, grid[endIdx][jIdx]}, ropeRad*1.05, 6, true)
		}
	}

	// 5. Mosquito-net canopy ribs arching from hammock side edges up to the ridgeline.
	bugApexY := ridgeY - H*0.09
	for _, frac := range []float64{0.22, 0.42, 0.58, 0.78} {
		idx := int(math.Round(frac * float64(nu)))
		leftEdge := grid[idx][0]
		rightEdge := grid[idx][nv]
		apex := mhmkV3{leftEdge[0], bugApexY, 0}
		p.canvasStripe.addTube([]mhmkV3{
			leftEdge,
			mhmkV3{leftEdge[0], (leftEdge[1] + bugApexY) * 0.54, leftEdge[2] * 0.65},
			apex,
			mhmkV3{rightEdge[0], (rightEdge[1] + bugApexY) * 0.54, rightEdge[2] * 0.65},
			rightEdge,
		}, ropeRad*1.2, 6, true)
	}
	// Longitudinal mosquito-net spine cord under ridgeline
	p.canvasStripe.addTube([]mhmkV3{
		mhmkV3{-slingHalfX * 0.82, slingEndY + 0.04, 0},
		mhmkV3{-slingHalfX * 0.56, bugApexY, 0},
		mhmkV3{slingHalfX * 0.56, bugApexY, 0},
		mhmkV3{slingHalfX * 0.82, slingEndY + 0.04, 0},
	}, ropeRad*1.25, 6, true)

	// 6. Quilted sleeping pad conformed to the hammock trough + compact camp pillow.
	if opts.Pillow {
		padNu, padNv := 16, 8
		padHalfX := slingHalfX * 0.62
		padHalfZ := slingHalfZ * 0.56
		padGrid := make([][]mhmkV3, padNu+1)
		for i := 0; i <= padNu; i++ {
			u := float64(i) / float64(padNu)
			tx := (-1.0 + 2.0*u) * (padHalfX / slingHalfX)
			x := tx * slingHalfX
			sag := sagDepth * (1.0 - tx*tx) * (0.85 + 0.15*(1.0-tx*tx))
			// Quilted horizontal baffles
			baffle := 0.010 * math.Abs(math.Sin(u*7.0*math.Pi))
			padGrid[i] = make([]mhmkV3, padNv+1)
			for j := 0; j <= padNv; j++ {
				v := float64(j) / float64(padNv)
				tz := -1.0 + 2.0*v
				z := tz * padHalfZ
				cradle := cradleRise * (tz * tz) * 0.45
				y := slingEndY - sag + cradle + 0.022 + baffle
				padGrid[i][j] = mhmkV3{x, y, z}
			}
		}
		mhmkAddThickCloth(p.bedding, nil, padGrid, 0.028, 1)

		// Compact camp pillow at head end of sleeping pad
		px := -padHalfX * 0.72
		txP := px / slingHalfX
		sagP := sagDepth * (1.0 - txP*txP) * (0.85 + 0.15*(1.0-txP*txP))
		p.bedding.addBolsterPillow(
			mhmkV3{px, slingEndY - sagP + 0.085, rng.rangeF(-0.02, 0.02)},
			mhmkV3{1, 0.2, 0}, mhmkV3{-0.2, 1, 0}, mhmkV3{0, 0, 1},
			0.11, 0.05, padHalfZ*0.65, 10, 10,
		)
	}
}

// -----------------------------------------------------------------------------
// Assembly, Grounding & GLB Export
// -----------------------------------------------------------------------------

func mhmkBuild(opts mhmkOptions) (*scenemodel.Built, mhmkReport, error) {
	if !mhmkValidStyle(opts.Style) {
		return nil, mhmkReport{}, fmt.Errorf("gen mesh hammock: unsupported style %q", opts.Style)
	}
	rng := mhmkNewRNG(opts.Seed)
	pal := mhmkPaletteForStyle(opts.Style)
	p := mhmkNewParts()

	switch opts.Style {
	case "pirate":
		mhmkBuildPirate(p, opts, rng)
	case "camp":
		mhmkBuildCamp(p, opts, rng)
	default:
		mhmkBuildStand(p, opts, rng)
	}

	type mhmkEntry struct {
		spec mhmkMatSpec
		sub  *mhmkMesh
	}
	entries := []mhmkEntry{
		{pal.wood, p.wood},
		{pal.canvasPrimary, p.canvasPrimary},
		{pal.canvasStripe, p.canvasStripe},
		{pal.rope, p.rope},
		{pal.iron, p.iron},
		{pal.bedding, p.bedding},
		{pal.tarp, p.tarp},
	}

	// Ground cleanly at y = 0.
	minY := math.Inf(1)
	for _, e := range entries {
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	yOff := float32(minY)
	for _, e := range entries {
		for i := range e.sub.positions {
			e.sub.positions[i].Y -= yOff
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.spec.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1,
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hammock")
	if err := root.AddChild(node); err != nil {
		return nil, mhmkReport{}, fmt.Errorf("gen mesh hammock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hammock": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hammock",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mhmkReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Pillow:    opts.Pillow,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhmkCleanVec3(bMin),
		BoundsMax: mhmkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhmkCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mhmkWriteGLB(outPath string, opts mhmkOptions) (mhmkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhmkReport{}, errors.New("gen mesh hammock: output path is required")
	}

	built, rep, err := mhmkBuild(opts)
	if err != nil {
		return mhmkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhmkReport{}, fmt.Errorf("gen mesh hammock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhmkReport{}, fmt.Errorf("gen mesh hammock: mkdir: %w", err)
	}
	if err := mhmkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhmkReport{}, fmt.Errorf("gen mesh hammock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mhmkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhammock-*.tmp")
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
