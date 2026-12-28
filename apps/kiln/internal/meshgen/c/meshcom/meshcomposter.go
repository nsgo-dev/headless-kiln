package meshcom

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcmpComposterDefaultStyle = "cedar"
	mcmpComposterDefaultOpen  = 0.45
	mcmpComposterDefaultProps = true
	mcmpComposterDefaultSeed  = int64(1)
	mcmpComposterMinDim       = 0.25
	mcmpComposterMaxDim       = 10.0
)

var MeshcomposterCommand = &clikit.Command{
	Name:    "meshcomposter",
	Summary: "Generate procedural farmyard compost bin, rotating drum tumbler, and three-bay composting station GLBs (cedar, tumbler, bay)",
	Define:  mcmpComposterDefine,
}

type mcmpComposterOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Props  bool
	Seed   int64
}

type mcmpComposterReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcmpComposterResult struct {
	clikit.Result
	mcmpComposterReport
}

func mcmpComposterDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", mcmpComposterDefaultStyle, "composter `style`: cedar, tumbler, or bay")
	fs.Float64Var(&width, "width", 0, "overall composter width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall composter depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall composter height in `metres` (0 uses style default)")
	fs.Float64Var(&openAmt, "open", mcmpComposterDefaultOpen, "lid or hatch opening `amount` (0.0 closed to 1.0 fully open)")
	fs.BoolVar(&props, "props", mcmpComposterDefaultProps, "include farmyard props (pitchfork, drip tray, sifter screen, and bucket)")
	fs.Int64Var(&seed, "seed", mcmpComposterDefaultSeed, "deterministic PRNG `seed` for compost mound, straw, and leaf variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh composter takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh composter needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if _, ok := mcmpComposterDefaultsFor(style); !ok {
			return clikit.Usagef("-style must be cedar, tumbler, or bay, got %q", style)
		}

		if err := mcmpComposterValidateDim("-width", width); err != nil {
			return err
		}
		if err := mcmpComposterValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mcmpComposterValidateDim("-height", height); err != nil {
			return err
		}
		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < 0 || openAmt > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", openAmt)
		}

		opts := mcmpComposterOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Props:  props,
			Seed:   seed,
		}

		built, rep, err := mcmpComposterBuildScene(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh composter: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh composter: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh composter: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mcmpComposterResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshcomposter"},
			mcmpComposterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, open=%.2f, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcmpComposterValidateDim(flagName string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("%s must be finite, got %v", flagName, v)
	}
	if v == 0 {
		return nil
	}
	if v < mcmpComposterMinDim || v > mcmpComposterMaxDim {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", flagName, mcmpComposterMinDim, mcmpComposterMaxDim, v)
	}
	return nil
}

type mcmpComposterDimSpec struct {
	width  float64
	depth  float64
	height float64
}

func mcmpComposterDefaultsFor(style string) (mcmpComposterDimSpec, bool) {
	switch style {
	case "cedar":
		return mcmpComposterDimSpec{width: 1.10, depth: 1.05, height: 1.00}, true
	case "tumbler":
		return mcmpComposterDimSpec{width: 1.02, depth: 0.78, height: 1.12}, true
	case "bay":
		return mcmpComposterDimSpec{width: 2.76, depth: 1.05, height: 1.02}, true
	default:
		return mcmpComposterDimSpec{}, false
	}
}

// -----------------------------------------------------------------------------
// Math & Deterministic PRNG
// -----------------------------------------------------------------------------

type mcmpComposterVec3 struct {
	x, y, z float64
}

func mcmpComposterV3(x, y, z float64) mcmpComposterVec3 {
	return mcmpComposterVec3{x: x, y: y, z: z}
}

func (v mcmpComposterVec3) add(o mcmpComposterVec3) mcmpComposterVec3 {
	return mcmpComposterVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mcmpComposterVec3) sub(o mcmpComposterVec3) mcmpComposterVec3 {
	return mcmpComposterVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mcmpComposterVec3) scale(s float64) mcmpComposterVec3 {
	return mcmpComposterVec3{v.x * s, v.y * s, v.z * s}
}

func (v mcmpComposterVec3) dot(o mcmpComposterVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mcmpComposterVec3) cross(o mcmpComposterVec3) mcmpComposterVec3 {
	return mcmpComposterVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}

func (v mcmpComposterVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mcmpComposterVec3) norm() mcmpComposterVec3 {
	l := v.len()
	if l < 1e-12 {
		return mcmpComposterVec3{0, 1, 0}
	}
	return mcmpComposterVec3{v.x / l, v.y / l, v.z / l}
}

func mcmpComposterRotX(v mcmpComposterVec3, rad float64) mcmpComposterVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcmpComposterVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mcmpComposterRotY(v mcmpComposterVec3, rad float64) mcmpComposterVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcmpComposterVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mcmpComposterRotZ(v mcmpComposterVec3, rad float64) mcmpComposterVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcmpComposterVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func mcmpComposterOrthoBasis(dir mcmpComposterVec3) (mcmpComposterVec3, mcmpComposterVec3) {
	d := dir.norm()
	up := mcmpComposterV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.94 {
		up = mcmpComposterV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

// mcmpComposterRNG is a deterministic splitmix64 PRNG so output is identical across platforms.
type mcmpComposterRNG struct {
	state uint64
}

func mcmpComposterNewRNG(seed int64) *mcmpComposterRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcmpComposterRNG{state: s}
}

func (r *mcmpComposterRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcmpComposterRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcmpComposterRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Submesh Builder Primitives
// -----------------------------------------------------------------------------

type mcmpComposterSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcmpComposterSubmesh) addVertex(p, n mcmpComposterVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcmpComposterSubmesh) addQuad(p0, p1, p2, p3 mcmpComposterVec3, u0, v0, u1, v1 float64) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2).norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mcmpComposterSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mcmpComposterV3(x0, y0, z1), mcmpComposterV3(x1, y0, z1), mcmpComposterV3(x1, y1, z1), mcmpComposterV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	m.addQuad(mcmpComposterV3(x1, y0, z0), mcmpComposterV3(x0, y0, z0), mcmpComposterV3(x0, y1, z0), mcmpComposterV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	m.addQuad(mcmpComposterV3(x1, y0, z1), mcmpComposterV3(x1, y0, z0), mcmpComposterV3(x1, y1, z0), mcmpComposterV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	m.addQuad(mcmpComposterV3(x0, y0, z0), mcmpComposterV3(x0, y0, z1), mcmpComposterV3(x0, y1, z1), mcmpComposterV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	m.addQuad(mcmpComposterV3(x0, y1, z1), mcmpComposterV3(x1, y1, z1), mcmpComposterV3(x1, y1, z0), mcmpComposterV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mcmpComposterV3(x0, y0, z0), mcmpComposterV3(x1, y0, z0), mcmpComposterV3(x1, y0, z1), mcmpComposterV3(x0, y0, z1), 0, 0, sx, sz)
}

// addOrientedBox adds a box centered at center with orthonormal right-handed axes rx, ry, rz and sizes sx, sy, sz.
func (m *mcmpComposterSubmesh) addOrientedBox(center, rx, ry, rz mcmpComposterVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx := rx.norm().scale(sx * 0.5)
	hy := ry.norm().scale(sy * 0.5)
	hz := rz.norm().scale(sz * 0.5)

	p := func(ax, ay, az float64) mcmpComposterVec3 {
		return center.add(hx.scale(ax)).add(hy.scale(ay)).add(hz.scale(az))
	}

	// +Z
	m.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), 0, 0, sx, sy)
	// -Z
	m.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), 0, 0, sx, sy)
	// +X
	m.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), 0, 0, sz, sy)
	// -X
	m.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), 0, 0, sz, sy)
	// +Y
	m.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), 0, 0, sx, sz)
	// -Y
	m.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), 0, 0, sx, sz)
}

func (m *mcmpComposterSubmesh) addBeam(p0, p1 mcmpComposterVec3, w, d float64) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || w <= 0 || d <= 0 {
		return
	}
	u, v := mcmpComposterOrthoBasis(diff)
	hu := u.scale(w * 0.5)
	hv := v.scale(d * 0.5)

	c0 := p0.sub(hu).sub(hv)
	c1 := p0.add(hu).sub(hv)
	c2 := p0.add(hu).add(hv)
	c3 := p0.sub(hu).add(hv)

	c4 := p1.sub(hu).sub(hv)
	c5 := p1.add(hu).sub(hv)
	c6 := p1.add(hu).add(hv)
	c7 := p1.sub(hu).add(hv)

	m.addQuad(c0, c1, c5, c4, 0, 0, w, length)
	m.addQuad(c1, c2, c6, c5, 0, 0, d, length)
	m.addQuad(c2, c3, c7, c6, 0, 0, w, length)
	m.addQuad(c3, c0, c4, c7, 0, 0, d, length)
	m.addQuad(c3, c2, c1, c0, 0, 0, w, d)
	m.addQuad(c4, c5, c6, c7, 0, 0, w, d)
}

func (m *mcmpComposterSubmesh) addCylinder(p0, p1 mcmpComposterVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	if segs < 5 {
		segs = 5
	}
	axis := diff.norm()
	u, v := mcmpComposterOrthoBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.scale(ca).add(v.scale(sa))
		n := radDir.add(axis.scale(slope)).norm()
		uf := float64(i) / float64(segs)

		bPos := p0.add(radDir.scale(r0))
		tPos := p1.add(radDir.scale(r1))
		m.addVertex(bPos, n, uf, 0)
		m.addVertex(tPos, n, uf, length)
	}

	for i := 0; i < segs; i++ {
		b0 := baseIdx + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.indices = append(m.indices, b0, b1, t1, b0, t1, t0)
	}

	if capBottom && r0 > 1e-6 {
		bn := axis.scale(-1)
		cIdx := m.addVertex(p0, bn, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			m.addVertex(p0.add(radDir.scale(r0)), bn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capTop && r1 > 1e-6 {
		tn := axis
		cIdx := m.addVertex(p1, tn, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			m.addVertex(p1.add(radDir.scale(r1)), tn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (m *mcmpComposterSubmesh) addTorus(center, axis mcmpComposterVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	ax := axis.norm()
	u, v := mcmpComposterOrthoBasis(ax)

	baseIdx := uint32(len(m.positions))
	stride := minorSegs + 1
	for i := 0; i <= majorSegs; i++ {
		phi := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := u.scale(cp).add(v.scale(sp))
		ringCenter := center.add(radDir.scale(majorR))
		for j := 0; j <= minorSegs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			ct, st := math.Cos(theta), math.Sin(theta)
			normal := radDir.scale(ct).add(ax.scale(st)).norm()
			pos := ringCenter.add(normal.scale(minorR))
			m.addVertex(pos, normal, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
		}
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

// addMound builds a displaced organic compost mound grid inside [x0,x1] x [z0,z1]
// resting on yBase and rising to yPeak near center, with side skirts down to yBase.
func (m *mcmpComposterSubmesh) addMound(x0, x1, z0, z1, yBase, yPeak, bumpAmp float64, nx, nz int, rng *mcmpComposterRNG) {
	if nx < 3 {
		nx = 3
	}
	if nz < 3 {
		nz = 3
	}
	phaseX := rng.rangeF(0, 6.28)
	phaseZ := rng.rangeF(0, 6.28)
	phase2 := rng.rangeF(0, 6.28)

	grid := make([][]mcmpComposterVec3, nz+1)
	for iz := 0; iz <= nz; iz++ {
		grid[iz] = make([]mcmpComposterVec3, nx+1)
		vz := float64(iz) / float64(nz)
		z := z0 + (z1-z0)*vz
		ez := math.Sin(vz * math.Pi)
		for ix := 0; ix <= nx; ix++ {
			ux := float64(ix) / float64(nx)
			x := x0 + (x1-x0)*ux
			ex := math.Sin(ux * math.Pi)
			dome := math.Pow(ex*ez, 0.72)
			ripple := 0.55*math.Sin(ux*9.0+phaseX)*math.Cos(vz*8.0+phaseZ) +
				0.30*math.Sin((ux+vz)*15.0+phase2) +
				0.15*rng.rangeF(-1, 1)
			edgeMask := ex * ez
			y := yBase + (yPeak-yBase)*dome + bumpAmp*ripple*edgeMask
			if y < yBase+0.005 {
				y = yBase + 0.005
			}
			grid[iz][ix] = mcmpComposterV3(x, y, z)
		}
	}

	// Emit top surface with smooth finite-difference normals.
	baseIdx := uint32(len(m.positions))
	stride := nx + 1
	for iz := 0; iz <= nz; iz++ {
		for ix := 0; ix <= nx; ix++ {
			ix0 := ix - 1
			if ix0 < 0 {
				ix0 = 0
			}
			ix1 := ix + 1
			if ix1 > nx {
				ix1 = nx
			}
			iz0 := iz - 1
			if iz0 < 0 {
				iz0 = 0
			}
			iz1 := iz + 1
			if iz1 > nz {
				iz1 = nz
			}
			dx := grid[iz][ix1].sub(grid[iz][ix0])
			dz := grid[iz1][ix].sub(grid[iz0][ix])
			// In right-handed coordinates (+X right, +Y up, +Z front), dz x dx points +Y.
			n := dz.cross(dx).norm()
			if n.y < 0 {
				n = n.scale(-1)
			}
			u := float64(ix) / float64(nx) * (x1 - x0)
			v := float64(iz) / float64(nz) * (z1 - z0)
			m.addVertex(grid[iz][ix], n, u, v)
		}
	}

	for iz := 0; iz < nz; iz++ {
		for ix := 0; ix < nx; ix++ {
			a := baseIdx + uint32(iz*stride+ix)
			b := baseIdx + uint32((iz+1)*stride+ix)
			c := baseIdx + uint32((iz+1)*stride+ix+1)
			d := baseIdx + uint32(iz*stride+ix+1)
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}

	// Solid base block underneath the mound edges so compost is never hollow through slats.
	m.addBox((x0+x1)*0.5, yBase*0.5, (z0+z1)*0.5, (x1-x0)*0.99, yBase, (z1-z0)*0.99)
}

// -----------------------------------------------------------------------------
// Geometry Bucket & Materials
// -----------------------------------------------------------------------------

type mcmpComposterGeom struct {
	cedar     mcmpComposterSubmesh
	cedarDark mcmpComposterSubmesh
	soil      mcmpComposterSubmesh
	mulch     mcmpComposterSubmesh
	straw     mcmpComposterSubmesh
	leaf      mcmpComposterSubmesh
	polymer   mcmpComposterSubmesh
	steel     mcmpComposterSubmesh
	iron      mcmpComposterSubmesh
	accent    mcmpComposterSubmesh
}

func (g *mcmpComposterGeom) allSubmeshes() []*mcmpComposterSubmesh {
	return []*mcmpComposterSubmesh{
		&g.cedar,
		&g.cedarDark,
		&g.soil,
		&g.mulch,
		&g.straw,
		&g.leaf,
		&g.polymer,
		&g.steel,
		&g.iron,
		&g.accent,
	}
}

func (g *mcmpComposterGeom) groundAtZero() {
	minY := math.Inf(1)
	for _, sm := range g.allSubmeshes() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-6 {
		return
	}
	shift := float32(-minY)
	for _, sm := range g.allSubmeshes() {
		for i := range sm.positions {
			sm.positions[i].Y += shift
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Organic Scatter & Prop Builders
// -----------------------------------------------------------------------------

func mcmpComposterScatterOrganics(g *mcmpComposterGeom, x0, x1, z0, z1, yBase, yPeak float64, strawCount, leafCount, clumpCount int, rng *mcmpComposterRNG) {
	moundY := func(x, z float64) float64 {
		ux := (x - x0) / math.Max(x1-x0, 1e-4)
		vz := (z - z0) / math.Max(z1-z0, 1e-4)
		ex := math.Sin(math.Max(0, math.Min(1, ux)) * math.Pi)
		ez := math.Sin(math.Max(0, math.Min(1, vz)) * math.Pi)
		return yBase + (yPeak-yBase)*math.Pow(ex*ez, 0.72)
	}

	marginX := (x1 - x0) * 0.12
	marginZ := (z1 - z0) * 0.12

	// Scattered golden straw stalks.
	for i := 0; i < strawCount; i++ {
		x := rng.rangeF(x0+marginX, x1-marginX)
		z := rng.rangeF(z0+marginZ, z1-marginZ)
		y := moundY(x, z) + rng.rangeF(0.004, 0.022)
		yaw := rng.rangeF(0, 2*math.Pi)
		pitch := rng.rangeF(-0.28, 0.28)
		length := rng.rangeF(0.09, 0.22)
		thick := rng.rangeF(0.008, 0.014)

		dir := mcmpComposterRotY(mcmpComposterRotX(mcmpComposterV3(0, 0, 1), pitch), yaw)
		p0 := mcmpComposterV3(x, y, z).sub(dir.scale(length * 0.5))
		p1 := mcmpComposterV3(x, y, z).add(dir.scale(length * 0.5))
		g.straw.addBeam(p0, p1, thick, thick*0.75)
	}

	// Scattered organic garden leaves / clippings.
	for i := 0; i < leafCount; i++ {
		x := rng.rangeF(x0+marginX, x1-marginX)
		z := rng.rangeF(z0+marginZ, z1-marginZ)
		y := moundY(x, z) + rng.rangeF(0.005, 0.025)
		yaw := rng.rangeF(0, 2*math.Pi)
		pitch := rng.rangeF(-0.35, 0.35)
		roll := rng.rangeF(-0.35, 0.35)

		rx := mcmpComposterRotY(mcmpComposterRotZ(mcmpComposterV3(1, 0, 0), roll), yaw)
		rz := mcmpComposterRotY(mcmpComposterRotX(mcmpComposterV3(0, 0, 1), pitch), yaw)
		ry := rz.cross(rx).norm()
		rx = ry.cross(rz).norm()

		lw := rng.rangeF(0.032, 0.068)
		ll := rng.rangeF(0.055, 0.115)
		g.leaf.addOrientedBox(mcmpComposterV3(x, y, z), rx, ry, rz, lw, 0.007, ll)
	}

	// Organic mulch clumps / twigs.
	for i := 0; i < clumpCount; i++ {
		x := rng.rangeF(x0+marginX, x1-marginX)
		z := rng.rangeF(z0+marginZ, z1-marginZ)
		y := moundY(x, z) + rng.rangeF(0.003, 0.018)
		yaw := rng.rangeF(0, 2*math.Pi)
		rx := mcmpComposterRotY(mcmpComposterV3(1, 0, 0), yaw)
		rz := mcmpComposterRotY(mcmpComposterV3(0, 0, 1), yaw)
		ry := mcmpComposterV3(0, 1, 0)
		sx := rng.rangeF(0.04, 0.09)
		sy := rng.rangeF(0.022, 0.048)
		sz := rng.rangeF(0.04, 0.085)
		g.mulch.addOrientedBox(mcmpComposterV3(x, y, z), rx, ry, rz, sx, sy, sz)
	}
}

// mcmpComposterAddHingedLid builds a slatted cedar lid with cross-battens, iron strap hinges,
// front pull handle, and optional side prop stick when openAmt > 0.08.
func mcmpComposterAddHingedLid(
	g *mcmpComposterGeom,
	xCenter, zHinge, yHinge, lidW, lidD, openAmt float64,
	maxAngleDeg float64,
	addPropStick bool,
	rng *mcmpComposterRNG,
) {
	angleRad := openAmt * maxAngleDeg * (math.Pi / 180.0)
	// Local lid coordinates:
	// lx in [-lidW/2, +lidW/2], ly >= 0 (lid thickness upward), lz in [0, lidD] (hinge at 0, front at lidD).
	// Rotating around X by -angleRad lifts the +Z front edge upward (+Y).
	rx := mcmpComposterV3(1, 0, 0)
	ry := mcmpComposterRotX(mcmpComposterV3(0, 1, 0), -angleRad)
	rz := mcmpComposterRotX(mcmpComposterV3(0, 0, 1), -angleRad)
	hingeOrigin := mcmpComposterV3(xCenter, yHinge, zHinge)

	toWorld := func(lx, ly, lz float64) mcmpComposterVec3 {
		return hingeOrigin.add(rx.scale(lx)).add(ry.scale(ly)).add(rz.scale(lz))
	}

	plankThick := 0.022
	battenThick := 0.026
	numPlanks := 6
	gap := 0.008
	plankD := (lidD - float64(numPlanks-1)*gap) / float64(numPlanks)

	// Top cedar lid planks running left-to-right.
	for i := 0; i < numPlanks; i++ {
		lz := plankD*0.5 + float64(i)*(plankD+gap)
		jitter := rng.rangeF(-0.0015, 0.0015)
		c := toWorld(0, battenThick+plankThick*0.5+jitter, lz)
		g.cedar.addOrientedBox(c, rx, ry, rz, lidW, plankThick, plankD)
	}

	// Front & rear trim fascias on lid.
	g.cedarDark.addOrientedBox(toWorld(0, battenThick*0.5, lidD-0.015), rx, ry, rz, lidW, battenThick+0.006, 0.026)
	g.cedarDark.addOrientedBox(toWorld(0, battenThick*0.5, 0.015), rx, ry, rz, lidW, battenThick+0.006, 0.026)

	// Two underside cross-battens holding the planks together.
	for _, side := range []float64{-1, 1} {
		bx := side * (lidW * 0.34)
		g.cedarDark.addOrientedBox(toWorld(bx, battenThick*0.5, lidD*0.5), rx, ry, rz, 0.045, battenThick, lidD*0.86)
	}

	// Forged iron strap hinges at rear edge.
	for _, side := range []float64{-1, 1} {
		hx := side * (lidW * 0.32)
		// Hinge barrel cylinder along X.
		g.iron.addCylinder(
			mcmpComposterV3(xCenter+hx-0.024, yHinge, zHinge),
			mcmpComposterV3(xCenter+hx+0.024, yHinge, zHinge),
			0.011, 0.011, 10, true, true,
		)
		// Upper strap on lid.
		g.iron.addOrientedBox(toWorld(hx, battenThick+plankThick+0.004, 0.11), rx, ry, rz, 0.032, 0.007, 0.18)
		// Lower strap mounted to back wall.
		g.iron.addBox(xCenter+hx, yHinge-0.075, zHinge-0.006, 0.032, 0.13, 0.008)
	}

	// Front iron pull handle.
	hLeft := toWorld(-0.075, battenThick+plankThick+0.016, lidD-0.045)
	hRight := toWorld(0.075, battenThick+plankThick+0.016, lidD-0.045)
	g.iron.addCylinder(hLeft, hRight, 0.009, 0.009, 10, true, true)
	for _, side := range []float64{-1, 1} {
		pTop := toWorld(side*0.075, battenThick+plankThick+0.016, lidD-0.045)
		pBot := toWorld(side*0.075, battenThick+plankThick-0.002, lidD-0.045)
		g.iron.addCylinder(pBot, pTop, 0.007, 0.007, 8, true, true)
	}

	// Automatic wooden prop stick bracing the open lid.
	if addPropStick && openAmt > 0.08 {
		propBase := mcmpComposterV3(xCenter+lidW*0.44, yHinge-0.015, zHinge+lidD*0.58)
		propTop := toWorld(lidW*0.44, 0.005, lidD*0.60)
		g.cedarDark.addBeam(propBase, propTop, 0.026, 0.022)
		g.iron.addCylinder(
			propBase.add(mcmpComposterV3(-0.018, 0, 0)),
			propBase.add(mcmpComposterV3(0.018, 0, 0)),
			0.007, 0.007, 8, true, true,
		)
	}
}

// mcmpComposterAddPitchfork builds a leaning 4-tine forged iron farm pitchfork grounded at y=0.
func mcmpComposterAddPitchfork(g *mcmpComposterGeom, basePos mcmpComposterVec3, leanTarget mcmpComposterVec3) {
	// Direction along shaft from head end (grounded near basePos) up toward handle grip.
	shaftDir := leanTarget.sub(basePos).norm()
	sideDir, fwdDir := mcmpComposterOrthoBasis(shaftDir)
	// Align tine spread roughly along sideDir.
	tineBase := basePos.add(shaftDir.scale(0.24))

	// Cross-shoulder bar of forged fork head.
	barW := 0.21
	g.iron.addBeam(
		tineBase.sub(sideDir.scale(barW*0.5)),
		tineBase.add(sideDir.scale(barW*0.5)),
		0.022, 0.016,
	)

	// 4 gently curved forged iron tines pointing down to the ground.
	for i := 0; i < 4; i++ {
		t := -0.5 + float64(i)/3.0
		root := tineBase.add(sideDir.scale(t * barW * 0.92))
		mid := root.sub(shaftDir.scale(0.13)).add(fwdDir.scale(0.028))
		tip := root.sub(shaftDir.scale(0.24)).add(fwdDir.scale(0.012))
		if tip.y < 0.004 {
			tip.y = 0.004
		}
		g.iron.addCylinder(root, mid, 0.0065, 0.0055, 7, true, true)
		g.iron.addCylinder(mid, tip, 0.0055, 0.0022, 7, true, true)
	}

	// Iron socket ferrule connecting head to wooden shaft.
	ferruleEnd := tineBase.add(shaftDir.scale(0.14))
	g.iron.addCylinder(tineBase, ferruleEnd, 0.019, 0.017, 10, true, true)

	// Tapered wooden ash/cedar shaft.
	shaftLen := 1.02
	handleEnd := ferruleEnd.add(shaftDir.scale(shaftLen))
	g.cedar.addCylinder(ferruleEnd, handleEnd, 0.016, 0.015, 10, true, true)

	// Classic D-grip wooden & iron top handle.
	dLeft := handleEnd.add(shaftDir.scale(0.095)).sub(sideDir.scale(0.055))
	dRight := handleEnd.add(shaftDir.scale(0.095)).add(sideDir.scale(0.055))
	g.iron.addCylinder(handleEnd, dLeft, 0.008, 0.008, 8, true, true)
	g.iron.addCylinder(handleEnd, dRight, 0.008, 0.008, 8, true, true)
	g.cedarDark.addCylinder(dLeft, dRight, 0.013, 0.013, 10, true, true)
}

// mcmpComposterAddBucket builds a galvanized steel garden bucket filled with dark compost soil, grounded at y=0.
func mcmpComposterAddBucket(g *mcmpComposterGeom, cx, cz, rBot, rTop, h float64, rng *mcmpComposterRNG) {
	pBot := mcmpComposterV3(cx, 0, cz)
	pTop := mcmpComposterV3(cx, h, cz)
	// Outer tapered steel wall.
	g.steel.addCylinder(pBot, pTop, rBot, rTop, 18, true, false)
	// Rolled top lip torus.
	g.steel.addTorus(pTop, mcmpComposterV3(0, 1, 0), rTop, 0.008, 20, 8)
	// Two decorative galvanized stiffening ribs.
	for _, frac := range []float64{0.34, 0.68} {
		ry := h * frac
		rr := rBot + (rTop-rBot)*frac
		g.steel.addTorus(mcmpComposterV3(cx, ry, cz), mcmpComposterV3(0, 1, 0), rr+0.002, 0.004, 18, 6)
	}
	// Wire bail handle resting slightly tilted.
	bailY := h * 0.92
	for _, side := range []float64{-1, 1} {
		ear := mcmpComposterV3(cx+side*(rTop+0.008), bailY, cz)
		g.iron.addBox(ear.x, ear.y, ear.z, 0.014, 0.024, 0.018)
	}
	// Curved bail arc (segmented cylinders) tilted forward.
	segs := 12
	bailR := rTop * 1.06
	tilt := 0.55
	var prev mcmpComposterVec3
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		lx := math.Cos(ang) * bailR
		ly := math.Sin(ang) * bailR
		pt := mcmpComposterV3(cx+lx, bailY+ly*math.Cos(tilt), cz+ly*math.Sin(tilt))
		if i > 0 {
			g.iron.addCylinder(prev, pt, 0.004, 0.004, 6, true, true)
		}
		prev = pt
	}
	// Wooden grip sleeve at apex of bail.
	gripCenter := mcmpComposterV3(cx, bailY+bailR*math.Cos(tilt), cz+bailR*math.Sin(tilt))
	g.cedarDark.addCylinder(
		gripCenter.add(mcmpComposterV3(-0.042, 0, 0)),
		gripCenter.add(mcmpComposterV3(0.042, 0, 0)),
		0.011, 0.011, 8, true, true,
	)

	// Rich dark compost soil filling the bucket.
	soilH := h * 0.82
	soilR := rBot + (rTop-rBot)*0.82 - 0.008
	g.soil.addCylinder(mcmpComposterV3(cx, 0.02, cz), mcmpComposterV3(cx, soilH, cz), soilR*0.92, soilR, 16, false, true)
	// Small heaped dome on top.
	g.soil.addCylinder(mcmpComposterV3(cx, soilH, cz), mcmpComposterV3(cx, soilH+0.042, cz), soilR*0.86, soilR*0.24, 14, false, true)
	// A couple of organic flecks on top.
	for i := 0; i < 4; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rr := rng.rangeF(0.01, soilR*0.55)
		sx := cx + math.Cos(ang)*rr
		sz := cz + math.Sin(ang)*rr
		g.straw.addBeam(
			mcmpComposterV3(sx-0.02, soilH+0.025, sz),
			mcmpComposterV3(sx+0.02, soilH+0.030, sz+0.015),
			0.006, 0.005,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Farmyard Slatted Cedar Compost Bin
// -----------------------------------------------------------------------------

func mcmpComposterBuildCedar(g *mcmpComposterGeom, w, d, h, openAmt float64, includeProps bool, rng *mcmpComposterRNG) {
	postW := math.Min(0.088, math.Min(w, d)*0.095)
	slatThick := 0.024
	halfW := w * 0.5
	halfD := d * 0.5
	wallH := h * 0.92

	// 4 sturdy dark cedar corner posts grounded at y=0.
	postX := halfW - postW*0.5
	postZ := halfD - postW*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * postX
			pz := sz * postZ
			g.cedarDark.addBox(px, wallH*0.5, pz, postW, wallH, postW)
			// Chamfered post cap.
			g.cedarDark.addBox(px, wallH+0.010, pz, postW+0.014, 0.020, postW+0.014)
		}
	}

	// Grounded perimeter base runners.
	g.cedarDark.addBox(0, 0.025, -postZ, w-postW*2, 0.050, 0.048)
	g.cedarDark.addBox(-postX, 0.025, 0, 0.048, 0.050, d-postW*2)
	g.cedarDark.addBox(postX, 0.025, 0, 0.048, 0.050, d-postW*2)

	// Horizontal slatted cedar walls (back, left, right) with ventilation gaps.
	numSlats := 6
	slatGap := 0.018
	slatAreaH := wallH - 0.06
	slatH := (slatAreaH - float64(numSlats-1)*slatGap) / float64(numSlats)
	backSpan := w - postW*0.4
	sideSpan := d - postW*0.4

	for i := 0; i < numSlats; i++ {
		sy := 0.04 + slatH*0.5 + float64(i)*(slatH+slatGap)
		// Back wall slat.
		jb := rng.rangeF(-0.002, 0.002)
		g.cedar.addBox(0, sy, -halfD+slatThick*0.5+jb, backSpan, slatH, slatThick)
		// Left wall slat.
		jl := rng.rangeF(-0.002, 0.002)
		g.cedar.addBox(-halfW+slatThick*0.5+jl, sy, 0, slatThick, slatH, sideSpan)
		// Right wall slat.
		jr := rng.rangeF(-0.002, 0.002)
		g.cedar.addBox(halfW-slatThick*0.5+jr, sy, 0, slatThick, slatH, sideSpan)

		// Forged iron bolt/nail heads at corners.
		for _, sx := range []float64{-1, 1} {
			g.iron.addBox(sx*postX, sy, -halfD-0.002, 0.012, 0.012, 0.008)
		}
		for _, sz := range []float64{-1, 1} {
			g.iron.addBox(-halfW-0.002, sy, sz*postZ, 0.008, 0.012, 0.012)
			g.iron.addBox(halfW+0.002, sy, sz*postZ, 0.008, 0.012, 0.012)
		}
	}

	// Front vertical U-channel guide rails on inner faces of front posts for removable drop slats.
	slotZ := postZ
	for _, sx := range []float64{-1, 1} {
		innerX := sx * (postX - postW*0.5 - 0.012)
		g.cedarDark.addBox(innerX, wallH*0.5, slotZ+0.022, 0.024, wallH-0.02, 0.016)
		g.cedarDark.addBox(innerX, wallH*0.5, slotZ-0.022, 0.024, wallH-0.02, 0.016)
	}

	// Removable front slats: when openAmt > 0.55, the top slat is lifted out and leaned against the left side!
	frontSpan := w - postW*2.0 - 0.012
	seatedFront := numSlats
	if openAmt > 0.55 {
		seatedFront = numSlats - 1
	}
	for i := 0; i < seatedFront; i++ {
		sy := 0.04 + slatH*0.5 + float64(i)*(slatH+slatGap)
		g.cedar.addBox(0, sy, slotZ, frontSpan, slatH, slatThick)
		// Small finger-grip pull cleats on top removable board.
		if i == seatedFront-1 {
			g.cedarDark.addBox(0, sy, slotZ+slatThick*0.5+0.008, frontSpan*0.26, slatH*0.32, 0.016)
		}
	}
	if seatedFront < numSlats {
		// Removed top cedar board leaning cleanly against the left-front corner, grounded at y=0.
		boardCenter := mcmpComposterV3(-halfW-0.085, slatH*0.5+0.02, halfD*0.32)
		rx := mcmpComposterRotZ(mcmpComposterV3(1, 0, 0), 0.24)
		ry := mcmpComposterRotZ(mcmpComposterV3(0, 1, 0), 0.24)
		rz := mcmpComposterV3(0, 0, 1)
		g.cedar.addOrientedBox(boardCenter, rx, ry, rz, slatThick, slatH, frontSpan*0.85)
	}

	// Rich organic dark compost mound filling interior.
	inX0 := -halfW + postW*0.75
	inX1 := halfW - postW*0.75
	inZ0 := -halfD + postW*0.75
	inZ1 := halfD - postW*0.75
	yBase := wallH * 0.52
	yPeak := wallH * 0.80
	g.soil.addMound(inX0, inX1, inZ0, inZ1, yBase, yPeak, 0.032, 10, 10, rng)
	mcmpComposterScatterOrganics(g, inX0, inX1, inZ0, inZ1, yBase, yPeak, 26, 22, 14, rng)

	// Hinged overhanging wooden lid.
	lidW := w + 0.075
	lidD := d + 0.065
	mcmpComposterAddHingedLid(g, 0, -halfD+0.015, wallH+0.022, lidW, lidD, openAmt, 68.0, true, rng)

	// Leaning forged-iron garden pitchfork against right front side.
	if includeProps {
		forkBase := mcmpComposterV3(halfW+0.24, 0.0, halfD*0.38)
		forkLean := mcmpComposterV3(halfW+0.03, wallH*0.92, halfD*0.18)
		mcmpComposterAddPitchfork(g, forkBase, forkLean)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Rotating Ribbed Drum Compost Tumbler
// -----------------------------------------------------------------------------

func mcmpComposterBuildTumbler(g *mcmpComposterGeom, w, d, h, openAmt float64, includeProps bool, rng *mcmpComposterRNG) {
	axleY := h * 0.63
	drumR := math.Min(d*0.42, h*0.32)
	drumLen := w * 0.68
	frameX := drumLen*0.5 + 0.085
	skidHalfZ := d * 0.46
	tubeR := 0.019

	// Tubular galvanized steel A-frame stand on left and right sides.
	for _, sx := range []float64{-1, 1} {
		fx := sx * frameX
		// Horizontal bottom skid resting on rubberized end feet.
		footH := 0.026
		skidY := footH + tubeR
		g.steel.addCylinder(
			mcmpComposterV3(fx, skidY, -skidHalfZ),
			mcmpComposterV3(fx, skidY, skidHalfZ),
			tubeR, tubeR, 12, true, true,
		)
		// Polymer ground feet at ends of skids.
		for _, sz := range []float64{-1, 1} {
			g.polymer.addBox(fx, footH*0.5, sz*skidHalfZ, 0.062, footH, 0.068)
		}
		// Front & rear angled A-frame tubular legs meeting at axle bearing.
		legTop := mcmpComposterV3(fx, axleY, 0)
		g.steel.addCylinder(mcmpComposterV3(fx, skidY, -skidHalfZ*0.86), legTop, tubeR, tubeR, 12, true, true)
		g.steel.addCylinder(mcmpComposterV3(fx, skidY, skidHalfZ*0.86), legTop, tubeR, tubeR, 12, true, true)
		// Mid-height A-frame gusset tie bar.
		midY := skidY + (axleY-skidY)*0.36
		midZ := skidHalfZ * 0.86 * (1.0 - 0.36)
		g.steel.addCylinder(mcmpComposterV3(fx, midY, -midZ), mcmpComposterV3(fx, midY, midZ), tubeR*0.78, tubeR*0.78, 10, true, true)
		// Axle bearing housing block.
		g.iron.addCylinder(
			mcmpComposterV3(fx-0.028, axleY, 0),
			mcmpComposterV3(fx+0.028, axleY, 0),
			0.044, 0.044, 14, true, true,
		)
	}

	// Lower cross-brace bars connecting left and right A-frames.
	g.steel.addCylinder(
		mcmpComposterV3(-frameX, 0.026+tubeR, -skidHalfZ*0.72),
		mcmpComposterV3(frameX, 0.026+tubeR, -skidHalfZ*0.72),
		tubeR*0.88, tubeR*0.88, 10, true, true,
	)
	g.steel.addCylinder(
		mcmpComposterV3(-frameX, 0.026+tubeR, skidHalfZ*0.72),
		mcmpComposterV3(frameX, 0.026+tubeR, skidHalfZ*0.72),
		tubeR*0.88, tubeR*0.88, 10, true, true,
	)

	// Central galvanized steel axle shaft.
	g.steel.addCylinder(
		mcmpComposterV3(-frameX-0.05, axleY, 0),
		mcmpComposterV3(frameX+0.13, axleY, 0),
		0.017, 0.017, 12, true, true,
	)

	// Rotating ribbed dark-polymer compost drum.
	halfLen := drumLen * 0.5
	segs := 20
	g.polymer.addCylinder(
		mcmpComposterV3(-halfLen, axleY, 0),
		mcmpComposterV3(halfLen, axleY, 0),
		drumR, drumR, segs, true, true,
	)

	// Chamfered end-cap rims and molded aeration vent rings on both ends.
	for _, sx := range []float64{-1, 1} {
		endX := sx * halfLen
		g.polymer.addTorus(mcmpComposterV3(endX, axleY, 0), mcmpComposterV3(1, 0, 0), drumR*0.97, 0.020, 20, 8)
		// Steel reinforcement hoop bands near ends.
		g.steel.addTorus(mcmpComposterV3(sx*(halfLen-0.08), axleY, 0), mcmpComposterV3(1, 0, 0), drumR+0.008, 0.010, 22, 8)
		// Aeration vent ring & radial louver fins.
		g.accent.addTorus(mcmpComposterV3(endX+sx*0.012, axleY, 0), mcmpComposterV3(1, 0, 0), drumR*0.44, 0.012, 16, 6)
		for k := 0; k < 6; k++ {
			ang := float64(k) * math.Pi / 3.0
			pIn := mcmpComposterV3(endX+sx*0.014, axleY+math.Sin(ang)*drumR*0.22, math.Cos(ang)*drumR*0.22)
			pOut := mcmpComposterV3(endX+sx*0.014, axleY+math.Sin(ang)*drumR*0.42, math.Cos(ang)*drumR*0.42)
			g.iron.addBeam(pIn, pOut, 0.012, 0.010)
		}
	}

	// 8 longitudinal exterior structural / tumbling ribs around the drum.
	numRibs := 8
	for i := 0; i < numRibs; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(numRibs))
		// Leave room on the upper-front sector (around ang = pi/4) for the sliding hatch door.
		if math.Abs(ang-math.Pi*0.25) < 0.42 {
			continue
		}
		radY := math.Sin(ang)
		radZ := math.Cos(ang)
		center := mcmpComposterV3(0, axleY+radY*(drumR+0.012), radZ*(drumR+0.012))
		rx := mcmpComposterV3(1, 0, 0)
		ry := mcmpComposterV3(0, radY, radZ).norm()
		rz := rx.cross(ry).norm()
		g.polymer.addOrientedBox(center, rx, ry, rz, drumLen*0.90, 0.024, 0.036)
	}

	// Sliding hatch door assembly on the upper-front face of the drum (centered at ang = 42 deg).
	hatchBaseAng := 0.74 // radians from +Z toward +Y
	hatchW := drumLen * 0.62
	hatchArc := 0.56 // radians angular width
	hatchSlide := openAmt * 0.46

	// Fixed hatch track rails along the drum circumference.
	for _, sx := range []float64{-1, 1} {
		railX := sx * (hatchW*0.5 + 0.018)
		railSteps := 8
		for s := 0; s < railSteps; s++ {
			a0 := hatchBaseAng - hatchArc*0.55 + float64(s)/float64(railSteps)*(hatchArc*1.9)
			a1 := hatchBaseAng - hatchArc*0.55 + float64(s+1)/float64(railSteps)*(hatchArc*1.9)
			p0 := mcmpComposterV3(railX, axleY+math.Sin(a0)*(drumR+0.016), math.Cos(a0)*(drumR+0.016))
			p1 := mcmpComposterV3(railX, axleY+math.Sin(a1)*(drumR+0.016), math.Cos(a1)*(drumR+0.016))
			g.steel.addBeam(p0, p1, 0.018, 0.018)
		}
	}

	// Exposed dark organic compost cavity visible inside the hatch when openAmt > 0.05.
	if openAmt > 0.05 {
		openAng := hatchBaseAng - hatchArc*0.18
		cavR := drumR + 0.003
		cavCenter := mcmpComposterV3(0, axleY+math.Sin(openAng)*cavR, math.Cos(openAng)*cavR)
		rx := mcmpComposterV3(1, 0, 0)
		ry := mcmpComposterV3(0, math.Sin(openAng), math.Cos(openAng)).norm()
		rz := rx.cross(ry).norm()
		g.soil.addOrientedBox(cavCenter, rx, ry, rz, hatchW*0.92, 0.016, drumR*hatchArc*0.82)
		// Organic compost flecks peeking out of the open tumbler hatch.
		for i := 0; i < 10; i++ {
			fx := rng.rangeF(-hatchW*0.36, hatchW*0.36)
			fa := openAng + rng.rangeF(-hatchArc*0.24, hatchArc*0.24)
			fp := mcmpComposterV3(fx, axleY+math.Sin(fa)*(drumR+0.014), math.Cos(fa)*(drumR+0.014))
			if i%2 == 0 {
				g.straw.addBeam(fp.add(mcmpComposterV3(-0.03, 0, 0)), fp.add(mcmpComposterV3(0.03, 0.01, 0.015)), 0.008, 0.006)
			} else {
				g.leaf.addBox(fp.x, fp.y, fp.z, 0.032, 0.014, 0.028)
			}
		}
	}

	// Sliding curved hatch door panel (4 curved slats) shifted by hatchSlide.
	doorPanels := 4
	for p := 0; p < doorPanels; p++ {
		pa := (hatchBaseAng + hatchSlide) - hatchArc*0.42 + (float64(p)+0.5)*(hatchArc*0.84/float64(doorPanels))
		pr := drumR + 0.024
		pc := mcmpComposterV3(0, axleY+math.Sin(pa)*pr, math.Cos(pa)*pr)
		rx := mcmpComposterV3(1, 0, 0)
		ry := mcmpComposterV3(0, math.Sin(pa), math.Cos(pa)).norm()
		rz := rx.cross(ry).norm()
		g.polymer.addOrientedBox(pc, rx, ry, rz, hatchW, 0.016, (drumR*hatchArc*0.88)/float64(doorPanels))
	}
	// Accent green sliding latch handle on hatch door.
	latchAng := hatchBaseAng + hatchSlide
	latchPos := mcmpComposterV3(0, axleY+math.Sin(latchAng)*(drumR+0.044), math.Cos(latchAng)*(drumR+0.044))
	lrx := mcmpComposterV3(1, 0, 0)
	lry := mcmpComposterV3(0, math.Sin(latchAng), math.Cos(latchAng)).norm()
	lrz := lrx.cross(lry).norm()
	g.accent.addOrientedBox(latchPos, lrx, lry, lrz, 0.14, 0.024, 0.032)

	// Hand crank & notched locking wheel on right side of axle.
	gearX := frameX + 0.055
	g.iron.addCylinder(
		mcmpComposterV3(gearX-0.012, axleY, 0),
		mcmpComposterV3(gearX+0.012, axleY, 0),
		0.088, 0.088, 16, true, true,
	)
	for t := 0; t < 12; t++ {
		ta := float64(t) * (2.0 * math.Pi / 12.0)
		tc := mcmpComposterV3(gearX, axleY+math.Sin(ta)*0.095, math.Cos(ta)*0.095)
		g.iron.addBox(tc.x, tc.y, tc.z, 0.018, 0.018, 0.018)
	}
	// Crank arm & ergonomic grip handle.
	crankX := frameX + 0.115
	crankEnd := mcmpComposterV3(crankX, axleY-0.14, 0.11)
	g.iron.addBeam(mcmpComposterV3(crankX, axleY, 0), crankEnd, 0.022, 0.016)
	g.accent.addCylinder(
		crankEnd,
		crankEnd.add(mcmpComposterV3(0.11, 0, 0)),
		0.016, 0.015, 10, true, true,
	)

	// Optional compost harvest drip tray underneath the drum.
	if includeProps {
		trayW := drumLen * 0.78
		trayD := d * 0.56
		trayH := 0.10
		wallT := 0.016
		// Tray floor & walls grounded at y=0.
		g.polymer.addBox(0, wallT*0.5, 0, trayW, wallT, trayD)
		g.polymer.addBox(0, trayH*0.5, -trayD*0.5+wallT*0.5, trayW, trayH, wallT)
		g.polymer.addBox(0, trayH*0.5, trayD*0.5-wallT*0.5, trayW, trayH, wallT)
		g.polymer.addBox(-trayW*0.5+wallT*0.5, trayH*0.5, 0, wallT, trayH, trayD)
		g.polymer.addBox(trayW*0.5-wallT*0.5, trayH*0.5, 0, wallT, trayH, trayD)
		// Small harvest mound of finished black compost in the tray.
		g.soil.addMound(-trayW*0.44, trayW*0.44, -trayD*0.42, trayD*0.42, wallT+0.025, trayH*0.92, 0.012, 8, 6, rng)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Cottagecore Three-Bay Homestead Composting Station
// -----------------------------------------------------------------------------

func mcmpComposterBuildBay(g *mcmpComposterGeom, w, d, h, openAmt float64, includeProps bool, rng *mcmpComposterRNG) {
	postW := math.Min(0.082, d*0.085)
	slatThick := 0.022
	halfW := w * 0.5
	halfD := d * 0.5
	wallH := h * 0.92

	baySpan := (w - postW) / 3.0
	postXs := [4]float64{
		-halfW + postW*0.5,
		-halfW + postW*0.5 + baySpan,
		-halfW + postW*0.5 + baySpan*2,
		halfW - postW*0.5,
	}
	postZBack := -halfD + postW*0.5
	postZFront := halfD - postW*0.5

	// 8 vertical dark cedar posts (4 back, 4 front) grounded at y=0.
	for _, px := range postXs {
		for _, pz := range []float64{postZBack, postZFront} {
			g.cedarDark.addBox(px, wallH*0.5, pz, postW, wallH, postW)
			g.cedarDark.addBox(px, wallH+0.009, pz, postW+0.012, 0.018, postW+0.012)
		}
	}

	// Continuous top back header rail & bottom back runner.
	g.cedarDark.addBox(0, wallH-0.025, postZBack, w, 0.046, postW*0.85)
	g.cedarDark.addBox(0, 0.024, postZBack, w, 0.048, postW*0.85)

	// Horizontal slatted cedar back wall and 4 side/divider walls.
	numSlats := 6
	slatGap := 0.018
	slatAreaH := wallH - 0.06
	slatH := (slatAreaH - float64(numSlats-1)*slatGap) / float64(numSlats)
	sideSpan := d - postW*0.5

	for i := 0; i < numSlats; i++ {
		sy := 0.04 + slatH*0.5 + float64(i)*(slatH+slatGap)
		// Back wall slats across all 3 bays.
		jb := rng.rangeF(-0.002, 0.002)
		g.cedar.addBox(0, sy, -halfD+slatThick*0.5+jb, w-postW*0.3, slatH, slatThick)

		// Left outer, 2 interior dividers, right outer walls.
		for _, px := range postXs {
			js := rng.rangeF(-0.002, 0.002)
			g.cedar.addBox(px+js, sy, 0, slatThick, slatH, sideSpan)
		}
	}

	// Per-bay front guide channels, removable drop-slats, graded compost stages, and hinged lids.
	frontBoardCounts := [3]int{5, 4, 3}
	lidOpenScale := [3]float64{0.85, 0.35, 1.0}

	for b := 0; b < 3; b++ {
		bx0 := postXs[b] + postW*0.5
		bx1 := postXs[b+1] - postW*0.5
		bCenter := (bx0 + bx1) * 0.5
		bInnerW := bx1 - bx0

		// Vertical front drop-slat guide rails.
		for _, gx := range []float64{bx0 + 0.012, bx1 - 0.012} {
			g.cedarDark.addBox(gx, wallH*0.5, postZFront+0.020, 0.020, wallH-0.02, 0.014)
			g.cedarDark.addBox(gx, wallH*0.5, postZFront-0.020, 0.020, wallH-0.02, 0.014)
		}

		// Stacked removable front cedar boards (graded height per stage).
		nFront := frontBoardCounts[b]
		for i := 0; i < nFront; i++ {
			sy := 0.04 + slatH*0.5 + float64(i)*(slatH+slatGap)
			g.cedar.addBox(bCenter, sy, postZFront, bInnerW-0.008, slatH, slatThick)
		}

		// Graded 3-stage compost mounds inside each bay.
		mx0 := bx0 + 0.025
		mx1 := bx1 - 0.025
		mz0 := -halfD + postW*0.8
		mz1 := halfD - postW*0.8

		switch b {
		case 0:
			// Bay 1 (Left): Fresh straw, green garden clippings & high loose pile.
			yBase := wallH * 0.56
			yPeak := wallH * 0.86
			g.straw.addMound(mx0, mx1, mz0, mz1, yBase, yPeak, 0.036, 9, 9, rng)
			mcmpComposterScatterOrganics(g, mx0, mx1, mz0, mz1, yBase, yPeak, 28, 30, 8, rng)
		case 1:
			// Bay 2 (Center): Active mid-stage warm brown mulch.
			yBase := wallH * 0.44
			yPeak := wallH * 0.72
			g.mulch.addMound(mx0, mx1, mz0, mz1, yBase, yPeak, 0.030, 9, 9, rng)
			mcmpComposterScatterOrganics(g, mx0, mx1, mz0, mz1, yBase, yPeak, 14, 10, 16, rng)
		case 2:
			// Bay 3 (Right): Finished rich dark black humus soil.
			yBase := wallH * 0.34
			yPeak := wallH * 0.58
			g.soil.addMound(mx0, mx1, mz0, mz1, yBase, yPeak, 0.022, 9, 9, rng)
			mcmpComposterScatterOrganics(g, mx0, mx1, mz0, mz1, yBase, yPeak, 5, 3, 6, rng)
		}

		// Individual hinged slatted cedar lid per bay.
		bayLidW := baySpan - 0.024
		bayLidD := d + 0.045
		mcmpComposterAddHingedLid(g, bCenter, -halfD+0.015, wallH+0.020, bayLidW, bayLidD, openAmt*lidOpenScale[b], 66.0, true, rng)
	}

	// Homestead props: wooden compost sifter screen + galvanized metal bucket.
	if includeProps {
		// Wooden framed compost sifter screen with galvanized wire mesh resting across Bay 3's front top.
		bay3Center := (postXs[2] + postXs[3]) * 0.5
		siftW := (postXs[3] - postXs[2]) * 0.64
		siftD := d * 0.48
		siftH := 0.082
		siftY := wallH*0.58 + siftH*0.5
		siftZ := halfD * 0.18
		if openAmt < 0.25 {
			// When lids are nearly closed, place the sifter screen resting on the ground in front of Bay 2.
			bay3Center = (postXs[1] + postXs[2]) * 0.5
			siftY = siftH * 0.5
			siftZ = halfD + siftD*0.58
		}
		frameT := 0.024
		g.cedarDark.addBox(bay3Center, siftY, siftZ-siftD*0.5+frameT*0.5, siftW, siftH, frameT)
		g.cedarDark.addBox(bay3Center, siftY, siftZ+siftD*0.5-frameT*0.5, siftW, siftH, frameT)
		g.cedarDark.addBox(bay3Center-siftW*0.5+frameT*0.5, siftY, siftZ, frameT, siftH, siftD)
		g.cedarDark.addBox(bay3Center+siftW*0.5-frameT*0.5, siftY, siftZ, frameT, siftH, siftD)
		// Sifter side handles.
		for _, sx := range []float64{-1, 1} {
			g.cedar.addBox(bay3Center+sx*(siftW*0.5+0.032), siftY+0.012, siftZ, 0.064, 0.024, 0.052)
		}
		// Galvanized steel wire-mesh screen bars across the bottom of the sifter box.
		meshY := siftY - siftH*0.36
		for i := 1; i <= 7; i++ {
			fx := bay3Center - siftW*0.5 + float64(i)*(siftW/8.0)
			g.steel.addCylinder(
				mcmpComposterV3(fx, meshY, siftZ-siftD*0.46),
				mcmpComposterV3(fx, meshY, siftZ+siftD*0.46),
				0.0035, 0.0035, 6, true, true,
			)
		}
		for j := 1; j <= 5; j++ {
			fz := siftZ - siftD*0.5 + float64(j)*(siftD/6.0)
			g.steel.addCylinder(
				mcmpComposterV3(bay3Center-siftW*0.46, meshY, fz),
				mcmpComposterV3(bay3Center+siftW*0.46, meshY, fz),
				0.0035, 0.0035, 6, true, true,
			)
		}

		// Galvanized metal bucket filled with finished compost standing in front-right of Bay 3.
		mcmpComposterAddBucket(g, halfW-0.18, halfD+0.24, 0.125, 0.165, 0.29, rng)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly & Material Table
// -----------------------------------------------------------------------------

func mcmpComposterCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.IsNaN(v[i]) || math.IsInf(v[i], 0) {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return out
}

func mcmpComposterBuildScene(opts mcmpComposterOptions) (*scenemodel.Built, mcmpComposterReport, error) {
	spec, ok := mcmpComposterDefaultsFor(opts.Style)
	if !ok {
		return nil, mcmpComposterReport{}, fmt.Errorf("gen mesh composter: unknown style %q", opts.Style)
	}
	w := opts.Width
	if w == 0 {
		w = spec.width
	}
	d := opts.Depth
	if d == 0 {
		d = spec.depth
	}
	h := opts.Height
	if h == 0 {
		h = spec.height
	}

	rng := mcmpComposterNewRNG(opts.Seed)
	var geom mcmpComposterGeom

	switch opts.Style {
	case "cedar":
		mcmpComposterBuildCedar(&geom, w, d, h, opts.Open, opts.Props, rng)
	case "tumbler":
		mcmpComposterBuildTumbler(&geom, w, d, h, opts.Open, opts.Props, rng)
	case "bay":
		mcmpComposterBuildBay(&geom, w, d, h, opts.Open, opts.Props, rng)
	default:
		return nil, mcmpComposterReport{}, fmt.Errorf("gen mesh composter: unknown style %q", opts.Style)
	}

	geom.groundAtZero()

	type mcmpComposterSlot struct {
		name string
		mesh *mcmpComposterSubmesh
		mat  scenemodel.Material
	}
	slots := []mcmpComposterSlot{
		{
			name: "composter_cedar",
			mesh: &geom.cedar,
			mat: scenemodel.Material{
				Name:      "composter_cedar",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.38, Z: 0.22, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.0,
			},
		},
		{
			name: "composter_cedar_dark",
			mesh: &geom.cedarDark,
			mat: scenemodel.Material{
				Name:      "composter_cedar_dark",
				BaseColor: math3d.Vec4{X: 0.40, Y: 0.25, Z: 0.14, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.0,
			},
		},
		{
			name: "composter_soil",
			mesh: &geom.soil,
			mat: scenemodel.Material{
				Name:      "composter_soil",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.10, Z: 0.07, W: 1.0},
				Roughness: 0.94,
				Metallic:  0.0,
			},
		},
		{
			name: "composter_mulch",
			mesh: &geom.mulch,
			mat: scenemodel.Material{
				Name:      "composter_mulch",
				BaseColor: math3d.Vec4{X: 0.31, Y: 0.21, Z: 0.12, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			name: "composter_straw",
			mesh: &geom.straw,
			mat: scenemodel.Material{
				Name:      "composter_straw",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.62, Z: 0.30, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			name: "composter_leaf",
			mesh: &geom.leaf,
			mat: scenemodel.Material{
				Name:      "composter_leaf",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.44, Z: 0.19, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.0,
			},
		},
		{
			name: "composter_polymer",
			mesh: &geom.polymer,
			mat: scenemodel.Material{
				Name:      "composter_polymer",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1.0},
				Roughness: 0.56,
				Metallic:  0.05,
			},
		},
		{
			name: "composter_steel",
			mesh: &geom.steel,
			mat: scenemodel.Material{
				Name:        "composter_steel",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.64, Y: 0.67, Z: 0.70, W: 1.0},
				Roughness:   0.36,
				Metallic:    0.82,
			},
		},
		{
			name: "composter_iron",
			mesh: &geom.iron,
			mat: scenemodel.Material{
				Name:      "composter_iron",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.85,
			},
		},
		{
			name: "composter_accent",
			mesh: &geom.accent,
			mat: scenemodel.Material{
				Name:      "composter_accent",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.42, Z: 0.24, W: 1.0},
				Roughness: 0.50,
				Metallic:  0.06,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		nextID++

		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sl.mesh.positions {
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

	if len(parts) == 0 {
		return nil, mcmpComposterReport{}, errors.New("gen mesh composter: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("composter")
	if err := root.AddChild(node); err != nil {
		return nil, mcmpComposterReport{}, fmt.Errorf("gen mesh composter: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"composter": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "composter",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mcmpComposterReport{
		Style:     opts.Style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Open:      opts.Open,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcmpComposterCleanVec3(bMin),
		BoundsMax: mcmpComposterCleanVec3(bMax),
	}
	return built, rep, nil
}
