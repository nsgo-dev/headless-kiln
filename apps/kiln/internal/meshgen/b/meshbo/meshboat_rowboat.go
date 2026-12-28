package meshbo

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrwbtDefaultStyle = "dinghy"
	mrwbtDefaultOars  = true
	mrwbtDefaultSeed  = int64(1)
	mrwbtMinDim       = 0.2
	mrwbtMaxDim       = 50.0
)

type mrwbtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Oars   bool
	Seed   int64
}

type mrwbtReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Oars       bool       `json:"oars"`
	Seed       int64      `json:"seed"`
	PlankCount int        `json:"plankCount"`
	RibCount   int        `json:"ribCount"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mrwbtResult struct {
	clikit.Result
	mrwbtReport
}

func mrwbtDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "skiff":
		return 1.55, 3.90, 0.68
	case "shallop":
		return 1.40, 4.60, 1.25
	default: // dinghy
		return 1.45, 3.40, 0.78
	}
}

// mrwbtStyles are the -style values of gen mesh boat that build the rowboats kiln gen mesh rowboatcraft built before it was merged into boat, each naming the rowboatcraft style it builds.
var mrwbtStyles = map[string]string{
	"dinghy":      "dinghy",
	"river-skiff": "skiff",
	"shallop":     "shallop",
}

// mrwbtStyleNames lists mrwbtStyles in help order.
var mrwbtStyleNames = []string{"dinghy", "river-skiff", "shallop"}

// mrwbtOnly are the flags that only the rowboatcraft styles read.
var mrwbtOnly = []string{"height"}

// mrwbtFlags are the rowboatcraft styles' own flags.
type mrwbtFlags struct {
	height float64
}

func (f *mrwbtFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.height, "height", 0, fmt.Sprintf("with %s, overall `height` along Y in meters (0 uses style default; %v..%v)", strings.Join(mrwbtStyleNames, ", "), mrwbtMinDim, mrwbtMaxDim))
}

// mrwbtArgs are the boat flags the rowboatcraft styles read.
type mrwbtArgs struct {
	style        string
	beam, length float64
	oars         bool
	seed         int64
	out          string
	asJSON       bool
	own          mrwbtFlags
}

// mrwbtRun builds a rowboatcraft style with its own builder: -beam is its width and -length its hull length, each taking the style's default when unset or 0, and -oars and -seed keep their names and rowboatcraft's defaults.
func mrwbtRun(a *clikit.IO, set map[string]bool, v mrwbtArgs) error {
	for _, name := range []string{"sail", "hull-color", "trim-color", "sail-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	style := mrwbtStyles[v.style]
	var width, depth float64
	if set["beam"] {
		width = v.beam
	}
	if set["length"] {
		depth = v.length
	}
	height := v.own.height
	oars := mrwbtDefaultOars
	if set["oars"] {
		oars = v.oars
	}
	seed := mrwbtDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	defW, defD, defH := mrwbtDefaultDims(style)
	if width == 0 {
		width = defW
	}
	if depth == 0 {
		depth = defD
	}
	if height == 0 {
		height = defH
	}

	if math.IsNaN(width) || math.IsInf(width, 0) || width < mrwbtMinDim || width > mrwbtMaxDim {
		return clikit.Usagef("-beam must be finite and in [%v, %v] with -style %s, got %v", mrwbtMinDim, mrwbtMaxDim, v.style, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mrwbtMinDim || depth > mrwbtMaxDim {
		return clikit.Usagef("-length must be finite and in [%v, %v] with -style %s, got %v", mrwbtMinDim, mrwbtMaxDim, v.style, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mrwbtMinDim || height > mrwbtMaxDim {
		return clikit.Usagef("-height must be finite and in [%v, %v], got %v", mrwbtMinDim, mrwbtMaxDim, height)
	}

	opts := mrwbtOptions{
		Style:  style,
		Width:  width,
		Depth:  depth,
		Height: height,
		Oars:   oars,
		Seed:   seed,
	}

	built, rep, err := mrwbtBuild(opts)
	if err != nil {
		return err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return fmt.Errorf("gen mesh boat: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(v.out), 0o755); err != nil {
		return fmt.Errorf("gen mesh boat: mkdir: %w", err)
	}
	if err := mediaexr.WriteFile(v.out, glbBytes); err != nil {
		return fmt.Errorf("gen mesh boat: write %s: %w", v.out, err)
	}
	rep.Output = v.out

	doc := mrwbtResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshboat"},
		mrwbtReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, oars=%t, planks=%d, ribs=%d, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.style, rep.Width, rep.Depth, rep.Height, rep.Oars, rep.PlankCount, rep.RibCount, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// mrwbtRNG is a deterministic xorshift64* PRNG.
type mrwbtRNG struct {
	state uint64
}

func mrwbtNewRNG(seed int64) *mrwbtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrwbtRNG{state: s}
}

func (r *mrwbtRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mrwbtRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mrwbtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mrwbtVec3 struct {
	X, Y, Z float64
}

func (v mrwbtVec3) add(o mrwbtVec3) mrwbtVec3 {
	return mrwbtVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z}
}

func (v mrwbtVec3) sub(o mrwbtVec3) mrwbtVec3 {
	return mrwbtVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z}
}

func (v mrwbtVec3) scale(s float64) mrwbtVec3 {
	return mrwbtVec3{v.X * s, v.Y * s, v.Z * s}
}

func (v mrwbtVec3) dot(o mrwbtVec3) float64 {
	return v.X*o.X + v.Y*o.Y + v.Z*o.Z
}

func (v mrwbtVec3) cross(o mrwbtVec3) mrwbtVec3 {
	return mrwbtVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}

func (v mrwbtVec3) len() float64 {
	return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
}

func (v mrwbtVec3) norm() mrwbtVec3 {
	l := v.len()
	if l < 1e-12 {
		return mrwbtVec3{0, 1, 0}
	}
	return mrwbtVec3{v.X / l, v.Y / l, v.Z / l}
}

func (v mrwbtVec3) rotX(a float64) mrwbtVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mrwbtVec3{v.X, v.Y*c - v.Z*s, v.Y*s + v.Z*c}
}

func (v mrwbtVec3) rotY(a float64) mrwbtVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mrwbtVec3{v.X*c + v.Z*s, v.Y, -v.X*s + v.Z*c}
}

func (v mrwbtVec3) rotZ(a float64) mrwbtVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mrwbtVec3{v.X*c - v.Y*s, v.X*s + v.Y*c, v.Z}
}

func mrwbtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mrwbtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mrwbtLerpVec3(a, b mrwbtVec3, t float64) mrwbtVec3 {
	return mrwbtVec3{
		X: a.X + (b.X-a.X)*t,
		Y: a.Y + (b.Y-a.Y)*t,
		Z: a.Z + (b.Z-a.Z)*t,
	}
}

type mrwbtMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrwbtMeshBuf) addVertex(p, n mrwbtVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrwbtMeshBuf) addFlatTri(a, b, c mrwbtVec3, ua, va, ub, vb, uc, vc float64) {
	cr := b.sub(a).cross(c.sub(a))
	if cr.len() < 1e-11 {
		return
	}
	n := cr.norm()
	i0 := m.addVertex(a, n, ua, va)
	i1 := m.addVertex(b, n, ub, vb)
	i2 := m.addVertex(c, n, uc, vc)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mrwbtMeshBuf) addFlatQuad(a, b, c, d mrwbtVec3, u0, v0, u1, v1 float64) {
	m.addFlatTri(a, b, c, u0, v0, u1, v0, u1, v1)
	m.addFlatTri(a, c, d, u0, v0, u1, v1, u0, v1)
}

func (m *mrwbtMeshBuf) addBox(center, size mrwbtVec3, rx, ry, rz float64) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	corners := [8]mrwbtVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		corners[i] = corners[i].rotX(rx).rotY(ry).rotZ(rz).add(center)
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		m.addFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

func (m *mrwbtMeshBuf) addTube(pts []mrwbtVec3, radii []float64, radialSegs int, capStart, capEnd bool) {
	if len(pts) < 2 || radialSegs < 3 {
		return
	}
	// Filter coincident consecutive points.
	cleanPts := make([]mrwbtVec3, 0, len(pts))
	cleanRad := make([]float64, 0, len(pts))
	for i, p := range pts {
		if len(cleanPts) > 0 && p.sub(cleanPts[len(cleanPts)-1]).len() < 1e-7 {
			continue
		}
		cleanPts = append(cleanPts, p)
		r := radii[len(radii)-1]
		if i < len(radii) {
			r = radii[i]
		}
		cleanRad = append(cleanRad, math.Max(r, 1e-4))
	}
	nPts := len(cleanPts)
	if nPts < 2 {
		return
	}

	tangents := make([]mrwbtVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mrwbtVec3
		switch {
		case i == 0:
			t = cleanPts[1].sub(cleanPts[0])
		case i == nPts-1:
			t = cleanPts[nPts-1].sub(cleanPts[nPts-2])
		default:
			t = cleanPts[i+1].sub(cleanPts[i-1])
		}
		if t.len() < 1e-10 {
			if i > 0 {
				t = tangents[i-1]
			} else {
				t = mrwbtVec3{0, 1, 0}
			}
		}
		tangents[i] = t.norm()
	}

	// Parallel transport frame along tube.
	normals := make([]mrwbtVec3, nPts)
	binormals := make([]mrwbtVec3, nPts)
	ref := mrwbtVec3{0, 1, 0}
	if math.Abs(tangents[0].dot(ref)) > 0.92 {
		ref = mrwbtVec3{1, 0, 0}
	}
	normals[0] = ref.sub(tangents[0].scale(ref.dot(tangents[0]))).norm()
	binormals[0] = tangents[0].cross(normals[0]).norm()

	for i := 1; i < nPts; i++ {
		prevN := normals[i-1]
		t := tangents[i]
		proj := prevN.sub(t.scale(prevN.dot(t)))
		if proj.len() < 1e-8 {
			alt := mrwbtVec3{0, 1, 0}
			if math.Abs(t.dot(alt)) > 0.92 {
				alt = mrwbtVec3{1, 0, 0}
			}
			proj = alt.sub(t.scale(alt.dot(t)))
		}
		normals[i] = proj.norm()
		binormals[i] = t.cross(normals[i]).norm()
	}

	rings := make([][]uint32, nPts)
	dist := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			dist += cleanPts[i].sub(cleanPts[i-1]).len()
		}
		ring := make([]uint32, radialSegs+1)
		r := cleanRad[i]
		for j := 0; j <= radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			dir := normals[i].scale(math.Cos(ang)).add(binormals[i].scale(math.Sin(ang))).norm()
			pos := cleanPts[i].add(dir.scale(r))
			ring[j] = m.addVertex(pos, dir, float64(j)/float64(radialSegs), dist)
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			m.indices = append(m.indices, a, c, b, a, d, c)
		}
	}

	if capStart {
		nCap := tangents[0].scale(-1)
		cIdx := m.addVertex(cleanPts[0], nCap, 0.5, 0.5)
		capRing := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			dir := normals[0].scale(math.Cos(ang)).add(binormals[0].scale(math.Sin(ang)))
			pos := cleanPts[0].add(dir.scale(cleanRad[0]))
			capRing[j] = m.addVertex(pos, nCap, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < radialSegs; j++ {
			jn := (j + 1) % radialSegs
			m.indices = append(m.indices, cIdx, capRing[jn], capRing[j])
		}
	}

	if capEnd {
		last := nPts - 1
		nCap := tangents[last]
		cIdx := m.addVertex(cleanPts[last], nCap, 0.5, 0.5)
		capRing := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			dir := normals[last].scale(math.Cos(ang)).add(binormals[last].scale(math.Sin(ang)))
			pos := cleanPts[last].add(dir.scale(cleanRad[last]))
			capRing[j] = m.addVertex(pos, nCap, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < radialSegs; j++ {
			jn := (j + 1) % radialSegs
			m.indices = append(m.indices, cIdx, capRing[j], capRing[jn])
		}
	}
}

func (m *mrwbtMeshBuf) addCylinder(p0, p1 mrwbtVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	m.addTube([]mrwbtVec3{p0, p1}, []float64{r0, r1}, segs, cap0, cap1)
}

func (m *mrwbtMeshBuf) addTorus(center, axis mrwbtVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 {
		return
	}
	ax := axis.norm()
	ref := mrwbtVec3{0, 1, 0}
	if math.Abs(ax.dot(ref)) > 0.92 {
		ref = mrwbtVec3{1, 0, 0}
	}
	uAxis := ref.sub(ax.scale(ref.dot(ax))).norm()
	vAxis := ax.cross(uAxis).norm()

	rings := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		radDir := uAxis.scale(math.Cos(theta)).add(vAxis.scale(math.Sin(theta)))
		ringCenter := center.add(radDir.scale(majorR))
		ring := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
			n := radDir.scale(math.Cos(phi)).add(ax.scale(math.Sin(phi))).norm()
			pos := ringCenter.add(n.scale(minorR))
			ring[j] = m.addVertex(pos, n, float64(i)/float64(majSegs), float64(j)/float64(minSegs))
		}
		rings[i] = ring
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

// addThickPlankStrip creates a volumetric 3D curved wooden plank strake from
// lower/upper outer hull curves and an inward thickness offset.
func (m *mrwbtMeshBuf) addThickPlankStrip(outerLo, outerHi, innerLo, innerHi []mrwbtVec3, flipWinding bool) {
	n := len(outerLo)
	if n < 2 || len(outerHi) != n || len(innerLo) != n || len(innerHi) != n {
		return
	}
	for i := 0; i < n-1; i++ {
		u0 := float64(i) / float64(n-1)
		u1 := float64(i+1) / float64(n-1)
		o00, o10 := outerLo[i], outerLo[i+1]
		o01, o11 := outerHi[i], outerHi[i+1]
		i00, i10 := innerLo[i], innerLo[i+1]
		i01, i11 := innerHi[i], innerHi[i+1]

		if !flipWinding {
			// Outer face
			m.addFlatQuad(o10, o00, o01, o11, u1, 0, u0, 1)
			// Inner face
			m.addFlatQuad(i00, i10, i11, i01, u1, 0, u0, 1)
			// Top edge
			m.addFlatQuad(o11, o01, i01, i11, u1, 0, u0, 0.2)
			// Bottom edge
			m.addFlatQuad(i00, i10, o10, o00, u0, 0, u1, 0.2)
		} else {
			// Mirrored side keeps outward normals
			m.addFlatQuad(o00, o10, o11, o01, u1, 0, u0, 1)
			m.addFlatQuad(i10, i00, i01, i11, u1, 0, u0, 1)
			m.addFlatQuad(o01, o11, i11, i01, u1, 0, u0, 0.2)
			m.addFlatQuad(i10, i00, o00, o10, u0, 0, u1, 0.2)
		}
	}
	// End caps
	if !flipWinding {
		m.addFlatQuad(innerLo[0], outerLo[0], outerHi[0], innerHi[0], 0, 0, 1, 1)
		m.addFlatQuad(outerLo[n-1], innerLo[n-1], innerHi[n-1], outerHi[n-1], 0, 0, 1, 1)
	} else {
		m.addFlatQuad(outerLo[0], innerLo[0], innerHi[0], outerHi[0], 0, 0, 1, 1)
		m.addFlatQuad(innerLo[n-1], outerLo[n-1], outerHi[n-1], innerHi[n-1], 0, 0, 1, 1)
	}
}

type mrwbtHullSpec struct {
	style       string
	length      float64
	halfBeam    float64
	hullDepth   float64
	sternWidth  float64 // fraction of halfBeam at t=0 (0 = double-ended)
	bowRocker   float64
	sternRocker float64
	bowSheer    float64
	sternSheer  float64
	strakes     int
	plankThick  float64
	lapOffset   float64 // clinker lapstrake step
	ribCount    int
	doubleEnded bool
	flatBottom  bool
}

func mrwbtHullSpecForStyle(style string) mrwbtHullSpec {
	switch style {
	case "skiff":
		return mrwbtHullSpec{
			style:       "skiff",
			length:      3.90,
			halfBeam:    0.76,
			hullDepth:   0.50,
			sternWidth:  0.72,
			bowRocker:   0.07,
			sternRocker: 0.03,
			bowSheer:    0.16,
			sternSheer:  0.07,
			strakes:     5,
			plankThick:  0.022,
			lapOffset:   0.004,
			ribCount:    8,
			doubleEnded: false,
			flatBottom:  true,
		}
	case "shallop":
		return mrwbtHullSpec{
			style:       "shallop",
			length:      4.50,
			halfBeam:    0.68,
			hullDepth:   0.56,
			sternWidth:  0.0,
			bowRocker:   0.15,
			sternRocker: 0.12,
			bowSheer:    0.34,
			sternSheer:  0.26,
			strakes:     7,
			plankThick:  0.020,
			lapOffset:   0.0,
			ribCount:    9,
			doubleEnded: true,
			flatBottom:  false,
		}
	default: // dinghy
		return mrwbtHullSpec{
			style:       "dinghy",
			length:      3.40,
			halfBeam:    0.72,
			hullDepth:   0.54,
			sternWidth:  0.56,
			bowRocker:   0.09,
			sternRocker: 0.05,
			bowSheer:    0.20,
			sternSheer:  0.11,
			strakes:     6,
			plankThick:  0.022,
			lapOffset:   0.014,
			ribCount:    7,
			doubleEnded: false,
			flatBottom:  false,
		}
	}
}

// mrwbtBeamFactor returns normalized half-width in [0, 1] along t in [0, 1] (stern=0, bow=1).
func mrwbtBeamFactor(spec mrwbtHullSpec, t float64) float64 {
	t = mrwbtClamp(t, 0, 1)
	if spec.doubleEnded {
		return math.Pow(math.Sin(math.Pi*t), 0.78)
	}
	// Peak beam slightly aft of midships (~0.45), tapering cleanly to 0 at bow (t=1)
	// and to sternWidth at stern (t=0).
	if t >= 0.45 {
		u := (t - 0.45) / 0.55
		return math.Pow(math.Cos(u*math.Pi*0.5), 0.75)
	}
	u := (0.45 - t) / 0.45
	return mrwbtLerp(1.0, spec.sternWidth, u*u)
}

func mrwbtKeelY(spec mrwbtHullSpec, t float64) float64 {
	t = mrwbtClamp(t, 0, 1)
	if t >= 0.5 {
		u := (t - 0.5) * 2.0
		return spec.bowRocker * u * u
	}
	u := (0.5 - t) * 2.0
	return spec.sternRocker * u * u
}

func mrwbtSheerY(spec mrwbtHullSpec, t float64) float64 {
	t = mrwbtClamp(t, 0, 1)
	base := spec.hullDepth
	if t >= 0.5 {
		u := (t - 0.5) * 2.0
		return base + spec.bowSheer*u*u
	}
	u := (0.5 - t) * 2.0
	return base + spec.sternSheer*u*u
}

// mrwbtHullPoint evaluates the outer hull surface at longitudinal t in [0,1],
// girth u in [0,1] (0=keel, 1=gunwale), and side in {-1, +1}.
func mrwbtHullPoint(spec mrwbtHullSpec, t, u, side float64) mrwbtVec3 {
	t = mrwbtClamp(t, 0, 1)
	u = mrwbtClamp(u, 0, 1)
	z := (t - 0.5) * spec.length
	ky := mrwbtKeelY(spec, t)
	sy := mrwbtSheerY(spec, t)
	bf := mrwbtBeamFactor(spec, t)
	w := spec.halfBeam * bf

	var xFrac, yFrac float64
	if spec.flatBottom {
		// Flat bottom to chine at u=0.38, then flared straight side to gunwale.
		const chineU = 0.38
		if u <= chineU {
			f := u / chineU
			xFrac = 0.72 * f
			yFrac = 0.045 * f * f
		} else {
			f := (u - chineU) / (1.0 - chineU)
			xFrac = mrwbtLerp(0.72, 1.0, f)
			yFrac = mrwbtLerp(0.045, 1.0, f)
		}
	} else if spec.doubleEnded {
		// Sleek wineglass/curved shallop cross-section.
		ang := u * math.Pi * 0.5
		xFrac = math.Pow(math.Sin(ang), 0.72)
		yFrac = 1.0 - math.Pow(math.Cos(ang), 1.24)
	} else {
		// Classic rounded bilge clinker dinghy cross-section.
		ang := u * math.Pi * 0.5
		xFrac = math.Pow(math.Sin(ang), 0.80)
		yFrac = 1.0 - math.Pow(math.Cos(ang), 1.15)
	}

	// Rake the transom slightly aft at higher u for dinghy/skiff.
	if !spec.doubleEnded && t < 0.05 {
		rake := (1.0 - t/0.05) * 0.07 * yFrac
		z -= rake
	}

	x := side * w * xFrac
	y := ky + (sy-ky)*yFrac
	return mrwbtVec3{X: x, Y: y, Z: z}
}

// mrwbtHullInwardNormal returns an approximate inward unit vector at (t, u, side).
func mrwbtHullInwardNormal(spec mrwbtHullSpec, t, u, side float64) mrwbtVec3 {
	du := 0.02
	u0 := mrwbtClamp(u-du, 0, 1)
	u1 := mrwbtClamp(u+du, 0, 1)
	p0 := mrwbtHullPoint(spec, t, u0, side)
	p1 := mrwbtHullPoint(spec, t, u1, side)
	tangU := p1.sub(p0)
	// In the YZ/XY plane, inward points toward X=0 and +Y.
	inward := mrwbtVec3{X: -side * tangU.Y, Y: math.Abs(tangU.X), Z: 0}
	if inward.len() < 1e-8 {
		return mrwbtVec3{X: -side * 0.7, Y: 0.7, Z: 0}.norm()
	}
	return inward.norm()
}

type mrwbtBuilder struct {
	opts mrwbtOptions
	spec mrwbtHullSpec
	rng  *mrwbtRNG

	oakHull     mrwbtMeshBuf // weathered oak/mahogany hull planking
	tarHull     mrwbtMeshBuf // tarred waterline / dark keel pitch
	paintHull   mrwbtMeshBuf // painted skiff outer hull
	timberTrim  mrwbtMeshBuf // gunwales, ribs, thwarts, floorboards, oar shafts
	ironMetal   mrwbtMeshBuf // forged iron oarlocks, mooring ring, bucket hoops
	goldTrim    mrwbtMeshBuf // gilded trim, swan-prow filigree, brass fittings
	ropeMat     mrwbtMeshBuf // hemp mooring rope & rope fenders
	leatherMat  mrwbtMeshBuf // oar leather collars
	cushionMat  mrwbtMeshBuf // velvet stern cushion (shallop)
	lanternGlow mrwbtMeshBuf // warm emissive lantern glass (shallop)

	plankCount int
	ribCount   int
}

func mrwbtBuild(opts mrwbtOptions) (*scenemodel.Built, mrwbtReport, error) {
	spec := mrwbtHullSpecForStyle(opts.Style)
	b := &mrwbtBuilder{
		opts: opts,
		spec: spec,
		rng:  mrwbtNewRNG(opts.Seed),
	}

	b.buildHullPlanks()
	b.buildKeelAndStems()
	b.buildTransom()
	b.buildGunwales()
	b.buildRibs()
	b.buildFloorboards()
	b.buildThwarts()
	b.buildOarlocks()
	b.buildMooringHardware()

	if opts.Oars {
		b.buildOars()
	}

	switch opts.Style {
	case "dinghy":
		b.buildDinghyDetails()
	case "skiff":
		b.buildSkiffDetails()
	case "shallop":
		b.buildShallopDetails()
	}

	allBufs := []*mrwbtMeshBuf{
		&b.oakHull,
		&b.tarHull,
		&b.paintHull,
		&b.timberTrim,
		&b.ironMetal,
		&b.goldTrim,
		&b.ropeMat,
		&b.leatherMat,
		&b.cushionMat,
		&b.lanternGlow,
	}

	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, buf := range allBufs {
		for _, p := range buf.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-6)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-6)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-6)
	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5
	sx := opts.Width / rawW
	sy := opts.Height / rawH
	sz := opts.Depth / rawD
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, buf := range allBufs {
		for i := range buf.positions {
			p := buf.positions[i]
			buf.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - rawMin[1]) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := buf.normals[i]
			nn := mrwbtVec3{
				X: float64(n.X) * invSX,
				Y: float64(n.Y) * invSY,
				Z: float64(n.Z) * invSZ,
			}.norm()
			buf.normals[i] = math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)}
		}
	}

	// Style-tuned oak hull shade.
	oakColor := math3d.Vec4{X: 0.42, Y: 0.30, Z: 0.19, W: 1} // weathered oak (dinghy)
	if opts.Style == "shallop" {
		oakColor = math3d.Vec4{X: 0.38, Y: 0.21, Z: 0.13, W: 1} // varnished dark mahogany
	} else if opts.Style == "skiff" {
		oakColor = math3d.Vec4{X: 0.46, Y: 0.35, Z: 0.23, W: 1} // seasoned river pine
	}

	type mrwbtMatSpec struct {
		buf *mrwbtMeshBuf
		mat scenemodel.Material
	}
	specs := []mrwbtMatSpec{
		{
			buf: &b.oakHull,
			mat: scenemodel.Material{
				Name:      "rowboat_oak_hull",
				BaseColor: oakColor,
				Roughness: 0.74,
				Metallic:  0.02,
			},
		},
		{
			buf: &b.tarHull,
			mat: scenemodel.Material{
				Name:      "rowboat_tar_waterline",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.11, Z: 0.10, W: 1},
				Roughness: 0.62,
				Metallic:  0.04,
			},
		},
		{
			buf: &b.paintHull,
			mat: scenemodel.Material{
				Name:      "rowboat_paint_hull",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.38, Z: 0.42, W: 1},
				Roughness: 0.68,
				Metallic:  0.02,
			},
		},
		{
			buf: &b.timberTrim,
			mat: scenemodel.Material{
				Name:      "rowboat_timber_trim",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.26, W: 1},
				Roughness: 0.70,
				Metallic:  0.02,
			},
		},
		{
			buf: &b.ironMetal,
			mat: scenemodel.Material{
				Name:      "rowboat_iron_metal",
				BaseColor: math3d.Vec4{X: 0.26, Y: 0.27, Z: 0.29, W: 1},
				Roughness: 0.42,
				Metallic:  0.86,
			},
		},
		{
			buf: &b.goldTrim,
			mat: scenemodel.Material{
				Name:      "rowboat_gold_trim",
				BaseColor: math3d.Vec4{X: 0.85, Y: 0.68, Z: 0.28, W: 1},
				Roughness: 0.28,
				Metallic:  0.90,
			},
		},
		{
			buf: &b.ropeMat,
			mat: scenemodel.Material{
				Name:      "rowboat_rope",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.53, Z: 0.37, W: 1},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			buf: &b.leatherMat,
			mat: scenemodel.Material{
				Name:      "rowboat_leather",
				BaseColor: math3d.Vec4{X: 0.32, Y: 0.18, Z: 0.11, W: 1},
				Roughness: 0.64,
				Metallic:  0.02,
			},
		},
		{
			buf: &b.cushionMat,
			mat: scenemodel.Material{
				Name:      "rowboat_cushion",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.11, Z: 0.14, W: 1},
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			buf: &b.lanternGlow,
			mat: scenemodel.Material{
				Name:      "rowboat_lantern_glow",
				BaseColor: math3d.Vec4{X: 0.98, Y: 0.84, Z: 0.46, W: 1},
				Emissive:  math3d.Vec3{X: 1.15, Y: 0.78, Z: 0.28},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.buf.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.buf.positions,
				Normals:   sp.buf.normals,
				UVs:       sp.buf.uvs,
				Indices:   sp.buf.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("rowboat")
	if err := root.AddChild(node); err != nil {
		return nil, mrwbtReport{}, fmt.Errorf("gen mesh rowboatcraft: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"rowboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "rowboat",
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

	rep := mrwbtReport{
		Style:      opts.Style,
		Width:      opts.Width,
		Depth:      opts.Depth,
		Height:     opts.Height,
		Oars:       opts.Oars,
		Seed:       opts.Seed,
		PlankCount: b.plankCount,
		RibCount:   b.ribCount,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mrwbtCleanVec3(bMin),
		BoundsMax:  mrwbtCleanVec3(bMax),
	}
	return built, rep, nil
}

func (b *mrwbtBuilder) buildHullPlanks() {
	const longSteps = 22
	strakes := b.spec.strakes
	for _, side := range []float64{-1, 1} {
		for s := 0; s < strakes; s++ {
			uLo := float64(s) / float64(strakes)
			uHi := float64(s+1) / float64(strakes)
			// Slight seed-driven plank thickness variation for hand-built wood realism.
			jitter := b.rng.rangeF(-0.0018, 0.0018)
			thick := b.spec.plankThick + jitter

			outerLo := make([]mrwbtVec3, longSteps+1)
			outerHi := make([]mrwbtVec3, longSteps+1)
			innerLo := make([]mrwbtVec3, longSteps+1)
			innerHi := make([]mrwbtVec3, longSteps+1)

			// Clinker lapstrake step: each upper strake's lower edge steps outward over the strake below.
			lapLo := float64(s) * b.spec.lapOffset
			lapHi := float64(s) * b.spec.lapOffset * 0.55

			for i := 0; i <= longSteps; i++ {
				t := float64(i) / float64(longSteps)
				pLo := mrwbtHullPoint(b.spec, t, uLo, side)
				pHi := mrwbtHullPoint(b.spec, t, uHi, side)
				inLo := mrwbtHullInwardNormal(b.spec, t, uLo, side)
				inHi := mrwbtHullInwardNormal(b.spec, t, uHi, side)

				// Taper lap offset to zero at bow/stern stems for clean stem rabbet seating.
				taper := math.Sin(math.Pi * mrwbtClamp(t, 0.02, 0.98))
				oLo := pLo.sub(inLo.scale(lapLo * taper))
				oHi := pHi.sub(inHi.scale(lapHi * taper))

				outerLo[i] = oLo
				outerHi[i] = oHi
				innerLo[i] = oLo.add(inLo.scale(thick))
				innerHi[i] = oHi.add(inHi.scale(thick))
			}

			var target *mrwbtMeshBuf
			switch b.opts.Style {
			case "dinghy":
				if s < 2 {
					target = &b.tarHull // tarred pitch waterline on lower 2 strakes
				} else {
					target = &b.oakHull
				}
			case "skiff":
				if s >= 2 {
					target = &b.paintHull // painted side strakes above the chine
				} else {
					target = &b.oakHull
				}
			default: // shallop
				target = &b.oakHull
			}

			target.addThickPlankStrip(outerLo, outerHi, innerLo, innerHi, side < 0)
			b.plankCount++
		}
	}
}

func (b *mrwbtBuilder) buildKeelAndStems() {
	const steps = 20
	keelPts := make([]mrwbtVec3, 0, steps+6)
	keelRad := make([]float64, 0, steps+6)

	// Sternpost rising at stern for double-ended shallop, or keel starting at transom base.
	if b.spec.doubleEnded {
		pSheer := mrwbtHullPoint(b.spec, 0.0, 1.0, 1)
		pMid := mrwbtHullPoint(b.spec, 0.02, 0.5, 1)
		keelPts = append(keelPts,
			mrwbtVec3{X: 0, Y: pSheer.Y + 0.06, Z: pSheer.Z - 0.06},
			mrwbtVec3{X: 0, Y: pMid.Y, Z: pMid.Z - 0.03},
		)
		keelRad = append(keelRad, 0.024, 0.028)
	}

	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		z := (t - 0.5) * b.spec.length
		y := mrwbtKeelY(b.spec, t) - 0.028
		keelPts = append(keelPts, mrwbtVec3{X: 0, Y: y, Z: z})
		keelRad = append(keelRad, 0.032)
	}

	// Curved bow stempost rising from keel to bow sheer.
	pBowMid := mrwbtHullPoint(b.spec, 0.98, 0.5, 1)
	pBowTop := mrwbtHullPoint(b.spec, 1.0, 1.0, 1)
	keelPts = append(keelPts,
		mrwbtVec3{X: 0, Y: pBowMid.Y, Z: pBowMid.Z + 0.03},
		mrwbtVec3{X: 0, Y: pBowTop.Y + 0.05, Z: pBowTop.Z + 0.04},
	)
	keelRad = append(keelRad, 0.028, 0.025)

	target := &b.tarHull
	if b.opts.Style == "shallop" {
		target = &b.oakHull
	}
	target.addTube(keelPts, keelRad, 8, true, true)
}

func (b *mrwbtBuilder) buildTransom() {
	if b.spec.doubleEnded {
		return
	}
	const uSteps = 8
	const plankCourses = 4
	thick := 0.032

	for c := 0; c < plankCourses; c++ {
		u0 := float64(c) / float64(plankCourses)
		u1 := float64(c+1) / float64(plankCourses)

		oLo := make([]mrwbtVec3, uSteps+1)
		oHi := make([]mrwbtVec3, uSteps+1)
		iLo := make([]mrwbtVec3, uSteps+1)
		iHi := make([]mrwbtVec3, uSteps+1)

		pL0 := mrwbtHullPoint(b.spec, 0, u0, -1)
		pR0 := mrwbtHullPoint(b.spec, 0, u0, +1)
		pL1 := mrwbtHullPoint(b.spec, 0, u1, -1)
		pR1 := mrwbtHullPoint(b.spec, 0, u1, +1)

		for j := 0; j <= uSteps; j++ {
			f := float64(j) / float64(uSteps)
			lo := mrwbtLerpVec3(pL0, pR0, f)
			hi := mrwbtLerpVec3(pL1, pR1, f)

			// Carved stern sculling notch in the top plank of the skiff.
			if b.opts.Style == "skiff" && c == plankCourses-1 {
				distCenter := math.Abs(f - 0.5)
				if distCenter < 0.14 {
					notch := math.Cos((distCenter/0.14)*math.Pi*0.5) * 0.065
					hi.Y -= notch
				}
			}

			oLo[j] = lo
			oHi[j] = hi
			iLo[j] = lo.add(mrwbtVec3{0, 0, thick})
			iHi[j] = hi.add(mrwbtVec3{0, 0, thick})
		}

		target := &b.oakHull
		if b.opts.Style == "dinghy" && c == 0 {
			target = &b.tarHull
		} else if b.opts.Style == "skiff" && c >= 2 {
			target = &b.paintHull
		}
		target.addThickPlankStrip(oLo, oHi, iLo, iHi, false)
		b.plankCount++
	}

	// Vertical transom knee timber bracing stern to keel.
	kBase := mrwbtHullPoint(b.spec, 0.04, 0.0, 1)
	kTop := mrwbtHullPoint(b.spec, 0.0, 0.72, 1)
	b.timberTrim.addBox(
		mrwbtVec3{X: 0, Y: (kBase.Y + kTop.Y) * 0.5, Z: kTop.Z + 0.04},
		mrwbtVec3{X: 0.06, Y: (kTop.Y - kBase.Y) * 0.85, Z: 0.055},
		0.12, 0, 0,
	)
}

func (b *mrwbtBuilder) buildGunwales() {
	const steps = 22
	for _, side := range []float64{-1, 1} {
		gunPts := make([]mrwbtVec3, steps+1)
		gunRad := make([]float64, steps+1)
		rubPts := make([]mrwbtVec3, steps+1)
		rubRad := make([]float64, steps+1)

		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			p := mrwbtHullPoint(b.spec, t, 1.0, side)
			gunPts[i] = p.add(mrwbtVec3{0, 0.012, 0})
			gunRad[i] = 0.025
			rubPts[i] = p.add(mrwbtVec3{side * 0.018, -0.025, 0})
			rubRad[i] = 0.014
		}
		b.timberTrim.addTube(gunPts, gunRad, 8, true, true)
		if b.opts.Style == "shallop" {
			// Gilded sheer rubbing molding along the entire gunwale.
			b.goldTrim.addTube(rubPts, rubRad, 8, true, true)
		} else {
			b.timberTrim.addTube(rubPts, rubRad, 6, true, true)
		}
	}

	// Bow breasthook triangular knee joining port & starboard gunwales.
	pBowL := mrwbtHullPoint(b.spec, 0.90, 0.95, -1)
	pBowR := mrwbtHullPoint(b.spec, 0.90, 0.95, +1)
	pBowTip := mrwbtHullPoint(b.spec, 0.98, 0.96, 1)
	b.timberTrim.addBox(
		mrwbtVec3{X: 0, Y: (pBowL.Y+pBowTip.Y)*0.5 - 0.02, Z: (pBowL.Z + pBowTip.Z) * 0.5},
		mrwbtVec3{X: math.Max(pBowR.X-pBowL.X, 0.14) * 0.85, Y: 0.026, Z: math.Abs(pBowTip.Z - pBowL.Z)},
		0, 0, 0,
	)
}

func (b *mrwbtBuilder) buildRibs() {
	nRibs := b.spec.ribCount
	const halfSteps = 8
	for r := 0; r < nRibs; r++ {
		t := mrwbtLerp(0.14, 0.84, float64(r)/float64(nRibs-1))
		pts := make([]mrwbtVec3, 0, halfSteps*2+1)
		rads := make([]float64, 0, halfSteps*2+1)

		// Port gunwale down to keel.
		for i := halfSteps; i >= 1; i-- {
			u := float64(i) / float64(halfSteps)
			p := mrwbtHullPoint(b.spec, t, u, -1)
			in := mrwbtHullInwardNormal(b.spec, t, u, -1)
			pts = append(pts, p.add(in.scale(b.spec.plankThick+0.012)))
			rads = append(rads, 0.015)
		}
		// Keel center.
		kP := mrwbtHullPoint(b.spec, t, 0, 1)
		pts = append(pts, kP.add(mrwbtVec3{0, b.spec.plankThick + 0.015, 0}))
		rads = append(rads, 0.017)
		// Keel up to starboard gunwale.
		for i := 1; i <= halfSteps; i++ {
			u := float64(i) / float64(halfSteps)
			p := mrwbtHullPoint(b.spec, t, u, +1)
			in := mrwbtHullInwardNormal(b.spec, t, u, +1)
			pts = append(pts, p.add(in.scale(b.spec.plankThick+0.012)))
			rads = append(rads, 0.015)
		}

		b.timberTrim.addTube(pts, rads, 6, true, true)
		b.ribCount++
	}
}

func (b *mrwbtBuilder) buildFloorboards() {
	slats := 5
	if b.opts.Style == "skiff" {
		slats = 7
	}
	tStart, tEnd := 0.14, 0.80
	floorY := mrwbtKeelY(b.spec, 0.5) + b.spec.plankThick + 0.042

	maxFloorHalfW := b.spec.halfBeam * 0.44
	if b.opts.Style == "skiff" {
		maxFloorHalfW = b.spec.halfBeam * 0.62
	}

	slatW := (maxFloorHalfW * 2.0) / float64(slats) * 0.84
	for s := 0; s < slats; s++ {
		frac := 0.0
		if slats > 1 {
			frac = float64(s)/float64(slats-1)*2.0 - 1.0
		}
		x := frac * (maxFloorHalfW - slatW*0.5)
		// Outer slats are slightly shorter so they fit inside the curved hull taper.
		trim := math.Abs(frac) * 0.10
		z0 := (tStart + trim - 0.5) * b.spec.length
		z1 := (tEnd - trim - 0.5) * b.spec.length
		if z1-z0 < 0.25 {
			continue
		}
		b.timberTrim.addBox(
			mrwbtVec3{X: x, Y: floorY, Z: (z0 + z1) * 0.5},
			mrwbtVec3{X: slatW, Y: 0.018, Z: z1 - z0},
			0, 0, 0,
		)
		b.plankCount++
	}
}

func (b *mrwbtBuilder) buildThwarts() {
	// Thwart positions (t, seatDepthZ, heightU).
	type mrwbtSeat struct {
		t      float64
		depthZ float64
		u      float64
	}
	seats := []mrwbtSeat{
		{t: 0.14, depthZ: 0.34, u: 0.72}, // stern bench
		{t: 0.50, depthZ: 0.30, u: 0.72}, // mid rowing thwart
		{t: 0.83, depthZ: 0.34, u: 0.74}, // bow bench
	}
	if b.opts.Style == "shallop" {
		seats = []mrwbtSeat{
			{t: 0.18, depthZ: 0.40, u: 0.70}, // cushioned stern seat
			{t: 0.46, depthZ: 0.28, u: 0.72}, // aft rowing thwart
			{t: 0.68, depthZ: 0.28, u: 0.72}, // fore rowing thwart
			{t: 0.86, depthZ: 0.30, u: 0.75}, // bow seat
		}
	}

	for _, seat := range seats {
		pL := mrwbtHullPoint(b.spec, seat.t, seat.u, -1)
		pR := mrwbtHullPoint(b.spec, seat.t, seat.u, +1)
		span := (pR.X - pL.X) - b.spec.plankThick*2.2
		if span < 0.22 {
			continue
		}
		y := (pL.Y + pR.Y) * 0.5
		z := (pL.Z + pR.Z) * 0.5

		b.timberTrim.addBox(
			mrwbtVec3{X: 0, Y: y, Z: z},
			mrwbtVec3{X: span, Y: 0.028, Z: seat.depthZ},
			0, 0, 0,
		)
		b.plankCount++

		// Vertical support knees under the thwart ends.
		for _, side := range []float64{-1, 1} {
			b.timberTrim.addBox(
				mrwbtVec3{X: side * (span*0.5 - 0.03), Y: y - 0.055, Z: z},
				mrwbtVec3{X: 0.032, Y: 0.09, Z: seat.depthZ * 0.72},
				0, 0, side*0.18,
			)
		}
	}
}

func (b *mrwbtBuilder) oarlockPos(side float64) mrwbtVec3 {
	tLock := 0.42
	if b.opts.Style == "shallop" {
		tLock = 0.40
	}
	p := mrwbtHullPoint(b.spec, tLock, 1.0, side)
	return p.add(mrwbtVec3{0, 0.035, 0})
}

func (b *mrwbtBuilder) buildOarlocks() {
	mat := &b.ironMetal
	if b.opts.Style == "shallop" {
		mat = &b.goldTrim
	}

	for _, side := range []float64{-1, 1} {
		base := b.oarlockPos(side)
		// Gunwale mounting socket plate.
		mat.addBox(
			base.add(mrwbtVec3{0, -0.006, 0}),
			mrwbtVec3{X: 0.044, Y: 0.016, Z: 0.095},
			0, 0, 0,
		)
		// Vertical shank pin.
		shankTop := base.add(mrwbtVec3{0, 0.052, 0})
		mat.addCylinder(base, shankTop, 0.010, 0.010, 8, true, true)

		// U-shaped oarlock horn cradle opening upward (aligned along Z so oar passes across X).
		const hornSegs = 12
		hornPts := make([]mrwbtVec3, hornSegs+1)
		hornRad := make([]float64, hornSegs+1)
		cradleCenter := shankTop.add(mrwbtVec3{0, 0.038, 0})
		for i := 0; i <= hornSegs; i++ {
			// Arc from -0.68*pi to +0.68*pi around bottom of U.
			ang := mrwbtLerp(-0.68*math.Pi, 0.68*math.Pi, float64(i)/float64(hornSegs))
			dz := math.Sin(ang) * 0.038
			dy := -math.Cos(ang) * 0.038
			hornPts[i] = cradleCenter.add(mrwbtVec3{0, dy, dz})
			hornRad[i] = 0.0085
		}
		mat.addTube(hornPts, hornRad, 8, true, true)
	}
}

func (b *mrwbtBuilder) buildMooringHardware() {
	// Bow mooring eye-bolt and circular iron/brass ring.
	pBow := mrwbtHullPoint(b.spec, 0.99, 0.86, 1)
	ringCenter := mrwbtVec3{X: 0, Y: pBow.Y - 0.02, Z: pBow.Z + 0.065}

	metal := &b.ironMetal
	if b.opts.Style == "shallop" {
		metal = &b.goldTrim
	}
	// Eye-bolt post into bow stem.
	metal.addCylinder(
		mrwbtVec3{X: 0, Y: pBow.Y, Z: pBow.Z + 0.01},
		mrwbtVec3{X: 0, Y: pBow.Y - 0.005, Z: pBow.Z + 0.055},
		0.011, 0.011, 8, true, true,
	)
	// Mooring ring hanging downward.
	metal.addTorus(ringCenter, mrwbtVec3{0, 0.25, 1}, 0.038, 0.0085, 16, 8)

	// Coiled mooring rope resting on the bow bench.
	pBowSeat := mrwbtHullPoint(b.spec, 0.83, 0.74, 1)
	coilX := b.rng.rangeF(-0.07, 0.07)
	coilCenter := mrwbtVec3{X: coilX, Y: pBowSeat.Y + 0.024, Z: pBowSeat.Z + 0.02}

	const coilSegs = 64
	const turns = 3.25
	coilPts := make([]mrwbtVec3, coilSegs+1)
	coilRad := make([]float64, coilSegs+1)
	for i := 0; i <= coilSegs; i++ {
		f := float64(i) / float64(coilSegs)
		ang := f * turns * 2.0 * math.Pi
		r := mrwbtLerp(0.045, 0.135, f)
		yOff := 0.008 * math.Sin(f*math.Pi*2.0) * 0.35
		coilPts[i] = coilCenter.add(mrwbtVec3{
			X: math.Cos(ang) * r,
			Y: yOff + f*0.014,
			Z: math.Sin(ang) * r,
		})
		coilRad[i] = 0.011
	}
	b.ropeMat.addTube(coilPts, coilRad, 7, true, true)

	// Lead line running from coil up to bow mooring stem.
	leadPts := []mrwbtVec3{
		coilPts[coilSegs],
		mrwbtLerpVec3(coilPts[coilSegs], mrwbtVec3{X: 0, Y: pBow.Y + 0.03, Z: pBow.Z + 0.02}, 0.5).add(mrwbtVec3{0, 0.03, 0}),
		{X: 0, Y: pBow.Y + 0.01, Z: pBow.Z + 0.04},
	}
	b.ropeMat.addTube(leadPts, []float64{0.010, 0.010, 0.010}, 7, true, true)
}

func (b *mrwbtBuilder) buildOars() {
	oarLen := b.spec.length * 0.64
	for _, side := range []float64{-1, 1} {
		lock := b.oarlockPos(side)
		// Pivot sits cleanly inside the U-shaped oarlock horn cradle.
		pivot := lock.add(mrwbtVec3{0, 0.075, 0})

		// Oars rest naturally in the oarlocks, angled aft with blades tucked neatly
		// alongside the stern quarters so the boat silhouette stays compact and realistic.
		yaw := side * (0.28 + b.rng.rangeF(-0.025, 0.025))
		pitch := -0.06 + b.rng.rangeF(-0.012, 0.012)

		// Direction from grip (forward/inboard) through oarlock to blade (aft/outboard).
		dir := mrwbtVec3{
			X: math.Sin(yaw) * math.Cos(pitch),
			Y: math.Sin(pitch),
			Z: -math.Cos(yaw) * math.Cos(pitch),
		}.norm()

		// Handle extends 0.30*oarLen forward of oarlock, blade extends 0.70*oarLen aft.
		gripEnd := pivot.sub(dir.scale(oarLen * 0.30))
		shaftEnd := pivot.add(dir.scale(oarLen * 0.44))
		bladeTip := pivot.add(dir.scale(oarLen * 0.70))

		// Turned wooden grip handle.
		gripShoulder := gripEnd.add(dir.scale(0.14))
		b.timberTrim.addCylinder(gripEnd, gripShoulder, 0.014, 0.018, 8, true, false)

		// Main tapered loom shaft.
		b.timberTrim.addCylinder(gripShoulder, shaftEnd, 0.021, 0.018, 10, true, true)

		// Leather collar sleeve wrapped around the oarlock contact zone.
		collar0 := pivot.sub(dir.scale(0.11))
		collar1 := pivot.add(dir.scale(0.11))
		b.leatherMat.addCylinder(collar0, collar1, 0.025, 0.025, 10, true, true)
		// Leather button stop ring on inboard side of collar.
		btn0 := pivot.sub(dir.scale(0.08))
		btn1 := pivot.sub(dir.scale(0.055))
		b.leatherMat.addCylinder(btn0, btn1, 0.032, 0.032, 10, true, true)

		// Flat tapered wooden oar blade (oriented horizontally/feathered).
		up := mrwbtVec3{0, 1, 0}
		bladeWidthDir := dir.cross(up).norm()
		bladeThickDir := bladeWidthDir.cross(dir).norm()

		const bladeSegs = 6
		bladeHalfWMax := 0.068
		bladeThick := 0.011
		for i := 0; i < bladeSegs; i++ {
			f0 := float64(i) / float64(bladeSegs)
			f1 := float64(i+1) / float64(bladeSegs)
			c0 := mrwbtLerpVec3(shaftEnd, bladeTip, f0)
			c1 := mrwbtLerpVec3(shaftEnd, bladeTip, f1)

			// Smooth paddle blade outline: narrow neck flaring to wide tip with rounded end.
			w0 := mrwbtLerp(0.020, bladeHalfWMax, math.Sin(f0*math.Pi*0.72))
			w1 := mrwbtLerp(0.020, bladeHalfWMax, math.Sin(f1*math.Pi*0.72))
			if i == bladeSegs-1 {
				w1 *= 0.78
			}
			th0 := mrwbtLerp(bladeThick, bladeThick*0.55, f0)
			th1 := mrwbtLerp(bladeThick, bladeThick*0.55, f1)

			// 4 corners at f0 and f1.
			tL0 := c0.sub(bladeWidthDir.scale(w0)).add(bladeThickDir.scale(th0))
			tR0 := c0.add(bladeWidthDir.scale(w0)).add(bladeThickDir.scale(th0))
			bL0 := c0.sub(bladeWidthDir.scale(w0)).sub(bladeThickDir.scale(th0))
			bR0 := c0.add(bladeWidthDir.scale(w0)).sub(bladeThickDir.scale(th0))

			tL1 := c1.sub(bladeWidthDir.scale(w1)).add(bladeThickDir.scale(th1))
			tR1 := c1.add(bladeWidthDir.scale(w1)).add(bladeThickDir.scale(th1))
			bL1 := c1.sub(bladeWidthDir.scale(w1)).sub(bladeThickDir.scale(th1))
			bR1 := c1.add(bladeWidthDir.scale(w1)).sub(bladeThickDir.scale(th1))

			b.timberTrim.addFlatQuad(tL0, tR0, tR1, tL1, 0, f0, 1, f1)
			b.timberTrim.addFlatQuad(bR0, bL0, bL1, bR1, 0, f0, 1, f1)
			b.timberTrim.addFlatQuad(bL0, tL0, tL1, bL1, 0, f0, 0.2, f1)
			b.timberTrim.addFlatQuad(tR0, bR0, bR1, tR1, 0, f0, 0.2, f1)
			if i == bladeSegs-1 {
				b.timberTrim.addFlatQuad(bL1, tL1, tR1, bR1, 0, 0, 1, 1)
			}
		}
	}
}

func (b *mrwbtBuilder) buildDinghyDetails() {
	// Woven rope harbor fenders hanging on port and starboard quarters.
	for _, side := range []float64{-1, 1} {
		for _, tPos := range []float64{0.34, 0.68} {
			pGun := mrwbtHullPoint(b.spec, tPos, 1.0, side)
			fenderTop := pGun.add(mrwbtVec3{side * 0.048, -0.05, 0})
			fenderBot := fenderTop.add(mrwbtVec3{0, -0.19, 0})
			// Hanging lanyard from gunwale.
			b.ropeMat.addCylinder(pGun.add(mrwbtVec3{side * 0.01, 0.01, 0}), fenderTop, 0.006, 0.006, 6, true, true)
			// Cylindrical woven rope bumper.
			b.ropeMat.addCylinder(fenderTop, fenderBot, 0.036, 0.036, 10, true, true)
		}
	}

	// Small wooden bailer scoop resting on the aft floorboards.
	floorY := mrwbtKeelY(b.spec, 0.30) + b.spec.plankThick + 0.058
	bx := b.rng.rangeF(-0.14, 0.14)
	bz := (0.30 - 0.5) * b.spec.length
	yaw := b.rng.rangeF(-0.5, 0.5)
	b.timberTrim.addBox(mrwbtVec3{X: bx, Y: floorY + 0.035, Z: bz}, mrwbtVec3{X: 0.11, Y: 0.07, Z: 0.16}, 0, yaw, 0)
	handleOff := (mrwbtVec3{0, 0.04, 0.12}).rotY(yaw)
	b.timberTrim.addCylinder(
		mrwbtVec3{X: bx, Y: floorY + 0.04, Z: bz}.add(handleOff.scale(0.5)),
		mrwbtVec3{X: bx, Y: floorY + 0.04, Z: bz}.add(handleOff),
		0.012, 0.010, 6, true, true,
	)
}

func (b *mrwbtBuilder) buildSkiffDetails() {
	// Brass wear plate lining the stern sculling notch.
	pTop := mrwbtHullPoint(b.spec, 0, 1.0, 1)
	b.goldTrim.addBox(
		mrwbtVec3{X: 0, Y: pTop.Y - 0.062, Z: pTop.Z + 0.016},
		mrwbtVec3{X: 0.14, Y: 0.014, Z: 0.042},
		0, 0, 0,
	)

	// Staved wooden bait bucket with iron hoops and wire bail resting on aft floorboards.
	floorY := mrwbtKeelY(b.spec, 0.30) + b.spec.plankThick + 0.055
	bucketX := 0.18 + b.rng.rangeF(-0.04, 0.04)
	bucketZ := (0.30 - 0.5) * b.spec.length
	bucketBase := mrwbtVec3{X: bucketX, Y: floorY, Z: bucketZ}
	bucketTop := bucketBase.add(mrwbtVec3{0, 0.24, 0})

	// Tapered wooden bucket body.
	b.oakHull.addCylinder(bucketBase, bucketTop, 0.11, 0.135, 14, true, true)
	// Two forged iron hoops around the bucket.
	for _, hf := range []float64{0.25, 0.78} {
		hy := mrwbtLerp(bucketBase.Y, bucketTop.Y, hf)
		hr := mrwbtLerp(0.11, 0.135, hf) + 0.005
		b.ironMetal.addTorus(mrwbtVec3{X: bucketX, Y: hy, Z: bucketZ}, mrwbtVec3{0, 1, 0}, hr, 0.006, 16, 6)
	}
	// Arched iron wire bail handle over the bucket.
	const bailSegs = 12
	bailPts := make([]mrwbtVec3, bailSegs+1)
	bailRad := make([]float64, bailSegs+1)
	for i := 0; i <= bailSegs; i++ {
		ang := mrwbtLerp(0, math.Pi, float64(i)/float64(bailSegs))
		bailPts[i] = bucketTop.add(mrwbtVec3{
			X: math.Cos(ang) * 0.135,
			Y: math.Sin(ang) * 0.12,
			Z: 0,
		})
		bailRad[i] = 0.0045
	}
	b.ironMetal.addTube(bailPts, bailRad, 6, true, true)

	// Coiled fishing net bundle tucked beside the fore floorboards.
	netBase := mrwbtVec3{X: -0.20, Y: floorY + 0.045, Z: (0.68 - 0.5) * b.spec.length}
	b.ropeMat.addTorus(netBase, mrwbtVec3{0, 1, 0}, 0.12, 0.045, 16, 8)
}

func (b *mrwbtBuilder) buildShallopDetails() {
	// 1. Soaring curved swan-neck prow figurehead with gilded crest at the bow.
	pBow := mrwbtHullPoint(b.spec, 1.0, 1.0, 1)
	neckPts := []mrwbtVec3{
		{X: 0, Y: pBow.Y - 0.02, Z: pBow.Z + 0.01},
		{X: 0, Y: pBow.Y + 0.14, Z: pBow.Z + 0.12},
		{X: 0, Y: pBow.Y + 0.34, Z: pBow.Z + 0.17},
		{X: 0, Y: pBow.Y + 0.50, Z: pBow.Z + 0.11},
		{X: 0, Y: pBow.Y + 0.54, Z: pBow.Z + 0.02},
		{X: 0, Y: pBow.Y + 0.49, Z: pBow.Z - 0.05},
	}
	neckRads := []float64{0.046, 0.040, 0.032, 0.026, 0.030, 0.014}
	b.oakHull.addTube(neckPts, neckRads, 10, true, true)

	// Gilded swan beak & brow crown crest.
	beakStart := neckPts[4]
	beakTip := neckPts[5].add(mrwbtVec3{0, -0.02, -0.04})
	b.goldTrim.addCylinder(beakStart, beakTip, 0.015, 0.004, 8, true, true)
	b.goldTrim.addTorus(neckPts[3].add(mrwbtVec3{0, 0.02, 0.01}), mrwbtVec3{1, 0, 0}, 0.038, 0.007, 14, 6)

	// Decorative gilded stern finial scroll on the double-ended sternpost.
	pStern := mrwbtHullPoint(b.spec, 0.0, 1.0, 1)
	finialPts := []mrwbtVec3{
		{X: 0, Y: pStern.Y + 0.04, Z: pStern.Z - 0.05},
		{X: 0, Y: pStern.Y + 0.18, Z: pStern.Z - 0.11},
		{X: 0, Y: pStern.Y + 0.26, Z: pStern.Z - 0.06},
		{X: 0, Y: pStern.Y + 0.22, Z: pStern.Z - 0.01},
	}
	b.goldTrim.addTube(finialPts, []float64{0.022, 0.018, 0.015, 0.012}, 8, true, true)

	// 2. Curved gilded lantern post near the bow with hanging hexagonal glowing lantern.
	postBase := mrwbtVec3{X: 0, Y: pBow.Y - 0.06, Z: pBow.Z - 0.24}
	postPts := []mrwbtVec3{
		postBase,
		postBase.add(mrwbtVec3{0, 0.34, 0.02}),
		postBase.add(mrwbtVec3{0, 0.62, 0.10}),
		postBase.add(mrwbtVec3{0, 0.72, 0.22}),
		postBase.add(mrwbtVec3{0, 0.66, 0.30}),
	}
	b.goldTrim.addTube(postPts, []float64{0.018, 0.015, 0.013, 0.011, 0.010}, 8, true, true)

	hookPt := postPts[len(postPts)-1]
	lanternTop := hookPt.add(mrwbtVec3{0, -0.05, 0})
	lanternBot := lanternTop.add(mrwbtVec3{0, -0.15, 0})
	// Hanging chain/link.
	b.goldTrim.addCylinder(hookPt, lanternTop, 0.005, 0.005, 6, true, true)
	// Hexagonal lantern roof cap and base pan.
	b.goldTrim.addCylinder(lanternTop.add(mrwbtVec3{0, 0.03, 0}), lanternTop, 0.012, 0.068, 6, true, true)
	b.goldTrim.addCylinder(lanternBot, lanternBot.add(mrwbtVec3{0, -0.025, 0}), 0.058, 0.025, 6, true, true)
	// Emissive warm glowing glass core.
	b.lanternGlow.addCylinder(lanternBot.add(mrwbtVec3{0, 0.008, 0}), lanternTop.add(mrwbtVec3{0, -0.008, 0}), 0.044, 0.052, 6, true, true)
	// 6 vertical lantern cage ribs.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		p0 := lanternBot.add(mrwbtVec3{math.Cos(ang) * 0.052, 0, math.Sin(ang) * 0.052})
		p1 := lanternTop.add(mrwbtVec3{math.Cos(ang) * 0.060, 0, math.Sin(ang) * 0.060})
		b.goldTrim.addCylinder(p0, p1, 0.0045, 0.0045, 5, true, true)
	}

	// 3. Cushioned velvet stern seat with bolster roll.
	pSL := mrwbtHullPoint(b.spec, 0.18, 0.70, -1)
	pSR := mrwbtHullPoint(b.spec, 0.18, 0.70, +1)
	seatSpan := (pSR.X - pSL.X) - b.spec.plankThick*2.6
	seatY := (pSL.Y + pSR.Y) * 0.5
	seatZ := (pSL.Z + pSR.Z) * 0.5

	if seatSpan > 0.20 {
		// Main tufted cushion pad.
		b.cushionMat.addBox(
			mrwbtVec3{X: 0, Y: seatY + 0.042, Z: seatZ},
			mrwbtVec3{X: seatSpan * 0.92, Y: 0.058, Z: 0.34},
			0, 0, 0,
		)
		// Rounded backrest bolster cylinder along the aft edge.
		b.cushionMat.addCylinder(
			mrwbtVec3{X: -seatSpan * 0.42, Y: seatY + 0.095, Z: seatZ - 0.13},
			mrwbtVec3{X: +seatSpan * 0.42, Y: seatY + 0.095, Z: seatZ - 0.13},
			0.048, 0.048, 10, true, true,
		)
		// Gold cord piping along bolster ends.
		for _, side := range []float64{-1, 1} {
			b.goldTrim.addTorus(
				mrwbtVec3{X: side * seatSpan * 0.42, Y: seatY + 0.095, Z: seatZ - 0.13},
				mrwbtVec3{1, 0, 0},
				0.049, 0.007, 12, 6,
			)
		}
	}
}

func mrwbtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}
