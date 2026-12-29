package meshsk

import (
	"errors"
	"flag"
	"fmt"
	"io"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	msktDefaultStyle  = "bone"
	msktDefaultWidth  = 2.6
	msktDefaultDepth  = 2.4
	msktDefaultHeight = 3.4
	msktDefaultSeed   = int64(1)
	msktMinWidth      = 0.8
	msktMaxWidth      = 12.0
	msktMinDepth      = 0.8
	msktMaxDepth      = 12.0
	msktMinHeight     = 1.2
	msktMaxHeight     = 14.0
)

// meshskullthroneCommand generates procedural dark-fantasy boss-room throne GLBs.
var MeshskullthroneCommand = &clikit.Command{
	Name:    "meshskullthrone",
	Summary: "Generate procedural dark-fantasy skull and boss-room throne GLBs (bone, warlord, lich)",
	Define:  msktDefine,
}

type msktOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Dais     bool
	Braziers bool
	Glow     bool
	Seed     int64
}

type msktReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Dais        bool       `json:"dais"`
	Braziers    bool       `json:"braziers"`
	Glow        bool       `json:"glow"`
	Seed        int64      `json:"seed"`
	Bytes       int        `json:"bytes,omitempty"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msktResult struct {
	clikit.Result
	msktReport
}

func msktDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		dais     bool
		braziers bool
		glow     bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", msktDefaultStyle, "throne `style`: bone, warlord, or lich")
	fs.Float64Var(&width, "width", msktDefaultWidth, "overall throne width in `metres` (0.8..12.0)")
	fs.Float64Var(&depth, "depth", msktDefaultDepth, "overall throne depth in `metres` (0.8..12.0)")
	fs.Float64Var(&height, "height", msktDefaultHeight, "overall throne height in `metres` (1.2..14.0)")
	fs.BoolVar(&dais, "dais", true, "include stepped stone/obsidian dais base underneath the throne")
	fs.BoolVar(&braziers, "braziers", true, "include flanking soul-fire braziers or frost-flame sconces")
	fs.BoolVar(&glow, "lit", true, "enable emissive glow on flames, runes and skull eyes")
	fs.Int64Var(&seed, "seed", msktDefaultSeed, "deterministic PRNG `seed` for skull, blade and crystal variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh skullthrone takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh skullthrone needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !msktValidStyle(styleNorm) {
			return clikit.Usagef("-style must be bone, warlord, or lich, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < msktMinWidth || width > msktMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", msktMinWidth, msktMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msktMinDepth || depth > msktMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", msktMinDepth, msktMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < msktMinHeight || height > msktMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", msktMinHeight, msktMaxHeight, height)
		}

		opts := msktOptions{
			Style:    styleNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Dais:     dais,
			Braziers: braziers,
			Glow:     glow,
			Seed:     seed,
		}

		rep, err := msktWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msktResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshskullthrone",
				Diagnostics: []diag.Diagnostic{},
			},
			msktReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s skull throne (%.2fx%.2fx%.2fm, seed=%d, verts=%d, tris=%d, mats=%d) -> %s (%d bytes)\n",
				rep.Style, rep.Width, rep.Depth, rep.Height, rep.Seed, rep.Vertices, rep.Triangles, len(rep.Materials), rep.Output, rep.Bytes)
		})
	}
}

func msktValidStyle(s string) bool {
	switch s {
	case "bone", "warlord", "lich":
		return true
	default:
		return false
	}
}

// msktRNG is a deterministic SplitMix64 PRNG so geometry is identical across platforms.
type msktRNG struct {
	state uint64
}

func msktNewRNG(seed int64) *msktRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msktRNG{state: s}
}

func (r *msktRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msktRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *msktRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// msktVec3 is a float64 3D vector for accurate procedural construction before float32 packing.
type msktVec3 struct {
	x, y, z float64
}

func (v msktVec3) add(o msktVec3) msktVec3 { return msktVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v msktVec3) sub(o msktVec3) msktVec3 { return msktVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v msktVec3) scale(s float64) msktVec3 {
	return msktVec3{v.x * s, v.y * s, v.z * s}
}
func (v msktVec3) dot(o msktVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v msktVec3) cross(o msktVec3) msktVec3 {
	return msktVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v msktVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v msktVec3) norm() msktVec3 {
	l := v.len()
	if l < 1e-12 {
		return msktVec3{0, 1, 0}
	}
	return msktVec3{v.x / l, v.y / l, v.z / l}
}

func msktRotateXYZ(v msktVec3, rx, ry, rz float64) msktVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = msktVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = msktVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = msktVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

// msktMesh accumulates triangle mesh geometry for one PBR material group.
type msktMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msktMesh) addVert(p, n msktVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msktMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msktMesh) addQuadFlat(p0, p1, p2, p3 msktVec3, u0, v0, u1, v1 float64) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2).norm()
	i0 := m.addVert(p0, n, u0, v0)
	i1 := m.addVert(p1, n, u1, v0)
	i2 := m.addVert(p2, n, u1, v1)
	i3 := m.addVert(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *msktMesh) addTriFlat(p0, p1, p2 msktVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := m.addVert(p0, n, u0, v0)
	i1 := m.addVert(p1, n, u1, v1)
	i2 := m.addVert(p2, n, u2, v2)
	m.addTri(i0, i1, i2)
}

// msktAddBox adds an oriented rectangular prism centered at (cx, cy, cz).
func msktAddBox(m *msktMesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	msktAddTaperedBox(m, cx, cy, cz, sx, sz, sx, sz, sy, rx, ry, rz)
}

// msktAddTaperedBox adds an oriented tapered prism centered at (cx, cy, cz) with bottom size (bx, bz),
// top size (tx, tz), and height h.
func msktAddTaperedBox(m *msktMesh, cx, cy, cz, bx, bz, tx, tz, h, rx, ry, rz float64) {
	hx0, hz0 := bx*0.5, bz*0.5
	hx1, hz1 := tx*0.5, tz*0.5
	hy := h * 0.5
	center := msktVec3{cx, cy, cz}

	xf := func(x, y, z float64) msktVec3 {
		return msktRotateXYZ(msktVec3{x, y, z}, rx, ry, rz).add(center)
	}

	b0 := xf(-hx0, -hy, -hz0)
	b1 := xf(hx0, -hy, -hz0)
	b2 := xf(hx0, -hy, hz0)
	b3 := xf(-hx0, -hy, hz0)

	t0 := xf(-hx1, hy, -hz1)
	t1 := xf(hx1, hy, -hz1)
	t2 := xf(hx1, hy, hz1)
	t3 := xf(-hx1, hy, hz1)

	// +Z front
	m.addQuadFlat(b3, b2, t2, t3, 0, 0, 1, 1)
	// -Z back
	m.addQuadFlat(b1, b0, t0, t1, 0, 0, 1, 1)
	// +X right
	m.addQuadFlat(b2, b1, t1, t2, 0, 0, 1, 1)
	// -X left
	m.addQuadFlat(b0, b3, t3, t0, 0, 0, 1, 1)
	// +Y top
	m.addQuadFlat(t3, t2, t1, t0, 0, 0, 1, 1)
	// -Y bottom
	m.addQuadFlat(b0, b1, b2, b3, 0, 0, 1, 1)
}

// msktAddOctagonPrism adds a vertical beveled octagonal prism (great for dais tiers and pillars).
func msktAddOctagonPrism(m *msktMesh, cx, y0, cz, rx0, rz0, rx1, rz1, h float64, segs int) {
	if segs < 4 {
		segs = 8
	}
	y1 := y0 + h
	phase := math.Pi / float64(segs)

	bot := make([]msktVec3, segs)
	top := make([]msktVec3, segs)
	for i := 0; i < segs; i++ {
		ang := phase + 2*math.Pi*float64(i)/float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = msktVec3{cx + ca*rx0, y0, cz + sa*rz0}
		top[i] = msktVec3{cx + ca*rx1, y1, cz + sa*rz1}
	}

	// Side faces (outward CCW when viewed from outside).
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuadFlat(bot[ni], bot[i], top[i], top[ni], u0, 0, u1, 1)
	}

	// Top cap (+Y).
	tc := m.addVert(msktVec3{cx, y1, cz}, msktVec3{0, 1, 0}, 0.5, 0.5)
	topIdx := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := phase + 2*math.Pi*float64(i)/float64(segs)
		topIdx[i] = m.addVert(top[i], msktVec3{0, 1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addTri(tc, topIdx[ni], topIdx[i])
	}

	// Bottom cap (-Y).
	bc := m.addVert(msktVec3{cx, y0, cz}, msktVec3{0, -1, 0}, 0.5, 0.5)
	botIdx := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := phase + 2*math.Pi*float64(i)/float64(segs)
		botIdx[i] = m.addVert(bot[i], msktVec3{0, -1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addTri(bc, botIdx[i], botIdx[ni])
	}
}

// msktBasisFromAxis returns two unit vectors orthogonal to unit vector axis.
func msktBasisFromAxis(axis msktVec3) (msktVec3, msktVec3) {
	up := msktVec3{0, 1, 0}
	if math.Abs(axis.dot(up)) > 0.92 {
		up = msktVec3{1, 0, 0}
	}
	t := up.cross(axis).norm()
	b := axis.cross(t).norm()
	return t, b
}

// msktAddCylinder adds a smooth tapered cylinder or cone between p0 and p1.
func msktAddCylinder(m *msktMesh, p0, p1 msktVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 8
	}
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-7 {
		return
	}
	axis := diff.scale(1.0 / length)
	uVec, vVec := msktBasisFromAxis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uVec.scale(ca).add(vVec.scale(sa))
		n := radial.add(axis.scale(slope)).norm()
		ring0[i] = m.addVert(p0.add(radial.scale(r0)), n, t, 0)
		ring1[i] = m.addVert(p1.add(radial.scale(r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := axis.scale(-1)
		c0 := m.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uVec.scale(ca).add(vVec.scale(sa))
			capVerts[i] = m.addVert(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(c0, capVerts[ni], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := axis
		c1 := m.addVert(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uVec.scale(ca).add(vVec.scale(sa))
			capVerts[i] = m.addVert(p1.add(radial.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(c1, capVerts[i], capVerts[ni])
		}
	}
}

// msktAddSphere adds a smooth ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func msktAddSphere(m *msktMesh, cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int, rotX, rotY, rotZ float64) {
	if latSegs < 3 {
		latSegs = 6
	}
	if lonSegs < 4 {
		lonSegs = 10
	}
	center := msktVec3{cx, cy, cz}
	invRx, invRy, invRz := 1.0/math.Max(rx, 1e-6), 1.0/math.Max(ry, 1e-6), 1.0/math.Max(rz, 1e-6)

	stride := lonSegs + 1
	verts := make([]uint32, (latSegs+1)*stride)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			lx, ly, lz := sp*ct*rx, cp*ry, sp*st*rz
			nx, ny, nz := sp*ct*invRx, cp*invRy, sp*st*invRz
			p := msktRotateXYZ(msktVec3{lx, ly, lz}, rotX, rotY, rotZ).add(center)
			n := msktRotateXYZ(msktVec3{nx, ny, nz}, rotX, rotY, rotZ).norm()
			verts[lat*stride+lon] = m.addVert(p, n, u, v)
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			i0 := verts[lat*stride+lon]
			i1 := verts[lat*stride+lon+1]
			i2 := verts[(lat+1)*stride+lon]
			i3 := verts[(lat+1)*stride+lon+1]
			if lat > 0 {
				m.addTri(i0, i1, i2)
			}
			if lat < latSegs-1 {
				m.addTri(i1, i3, i2)
			}
		}
	}
}

// msktAddTube sweeps a variable-radius circular cross-section along pts using parallel transport frames.
func msktAddTube(m *msktMesh, pts []msktVec3, radii []float64, radialSegs int, capEnds bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if radialSegs < 3 {
		radialSegs = 8
	}

	tangents := make([]msktVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t msktVec3
		switch {
		case i == 0:
			t = pts[1].sub(pts[0])
		case i == nPts-1:
			t = pts[nPts-1].sub(pts[nPts-2])
		default:
			t = pts[i+1].sub(pts[i-1])
		}
		tangents[i] = t.norm()
	}

	uFrames := make([]msktVec3, nPts)
	vFrames := make([]msktVec3, nPts)
	uFrames[0], vFrames[0] = msktBasisFromAxis(tangents[0])
	for i := 1; i < nPts; i++ {
		// Parallel transport previous normal frame onto the new tangent plane.
		prevU := uFrames[i-1]
		t := tangents[i]
		proj := prevU.sub(t.scale(prevU.dot(t)))
		if proj.len() < 1e-6 {
			uFrames[i], vFrames[i] = msktBasisFromAxis(t)
		} else {
			uFrames[i] = proj.norm()
			vFrames[i] = t.cross(uFrames[i]).norm()
		}
	}

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		rings[i] = make([]uint32, radialSegs+1)
		vCoord := float64(i) / float64(nPts-1)
		r := radii[i]
		for j := 0; j <= radialSegs; j++ {
			uCoord := float64(j) / float64(radialSegs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uFrames[i].scale(ca).add(vFrames[i].scale(sa))
			p := pts[i].add(radial.scale(r))
			rings[i][j] = m.addVert(p, radial, uCoord, vCoord)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}

	if capEnds && radii[0] > 1e-6 {
		n0 := tangents[0].scale(-1)
		c0 := m.addVert(pts[0], n0, 0.5, 0.5)
		cap0 := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(radialSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uFrames[0].scale(ca).add(vFrames[0].scale(sa))
			cap0[j] = m.addVert(pts[0].add(radial.scale(radii[0])), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			nj := (j + 1) % radialSegs
			m.addTri(c0, cap0[nj], cap0[j])
		}
	}
	if capEnds && radii[nPts-1] > 1e-6 {
		last := nPts - 1
		n1 := tangents[last]
		c1 := m.addVert(pts[last], n1, 0.5, 0.5)
		cap1 := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(radialSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uFrames[last].scale(ca).add(vFrames[last].scale(sa))
			cap1[j] = m.addVert(pts[last].add(radial.scale(radii[last])), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			nj := (j + 1) % radialSegs
			m.addTri(c1, cap1[j], cap1[nj])
		}
	}
}

// msktAddStylizedSkull builds an authentic stylized dark-fantasy skull facing +Z (before yaw/pitch/roll).
func msktAddStylizedSkull(bone, dark, glowMesh *msktMesh, cx, cy, cz, scale, yaw, pitch, roll float64, withJaw, glowEyes bool) {
	center := msktVec3{cx, cy, cz}
	place := func(lx, ly, lz float64) msktVec3 {
		return msktRotateXYZ(msktVec3{lx * scale, ly * scale, lz * scale}, pitch, yaw, roll).add(center)
	}

	// Cranium dome.
	pCranium := place(0, 0.16, -0.04)
	msktAddSphere(bone, pCranium.x, pCranium.y, pCranium.z, 0.44*scale, 0.48*scale, 0.50*scale, 6, 10, pitch, yaw, roll)

	// Pronounced brow ridge.
	pBrow := place(0, 0.14, 0.34)
	msktAddBox(bone, pBrow.x, pBrow.y, pBrow.z, 0.64*scale, 0.14*scale, 0.22*scale, pitch, yaw, roll)

	// Left and right zygomatic cheekbones.
	for _, side := range []float64{-1, 1} {
		pCheek := place(side*0.26, -0.05, 0.30)
		msktAddSphere(bone, pCheek.x, pCheek.y, pCheek.z, 0.16*scale, 0.14*scale, 0.18*scale, 5, 8, pitch, yaw, roll)
	}

	// Maxilla / upper jaw snout.
	pSnout := place(0, -0.22, 0.29)
	msktAddTaperedBox(bone, pSnout.x, pSnout.y, pSnout.z, 0.36*scale, 0.24*scale, 0.44*scale, 0.28*scale, 0.22*scale, pitch, yaw, roll)

	// Sculpted upper teeth nubs.
	for _, tx := range []float64{-0.12, -0.04, 0.04, 0.12} {
		pTooth := place(tx, -0.35, 0.38)
		msktAddBox(bone, pTooth.x, pTooth.y, pTooth.z, 0.055*scale, 0.09*scale, 0.06*scale, pitch, yaw, roll)
	}

	// Optional lower mandible.
	if withJaw {
		pJaw := place(0, -0.45, 0.20)
		msktAddTaperedBox(bone, pJaw.x, pJaw.y, pJaw.z, 0.30*scale, 0.26*scale, 0.40*scale, 0.32*scale, 0.14*scale, pitch, yaw, roll)
	}

	// Deep recessed dark eye sockets + nasal cavity.
	for _, side := range []float64{-1, 1} {
		pEye := place(side*0.16, 0.04, 0.38)
		msktAddSphere(dark, pEye.x, pEye.y, pEye.z, 0.11*scale, 0.10*scale, 0.10*scale, 5, 8, pitch, yaw, roll)
		if glowEyes && glowMesh != nil {
			pGlow := place(side*0.16, 0.04, 0.43)
			msktAddSphere(glowMesh, pGlow.x, pGlow.y, pGlow.z, 0.045*scale, 0.045*scale, 0.045*scale, 4, 6, pitch, yaw, roll)
		}
	}
	pNose := place(0, -0.10, 0.41)
	msktAddTaperedBox(dark, pNose.x, pNose.y, pNose.z, 0.11*scale, 0.08*scale, 0.03*scale, 0.06*scale, 0.13*scale, pitch, yaw, roll)
}

// msktAddFlame adds a sculpted multi-tongue flame cluster rising from (cx, cy, cz).
func msktAddFlame(m *msktMesh, cx, cy, cz, radius, height float64, rng *msktRNG) {
	// Central flame spire with subtle twist.
	nSegs := 6
	pts := make([]msktVec3, nSegs)
	rads := make([]float64, nSegs)
	leanX := rng.rangeF(-0.12, 0.12) * radius
	leanZ := rng.rangeF(-0.12, 0.12) * radius
	for i := 0; i < nSegs; i++ {
		t := float64(i) / float64(nSegs-1)
		sway := math.Sin(t*math.Pi*1.4) * radius * 0.18
		pts[i] = msktVec3{
			cx + sway + leanX*t,
			cy + height*t,
			cz + math.Cos(t*math.Pi)*radius*0.10 + leanZ*t,
		}
		rads[i] = radius * math.Pow(1.0-t, 0.85) * (0.75 + 0.35*math.Sin(t*math.Pi))
	}
	rads[nSegs-1] = 0.002
	msktAddTube(m, pts, rads, 7, true)

	// 4 outer curling flame tongues.
	for k := 0; k < 4; k++ {
		ang := float64(k)*math.Pi*0.5 + rng.rangeF(-0.35, 0.35)
		lickH := height * rng.rangeF(0.55, 0.82)
		lickR := radius * rng.rangeF(0.32, 0.46)
		offR := radius * 0.46
		lPts := make([]msktVec3, 5)
		lRad := make([]float64, 5)
		for i := 0; i < 5; i++ {
			t := float64(i) / 4.0
			curR := offR * (1.0 - 0.55*t)
			curl := ang + t*0.55
			lPts[i] = msktVec3{
				cx + math.Cos(curl)*curR,
				cy + lickH*t,
				cz + math.Sin(curl)*curR,
			}
			lRad[i] = lickR * (1.0 - t*0.92)
		}
		lRad[4] = 0.002
		msktAddTube(m, lPts, lRad, 6, true)
	}
}

// msktAddGreatsword adds a forged greatsword starting at base (pommel/hilt end) extending along unit dir.
func msktAddGreatsword(iron, accent *msktMesh, base, dir msktVec3, length, bladeW, guardW float64) {
	axis := dir.norm()
	side, thick := msktBasisFromAxis(axis)

	gripLen := length * 0.18
	guardPos := base.add(axis.scale(gripLen))
	bladeStart := guardPos.add(axis.scale(length * 0.03))
	bladeTip := base.add(axis.scale(length))
	bladeMid := bladeStart.add(axis.scale(length * 0.62))

	// Pommel & grip.
	msktAddSphere(accent, base.x, base.y, base.z, bladeW*0.55, bladeW*0.55, bladeW*0.55, 4, 6, 0, 0, 0)
	msktAddCylinder(iron, base, guardPos, bladeW*0.28, bladeW*0.32, 6, true, true)

	// Crossguard bar.
	g0 := guardPos.sub(side.scale(guardW * 0.5))
	g1 := guardPos.add(side.scale(guardW * 0.5))
	msktAddCylinder(accent, g0, g1, bladeW*0.34, bladeW*0.34, 6, true, true)

	// Diamond-section blade: 4 ridge points at start, mid, and pointed tip.
	bw0, bt0 := bladeW*0.50, bladeW*0.18
	bw1, bt1 := bladeW*0.38, bladeW*0.14

	ring := func(p msktVec3, w, t float64) [4]msktVec3 {
		return [4]msktVec3{
			p.add(side.scale(w)),
			p.add(thick.scale(t)),
			p.sub(side.scale(w)),
			p.sub(thick.scale(t)),
		}
	}
	r0 := ring(bladeStart, bw0, bt0)
	r1 := ring(bladeMid, bw1, bt1)

	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		iron.addQuadFlat(r0[i], r0[ni], r1[ni], r1[i], 0, 0, 1, 0.75)
		iron.addTriFlat(r1[i], r1[ni], bladeTip, 0, 0.75, 1, 0.75, 0.5, 1.0)
	}
}

// msktAddCrystalSpire adds a faceted glacial crystal prism with a chiseled pyramidal apex.
func msktAddCrystalSpire(m *msktMesh, base, dir msktVec3, radius, height float64, sides int) {
	if sides < 5 {
		sides = 6
	}
	axis := dir.norm()
	uVec, vVec := msktBasisFromAxis(axis)
	shaftH := height * 0.74
	mid := base.add(axis.scale(shaftH))
	tip := base.add(axis.scale(height))

	bot := make([]msktVec3, sides)
	top := make([]msktVec3, sides)
	for i := 0; i < sides; i++ {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uVec.scale(ca).add(vVec.scale(sa))
		bot[i] = base.add(radial.scale(radius * 0.92))
		top[i] = mid.add(radial.scale(radius * 1.04))
	}

	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		m.addQuadFlat(bot[i], bot[ni], top[ni], top[i], u0, 0, u1, 0.75)
		m.addTriFlat(top[i], top[ni], tip, u0, 0.75, u1, 0.75, (u0+u1)*0.5, 1.0)
	}

	// Base cap.
	n0 := axis.scale(-1)
	c0 := m.addVert(base, n0, 0.5, 0.5)
	capV := make([]uint32, sides)
	for i := 0; i < sides; i++ {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		capV[i] = m.addVert(bot[i], n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < sides; i++ {
		ni := (i + 1) % sides
		m.addTri(c0, capV[ni], capV[i])
	}
}

// msktAddTatteredCloth adds a draped front cloth runner with jagged tattered bottom strips.
func msktAddTatteredCloth(m *msktMesh, cx, topY, frontZ, width, dropH, thickness float64, strips int, rng *msktRNG) {
	if strips < 3 {
		strips = 5
	}
	// Upper solid drape panel.
	solidH := dropH * 0.58
	msktAddBox(m, cx, topY-solidH*0.5, frontZ, width, solidH, thickness, 0, 0, 0)

	// Jagged tattered hanging strips along the bottom hem.
	stripW := width / float64(strips)
	for i := 0; i < strips; i++ {
		sx := cx - width*0.5 + (float64(i)+0.5)*stripW
		extraH := dropH * rng.rangeF(0.18, 0.45)
		topStripY := topY - solidH
		botStripY := topStripY - extraH
		wHalf := stripW * rng.rangeF(0.32, 0.46)
		tipShift := stripW * rng.rangeF(-0.18, 0.18)

		p0 := msktVec3{sx - wHalf, topStripY, frontZ + thickness*0.5}
		p1 := msktVec3{sx + wHalf, topStripY, frontZ + thickness*0.5}
		pTip := msktVec3{sx + tipShift, botStripY, frontZ + thickness*0.5 + rng.rangeF(-0.015, 0.02)}
		m.addTriFlat(p0, pTip, p1, 0, 0, 0.5, 1, 1, 0)
	}
}

// msktAddBrazier builds a flanking soul-fire brazier / ember basket / frost-flame sconce.
func msktAddBrazier(stone, metal, accent, flame *msktMesh, cx, baseY, cz, scale float64, style string, glow bool, rng *msktRNG) {
	pedH := 0.92 * scale
	bowlY := baseY + pedH
	bowlR := 0.23 * scale

	switch style {
	case "bone":
		// Stepped stone foot + 3 curved bone tripod struts + horned iron bowl.
		msktAddOctagonPrism(stone, cx, baseY, cz, 0.24*scale, 0.24*scale, 0.18*scale, 0.18*scale, 0.14*scale, 8)
		for k := 0; k < 3; k++ {
			ang := float64(k)*2*math.Pi/3.0 + math.Pi/6.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts := []msktVec3{
				{cx + ca*0.18*scale, baseY + 0.12*scale, cz + sa*0.18*scale},
				{cx + ca*0.09*scale, baseY + pedH*0.52, cz + sa*0.09*scale},
				{cx + ca*0.21*scale, bowlY, cz + sa*0.21*scale},
			}
			rads := []float64{0.042 * scale, 0.032 * scale, 0.038 * scale}
			msktAddTube(accent, pts, rads, 6, true)
		}
		msktAddCylinder(metal, msktVec3{cx, bowlY - 0.12*scale, cz}, msktVec3{cx, bowlY + 0.08*scale, cz}, 0.10*scale, bowlR, 10, true, true)
		// Outer rim horns.
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			ca, sa := math.Cos(ang), math.Sin(ang)
			p0 := msktVec3{cx + ca*bowlR*0.95, bowlY + 0.05*scale, cz + sa*bowlR*0.95}
			p1 := msktVec3{cx + ca*bowlR*1.35, bowlY + 0.20*scale, cz + sa*bowlR*1.35}
			msktAddCylinder(metal, p0, p1, 0.028*scale, 0.005*scale, 5, true, true)
		}
	case "warlord":
		// Heavy octagonal obsidian pillar + spiked iron fire basket.
		msktAddOctagonPrism(stone, cx, baseY, cz, 0.25*scale, 0.25*scale, 0.20*scale, 0.20*scale, 0.16*scale, 8)
		msktAddOctagonPrism(stone, cx, baseY+0.16*scale, cz, 0.15*scale, 0.15*scale, 0.13*scale, 0.13*scale, pedH-0.22*scale, 8)
		msktAddOctagonPrism(metal, cx, bowlY-0.08*scale, cz, 0.16*scale, 0.16*scale, bowlR*1.12, bowlR*1.12, 0.22*scale, 8)
		for k := 0; k < 6; k++ {
			ang := float64(k) * math.Pi / 3.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			p0 := msktVec3{cx + ca*bowlR*1.05, bowlY + 0.04*scale, cz + sa*bowlR*1.05}
			p1 := msktVec3{cx + ca*bowlR*1.28, bowlY + 0.24*scale, cz + sa*bowlR*1.28}
			msktAddCylinder(metal, p0, p1, 0.025*scale, 0.004*scale, 5, true, true)
		}
	case "lich":
		// Fluted obsidian sconce pillar + crystalline glacial calyx.
		msktAddOctagonPrism(stone, cx, baseY, cz, 0.23*scale, 0.23*scale, 0.15*scale, 0.15*scale, 0.16*scale, 6)
		msktAddOctagonPrism(stone, cx, baseY+0.16*scale, cz, 0.12*scale, 0.12*scale, 0.10*scale, 0.10*scale, pedH-0.20*scale, 6)
		msktAddOctagonPrism(metal, cx, bowlY-0.06*scale, cz, 0.13*scale, 0.13*scale, bowlR, bowlR, 0.14*scale, 6)
		for k := 0; k < 6; k++ {
			ang := float64(k) * math.Pi / 3.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			baseP := msktVec3{cx + ca*bowlR*0.75, bowlY - 0.02*scale, cz + sa*bowlR*0.75}
			dir := msktVec3{ca * 0.42, 0.90, sa * 0.42}
			msktAddCrystalSpire(accent, baseP, dir, 0.055*scale, 0.30*scale, 5)
		}
	}

	if glow && flame != nil {
		msktAddFlame(flame, cx, bowlY+0.08*scale, cz, bowlR*0.72, 0.42*scale, rng)
	}
}

type msktMatGroup struct {
	mesh *msktMesh
	mat  scenemodel.Material
}

func msktBuildScene(opts msktOptions) (*scenemodel.Built, msktReport, error) {
	if !msktValidStyle(opts.Style) {
		return nil, msktReport{}, fmt.Errorf("gen mesh skullthrone: unknown style %q", opts.Style)
	}

	rng := msktNewRNG(opts.Seed)
	W, D, H := opts.Width, opts.Depth, opts.Height

	// Shared material buckets; each style populates the relevant ones.
	boneMesh := &msktMesh{}
	stoneMesh := &msktMesh{}
	ironMesh := &msktMesh{}
	clothMesh := &msktMesh{}
	iceOrTrimMesh := &msktMesh{}
	darkMesh := &msktMesh{}
	flameMesh := &msktMesh{}

	// Stepped dais height (zero when -dais=false).
	daisH := 0.0
	if opts.Dais {
		daisH = H * 0.15
		msktBuildDais(stoneMesh, ironMesh, boneMesh, iceOrTrimMesh, darkMesh, W, D, daisH, opts.Style, rng)
	}

	// Core throne dimensions derived from W, D, H.
	seatW := W * 0.46
	seatD := D * 0.44
	seatH := H * 0.18
	seatZ := -D * 0.04
	seatBaseY := daisH
	seatTopY := seatBaseY + seatH
	backH := H - seatTopY
	backZ := seatZ - seatD*0.44

	switch opts.Style {
	case "bone":
		msktBuildBoneThrone(boneMesh, stoneMesh, ironMesh, clothMesh, darkMesh, flameMesh,
			W, D, H, daisH, seatW, seatD, seatH, seatZ, seatTopY, backH, backZ, opts.Glow, rng)
	case "warlord":
		msktBuildWarlordThrone(stoneMesh, ironMesh, iceOrTrimMesh, clothMesh, boneMesh, darkMesh, flameMesh,
			W, D, H, daisH, seatW, seatD, seatH, seatZ, seatTopY, backH, backZ, opts.Glow, rng)
	case "lich":
		msktBuildLichThrone(iceOrTrimMesh, stoneMesh, ironMesh, boneMesh, clothMesh, darkMesh, flameMesh,
			W, D, H, daisH, seatW, seatD, seatH, seatZ, seatTopY, backH, backZ, opts.Glow, rng)
	}

	// Flanking braziers or frost-flame sconces.
	if opts.Braziers {
		bScale := math.Min(W/2.6, H/3.4)
		bx := W * 0.38
		bz := seatZ + seatD*0.32
		by := daisH
		if opts.Dais {
			by = daisH * 0.67
		}
		accentForBrazier := boneMesh
		if opts.Style == "lich" {
			accentForBrazier = iceOrTrimMesh
		}
		for _, side := range []float64{-1, 1} {
			msktAddBrazier(stoneMesh, ironMesh, accentForBrazier, flameMesh, side*bx, by, bz, bScale, opts.Style, opts.Glow, rng)
		}
	}

	groups := msktBuildMaterials(opts.Style, opts.Glow, boneMesh, stoneMesh, ironMesh, clothMesh, iceOrTrimMesh, darkMesh, flameMesh)

	// Ground all non-empty meshes cleanly onto Y = 0.
	minY := math.Inf(1)
	for _, g := range groups {
		for _, p := range g.mesh.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, g := range groups {
			for i := range g.mesh.positions {
				g.mesh.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	hasEmissive := false
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		if g.mat.Emissive.X > 0 || g.mat.Emissive.Y > 0 || g.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("skull_throne")
	if err := root.AddChild(node); err != nil {
		return nil, msktReport{}, fmt.Errorf("gen mesh skullthrone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"skull_throne": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "skull_throne",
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

	rep := msktReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Dais:        opts.Dais,
		Braziers:    opts.Braziers,
		Glow:        opts.Glow,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   msktCleanVec3(bMin),
		BoundsMax:   msktCleanVec3(bMax),
	}
	return built, rep, nil
}

// msktBuildDais constructs the 3-tier stepped dais with style-specific corner accents.
func msktBuildDais(stone, iron, bone, iceOrTrim, dark *msktMesh, W, D, daisH float64, style string, rng *msktRNG) {
	tiers := 3
	tierH := daisH / float64(tiers)
	segs := 8
	if style == "lich" {
		segs = 6
	}
	for i := 0; i < tiers; i++ {
		frac := 1.0 - float64(i)*0.14
		rx0 := W * 0.50 * frac
		rz0 := D * 0.50 * frac
		rx1 := rx0 * 0.96
		rz1 := rz0 * 0.96
		y0 := float64(i) * tierH
		msktAddOctagonPrism(stone, 0, y0, 0, rx0, rz0, rx1, rz1, tierH, segs)

		// Front step trim plate.
		msktAddBox(iron, 0, y0+tierH*0.92, rz1*0.92, rx1*0.85, tierH*0.14, 0.06, 0, 0, 0)
	}

	// Style-specific dais edge detailing.
	switch style {
	case "bone":
		// Piles of stylized skulls clustered along the front-left and front-right plinth steps.
		skullScale := math.Min(W, D) * 0.068
		for _, side := range []float64{-1, 1} {
			baseX := side * W * 0.30
			baseZ := D * 0.28
			for k := 0; k < 4; k++ {
				ox := rng.rangeF(-0.14, 0.14) * W * 0.5
				oz := rng.rangeF(-0.10, 0.12) * D * 0.5
				oy := daisH*0.33 + skullScale*0.42
				if k == 3 {
					oy += skullScale * 0.62
				}
				yaw := side*rng.rangeF(0.2, 0.9) + rng.rangeF(-0.4, 0.4)
				pitch := rng.rangeF(-0.25, 0.22)
				roll := rng.rangeF(-0.30, 0.30)
				msktAddStylizedSkull(bone, dark, nil, baseX+ox, oy, baseZ+oz, skullScale*rng.rangeF(0.85, 1.15), yaw, pitch, roll, false, false)
			}
		}
	case "warlord":
		// Bolted iron corner spikes around the second dais tier.
		for k := 0; k < 6; k++ {
			ang := float64(k)*math.Pi/3.0 + math.Pi/6.0
			px := math.Cos(ang) * W * 0.42
			pz := math.Sin(ang) * D * 0.42
			msktAddCylinder(iron, msktVec3{px, daisH * 0.65, pz}, msktVec3{px * 1.08, daisH * 1.55, pz * 1.08}, 0.045, 0.005, 5, true, true)
		}
	case "lich":
		// Translucent glacial crystal clusters erupting from the dais corners.
		for k := 0; k < 6; k++ {
			ang := float64(k) * math.Pi / 3.0
			px := math.Cos(ang) * W * 0.43
			pz := math.Sin(ang) * D * 0.43
			cH := daisH * rng.rangeF(1.4, 2.3)
			cR := math.Min(W, D) * rng.rangeF(0.032, 0.050)
			dir := msktVec3{math.Cos(ang) * 0.35, 0.92, math.Sin(ang) * 0.35}
			msktAddCrystalSpire(iceOrTrim, msktVec3{px, daisH * 0.35, pz}, dir, cR, cH, 6)
		}
	}
}

// msktBuildBoneThrone builds the Necromancer Bone & Skull Throne.
func msktBuildBoneThrone(bone, stone, iron, cloth, dark, flame *msktMesh,
	W, D, H, daisH, seatW, seatD, seatH, seatZ, seatTopY, backH, backZ float64, glow bool, rng *msktRNG) {

	// 1. Carved stone seat plinth & iron base brackets.
	msktAddTaperedBox(stone, 0, daisH+seatH*0.5, seatZ, seatW*1.08, seatD*1.08, seatW, seatD, seatH, 0, 0, 0)
	msktAddBox(iron, 0, daisH+seatH*0.12, seatZ, seatW*1.12, seatH*0.14, seatD*1.12, 0, 0, 0)

	// Corner bone pillars supporting the seat.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * seatW * 0.48
			pz := seatZ + sz*seatD*0.46
			msktAddCylinder(bone, msktVec3{px, daisH, pz}, msktVec3{px, seatTopY + seatH*0.1, pz}, 0.075, 0.068, 8, true, true)
			msktAddSphere(bone, px, daisH+0.07, pz, 0.095, 0.07, 0.095, 4, 6, 0, 0, 0)
		}
	}

	// Front plinth medallion skull.
	medScale := seatW * 0.16
	msktAddStylizedSkull(bone, dark, flame, 0, daisH+seatH*0.52, seatZ+seatD*0.52, medScale, 0, 0, 0, false, glow)

	// 2. Tattered crimson velvet seat cushion & front drape.
	cushH := seatH * 0.20
	msktAddTaperedBox(cloth, 0, seatTopY+cushH*0.5, seatZ+seatD*0.03, seatW*0.86, seatD*0.84, seatW*0.82, seatD*0.80, cushH, 0, 0, 0)
	msktAddTatteredCloth(cloth, 0, seatTopY+cushH*0.2, seatZ+seatD*0.49, seatW*0.58, seatH*0.72, 0.03, 5, rng)

	// 3. Skull-topped curved bone armrests.
	armH := backH * 0.24
	armY := seatTopY + armH
	for _, side := range []float64{-1, 1} {
		ax := side * seatW * 0.50
		// Curved bone rail from backrest to front armrest.
		pts := []msktVec3{
			{ax, armY + armH*0.18, backZ + 0.04},
			{ax + side*0.04, armY + armH*0.06, seatZ},
			{ax + side*0.06, armY, seatZ + seatD*0.46},
		}
		rads := []float64{0.065, 0.056, 0.062}
		msktAddTube(bone, pts, rads, 8, true)

		// Front femur-like vertical support strut.
		msktAddCylinder(bone, msktVec3{ax + side*0.04, seatTopY, seatZ + seatD*0.40},
			msktVec3{ax + side*0.05, armY - 0.02, seatZ + seatD*0.42}, 0.055, 0.050, 8, true, true)
		// Mid rib strut.
		msktAddCylinder(bone, msktVec3{ax + side*0.02, seatTopY, seatZ + seatD*0.08},
			msktVec3{ax + side*0.03, armY + 0.02, seatZ + seatD*0.08}, 0.042, 0.038, 6, true, true)

		// Large focal skull perched on each armrest front!
		armSkullScale := seatW * 0.16
		msktAddStylizedSkull(bone, dark, flame, ax+side*0.06, armY+armSkullScale*0.36, seatZ+seatD*0.49,
			armSkullScale, side*0.18, -0.06, 0, true, glow)
	}

	// 4. Towering ribbed vertebra backrest.
	spineTopY := seatTopY + backH*0.86
	nVerts := 10
	for i := 0; i < nVerts; i++ {
		t := float64(i) / float64(nVerts-1)
		vy := seatTopY + 0.08 + t*(spineTopY-seatTopY-0.08)
		vz := backZ - math.Sin(t*math.Pi)*0.12
		vRad := seatW * (0.11 - 0.03*t)
		// Vertebra centrum drum.
		msktAddCylinder(bone, msktVec3{0, vy - 0.05, vz}, msktVec3{0, vy + 0.05, vz}, vRad, vRad*0.92, 8, true, true)
		// Dorsal spinous fin protruding backward.
		msktAddTaperedBox(bone, 0, vy, vz-vRad*1.15, vRad*0.55, vRad*0.95, vRad*0.25, vRad*0.45, 0.09, -0.25, 0, 0)
	}

	// Crimson velvet backrest runner banner behind the spine.
	msktAddBox(cloth, 0, seatTopY+backH*0.40, backZ+0.03, seatW*0.52, backH*0.72, 0.035, 0, 0, 0)

	// Flanking vertical bone pillars curving inward toward the crown.
	for _, side := range []float64{-1, 1} {
		pts := make([]msktVec3, 6)
		rads := make([]float64, 6)
		for i := 0; i < 6; i++ {
			t := float64(i) / 5.0
			px := side * seatW * (0.48 + 0.12*math.Sin(t*math.Pi) - 0.22*t*t)
			py := seatTopY + t*backH*0.84
			pz := backZ - 0.04*math.Sin(t*math.Pi)
			pts[i] = msktVec3{px, py, pz}
			rads[i] = seatW * (0.072 - 0.024*t)
		}
		msktAddTube(bone, pts, rads, 8, true)
	}

	// 5. Arched curved ribcage fanning out from the central vertebra spine.
	nRibs := 6
	for i := 0; i < nRibs; i++ {
		t := float64(i) / float64(nRibs-1)
		ry := seatTopY + backH*(0.16+0.64*t)
		ribSpread := seatW * (0.58 + 0.34*math.Sin(t*math.Pi*0.85))
		ribForward := seatD * (0.28 + 0.22*math.Sin(t*math.Pi))
		ribLift := backH * 0.08 * (0.4 + t)
		for _, side := range []float64{-1, 1} {
			pts := make([]msktVec3, 6)
			rads := make([]float64, 6)
			for j := 0; j < 6; j++ {
				u := float64(j) / 5.0
				px := side * ribSpread * math.Sin(u*math.Pi*0.62)
				py := ry + ribLift*math.Sin(u*math.Pi*0.8) + 0.04*u*u
				pz := backZ - 0.05*math.Sin(u*math.Pi*0.5) + ribForward*u*u
				pts[j] = msktVec3{px, py, pz}
				rads[j] = seatW * (0.048*(1.0-0.65*u) + 0.010)
			}
			msktAddTube(bone, pts, rads, 7, true)
		}
	}

	// 6. Crowning twin demon horns & apex keystone skull.
	crownY := seatTopY + backH*0.80
	for _, side := range []float64{-1, 1} {
		pts := make([]msktVec3, 8)
		rads := make([]float64, 8)
		jitter := rng.rangeF(-0.04, 0.04)
		for j := 0; j < 8; j++ {
			u := float64(j) / 7.0
			ang := u * math.Pi * 0.92
			px := side * seatW * (0.24 + 0.56*math.Sin(ang*0.78) - 0.24*u*u)
			py := crownY + backH*0.26*math.Pow(u, 0.85) + jitter*u
			pz := backZ + 0.22*math.Sin(ang) + 0.14*u*u
			pts[j] = msktVec3{px, py, pz}
			rads[j] = seatW * (0.078*math.Pow(1.0-u, 0.78) + 0.008)
		}
		msktAddTube(bone, pts, rads, 8, true)
	}

	// Apex crowned necromancer skull at the top of the spine.
	apexScale := seatW * 0.24
	msktAddStylizedSkull(bone, dark, flame, 0, spineTopY+apexScale*0.18, backZ+0.10, apexScale, 0, -0.05, 0, true, glow)
	// Iron crown spikes atop the apex skull.
	for k := -2; k <= 2; k++ {
		ang := float64(k) * 0.28
		p0 := msktVec3{math.Sin(ang) * apexScale * 0.36, spineTopY + apexScale*0.55, backZ + 0.10 + math.Cos(ang)*apexScale*0.24}
		p1 := msktVec3{math.Sin(ang) * apexScale * 0.54, spineTopY + apexScale*0.95 - math.Abs(float64(k))*apexScale*0.08, backZ + 0.10 + math.Cos(ang)*apexScale*0.32}
		msktAddCylinder(iron, p0, p1, 0.024, 0.004, 5, true, true)
	}
}

// msktBuildWarlordThrone builds the Obsidian Warlord Iron-Sword Throne.
func msktBuildWarlordThrone(stone, iron, bronze, cloth, bone, dark, flame *msktMesh,
	W, D, H, daisH, seatW, seatD, seatH, seatZ, seatTopY, backH, backZ float64, glow bool, rng *msktRNG) {

	// 1. Angular obsidian & iron-clad seat block.
	msktAddTaperedBox(stone, 0, daisH+seatH*0.5, seatZ, seatW*1.14, seatD*1.12, seatW*1.02, seatD*1.02, seatH, 0, 0, 0)
	// Heavy riveted iron corner plates.
	for _, sx := range []float64{-1, 1} {
		msktAddBox(iron, sx*seatW*0.53, daisH+seatH*0.5, seatZ, 0.08, seatH*0.96, seatD*1.06, 0, 0, 0)
		msktAddBox(bronze, sx*seatW*0.56, daisH+seatH*0.82, seatZ+seatD*0.44, 0.06, 0.08, 0.08, 0, 0, 0)
	}
	// Front bronze war-emblem plate.
	msktAddTaperedBox(bronze, 0, daisH+seatH*0.52, seatZ+seatD*0.54, seatW*0.24, 0.05, seatW*0.34, 0.05, seatH*0.56, 0, 0, 0)

	// 2. Dark oxblood leather/velvet cushion & front war banner.
	cushH := seatH * 0.18
	msktAddTaperedBox(cloth, 0, seatTopY+cushH*0.5, seatZ+seatD*0.02, seatW*0.86, seatD*0.84, seatW*0.82, seatD*0.80, cushH, 0, 0, 0)
	msktAddTatteredCloth(cloth, 0, seatTopY+cushH*0.15, seatZ+seatD*0.51, seatW*0.46, seatH*0.64, 0.03, 4, rng)

	// 3. Chained forged-iron armrests with spiked elbow guards.
	armH := backH * 0.25
	armY := seatTopY + armH
	for _, side := range []float64{-1, 1} {
		ax := side * seatW * 0.52
		// Heavy iron armrest slab & vertical front/rear supports.
		msktAddBox(iron, ax, armY, seatZ+seatD*0.04, 0.16, 0.10, seatD*0.96, 0, 0, 0)
		msktAddBox(stone, ax, seatTopY+armH*0.48, seatZ+seatD*0.36, 0.14, armH*0.92, 0.18, 0, 0, 0)
		msktAddBox(stone, ax, seatTopY+armH*0.48, seatZ-seatD*0.32, 0.14, armH*0.92, 0.18, 0, 0, 0)

		// Spiked iron knuckles at the front of the armrest.
		for k := -1; k <= 1; k++ {
			p0 := msktVec3{ax + float64(k)*0.045, armY + 0.04, seatZ + seatD*0.48}
			p1 := msktVec3{ax + float64(k)*0.065, armY + 0.14, seatZ + seatD*0.64}
			msktAddCylinder(iron, p0, p1, 0.024, 0.004, 5, true, true)
		}

		// Hanging catenary iron chain from armrest front down to dais anchor ring.
		chainPts := make([]msktVec3, 9)
		chainRad := make([]float64, 9)
		pStart := msktVec3{ax + side*0.08, armY - 0.02, seatZ + seatD*0.46}
		pEnd := msktVec3{ax + side*0.24, daisH + 0.06, seatZ + seatD*0.62}
		for i := 0; i < 9; i++ {
			t := float64(i) / 8.0
			sag := math.Sin(t*math.Pi) * 0.18
			chainPts[i] = msktVec3{
				pStart.x + (pEnd.x-pStart.x)*t + side*sag*0.35,
				pStart.y + (pEnd.y-pStart.y)*t - sag,
				pStart.z + (pEnd.z-pStart.z)*t + sag*0.25,
			}
			// Alternating thick/thin radius evokes forged chain links.
			if i%2 == 0 {
				chainRad[i] = 0.030
			} else {
				chainRad[i] = 0.018
			}
		}
		msktAddTube(iron, chainPts, chainRad, 6, true)
		// Anchor ring on dais.
		msktAddSphere(bronze, pEnd.x, pEnd.y, pEnd.z, 0.055, 0.055, 0.055, 4, 6, 0, 0, 0)

		// Impaled trophy skull on a short iron pike beside the throne base.
		pikeX := side * (seatW*0.68 + 0.08)
		pikeZ := seatZ - seatD*0.08
		pikeTop := seatTopY + armH*0.55
		msktAddCylinder(iron, msktVec3{pikeX, daisH, pikeZ}, msktVec3{pikeX, pikeTop + 0.14, pikeZ}, 0.026, 0.008, 6, true, true)
		msktAddStylizedSkull(bone, dark, flame, pikeX, pikeTop-0.02, pikeZ, seatW*0.13, side*0.35, -0.10, rng.rangeF(-0.12, 0.12), false, glow)
	}

	// 4. Heavy obsidian & iron backrest slab with bronze spine.
	slabH := backH * 0.72
	msktAddTaperedBox(stone, 0, seatTopY+slabH*0.5, backZ, seatW*0.92, 0.22, seatW*0.74, 0.16, slabH, 0, 0, 0)
	msktAddBox(iron, 0, seatTopY+slabH*0.5, backZ+0.09, seatW*0.22, slabH*0.92, 0.06, 0, 0, 0)
	msktAddBox(bronze, 0, seatTopY+slabH*0.54, backZ+0.12, seatW*0.08, slabH*0.78, 0.04, 0, 0, 0)
	// Backrest cushion pad.
	msktAddBox(cloth, 0, seatTopY+slabH*0.42, backZ+0.12, seatW*0.64, slabH*0.58, 0.05, 0, 0, 0)

	// 5. Fanned greatsword & iron spike backrest halo!
	nSwords := 11
	haloCenter := msktVec3{0, seatTopY + backH*0.26, backZ - 0.04}
	for i := 0; i < nSwords; i++ {
		u := float64(i)/float64(nSwords-1)*2.0 - 1.0 // -1 .. +1
		angle := u*1.02 + rng.rangeF(-0.04, 0.04)
		// Central swords tower highest; outer swords fan wider.
		swordLen := backH * (0.86 - 0.24*math.Abs(u) + rng.rangeF(-0.05, 0.05))
		dir := msktVec3{math.Sin(angle), math.Cos(angle), rng.rangeF(-0.06, 0.08)}.norm()
		base := haloCenter.add(msktVec3{u * seatW * 0.34, -0.10 * math.Abs(u), -0.03 * float64(i%2)})
		bladeW := seatW * 0.11
		guardW := bladeW * 2.8
		msktAddGreatsword(iron, bronze, base, dir, swordLen, bladeW, guardW)
	}

	// Jagged obsidian rear buttress spikes framing the sword halo.
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 2; k++ {
			base := msktVec3{side * seatW * (0.48 + 0.12*float64(k)), seatTopY + 0.10, backZ - 0.08}
			tip := msktVec3{side * seatW * (0.78 + 0.22*float64(k)), seatTopY + backH*(0.62-0.14*float64(k)), backZ - 0.18}
			msktAddCylinder(stone, base, tip, 0.095, 0.008, 5, true, true)
		}
	}
}

// msktBuildLichThrone builds the Lich King Ice-Spire Throne.
func msktBuildLichThrone(ice, stone, iron, bone, cloth, dark, flame *msktMesh,
	W, D, H, daisH, seatW, seatD, seatH, seatZ, seatTopY, backH, backZ float64, glow bool, rng *msktRNG) {

	// 1. Carved frozen obsidian seat pedestal with frost-iron trim.
	msktAddTaperedBox(stone, 0, daisH+seatH*0.5, seatZ, seatW*1.08, seatD*1.08, seatW*0.98, seatD*0.98, seatH, 0, 0, 0)
	msktAddBox(iron, 0, daisH+seatH*0.92, seatZ, seatW*1.04, seatH*0.12, seatD*1.04, 0, 0, 0)

	// Frosted skull sigil on the front plinth apron.
	msktAddStylizedSkull(bone, dark, flame, 0, daisH+seatH*0.48, seatZ+seatD*0.51, seatW*0.15, 0, 0, 0, false, glow)

	// 2. Midnight velvet seat cushion & tattered frost-trimmed runner.
	cushH := seatH * 0.17
	msktAddTaperedBox(cloth, 0, seatTopY+cushH*0.5, seatZ+seatD*0.02, seatW*0.84, seatD*0.82, seatW*0.80, seatD*0.78, cushH, 0, 0, 0)
	msktAddTatteredCloth(cloth, 0, seatTopY+cushH*0.18, seatZ+seatD*0.49, seatW*0.50, seatH*0.68, 0.028, 5, rng)

	// 3. Crystalline winged armrests (dark obsidian core + forward-swept glacial ice shards).
	armH := backH * 0.23
	armY := seatTopY + armH
	for _, side := range []float64{-1, 1} {
		ax := side * seatW * 0.50
		msktAddBox(stone, ax, seatTopY+armH*0.5, seatZ+seatD*0.04, 0.14, armH, seatD*0.92, 0, 0, 0)
		msktAddBox(iron, ax, armY+0.03, seatZ+seatD*0.04, 0.16, 0.06, seatD*0.96, 0, 0, 0)
		// Swept translucent ice wing shards protruding from the armrests.
		for k := 0; k < 3; k++ {
			base := msktVec3{ax + side*0.06, armY - 0.04 + float64(k)*0.03, seatZ + seatD*(0.42-float64(k)*0.24)}
			dir := msktVec3{side * (0.42 + 0.08*float64(k)), 0.65, 0.55 - 0.18*float64(k)}
			msktAddCrystalSpire(ice, base, dir, seatW*0.055, backH*(0.24+0.06*float64(k)), 6)
		}
	}

	// 4. Pointed gothic runic obsidian backrest arch.
	archH := backH * 0.80
	for _, side := range []float64{-1, 1} {
		pts := make([]msktVec3, 8)
		rads := make([]float64, 8)
		for i := 0; i < 8; i++ {
			t := float64(i) / 7.0
			// Pointed gothic lancet arch profile meeting at x=0 at top.
			px := side * seatW * 0.48 * math.Pow(1.0-t, 0.65)
			py := seatTopY + archH*math.Pow(t, 0.88)
			pz := backZ
			pts[i] = msktVec3{px, py, pz}
			rads[i] = seatW * (0.088 - 0.025*t)
		}
		msktAddTube(stone, pts, rads, 6, true)
	}
	// Recessed dark obsidian backrest panel & frost-iron inner ribs.
	msktAddTaperedBox(stone, 0, seatTopY+archH*0.44, backZ-0.05, seatW*0.82, 0.12, seatW*0.30, 0.10, archH*0.84, 0, 0, 0)
	msktAddBox(iron, 0, seatTopY+archH*0.45, backZ+0.02, seatW*0.09, archH*0.80, 0.05, 0, 0, 0)

	// Glowing cyan runic glyphs inlaid along the backrest spine & inner arch.
	if glow {
		for i := 0; i < 5; i++ {
			ry := seatTopY + archH*(0.18+0.14*float64(i))
			rw := seatW * (0.28 - 0.03*float64(i))
			// Central chevron rune bar.
			msktAddBox(flame, 0, ry, backZ+0.05, rw, 0.032, 0.024, 0, 0, 0)
			msktAddBox(flame, -rw*0.42, ry+0.04, backZ+0.05, 0.030, 0.08, 0.024, 0, 0, 0.45)
			msktAddBox(flame, rw*0.42, ry+0.04, backZ+0.05, 0.030, 0.08, 0.024, 0, 0, -0.45)
		}
	}

	// Apex frosted skull keystone & frost-iron crown at the top of the arch.
	apexY := seatTopY + archH
	msktAddStylizedSkull(bone, dark, flame, 0, apexY-0.06, backZ+0.09, seatW*0.18, 0, 0, 0, false, glow)

	// 5. Cathedral of jagged translucent glacial ice spires framing the throne!
	// Central soaring ice spire behind the keystone.
	msktAddCrystalSpire(ice, msktVec3{0, seatTopY + archH*0.55, backZ - 0.14},
		msktVec3{0, 1, -0.05}, seatW*0.14, backH*0.56, 6)

	// Symmetric pairs of jagged flanking ice spires fanning outward and upward.
	spireSpecs := []struct {
		xFrac, yFrac, zOff, tiltX, tiltZ, radFrac, hFrac float64
	}{
		{0.34, 0.45, -0.14, 0.16, -0.06, 0.12, 0.62},
		{0.58, 0.28, -0.10, 0.28, -0.04, 0.13, 0.72},
		{0.76, 0.14, -0.04, 0.42, 0.04, 0.11, 0.60},
		{0.88, 0.02, 0.06, 0.56, 0.10, 0.09, 0.44},
		{0.46, 0.04, -0.22, 0.22, -0.22, 0.10, 0.50},
	}
	for _, sp := range spireSpecs {
		for _, side := range []float64{-1, 1} {
			jitterH := rng.rangeF(0.90, 1.12)
			jitterT := rng.rangeF(-0.05, 0.05)
			base := msktVec3{side * seatW * sp.xFrac, seatTopY + backH*sp.yFrac, backZ + sp.zOff}
			dir := msktVec3{side * (sp.tiltX + jitterT), 1.0, sp.tiltZ}
			msktAddCrystalSpire(ice, base, dir, seatW*sp.radFrac, backH*sp.hFrac*jitterH, 6)
		}
	}
}

func msktBuildMaterials(style string, glow bool,
	boneMesh, stoneMesh, ironMesh, clothMesh, iceOrTrimMesh, darkMesh, flameMesh *msktMesh) []msktMatGroup {

	emissiveScale := float32(0.0)
	if glow {
		emissiveScale = 1.0
	}

	switch style {
	case "warlord":
		return []msktMatGroup{
			{
				mesh: stoneMesh,
				mat: scenemodel.Material{
					Name:      "Obsidian_Stone",
					BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.12, W: 1},
					Roughness: 0.34,
					Metallic:  0.15,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: ironMesh,
				mat: scenemodel.Material{
					Name:      "Forged_Black_Iron",
					BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
					Roughness: 0.38,
					Metallic:  0.90,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: iceOrTrimMesh,
				mat: scenemodel.Material{
					Name:      "Burnished_Bronze_Trim",
					BaseColor: math3d.Vec4{X: 0.48, Y: 0.34, Z: 0.18, W: 1},
					Roughness: 0.36,
					Metallic:  0.85,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: clothMesh,
				mat: scenemodel.Material{
					Name:        "Crimson_Velvet",
					BaseColor:   math3d.Vec4{X: 0.34, Y: 0.07, Z: 0.06, W: 1},
					Roughness:   0.86,
					Metallic:    0.04,
					AlphaMode:   render3d.AlphaOpaque,
					DoubleSided: true,
				},
			},
			{
				mesh: boneMesh,
				mat: scenemodel.Material{
					Name:      "Aged_Bone",
					BaseColor: math3d.Vec4{X: 0.78, Y: 0.72, Z: 0.60, W: 1},
					Roughness: 0.66,
					Metallic:  0.02,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: darkMesh,
				mat: scenemodel.Material{
					Name:      "Shadow_Cavity",
					BaseColor: math3d.Vec4{X: 0.04, Y: 0.04, Z: 0.05, W: 1},
					Roughness: 0.95,
					Metallic:  0.0,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: flameMesh,
				mat: scenemodel.Material{
					Name:      "Ember_Flame_Amber",
					BaseColor: math3d.Vec4{X: 1.0, Y: 0.42, Z: 0.08, W: 1},
					Roughness: 0.20,
					Metallic:  0.05,
					Emissive:  math3d.Vec3{X: 2.1 * emissiveScale, Y: 0.78 * emissiveScale, Z: 0.12 * emissiveScale},
					AlphaMode: render3d.AlphaOpaque,
				},
			},
		}

	case "lich":
		return []msktMatGroup{
			{
				mesh: stoneMesh,
				mat: scenemodel.Material{
					Name:      "Obsidian_Stone",
					BaseColor: math3d.Vec4{X: 0.09, Y: 0.11, Z: 0.15, W: 1},
					Roughness: 0.42,
					Metallic:  0.18,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: iceOrTrimMesh,
				mat: scenemodel.Material{
					Name:        "Glacial_Ice",
					BaseColor:   math3d.Vec4{X: 0.58, Y: 0.86, Z: 0.98, W: 0.74},
					Roughness:   0.12,
					Metallic:    0.08,
					AlphaMode:   render3d.AlphaBlend,
					DoubleSided: true,
				},
			},
			{
				mesh: ironMesh,
				mat: scenemodel.Material{
					Name:      "Frost_Iron",
					BaseColor: math3d.Vec4{X: 0.32, Y: 0.38, Z: 0.46, W: 1},
					Roughness: 0.30,
					Metallic:  0.88,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: boneMesh,
				mat: scenemodel.Material{
					Name:      "Frosted_Bone",
					BaseColor: math3d.Vec4{X: 0.76, Y: 0.82, Z: 0.86, W: 1},
					Roughness: 0.58,
					Metallic:  0.04,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: clothMesh,
				mat: scenemodel.Material{
					Name:        "Midnight_Velvet",
					BaseColor:   math3d.Vec4{X: 0.10, Y: 0.13, Z: 0.28, W: 1},
					Roughness:   0.88,
					Metallic:    0.04,
					AlphaMode:   render3d.AlphaOpaque,
					DoubleSided: true,
				},
			},
			{
				mesh: darkMesh,
				mat: scenemodel.Material{
					Name:      "Shadow_Cavity",
					BaseColor: math3d.Vec4{X: 0.03, Y: 0.04, Z: 0.07, W: 1},
					Roughness: 0.95,
					Metallic:  0.0,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: flameMesh,
				mat: scenemodel.Material{
					Name:      "Frost_Flame_Cyan",
					BaseColor: math3d.Vec4{X: 0.22, Y: 0.92, Z: 1.0, W: 1},
					Roughness: 0.15,
					Metallic:  0.08,
					Emissive:  math3d.Vec3{X: 0.30 * emissiveScale, Y: 1.65 * emissiveScale, Z: 2.20 * emissiveScale},
					AlphaMode: render3d.AlphaOpaque,
				},
			},
		}

	default: // "bone"
		return []msktMatGroup{
			{
				mesh: boneMesh,
				mat: scenemodel.Material{
					Name:      "Aged_Bone",
					BaseColor: math3d.Vec4{X: 0.82, Y: 0.77, Z: 0.65, W: 1},
					Roughness: 0.62,
					Metallic:  0.02,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: stoneMesh,
				mat: scenemodel.Material{
					Name:      "Carved_Dark_Stone",
					BaseColor: math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.18, W: 1},
					Roughness: 0.86,
					Metallic:  0.05,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: ironMesh,
				mat: scenemodel.Material{
					Name:      "Forged_Black_Iron",
					BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1},
					Roughness: 0.42,
					Metallic:  0.86,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: clothMesh,
				mat: scenemodel.Material{
					Name:        "Crimson_Velvet",
					BaseColor:   math3d.Vec4{X: 0.46, Y: 0.06, Z: 0.08, W: 1},
					Roughness:   0.90,
					Metallic:    0.02,
					AlphaMode:   render3d.AlphaOpaque,
					DoubleSided: true,
				},
			},
			{
				mesh: darkMesh,
				mat: scenemodel.Material{
					Name:      "Shadow_Cavity",
					BaseColor: math3d.Vec4{X: 0.04, Y: 0.04, Z: 0.05, W: 1},
					Roughness: 0.95,
					Metallic:  0.0,
					AlphaMode: render3d.AlphaOpaque,
				},
			},
			{
				mesh: flameMesh,
				mat: scenemodel.Material{
					Name:      "Soul_Flame_Green",
					BaseColor: math3d.Vec4{X: 0.22, Y: 0.96, Z: 0.44, W: 1},
					Roughness: 0.18,
					Metallic:  0.05,
					Emissive:  math3d.Vec3{X: 0.35 * emissiveScale, Y: 1.85 * emissiveScale, Z: 0.65 * emissiveScale},
					AlphaMode: render3d.AlphaOpaque,
				},
			},
		}
	}
}

func msktCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func msktWriteGLB(outPath string, opts msktOptions) (msktReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msktReport{}, errors.New("gen mesh skullthrone: output path is required")
	}
	built, rep, err := msktBuildScene(opts)
	if err != nil {
		return msktReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msktReport{}, fmt.Errorf("gen mesh skullthrone: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msktReport{}, fmt.Errorf("gen mesh skullthrone: mkdir: %w", err)
	}
	if err := msktWriteFileAtomic(outPath, glbBytes); err != nil {
		return msktReport{}, fmt.Errorf("gen mesh skullthrone: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func msktWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshskullthrone-*.tmp")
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
