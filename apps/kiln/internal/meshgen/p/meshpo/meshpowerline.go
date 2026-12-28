package meshpo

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
	mpwlDefaultPreset      = "pylon"
	mpwlDefaultScale       = 1.0
	mpwlDefaultTowerHeight = 0.0
	mpwlDefaultWires       = true
	mpwlDefaultTransformer = true
	mpwlDefaultSeed        = int64(1)
)

var MeshpowerlineCommand = &clikit.Command{
	Name:    "meshpowerline",
	Summary: "Generate procedural powerline pylon, utility pole, urban pole, H-frame, catenary span, and storm-damaged pole GLBs",
	Define:  mpwlDefine,
}

type mpwlOptions struct {
	Preset      string
	Scale       float64
	TowerHeight float64
	Wires       bool
	Transformer bool
	Finish      string
	Seed        int64
}

type mpwlReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	TowerHeight float64    `json:"towerHeight"`
	Wires       bool       `json:"wires"`
	Transformer bool       `json:"transformer"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mpwlResult struct {
	clikit.Result
	mpwlReport
}

func mpwlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		preset      string
		scale       float64
		towerHeight float64
		wires       bool
		transformer bool
		finish      string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpwlDefaultPreset, "powerline `style`: pylon, woodpole, urban, hframe, span, or damaged")
	fs.Float64Var(&scale, "scale", mpwlDefaultScale, "uniform scale `multiplier` (> 0)")
	fs.Float64Var(&towerHeight, "tower-height", mpwlDefaultTowerHeight, "tower or pole `height` in meters (0 uses style default)")
	fs.BoolVar(&wires, "wires", mpwlDefaultWires, "include sagging catenary conductor cables")
	fs.BoolVar(&transformer, "transformer", mpwlDefaultTransformer, "include pole-mounted transformer drum or control box")
	fs.StringVar(&finish, "finish", "", "structure material `finish`: galvanized, wood, concrete, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mpwlDefaultSeed, "deterministic PRNG `seed` for subtle hardware and cable variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh powerline takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh powerline needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if _, ok := mpwlPresetSpecFor(preset); !ok {
			return clikit.Usagef("-style must be pylon, woodpole, urban, hframe, span, or damaged, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight < 0 {
			return clikit.Usagef("-tower-height must be finite and >= 0, got %v", towerHeight)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "galvanized", "wood", "concrete", "rusted":
			default:
				return clikit.Usagef("-finish must be galvanized, wood, concrete, or rusted, got %q", finish)
			}
		}

		opts := mpwlOptions{
			Preset:      preset,
			Scale:       scale,
			TowerHeight: towerHeight,
			Wires:       wires,
			Transformer: transformer,
			Finish:      finish,
			Seed:        seed,
		}

		built, rep, err := mpwlBuildScene(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh powerline: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh powerline: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh powerline: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mpwlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpowerline"},
			mpwlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, height=%.2f, scale=%.2f, wires=%t, transformer=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.TowerHeight, rep.Scale, rep.Wires, rep.Transformer, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mpwlPresetSpec struct {
	defaultHeight float64
	defaultFinish string
}

func mpwlPresetSpecFor(preset string) (mpwlPresetSpec, bool) {
	switch preset {
	case "pylon":
		return mpwlPresetSpec{defaultHeight: 18.0, defaultFinish: "galvanized"}, true
	case "woodpole":
		return mpwlPresetSpec{defaultHeight: 10.0, defaultFinish: "wood"}, true
	case "urban":
		return mpwlPresetSpec{defaultHeight: 10.5, defaultFinish: "concrete"}, true
	case "hframe":
		return mpwlPresetSpec{defaultHeight: 13.5, defaultFinish: "wood"}, true
	case "span":
		return mpwlPresetSpec{defaultHeight: 9.5, defaultFinish: "wood"}, true
	case "damaged":
		return mpwlPresetSpec{defaultHeight: 9.0, defaultFinish: "wood"}, true
	default:
		return mpwlPresetSpec{}, false
	}
}

type mpwlVec3 struct {
	x, y, z float64
}

func mpwlV3(x, y, z float64) mpwlVec3 { return mpwlVec3{x: x, y: y, z: z} }

func (v mpwlVec3) add(o mpwlVec3) mpwlVec3  { return mpwlVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mpwlVec3) sub(o mpwlVec3) mpwlVec3  { return mpwlVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mpwlVec3) scale(s float64) mpwlVec3 { return mpwlVec3{v.x * s, v.y * s, v.z * s} }
func (v mpwlVec3) dot(o mpwlVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mpwlVec3) cross(o mpwlVec3) mpwlVec3 {
	return mpwlVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mpwlVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mpwlVec3) norm() mpwlVec3 {
	l := v.len()
	if l < 1e-12 {
		return mpwlVec3{0, 1, 0}
	}
	return mpwlVec3{v.x / l, v.y / l, v.z / l}
}
func mpwlLerp3(a, b mpwlVec3, t float64) mpwlVec3 {
	return mpwlVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

// mpwlRNG is a deterministic splitmix64 PRNG so CPU output is identical across platforms.
type mpwlRNG struct {
	state uint64
}

func mpwlNewRNG(seed int64) *mpwlRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mpwlRNG{state: s}
}

func (r *mpwlRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpwlRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mpwlRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mpwlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpwlSubmesh) addVertex(p, n mpwlVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpwlSubmesh) addQuad(p0, p1, p2, p3 mpwlVec3, u0, v0, u1, v1 float64) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2).norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mpwlSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mpwlV3(x0, y0, z1), mpwlV3(x1, y0, z1), mpwlV3(x1, y1, z1), mpwlV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	m.addQuad(mpwlV3(x1, y0, z0), mpwlV3(x0, y0, z0), mpwlV3(x0, y1, z0), mpwlV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	m.addQuad(mpwlV3(x1, y0, z1), mpwlV3(x1, y0, z0), mpwlV3(x1, y1, z0), mpwlV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	m.addQuad(mpwlV3(x0, y0, z0), mpwlV3(x0, y0, z1), mpwlV3(x0, y1, z1), mpwlV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	m.addQuad(mpwlV3(x0, y1, z1), mpwlV3(x1, y1, z1), mpwlV3(x1, y1, z0), mpwlV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mpwlV3(x0, y0, z0), mpwlV3(x1, y0, z0), mpwlV3(x1, y0, z1), mpwlV3(x0, y0, z1), 0, 0, sx, sz)
}

func mpwlOrthoBasis(dir mpwlVec3) (mpwlVec3, mpwlVec3) {
	d := dir.norm()
	up := mpwlV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.94 {
		up = mpwlV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func (m *mpwlSubmesh) addBeam(p0, p1 mpwlVec3, w, d float64) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || w <= 0 || d <= 0 {
		return
	}
	u, v := mpwlOrthoBasis(diff)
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

	// Four side faces (outward CCW).
	m.addQuad(c0, c1, c5, c4, 0, 0, w, length)
	m.addQuad(c1, c2, c6, c5, 0, 0, d, length)
	m.addQuad(c2, c3, c7, c6, 0, 0, w, length)
	m.addQuad(c3, c0, c4, c7, 0, 0, d, length)
	// Caps.
	m.addQuad(c3, c2, c1, c0, 0, 0, w, d)
	m.addQuad(c4, c5, c6, c7, 0, 0, w, d)
}

func (m *mpwlSubmesh) addCylinder(p0, p1 mpwlVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	if segs < 5 {
		segs = 5
	}
	axis := diff.norm()
	u, v := mpwlOrthoBasis(axis)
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

func (m *mpwlSubmesh) addTorus(center, axis mpwlVec3, majorR, minorR float64, majorSegs, minorSegs int) {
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
	u, v := mpwlOrthoBasis(ax)

	baseIdx := uint32(len(m.positions))
	stride := minorSegs + 1
	for i := 0; i <= majorSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		ringDir := u.scale(ct).add(v.scale(st))
		ringCenter := center.add(ringDir.scale(majorR))

		for j := 0; j <= minorSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := ringDir.scale(cp).add(ax.scale(sp)).norm()
			pos := ringCenter.add(n.scale(minorR))
			m.addVertex(pos, n, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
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

func (m *mpwlSubmesh) addTube(pts []mpwlVec3, radius float64, radialSegs int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if radialSegs < 5 {
		radialSegs = 5
	}

	// Build parallel-transport frames along the polyline to prevent twisting.
	tangents := make([]mpwlVec3, len(pts))
	for i := range pts {
		switch {
		case i == 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case i == len(pts)-1:
			tangents[i] = pts[i].sub(pts[i-1]).norm()
		default:
			t := pts[i+1].sub(pts[i-1])
			if t.len() < 1e-8 {
				tangents[i] = tangents[i-1]
			} else {
				tangents[i] = t.norm()
			}
		}
	}

	u, v := mpwlOrthoBasis(tangents[0])
	baseIdx := uint32(len(m.positions))
	stride := radialSegs + 1
	accumLen := 0.0

	for i, p := range pts {
		if i > 0 {
			accumLen += p.sub(pts[i-1]).len()
			t := tangents[i]
			// Re-orthogonalize u against new tangent.
			uProj := u.sub(t.scale(u.dot(t)))
			if uProj.len() < 1e-6 {
				u, v = mpwlOrthoBasis(t)
			} else {
				u = uProj.norm()
				v = t.cross(u).norm()
			}
		}
		for j := 0; j <= radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			n := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
			pos := p.add(n.scale(radius))
			m.addVertex(pos, n, float64(j)/float64(radialSegs), accumLen)
		}
	}

	for i := 0; i < len(pts)-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32(i*stride+j+1)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32((i+1)*stride+j)
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

func (m *mpwlSubmesh) addCatenaryWire(p0, p1 mpwlVec3, sag, radius float64, steps, radialSegs int) {
	if steps < 4 {
		steps = 4
	}
	pts := make([]mpwlVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := mpwlLerp3(p0, p1, t)
		// Smooth catenary-like sag peaking at t = 0.5.
		p.y -= sag * 4.0 * t * (1.0 - t)
		pts[i] = p
	}
	m.addTube(pts, radius, radialSegs)
}

func (m *mpwlSubmesh) addDanglingWire(p0, sway mpwlVec3, dropLen, radius float64, steps, radialSegs int) {
	if steps < 5 {
		steps = 5
	}
	pts := make([]mpwlVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := p0.y - dropLen*t
		if y < 0.06 {
			y = 0.06
		}
		curl := math.Sin(t*math.Pi*1.5) * 0.14 * dropLen
		pts[i] = mpwlV3(
			p0.x+sway.x*t+sway.z*curl*0.35,
			y,
			p0.z+sway.z*t-sway.x*curl*0.35,
		)
	}
	m.addTube(pts, radius, radialSegs)
}

type mpwlMaterials struct {
	structure   mpwlSubmesh
	insulator   mpwlSubmesh
	transformer mpwlSubmesh
	cable       mpwlSubmesh
	concrete    mpwlSubmesh
	warning     mpwlSubmesh
}

func (g *mpwlMaterials) allSubmeshes() []*mpwlSubmesh {
	return []*mpwlSubmesh{
		&g.structure,
		&g.insulator,
		&g.transformer,
		&g.cable,
		&g.concrete,
		&g.warning,
	}
}

func mpwlAddInsulatorString(g *mpwlMaterials, top mpwlVec3, length float64, discs int, radius float64) mpwlVec3 {
	if discs < 2 {
		discs = 2
	}
	bottom := mpwlV3(top.x, top.y-length, top.z)
	// Central steel suspension rod.
	g.structure.addCylinder(top, bottom, radius*0.20, radius*0.20, 8, true, true)
	step := length / float64(discs+1)
	discH := step * 0.56
	for i := 1; i <= discs; i++ {
		y := top.y - step*float64(i)
		p0 := mpwlV3(top.x, y-discH*0.5, top.z)
		p1 := mpwlV3(top.x, y+discH*0.5, top.z)
		g.insulator.addCylinder(p0, p1, radius, radius*0.68, 12, true, true)
	}
	return bottom
}

func mpwlAddPinInsulator(g *mpwlMaterials, base mpwlVec3, height, radius float64) mpwlVec3 {
	// Steel mounting pin.
	pinTop := mpwlV3(base.x, base.y+height*0.35, base.z)
	g.structure.addCylinder(base, pinTop, radius*0.26, radius*0.22, 8, true, true)
	// Two stacked ceramic skirts.
	mid := mpwlV3(base.x, base.y+height*0.66, base.z)
	top := mpwlV3(base.x, base.y+height, base.z)
	g.insulator.addCylinder(pinTop, mid, radius, radius*0.72, 10, true, true)
	g.insulator.addCylinder(mid, top, radius*0.78, radius*0.42, 10, true, true)
	return top
}

func mpwlAddTransformerDrum(g *mpwlMaterials, poleCenter mpwlVec3, poleRadius, sideSign, drumR, drumH float64) [2]mpwlVec3 {
	offset := poleRadius + drumR + 0.12
	cx := poleCenter.x + sideSign*offset
	cy := poleCenter.y
	cz := poleCenter.z

	bot := mpwlV3(cx, cy-drumH*0.5, cz)
	top := mpwlV3(cx, cy+drumH*0.5, cz)
	g.transformer.addCylinder(bot, top, drumR, drumR, 16, true, true)
	// Top and bottom rolled rims.
	g.transformer.addCylinder(
		mpwlV3(cx, cy+drumH*0.44, cz),
		mpwlV3(cx, cy+drumH*0.52, cz),
		drumR*1.06, drumR*1.06, 16, true, true,
	)
	g.transformer.addCylinder(
		mpwlV3(cx, cy-drumH*0.52, cz),
		mpwlV3(cx, cy-drumH*0.44, cz),
		drumR*1.05, drumR*1.05, 16, true, true,
	)
	// Side cooling fins.
	for _, dz := range []float64{-drumR * 0.55, 0, drumR * 0.55} {
		g.transformer.addBox(cx+sideSign*drumR*0.98, cy, cz+dz, 0.08, drumH*0.72, 0.035)
	}
	// Mounting brackets clamping drum to pole.
	for _, dy := range []float64{-drumH * 0.28, drumH * 0.28} {
		pPole := mpwlV3(poleCenter.x+sideSign*poleRadius*0.7, cy+dy, cz)
		pDrum := mpwlV3(cx-sideSign*drumR*0.85, cy+dy, cz)
		g.structure.addBeam(pPole, pDrum, 0.07, 0.07)
	}
	// Dual top ceramic high-voltage bushings.
	b0 := mpwlAddPinInsulator(g, mpwlV3(cx, cy+drumH*0.52, cz-drumR*0.38), 0.28, 0.055)
	b1 := mpwlAddPinInsulator(g, mpwlV3(cx, cy+drumH*0.52, cz+drumR*0.38), 0.28, 0.055)
	return [2]mpwlVec3{b0, b1}
}

func mpwlBuildPylon(g *mpwlMaterials, h float64, wires, transformer bool, rng *mpwlRNG) {
	baseHalf := h * 0.14
	waistHalf := h * 0.055
	topHalf := h * 0.026
	waistY := h * 0.60
	cageTopY := h * 0.93

	// Four concrete foundation pads at base corners.
	padW := math.Max(0.70, h*0.048)
	padH := math.Max(0.45, h*0.032)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			g.concrete.addBox(sx*baseHalf, padH*0.5, sz*baseHalf, padW, padH, padW)
		}
	}

	// Tower half-width profile function.
	halfAt := func(y float64) float64 {
		if y <= waistY {
			t := y / waistY
			// Concave inward taper characteristic of lattice transmission pylons.
			return baseHalf + (waistHalf-baseHalf)*math.Pow(t, 0.78)
		}
		t := (y - waistY) / (cageTopY - waistY)
		if t > 1 {
			t = 1
		}
		return waistHalf + (topHalf-waistHalf)*t
	}

	// Build vertical lattice bays.
	bays := 8
	legThick := math.Max(0.085, h*0.0068)
	braceThick := legThick * 0.56
	bayH := (cageTopY - padH*0.85) / float64(bays)

	for b := 0; b < bays; b++ {
		y0 := padH*0.85 + float64(b)*bayH
		y1 := y0 + bayH
		hw0 := halfAt(y0)
		hw1 := halfAt(y1)

		c0 := [4]mpwlVec3{
			mpwlV3(-hw0, y0, -hw0),
			mpwlV3(hw0, y0, -hw0),
			mpwlV3(hw0, y0, hw0),
			mpwlV3(-hw0, y0, hw0),
		}
		c1 := [4]mpwlVec3{
			mpwlV3(-hw1, y1, -hw1),
			mpwlV3(hw1, y1, -hw1),
			mpwlV3(hw1, y1, hw1),
			mpwlV3(-hw1, y1, hw1),
		}

		for i := 0; i < 4; i++ {
			next := (i + 1) % 4
			// Main corner legs.
			g.structure.addBeam(c0[i], c1[i], legThick, legThick)
			// Horizontal girt at top of bay.
			g.structure.addBeam(c1[i], c1[next], braceThick, braceThick)
			// X-bracing on each face.
			g.structure.addBeam(c0[i], c1[next], braceThick*0.85, braceThick*0.85)
			g.structure.addBeam(c0[next], c1[i], braceThick*0.85, braceThick*0.85)
		}
	}

	// Lightning-arrester spire pyramid at the peak.
	peak := mpwlV3(0, h, 0)
	topCorners := [4]mpwlVec3{
		mpwlV3(-topHalf, cageTopY, -topHalf),
		mpwlV3(topHalf, cageTopY, -topHalf),
		mpwlV3(topHalf, cageTopY, topHalf),
		mpwlV3(-topHalf, cageTopY, topHalf),
	}
	for i := 0; i < 4; i++ {
		g.structure.addBeam(topCorners[i], peak, legThick*0.82, legThick*0.82)
	}

	// Safety climbing warning band on lower legs around y = 2.2m (scaled with h).
	warnY := math.Min(2.4, h*0.16)
	warnHW := halfAt(warnY)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			g.warning.addBox(sx*warnHW, warnY, sz*warnHW, legThick*1.65, 0.42, legThick*1.65)
		}
	}

	// Optional base relay / telemetry cabinet on lower frame.
	if transformer {
		cabY := padH + 0.75
		cabHW := halfAt(cabY)
		g.transformer.addBox(0, cabY, cabHW*0.88, 0.72, 0.92, 0.44)
		g.structure.addBeam(mpwlV3(-cabHW, cabY, cabHW), mpwlV3(cabHW, cabY, cabHW), braceThick, braceThick)
	}

	// Three-tier tapered horizontal lattice crossarms with hanging disc insulator strings.
	armTiers := []struct {
		yFrac    float64
		spanFrac float64
	}{
		{0.62, 0.22},
		{0.76, 0.27},
		{0.89, 0.19},
	}

	insulLen := math.Max(0.75, h*0.062)
	insulRad := math.Max(0.10, h*0.0075)
	wireStubZ := h * 0.24
	wireSag := h * 0.032

	for _, tier := range armTiers {
		ay := h * tier.yFrac
		armDepth := h * 0.042
		hw := halfAt(ay)
		tipX := h * tier.spanFrac

		for _, sx := range []float64{-1, 1} {
			tip := mpwlV3(sx*tipX, ay, 0)
			rootTopL := mpwlV3(sx*hw, ay+armDepth, -hw)
			rootTopR := mpwlV3(sx*hw, ay+armDepth, hw)
			rootBotL := mpwlV3(sx*hw, ay-armDepth*0.35, -hw)
			rootBotR := mpwlV3(sx*hw, ay-armDepth*0.35, hw)

			g.structure.addBeam(rootTopL, tip, braceThick*1.15, braceThick*1.15)
			g.structure.addBeam(rootTopR, tip, braceThick*1.15, braceThick*1.15)
			g.structure.addBeam(rootBotL, tip, braceThick*1.15, braceThick*1.15)
			g.structure.addBeam(rootBotR, tip, braceThick*1.15, braceThick*1.15)

			// Mid-arm stiffener strut.
			midT := 0.48
			mTopL := mpwlLerp3(rootTopL, tip, midT)
			mTopR := mpwlLerp3(rootTopR, tip, midT)
			mBotL := mpwlLerp3(rootBotL, tip, midT)
			mBotR := mpwlLerp3(rootBotR, tip, midT)
			g.structure.addBeam(mTopL, mBotL, braceThick*0.75, braceThick*0.75)
			g.structure.addBeam(mTopR, mBotR, braceThick*0.75, braceThick*0.75)
			g.structure.addBeam(mTopL, mTopR, braceThick*0.75, braceThick*0.75)
			g.structure.addBeam(mBotL, mBotR, braceThick*0.75, braceThick*0.75)

			// Hanging ceramic disc insulator string at crossarm tip.
			insBot := mpwlAddInsulatorString(g, tip, insulLen, 6, insulRad)

			if wires {
				jitter := rng.rangeF(-0.04, 0.04)
				pFwd := mpwlV3(insBot.x, insBot.y-wireSag*0.35, wireStubZ+jitter)
				pBack := mpwlV3(insBot.x, insBot.y-wireSag*0.35, -wireStubZ+jitter)
				g.cable.addCatenaryWire(insBot, pFwd, wireSag, 0.028, 10, 6)
				g.cable.addCatenaryWire(insBot, pBack, wireSag, 0.028, 10, 6)
			}
		}
	}

	// Overhead shield wire from top spire peak.
	if wires {
		g.cable.addCatenaryWire(peak, mpwlV3(0, peak.y-wireSag*0.25, wireStubZ), wireSag*0.6, 0.018, 10, 5)
		g.cable.addCatenaryWire(peak, mpwlV3(0, peak.y-wireSag*0.25, -wireStubZ), wireSag*0.6, 0.018, 10, 5)
	}
}

func mpwlAddUtilityPoleUnit(
	g *mpwlMaterials,
	baseX, baseZ, h float64,
	withTransformer bool,
	withStubWires bool,
	withGuyWire bool,
	stubZ float64,
	rng *mpwlRNG,
) []mpwlVec3 {
	baseR := math.Max(0.14, h*0.018)
	topR := baseR * 0.66
	leanX := rng.rangeF(-0.04, 0.04)
	leanZ := rng.rangeF(-0.04, 0.04)

	pBot := mpwlV3(baseX, 0.0, baseZ)
	pTop := mpwlV3(baseX+leanX, h, baseZ+leanZ)

	// Concrete base collar / ground sleeve.
	g.concrete.addCylinder(mpwlV3(baseX, 0, baseZ), mpwlV3(baseX, 0.32, baseZ), baseR*1.45, baseR*1.32, 12, true, true)
	// Tapered main pole shaft.
	g.structure.addCylinder(pBot, pTop, baseR, topR, 14, true, true)

	poleAt := func(frac float64) (mpwlVec3, float64) {
		return mpwlLerp3(pBot, pTop, frac), baseR + (topR-baseR)*frac
	}

	// High-visibility safety warning band at ~1.7m.
	warnFrac := math.Min(0.24, 1.7/h)
	wPos, wRad := poleAt(warnFrac)
	g.warning.addCylinder(
		mpwlV3(wPos.x, wPos.y-0.22, wPos.z),
		mpwlV3(wPos.x, wPos.y+0.22, wPos.z),
		wRad*1.05, wRad*1.05, 14, false, false,
	)

	// Alternating steel climbing pegs along the pole.
	pegSteps := 10
	for i := 0; i < pegSteps; i++ {
		f := 0.26 + float64(i)*0.48/float64(pegSteps)
		pp, pr := poleAt(f)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		g.structure.addCylinder(
			mpwlV3(pp.x+side*pr*0.7, pp.y, pp.z),
			mpwlV3(pp.x+side*(pr+0.14), pp.y, pp.z),
			0.014, 0.014, 6, true, true,
		)
	}

	// Twin horizontal crossarms near the top with diagonal V-braces and ceramic pin insulators.
	armFracs := []float64{0.84, 0.94}
	armLen := math.Max(2.2, h*0.26)
	insulatorTips := make([]mpwlVec3, 0, 8)

	for _, af := range armFracs {
		ap, ar := poleAt(af)
		armZ := ap.z + ar + 0.06
		g.structure.addBox(ap.x, ap.y, armZ, armLen, 0.12, 0.10)

		// Diagonal V-braces connecting crossarm to pole below.
		braceAnchor, _ := poleAt(af - 0.075)
		for _, sx := range []float64{-1, 1} {
			g.structure.addBeam(
				mpwlV3(braceAnchor.x, braceAnchor.y, braceAnchor.z+ar*0.85),
				mpwlV3(ap.x+sx*armLen*0.28, ap.y-0.05, armZ),
				0.032, 0.032,
			)
		}

		// Four pin insulators across each crossarm.
		for _, xf := range []float64{-0.44, -0.18, 0.18, 0.44} {
			base := mpwlV3(ap.x+xf*armLen, ap.y+0.06, armZ)
			tip := mpwlAddPinInsulator(g, base, 0.22, 0.052)
			insulatorTips = append(insulatorTips, tip)
		}
	}

	// Optional pole-mounted cylindrical transformer drum + jumper leads.
	if withTransformer {
		tPos, tRad := poleAt(0.70)
		bushings := mpwlAddTransformerDrum(g, tPos, tRad, 1.0, 0.28, 0.84)
		if len(insulatorTips) >= 4 {
			g.cable.addCatenaryWire(bushings[0], insulatorTips[2], 0.14, 0.016, 8, 5)
			g.cable.addCatenaryWire(bushings[1], insulatorTips[3], 0.14, 0.016, 8, 5)
		}
	}

	// Optional sagging catenary stub lines along +/-Z.
	if withStubWires {
		for _, tip := range insulatorTips {
			sag := stubZ * 0.085
			g.cable.addCatenaryWire(tip, mpwlV3(tip.x, tip.y-sag*0.35, tip.z+stubZ), sag, 0.018, 10, 5)
			g.cable.addCatenaryWire(tip, mpwlV3(tip.x, tip.y-sag*0.35, tip.z-stubZ), sag, 0.018, 10, 5)
		}
	}

	// Optional angled guy-wire anchored to a concrete ground block.
	if withGuyWire {
		anchorX := baseX - h*0.26
		g.concrete.addBox(anchorX, 0.14, baseZ, 0.36, 0.28, 0.36)
		guyTop, _ := poleAt(0.78)
		g.cable.addCylinder(guyTop, mpwlV3(anchorX, 0.24, baseZ), 0.012, 0.012, 6, true, true)
	}

	return insulatorTips
}

func mpwlBuildWoodPole(g *mpwlMaterials, h float64, wires, transformer bool, rng *mpwlRNG) {
	mpwlAddUtilityPoleUnit(g, 0, 0, h, transformer, wires, wires, h*0.26, rng)
}

func mpwlBuildUrbanPole(g *mpwlMaterials, h float64, wires, transformer bool, rng *mpwlRNG) {
	baseR := math.Max(0.16, h*0.019)
	topR := baseR * 0.62

	// Sidewalk concrete plinth.
	g.concrete.addBox(0, 0.16, 0, baseR*3.4, 0.32, baseR*3.4)
	// Tapered octagonal/12-sided prestressed concrete pole.
	pBot := mpwlV3(0, 0.28, 0)
	pTop := mpwlV3(0, h, 0)
	g.structure.addCylinder(pBot, pTop, baseR, topR, 12, true, true)

	radAt := func(frac float64) float64 {
		return baseR + (topR-baseR)*frac
	}

	// Yellow/black safety warning band at eye level.
	warnY := math.Min(1.75, h*0.18)
	warnR := radAt(warnY / h)
	g.warning.addCylinder(mpwlV3(0, warnY-0.28, 0), mpwlV3(0, warnY+0.28, 0), warnR*1.04, warnR*1.04, 12, false, false)

	// Dense steel climbing bolts.
	for i := 0; i < 11; i++ {
		f := 0.24 + float64(i)*0.50/11.0
		y := h * f
		r := radAt(f)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		g.structure.addCylinder(mpwlV3(side*r*0.8, y, 0), mpwlV3(side*(r+0.13), y, 0), 0.013, 0.013, 6, true, true)
	}

	// Three-tier dense urban crossarms & secondary rack brackets.
	armSpecs := []struct {
		yFrac float64
		len   float64
	}{
		{0.78, h * 0.20},
		{0.86, h * 0.24},
		{0.94, h * 0.22},
	}
	insulatorTips := make([]mpwlVec3, 0, 12)
	for _, as := range armSpecs {
		ay := h * as.yFrac
		r := radAt(as.yFrac)
		armZ := r + 0.055
		g.structure.addBox(0, ay, armZ, as.len, 0.09, 0.09)
		for _, sx := range []float64{-1, 1} {
			g.structure.addBeam(mpwlV3(0, ay-0.55, r*0.85), mpwlV3(sx*as.len*0.32, ay-0.04, armZ), 0.028, 0.028)
		}
		for _, xf := range []float64{-0.44, -0.16, 0.16, 0.44} {
			tip := mpwlAddPinInsulator(g, mpwlV3(xf*as.len, ay+0.045, armZ), 0.20, 0.048)
			insulatorTips = append(insulatorTips, tip)
		}
	}

	// Dual pole-mounted transformers + lower telecommunications junction boxes.
	if transformer {
		ty := h * 0.67
		tr := radAt(0.67)
		bLeft := mpwlAddTransformerDrum(g, mpwlV3(0, ty, 0), tr, -1.0, 0.24, 0.76)
		bRight := mpwlAddTransformerDrum(g, mpwlV3(0, ty, 0), tr, 1.0, 0.24, 0.76)
		if wires && len(insulatorTips) >= 4 {
			g.cable.addCatenaryWire(bLeft[0], insulatorTips[0], 0.14, 0.014, 8, 5)
			g.cable.addCatenaryWire(bRight[0], insulatorTips[3], 0.14, 0.014, 8, 5)
		}

		// Two telecom/power junction boxes lower on the pole.
		j1Y := h * 0.43
		j1R := radAt(0.43)
		g.transformer.addBox(0, j1Y, -(j1R + 0.14), 0.34, 0.48, 0.22)
		j2Y := h * 0.51
		j2R := radAt(0.51)
		g.transformer.addBox(-(j2R + 0.13), j2Y, 0, 0.20, 0.36, 0.28)
	}

	// Curved cantilever streetlamp bracket with cobra-head fixture.
	lampY := h * 0.60
	lampR := radAt(0.60)
	armPts := []mpwlVec3{
		mpwlV3(0, lampY, lampR*0.85),
		mpwlV3(0, lampY+0.25, lampR+0.60),
		mpwlV3(0, lampY+0.42, lampR+1.35),
		mpwlV3(0, lampY+0.46, lampR+1.85),
	}
	g.structure.addTube(armPts, 0.032, 8)
	fixturePos := armPts[len(armPts)-1]
	g.transformer.addBox(fixturePos.x, fixturePos.y+0.02, fixturePos.z+0.12, 0.24, 0.10, 0.48)
	g.warning.addBox(fixturePos.x, fixturePos.y-0.04, fixturePos.z+0.14, 0.18, 0.04, 0.34)

	// Coiled fiber-optic service loops at mid-height.
	coilY := h * 0.55
	coilR := radAt(0.55)
	g.cable.addTorus(mpwlV3(coilR+0.24, coilY, 0.06), mpwlV3(0, 0, 1), 0.22, 0.024, 18, 6)
	g.cable.addTorus(mpwlV3(coilR+0.24, coilY, -0.04), mpwlV3(0, 0, 1), 0.20, 0.022, 18, 6)

	// Dense overhead power and telecom cables.
	if wires {
		stubZ := h * 0.25
		for i, tip := range insulatorTips {
			sag := stubZ * (0.075 + 0.01*float64(i%3))
			jitter := rng.rangeF(-0.03, 0.03)
			g.cable.addCatenaryWire(tip, mpwlV3(tip.x, tip.y-sag*0.35, tip.z+stubZ+jitter), sag, 0.016, 10, 5)
			g.cable.addCatenaryWire(tip, mpwlV3(tip.x, tip.y-sag*0.35, tip.z-stubZ+jitter), sag, 0.016, 10, 5)
		}
		// Lower bundled telecom messenger cable.
		tcP := mpwlV3(coilR+0.06, coilY+0.18, 0)
		g.cable.addCatenaryWire(tcP, mpwlV3(tcP.x, tcP.y-0.25, stubZ), 0.24, 0.026, 10, 6)
		g.cable.addCatenaryWire(tcP, mpwlV3(tcP.x, tcP.y-0.25, -stubZ), 0.24, 0.026, 10, 6)
	}
}

func mpwlBuildHFrame(g *mpwlMaterials, h float64, wires, transformer bool, rng *mpwlRNG) {
	halfSpan := h * 0.17
	baseR := math.Max(0.18, h*0.016)
	topR := baseR * 0.72

	// Twin concrete footings and vertical columns.
	for _, sx := range []float64{-1, 1} {
		px := sx * halfSpan
		g.concrete.addBox(px, 0.22, 0, baseR*3.6, 0.44, baseR*3.6)
		g.structure.addCylinder(mpwlV3(px, 0.20, 0), mpwlV3(px, h, 0), baseR, topR, 14, true, true)
		// Safety warning band on each leg.
		wy := math.Min(1.9, h*0.16)
		wr := baseR + (topR-baseR)*(wy/h)
		g.warning.addCylinder(mpwlV3(px, wy-0.24, 0), mpwlV3(px, wy+0.24, 0), wr*1.05, wr*1.05, 14, false, false)
	}

	// Main heavy double-plank horizontal crossarm extending beyond both columns.
	armY := h * 0.85
	armLen := halfSpan * 3.35
	for _, sz := range []float64{-1, 1} {
		g.structure.addBox(0, armY, sz*(topR+0.08), armLen, 0.24, 0.11)
	}

	// Upper shield-wire beam.
	topBeamY := h * 0.96
	g.structure.addBox(0, topBeamY, 0, halfSpan*2.35, 0.14, 0.14)

	// X-bracing between the two poles at mid-upper height.
	xBotY := h * 0.56
	xTopY := h * 0.80
	g.structure.addBeam(mpwlV3(-halfSpan, xBotY, 0), mpwlV3(halfSpan, xTopY, 0), 0.11, 0.11)
	g.structure.addBeam(mpwlV3(halfSpan, xBotY, 0), mpwlV3(-halfSpan, xTopY, 0), 0.11, 0.11)
	g.structure.addBeam(mpwlV3(-halfSpan, xBotY, 0), mpwlV3(halfSpan, xBotY, 0), 0.10, 0.10)

	// Knee braces supporting the outer crossarm cantilevers.
	for _, sx := range []float64{-1, 1} {
		g.structure.addBeam(
			mpwlV3(sx*halfSpan, h*0.74, 0),
			mpwlV3(sx*armLen*0.42, armY-0.08, 0),
			0.09, 0.09,
		)
	}

	// Optional auxiliary transformer drum on right pole.
	if transformer {
		ty := h * 0.62
		tr := baseR + (topR-baseR)*0.62
		mpwlAddTransformerDrum(g, mpwlV3(halfSpan, ty, 0), tr, 1.0, 0.28, 0.88)
	}

	// Three hanging suspension insulator strings (left outer, center, right outer).
	insulLen := math.Max(0.85, h*0.072)
	insulRad := math.Max(0.10, h*0.0085)
	phaseXs := []float64{-armLen * 0.45, 0, armLen * 0.45}
	stubZ := h * 0.25
	sag := h * 0.036

	for _, px := range phaseXs {
		bot := mpwlAddInsulatorString(g, mpwlV3(px, armY-0.12, 0), insulLen, 6, insulRad)
		if wires {
			jitter := rng.rangeF(-0.04, 0.04)
			g.cable.addCatenaryWire(bot, mpwlV3(bot.x, bot.y-sag*0.35, stubZ+jitter), sag, 0.026, 10, 6)
			g.cable.addCatenaryWire(bot, mpwlV3(bot.x, bot.y-sag*0.35, -stubZ+jitter), sag, 0.026, 10, 6)
		}
	}

	// Twin overhead ground wires atop the two columns.
	if wires {
		for _, sx := range []float64{-1, 1} {
			p := mpwlV3(sx*halfSpan, topBeamY+0.08, 0)
			g.cable.addCatenaryWire(p, mpwlV3(p.x, p.y-sag*0.25, stubZ), sag*0.65, 0.016, 10, 5)
			g.cable.addCatenaryWire(p, mpwlV3(p.x, p.y-sag*0.25, -stubZ), sag*0.65, 0.016, 10, 5)
		}
	}
}

func mpwlBuildSpan(g *mpwlMaterials, h float64, wires, transformer bool, rng *mpwlRNG) {
	spanHalf := h * 0.72
	tipsA := mpwlAddUtilityPoleUnit(g, 0, -spanHalf, h, transformer, false, false, 0, rng)
	tipsB := mpwlAddUtilityPoleUnit(g, 0, spanHalf, h, false, false, false, 0, rng)

	if wires {
		spanLen := spanHalf * 2.0
		sag := spanLen * 0.075
		count := len(tipsA)
		if len(tipsB) < count {
			count = len(tipsB)
		}
		for i := 0; i < count; i++ {
			g.cable.addCatenaryWire(tipsA[i], tipsB[i], sag, 0.018, 16, 6)
		}
		// Lower telecom messenger line spanning between the two poles.
		msgY := h * 0.62
		g.cable.addCatenaryWire(
			mpwlV3(0.18, msgY, -spanHalf),
			mpwlV3(0.18, msgY, spanHalf),
			sag*0.85, 0.022, 14, 5,
		)
	}
}

func mpwlBuildDamagedPole(g *mpwlMaterials, h float64, wires, transformer bool, rng *mpwlRNG) {
	baseR := math.Max(0.15, h*0.019)
	midR := baseR * 0.80
	topR := baseR * 0.62

	// Heaved, cracked concrete footing chunks at the base.
	g.concrete.addBox(0, 0.16, 0, baseR*3.4, 0.32, baseR*3.2)
	g.concrete.addBox(baseR*1.6, 0.09, baseR*0.9, 0.34, 0.18, 0.28)
	g.concrete.addBox(-baseR*1.5, 0.08, -baseR*0.8, 0.30, 0.16, 0.26)

	// Leaning lower pole stump up to fracture point (~52% height).
	breakY := h * 0.52
	pBase := mpwlV3(0, 0.10, 0)
	pBreak := mpwlV3(h*0.12, breakY, h*0.04)
	g.structure.addCylinder(pBase, pBreak, baseR, midR, 14, true, true)

	// Safety warning band tilted along the lower stump.
	w0 := mpwlLerp3(pBase, pBreak, 0.32)
	w1 := mpwlLerp3(pBase, pBreak, 0.42)
	wR := baseR + (midR-baseR)*0.37
	g.warning.addCylinder(w0, w1, wR*1.06, wR*1.06, 14, false, false)

	// Splintered wood shards protruding around the fracture joint.
	for i := 0; i < 5; i++ {
		ang := 2.0*math.Pi*float64(i)/5.0 + rng.rangeF(-0.2, 0.2)
		dir := mpwlV3(math.Cos(ang), 0.7+rng.rangeF(0, 0.4), math.Sin(ang)).norm()
		s0 := pBreak.add(mpwlV3(math.Cos(ang)*midR*0.65, -0.10, math.Sin(ang)*midR*0.65))
		s1 := s0.add(dir.scale(0.32 + rng.rangeF(0, 0.22)))
		g.structure.addCylinder(s0, s1, 0.032, 0.008, 6, true, true)
	}

	// Snapped upper section bent sharply away from the vertical.
	pTop := mpwlV3(pBreak.x+h*0.36, h*0.84, pBreak.z+h*0.10)
	g.structure.addCylinder(pBreak, pTop, midR*0.92, topR, 14, true, true)

	// Skewed crossarm hanging crookedly near the snapped top.
	armCenter := mpwlLerp3(pBreak, pTop, 0.84)
	armLen := math.Max(2.2, h*0.26)
	armDir := mpwlV3(0.86, -0.46, 0.21).norm()
	armA := armCenter.sub(armDir.scale(armLen * 0.5))
	armB := armCenter.add(armDir.scale(armLen * 0.5))
	g.structure.addBeam(armA, armB, 0.12, 0.11)

	// Insulators mounted along the skewed crossarm.
	insulatorTips := make([]mpwlVec3, 0, 4)
	for _, t := range []float64{0.10, 0.34, 0.66, 0.90} {
		p := mpwlLerp3(armA, armB, t)
		tip := mpwlAddPinInsulator(g, mpwlV3(p.x, p.y+0.05, p.z), 0.20, 0.048)
		insulatorTips = append(insulatorTips, tip)
	}

	// Crooked/dislodged pole-mounted transformer drum hanging askew.
	if transformer {
		tAnchor := mpwlLerp3(pBreak, pTop, 0.44)
		tPos := tAnchor.add(mpwlV3(0.42, -0.22, 0.14))
		tAxis := mpwlV3(0.32, 0.92, 0.22).norm()
		g.transformer.addCylinder(
			tPos.sub(tAxis.scale(0.40)),
			tPos.add(tAxis.scale(0.40)),
			0.26, 0.26, 14, true, true,
		)
		// Single remaining bent hanger strap.
		g.structure.addBeam(tAnchor, tPos.add(tAxis.scale(0.28)), 0.05, 0.05)
	}

	// Dangling severed cables draping down toward the ground.
	if wires {
		for i, tip := range insulatorTips {
			drop := (tip.y - 0.18) * rng.rangeF(0.62, 0.92)
			sway := mpwlV3(
				rng.rangeF(-0.45, 0.65),
				0,
				(float64(i%2)*2.0-1.0)*rng.rangeF(0.35, 0.85),
			)
			g.cable.addDanglingWire(tip, sway, drop, 0.018, 12, 5)
		}
	}
}

func mpwlStructureMaterial(finish string) scenemodel.Material {
	switch finish {
	case "galvanized":
		return scenemodel.Material{
			Name:      "powerline_structure",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.68, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.82,
		}
	case "concrete":
		return scenemodel.Material{
			Name:      "powerline_structure",
			BaseColor: math3d.Vec4{X: 0.58, Y: 0.57, Z: 0.54, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.02,
		}
	case "rusted":
		return scenemodel.Material{
			Name:      "powerline_structure",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.24, Z: 0.16, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.55,
		}
	default: // "wood"
		return scenemodel.Material{
			Name:      "powerline_structure",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.19, Z: 0.14, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.04,
		}
	}
}

func mpwlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mpwlBuildScene(opts mpwlOptions) (*scenemodel.Built, mpwlReport, error) {
	spec, ok := mpwlPresetSpecFor(opts.Preset)
	if !ok {
		return nil, mpwlReport{}, fmt.Errorf("gen mesh powerline: unknown style %q", opts.Preset)
	}
	h := opts.TowerHeight
	if h <= 0 {
		h = spec.defaultHeight
	}
	finish := opts.Finish
	if finish == "" {
		finish = spec.defaultFinish
	}
	scale := opts.Scale
	if scale <= 0 {
		scale = 1.0
	}

	rng := mpwlNewRNG(opts.Seed)
	var geom mpwlMaterials

	switch opts.Preset {
	case "pylon":
		mpwlBuildPylon(&geom, h, opts.Wires, opts.Transformer, rng)
	case "woodpole":
		mpwlBuildWoodPole(&geom, h, opts.Wires, opts.Transformer, rng)
	case "urban":
		mpwlBuildUrbanPole(&geom, h, opts.Wires, opts.Transformer, rng)
	case "hframe":
		mpwlBuildHFrame(&geom, h, opts.Wires, opts.Transformer, rng)
	case "span":
		mpwlBuildSpan(&geom, h, opts.Wires, opts.Transformer, rng)
	case "damaged":
		mpwlBuildDamagedPole(&geom, h, opts.Wires, opts.Transformer, rng)
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range geom.allSubmeshes() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mpwlReport{}, fmt.Errorf("gen mesh powerline: generated empty geometry for style %q", opts.Preset)
	}

	for _, sm := range geom.allSubmeshes() {
		for i := range sm.positions {
			sm.positions[i].X = float32(float64(sm.positions[i].X) * scale)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) - minY) * scale)
			sm.positions[i].Z = float32(float64(sm.positions[i].Z) * scale)
		}
	}

	type mpwlSlot struct {
		name string
		mesh *mpwlSubmesh
		mat  scenemodel.Material
	}

	slots := []mpwlSlot{
		{
			name: "powerline_structure",
			mesh: &geom.structure,
			mat:  mpwlStructureMaterial(finish),
		},
		{
			name: "powerline_insulator",
			mesh: &geom.insulator,
			mat: scenemodel.Material{
				Name:      "powerline_insulator",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.84, Z: 0.78, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.05,
			},
		},
		{
			name: "powerline_transformer",
			mesh: &geom.transformer,
			mat: scenemodel.Material{
				Name:      "powerline_transformer",
				BaseColor: math3d.Vec4{X: 0.46, Y: 0.49, Z: 0.52, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.62,
			},
		},
		{
			name: "powerline_cable",
			mesh: &geom.cable,
			mat: scenemodel.Material{
				Name:      "powerline_cable",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.65,
				Metallic:  0.18,
			},
		},
		{
			name: "powerline_concrete",
			mesh: &geom.concrete,
			mat: scenemodel.Material{
				Name:      "powerline_concrete",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.53, Z: 0.50, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			name: "powerline_warning",
			mesh: &geom.warning,
			mat: scenemodel.Material{
				Name:      "powerline_warning",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.74, Z: 0.12, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.08,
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
				Indices:   sl.mesh.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		nextID++

		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sl.mesh.indices) / 3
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("powerline")
	if err := root.AddChild(node); err != nil {
		return nil, mpwlReport{}, fmt.Errorf("gen mesh powerline: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"powerline": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "powerline",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mpwlReport{
		Preset:      opts.Preset,
		Finish:      finish,
		Scale:       scale,
		TowerHeight: h * scale,
		Wires:       opts.Wires,
		Transformer: opts.Transformer,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mpwlCleanVec3(bMin),
		BoundsMax:   mpwlCleanVec3(bMax),
	}
	return built, rep, nil
}
