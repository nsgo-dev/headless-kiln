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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

// macmpCommand builds the horizontal, belt-vertical and trailer styles of kiln gen mesh compressor, the models kiln gen mesh aircompressor made before it was merged into compressor.
var macmpCommand = &clikit.Command{
	Name:   "meshcompressor",
	Define: macmpDefine,
}

const (
	macmpDefaultStyle = "horizontal"
	macmpDefaultHose  = true
	macmpDefaultSeed  = int64(42)

	// Reference design envelopes (metres) per compressor archetype.
	macmpHorizRefLength = 1.15
	macmpHorizRefWidth  = 0.56
	macmpHorizRefHeight = 0.86

	macmpVertRefLength = 0.78
	macmpVertRefWidth  = 0.74
	macmpVertRefHeight = 1.78

	macmpTrailerRefLength = 3.10
	macmpTrailerRefWidth  = 1.52
	macmpTrailerRefHeight = 1.48
)

type macmpOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Hose     bool
	Material string
	Seed     int64
}

type macmpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Hose      bool       `json:"hose"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type macmpResult struct {
	clikit.Result
	macmpReport
}

func macmpDefaultOptions() macmpOptions {
	return macmpOptions{
		Style: macmpDefaultStyle,
		Hose:  macmpDefaultHose,
		Seed:  macmpDefaultSeed,
	}
}

func macmpRefDims(style string) (length, width, height float64) {
	switch style {
	case "vertical":
		return macmpVertRefLength, macmpVertRefWidth, macmpVertRefHeight
	case "trailer":
		return macmpTrailerRefLength, macmpTrailerRefWidth, macmpTrailerRefHeight
	default:
		return macmpHorizRefLength, macmpHorizRefWidth, macmpHorizRefHeight
	}
}

func macmpDefaultMaterialForStyle(style string) string {
	switch style {
	case "vertical":
		return "blue"
	case "trailer":
		return "yellow"
	default:
		return "red"
	}
}

func macmpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := macmpDefaultOptions()
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		hose     bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "compressor `style`: horizontal, vertical, or trailer")
	fs.Float64Var(&length, "length", 0, "overall compressor length in `metres` (0 uses style default)")
	fs.Float64Var(&width, "width", 0, "overall compressor width in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall compressor height in `metres` (0 uses style default)")
	fs.BoolVar(&hose, "hose", defaults.Hose, "include coiled orange pneumatic air hose attached to coupler")
	fs.StringVar(&material, "material", "", "tank finish `preset`: red, blue, yellow, green, or weathered (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for gauge needles and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh compressor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh compressor needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "horizontal", "vertical", "trailer":
		default:
			return clikit.Usagef("-style must be horizontal, vertical, or trailer, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" {
			switch material {
			case "red", "blue", "yellow", "green", "weathered":
			default:
				return clikit.Usagef("-material must be red, blue, yellow, green, or weathered, got %q", material)
			}
		}

		opts := macmpOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Hose:     hose,
			Material: material,
			Seed:     seed,
		}

		rep, err := macmpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := macmpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcompressor"},
			macmpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, %.2fx%.2fx%.2fm, hose=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Hose,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// macmpRNG is a deterministic SplitMix64 PRNG for gauge needles and minor detail variation.
type macmpRNG struct {
	state uint64
}

func macmpNewRNG(seed int64) *macmpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &macmpRNG{state: s}
}

func (r *macmpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *macmpRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *macmpRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type macmpVec3 struct {
	x, y, z float64
}

func macmpV(x, y, z float64) macmpVec3 { return macmpVec3{x: x, y: y, z: z} }

func (v macmpVec3) add(o macmpVec3) macmpVec3 { return macmpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v macmpVec3) sub(o macmpVec3) macmpVec3 { return macmpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v macmpVec3) scale(s float64) macmpVec3 { return macmpVec3{v.x * s, v.y * s, v.z * s} }
func (v macmpVec3) dot(o macmpVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v macmpVec3) cross(o macmpVec3) macmpVec3 {
	return macmpVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v macmpVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v macmpVec3) norm() macmpVec3 {
	l := v.length()
	if l < 1e-12 {
		return macmpVec3{0, 1, 0}
	}
	return macmpVec3{v.x / l, v.y / l, v.z / l}
}

type macmpMat3 struct {
	c0, c1, c2 macmpVec3
}

func macmpMatIdentity() macmpMat3 {
	return macmpMat3{
		c0: macmpV(1, 0, 0),
		c1: macmpV(0, 1, 0),
		c2: macmpV(0, 0, 1),
	}
}

func macmpMatRotX(rad float64) macmpMat3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return macmpMat3{
		c0: macmpV(1, 0, 0),
		c1: macmpV(0, c, s),
		c2: macmpV(0, -s, c),
	}
}

func macmpMatRotY(rad float64) macmpMat3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return macmpMat3{
		c0: macmpV(c, 0, -s),
		c1: macmpV(0, 1, 0),
		c2: macmpV(s, 0, c),
	}
}

func macmpMatRotZ(rad float64) macmpMat3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return macmpMat3{
		c0: macmpV(c, s, 0),
		c1: macmpV(-s, c, 0),
		c2: macmpV(0, 0, 1),
	}
}

func (m macmpMat3) mulVec(v macmpVec3) macmpVec3 {
	return macmpVec3{
		x: m.c0.x*v.x + m.c1.x*v.y + m.c2.x*v.z,
		y: m.c0.y*v.x + m.c1.y*v.y + m.c2.y*v.z,
		z: m.c0.z*v.x + m.c1.z*v.y + m.c2.z*v.z,
	}
}

func (m macmpMat3) mulMat(o macmpMat3) macmpMat3 {
	return macmpMat3{
		c0: m.mulVec(o.c0),
		c1: m.mulVec(o.c1),
		c2: m.mulVec(o.c2),
	}
}

func macmpBasisFromAxis(axis macmpVec3) (right, up, fwd macmpVec3) {
	up = axis.norm()
	ref := macmpV(0, 1, 0)
	if math.Abs(up.dot(ref)) > 0.95 {
		ref = macmpV(1, 0, 0)
	}
	right = ref.cross(up).norm()
	fwd = up.cross(right).norm()
	return right, up, fwd
}

type macmpMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *macmpMesh) addVertex(p, n macmpVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *macmpMesh) addQuad(p0, p1, p2, p3, n macmpVec3) {
	nn := n.norm()
	i0 := m.addVertex(p0, nn, 0, 0)
	i1 := m.addVertex(p1, nn, 1, 0)
	i2 := m.addVertex(p2, nn, 1, 1)
	i3 := m.addVertex(p3, nn, 0, 1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *macmpMesh) addBox(center, size macmpVec3) {
	m.addOrientedBox(center, size, macmpMatIdentity())
}

func (m *macmpMesh) addOrientedBox(center, size macmpVec3, rot macmpMat3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	xf := func(x, y, z float64) macmpVec3 {
		return center.add(rot.mulVec(macmpV(x, y, z)))
	}
	nf := func(x, y, z float64) macmpVec3 {
		return rot.mulVec(macmpV(x, y, z)).norm()
	}
	// +X
	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0))
	// -X
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0))
	// +Y
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0))
	// -Y
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0))
	// +Z
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1))
	// -Z
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1))
}

func (m *macmpMesh) addCylinder(p0, p1 macmpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	h := axis.length()
	if h < 1e-7 || segs < 3 {
		return
	}
	right, up, fwd := macmpBasisFromAxis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := right.scale(ca).add(fwd.scale(sa))
		normal := radial.add(up.scale(slope)).norm()
		v0 := p0.add(radial.scale(r0))
		v1 := p1.add(radial.scale(r1))
		ring0[i] = m.addVertex(v0, normal, u, 0)
		ring1[i] = m.addVertex(v1, normal, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices, ring0[i], ring0[i+1], ring1[i+1])
		m.indices = append(m.indices, ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		nDown := up.scale(-1)
		cIdx := m.addVertex(p0, nDown, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.scale(ca).add(fwd.scale(sa))
			capVerts[i] = m.addVertex(p0.add(radial.scale(r0)), nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		nUp := up
		cIdx := m.addVertex(p1, nUp, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.scale(ca).add(fwd.scale(sa))
			capVerts[i] = m.addVertex(p1.add(radial.scale(r1)), nUp, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

// addCapsule builds a pressure-vessel cylinder between p0 and p1 with hemispherical end domes.
func (m *macmpMesh) addCapsule(p0, p1 macmpVec3, radius float64, segs, hemiRings int) {
	if radius <= 1e-7 || segs < 6 || hemiRings < 2 {
		return
	}
	axis := p1.sub(p0)
	h := axis.length()
	if h < 1e-7 {
		m.addSphere(p0, radius, segs, hemiRings*2)
		return
	}
	right, up, fwd := macmpBasisFromAxis(axis)

	// Cylindrical barrel.
	m.addCylinder(p0, p1, radius, radius, segs, false, false)

	// Bottom hemisphere centered at p0 extending along -up.
	m.addHemisphere(p0, right, up.scale(-1), fwd.scale(-1), radius, segs, hemiRings)
	// Top hemisphere centered at p1 extending along +up.
	m.addHemisphere(p1, right, up, fwd, radius, segs, hemiRings)
}

func (m *macmpMesh) addHemisphere(center, right, pole, fwd macmpVec3, radius float64, segs, rings int) {
	prevRing := make([]uint32, segs+1)
	currRing := make([]uint32, segs+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi * 0.5
		cp, sp := math.Cos(phi), math.Sin(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := right.scale(ca * cp).add(fwd.scale(sa * cp)).add(pole.scale(sp))
			p := center.add(dir.scale(radius))
			currRing[i] = m.addVertex(p, dir, u, v)
		}
		if r > 0 {
			for i := 0; i < segs; i++ {
				m.indices = append(m.indices, prevRing[i], prevRing[i+1], currRing[i+1])
				m.indices = append(m.indices, prevRing[i], currRing[i+1], currRing[i])
			}
		}
		copy(prevRing, currRing)
	}
}

func (m *macmpMesh) addSphere(center macmpVec3, radius float64, segs, rings int) {
	if radius <= 1e-7 || segs < 6 || rings < 4 {
		return
	}
	prevRing := make([]uint32, segs+1)
	currRing := make([]uint32, segs+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := macmpV(ca*cp, sp, sa*cp)
			currRing[i] = m.addVertex(center.add(dir.scale(radius)), dir, u, v)
		}
		if r > 0 {
			for i := 0; i < segs; i++ {
				m.indices = append(m.indices, prevRing[i], prevRing[i+1], currRing[i+1])
				m.indices = append(m.indices, prevRing[i], currRing[i+1], currRing[i])
			}
		}
		copy(prevRing, currRing)
	}
}

func (m *macmpMesh) addTorus(center, axis macmpVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	right, up, fwd := macmpBasisFromAxis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := right.scale(ct).add(fwd.scale(st))
		ringCenter := center.add(radial.scale(majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radial.scale(cp).add(up.scale(sp)).norm()
			p := ringCenter.add(n.scale(minorR))
			grid[i][j] = m.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

// addTubePath sweeps a circular cross-section along pts using parallel-transport frames.
func (m *macmpMesh) addTubePath(pts []macmpVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 1e-7 || segs < 4 {
		return
	}
	// Filter near-duplicate consecutive points.
	clean := make([]macmpVec3, 0, len(pts))
	clean = append(clean, pts[0])
	for i := 1; i < len(pts); i++ {
		if pts[i].sub(clean[len(clean)-1]).length() > 1e-6 {
			clean = append(clean, pts[i])
		}
	}
	if len(clean) < 2 {
		return
	}
	nPts := len(clean)
	tangents := make([]macmpVec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = clean[1].sub(clean[0]).norm()
		case i == nPts-1:
			tangents[i] = clean[nPts-1].sub(clean[nPts-2]).norm()
		default:
			t := clean[i+1].sub(clean[i-1])
			if t.length() < 1e-7 {
				t = clean[i].sub(clean[i-1])
			}
			tangents[i] = t.norm()
		}
	}

	normals := make([]macmpVec3, nPts)
	binormals := make([]macmpVec3, nPts)
	ref := macmpV(0, 1, 0)
	if math.Abs(tangents[0].dot(ref)) > 0.92 {
		ref = macmpV(1, 0, 0)
	}
	normals[0] = ref.cross(tangents[0]).norm()
	binormals[0] = tangents[0].cross(normals[0]).norm()

	for i := 1; i < nPts; i++ {
		prevN := normals[i-1]
		proj := prevN.sub(tangents[i].scale(prevN.dot(tangents[i])))
		if proj.length() < 1e-6 {
			r, _, _ := macmpBasisFromAxis(tangents[i])
			normals[i] = r
		} else {
			normals[i] = proj.norm()
		}
		binormals[i] = tangents[i].cross(normals[i]).norm()
	}

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		vCoord := float64(i) / float64(nPts-1)
		rings[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := normals[i].scale(ca).add(binormals[i].scale(sa)).norm()
			p := clean[i].add(n.scale(radius))
			rings[i][j] = m.addVertex(p, n, uCoord, vCoord)
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}

	if capEnds {
		// Start cap.
		nStart := tangents[0].scale(-1)
		c0 := m.addVertex(clean[0], nStart, 0.5, 0.5)
		cap0 := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := normals[0].scale(ca).add(binormals[0].scale(sa))
			cap0[j] = m.addVertex(clean[0].add(off.scale(radius)), nStart, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.indices = append(m.indices, c0, cap0[j+1], cap0[j])
		}
		// End cap.
		last := nPts - 1
		nEnd := tangents[last]
		c1 := m.addVertex(clean[last], nEnd, 0.5, 0.5)
		cap1 := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := normals[last].scale(ca).add(binormals[last].scale(sa))
			cap1[j] = m.addVertex(clean[last].add(off.scale(radius)), nEnd, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.indices = append(m.indices, c1, cap1[j], cap1[j+1])
		}
	}
}

type macmpBuckets struct {
	tankPaint  *macmpMesh
	darkSteel  *macmpMesh
	finnedIron *macmpMesh
	chrome     *macmpMesh
	brass      *macmpMesh
	gaugeFace  *macmpMesh
	glass      *macmpMesh
	rubber     *macmpMesh
	hoseOrange *macmpMesh
	wireGuard  *macmpMesh
	accent     *macmpMesh
}

func macmpNewBuckets() *macmpBuckets {
	return &macmpBuckets{
		tankPaint:  &macmpMesh{},
		darkSteel:  &macmpMesh{},
		finnedIron: &macmpMesh{},
		chrome:     &macmpMesh{},
		brass:      &macmpMesh{},
		gaugeFace:  &macmpMesh{},
		glass:      &macmpMesh{},
		rubber:     &macmpMesh{},
		hoseOrange: &macmpMesh{},
		wireGuard:  &macmpMesh{},
		accent:     &macmpMesh{},
	}
}

func (b *macmpBuckets) all() []*macmpMesh {
	return []*macmpMesh{
		b.tankPaint,
		b.darkSteel,
		b.finnedIron,
		b.chrome,
		b.brass,
		b.gaugeFace,
		b.glass,
		b.rubber,
		b.hoseOrange,
		b.wireGuard,
		b.accent,
	}
}

type macmpMaterials struct {
	tankPaint  scenemodel.Material
	darkSteel  scenemodel.Material
	finnedIron scenemodel.Material
	chrome     scenemodel.Material
	brass      scenemodel.Material
	gaugeFace  scenemodel.Material
	glass      scenemodel.Material
	rubber     scenemodel.Material
	hoseOrange scenemodel.Material
	wireGuard  scenemodel.Material
	accent     scenemodel.Material
}

func macmpBuildMaterials(preset string) macmpMaterials {
	var tankColor math3d.Vec4
	tankRough := float32(0.34)
	tankMetal := float32(0.28)
	tankName := "aircompressor_tank_" + preset

	switch preset {
	case "blue":
		tankColor = math3d.Vec4{X: 0.11, Y: 0.28, Z: 0.56, W: 1.0}
	case "yellow":
		tankColor = math3d.Vec4{X: 0.86, Y: 0.62, Z: 0.08, W: 1.0}
		tankRough = 0.38
	case "green":
		tankColor = math3d.Vec4{X: 0.16, Y: 0.36, Z: 0.22, W: 1.0}
		tankRough = 0.42
	case "weathered":
		tankColor = math3d.Vec4{X: 0.48, Y: 0.21, Z: 0.14, W: 1.0}
		tankRough = 0.78
		tankMetal = 0.18
	default: // red
		tankColor = math3d.Vec4{X: 0.72, Y: 0.11, Z: 0.10, W: 1.0}
	}

	return macmpMaterials{
		tankPaint: scenemodel.Material{
			Name:      tankName,
			BaseColor: tankColor,
			Roughness: tankRough,
			Metallic:  tankMetal,
		},
		darkSteel: scenemodel.Material{
			Name:      "aircompressor_dark_steel",
			BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0},
			Roughness: 0.52,
			Metallic:  0.78,
		},
		finnedIron: scenemodel.Material{
			Name:      "aircompressor_finned_cast",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.49, W: 1.0},
			Roughness: 0.48,
			Metallic:  0.82,
		},
		chrome: scenemodel.Material{
			Name:      "aircompressor_chrome_steel",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.86, W: 1.0},
			Roughness: 0.20,
			Metallic:  0.94,
		},
		brass: scenemodel.Material{
			Name:      "aircompressor_brass_fittings",
			BaseColor: math3d.Vec4{X: 0.80, Y: 0.63, Z: 0.24, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.88,
		},
		gaugeFace: scenemodel.Material{
			Name:      "aircompressor_gauge_dial",
			BaseColor: math3d.Vec4{X: 0.93, Y: 0.92, Z: 0.87, W: 1.0},
			Roughness: 0.65,
			Metallic:  0.02,
		},
		glass: scenemodel.Material{
			Name:      "aircompressor_gauge_glass",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.86, Z: 0.90, W: 0.38},
			Roughness: 0.08,
			Metallic:  0.05,
		},
		rubber: scenemodel.Material{
			Name:      "aircompressor_rubber",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.02,
		},
		hoseOrange: scenemodel.Material{
			Name:      "aircompressor_hose_orange",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.36, Z: 0.06, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.04,
		},
		wireGuard: scenemodel.Material{
			Name:      "aircompressor_wire_guard",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1.0},
			Roughness: 0.45,
			Metallic:  0.80,
		},
		accent: scenemodel.Material{
			Name:      "aircompressor_safety_accent",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.16, Z: 0.12, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.12,
		},
	}
}

// macmpAddWheel builds a rubber tire wheel with tread lugs, steel rim, hubcap, and lug bolts along axis.
func macmpAddWheel(b *macmpBuckets, center, axis macmpVec3, radius, width float64, treadLugs int, heavy bool) {
	right, up, fwd := macmpBasisFromAxis(axis)
	minorR := width * 0.46
	if minorR > radius*0.42 {
		minorR = radius * 0.42
	}
	majorR := radius - minorR
	// Tire carcass torus.
	b.rubber.addTorus(center, up, majorR, minorR, 24, 12)
	// Inner tire sidewall cylinder.
	rimR := radius * 0.56
	b.rubber.addCylinder(center.sub(up.scale(width*0.44)), center.add(up.scale(width*0.44)), majorR*0.98, majorR*0.98, 24, true, true)
	// Tread lugs around outer circumference.
	if treadLugs > 0 {
		for i := 0; i < treadLugs; i++ {
			ang := float64(i) / float64(treadLugs) * 2.0 * math.Pi
			radial := right.scale(math.Cos(ang)).add(fwd.scale(math.Sin(ang)))
			tang := up.cross(radial).norm()
			rot := macmpMat3{c0: radial, c1: up, c2: tang}
			lugPos := center.add(radial.scale(radius - 0.004))
			b.rubber.addOrientedBox(lugPos, macmpV(0.012, width*0.72, 0.018), rot)
		}
	}
	// Steel wheel rim & dish.
	b.chrome.addCylinder(center.sub(up.scale(width*0.46)), center.add(up.scale(width*0.46)), rimR, rimR, 20, true, true)
	b.darkSteel.addCylinder(center.sub(up.scale(width*0.48)), center.add(up.scale(width*0.48)), rimR*0.76, rimR*0.76, 18, true, true)
	// Center hubcap.
	b.chrome.addCylinder(center.sub(up.scale(width*0.54)), center.add(up.scale(width*0.54)), rimR*0.28, rimR*0.24, 14, true, true)
	// Lug bolts on outer side.
	nLugs := 4
	if heavy {
		nLugs = 5
	}
	for i := 0; i < nLugs; i++ {
		ang := float64(i) / float64(nLugs) * 2.0 * math.Pi
		radial := right.scale(math.Cos(ang)).add(fwd.scale(math.Sin(ang)))
		boltBase := center.add(up.scale(width * 0.45)).add(radial.scale(rimR * 0.50))
		b.chrome.addCylinder(boltBase, boltBase.add(up.scale(0.016)), 0.008, 0.008, 6, false, true)
	}
}

// macmpAddPressureGauge builds a round brass-bezel pressure gauge with dial face, needle, and glass cover.
func macmpAddPressureGauge(b *macmpBuckets, center, faceDir macmpVec3, radius, needleAngle float64) {
	right, up, fwd := macmpBasisFromAxis(faceDir)
	depth := radius * 0.52
	// Brass body & stem.
	b.brass.addCylinder(center.sub(up.scale(depth*0.5)), center.add(up.scale(depth*0.45)), radius, radius, 20, true, true)
	// Front bezel lip.
	b.brass.addTorus(center.add(up.scale(depth*0.45)), up, radius*0.95, radius*0.10, 20, 8)
	// Off-white dial face.
	dialPos := center.add(up.scale(depth * 0.46))
	b.gaugeFace.addCylinder(dialPos.sub(up.scale(0.002)), dialPos, radius*0.86, radius*0.86, 20, false, true)
	// Tick marks around upper arc.
	for i := 0; i <= 6; i++ {
		ang := -math.Pi*0.75 + float64(i)/6.0*math.Pi*1.5
		dir := right.scale(math.Cos(ang)).add(fwd.scale(math.Sin(ang)))
		tickCenter := dialPos.add(up.scale(0.0015)).add(dir.scale(radius * 0.68))
		tang := up.cross(dir).norm()
		rot := macmpMat3{c0: dir, c1: up, c2: tang}
		b.darkSteel.addOrientedBox(tickCenter, macmpV(radius*0.16, 0.002, radius*0.045), rot)
	}
	// Pressure needle.
	nDir := right.scale(math.Cos(needleAngle)).add(fwd.scale(math.Sin(needleAngle)))
	nTang := up.cross(nDir).norm()
	nRot := macmpMat3{c0: nDir, c1: up, c2: nTang}
	b.accent.addOrientedBox(dialPos.add(up.scale(0.003)).add(nDir.scale(radius*0.24)), macmpV(radius*0.64, 0.0025, radius*0.055), nRot)
	// Center pin.
	b.darkSteel.addCylinder(dialPos, dialPos.add(up.scale(0.005)), radius*0.10, radius*0.08, 10, false, true)
	// Glass cover disk.
	b.glass.addCylinder(dialPos.add(up.scale(0.0055)), dialPos.add(up.scale(0.0075)), radius*0.88, radius*0.88, 20, false, true)
}

// macmpAddQuickCoupler builds a brass pneumatic quick-connect coupler with knurled collar.
func macmpAddQuickCoupler(b *macmpBuckets, base, dir macmpVec3) {
	u := dir.norm()
	// Threaded hex body.
	b.brass.addCylinder(base, base.add(u.scale(0.018)), 0.011, 0.011, 6, true, true)
	// Knurled locking sleeve.
	b.brass.addCylinder(base.add(u.scale(0.018)), base.add(u.scale(0.044)), 0.014, 0.014, 14, true, true)
	// Front bevel collar.
	b.chrome.addCylinder(base.add(u.scale(0.044)), base.add(u.scale(0.054)), 0.012, 0.010, 14, false, true)
}

// macmpAddVTwinPumpAndMotor builds a finned V-twin piston pump, electric motor, flywheel, pulley, and wire belt guard.
// Origin is the center of the mounting saddle top surface; motor is on +X, pump on -X, belt guard on -Z.
func macmpAddVTwinPumpAndMotor(b *macmpBuckets, saddleTop macmpVec3, scale float64, twoStage bool) (dischargeEnd macmpVec3) {
	s := scale
	// --- Cast-Iron Crankcase (at -X side of saddle) ---
	pumpX := saddleTop.x - 0.10*s
	crankY := saddleTop.y + 0.065*s
	crankZ := saddleTop.z + 0.01*s
	crankCenter := macmpV(pumpX, crankY, crankZ)

	// Crankcase mounting base & main housing.
	b.darkSteel.addBox(macmpV(pumpX, saddleTop.y+0.014*s, crankZ), macmpV(0.16*s, 0.028*s, 0.14*s))
	b.darkSteel.addBox(crankCenter, macmpV(0.13*s, 0.10*s, 0.12*s))
	b.darkSteel.addCylinder(crankCenter.add(macmpV(0, 0, -0.075*s)), crankCenter.add(macmpV(0, 0, 0.075*s)), 0.055*s, 0.055*s, 16, true, true)
	// Oil sight glass boss on front (+Z).
	b.brass.addCylinder(crankCenter.add(macmpV(0.02*s, -0.015*s, 0.065*s)), crankCenter.add(macmpV(0.02*s, -0.015*s, 0.082*s)), 0.015*s, 0.015*s, 12, false, true)
	b.accent.addCylinder(crankCenter.add(macmpV(0.02*s, -0.015*s, 0.082*s)), crankCenter.add(macmpV(0.02*s, -0.015*s, 0.086*s)), 0.011*s, 0.011*s, 12, false, true)
	// Oil breather cap.
	b.accent.addCylinder(crankCenter.add(macmpV(-0.04*s, 0.045*s, 0.02*s)), crankCenter.add(macmpV(-0.04*s, 0.078*s, 0.02*s)), 0.014*s, 0.016*s, 10, false, true)

	// --- Finned V-Twin Cylinder Barrels & Heads ---
	vAngles := []float64{-0.48, 0.48} // ±27.5 degrees around Z axis (tilted in X-Y plane)
	headTops := make([]macmpVec3, 2)
	for idx, ang := range vAngles {
		rot := macmpMatRotZ(ang)
		cylR := 0.040 * s
		cylH := 0.125 * s
		if twoStage && idx == 0 {
			// Low-pressure cylinder is larger on two-stage pumps.
			cylR = 0.048 * s
			cylH = 0.135 * s
		}
		dir := rot.mulVec(macmpV(0, 1, 0))
		cylBase := crankCenter.add(macmpV(0, 0.030*s, 0)).add(dir.scale(0.012 * s))
		cylTop := cylBase.add(dir.scale(cylH))
		b.finnedIron.addCylinder(cylBase, cylTop, cylR, cylR, 16, true, true)

		// 7 stacked cooling fins along barrel.
		for f := 0; f < 7; f++ {
			t := 0.12 + float64(f)/6.0*0.76
			fPos := cylBase.add(dir.scale(cylH * t))
			b.finnedIron.addOrientedBox(fPos, macmpV(cylR*2.55, 0.007*s, cylR*2.55), rot)
		}

		// Finned cylinder head cap.
		headCenter := cylTop.add(dir.scale(0.022 * s))
		b.finnedIron.addOrientedBox(headCenter, macmpV(cylR*2.45, 0.040*s, cylR*2.45), rot)
		// Head top cooling ribs.
		for r := -2; r <= 2; r++ {
			ribPos := headCenter.add(dir.scale(0.026 * s)).add(rot.mulVec(macmpV(float64(r)*cylR*0.42, 0, 0)))
			b.finnedIron.addOrientedBox(ribPos, macmpV(0.006*s, 0.014*s, cylR*2.2), rot)
		}
		// 4 chrome head bolts.
		for _, bx := range []float64{-1, 1} {
			for _, bz := range []float64{-1, 1} {
				boltPos := headCenter.add(dir.scale(0.022 * s)).add(rot.mulVec(macmpV(bx*cylR*0.85, 0, bz*cylR*0.85)))
				b.chrome.addCylinder(boltPos, boltPos.add(dir.scale(0.012*s)), 0.005*s, 0.005*s, 6, false, true)
			}
		}

		// Cylindrical black intake air filter canister on outer side of each head.
		outDir := rot.mulVec(macmpV(math.Copysign(1, -ang), 0, 0))
		filtStart := headCenter.add(outDir.scale(cylR * 1.15))
		filtEnd := filtStart.add(outDir.scale(0.055 * s))
		b.chrome.addCylinder(filtStart, filtStart.add(outDir.scale(0.018*s)), 0.012*s, 0.012*s, 10, false, false)
		b.darkSteel.addCylinder(filtStart.add(outDir.scale(0.015*s)), filtEnd, 0.036*s, 0.036*s, 16, true, true)
		b.chrome.addCylinder(filtEnd, filtEnd.add(outDir.scale(0.008*s)), 0.012*s, 0.010*s, 10, false, true)

		headTops[idx] = headCenter.add(dir.scale(0.018 * s))
	}

	// Copper/chrome discharge bridge tube joining the two cylinder heads.
	bridgeMid := headTops[0].add(headTops[1]).scale(0.5).add(macmpV(0, 0.035*s, 0.035*s))
	b.chrome.addTubePath([]macmpVec3{
		headTops[0],
		headTops[0].add(macmpV(0, 0.035*s, 0.025*s)),
		bridgeMid,
		headTops[1].add(macmpV(0, 0.035*s, 0.025*s)),
		headTops[1],
	}, 0.009*s, 10, true)
	// Brass union tee at bridge midpoint.
	b.brass.addBox(bridgeMid, macmpV(0.024*s, 0.024*s, 0.024*s))
	dischargeEnd = bridgeMid

	// --- Electric Motor (at +X side of saddle) ---
	motorX := saddleTop.x + 0.12*s
	motorY := saddleTop.y + 0.095*s
	motorZ := saddleTop.z + 0.01*s
	motorLen := 0.21 * s
	motorR := 0.078 * s

	// Motor mounting feet.
	b.darkSteel.addBox(macmpV(motorX, saddleTop.y+0.015*s, motorZ), macmpV(0.14*s, 0.030*s, 0.16*s))
	// Main cylindrical motor body oriented along Z (parallel to pump crankshaft).
	mP0 := macmpV(motorX, motorY, motorZ-motorLen*0.48)
	mP1 := macmpV(motorX, motorY, motorZ+motorLen*0.52)
	b.darkSteel.addCylinder(mP0, mP1, motorR, motorR, 20, true, true)
	// Longitudinal motor cooling fins.
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2.0 * math.Pi
		fy := math.Sin(ang) * (motorR + 0.004*s)
		fx := math.Cos(ang) * (motorR + 0.004*s)
		rot := macmpMatRotZ(ang)
		b.darkSteel.addOrientedBox(macmpV(motorX+fx, motorY+fy, motorZ+0.01*s), macmpV(0.010*s, 0.005*s, motorLen*0.72), rot)
	}
	// Rear fan shroud cap (+Z).
	b.darkSteel.addCylinder(mP1, mP1.add(macmpV(0, 0, 0.035*s)), motorR*0.96, motorR*0.78, 18, false, true)
	// Top start capacitor cylinder & junction box.
	b.darkSteel.addCylinder(macmpV(motorX-0.02*s, motorY+motorR+0.016*s, motorZ-0.045*s), macmpV(motorX-0.02*s, motorY+motorR+0.016*s, motorZ+0.045*s), 0.024*s, 0.024*s, 14, true, true)
	b.darkSteel.addBox(macmpV(motorX+0.055*s, motorY+0.045*s, motorZ+0.01*s), macmpV(0.045*s, 0.055*s, 0.075*s))

	// --- Flywheel, Motor Pulley, V-Belt & Wire Belt Guard (on -Z side) ---
	beltZ := saddleTop.z - 0.115*s
	flyCenter := macmpV(pumpX, crankY, beltZ)
	pulCenter := macmpV(motorX, motorY, beltZ)
	flyR := 0.115 * s
	pulR := 0.048 * s

	// Pump crankshaft & spoked cast flywheel.
	b.chrome.addCylinder(macmpV(pumpX, crankY, crankZ-0.06*s), macmpV(pumpX, crankY, beltZ-0.018*s), 0.014*s, 0.014*s, 12, false, true)
	b.finnedIron.addTorus(flyCenter, macmpV(0, 0, 1), flyR, 0.016*s, 24, 10)
	b.darkSteel.addCylinder(flyCenter.add(macmpV(0, 0, -0.014*s)), flyCenter.add(macmpV(0, 0, 0.014*s)), 0.028*s, 0.028*s, 14, true, true)
	for sp := 0; sp < 5; sp++ {
		ang := float64(sp) / 5.0 * 2.0 * math.Pi
		dir := macmpV(math.Cos(ang), math.Sin(ang), 0)
		rot := macmpMatRotZ(ang)
		b.finnedIron.addOrientedBox(flyCenter.add(dir.scale(flyR*0.52)), macmpV(flyR*0.86, 0.014*s, 0.012*s), rot)
	}

	// Motor drive shaft & drive pulley.
	b.chrome.addCylinder(macmpV(motorX, motorY, motorZ-motorLen*0.48), macmpV(motorX, motorY, beltZ-0.016*s), 0.012*s, 0.012*s, 12, false, true)
	b.darkSteel.addCylinder(pulCenter.add(macmpV(0, 0, -0.014*s)), pulCenter.add(macmpV(0, 0, 0.014*s)), pulR, pulR, 18, true, true)

	// V-belt loop connecting flywheel and pulley.
	beltPts := macmpBeltLoopPoints(flyCenter, flyR+0.008*s, pulCenter, pulR+0.005*s, 12)
	b.rubber.addTubePath(beltPts, 0.0075*s, 8, false)

	// Open-cage Wire Belt Guard enclosing flywheel and pulley.
	macmpAddWireBeltGuard(b, flyCenter, flyR+0.032*s, pulCenter, pulR+0.028*s, 0.068*s, s)

	return dischargeEnd
}

// macmpBeltLoopPoints computes a closed tangent loop around two circles in the X-Y plane at constant Z.
func macmpBeltLoopPoints(c0 macmpVec3, r0 float64, c1 macmpVec3, r1 float64, arcSteps int) []macmpVec3 {
	dx := c1.x - c0.x
	dy := c1.y - c0.y
	d := math.Hypot(dx, dy)
	baseAng := math.Atan2(dy, dx)
	alpha := 0.0
	if d > math.Abs(r0-r1)+1e-4 {
		alpha = math.Acos(math.Max(-1, math.Min(1, (r0-r1)/d)))
	}
	pts := make([]macmpVec3, 0, arcSteps*2+3)
	// Arc around c0 (larger wheel) from baseAng+alpha to baseAng+2*pi-alpha.
	aStart0 := baseAng + alpha
	aEnd0 := baseAng + 2.0*math.Pi - alpha
	for i := 0; i <= arcSteps; i++ {
		ang := aStart0 + float64(i)/float64(arcSteps)*(aEnd0-aStart0)
		pts = append(pts, macmpV(c0.x+math.Cos(ang)*r0, c0.y+math.Sin(ang)*r0, c0.z))
	}
	// Arc around c1 (smaller wheel) from baseAng-alpha to baseAng+alpha.
	aStart1 := baseAng - alpha
	aEnd1 := baseAng + alpha
	for i := 0; i <= arcSteps; i++ {
		ang := aStart1 + float64(i)/float64(arcSteps)*(aEnd1-aStart1)
		pts = append(pts, macmpV(c1.x+math.Cos(ang)*r1, c1.y+math.Sin(ang)*r1, c1.z))
	}
	pts = append(pts, pts[0])
	return pts
}

func macmpAddWireBeltGuard(b *macmpBuckets, c0 macmpVec3, r0 float64, c1 macmpVec3, r1 float64, depth, scale float64) {
	wireR := 0.0038 * scale
	frontZ := c0.z - depth*0.5
	backZ := c0.z + depth*0.5

	// Perimeter hoops at front, mid, and back.
	for _, zOff := range []float64{frontZ, c0.z, backZ} {
		loop := macmpBeltLoopPoints(macmpV(c0.x, c0.y, zOff), r0, macmpV(c1.x, c1.y, zOff), r1, 10)
		b.wireGuard.addTubePath(loop, wireR*1.25, 6, false)
	}

	// Transverse wire bars connecting front and back hoops.
	frontLoop := macmpBeltLoopPoints(macmpV(c0.x, c0.y, frontZ), r0, macmpV(c1.x, c1.y, frontZ), r1, 10)
	for i := 0; i < len(frontLoop)-1; i += 2 {
		pF := frontLoop[i]
		pB := macmpV(pF.x, pF.y, backZ)
		b.wireGuard.addCylinder(pF, pB, wireR, wireR, 6, false, false)
	}

	// Front face horizontal wire grille bars across the guard.
	minY := math.Min(c0.y-r0, c1.y-r1)
	maxY := math.Max(c0.y+r0, c1.y+r1)
	minX := math.Min(c0.x-r0, c1.x-r1)
	maxX := math.Max(c0.x+r0, c1.x+r1)
	for k := 1; k <= 5; k++ {
		y := minY + float64(k)/6.0*(maxY-minY)
		// Compute x span inside the two bounding circles.
		xLo, xHi := math.Inf(1), math.Inf(-1)
		if dy := math.Abs(y - c0.y); dy < r0*0.96 {
			dx := math.Sqrt(r0*r0 - dy*dy)
			xLo = math.Min(xLo, c0.x-dx)
			xHi = math.Max(xHi, c0.x+dx)
		}
		if dy := math.Abs(y - c1.y); dy < r1*0.96 {
			dx := math.Sqrt(r1*r1 - dy*dy)
			xLo = math.Min(xLo, c1.x-dx)
			xHi = math.Max(xHi, c1.x+dx)
		}
		if xHi > xLo+0.02 {
			b.wireGuard.addCylinder(macmpV(xLo, y, frontZ), macmpV(xHi, y, frontZ), wireR*0.9, wireR*0.9, 6, false, false)
		}
	}
	// Front face vertical wire ribs.
	for k := 1; k <= 6; k++ {
		x := minX + float64(k)/7.0*(maxX-minX)
		yLo, yHi := math.Inf(1), math.Inf(-1)
		if dx := math.Abs(x - c0.x); dx < r0*0.96 {
			dy := math.Sqrt(r0*r0 - dx*dx)
			yLo = math.Min(yLo, c0.y-dy)
			yHi = math.Max(yHi, c0.y+dy)
		}
		if dx := math.Abs(x - c1.x); dx < r1*0.96 {
			dy := math.Sqrt(r1*r1 - dx*dx)
			yLo = math.Min(yLo, c1.y-dy)
			yHi = math.Max(yHi, c1.y+dy)
		}
		if yHi > yLo+0.02 {
			b.wireGuard.addCylinder(macmpV(x, yLo, frontZ), macmpV(x, yHi, frontZ), wireR*0.85, wireR*0.85, 6, false, false)
		}
	}
	// Two mounting brackets back to saddle.
	b.darkSteel.addBox(macmpV(c0.x, c0.y-r0*0.55, backZ+0.025*scale), macmpV(0.025*scale, 0.015*scale, 0.055*scale))
	b.darkSteel.addBox(macmpV(c1.x, c1.y-r1*0.65, backZ+0.025*scale), macmpV(0.025*scale, 0.015*scale, 0.055*scale))
}

// macmpAddRegulatorManifold builds the pressure switch box, brass regulator manifold, twin pressure gauges,
// twin quick-connect couplers, and safety relief valve. Returns the primary coupler outlet point & outward direction.
func macmpAddRegulatorManifold(b *macmpBuckets, rng *macmpRNG, origin macmpVec3, faceDir macmpVec3, scale float64) (couplerTip macmpVec3) {
	right, fwd, up := macmpBasisFromAxis(faceDir)
	// Align up closely to world +Y.
	wUp := macmpV(0, 1, 0)
	right = wUp.cross(fwd).norm()
	up = fwd.cross(right).norm()
	rot := macmpMat3{c0: right, c1: up, c2: fwd}
	s := scale

	// Black pressure switch enclosure.
	swCenter := origin.add(right.scale(-0.045 * s)).add(up.scale(0.02 * s))
	b.darkSteel.addOrientedBox(swCenter, macmpV(0.075*s, 0.092*s, 0.068*s), rot)
	// Red auto/off toggle knob on top of pressure switch.
	knobBase := swCenter.add(up.scale(0.046 * s))
	b.accent.addCylinder(knobBase, knobBase.add(up.scale(0.026*s)), 0.011*s, 0.013*s, 10, false, true)
	b.accent.addOrientedBox(knobBase.add(up.scale(0.026*s)), macmpV(0.024*s, 0.012*s, 0.012*s), rot)

	// Brass manifold block.
	manCenter := origin.add(right.scale(0.040 * s)).add(up.scale(0.01 * s))
	b.brass.addOrientedBox(manCenter, macmpV(0.088*s, 0.036*s, 0.038*s), rot)
	// Pipe nipple connecting pressure switch to brass manifold.
	b.brass.addCylinder(swCenter.add(right.scale(0.035*s)), manCenter.add(right.scale(-0.040*s)), 0.010*s, 0.010*s, 10, false, false)

	// Pressure regulator adjustment knob on top of manifold.
	regBase := manCenter.add(up.scale(0.018 * s))
	b.brass.addCylinder(regBase, regBase.add(up.scale(0.024*s)), 0.014*s, 0.012*s, 12, false, true)
	b.darkSteel.addCylinder(regBase.add(up.scale(0.024*s)), regBase.add(up.scale(0.056*s)), 0.024*s, 0.020*s, 12, true, true)
	b.accent.addCylinder(regBase.add(up.scale(0.056*s)), regBase.add(up.scale(0.060*s)), 0.014*s, 0.014*s, 12, false, true)

	// Twin brass pressure gauges (tank pressure & regulated outlet pressure).
	g1Pos := origin.add(right.scale(-0.030 * s)).add(up.scale(0.082 * s)).add(fwd.scale(0.020 * s))
	g2Pos := origin.add(right.scale(0.058 * s)).add(up.scale(0.082 * s)).add(fwd.scale(0.020 * s))
	b.brass.addCylinder(origin.add(right.scale(-0.030*s)).add(up.scale(0.040*s)), g1Pos.sub(up.scale(0.026*s)), 0.007*s, 0.007*s, 8, false, false)
	b.brass.addCylinder(manCenter.add(right.scale(0.018*s)).add(up.scale(0.015*s)), g2Pos.sub(up.scale(0.026*s)), 0.007*s, 0.007*s, 8, false, false)

	needle1 := rng.rangeFloat(-0.6, 0.7)
	needle2 := rng.rangeFloat(-0.9, 0.3)
	macmpAddPressureGauge(b, g1Pos, fwd, 0.032*s, needle1)
	macmpAddPressureGauge(b, g2Pos, fwd, 0.032*s, needle2)

	// Twin brass quick-connect couplers pointing forward/outward.
	c1Base := manCenter.add(right.scale(-0.018 * s)).add(fwd.scale(0.019 * s))
	c2Base := manCenter.add(right.scale(0.028 * s)).add(fwd.scale(0.019 * s))
	macmpAddQuickCoupler(b, c1Base, fwd)
	macmpAddQuickCoupler(b, c2Base, fwd)

	// Brass safety pressure relief valve with chrome pull ring.
	relBase := manCenter.add(right.scale(0.044 * s))
	b.brass.addCylinder(relBase, relBase.add(right.scale(0.034*s)), 0.008*s, 0.007*s, 10, false, true)
	b.chrome.addTorus(relBase.add(right.scale(0.044*s)), fwd, 0.012*s, 0.0022*s, 14, 6)

	return c2Base.add(fwd.scale(0.054 * s))
}

// macmpAddCoiledAirHose builds a coiled orange polyurethane pneumatic air hose with brass fittings and blow gun.
func macmpAddCoiledAirHose(b *macmpBuckets, rng *macmpRNG, couplerTip, coilStart, coilAxis macmpVec3, coilLength, coilRadius float64, turns int) {
	right, up, fwd := macmpBasisFromAxis(coilAxis)
	phase := rng.rangeFloat(0, 2.0*math.Pi)
	hoseR := 0.0072

	// Brass hose barb plugged into coupler.
	leadDir := coilStart.sub(couplerTip).norm()
	b.brass.addCylinder(couplerTip, couplerTip.add(leadDir.scale(0.022)), 0.009, 0.008, 10, true, true)

	// Build helical path from coupler -> coil -> nozzle.
	stepsPerTurn := 12
	totalSteps := turns * stepsPerTurn
	pts := make([]macmpVec3, 0, totalSteps+12)
	pts = append(pts, couplerTip.add(leadDir.scale(0.018)))
	midLead := couplerTip.add(coilStart).scale(0.5).add(macmpV(0, 0.025, 0))
	pts = append(pts, midLead)

	for i := 0; i <= totalSteps; i++ {
		t := float64(i) / float64(totalSteps)
		ang := phase + t*float64(turns)*2.0*math.Pi
		// Slight sag in the middle of the coil for natural realism.
		sag := math.Sin(t*math.Pi) * 0.018
		p := coilStart.
			add(up.scale(t * coilLength)).
			add(right.scale(math.Cos(ang) * coilRadius)).
			add(fwd.scale(math.Sin(ang) * coilRadius)).
			add(macmpV(0, -sag, 0))
		pts = append(pts, p)
	}
	endPt := pts[len(pts)-1]
	nozzleBase := endPt.add(up.scale(0.035)).add(macmpV(0, -0.02, 0))
	pts = append(pts, nozzleBase)

	b.hoseOrange.addTubePath(pts, hoseR, 8, true)

	// Brass end fitting & pneumatic blow-gun nozzle at the hose end.
	nDir := nozzleBase.sub(endPt).norm()
	b.brass.addCylinder(nozzleBase, nozzleBase.add(nDir.scale(0.028)), 0.0095, 0.0085, 10, true, true)
	b.chrome.addCylinder(nozzleBase.add(nDir.scale(0.028)), nozzleBase.add(nDir.scale(0.088)), 0.0045, 0.0035, 8, false, true)
}

// macmpBuildHorizontal builds the wheeled horizontal garage piston air compressor.
func macmpBuildHorizontal(b *macmpBuckets, rng *macmpRNG, opts macmpOptions) {
	// --- Horizontal Capsule-End Steel Pressure Tank ---
	tankR := 0.185
	tankY := 0.345
	barrelHalf := 0.295
	pLeft := macmpV(-barrelHalf, tankY, 0)
	pRight := macmpV(barrelHalf, tankY, 0)
	b.tankPaint.addCapsule(pLeft, pRight, tankR, 28, 10)

	// Circumferential weld seam rings at dome junctions.
	b.tankPaint.addTorus(pLeft, macmpV(1, 0, 0), tankR+0.002, 0.0045, 28, 6)
	b.tankPaint.addTorus(pRight, macmpV(1, 0, 0), tankR+0.002, 0.0045, 28, 6)

	// Bottom brass condensate drain petcock valve.
	b.brass.addCylinder(macmpV(0, tankY-tankR, 0), macmpV(0, tankY-tankR-0.028, 0), 0.009, 0.008, 8, false, true)
	b.brass.addBox(macmpV(0, tankY-tankR-0.024, 0), macmpV(0.032, 0.006, 0.007))

	// Welded top mounting saddle plate & gussets.
	saddleY := tankY + tankR + 0.012
	b.tankPaint.addBox(macmpV(-0.02, saddleY, 0), macmpV(0.48, 0.016, 0.23))
	b.tankPaint.addBox(macmpV(-0.22, tankY+tankR-0.015, 0), macmpV(0.024, 0.055, 0.20))
	b.tankPaint.addBox(macmpV(0.18, tankY+tankR-0.015, 0), macmpV(0.024, 0.055, 0.20))

	// --- Rear Axle & Heavy Rubber Wheels (-X end) ---
	axleX := -0.31
	axleY := 0.145
	wheelZ := 0.245
	// Welded axle hanger brackets.
	b.tankPaint.addBox(macmpV(axleX, (tankY-tankR+axleY)*0.5+0.02, -0.14), macmpV(0.055, 0.11, 0.016))
	b.tankPaint.addBox(macmpV(axleX, (tankY-tankR+axleY)*0.5+0.02, 0.14), macmpV(0.055, 0.11, 0.016))
	// Steel axle shaft.
	b.chrome.addCylinder(macmpV(axleX, axleY, -wheelZ-0.035), macmpV(axleX, axleY, wheelZ+0.035), 0.012, 0.012, 12, true, true)
	macmpAddWheel(b, macmpV(axleX, axleY, -wheelZ), macmpV(0, 0, -1), 0.145, 0.058, 16, false)
	macmpAddWheel(b, macmpV(axleX, axleY, wheelZ), macmpV(0, 0, 1), 0.145, 0.058, 16, false)

	// --- Front Vibration-Damping Rubber Feet (+X end) ---
	footX := 0.28
	for _, fz := range []float64{-0.135, 0.135} {
		// Angled steel leg from tank underside to foot.
		b.tankPaint.addCylinder(macmpV(footX, tankY-tankR+0.02, fz*0.72), macmpV(footX, 0.036, fz), 0.016, 0.014, 10, false, true)
		// Flared rubber isolation foot grounded at y=0.
		b.rubber.addCylinder(macmpV(footX, 0, fz), macmpV(footX, 0.038, fz), 0.034, 0.024, 14, true, true)
	}
	// Cross brace between front legs.
	b.tankPaint.addBox(macmpV(footX, 0.085, 0), macmpV(0.020, 0.022, 0.25))

	// --- Tubular Chrome Pull Handle with Rubber Grip (+X end) ---
	for _, hz := range []float64{-0.12, 0.12} {
		// Handle socket collar welded on front dome.
		b.tankPaint.addCylinder(macmpV(barrelHalf+0.12, tankY+0.09, hz), macmpV(barrelHalf+0.17, tankY+0.14, hz), 0.018, 0.018, 10, true, true)
	}
	handlePts := []macmpVec3{
		macmpV(barrelHalf+0.14, tankY+0.11, -0.12),
		macmpV(barrelHalf+0.26, tankY+0.25, -0.12),
		macmpV(barrelHalf+0.28, tankY+0.34, -0.11),
		macmpV(barrelHalf+0.28, tankY+0.34, 0.11),
		macmpV(barrelHalf+0.26, tankY+0.25, 0.12),
		macmpV(barrelHalf+0.14, tankY+0.11, 0.12),
	}
	b.chrome.addTubePath(handlePts, 0.013, 12, true)
	// Ribbed black rubber grip sleeve along top crossbar.
	b.rubber.addCylinder(macmpV(barrelHalf+0.28, tankY+0.34, -0.085), macmpV(barrelHalf+0.28, tankY+0.34, 0.085), 0.019, 0.019, 14, true, true)

	// --- Finned V-Twin Pump & Electric Motor with Wire Belt Guard ---
	dischargeEnd := macmpAddVTwinPumpAndMotor(b, macmpV(-0.02, saddleY+0.008, 0), 1.0, false)

	// Discharge copper/chrome tube from pump heads down into tank brass check valve.
	checkValve := macmpV(-0.24, tankY+tankR-0.01, 0.06)
	b.brass.addCylinder(checkValve.sub(macmpV(0, 0.02, 0)), checkValve.add(macmpV(0, 0.032, 0)), 0.015, 0.015, 6, true, true)
	b.chrome.addTubePath([]macmpVec3{
		dischargeEnd,
		dischargeEnd.add(macmpV(-0.08, 0.02, 0.04)),
		macmpV(-0.24, saddleY+0.14, 0.08),
		checkValve.add(macmpV(0, 0.028, 0)),
	}, 0.0085, 10, true)

	// --- Pressure Switch, Twin Brass Regulator Gauges & Quick-Connect Couplers (+Z front side) ---
	manOrigin := macmpV(0.24, tankY+tankR-0.01, 0.15)
	b.brass.addCylinder(macmpV(0.24, tankY+tankR-0.04, 0.04), manOrigin, 0.012, 0.012, 10, false, false)
	couplerTip := macmpAddRegulatorManifold(b, rng, manOrigin, macmpV(0, 0, 1), 1.0)

	// --- Coiled Orange Pneumatic Air Hose (-hose) ---
	if opts.Hose {
		// Side hose hanger hook welded to front-side of tank.
		b.darkSteel.addBox(macmpV(0.02, tankY+0.02, tankR+0.025), macmpV(0.024, 0.06, 0.045))
		macmpAddCoiledAirHose(b, rng, couplerTip, macmpV(0.16, tankY-0.02, tankR+0.065), macmpV(-1, -0.05, 0), 0.42, 0.052, 15)
	}
}

// macmpBuildVertical builds the tall vertical shop two-stage belt-drive tank compressor.
func macmpBuildVertical(b *macmpBuckets, rng *macmpRNG, opts macmpOptions) {
	// --- Tall Vertical Capsule-End Steel Pressure Tank ---
	tankR := 0.245
	botCenterY := 0.36
	topCenterY := 1.12
	pBot := macmpV(0, botCenterY, 0)
	pTop := macmpV(0, topCenterY, 0)
	b.tankPaint.addCapsule(pBot, pTop, tankR, 30, 10)

	// Circumferential weld seams.
	b.tankPaint.addTorus(pBot, macmpV(0, 1, 0), tankR+0.002, 0.005, 30, 6)
	b.tankPaint.addTorus(pTop, macmpV(0, 1, 0), tankR+0.002, 0.005, 30, 6)

	// Bottom brass condensate drain valve & elbow.
	b.brass.addCylinder(macmpV(0, botCenterY-tankR, 0), macmpV(0, botCenterY-tankR-0.032, 0), 0.011, 0.011, 8, false, true)
	b.brass.addCylinder(macmpV(0, botCenterY-tankR-0.024, 0), macmpV(0, botCenterY-tankR-0.024, 0.14), 0.009, 0.009, 8, false, true)
	b.accent.addBox(macmpV(0, botCenterY-tankR-0.012, 0.14), macmpV(0.036, 0.010, 0.010))

	// Three heavy welded steel legs with bolted rubber isolation pads at 120° intervals.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		dir := macmpV(math.Cos(ang), 0, math.Sin(ang))
		tang := macmpV(-math.Sin(ang), 0, math.Cos(ang))
		rot := macmpMat3{c0: dir, c1: macmpV(0, 1, 0), c2: tang}

		legTop := dir.scale(tankR * 0.86).add(macmpV(0, botCenterY-0.06, 0))
		legBot := dir.scale(tankR * 1.18).add(macmpV(0, 0.03, 0))
		b.tankPaint.addCylinder(legTop, legBot, 0.026, 0.024, 10, true, true)
		// Gusset plate.
		b.tankPaint.addOrientedBox(dir.scale(tankR*0.98).add(macmpV(0, 0.17, 0)), macmpV(0.09, 0.12, 0.014), rot)
		// Bolted foot pad & rubber isolator grounded at y=0.
		b.tankPaint.addOrientedBox(dir.scale(tankR*1.20).add(macmpV(0, 0.028, 0)), macmpV(0.11, 0.014, 0.10), rot)
		b.rubber.addOrientedBox(dir.scale(tankR*1.20).add(macmpV(0, 0.010, 0)), macmpV(0.115, 0.020, 0.105), rot)
	}

	// --- Top Heavy Mounting Deck ---
	deckY := topCenterY + tankR + 0.022
	b.tankPaint.addBox(macmpV(0, deckY, 0), macmpV(0.56, 0.022, 0.44))
	// Four welded saddle support ribs under the deck.
	for _, sx := range []float64{-0.18, 0.18} {
		for _, sz := range []float64{-0.14, 0.14} {
			b.tankPaint.addBox(macmpV(sx, deckY-0.055, sz), macmpV(0.022, 0.10, 0.022))
		}
	}

	// --- Two-Stage V-Twin Pump & Electric Motor with Wire Belt Guard ---
	dischargeEnd := macmpAddVTwinPumpAndMotor(b, macmpV(0, deckY+0.011, 0.02), 1.18, true)

	// Finned aftercooler discharge pipe down into tank check valve.
	checkValve := macmpV(-0.20, topCenterY+0.08, 0.15)
	b.brass.addCylinder(macmpV(-0.16, topCenterY+0.08, 0.12), checkValve.add(macmpV(-0.02, 0, 0.02)), 0.016, 0.016, 6, true, true)
	b.chrome.addTubePath([]macmpVec3{
		dischargeEnd,
		dischargeEnd.add(macmpV(-0.14, 0.02, 0.08)),
		macmpV(-0.28, deckY-0.05, 0.16),
		checkValve,
	}, 0.010, 10, true)

	// --- Front-Side Regulator Manifold, Twin Gauges & Quick-Connect Couplers (+Z side) ---
	manOrigin := macmpV(0.02, 1.02, tankR+0.075)
	b.brass.addCylinder(macmpV(0.02, 1.02, tankR-0.01), manOrigin, 0.014, 0.014, 10, false, false)
	couplerTip := macmpAddRegulatorManifold(b, rng, manOrigin, macmpV(0, 0, 1), 1.12)

	// --- Side Hose Rack & Coiled Orange Pneumatic Air Hose (-hose) ---
	if opts.Hose {
		rackBase := macmpV(tankR+0.01, 0.96, 0.04)
		b.darkSteel.addBox(rackBase.add(macmpV(0.04, 0, 0)), macmpV(0.08, 0.024, 0.08))
		b.darkSteel.addCylinder(rackBase.add(macmpV(0.075, -0.02, 0)), rackBase.add(macmpV(0.075, 0.06, 0)), 0.012, 0.012, 10, true, true)
		macmpAddCoiledAirHose(b, rng, couplerTip, macmpV(tankR+0.085, 0.92, 0.06), macmpV(0, -1, 0), 0.56, 0.062, 16)
	}
}

// macmpBuildTrailer builds the towable diesel construction site rotary-screw air compressor trailer.
func macmpBuildTrailer(b *macmpBuckets, rng *macmpRNG, opts macmpOptions) {
	// --- Heavy Steel Trailer Chassis Frame ---
	frameY := 0.44
	frameLen := 1.88
	frameW := 1.12
	// Longitudinal C-channel side rails.
	for _, fz := range []float64{-frameW * 0.5, frameW * 0.5} {
		b.darkSteel.addBox(macmpV(-0.16, frameY, fz), macmpV(frameLen, 0.09, 0.065))
	}
	// Front, mid, and rear crossmembers.
	for _, fx := range []float64{-1.07, -0.16, 0.74} {
		b.darkSteel.addBox(macmpV(fx, frameY, 0), macmpV(0.075, 0.085, frameW+0.04))
	}
	// Steel deck floor plate.
	b.darkSteel.addBox(macmpV(-0.16, frameY+0.052, 0), macmpV(frameLen-0.04, 0.022, frameW-0.04))

	// --- Single Heavy Torsion Axle, Road Wheels & Fenders ---
	axleX := -0.18
	axleY := 0.34
	wheelZ := 0.67
	b.darkSteel.addBox(macmpV(axleX, axleY, 0), macmpV(0.075, 0.075, wheelZ*2.0-0.12))
	b.chrome.addCylinder(macmpV(axleX, axleY, -wheelZ-0.06), macmpV(axleX, axleY, wheelZ+0.06), 0.028, 0.028, 12, true, true)
	macmpAddWheel(b, macmpV(axleX, axleY, -wheelZ), macmpV(0, 0, -1), 0.34, 0.19, 20, true)
	macmpAddWheel(b, macmpV(axleX, axleY, wheelZ), macmpV(0, 0, 1), 0.34, 0.19, 20, true)

	// Stamped steel fenders over each wheel.
	for _, side := range []float64{-1, 1} {
		fz := side * wheelZ
		// Top flat fender crown.
		b.darkSteel.addBox(macmpV(axleX, axleY+0.39, fz), macmpV(0.56, 0.022, 0.24))
		// Front & rear sloped fender aprons.
		b.darkSteel.addOrientedBox(macmpV(axleX+0.35, axleY+0.28, fz), macmpV(0.28, 0.022, 0.24), macmpMatRotZ(-0.82))
		b.darkSteel.addOrientedBox(macmpV(axleX-0.35, axleY+0.28, fz), macmpV(0.28, 0.022, 0.24), macmpMatRotZ(0.82))
		// Rubber mudflap behind wheel.
		b.rubber.addBox(macmpV(axleX-0.44, axleY-0.02, fz), macmpV(0.016, 0.24, 0.22))
	}

	// --- A-Frame Tow Tongue, Pintle Tow Hitch & Front Stabilizer Jack (+X end) ---
	hitchX := 1.48
	for _, side := range []float64{-1, 1} {
		pStart := macmpV(0.74, frameY, side*0.42)
		pEnd := macmpV(hitchX-0.12, frameY, side*0.03)
		mid := pStart.add(pEnd).scale(0.5)
		dir := pEnd.sub(pStart)
		ang := math.Atan2(dir.z, dir.x)
		rot := macmpMatRotY(-ang)
		b.darkSteel.addOrientedBox(mid, macmpV(dir.length(), 0.075, 0.055), rot)
	}
	// Tow hitch mount plate & pintle tow ring.
	b.darkSteel.addBox(macmpV(hitchX-0.08, frameY, 0), macmpV(0.14, 0.12, 0.11))
	b.chrome.addTorus(macmpV(hitchX+0.03, frameY, 0), macmpV(0, 1, 0), 0.055, 0.016, 18, 8)
	// Safety chain hooks.
	b.chrome.addTorus(macmpV(hitchX-0.06, frameY-0.07, -0.055), macmpV(1, 0, 0), 0.022, 0.005, 12, 6)
	b.chrome.addTorus(macmpV(hitchX-0.06, frameY-0.07, 0.055), macmpV(1, 0, 0), 0.022, 0.005, 12, 6)

	// Crank-down front stabilizer jack stand resting on y=0.
	jackX := 1.12
	b.darkSteel.addBox(macmpV(jackX, frameY+0.08, 0), macmpV(0.065, 0.34, 0.065))
	b.chrome.addCylinder(macmpV(jackX, 0.02, 0), macmpV(jackX, frameY-0.08, 0), 0.022, 0.022, 12, true, true)
	b.darkSteel.addBox(macmpV(jackX, 0.012, 0), macmpV(0.14, 0.024, 0.14))
	// Top crank handle.
	b.chrome.addCylinder(macmpV(jackX, frameY+0.25, 0), macmpV(jackX, frameY+0.30, 0), 0.009, 0.009, 8, false, true)
	b.chrome.addCylinder(macmpV(jackX, frameY+0.30, 0), macmpV(jackX, frameY+0.30, 0.11), 0.008, 0.008, 8, false, true)
	b.rubber.addCylinder(macmpV(jackX, frameY+0.30, 0.11), macmpV(jackX, frameY+0.37, 0.11), 0.012, 0.012, 10, true, true)

	// --- Painted Steel Gullwing Canopy Housing ---
	canopyBaseY := frameY + 0.065
	canopyH := 0.72
	canopyLen := 1.78
	canopyW := 1.06
	canopyCenterX := -0.16
	// Main lower body box.
	b.tankPaint.addBox(macmpV(canopyCenterX, canopyBaseY+canopyH*0.44, 0), macmpV(canopyLen, canopyH*0.88, canopyW))
	// Chamfered upper roof crown.
	b.tankPaint.addBox(macmpV(canopyCenterX, canopyBaseY+canopyH*0.94, 0), macmpV(canopyLen-0.12, canopyH*0.16, canopyW-0.14))
	// Sloped roof side bevels.
	for _, side := range []float64{-1, 1} {
		b.tankPaint.addOrientedBox(
			macmpV(canopyCenterX, canopyBaseY+canopyH*0.91, side*(canopyW*0.5-0.04)),
			macmpV(canopyLen-0.08, 0.025, 0.13),
			macmpMatRotX(side*0.62),
		)
	}

	// Side cooling louver grilles & gullwing latch handles on both ±Z sides.
	for _, side := range []float64{-1, 1} {
		sz := side * (canopyW*0.5 + 0.006)
		// Gullwing door seam frame.
		b.darkSteel.addBox(macmpV(canopyCenterX+0.06, canopyBaseY+0.36, sz), macmpV(1.18, 0.50, 0.008))
		b.tankPaint.addBox(macmpV(canopyCenterX+0.06, canopyBaseY+0.36, sz+side*0.004), macmpV(1.14, 0.46, 0.008))
		// Louver slats.
		for k := 0; k < 7; k++ {
			ly := canopyBaseY + 0.22 + float64(k)*0.042
			b.darkSteel.addBox(macmpV(canopyCenterX+0.32, ly, sz+side*0.012), macmpV(0.42, 0.014, 0.016))
		}
		// Recessed chrome door latch handle.
		b.chrome.addBox(macmpV(canopyCenterX-0.36, canopyBaseY+0.26, sz+side*0.014), macmpV(0.09, 0.04, 0.016))
	}

	// Front radiator wire-mesh intake grille (+X end of canopy).
	frontX := canopyCenterX + canopyLen*0.5 + 0.008
	b.darkSteel.addBox(macmpV(frontX, canopyBaseY+0.36, 0), macmpV(0.022, 0.48, 0.68))
	for k := -5; k <= 5; k++ {
		b.wireGuard.addCylinder(macmpV(frontX+0.012, canopyBaseY+0.14, float64(k)*0.055), macmpV(frontX+0.012, canopyBaseY+0.58, float64(k)*0.055), 0.004, 0.004, 6, false, false)
	}
	for k := 0; k <= 6; k++ {
		gy := canopyBaseY + 0.14 + float64(k)*0.073
		b.wireGuard.addCylinder(macmpV(frontX+0.012, gy, -0.32), macmpV(frontX+0.012, gy, 0.32), 0.004, 0.004, 6, false, false)
	}

	// Top central crane lifting bail (heavy steel eye).
	roofTopY := canopyBaseY + canopyH + 0.02
	b.darkSteel.addBox(macmpV(canopyCenterX, roofTopY+0.02, 0), macmpV(0.18, 0.04, 0.08))
	b.darkSteel.addTorus(macmpV(canopyCenterX, roofTopY+0.10, 0), macmpV(0, 0, 1), 0.065, 0.016, 18, 8)

	// Diesel exhaust stack with rain-cap flapper & intake pre-cleaner cap on roof.
	exX := canopyCenterX - 0.44
	b.finnedIron.addCylinder(macmpV(exX, roofTopY-0.02, -0.22), macmpV(exX, roofTopY+0.26, -0.22), 0.036, 0.032, 14, false, true)
	b.chrome.addCylinder(macmpV(exX, roofTopY+0.25, -0.22), macmpV(exX, roofTopY+0.27, -0.22), 0.040, 0.040, 14, true, true)
	// Intake air-cleaner mushroom cap.
	b.darkSteel.addCylinder(macmpV(exX+0.18, roofTopY-0.02, 0.20), macmpV(exX+0.18, roofTopY+0.14, 0.20), 0.032, 0.032, 12, false, true)
	b.darkSteel.addCylinder(macmpV(exX+0.18, roofTopY+0.14, 0.20), macmpV(exX+0.18, roofTopY+0.20, 0.20), 0.075, 0.068, 16, true, true)

	// --- Exposed Rear Pressure Receiver Tank & Service Control Bay (-X end) ---
	rearX := canopyCenterX - canopyLen*0.5
	// Horizontal capsule-end air-oil separator receiver tank tucked along the rear bay.
	b.tankPaint.addCapsule(macmpV(rearX-0.05, canopyBaseY+0.18, -0.22), macmpV(rearX-0.05, canopyBaseY+0.18, 0.22), 0.135, 22, 8)
	b.brass.addCylinder(macmpV(rearX-0.18, canopyBaseY+0.18, 0), macmpV(rearX-0.23, canopyBaseY+0.18, 0), 0.014, 0.012, 8, false, true)

	// Recessed rear operator control panel with twin gauges.
	panelPos := macmpV(rearX-0.01, canopyBaseY+0.52, -0.18)
	b.darkSteel.addBox(panelPos, macmpV(0.035, 0.24, 0.42))
	macmpAddPressureGauge(b, panelPos.add(macmpV(-0.022, 0.02, -0.09)), macmpV(-1, 0, 0), 0.044, rng.rangeFloat(-0.5, 0.8))
	macmpAddPressureGauge(b, panelPos.add(macmpV(-0.022, 0.02, 0.09)), macmpV(-1, 0, 0), 0.044, rng.rangeFloat(-0.8, 0.4))
	// Emergency stop red push button.
	b.accent.addCylinder(panelPos.add(macmpV(-0.018, -0.065, 0)), panelPos.add(macmpV(-0.046, -0.065, 0)), 0.022, 0.024, 14, false, true)

	// Rear heavy-duty brass service manifold with 3 quick-connect / claw valves.
	manPos := macmpV(rearX-0.06, canopyBaseY+0.44, 0.26)
	b.brass.addBox(manPos, macmpV(0.055, 0.065, 0.28))
	var couplerTip macmpVec3
	for idx, dz := range []float64{-0.09, 0, 0.09} {
		vBase := manPos.add(macmpV(-0.028, 0, dz))
		macmpAddQuickCoupler(b, vBase, macmpV(-1, 0, 0))
		// Red ball valve lever.
		b.accent.addBox(vBase.add(macmpV(-0.016, 0.032, 0)), macmpV(0.012, 0.046, 0.012))
		if idx == 2 {
			couplerTip = vBase.add(macmpV(-0.054, 0, 0))
		}
	}

	// Rear bumper bar & dual tail lights.
	b.darkSteel.addBox(macmpV(rearX-0.08, frameY-0.02, 0), macmpV(0.06, 0.08, frameW+0.08))
	for _, side := range []float64{-1, 1} {
		b.accent.addBox(macmpV(rearX-0.115, frameY-0.02, side*0.44), macmpV(0.022, 0.055, 0.14))
	}

	// --- Coiled Orange Construction Pneumatic Air Hose (-hose) ---
	if opts.Hose {
		// Side hose hanger bracket on rear-right (+Z).
		b.darkSteel.addBox(macmpV(rearX+0.12, canopyBaseY+0.34, canopyW*0.5+0.04), macmpV(0.06, 0.04, 0.09))
		macmpAddCoiledAirHose(b, rng, couplerTip, macmpV(rearX-0.02, canopyBaseY+0.30, canopyW*0.5+0.08), macmpV(1, -0.06, 0), 0.58, 0.072, 16)
	}
}

// macmpScaleAndGround scales geometry from reference dimensions to target dimensions and grounds minY strictly to 0.
func macmpScaleAndGround(buckets *macmpBuckets, refL, refW, refH, targetL, targetW, targetH float64) ([3]float64, [3]float64) {
	sx := targetL / refL
	sy := targetH / refH
	sz := targetW / refW
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	rawMinY := math.Inf(1)
	for _, m := range buckets.all() {
		for _, p := range m.positions {
			if float64(p.Y) < rawMinY {
				rawMinY = float64(p.Y)
			}
		}
	}
	if math.IsInf(rawMinY, 1) {
		return [3]float64{}, [3]float64{}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range buckets.all() {
		for i := range m.positions {
			px := float64(m.positions[i].X) * sx
			py := (float64(m.positions[i].Y) - rawMinY) * sy
			pz := float64(m.positions[i].Z) * sz
			m.positions[i] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}

			nx := float64(m.normals[i].X) * invX
			ny := float64(m.normals[i].Y) * invY
			nz := float64(m.normals[i].Z) * invZ
			n := macmpV(nx, ny, nz).norm()
			m.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}

			fx, fy, fz := float64(m.positions[i].X), float64(m.positions[i].Y), float64(m.positions[i].Z)
			if fx < bMin[0] {
				bMin[0] = fx
			}
			if fy < bMin[1] {
				bMin[1] = fy
			}
			if fz < bMin[2] {
				bMin[2] = fz
			}
			if fx > bMax[0] {
				bMax[0] = fx
			}
			if fy > bMax[1] {
				bMax[1] = fy
			}
			if fz > bMax[2] {
				bMax[2] = fz
			}
		}
	}
	return macmpCleanVec3(bMin), macmpCleanVec3(bMax)
}

func macmpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func macmpBuild(opts macmpOptions) (*scenemodel.Built, macmpReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = macmpDefaultStyle
	}
	refL, refW, refH := macmpRefDims(style)
	targetL := opts.Length
	if targetL <= 0 {
		targetL = refL
	}
	targetW := opts.Width
	if targetW <= 0 {
		targetW = refW
	}
	targetH := opts.Height
	if targetH <= 0 {
		targetH = refH
	}
	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = macmpDefaultMaterialForStyle(style)
	}

	buckets := macmpNewBuckets()
	rng := macmpNewRNG(opts.Seed)

	switch style {
	case "horizontal":
		macmpBuildHorizontal(buckets, rng, opts)
	case "vertical":
		macmpBuildVertical(buckets, rng, opts)
	case "trailer":
		macmpBuildTrailer(buckets, rng, opts)
	default:
		return nil, macmpReport{}, fmt.Errorf("gen mesh compressor: unsupported style %q", style)
	}

	bMin, bMax := macmpScaleAndGround(buckets, refL, refW, refH, targetL, targetW, targetH)
	mats := macmpBuildMaterials(matPreset)

	entries := []struct {
		mesh *macmpMesh
		mat  scenemodel.Material
	}{
		{buckets.tankPaint, mats.tankPaint},
		{buckets.darkSteel, mats.darkSteel},
		{buckets.finnedIron, mats.finnedIron},
		{buckets.chrome, mats.chrome},
		{buckets.brass, mats.brass},
		{buckets.gaugeFace, mats.gaugeFace},
		{buckets.glass, mats.glass},
		{buckets.rubber, mats.rubber},
		{buckets.hoseOrange, mats.hoseOrange},
		{buckets.wireGuard, mats.wireGuard},
		{buckets.accent, mats.accent},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	totalVerts := 0
	totalTris := 0
	for _, e := range entries {
		if len(e.mesh.positions) == 0 || len(e.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   authorwinding.FaceOutward(e.mesh.positions, e.mesh.normals, e.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("aircompressor")
	if err := root.AddChild(node); err != nil {
		return nil, macmpReport{}, fmt.Errorf("gen mesh compressor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"aircompressor": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "aircompressor",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := macmpReport{
		Style:     style,
		Material:  matPreset,
		Length:    targetL,
		Width:     targetW,
		Height:    targetH,
		Hose:      opts.Hose,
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

func macmpWriteGLB(outPath string, opts macmpOptions) (macmpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return macmpReport{}, errors.New("gen mesh compressor: output path is required")
	}
	built, rep, err := macmpBuild(opts)
	if err != nil {
		return macmpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return macmpReport{}, fmt.Errorf("gen mesh compressor: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return macmpReport{}, fmt.Errorf("gen mesh compressor: mkdir: %w", err)
	}
	if err := macmpWriteFileAtomic(outPath, glbBytes); err != nil {
		return macmpReport{}, fmt.Errorf("gen mesh compressor: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func macmpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcompressor-*.tmp")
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
