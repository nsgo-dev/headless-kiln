package mesho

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
	mojpkStyleClassic   = "classic"
	mojpkStyleWasteland = "wasteland"
	mojpkStyleModern    = "modern"

	mojpkMatPainted    = "painted"
	mojpkMatRusted     = "rusted"
	mojpkMatIndustrial = "industrial"
	mojpkMatDesert     = "desert"
	mojpkMatOffshore   = "offshore"

	mojpkDefaultStyle  = mojpkStyleClassic
	mojpkDefaultLength = 0.0
	mojpkDefaultWidth  = 0.0
	mojpkDefaultHeight = 0.0
	mojpkDefaultPhase  = 0.15
	mojpkDefaultLit    = true
	mojpkDefaultSeed   = int64(1)

	mojpkMinLength = 3.0
	mojpkMaxLength = 24.0
	mojpkMinWidth  = 1.4
	mojpkMaxWidth  = 10.0
	mojpkMinHeight = 2.2
	mojpkMaxHeight = 16.0
)

var MeshoilpumpjackCommand = &clikit.Command{
	Name:    "meshoilpumpjack",
	Summary: "Generate procedural oilfield nodding-donkey pumpjack and wellhead rig GLBs (classic, wasteland, modern)",
	Define:  mojpkDefine,
}

type mojpkOptions struct {
	Style    string
	Material string
	Length   float64
	Width    float64
	Height   float64
	Phase    float64
	Lit      bool
	Seed     int64
}

type mojpkReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Phase       float64    `json:"phase"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mojpkResult struct {
	clikit.Result
	mojpkReport
}

func mojpkValidStyle(s string) bool {
	switch s {
	case mojpkStyleClassic, mojpkStyleWasteland, mojpkStyleModern:
		return true
	default:
		return false
	}
}

func mojpkValidMaterial(m string) bool {
	switch m {
	case mojpkMatPainted, mojpkMatRusted, mojpkMatIndustrial, mojpkMatDesert, mojpkMatOffshore:
		return true
	default:
		return false
	}
}

func mojpkDefaultMaterialForStyle(style string) string {
	switch style {
	case mojpkStyleWasteland:
		return mojpkMatRusted
	case mojpkStyleModern:
		return mojpkMatIndustrial
	default:
		return mojpkMatPainted
	}
}

func mojpkStyleDefaultDims(style string) (length, width, height float64) {
	switch style {
	case mojpkStyleWasteland:
		return 7.2, 2.6, 5.2
	case mojpkStyleModern:
		return 6.4, 2.5, 3.9
	default:
		return 7.4, 2.6, 5.4
	}
}

func mojpkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		length   float64
		width    float64
		height   float64
		phase    float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mojpkDefaultStyle, "pumpjack `style`: classic, wasteland, or modern")
	fs.StringVar(&material, "material", "", "material `preset`: painted, rusted, industrial, desert, or offshore (empty uses style default)")
	fs.Float64Var(&length, "length", mojpkDefaultLength, "overall unit `length` in meters (0 uses style default; 3.0..24.0)")
	fs.Float64Var(&width, "width", mojpkDefaultWidth, "overall skid `width` in meters (0 uses style default; 1.4..10.0)")
	fs.Float64Var(&height, "height", mojpkDefaultHeight, "overall rig `height` in meters (0 uses style default; 2.2..16.0)")
	fs.Float64Var(&phase, "phase", mojpkDefaultPhase, "walking-beam cycle `phase` in [0.0, 1.0] articulating horsehead, pitman arms, and counterweight cranks")
	fs.BoolVar(&lit, "lit", mojpkDefaultLit, "enable emissive warning beacon and control panel status LEDs")
	fs.Int64Var(&seed, "seed", mojpkDefaultSeed, "deterministic PRNG `seed` for weathering, scrap, and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh oilpumpjack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh oilpumpjack needs -o <output.glb>")
		}
		return mojpkRun(a, "meshoilpumpjack", mojpkArgs{
			style: style, material: material, length: length, width: width, height: height, phase: phase, lit: lit, seed: seed, out: outPath, asJSON: asJSON,
		})
	}
}

// mojpkArgs are the flags of gen mesh oilpumpjack.
type mojpkArgs struct {
	style, material       string
	length, width, height float64
	phase                 float64
	lit                   bool
	seed                  int64
	out                   string
	asJSON                bool
}

// RunClassicPumpjack builds the default classic pumpjack of kiln gen mesh oilpumpjack for the pumpjack presets of gen mesh oilrig and gen mesh pump, which forward to it: length and width of 0 use the style default, and every other flag of oilpumpjack keeps its default. command names the forwarding command in the JSON report.
func RunClassicPumpjack(a *clikit.IO, command, outPath string, length, width float64, seed int64, asJSON bool) error {
	return mojpkRun(a, command, mojpkArgs{
		style: mojpkDefaultStyle, length: length, width: width, height: mojpkDefaultHeight, phase: mojpkDefaultPhase, lit: mojpkDefaultLit, seed: seed, out: outPath, asJSON: asJSON,
	})
}

func mojpkRun(a *clikit.IO, command string, v mojpkArgs) error {
	style, material, length, width, height, phase, lit, seed, outPath, asJSON := v.style, v.material, v.length, v.width, v.height, v.phase, v.lit, v.seed, v.out, v.asJSON

	styleNorm := strings.ToLower(strings.TrimSpace(style))
	if !mojpkValidStyle(styleNorm) {
		return clikit.Usagef("-style must be classic, wasteland, or modern, got %q", style)
	}

	matNorm := strings.ToLower(strings.TrimSpace(material))
	if matNorm == "" {
		matNorm = mojpkDefaultMaterialForStyle(styleNorm)
	} else if !mojpkValidMaterial(matNorm) {
		return clikit.Usagef("-material must be painted, rusted, industrial, desert, or offshore, got %q", material)
	}

	defL, defW, defH := mojpkStyleDefaultDims(styleNorm)
	if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < mojpkMinLength || length > mojpkMaxLength)) {
		return clikit.Usagef("-length must be 0 or finite in [%.1f, %.1f], got %v", mojpkMinLength, mojpkMaxLength, length)
	}
	if length == 0 {
		length = defL
	}

	if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mojpkMinWidth || width > mojpkMaxWidth)) {
		return clikit.Usagef("-width must be 0 or finite in [%.1f, %.1f], got %v", mojpkMinWidth, mojpkMaxWidth, width)
	}
	if width == 0 {
		width = defW
	}

	if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mojpkMinHeight || height > mojpkMaxHeight)) {
		return clikit.Usagef("-height must be 0 or finite in [%.1f, %.1f], got %v", mojpkMinHeight, mojpkMaxHeight, height)
	}
	if height == 0 {
		height = defH
	}

	if math.IsNaN(phase) || math.IsInf(phase, 0) || phase < 0.0 || phase > 1.0 {
		return clikit.Usagef("-phase must be finite and in [0.0, 1.0], got %v", phase)
	}

	opts := mojpkOptions{
		Style:    styleNorm,
		Material: matNorm,
		Length:   length,
		Width:    width,
		Height:   height,
		Phase:    phase,
		Lit:      lit,
		Seed:     seed,
	}

	rep, err := mojpkWriteGLB(outPath, opts)
	if err != nil {
		return err
	}

	doc := mojpkResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: command},
		mojpkReport: rep,
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, phase=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Phase, rep.Lit,
			rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mojpkRNG struct {
	state uint64
}

func mojpkNewRNG(seed int64) *mojpkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mojpkRNG{state: s}
}

func (r *mojpkRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mojpkRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mojpkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mojpkTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mojpkIdentity() mojpkTransform {
	return mojpkTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mojpkTranslate(x, y, z float64) mojpkTransform {
	t := mojpkIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mojpkRotX(rad float64) mojpkTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mojpkTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mojpkRotY(rad float64) mojpkTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mojpkTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mojpkRotZ(rad float64) mojpkTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mojpkTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mojpkTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mojpkTransform) pt(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mojpkTransform) mul(o mojpkTransform) mojpkTransform {
	return mojpkTransform{
		pos:   t.pt(o.pos[0], o.pos[1], o.pos[2]),
		right: t.vec(o.right[0], o.right[1], o.right[2]),
		up:    t.vec(o.up[0], o.up[1], o.up[2]),
		fwd:   t.vec(o.fwd[0], o.fwd[1], o.fwd[2]),
	}
}

func mojpkCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mojpkNormalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

// mojpkFrameAlongY returns a transform centered at midpoint(p0, p1) whose local +Y points from p0 to p1.
func mojpkFrameAlongY(p0, p1 [3]float64) (mojpkTransform, float64) {
	dx := p1[0] - p0[0]
	dy := p1[1] - p0[1]
	dz := p1[2] - p0[2]
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-7 {
		return mojpkTranslate(p0[0], p0[1], p0[2]), 0
	}
	up := [3]float64{dx / dist, dy / dist, dz / dist}
	ref := [3]float64{1, 0, 0}
	if math.Abs(up[0]) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	fwd := mojpkNormalize(mojpkCross(ref, up))
	right := mojpkNormalize(mojpkCross(up, fwd))
	return mojpkTransform{
		pos:   [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5},
		right: right,
		up:    up,
		fwd:   fwd,
	}, dist
}

// -----------------------------------------------------------------------------
// Mesh builder primitives
// -----------------------------------------------------------------------------

type mojpkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mojpkSubmesh) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mojpkNormalize(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mojpkSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mojpkSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mojpkAddBox(m *mojpkSubmesh, xf mojpkTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n [3]float64
		c [4][3]float64
		u [4][2]float64
	}
	faces := []face{
		// +X
		{
			n: [3]float64{1, 0, 0},
			c: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			u: [4][2]float64{{0, 0}, {sz, 0}, {sz, sy}, {0, sy}},
		},
		// -X
		{
			n: [3]float64{-1, 0, 0},
			c: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			u: [4][2]float64{{0, 0}, {sz, 0}, {sz, sy}, {0, sy}},
		},
		// +Y
		{
			n: [3]float64{0, 1, 0},
			c: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			u: [4][2]float64{{0, 0}, {sx, 0}, {sx, sz}, {0, sz}},
		},
		// -Y
		{
			n: [3]float64{0, -1, 0},
			c: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			u: [4][2]float64{{0, 0}, {sx, 0}, {sx, sz}, {0, sz}},
		},
		// +Z
		{
			n: [3]float64{0, 0, 1},
			c: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			u: [4][2]float64{{0, 0}, {sx, 0}, {sx, sy}, {0, sy}},
		},
		// -Z
		{
			n: [3]float64{0, 0, -1},
			c: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			u: [4][2]float64{{0, 0}, {sx, 0}, {sx, sy}, {0, sy}},
		},
	}
	for _, f := range faces {
		wn := xf.vec(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			wp := xf.pt(f.c[i][0], f.c[i][1], f.c[i][2])
			idx[i] = m.addVert(wp, wn, f.u[i][0], f.u[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mojpkAddCylinder(m *mojpkSubmesh, xf mojpkTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	hy := height * 0.5
	slope := (rBot - rTop) / height

	botIdx := make([]uint32, segs+1)
	topIdx := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		ln := mojpkNormalize([3]float64{ca, slope, sa})
		wn := xf.vec(ln[0], ln[1], ln[2])

		pb := xf.pt(rBot*ca, -hy, rBot*sa)
		pt := xf.pt(rTop*ca, hy, rTop*sa)
		botIdx[i] = m.addVert(pb, wn, frac, 0)
		topIdx[i] = m.addVert(pt, wn, frac, height)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(botIdx[i], topIdx[i], topIdx[i+1], botIdx[i+1])
	}

	if capTop && rTop > 1e-6 {
		wn := xf.vec(0, 1, 0)
		center := m.addVert(xf.pt(0, hy, 0), wn, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = m.addVert(xf.pt(rTop*ca, hy, rTop*sa), wn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i+1], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		wn := xf.vec(0, -1, 0)
		center := m.addVert(xf.pt(0, -hy, 0), wn, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = m.addVert(xf.pt(rBot*ca, -hy, rBot*sa), wn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[i+1])
		}
	}
}

func mojpkAddStrut(m *mojpkSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int) {
	xf, dist := mojpkFrameAlongY(p0, p1)
	if dist <= 1e-6 {
		return
	}
	mojpkAddCylinder(m, xf, r0, r1, dist, segs, true, true)
}

func mojpkAddBoxBeam(m *mojpkSubmesh, p0, p1 [3]float64, sx, sz float64) {
	xf, dist := mojpkFrameAlongY(p0, p1)
	if dist <= 1e-6 {
		return
	}
	mojpkAddBox(m, xf, sx, dist, sz)
}

func mojpkAddIBeamZ(m *mojpkSubmesh, xf mojpkTransform, lengthZ, widthX, heightY, flangeT, webT float64) {
	if lengthZ <= 1e-6 || widthX <= 1e-6 || heightY <= 1e-6 {
		return
	}
	webH := heightY - 2*flangeT
	if webH < 0.01 {
		mojpkAddBox(m, xf, widthX, heightY, lengthZ)
		return
	}
	// Top flange
	mojpkAddBox(m, xf.mul(mojpkTranslate(0, (heightY-flangeT)*0.5, 0)), widthX, flangeT, lengthZ)
	// Bottom flange
	mojpkAddBox(m, xf.mul(mojpkTranslate(0, -(heightY-flangeT)*0.5, 0)), widthX, flangeT, lengthZ)
	// Center web
	mojpkAddBox(m, xf, webT, webH, lengthZ)
}

func mojpkAddSphere(m *mojpkSubmesh, xf mojpkTransform, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx, ly, lz := rx*sp*ct, ry*cp, rz*sp*st
			ln := mojpkNormalize([3]float64{sp * ct / rx, cp / ry, sp * st / rz})
			row[s] = m.addVert(xf.pt(lx, ly, lz), xf.vec(ln[0], ln[1], ln[2]), u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				m.addTri(a, d, b)
			}
			if r < rings-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

func mojpkAddTorus(m *mojpkSubmesh, xf mojpkTransform, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		phi := u * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			th := v * 2.0 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			rad := majorR + minorR*ct
			lx := rad * cp
			ly := minorR * st
			lz := rad * sp
			ln := [3]float64{ct * cp, st, ct * sp}
			row[j] = m.addVert(xf.pt(lx, ly, lz), xf.vec(ln[0], ln[1], ln[2]), u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Material palettes
// -----------------------------------------------------------------------------

type mojpkPalette struct {
	frameCol    [3]float32
	frameR      float32
	frameM      float32
	ironCol     [3]float32
	ironR       float32
	ironM       float32
	accentCol   [3]float32
	accentR     float32
	accentM     float32
	chromeCol   [3]float32
	chromeR     float32
	chromeM     float32
	valveCol    [3]float32
	valveR      float32
	valveM      float32
	cableCol    [3]float32
	cableR      float32
	cableM      float32
	concreteCol [3]float32
	concreteR   float32
	concreteM   float32
	beaconCol   [3]float32
	beaconEm    math3d.Vec3
}

func mojpkBuildPalette(material, style string, lit bool) mojpkPalette {
	var p mojpkPalette
	switch material {
	case mojpkMatRusted:
		p = mojpkPalette{
			frameCol:    [3]float32{0.34, 0.21, 0.14},
			frameR:      0.84,
			frameM:      0.38,
			ironCol:     [3]float32{0.20, 0.15, 0.12},
			ironR:       0.78,
			ironM:       0.52,
			accentCol:   [3]float32{0.48, 0.26, 0.12},
			accentR:     0.86,
			accentM:     0.28,
			chromeCol:   [3]float32{0.62, 0.60, 0.56},
			chromeR:     0.32,
			chromeM:     0.86,
			valveCol:    [3]float32{0.46, 0.17, 0.12},
			valveR:      0.76,
			valveM:      0.34,
			cableCol:    [3]float32{0.14, 0.13, 0.12},
			cableR:      0.80,
			cableM:      0.22,
			concreteCol: [3]float32{0.52, 0.46, 0.37},
			concreteR:   0.92,
			concreteM:   0.02,
		}
	case mojpkMatIndustrial:
		p = mojpkPalette{
			frameCol:    [3]float32{0.18, 0.34, 0.48},
			frameR:      0.42,
			frameM:      0.58,
			ironCol:     [3]float32{0.16, 0.18, 0.21},
			ironR:       0.48,
			ironM:       0.74,
			accentCol:   [3]float32{0.86, 0.88, 0.90},
			accentR:     0.36,
			accentM:     0.45,
			chromeCol:   [3]float32{0.84, 0.87, 0.90},
			chromeR:     0.14,
			chromeM:     0.96,
			valveCol:    [3]float32{0.76, 0.18, 0.16},
			valveR:      0.40,
			valveM:      0.50,
			cableCol:    [3]float32{0.12, 0.13, 0.15},
			cableR:      0.66,
			cableM:      0.24,
			concreteCol: [3]float32{0.58, 0.59, 0.60},
			concreteR:   0.88,
			concreteM:   0.03,
		}
	case mojpkMatDesert:
		p = mojpkPalette{
			frameCol:    [3]float32{0.58, 0.49, 0.34},
			frameR:      0.72,
			frameM:      0.32,
			ironCol:     [3]float32{0.24, 0.22, 0.19},
			ironR:       0.68,
			ironM:       0.58,
			accentCol:   [3]float32{0.78, 0.48, 0.14},
			accentR:     0.64,
			accentM:     0.28,
			chromeCol:   [3]float32{0.74, 0.72, 0.68},
			chromeR:     0.22,
			chromeM:     0.90,
			valveCol:    [3]float32{0.62, 0.20, 0.14},
			valveR:      0.58,
			valveM:      0.40,
			cableCol:    [3]float32{0.16, 0.15, 0.13},
			cableR:      0.76,
			cableM:      0.20,
			concreteCol: [3]float32{0.66, 0.58, 0.44},
			concreteR:   0.92,
			concreteM:   0.02,
		}
	case mojpkMatOffshore:
		p = mojpkPalette{
			frameCol:    [3]float32{0.82, 0.62, 0.10},
			frameR:      0.40,
			frameM:      0.46,
			ironCol:     [3]float32{0.15, 0.19, 0.24},
			ironR:       0.46,
			ironM:       0.76,
			accentCol:   [3]float32{0.84, 0.22, 0.12},
			accentR:     0.38,
			accentM:     0.42,
			chromeCol:   [3]float32{0.84, 0.86, 0.89},
			chromeR:     0.15,
			chromeM:     0.95,
			valveCol:    [3]float32{0.14, 0.54, 0.34},
			valveR:      0.42,
			valveM:      0.48,
			cableCol:    [3]float32{0.11, 0.13, 0.16},
			cableR:      0.64,
			cableM:      0.28,
			concreteCol: [3]float32{0.52, 0.55, 0.58},
			concreteR:   0.86,
			concreteM:   0.04,
		}
	default: // painted (Classic Texas oilfield black/gold/red)
		p = mojpkPalette{
			frameCol:    [3]float32{0.16, 0.18, 0.20},
			frameR:      0.52,
			frameM:      0.62,
			ironCol:     [3]float32{0.11, 0.12, 0.13},
			ironR:       0.56,
			ironM:       0.74,
			accentCol:   [3]float32{0.84, 0.58, 0.10},
			accentR:     0.44,
			accentM:     0.36,
			chromeCol:   [3]float32{0.82, 0.84, 0.86},
			chromeR:     0.16,
			chromeM:     0.94,
			valveCol:    [3]float32{0.72, 0.16, 0.14},
			valveR:      0.46,
			valveM:      0.45,
			cableCol:    [3]float32{0.13, 0.14, 0.15},
			cableR:      0.72,
			cableM:      0.28,
			concreteCol: [3]float32{0.56, 0.55, 0.52},
			concreteR:   0.90,
			concreteM:   0.02,
		}
	}

	if lit {
		if style == mojpkStyleModern {
			p.beaconCol = [3]float32{0.25, 0.92, 0.45}
			p.beaconEm = math3d.Vec3{X: 0.35, Y: 2.2, Z: 0.65}
		} else {
			p.beaconCol = [3]float32{1.0, 0.56, 0.08}
			p.beaconEm = math3d.Vec3{X: 2.6, Y: 1.15, Z: 0.12}
		}
	} else {
		p.beaconCol = [3]float32{0.28, 0.18, 0.10}
		p.beaconEm = math3d.Vec3{}
	}
	return p
}

// -----------------------------------------------------------------------------
// Pumpjack procedural builder
// -----------------------------------------------------------------------------

type mojpkBuilder struct {
	frame    *mojpkSubmesh
	iron     *mojpkSubmesh
	accent   *mojpkSubmesh
	chrome   *mojpkSubmesh
	valve    *mojpkSubmesh
	cable    *mojpkSubmesh
	concrete *mojpkSubmesh
	beacon   *mojpkSubmesh
}

func mojpkNewBuilder() *mojpkBuilder {
	return &mojpkBuilder{
		frame:    &mojpkSubmesh{},
		iron:     &mojpkSubmesh{},
		accent:   &mojpkSubmesh{},
		chrome:   &mojpkSubmesh{},
		valve:    &mojpkSubmesh{},
		cable:    &mojpkSubmesh{},
		concrete: &mojpkSubmesh{},
		beacon:   &mojpkSubmesh{},
	}
}

func (b *mojpkBuilder) allSubmeshes() []*mojpkSubmesh {
	return []*mojpkSubmesh{
		b.frame, b.iron, b.accent, b.chrome,
		b.valve, b.cable, b.concrete, b.beacon,
	}
}

// mojpkKinematics stores the shared dimensional layout and articulated joint coordinates
// for the pumpjack at the requested cycle phase.
type mojpkKinematics struct {
	L, W, H float64

	// Skid dimensions
	skidY     float64 // top surface of skid I-beams
	skidH     float64 // height of skid I-beams
	skidZMin  float64
	skidZMax  float64
	railX     float64 // half-spacing between left/right skid I-beams
	padH      float64 // concrete pad thickness under skid
	baseBeamW float64 // flange width of skid I-beam
	flangeT   float64
	webT      float64

	// Samson post & saddle bearing pivot
	pivotZ float64
	pivotY float64

	// Walking beam & horsehead geometry
	beamFront float64 // distance from pivot to front of beam (before arc face)
	beamTail  float64 // distance from pivot to rear equalizer bearing
	beamH     float64
	beamW     float64
	arcR      float64 // radius from pivot to horsehead outer arc face (constant wellhead Z)
	wellZ     float64 // exact Z of polished rod & wellhead Christmas tree

	// Gearbox & crank shaft
	crankZ      float64
	crankY      float64
	crankR      float64 // wrist-pin orbit radius
	crankArmLen float64 // total counterweight arm radius
	crankX      float64 // lateral half-spacing of crank arms & pitman arms

	// Articulated angles & joint positions at opts.Phase
	theta  float64 // crank angle (rad)
	alpha  float64 // walking beam pitch angle (rad, positive = horsehead up)
	tailY  float64 // equalizer bearing world Y
	tailZ  float64 // equalizer bearing world Z
	pinY   float64 // crank wrist-pin world Y
	pinZ   float64 // crank wrist-pin world Z
	rodTop float64 // carrier bar Y on the polished rod
}

func mojpkComputeKinematics(opts mojpkOptions) mojpkKinematics {
	L, W, H := opts.Length, opts.Width, opts.Height
	k := mojpkKinematics{
		L: L,
		W: W,
		H: H,
	}

	k.padH = math.Max(0.10, H*0.025)
	k.skidH = math.Max(0.18, H*0.048)
	k.skidY = k.padH + k.skidH
	k.baseBeamW = math.Max(0.16, W*0.095)
	k.flangeT = math.Max(0.022, k.skidH*0.14)
	k.webT = math.Max(0.018, k.baseBeamW*0.14)
	k.railX = W * 0.30

	// Skid spans from rear motor (-0.50*L) to near the wellhead (+0.36*L),
	// leaving room for the wellhead cellar & Christmas tree at +0.44*L.
	k.skidZMin = -L * 0.48
	k.skidZMax = L * 0.34

	if opts.Style == mojpkStyleModern {
		k.pivotZ = L * 0.06
		k.pivotY = H * 0.64
		k.beamFront = L * 0.29
		k.beamTail = L * 0.27
		k.beamH = math.Max(0.22, H*0.085)
		k.beamW = math.Max(0.18, W*0.10)
		k.arcR = L * 0.36
		k.crankZ = -L * 0.21
		k.crankY = k.skidY + H*0.21
		k.crankR = math.Min(H*0.13, L*0.085)
		k.crankArmLen = k.crankR * 1.65
		k.crankX = W * 0.27
	} else {
		k.pivotZ = L * 0.05
		k.pivotY = H * 0.68
		k.beamFront = L * 0.30
		k.beamTail = L * 0.28
		k.beamH = math.Max(0.24, H*0.075)
		k.beamW = math.Max(0.18, W*0.095)
		k.arcR = L * 0.38
		k.crankZ = -L * 0.22
		k.crankY = k.skidY + H*0.24
		k.crankR = math.Min(H*0.15, L*0.095)
		k.crankArmLen = k.crankR * 1.85
		k.crankX = W * 0.29
	}

	k.wellZ = k.pivotZ + k.arcR

	// Articulated kinematics at phase in [0, 1]
	k.theta = opts.Phase * 2.0 * math.Pi
	maxAlpha := 0.26 // ~15 deg
	if opts.Style == mojpkStyleModern {
		maxAlpha = 0.21 // ~12 deg low-profile stroke
	}
	// When crank pin goes down (sin(theta) < 0), tail goes down and horsehead nods up (+alpha).
	k.alpha = -maxAlpha * math.Sin(k.theta)

	// Equalizer bearing at rear of walking beam
	k.tailZ = k.pivotZ - k.beamTail*math.Cos(k.alpha)
	k.tailY = k.pivotY - k.beamTail*math.Sin(k.alpha)

	// Crank wrist pin
	k.pinZ = k.crankZ + k.crankR*math.Cos(k.theta)
	k.pinY = k.crankY + k.crankR*math.Sin(k.theta)

	// Carrier bar vertical position along polished rod (above Christmas tree stuffing box)
	midRodY := k.skidY + H*0.30
	k.rodTop = midRodY + k.arcR*math.Sin(k.alpha)*0.85
	minRodY := k.skidY + H*0.18
	if k.rodTop < minRodY {
		k.rodTop = minRodY
	}
	return k
}

func mojpkBuildSkidBase(b *mojpkBuilder, k mojpkKinematics, opts mojpkOptions, rng *mojpkRNG) {
	skidLen := k.skidZMax - k.skidZMin
	skidMidZ := (k.skidZMin + k.skidZMax) * 0.5

	// Concrete foundation piers / slab under the skid
	padW := k.W * 0.86
	padL := skidLen + 0.35
	mojpkAddBox(b.concrete, mojpkTranslate(0, k.padH*0.5, skidMidZ), padW, k.padH, padL)

	// Wellhead concrete cellar pad
	cellarR := math.Max(0.45, k.W*0.24)
	mojpkAddCylinder(b.concrete, mojpkTranslate(0, k.padH*0.5, k.wellZ), cellarR*1.08, cellarR, k.padH, 16, true, true)

	// Two heavy longitudinal wide-flange I-beam skid rails
	beamCenterY := k.padH + k.skidH*0.5
	for _, side := range []float64{-1, 1} {
		rx := side * k.railX
		mojpkAddIBeamZ(b.frame, mojpkTranslate(rx, beamCenterY, skidMidZ), skidLen, k.baseBeamW, k.skidH, k.flangeT, k.webT)

		// Vertical web stiffener plates along each skid rail
		nStiff := 7
		for i := 0; i < nStiff; i++ {
			t := float64(i) / float64(nStiff-1)
			sz := k.skidZMin + 0.18 + t*(skidLen-0.36)
			mojpkAddBox(b.iron, mojpkTranslate(rx, beamCenterY, sz), k.baseBeamW*0.92, k.skidH-2*k.flangeT, 0.025)
		}

		// Heavy anchor bolt base plates & hold-down bolts
		for _, az := range []float64{k.skidZMin + 0.25, k.crankZ, k.pivotZ, k.skidZMax - 0.25} {
			mojpkAddBox(b.iron, mojpkTranslate(rx, k.padH+0.02, az), k.baseBeamW*1.65, 0.04, 0.26)
			for _, bx := range []float64{-0.65, 0.65} {
				mojpkAddCylinder(b.chrome, mojpkTranslate(rx+bx*k.baseBeamW, k.padH+0.065, az), 0.018, 0.018, 0.06, 6, false, true)
			}
		}
	}

	// Transverse cross-member I-beams tying left and right rails together
	crossZs := []float64{
		k.skidZMin + 0.14,
		k.skidZMin + skidLen*0.18,
		k.crankZ - 0.35,
		k.crankZ + 0.35,
		k.pivotZ - 0.45,
		k.pivotZ + 0.45,
		k.skidZMax - 0.14,
	}
	crossSpan := k.railX*2.0 - k.baseBeamW*0.4
	for _, cz := range crossZs {
		xf := mojpkTranslate(0, beamCenterY, cz).mul(mojpkRotY(math.Pi * 0.5))
		mojpkAddIBeamZ(b.frame, xf, crossSpan, k.baseBeamW*0.82, k.skidH*0.86, k.flangeT*0.85, k.webT*0.85)
	}

	// Decking / steel walkway plate over the motor & ladder base zone
	deckZ0 := k.skidZMin + 0.12
	deckZ1 := k.crankZ - 0.42
	if deckZ1 > deckZ0+0.2 {
		mojpkAddBox(b.iron, mojpkTranslate(0, k.skidY+0.015, (deckZ0+deckZ1)*0.5), k.railX*2.0+k.baseBeamW*0.5, 0.03, deckZ1-deckZ0)
	}

	// Safety perimeter guardrails around the counterweight sweep zone
	guardX := k.W * 0.48
	guardH := math.Min(1.15, k.H*0.24)
	guardZ0 := k.crankZ - k.crankArmLen - 0.28
	guardZ1 := k.crankZ + k.crankArmLen + 0.22
	if guardZ0 < k.skidZMin-0.25 {
		guardZ0 = k.skidZMin - 0.25
	}
	for _, side := range []float64{-1, 1} {
		gx := side * guardX
		postZs := []float64{guardZ0, (guardZ0 + guardZ1) * 0.5, guardZ1}
		for pi, pz := range postZs {
			tiltX := 0.0
			postTop := k.padH + guardH
			if opts.Style == mojpkStyleWasteland {
				tiltX = rng.rangeF(-0.08, 0.08)
				if pi == 1 && rng.float64() < 0.4 {
					postTop *= 0.72
				}
			}
			mojpkAddStrut(b.accent, [3]float64{gx, k.padH, pz}, [3]float64{gx + tiltX, postTop, pz}, 0.024, 0.024, 8)
		}
		// Top & mid horizontal rails
		if opts.Style != mojpkStyleWasteland || rng.float64() > 0.2 {
			mojpkAddStrut(b.accent, [3]float64{gx, k.padH + guardH, guardZ0}, [3]float64{gx, k.padH + guardH, guardZ1}, 0.022, 0.022, 8)
		}
		mojpkAddStrut(b.accent, [3]float64{gx, k.padH + guardH*0.52, guardZ0}, [3]float64{gx, k.padH + guardH*0.52, guardZ1}, 0.018, 0.018, 8)
	}

	// Wasteland extra details: weathered oil drum & scrap steel patch on skid
	if opts.Style == mojpkStyleWasteland {
		drumX := -k.W * 0.42
		drumZ := k.pivotZ + 0.65 + rng.rangeF(-0.15, 0.15)
		drumR := 0.27
		drumH := 0.84
		mojpkAddCylinder(b.accent, mojpkTranslate(drumX, k.padH+drumH*0.5, drumZ), drumR, drumR, drumH, 14, true, true)
		// Drum rolling ribs
		for _, ry := range []float64{0.22, 0.50, 0.78} {
			mojpkAddTorus(b.iron, mojpkTranslate(drumX, k.padH+drumH*ry, drumZ), drumR+0.008, 0.014, 14, 6)
		}
		// Welded scrap repair plate on right skid rail
		patchZ := k.pivotZ + rng.rangeF(-0.4, 0.4)
		mojpkAddBox(b.accent, mojpkTranslate(k.railX+k.baseBeamW*0.52, beamCenterY, patchZ).mul(mojpkRotX(rng.rangeF(-0.08, 0.08))), 0.025, k.skidH*0.8, 0.65)
	}
}

func mojpkBuildSamsonPost(b *mojpkBuilder, k mojpkKinematics, opts mojpkOptions, rng *mojpkRNG) {
	topY := k.pivotY - k.beamH*0.65
	legThick := math.Max(0.11, k.W*0.052)

	// Base footprints of the 4 A-frame legs on the skid rails
	frontZ := k.pivotZ + k.L*0.095
	rearZ := k.pivotZ - k.L*0.115
	if opts.Style == mojpkStyleModern {
		frontZ = k.pivotZ + k.L*0.11
		rearZ = k.pivotZ - k.L*0.12
	}
	topHalfX := k.beamW * 1.15
	topFrontZ := k.pivotZ + 0.16
	topRearZ := k.pivotZ - 0.16

	for _, side := range []float64{-1, 1} {
		bx := side * k.railX
		tx := side * topHalfX

		// Front A-frame leg
		pF0 := [3]float64{bx, k.skidY, frontZ}
		pF1 := [3]float64{tx, topY, topFrontZ}
		// Rear A-frame leg
		pR0 := [3]float64{bx, k.skidY, rearZ}
		pR1 := [3]float64{tx, topY, topRearZ}

		if opts.Style == mojpkStyleModern {
			// Wide box-girder legs
			mojpkAddBoxBeam(b.frame, pF0, pF1, legThick*1.35, legThick*1.15)
			mojpkAddBoxBeam(b.frame, pR0, pR1, legThick*1.35, legThick*1.15)
		} else {
			mojpkAddBoxBeam(b.frame, pF0, pF1, legThick, legThick)
			mojpkAddBoxBeam(b.frame, pR0, pR1, legThick, legThick)
		}

		// Foot gusset plates on skid
		mojpkAddBox(b.iron, mojpkTranslate(bx, k.skidY+0.04, frontZ), legThick*1.8, 0.08, legThick*2.1)
		mojpkAddBox(b.iron, mojpkTranslate(bx, k.skidY+0.04, rearZ), legThick*1.8, 0.08, legThick*2.1)

		// Side horizontal girts & X-bracing between front and rear legs
		for _, frac := range []float64{0.34, 0.68} {
			fPt := mojpkLerp3(pF0, pF1, frac)
			rPt := mojpkLerp3(pR0, pR1, frac)
			mojpkAddBoxBeam(b.frame, fPt, rPt, legThick*0.55, legThick*0.55)
		}
		if opts.Style != mojpkStyleModern {
			// Diagonal X-bracing in lower bay
			mojpkAddStrut(b.iron, mojpkLerp3(pF0, pF1, 0.06), mojpkLerp3(pR0, pR1, 0.34), 0.028, 0.028, 8)
			mojpkAddStrut(b.iron, mojpkLerp3(pR0, pR1, 0.06), mojpkLerp3(pF0, pF1, 0.34), 0.028, 0.028, 8)
			// Upper bay diagonal
			mojpkAddStrut(b.iron, mojpkLerp3(pF0, pF1, 0.36), mojpkLerp3(pR0, pR1, 0.68), 0.025, 0.025, 8)
		}
	}

	// Transverse cross-bracing connecting left and right A-frames
	for _, frac := range []float64{0.34, 0.68} {
		y := k.skidY + (topY-k.skidY)*frac
		x := k.railX + (topHalfX-k.railX)*frac
		zf := frontZ + (topFrontZ-frontZ)*frac
		zr := rearZ + (topRearZ-rearZ)*frac
		mojpkAddBoxBeam(b.frame, [3]float64{-x, y, zf}, [3]float64{x, y, zf}, legThick*0.52, legThick*0.52)
		mojpkAddBoxBeam(b.frame, [3]float64{-x, y, zr}, [3]float64{x, y, zr}, legThick*0.52, legThick*0.52)
	}

	// Top saddle bearing cap plate & heavy pillow-block saddle bearing
	capW := topHalfX*2.0 + legThick*1.8
	capL := (topFrontZ - topRearZ) + legThick*2.2
	mojpkAddBox(b.iron, mojpkTranslate(0, topY+0.05, k.pivotZ), capW, 0.10, capL)

	// Saddle bearing pedestals (left and right of beam web)
	pedH := k.pivotY - (topY + 0.10) + 0.08
	if pedH < 0.14 {
		pedH = 0.14
	}
	for _, side := range []float64{-1, 1} {
		px := side * (k.beamW*0.62 + 0.08)
		mojpkAddBox(b.iron, mojpkTranslate(px, topY+0.10+pedH*0.5, k.pivotZ), 0.14, pedH, 0.34)
		// Rounded pillow block bearing cap
		mojpkAddCylinder(b.iron, mojpkTranslate(px, k.pivotY, k.pivotZ).mul(mojpkRotZ(math.Pi*0.5)), 0.13, 0.13, 0.18, 12, true, true)
	}
	// Polished central saddle pivot axle
	mojpkAddCylinder(b.chrome, mojpkTranslate(0, k.pivotY, k.pivotZ).mul(mojpkRotZ(math.Pi*0.5)), 0.068, 0.068, capW+0.12, 14, true, true)

	// Modern style: twin hydraulic assist cylinders flanking the samson post
	if opts.Style == mojpkStyleModern {
		for _, side := range []float64{-1, 1} {
			cx := side * (k.railX * 0.78)
			basePt := [3]float64{cx, k.skidY + 0.08, k.pivotZ + k.L*0.14}
			// Upper attachment on walking beam
			attachDist := k.beamFront * 0.42
			topPt := [3]float64{
				cx,
				k.pivotY + attachDist*math.Sin(k.alpha) - k.beamH*0.42,
				k.pivotZ + attachDist*math.Cos(k.alpha),
			}
			midPt := mojpkLerp3(basePt, topPt, 0.56)
			// Outer hydraulic barrel
			mojpkAddStrut(b.accent, basePt, midPt, 0.072, 0.072, 12)
			// Collar gland
			mojpkAddStrut(b.iron, mojpkLerp3(basePt, topPt, 0.53), mojpkLerp3(basePt, topPt, 0.59), 0.086, 0.086, 12)
			// Inner chrome piston rod
			mojpkAddStrut(b.chrome, midPt, topPt, 0.038, 0.038, 12)
		}
	}

	// Access ladder climbing the +X side of the samson post
	ladRailSep := 0.38
	ladBotX := k.railX + k.baseBeamW*0.65
	ladTopX := topHalfX + legThick*1.15
	ladBotZ := k.pivotZ - 0.04
	ladTopZ := k.pivotZ - 0.04
	ladBotY := k.skidY
	ladTopY := topY + 0.30

	for _, dz := range []float64{-ladRailSep * 0.5, ladRailSep * 0.5} {
		mojpkAddStrut(b.accent, [3]float64{ladBotX, ladBotY, ladBotZ + dz}, [3]float64{ladTopX, ladTopY, ladTopZ + dz}, 0.020, 0.020, 8)
	}
	ladderLen := math.Hypot(ladTopX-ladBotX, ladTopY-ladBotY)
	nRungs := int(math.Max(5, math.Round(ladderLen/0.30)))
	missingRung := -1
	if opts.Style == mojpkStyleWasteland {
		missingRung = 2 + int(rng.nextU64()%uint64(math.Max(2, float64(nRungs-3))))
	}
	for i := 1; i < nRungs; i++ {
		if i == missingRung {
			continue
		}
		frac := float64(i) / float64(nRungs)
		rx := ladBotX + (ladTopX-ladBotX)*frac
		ry := ladBotY + (ladTopY-ladBotY)*frac
		skew := 0.0
		if opts.Style == mojpkStyleWasteland {
			skew = rng.rangeF(-0.025, 0.025)
		}
		mojpkAddStrut(b.iron, [3]float64{rx, ry, ladBotZ - ladRailSep*0.5}, [3]float64{rx, ry + skew, ladBotZ + ladRailSep*0.5}, 0.014, 0.014, 6)
	}

	// Safety cage hoops on upper half of ladder (classic & modern)
	if opts.Style != mojpkStyleWasteland && ladderLen > 2.2 {
		cageR := 0.34
		for _, frac := range []float64{0.55, 0.75, 0.94} {
			cx := ladBotX + (ladTopX-ladBotX)*frac + cageR*0.72
			cy := ladBotY + (ladTopY-ladBotY)*frac
			mojpkAddTorus(b.accent, mojpkTranslate(cx, cy, ladBotZ), cageR, 0.015, 16, 6)
		}
		// Vertical cage stringer bars
		pCage0 := [3]float64{ladBotX + (ladTopX-ladBotX)*0.55 + cageR*1.72, ladBotY + (ladTopY-ladBotY)*0.55, ladBotZ}
		pCage1 := [3]float64{ladBotX + (ladTopX-ladBotX)*0.94 + cageR*1.72, ladBotY + (ladTopY-ladBotY)*0.94, ladBotZ}
		mojpkAddStrut(b.accent, pCage0, pCage1, 0.014, 0.014, 6)
	}

	// Small top maintenance platform next to saddle bearing
	platX := topHalfX + 0.36
	mojpkAddBox(b.iron, mojpkTranslate(platX, topY+0.03, k.pivotZ), 0.56, 0.05, 0.85)
	// Platform handrail posts
	for _, pz := range []float64{k.pivotZ - 0.38, k.pivotZ + 0.38} {
		mojpkAddStrut(b.accent, [3]float64{platX + 0.25, topY + 0.05, pz}, [3]float64{platX + 0.25, topY + 0.82, pz}, 0.018, 0.018, 6)
	}
	mojpkAddStrut(b.accent, [3]float64{platX + 0.25, topY + 0.82, k.pivotZ - 0.38}, [3]float64{platX + 0.25, topY + 0.82, k.pivotZ + 0.38}, 0.018, 0.018, 6)
}

func mojpkBuildWalkingBeamAndHorsehead(b *mojpkBuilder, k mojpkKinematics, opts mojpkOptions, rng *mojpkRNG) {
	// Beam local frame: origin at saddle pivot (0, pivotY, pivotZ), pitched by -alpha around X
	// Wait: let's check sign of mojpkRotX(rad):
	// up = (0, cos, sin), fwd = (0, -sin, cos).
	// So a point (0, 0, +z) maps to (0, -z*sin(rad), z*cos(rad)).
	// We want +z (front horsehead) to go UP (+Y) when alpha > 0, so pass rad = -k.alpha!
	beamXF := mojpkTranslate(0, k.pivotY, k.pivotZ).mul(mojpkRotX(-k.alpha))

	// Main walking beam wide-flange I-beam
	beamLen := k.beamFront + k.beamTail
	beamMidZ := (k.beamFront - k.beamTail) * 0.5
	bFlangeT := math.Max(0.025, k.beamH*0.13)
	bWebT := math.Max(0.022, k.beamW*0.16)
	mojpkAddIBeamZ(b.frame, beamXF.mul(mojpkTranslate(0, 0, beamMidZ)), beamLen, k.beamW, k.beamH, bFlangeT, bWebT)

	// Web stiffener ribs along walking beam
	nStiff := 7
	for i := 0; i < nStiff; i++ {
		t := float64(i) / float64(nStiff-1)
		sz := -k.beamTail + 0.16 + t*(beamLen-0.32)
		mojpkAddBox(b.iron, beamXF.mul(mojpkTranslate(0, 0, sz)), k.beamW*0.92, k.beamH-2*bFlangeT, 0.026)
	}

	// Center saddle bolster bracket under the walking beam
	mojpkAddBox(b.iron, beamXF.mul(mojpkTranslate(0, -k.beamH*0.42, 0)), k.beamW*1.35, k.beamH*0.38, 0.42)

	// Wasteland patched steel plate welded onto walking beam side
	if opts.Style == mojpkStyleWasteland {
		pz := rng.rangeF(-k.beamTail*0.5, k.beamFront*0.5)
		mojpkAddBox(b.accent, beamXF.mul(mojpkTranslate(k.beamW*0.52, 0, pz)), 0.024, k.beamH*0.76, 0.72)
	}

	// Rear tail bearing & transverse equalizer bar
	eqSpan := k.crankX * 2.0
	mojpkAddBox(b.iron, beamXF.mul(mojpkTranslate(0, -k.beamH*0.45, -k.beamTail)), k.beamW*1.2, 0.20, 0.24)
	mojpkAddCylinder(b.iron, beamXF.mul(mojpkTranslate(0, -k.beamH*0.55, -k.beamTail)).mul(mojpkRotZ(math.Pi*0.5)), 0.068, 0.068, eqSpan+0.14, 12, true, true)
	// Equalizer clevis brackets at left/right ends
	for _, side := range []float64{-1, 1} {
		mojpkAddBox(b.accent, beamXF.mul(mojpkTranslate(side*k.crankX, -k.beamH*0.55, -k.beamTail)), 0.14, 0.18, 0.18)
	}

	// -------------------------------------------------------------------------
	// Curved Horsehead Arc at front (+Z) of walking beam
	// -------------------------------------------------------------------------
	// Arc centered at saddle pivot (local 0, 0, 0) with radius k.arcR.
	arcHalfAng := 0.34 // +/- ~19.5 deg
	if opts.Style == mojpkStyleModern {
		arcHalfAng = 0.28
	}
	headW := k.beamW * 1.48
	arcSegs := 14
	arcThick := math.Max(0.045, k.beamW*0.20)

	// Curved outer face plate + inner flange strips
	for i := 0; i < arcSegs; i++ {
		a0 := -arcHalfAng + float64(i)/float64(arcSegs)*(2*arcHalfAng)
		a1 := -arcHalfAng + float64(i+1)/float64(arcSegs)*(2*arcHalfAng)
		am := (a0 + a1) * 0.5
		segLen := k.arcR*(a1-a0) + 0.008

		// Tangent point in beam local frame: z = arcR*cos(am), y = arcR*sin(am)
		cz := k.arcR * math.Cos(am)
		cy := k.arcR * math.Sin(am)
		// Box aligned tangent to arc
		segXF := beamXF.mul(mojpkTranslate(0, cy, cz)).mul(mojpkRotX(-am))
		mojpkAddBox(b.accent, segXF, headW, segLen, arcThick)

		// Side lip rails for bridle cable groove
		for _, side := range []float64{-1, 1} {
			mojpkAddBox(b.frame, segXF.mul(mojpkTranslate(side*(headW*0.46), 0, arcThick*0.65)), 0.032, segLen, 0.045)
		}
	}

	// Side cheek ribs & structural throat connecting beam nose to horsehead arc
	neckZ := k.beamFront
	cheekDepth := k.arcR - neckZ
	for _, side := range []float64{-1, 1} {
		cx := side * (headW * 0.44)
		// Radial gusset ribs from beam nose to arc
		for _, frac := range []float64{-0.82, -0.35, 0.0, 0.35, 0.82} {
			ang := frac * arcHalfAng
			p0 := beamXF.pt(cx, frac*k.beamH*0.45, neckZ-0.18)
			p1 := beamXF.pt(cx, k.arcR*math.Sin(ang), k.arcR*math.Cos(ang)-arcThick*0.5)
			mojpkAddBoxBeam(b.frame, p0, p1, 0.036, 0.075)
		}
		// Solid cheek web plate near the core
		mojpkAddBox(b.frame, beamXF.mul(mojpkTranslate(cx, 0, neckZ+cheekDepth*0.45)), 0.032, k.arcR*math.Sin(arcHalfAng)*1.55, cheekDepth*0.92)
	}

	// Top horsehead cable hanger anchor block
	topAng := arcHalfAng * 0.92
	anchorLocalY := k.arcR * math.Sin(topAng)
	anchorLocalZ := k.arcR * math.Cos(topAng)
	mojpkAddBox(b.iron, beamXF.mul(mojpkTranslate(0, anchorLocalY, anchorLocalZ-0.06)), headW*0.75, 0.14, 0.16)

	// -------------------------------------------------------------------------
	// Twin Bridle Cables, Carrier Bar & Polished Sucker Rod
	// -------------------------------------------------------------------------
	cableSep := headW * 0.28
	cableR := 0.015
	// World tangent angle on the horsehead arc is where world Z = pivotZ + arcR, i.e., local angle = -alpha
	// Trace cables from top anchor along the arc down to tangent point, then straight down to carrier bar.
	tanAng := -k.alpha
	if tanAng > topAng-0.02 {
		tanAng = topAng - 0.02
	}
	if tanAng < -arcHalfAng {
		tanAng = -arcHalfAng
	}
	wrapSteps := 6
	for _, side := range []float64{-1, 1} {
		cx := side * cableSep
		var prevPt [3]float64
		for i := 0; i <= wrapSteps; i++ {
			t := float64(i) / float64(wrapSteps)
			ang := topAng + t*(tanAng-topAng)
			rCable := k.arcR + arcThick*0.55
			pt := beamXF.pt(cx, rCable*math.Sin(ang), rCable*math.Cos(ang))
			if i > 0 {
				mojpkAddStrut(b.cable, prevPt, pt, cableR, cableR, 6)
			}
			prevPt = pt
		}
		// Vertical drop from arc tangent point to carrier bar
		dropBot := [3]float64{cx, k.rodTop, k.wellZ}
		mojpkAddStrut(b.cable, prevPt, dropBot, cableR, cableR, 8)
	}

	// Horizontal carrier bar & polished rod clamp
	mojpkAddBox(b.iron, mojpkTranslate(0, k.rodTop, k.wellZ), cableSep*2.4, 0.09, 0.12)
	mojpkAddCylinder(b.accent, mojpkTranslate(0, k.rodTop+0.075, k.wellZ), 0.048, 0.048, 0.10, 10, true, true)

	// Vertical polished steel sucker rod descending into wellhead stuffing box
	stuffingTopY := k.padH + 1.15
	if stuffingTopY > k.rodTop-0.12 {
		stuffingTopY = k.rodTop - 0.12
	}
	mojpkAddStrut(b.chrome, [3]float64{0, stuffingTopY - 0.15, k.wellZ}, [3]float64{0, k.rodTop + 0.14, k.wellZ}, 0.024, 0.024, 12)
}

func mojpkBuildCranksAndPitmanArms(b *mojpkBuilder, k mojpkKinematics, opts mojpkOptions) {
	// Crank shaft extending through gearbox to both sides
	shaftLen := k.crankX*2.0 + 0.34
	mojpkAddCylinder(b.chrome, mojpkTranslate(0, k.crankY, k.crankZ).mul(mojpkRotZ(math.Pi*0.5)), 0.072, 0.072, shaftLen, 14, true, true)

	// Crank local frame: rotates around X by -k.theta so +Z moves to (cos(theta), sin(theta)) in (Z, Y)
	// Wait: mojpkRotX(rad) maps (0,0,1) -> (0, -sin(rad), cos(rad)).
	// So mojpkRotX(-k.theta) maps (0, 0, +r) -> (0, +r*sin(theta), +r*cos(theta)) = (pinY - crankY, pinZ - crankZ).
	crankRot := mojpkRotX(-k.theta)

	// Equalizer world attachment point (matching walking beam tail bearing)
	beamXF := mojpkTranslate(0, k.pivotY, k.pivotZ).mul(mojpkRotX(-k.alpha))

	for _, side := range []float64{-1, 1} {
		cx := side * k.crankX
		armXF := mojpkTranslate(cx, k.crankY, k.crankZ).mul(crankRot)

		if opts.Style == mojpkStyleModern {
			// Modern shrouded counterweight disc + compact crank arm
			mojpkAddCylinder(b.iron, armXF.mul(mojpkRotZ(math.Pi*0.5)), k.crankArmLen*0.72, k.crankArmLen*0.72, 0.13, 20, true, true)
			// Eccentric counterweight lobe
			mojpkAddBox(b.accent, armXF.mul(mojpkTranslate(0, 0, k.crankArmLen*0.42)), 0.18, k.crankArmLen*0.55, k.crankArmLen*0.72)
		} else {
			// Classic / wasteland heavy cast-steel paddle crank arm
			armLen := k.crankArmLen * 1.18
			mojpkAddBox(b.frame, armXF.mul(mojpkTranslate(0, 0, armLen*0.32)), 0.12, 0.28, armLen)
			// Central hub boss
			mojpkAddCylinder(b.iron, armXF.mul(mojpkRotZ(math.Pi*0.5)), 0.18, 0.18, 0.16, 14, true, true)

			// Heavy bolted cast-iron counterweight slabs near outer end of crank arm
			cwZ := k.crankArmLen * 0.72
			cwW := 0.26
			cwH := math.Max(0.42, k.crankArmLen*0.58)
			cwL := math.Max(0.48, k.crankArmLen*0.54)
			mojpkAddBox(b.iron, armXF.mul(mojpkTranslate(0, 0, cwZ)), cwW, cwH, cwL)
			// Secondary outer counterweight slab with accent stripe
			mojpkAddBox(b.accent, armXF.mul(mojpkTranslate(side*0.04, 0, cwZ+cwL*0.18)), cwW*0.86, cwH*0.78, cwL*0.48)
			// Clamping bolts
			for _, by := range []float64{-cwH * 0.30, cwH * 0.30} {
				mojpkAddCylinder(b.chrome, armXF.mul(mojpkTranslate(0, by, cwZ)).mul(mojpkRotZ(math.Pi*0.5)), 0.022, 0.022, cwW+0.06, 6, true, true)
			}
		}

		// Crank wrist pin hub
		pinLocalXF := armXF.mul(mojpkTranslate(side*0.08, 0, k.crankR))
		mojpkAddCylinder(b.chrome, pinLocalXF.mul(mojpkRotZ(math.Pi*0.5)), 0.055, 0.055, 0.18, 12, true, true)

		// Articulated pitman arm connecting crank wrist pin to walking beam equalizer bar
		pinWorld := armXF.pt(side*0.11, 0, k.crankR)
		eqWorld := beamXF.pt(cx, -k.beamH*0.55, -k.beamTail)
		mojpkAddStrut(b.frame, pinWorld, eqWorld, 0.042, 0.036, 10)
		// Pitman lower & upper bearing collars
		mojpkAddStrut(b.iron, pinWorld, mojpkLerp3(pinWorld, eqWorld, 0.08), 0.064, 0.058, 10)
		mojpkAddStrut(b.iron, mojpkLerp3(pinWorld, eqWorld, 0.92), eqWorld, 0.058, 0.064, 10)
	}
}

func mojpkBuildGearboxMotorAndBeacon(b *mojpkBuilder, k mojpkKinematics, opts mojpkOptions, rng *mojpkRNG) {
	// Heavy gearbox pedestal on skid
	pedH := math.Max(0.20, k.crankY-k.skidY-0.32)
	gbW := math.Max(0.46, k.crankX*1.45)
	gbL := math.Max(0.75, k.L*0.13)
	gbH := math.Max(0.58, (k.crankY-k.skidY)*0.82)
	mojpkAddBox(b.frame, mojpkTranslate(0, k.skidY+pedH*0.5, k.crankZ), gbW*1.12, pedH, gbL*1.12)

	// Cast-iron speed reducer gearbox casing
	gbCenterY := k.skidY + pedH + gbH*0.5
	mojpkAddBox(b.iron, mojpkTranslate(0, gbCenterY, k.crankZ), gbW, gbH, gbL)
	// Bolted horizontal split-case flange
	mojpkAddBox(b.frame, mojpkTranslate(0, k.crankY, k.crankZ), gbW+0.08, 0.06, gbL+0.08)
	// Top inspection cover & oil breather cap
	mojpkAddBox(b.accent, mojpkTranslate(0, gbCenterY+gbH*0.5+0.03, k.crankZ), gbW*0.64, 0.06, gbL*0.58)
	mojpkAddCylinder(b.chrome, mojpkTranslate(0, gbCenterY+gbH*0.5+0.11, k.crankZ+gbL*0.14), 0.045, 0.045, 0.10, 10, true, true)

	// Cooling fins on gearbox front/rear faces
	for i := -2; i <= 2; i++ {
		fx := float64(i) * (gbW * 0.16)
		mojpkAddBox(b.iron, mojpkTranslate(fx, gbCenterY, k.crankZ+gbL*0.52), 0.025, gbH*0.72, 0.05)
	}

	// Electric motor housing behind gearbox (toward -Z)
	motorZ := k.skidZMin + math.Max(0.58, k.L*0.10)
	motorR := math.Max(0.24, k.W*0.11)
	motorLen := math.Max(0.56, k.L*0.095)
	motorY := k.skidY + motorR + 0.14

	// Motor slide rails & base
	mojpkAddBox(b.iron, mojpkTranslate(0, k.skidY+0.07, motorZ), motorLen*1.25, 0.14, motorR*1.9)

	if opts.Style == mojpkStyleModern {
		// Modern enclosed servo/hydraulic power pack cabinet with louver fins
		packW := k.W * 0.54
		packH := math.Max(0.95, k.H*0.28)
		packL := math.Max(0.95, k.L*0.16)
		mojpkAddBox(b.accent, mojpkTranslate(0, k.skidY+packH*0.5, motorZ), packW, packH, packL)
		mojpkAddBox(b.frame, mojpkTranslate(0, k.skidY+packH+0.03, motorZ), packW+0.06, 0.06, packL+0.06)
		// Cooling radiator grille bars
		for i := 0; i < 5; i++ {
			fy := k.skidY + 0.25 + float64(i)*0.12
			mojpkAddBox(b.iron, mojpkTranslate(0, fy, motorZ-packL*0.51), packW*0.72, 0.035, 0.04)
		}
		// Hydraulic manifold hoses to gearbox/cylinders
		mojpkAddStrut(b.cable, [3]float64{-packW * 0.32, k.skidY + packH*0.7, motorZ + packL*0.5}, [3]float64{-k.railX * 0.78, k.skidY + 0.35, k.pivotZ + k.L*0.10}, 0.024, 0.024, 8)
		mojpkAddStrut(b.cable, [3]float64{packW * 0.32, k.skidY + packH*0.7, motorZ + packL*0.5}, [3]float64{k.railX * 0.78, k.skidY + 0.35, k.pivotZ + k.L*0.10}, 0.024, 0.024, 8)
	} else {
		// Classic / wasteland cylindrical finned electric motor (axis along X)
		mojpkAddCylinder(b.frame, mojpkTranslate(0, motorY, motorZ).mul(mojpkRotZ(math.Pi*0.5)), motorR, motorR, motorLen, 16, true, true)
		// End bells
		mojpkAddCylinder(b.iron, mojpkTranslate(motorLen*0.52, motorY, motorZ).mul(mojpkRotZ(math.Pi*0.5)), motorR*0.86, motorR*0.74, 0.10, 14, true, true)
		mojpkAddCylinder(b.iron, mojpkTranslate(-motorLen*0.52, motorY, motorZ).mul(mojpkRotZ(math.Pi*0.5)), motorR*0.74, motorR*0.86, 0.10, 14, true, true)
		// Motor cooling fins
		for i := 0; i < 8; i++ {
			ang := float64(i) * math.Pi / 4.0
			fy := motorY + (motorR+0.015)*math.Cos(ang)
			fz := motorZ + (motorR+0.015)*math.Sin(ang)
			mojpkAddBox(b.iron, mojpkTranslate(0, fy, fz).mul(mojpkRotX(ang)), motorLen*0.82, 0.035, 0.022)
		}
		// Top electrical junction box
		mojpkAddBox(b.iron, mojpkTranslate(0, motorY+motorR+0.08, motorZ), 0.22, 0.16, 0.20)

		// Wasteland corrugated scrap rain hood over motor
		if opts.Style == mojpkStyleWasteland {
			hoodH := motorY + motorR + 0.34
			mojpkAddBox(b.accent, mojpkTranslate(0, hoodH, motorZ).mul(mojpkRotX(0.12+rng.rangeF(-0.04, 0.04))), motorLen+0.36, 0.035, motorR*2.8)
			for _, sx := range []float64{-motorLen*0.5 - 0.12, motorLen*0.5 + 0.12} {
				mojpkAddStrut(b.iron, [3]float64{sx, k.skidY, motorZ - motorR*1.1}, [3]float64{sx, hoodH, motorZ - motorR*1.1}, 0.022, 0.022, 6)
				mojpkAddStrut(b.iron, [3]float64{sx, k.skidY, motorZ + motorR*1.1}, [3]float64{sx, hoodH - 0.08, motorZ + motorR*1.1}, 0.022, 0.022, 6)
			}
		}
	}

	// Belt drive sheave / flywheel & belt guard on the -X side connecting motor to gearbox
	sheaveX := -(gbW*0.5 + 0.14)
	sheaveR := math.Min(0.46, gbH*0.62)
	motorPulleyR := sheaveR * 0.44
	// Gearbox spoked flywheel sheave
	mojpkAddTorus(b.iron, mojpkTranslate(sheaveX, k.crankY-0.10, k.crankZ-gbL*0.28).mul(mojpkRotZ(math.Pi*0.5)), sheaveR, 0.045, 20, 8)
	mojpkAddCylinder(b.iron, mojpkTranslate(sheaveX, k.crankY-0.10, k.crankZ-gbL*0.28).mul(mojpkRotZ(math.Pi*0.5)), 0.09, 0.09, 0.10, 12, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		p1 := [3]float64{sheaveX, k.crankY - 0.10 + sheaveR*math.Sin(ang), k.crankZ - gbL*0.28 + sheaveR*math.Cos(ang)}
		mojpkAddStrut(b.iron, [3]float64{sheaveX, k.crankY - 0.10, k.crankZ - gbL*0.28}, p1, 0.022, 0.022, 6)
	}
	// Motor pulley & V-belt strands
	pMotor := [3]float64{sheaveX, motorY, motorZ}
	pGear := [3]float64{sheaveX, k.crankY - 0.10, k.crankZ - gbL*0.28}
	mojpkAddCylinder(b.iron, mojpkTranslate(pMotor[0], pMotor[1], pMotor[2]).mul(mojpkRotZ(math.Pi*0.5)), motorPulleyR, motorPulleyR, 0.09, 14, true, true)
	// Upper & lower V-belts
	mojpkAddStrut(b.cable, [3]float64{sheaveX, pMotor[1] + motorPulleyR*0.85, pMotor[2]}, [3]float64{sheaveX, pGear[1] + sheaveR*0.88, pGear[2]}, 0.018, 0.018, 6)
	mojpkAddStrut(b.cable, [3]float64{sheaveX, pMotor[1] - motorPulleyR*0.85, pMotor[2]}, [3]float64{sheaveX, pGear[1] - sheaveR*0.88, pGear[2]}, 0.018, 0.018, 6)
	// Sheet-metal belt guard shroud (outer side)
	mojpkAddBoxBeam(b.accent, [3]float64{sheaveX - 0.07, pMotor[1], pMotor[2]}, [3]float64{sheaveX - 0.07, pGear[1], pGear[2]}, 0.035, sheaveR*1.45)

	// Control cabinet & warning beacon pole on +X side of motor end
	ctrlX := k.railX + k.baseBeamW*0.35
	ctrlZ := motorZ
	ctrlPostH := 1.45
	mojpkAddStrut(b.iron, [3]float64{ctrlX, k.skidY, ctrlZ}, [3]float64{ctrlX, k.skidY + ctrlPostH, ctrlZ}, 0.035, 0.035, 8)
	// Electrical starter / PLC cabinet box
	cabY := k.skidY + 1.05
	mojpkAddBox(b.frame, mojpkTranslate(ctrlX+0.12, cabY, ctrlZ), 0.28, 0.52, 0.42)
	// Disconnect handle on cabinet side
	mojpkAddBox(b.valve, mojpkTranslate(ctrlX+0.27, cabY+0.05, ctrlZ+0.14), 0.04, 0.14, 0.04)
	// Status indicator LEDs on control panel face
	for i := 0; i < 3; i++ {
		mojpkAddSphere(b.beacon, mojpkTranslate(ctrlX+0.265, cabY+0.14-float64(i)*0.07, ctrlZ-0.08), 0.016, 0.016, 0.016, 6, 8)
	}
	// Conduit pipe from control cabinet to motor
	mojpkAddStrut(b.cable, [3]float64{ctrlX, cabY - 0.24, ctrlZ}, [3]float64{0, motorY + motorR*0.6, motorZ}, 0.020, 0.020, 8)

	// Elevated warning beacon mast & glowing dome (-lit)
	beaconY := k.skidY + ctrlPostH + 0.65
	if opts.Style == mojpkStyleModern {
		beaconY = k.skidY + ctrlPostH + 1.15
	}
	mojpkAddStrut(b.iron, [3]float64{ctrlX, k.skidY + ctrlPostH, ctrlZ}, [3]float64{ctrlX, beaconY - 0.08, ctrlZ}, 0.024, 0.020, 8)
	// Beacon base collar
	mojpkAddCylinder(b.iron, mojpkTranslate(ctrlX, beaconY-0.05, ctrlZ), 0.085, 0.078, 0.08, 12, true, true)
	// Glowing warning beacon dome
	mojpkAddCylinder(b.beacon, mojpkTranslate(ctrlX, beaconY+0.04, ctrlZ), 0.068, 0.062, 0.11, 14, true, true)
	mojpkAddSphere(b.beacon, mojpkTranslate(ctrlX, beaconY+0.095, ctrlZ), 0.062, 0.052, 0.062, 8, 14)
	// Protective wire cage around beacon
	mojpkAddTorus(b.iron, mojpkTranslate(ctrlX, beaconY+0.08, ctrlZ), 0.082, 0.008, 12, 6)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		cx := ctrlX + 0.082*math.Cos(ang)
		cz := ctrlZ + 0.082*math.Sin(ang)
		mojpkAddStrut(b.iron, [3]float64{cx, beaconY - 0.02, cz}, [3]float64{cx, beaconY + 0.14, cz}, 0.008, 0.008, 6)
	}

	// Modern style: SCADA telemetry solar panel & antenna on the mast
	if opts.Style == mojpkStyleModern {
		solY := beaconY - 0.42
		mojpkAddBox(b.iron, mojpkTranslate(ctrlX-0.02, solY, ctrlZ-0.22).mul(mojpkRotX(0.45)), 0.48, 0.03, 0.34)
		mojpkAddBox(b.frame, mojpkTranslate(ctrlX-0.02, solY+0.018, ctrlZ-0.22).mul(mojpkRotX(0.45)), 0.44, 0.012, 0.30)
		// Whip antenna
		mojpkAddStrut(b.chrome, [3]float64{ctrlX, beaconY + 0.12, ctrlZ - 0.08}, [3]float64{ctrlX, beaconY + 0.85, ctrlZ - 0.08}, 0.008, 0.004, 6)
	}
}

func mojpkBuildWellheadChristmasTree(b *mojpkBuilder, k mojpkKinematics, opts mojpkOptions, rng *mojpkRNG) {
	wz := k.wellZ
	baseY := k.padH

	// Helper to add a bolted circular pipe flange at (x, y, z)
	addFlange := func(xf mojpkTransform, r, h float64, nBolts int) {
		mojpkAddCylinder(b.iron, xf, r, r, h, 16, true, true)
		boltR := r * 0.80
		for i := 0; i < nBolts; i++ {
			ang := float64(i) / float64(nBolts) * 2.0 * math.Pi
			bxf := xf.mul(mojpkTranslate(boltR*math.Cos(ang), 0, boltR*math.Sin(ang)))
			mojpkAddCylinder(b.chrome, bxf, 0.012, 0.012, h+0.03, 6, true, true)
		}
	}

	// Helper to add a valve handwheel along a horizontal stem
	addHandwheel := func(origin, dir [3]float64, stemLen, wheelR float64) {
		end := [3]float64{origin[0] + dir[0]*stemLen, origin[1] + dir[1]*stemLen, origin[2] + dir[2]*stemLen}
		mojpkAddStrut(b.chrome, origin, end, 0.018, 0.018, 8)
		xf, _ := mojpkFrameAlongY(origin, end)
		wheelXF := mojpkTransform{pos: end, right: xf.right, up: xf.up, fwd: xf.fwd}
		mojpkAddTorus(b.valve, wheelXF, wheelR, 0.016, 16, 6)
		// 4 spokes
		for i := 0; i < 4; i++ {
			ang := float64(i) * math.Pi * 0.5
			p := wheelXF.pt(wheelR*math.Cos(ang), 0, wheelR*math.Sin(ang))
			mojpkAddStrut(b.valve, end, p, 0.011, 0.011, 6)
		}
	}

	// 1. Casing head base flange & spool
	addFlange(mojpkTranslate(0, baseY+0.04, wz), 0.28, 0.08, 8)
	mojpkAddCylinder(b.valve, mojpkTranslate(0, baseY+0.20, wz), 0.16, 0.14, 0.28, 14, true, true)
	addFlange(mojpkTranslate(0, baseY+0.36, wz), 0.24, 0.07, 8)

	// 2. Tubing head & master gate valve body
	mojpkAddCylinder(b.valve, mojpkTranslate(0, baseY+0.54, wz), 0.12, 0.12, 0.30, 14, true, true)
	mojpkAddBox(b.valve, mojpkTranslate(0, baseY+0.54, wz), 0.24, 0.20, 0.24)
	addHandwheel([3]float64{0, baseY + 0.54, wz}, [3]float64{0, 0, 1}, 0.34, 0.13)
	addFlange(mojpkTranslate(0, baseY+0.72, wz), 0.20, 0.06, 6)

	// 3. Flow tee cross-block & left/right wing valves
	teeY := baseY + 0.90
	mojpkAddCylinder(b.valve, mojpkTranslate(0, teeY, wz), 0.10, 0.10, 0.32, 14, true, true)
	mojpkAddCylinder(b.valve, mojpkTranslate(0, teeY, wz).mul(mojpkRotZ(math.Pi*0.5)), 0.085, 0.085, 0.56, 12, true, true)

	// Left (-X) wing valve & actuator / handwheel
	addFlange(mojpkTranslate(-0.26, teeY, wz).mul(mojpkRotZ(math.Pi*0.5)), 0.14, 0.05, 6)
	if opts.Style == mojpkStyleModern {
		// Modern pneumatic actuator dome
		mojpkAddCylinder(b.accent, mojpkTranslate(-0.42, teeY, wz).mul(mojpkRotZ(math.Pi*0.5)), 0.11, 0.11, 0.22, 12, true, true)
	} else {
		addHandwheel([3]float64{-0.26, teeY, wz}, [3]float64{-1, 0, 0}, 0.26, 0.11)
	}

	// Right (+X) production flowline wing valve & discharge pipe
	addFlange(mojpkTranslate(0.26, teeY, wz).mul(mojpkRotZ(math.Pi*0.5)), 0.14, 0.05, 6)
	addHandwheel([3]float64{0.34, teeY, wz}, [3]float64{0, 0, 1}, 0.24, 0.10)
	// Horizontal flowline run + 90-deg drop elbow to ground manifold
	flowEndX := k.W * 0.44
	mojpkAddStrut(b.iron, [3]float64{0.28, teeY, wz}, [3]float64{flowEndX, teeY, wz}, 0.055, 0.055, 10)
	mojpkAddSphere(b.iron, mojpkTranslate(flowEndX, teeY, wz), 0.068, 0.068, 0.068, 8, 10)
	mojpkAddStrut(b.iron, [3]float64{flowEndX, teeY, wz}, [3]float64{flowEndX, baseY + 0.12, wz}, 0.055, 0.055, 10)
	mojpkAddSphere(b.iron, mojpkTranslate(flowEndX, baseY+0.12, wz), 0.068, 0.068, 0.068, 8, 10)
	mojpkAddStrut(b.iron, [3]float64{flowEndX, baseY + 0.12, wz}, [3]float64{flowEndX, baseY + 0.12, wz - 0.55}, 0.055, 0.055, 10)
	addFlange(mojpkTranslate(flowEndX, baseY+0.12, wz-0.55).mul(mojpkRotX(math.Pi*0.5)), 0.11, 0.04, 6)

	// 4. Stuffing box / packing gland at top of Christmas tree (polished rod enters here)
	addFlange(mojpkTranslate(0, baseY+1.06, wz), 0.16, 0.05, 6)
	mojpkAddCylinder(b.iron, mojpkTranslate(0, baseY+1.18, wz), 0.075, 0.065, 0.20, 12, true, true)
	mojpkAddCylinder(b.chrome, mojpkTranslate(0, baseY+1.30, wz), 0.052, 0.045, 0.08, 12, true, true)

	// 5. Pressure gauge dial mounted off the side of the tee
	gAng := rng.rangeF(-0.35, 0.35)
	gBase := [3]float64{-0.12, teeY + 0.10, wz + 0.06}
	gTop := [3]float64{-0.18, teeY + 0.26, wz + 0.12}
	mojpkAddStrut(b.chrome, gBase, gTop, 0.012, 0.012, 6)
	mojpkAddCylinder(b.chrome, mojpkTranslate(gTop[0], gTop[1]+0.05, gTop[2]).mul(mojpkRotY(gAng)).mul(mojpkRotX(math.Pi*0.5)), 0.062, 0.062, 0.038, 12, true, true)
}

func mojpkLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mojpkBuildScene(opts mojpkOptions) (*scenemodel.Built, mojpkReport, error) {
	rng := mojpkNewRNG(opts.Seed)
	k := mojpkComputeKinematics(opts)
	b := mojpkNewBuilder()

	mojpkBuildSkidBase(b, k, opts, rng)
	mojpkBuildSamsonPost(b, k, opts, rng)
	mojpkBuildWalkingBeamAndHorsehead(b, k, opts, rng)
	mojpkBuildCranksAndPitmanArms(b, k, opts)
	mojpkBuildGearboxMotorAndBeacon(b, k, opts, rng)
	mojpkBuildWellheadChristmasTree(b, k, opts, rng)

	// Ground entire assembly cleanly onto y = 0
	minY := math.Inf(1)
	for _, sub := range b.allSubmeshes() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shiftY := float32(minY)
		for _, sub := range b.allSubmeshes() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mojpkBuildPalette(opts.Material, opts.Style, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mojpkSpecMat struct {
		mesh *mojpkSubmesh
		mat  scenemodel.Material
	}
	specs := []mojpkSpecMat{
		{b.frame, makeMat("pumpjack_frame_steel", pal.frameCol, pal.frameR, pal.frameM, math3d.Vec3{})},
		{b.iron, makeMat("pumpjack_dark_iron", pal.ironCol, pal.ironR, pal.ironM, math3d.Vec3{})},
		{b.accent, makeMat("pumpjack_accent_paint", pal.accentCol, pal.accentR, pal.accentM, math3d.Vec3{})},
		{b.chrome, makeMat("pumpjack_polished_chrome", pal.chromeCol, pal.chromeR, pal.chromeM, math3d.Vec3{})},
		{b.valve, makeMat("pumpjack_wellhead_valve", pal.valveCol, pal.valveR, pal.valveM, math3d.Vec3{})},
		{b.cable, makeMat("pumpjack_cable_rubber", pal.cableCol, pal.cableR, pal.cableM, math3d.Vec3{})},
		{b.concrete, makeMat("pumpjack_concrete_base", pal.concreteCol, pal.concreteR, pal.concreteM, math3d.Vec3{})},
		{b.beacon, makeMat("pumpjack_warning_beacon", pal.beaconCol, 0.18, 0.08, pal.beaconEm)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		matNames = append(matNames, s.mat.Name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("oil_pumpjack")
	if err := root.AddChild(node); err != nil {
		return nil, mojpkReport{}, fmt.Errorf("gen mesh oilpumpjack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"oil_pumpjack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "oil_pumpjack",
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

	rep := mojpkReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Length:      opts.Length,
		Width:       opts.Width,
		Height:      opts.Height,
		Phase:       opts.Phase,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mojpkCleanVec3(bMin),
		BoundsMax:   mojpkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mojpkWriteGLB(outPath string, opts mojpkOptions) (mojpkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mojpkReport{}, errors.New("gen mesh oilpumpjack: output path is required")
	}
	built, rep, err := mojpkBuildScene(opts)
	if err != nil {
		return mojpkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mojpkReport{}, fmt.Errorf("gen mesh oilpumpjack: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mojpkReport{}, fmt.Errorf("gen mesh oilpumpjack: mkdir: %w", err)
	}
	if err := mojpkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mojpkReport{}, fmt.Errorf("gen mesh oilpumpjack: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mojpkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshoilpumpjack-*.tmp")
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

func mojpkCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
