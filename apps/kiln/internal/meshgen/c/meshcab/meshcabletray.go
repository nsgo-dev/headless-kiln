package meshcab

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcbltDefaultStyle    = "ladder"
	mcbltDefaultLength   = 3.0
	mcbltDefaultWidth    = 0.60
	mcbltDefaultHeight   = 0.85
	mcbltDefaultCables   = 5
	mcbltDefaultMount    = "both"
	mcbltDefaultMaterial = ""
	mcbltDefaultLit      = true
	mcbltDefaultSeed     = int64(1)

	mcbltMinCables = 2
	mcbltMaxCables = 8
)

var MeshcabletrayCommand = &clikit.Command{
	Name:    "meshcabletray",
	Summary: "Generate procedural industrial ladder-rung cable tray, data-center wire-mesh basket tray, and sci-fi armored corridor conduit spine GLBs (ladder, basket, scifi)",
	Define:  mcbltDefine,
}

type mcbltOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Cables   int
	Mount    string
	Material string
	Lit      bool
	Seed     int64
}

type mcbltReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Cables      int        `json:"cables"`
	Mount       string     `json:"mount"`
	Material    string     `json:"material"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mcbltResult struct {
	clikit.Result
	mcbltReport
}

func mcbltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		cables   int
		mount    string
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcbltDefaultStyle, "cable tray `style`: ladder, basket, or scifi")
	fs.Float64Var(&length, "length", mcbltDefaultLength, "overall cable tray run `length` along Z in meters (> 0)")
	fs.Float64Var(&width, "width", mcbltDefaultWidth, "overall cable tray `width` along X in meters (> 0)")
	fs.Float64Var(&height, "height", mcbltDefaultHeight, "overall assembly `height` to ceiling anchor along Y in meters (> 0)")
	fs.IntVar(&cables, "cables", mcbltDefaultCables, "number of `cables` or fiber bundles in the tray (2..8)")
	fs.StringVar(&mount, "mount", mcbltDefaultMount, "mounting hardware `mode`: both, trapeze, or cantilever")
	fs.StringVar(&material, "material", mcbltDefaultMaterial, "tray finish `preset`: galvanized, painted, titanium, or weathered (empty uses style default)")
	fs.BoolVar(&lit, "lit", mcbltDefaultLit, "enable glowing fiber-optic conduit strips and splice status LEDs")
	fs.Int64Var(&seed, "seed", mcbltDefaultSeed, "deterministic PRNG `seed` for cable sag, routing, and fastener variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cabletray takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cabletray needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "ladder", "basket", "scifi":
		default:
			return clikit.Usagef("-style must be ladder, basket, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if cables < mcbltMinCables || cables > mcbltMaxCables {
			return clikit.Usagef("-cables must be in [%d, %d], got %d", mcbltMinCables, mcbltMaxCables, cables)
		}

		mount = strings.ToLower(strings.TrimSpace(mount))
		switch mount {
		case "both", "trapeze", "cantilever":
		default:
			return clikit.Usagef("-mount must be both, trapeze, or cantilever, got %q", mount)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mcbltDefaultMaterialForStyle(style)
		} else {
			switch material {
			case "galvanized", "painted", "titanium", "weathered":
			default:
				return clikit.Usagef("-material must be galvanized, painted, titanium, or weathered, got %q", material)
			}
		}

		opts := mcbltOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Cables:   cables,
			Mount:    mount,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mcbltWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcbltResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcabletray"},
			mcbltReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2f, width=%.2f, height=%.2f, cables=%d, mount=%s, material=%s, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.Height, rep.Cables, rep.Mount, rep.Material, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcbltDefaultMaterialForStyle(style string) string {
	switch style {
	case "basket":
		return "painted"
	case "scifi":
		return "titanium"
	default:
		return "galvanized"
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mcbltRNG struct {
	state uint64
}

func mcbltNewRNG(seed int64) *mcbltRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mcbltRNG{state: s}
}

func (r *mcbltRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mcbltRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcbltRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcbltVec3 struct {
	x, y, z float64
}

func (v mcbltVec3) add(o mcbltVec3) mcbltVec3 { return mcbltVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mcbltVec3) sub(o mcbltVec3) mcbltVec3 { return mcbltVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mcbltVec3) scale(s float64) mcbltVec3 { return mcbltVec3{v.x * s, v.y * s, v.z * s} }
func (v mcbltVec3) dot(o mcbltVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mcbltVec3) cross(o mcbltVec3) mcbltVec3 {
	return mcbltVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mcbltVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mcbltVec3) norm() mcbltVec3 {
	l := v.len()
	if l < 1e-12 {
		return mcbltVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mcbltOrthoBasis(d mcbltVec3) (mcbltVec3, mcbltVec3) {
	ref := mcbltVec3{0, 1, 0}
	if math.Abs(d.dot(ref)) > 0.92 {
		ref = mcbltVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mcbltCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mcbltCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcbltCleanFloat(v[0]), mcbltCleanFloat(v[1]), mcbltCleanFloat(v[2])}
}

// ---------------------------------------------------------------------------
// Submesh Builder & Primitives
// ---------------------------------------------------------------------------

type mcbltSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcbltSubmesh) addVert(p, n mcbltVec3, u, v float64) uint32 {
	nn := n.norm()
	id := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (s *mcbltSubmesh) addQuad(p0, p1, p2, p3, n mcbltVec3, uScale, vScale float64) {
	nn := n.norm()
	if (p1.sub(p0)).cross(p2.sub(p0)).dot(nn) < 0 {
		p1, p3 = p3, p1
	}
	i0 := s.addVert(p0, nn, 0, 0)
	i1 := s.addVert(p1, nn, uScale, 0)
	i2 := s.addVert(p2, nn, uScale, vScale)
	i3 := s.addVert(p3, nn, 0, vScale)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mcbltSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	s.addQuad(mcbltVec3{x1, y0, z1}, mcbltVec3{x1, y0, z0}, mcbltVec3{x1, y1, z0}, mcbltVec3{x1, y1, z1}, mcbltVec3{1, 0, 0}, sz, sy)
	// -X
	s.addQuad(mcbltVec3{x0, y0, z0}, mcbltVec3{x0, y0, z1}, mcbltVec3{x0, y1, z1}, mcbltVec3{x0, y1, z0}, mcbltVec3{-1, 0, 0}, sz, sy)
	// +Y
	s.addQuad(mcbltVec3{x0, y1, z1}, mcbltVec3{x1, y1, z1}, mcbltVec3{x1, y1, z0}, mcbltVec3{x0, y1, z0}, mcbltVec3{0, 1, 0}, sx, sz)
	// -Y
	s.addQuad(mcbltVec3{x0, y0, z0}, mcbltVec3{x1, y0, z0}, mcbltVec3{x1, y0, z1}, mcbltVec3{x0, y0, z1}, mcbltVec3{0, -1, 0}, sx, sz)
	// +Z
	s.addQuad(mcbltVec3{x0, y0, z1}, mcbltVec3{x1, y0, z1}, mcbltVec3{x1, y1, z1}, mcbltVec3{x0, y1, z1}, mcbltVec3{0, 0, 1}, sx, sy)
	// -Z
	s.addQuad(mcbltVec3{x1, y0, z0}, mcbltVec3{x0, y0, z0}, mcbltVec3{x0, y1, z0}, mcbltVec3{x1, y1, z0}, mcbltVec3{0, 0, -1}, sx, sy)
}

func (s *mcbltSubmesh) addOrientedBox(center, ax, ay, az mcbltVec3, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	ux, uy, uz := ax.norm(), ay.norm(), az.norm()
	hx := ux.scale(sx * 0.5)
	hy := uy.scale(sy * 0.5)
	hz := uz.scale(sz * 0.5)

	pt := func(ix, iy, iz float64) mcbltVec3 {
		return center.add(hx.scale(ix)).add(hy.scale(iy)).add(hz.scale(iz))
	}

	s.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux, sz, sy)
	s.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), ux.scale(-1), sz, sy)
	s.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy, sx, sz)
	s.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), uy.scale(-1), sx, sz)
	s.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz, sx, sy)
	s.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), uz.scale(-1), sx, sy)
}

func (s *mcbltSubmesh) addBeam(p0, p1 mcbltVec3, width, height float64) {
	d := p1.sub(p0)
	l := d.len()
	if l < 1e-7 {
		return
	}
	az := d.scale(1.0 / l)
	ax, ay := mcbltOrthoBasis(az)
	mid := p0.add(p1).scale(0.5)
	s.addOrientedBox(mid, ax, ay, az, width, height, l)
}

func (s *mcbltSubmesh) addCylinder(p0, p1 mcbltVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	d := p1.sub(p0)
	l := d.len()
	if l < 1e-7 || segs < 3 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	t := d.scale(1.0 / l)
	u, v := mcbltOrthoBasis(t)

	slope := (r0 - r1) / l
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.scale(ca).add(v.scale(sa))
		nrm := radDir.add(t.scale(slope)).norm()
		ring0[i] = s.addVert(p0.add(radDir.scale(r0)), nrm, frac, 0)
		ring1[i] = s.addVert(p1.add(radDir.scale(r1)), nrm, frac, l)
	}
	for i := 0; i < segs; i++ {
		a0, a1 := ring0[i], ring0[i+1]
		b0, b1 := ring1[i], ring1[i+1]
		s.indices = append(s.indices, a0, a1, b1, a0, b1, b0)
	}

	if cap0 && r0 > 1e-9 {
		n0 := t.scale(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			capRing[i] = s.addVert(p0.add(radDir.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capRing[next], capRing[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		n1 := t
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			capRing[i] = s.addVert(p1.add(radDir.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capRing[i], capRing[next])
		}
	}
}

func (s *mcbltSubmesh) addHexPrism(p0, p1 mcbltVec3, radius float64) {
	d := p1.sub(p0)
	l := d.len()
	if l < 1e-7 || radius <= 1e-9 {
		return
	}
	t := d.scale(1.0 / l)
	u, v := mcbltOrthoBasis(t)

	const sides = 6
	pts0 := make([]mcbltVec3, sides)
	pts1 := make([]mcbltVec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2.0 * math.Pi
		radDir := u.scale(math.Cos(ang) * radius).add(v.scale(math.Sin(ang) * radius))
		pts0[i] = p0.add(radDir)
		pts1[i] = p1.add(radDir)
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		midDir := pts0[i].add(pts0[next]).scale(0.5).sub(p0).norm()
		s.addQuad(pts0[i], pts0[next], pts1[next], pts1[i], midDir, radius, l)
	}

	// Bottom and top flat caps
	n0 := t.scale(-1)
	c0 := s.addVert(p0, n0, 0.5, 0.5)
	c0Ring := make([]uint32, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2.0 * math.Pi
		c0Ring[i] = s.addVert(pts0[i], n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		s.indices = append(s.indices, c0, c0Ring[next], c0Ring[i])
	}

	n1 := t
	c1 := s.addVert(p1, n1, 0.5, 0.5)
	c1Ring := make([]uint32, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2.0 * math.Pi
		c1Ring[i] = s.addVert(pts1[i], n1, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		s.indices = append(s.indices, c1, c1Ring[i], c1Ring[next])
	}
}

func (s *mcbltSubmesh) addTube(pts []mcbltVec3, radius float64, radialSegs int, capEnds bool) {
	if len(pts) < 2 || radius <= 1e-9 || radialSegs < 3 {
		return
	}
	n := len(pts)
	tangents := make([]mcbltVec3, n)
	for i := 0; i < n; i++ {
		var d mcbltVec3
		switch i {
		case 0:
			d = pts[1].sub(pts[0])
		case n - 1:
			d = pts[n-1].sub(pts[n-2])
		default:
			d = pts[i+1].sub(pts[i-1])
		}
		if d.len() < 1e-9 {
			if i > 0 {
				tangents[i] = tangents[i-1]
			} else {
				tangents[i] = mcbltVec3{0, 0, 1}
			}
		} else {
			tangents[i] = d.norm()
		}
	}

	uFrames := make([]mcbltVec3, n)
	vFrames := make([]mcbltVec3, n)
	uFrames[0], vFrames[0] = mcbltOrthoBasis(tangents[0])
	for i := 1; i < n; i++ {
		t := tangents[i]
		uProj := uFrames[i-1].sub(t.scale(uFrames[i-1].dot(t)))
		if uProj.len() < 1e-6 {
			uFrames[i], vFrames[i] = mcbltOrthoBasis(t)
		} else {
			uFrames[i] = uProj.norm()
			vFrames[i] = t.cross(uFrames[i]).norm()
		}
	}

	rings := make([][]uint32, n)
	cumLen := 0.0
	for i := 0; i < n; i++ {
		if i > 0 {
			cumLen += pts[i].sub(pts[i-1]).len()
		}
		rings[i] = make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			frac := float64(j) / float64(radialSegs)
			ang := frac * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := uFrames[i].scale(ca).add(vFrames[i].scale(sa)).norm()
			pos := pts[i].add(nrm.scale(radius))
			rings[i][j] = s.addVert(pos, nrm, frac, cumLen)
		}
	}

	for i := 0; i < n-1; i++ {
		for j := 0; j < radialSegs; j++ {
			v00 := rings[i][j]
			v01 := rings[i][j+1]
			v10 := rings[i+1][j]
			v11 := rings[i+1][j+1]
			s.indices = append(s.indices, v00, v01, v11, v00, v11, v10)
		}
	}

	if capEnds {
		n0 := tangents[0].scale(-1)
		c0 := s.addVert(pts[0], n0, 0.5, 0.5)
		cap0 := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := uFrames[0].scale(ca).add(vFrames[0].scale(sa))
			cap0[j] = s.addVert(pts[0].add(radDir.scale(radius)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			next := (j + 1) % radialSegs
			s.indices = append(s.indices, c0, cap0[next], cap0[j])
		}

		last := n - 1
		n1 := tangents[last]
		c1 := s.addVert(pts[last], n1, 0.5, 0.5)
		cap1 := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := uFrames[last].scale(ca).add(vFrames[last].scale(sa))
			cap1[j] = s.addVert(pts[last].add(radDir.scale(radius)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			next := (j + 1) % radialSegs
			s.indices = append(s.indices, c1, cap1[j], cap1[next])
		}
	}
}

// addCChannel builds a C-channel extruded along Z from z0 to z1.
// xOuter is the outer face X coordinate; inwardSign is +1 if the flanges point toward +X, -1 if toward -X.
func (s *mcbltSubmesh) addCChannel(xOuter, yBottom, z0, z1, webH, flangeW, thick, inwardSign float64) {
	spanZ := z1 - z0
	if spanZ <= 1e-7 {
		return
	}
	cz := (z0 + z1) * 0.5
	// Vertical outer web
	webX := xOuter + inwardSign*(thick*0.5)
	s.addBox(webX, yBottom+webH*0.5, cz, thick, webH, spanZ)
	// Bottom inward flange
	flangeX := xOuter + inwardSign*(flangeW*0.5)
	s.addBox(flangeX, yBottom+thick*0.5, cz, flangeW, thick, spanZ)
	// Top inward flange
	s.addBox(flangeX, yBottom+webH-thick*0.5, cz, flangeW, thick, spanZ)
	// Top return lip
	lipH := math.Min(webH*0.22, thick*2.4)
	lipX := xOuter + inwardSign*(flangeW-thick*0.5)
	s.addBox(lipX, yBottom+webH-lipH*0.5, cz, thick, lipH, spanZ)
}

// ---------------------------------------------------------------------------
// Material Buckets & Assembly
// ---------------------------------------------------------------------------

type mcbltMeshes struct {
	frame       mcbltSubmesh
	hardware    mcbltSubmesh
	trim        mcbltSubmesh
	cablePower  mcbltSubmesh
	cableBlue   mcbltSubmesh
	cableYellow mcbltSubmesh
	cableOrange mcbltSubmesh
	cableRed    mcbltSubmesh
	ziptie      mcbltSubmesh
	opticGlow   mcbltSubmesh
	statusLED   mcbltSubmesh
}

func (m *mcbltMeshes) allSubmeshes() []*mcbltSubmesh {
	return []*mcbltSubmesh{
		&m.frame,
		&m.hardware,
		&m.trim,
		&m.cablePower,
		&m.cableBlue,
		&m.cableYellow,
		&m.cableOrange,
		&m.cableRed,
		&m.ziptie,
		&m.opticGlow,
		&m.statusLED,
	}
}

func (m *mcbltMeshes) cableBucket(index int, style string) *mcbltSubmesh {
	switch style {
	case "basket":
		// Data-center emphasizes blue Cat6A, yellow/orange fiber, and red uplinks
		palette := []*mcbltSubmesh{
			&m.cableBlue,
			&m.cableYellow,
			&m.cableBlue,
			&m.cableOrange,
			&m.cableRed,
			&m.cableYellow,
			&m.cableBlue,
			&m.cablePower,
		}
		return palette[index%len(palette)]
	case "scifi":
		// Sci-fi alternates armored charcoal power conduits with orange/red/blue high-density trunks
		palette := []*mcbltSubmesh{
			&m.cablePower,
			&m.cableOrange,
			&m.cablePower,
			&m.cableBlue,
			&m.cableRed,
			&m.cablePower,
			&m.cableYellow,
			&m.cableOrange,
		}
		return palette[index%len(palette)]
	default:
		// Industrial ladder emphasizes heavy black power cables + HV orange/red/yellow/blue runs
		palette := []*mcbltSubmesh{
			&m.cablePower,
			&m.cablePower,
			&m.cableOrange,
			&m.cableRed,
			&m.cableYellow,
			&m.cableBlue,
			&m.cablePower,
			&m.cableOrange,
		}
		return palette[index%len(palette)]
	}
}

// ---------------------------------------------------------------------------
// Geometry Generation
// ---------------------------------------------------------------------------

func mcbltBuildScene(opts mcbltOptions) (*scenemodel.Built, mcbltReport, error) {
	rng := mcbltNewRNG(opts.Seed)
	var m mcbltMeshes

	L := opts.Length
	W := opts.Width
	H := opts.Height

	// Scale tray body height proportionally with width and overall assembly height,
	// keeping enough vertical room for trapeze rods above the tray.
	trayH := math.Min(math.Max(W*0.18, 0.08), H*0.32)
	strutH := math.Min(math.Max(trayH*0.36, 0.028), H*0.12)
	trayBaseY := strutH // Trapeze crossbar sits at [0, strutH], tray rests at Y = strutH.

	// Determine hanger / bracket Z stations along the tray length.
	stations := mcbltHangerStations(L)
	// Splice coupler Z stations (midway or paired along longer runs).
	spliceZs := mcbltSpliceStations(L)

	switch opts.Style {
	case "ladder":
		mcbltBuildLadderTray(&m, opts, rng, L, W, trayBaseY, trayH, spliceZs)
	case "basket":
		mcbltBuildBasketTray(&m, opts, rng, L, W, trayBaseY, trayH, spliceZs)
	case "scifi":
		mcbltBuildSciFiSpine(&m, opts, rng, L, W, trayBaseY, trayH, spliceZs)
	}

	// Build mounting hardware: ceiling trapeze hanger rods and/or wall cantilever brackets.
	if opts.Mount == "trapeze" || opts.Mount == "both" {
		mcbltBuildTrapezeHangers(&m, opts, stations, W, trayBaseY, trayH, strutH, H)
	}
	if opts.Mount == "cantilever" || opts.Mount == "both" {
		mcbltBuildCantileverBrackets(&m, opts, stations, W, trayBaseY, trayH, strutH, H)
	}

	// Ground the entire assembly so BoundsMin[1] == 0.0.
	minY := math.Inf(1)
	for _, sub := range m.allSubmeshes() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sub := range m.allSubmeshes() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	return mcbltFinalizeScene(&m, opts)
}

func mcbltHangerStations(L float64) []float64 {
	if L >= 4.2 {
		return []float64{-L * 0.36, 0, L * 0.36}
	}
	return []float64{-L * 0.30, L * 0.30}
}

func mcbltSpliceStations(L float64) []float64 {
	if L >= 3.6 {
		return []float64{-L * 0.18, L * 0.18}
	}
	return []float64{0}
}

// ---------------------------------------------------------------------------
// Style 1: Galvanized Ladder-Rung Industrial Cable Tray
// ---------------------------------------------------------------------------

func mcbltBuildLadderTray(m *mcbltMeshes, opts mcbltOptions, rng *mcbltRNG, L, W, baseY, trayH float64, spliceZs []float64) {
	halfL := L * 0.5
	halfW := W * 0.5
	railThick := math.Max(trayH*0.075, 0.006)
	flangeW := math.Max(W*0.065, 0.028)

	// Left and right C-channel side rails
	m.frame.addCChannel(-halfW, baseY, -halfL, halfL, trayH, flangeW, railThick, +1)
	m.frame.addCChannel(+halfW, baseY, -halfL, halfL, trayH, flangeW, railThick, -1)

	// Transverse ladder rungs (C-profile cross members) spaced along Z
	rungPitch := math.Max(0.24, math.Min(0.32, L/6.0))
	rungCount := int(math.Floor(L/rungPitch)) + 1
	if rungCount < 4 {
		rungCount = 4
	}
	rungW := math.Max(trayH*0.26, 0.024)
	rungH := math.Max(trayH*0.22, 0.020)
	rungSpan := W - 2*railThick
	rungY := baseY + railThick
	rungZs := make([]float64, 0, rungCount)

	for i := 0; i < rungCount; i++ {
		frac := (float64(i) + 0.5) / float64(rungCount)
		z := -halfL + frac*L
		rungZs = append(rungZs, z)

		// Rung top deck + front/back downturned lips
		m.frame.addBox(0, rungY+rungH-railThick*0.5, z, rungSpan, railThick, rungW)
		m.frame.addBox(0, rungY+rungH*0.5, z-rungW*0.5+railThick*0.5, rungSpan, rungH, railThick)
		m.frame.addBox(0, rungY+rungH*0.5, z+rungW*0.5-railThick*0.5, rungSpan, rungH, railThick)

		// End-tab welded mounting flanges against inner rail webs
		for _, sx := range []float64{-1, 1} {
			tabX := sx * (halfW - railThick - railThick*0.5)
			m.trim.addBox(tabX, rungY+rungH*0.5, z, railThick, rungH*1.2, rungW*1.3)
		}
	}

	// Spliced coupler plates and hex bolts along both C-channel rails
	mcbltAddSpliceCouplers(m, halfW, baseY, trayH, railThick, spliceZs, opts.Lit)

	// Cable deck Y sits on top of the ladder rungs
	deckY := rungY + rungH

	// Heavy power & control cable runs resting on the rungs
	innerW := W - 2*(flangeW+0.015)
	if innerW < W*0.45 {
		innerW = W * 0.45
	}
	mcbltBuildCableRuns(m, opts, rng, L, innerW, deckY, trayH, rungZs, false)

	// Fiber-optic sub-conduit strip mounted along the inner right rail web
	mcbltAddRailOpticStrip(m, halfW-railThick-0.010, baseY+trayH*0.66, -halfL, halfL, trayH*0.13, opts.Lit)
}

// ---------------------------------------------------------------------------
// Style 2: Data-Center Wire-Mesh Basket Overhead Tray
// ---------------------------------------------------------------------------

func mcbltBuildBasketTray(m *mcbltMeshes, opts mcbltOptions, rng *mcbltRNG, L, W, baseY, trayH float64, spliceZs []float64) {
	halfL := L * 0.5
	halfW := W * 0.5
	wireR := math.Max(math.Min(W*0.0085, 0.0055), 0.003)

	// Compact C-channel edge stiffener strips along bottom corners & top rail lips
	railThick := math.Max(wireR*1.4, 0.005)
	flangeW := math.Max(W*0.045, 0.020)
	m.trim.addCChannel(-halfW, baseY, -halfL, halfL, trayH*0.42, flangeW, railThick, +1)
	m.trim.addCChannel(+halfW, baseY, -halfL, halfL, trayH*0.42, flangeW, railThick, -1)

	// Longitudinal welded floor wires
	floorWires := int(math.Max(5, math.Round(W/0.075)))
	for i := 0; i < floorWires; i++ {
		frac := float64(i) / float64(floorWires-1)
		x := -halfW + wireR*2 + frac*(W-wireR*4)
		m.frame.addCylinder(
			mcbltVec3{x, baseY + wireR, -halfL},
			mcbltVec3{x, baseY + wireR, +halfL},
			wireR, wireR, 8, true, true,
		)
	}

	// Longitudinal side wall wires (3 tiers on each side + safety top T-wire)
	sideTiers := 3
	for _, sx := range []float64{-1, 1} {
		wx := sx * (halfW - wireR)
		for t := 1; t <= sideTiers; t++ {
			wy := baseY + wireR + (trayH-wireR*2)*float64(t)/float64(sideTiers)
			r := wireR
			if t == sideTiers {
				r = wireR * 1.35 // Heavier top safety rim wire
			}
			m.frame.addCylinder(
				mcbltVec3{wx, wy, -halfL},
				mcbltVec3{wx, wy, +halfL},
				r, r, 8, true, true,
			)
		}
	}

	// Transverse U-shaped welded wire ribs spaced closely along Z
	ribPitch := math.Max(0.10, math.Min(0.14, L/14.0))
	ribCount := int(math.Floor(L/ribPitch)) + 1
	if ribCount < 8 {
		ribCount = 8
	}
	ribZs := make([]float64, 0, ribCount)
	cornerR := math.Min(trayH*0.18, 0.016)
	for i := 0; i < ribCount; i++ {
		frac := (float64(i) + 0.5) / float64(ribCount)
		z := -halfL + frac*L
		ribZs = append(ribZs, z)

		pts := []mcbltVec3{
			{-halfW + wireR, baseY + trayH, z},
			{-halfW + wireR, baseY + cornerR, z},
			{-halfW + cornerR, baseY + wireR*1.8, z},
			{halfW - cornerR, baseY + wireR*1.8, z},
			{halfW - wireR, baseY + cornerR, z},
			{halfW - wireR, baseY + trayH, z},
		}
		m.frame.addTube(pts, wireR, 7, true)
	}

	// Internal center divider strip separating power and data-center fiber lanes
	divX := -W * 0.14
	m.trim.addBox(divX, baseY+trayH*0.44, 0, railThick*0.8, trayH*0.76, L*0.98)

	// Bolted splice coupler bars & hex bolts on both basket sides
	mcbltAddSpliceCouplers(m, halfW, baseY, trayH*0.58, railThick, spliceZs, opts.Lit)

	// Molded curved radius-drop waterfall exit guide on the +X side near the front
	wfZ := halfL * 0.42
	wfW := math.Min(L*0.12, 0.22)
	for s := 0; s < 5; s++ {
		a0 := float64(s) / 5.0 * (math.Pi * 0.5)
		a1 := float64(s+1) / 5.0 * (math.Pi * 0.5)
		r := trayH * 0.55
		p0 := mcbltVec3{halfW + r*(1-math.Cos(a0)), baseY + trayH - r*math.Sin(a0), wfZ}
		p1 := mcbltVec3{halfW + r*(1-math.Cos(a1)), baseY + trayH - r*math.Sin(a1), wfZ}
		m.ziptie.addBeam(p0, p1, wfW, railThick*1.2)
	}

	// Color-coded multi-strand fiber & Cat6A cable bundles
	deckY := baseY + wireR*3.2
	innerW := W - 2*(wireR*4+0.018)
	if innerW < W*0.55 {
		innerW = W * 0.55
	}
	mcbltBuildCableRuns(m, opts, rng, L, innerW, deckY, trayH, ribZs, true)

	// Dual glowing fiber-optic tracer strips along both upper basket rails
	mcbltAddRailOpticStrip(m, -halfW-0.008, baseY+trayH*0.78, -halfL, halfL, trayH*0.11, opts.Lit)
	mcbltAddRailOpticStrip(m, +halfW+0.008, baseY+trayH*0.78, -halfL, halfL, trayH*0.11, opts.Lit)
}

// ---------------------------------------------------------------------------
// Style 3: Sci-Fi Armored Corridor Conduit Spine
// ---------------------------------------------------------------------------

func mcbltBuildSciFiSpine(m *mcbltMeshes, opts mcbltOptions, rng *mcbltRNG, L, W, baseY, trayH float64, spliceZs []float64) {
	halfL := L * 0.5
	halfW := W * 0.5
	railThick := math.Max(trayH*0.09, 0.008)
	flangeW := math.Max(W*0.09, 0.036)

	// Structural recessed C-channel side rails
	m.frame.addCChannel(-halfW, baseY, -halfL, halfL, trayH, flangeW, railThick, +1)
	m.frame.addCChannel(+halfW, baseY, -halfL, halfL, trayH, flangeW, railThick, -1)

	// Segmented armored floor deck with recessed heat-sink ribs
	deckThick := railThick * 1.4
	m.frame.addBox(0, baseY+deckThick*0.5, 0, W-railThick*2, deckThick, L)

	// Angled exterior armored cowling panels along both sides
	segCount := int(math.Max(3, math.Round(L/0.65)))
	segLen := L / float64(segCount)
	for i := 0; i < segCount; i++ {
		cz := -halfL + (float64(i)+0.5)*segLen
		panelLen := segLen * 0.86
		for _, sx := range []float64{-1, 1} {
			// Angled lower bevel skirt
			p0 := mcbltVec3{sx * (halfW + railThick*0.4), baseY + trayH*0.12, cz}
			p1 := mcbltVec3{sx * (halfW + railThick*2.6), baseY + trayH*0.48, cz}
			m.trim.addBeam(p0, p1, panelLen, railThick*1.2)
			// Vertical mid armor plate
			m.trim.addBox(sx*(halfW+railThick*2.4), baseY+trayH*0.64, cz, railThick*1.3, trayH*0.42, panelLen)
			// Upper chamfer lip
			p2 := mcbltVec3{sx * (halfW + railThick*2.6), baseY + trayH*0.84, cz}
			p3 := mcbltVec3{sx * (halfW + railThick*0.4), baseY + trayH*1.04, cz}
			m.trim.addBeam(p2, p3, panelLen, railThick*1.1)
		}
	}

	// Heavy bulkhead rib bridges clamping over the conduit spine
	ribCount := segCount + 1
	ribZs := make([]float64, 0, ribCount)
	for i := 0; i < ribCount; i++ {
		z := -halfL + float64(i)*segLen
		if i == 0 {
			z += segLen * 0.08
		} else if i == ribCount-1 {
			z -= segLen * 0.08
		}
		ribZs = append(ribZs, z)

		ribThick := math.Max(L*0.022, 0.036)
		// Underside cross-rib
		m.trim.addBox(0, baseY+deckThick*0.5, z, W+railThick*5.0, deckThick*1.5, ribThick)
		// Top armored clamping arch spanning across the conduit bundle
		archY := baseY + trayH*1.10
		m.trim.addBox(0, archY, z, W+railThick*2.0, railThick*1.4, ribThick*0.85)
		for _, sx := range []float64{-1, 1} {
			m.trim.addBox(sx*(halfW+railThick*1.6), baseY+trayH*0.58, z, railThick*1.8, trayH*1.06, ribThick)
			// Hex lockdown bolts on top arch corners
			boltP0 := mcbltVec3{sx * (halfW - flangeW*0.3), archY + railThick*0.7, z}
			boltP1 := boltP0.add(mcbltVec3{0, railThick * 1.1, 0})
			m.hardware.addHexPrism(boltP0, boltP1, railThick*0.95)
		}

		// Recessed junction status LED pips on both sides of each bulkhead rib
		for _, sx := range []float64{-1, 1} {
			m.statusLED.addBox(sx*(halfW+railThick*2.75), baseY+trayH*0.64, z, railThick*0.55, trayH*0.18, ribThick*0.45)
		}
	}

	// Splice coupler bulkheads & bolts
	mcbltAddSpliceCouplers(m, halfW+railThick*1.8, baseY, trayH, railThick, spliceZs, opts.Lit)

	// Armored conduit runs inside the spine
	deckY := baseY + deckThick
	innerW := W - 2*(flangeW+0.012)
	if innerW < W*0.45 {
		innerW = W * 0.45
	}
	mcbltBuildCableRuns(m, opts, rng, L, innerW, deckY, trayH, ribZs, false)

	// Glowing optical trunk lines running cleanly along top-outer flanks & center crown
	optR := math.Max(trayH*0.075, 0.008)
	for _, sx := range []float64{-1, 1} {
		ox := sx * (halfW + railThick*3.3)
		oy := baseY + trayH*0.64
		m.opticGlow.addCylinder(
			mcbltVec3{ox, oy, -halfL},
			mcbltVec3{ox, oy, +halfL},
			optR, optR, 10, true, true,
		)
		// Retaining ring collars along the optical trunk
		for _, rz := range ribZs {
			m.hardware.addCylinder(
				mcbltVec3{ox, oy, rz - optR*1.4},
				mcbltVec3{ox, oy, rz + optR*1.4},
				optR*1.45, optR*1.45, 10, true, true,
			)
		}
	}
	// Central elevated optical trunk conduit running along the spine crest
	crownY := baseY + trayH*0.92
	m.opticGlow.addCylinder(
		mcbltVec3{0, crownY, -halfL},
		mcbltVec3{0, crownY, +halfL},
		optR*1.15, optR*1.15, 10, true, true,
	)
}

// ---------------------------------------------------------------------------
// Shared Sub-Assemblies: Splice Couplers, Cables, Zip-Ties, Optic Strips
// ---------------------------------------------------------------------------

func mcbltAddSpliceCouplers(m *mcbltMeshes, halfW, baseY, trayH, railThick float64, spliceZs []float64, lit bool) {
	plateLen := math.Max(trayH*1.55, 0.14)
	plateH := trayH * 0.72
	plateThick := railThick * 1.15
	boltR := math.Max(railThick*0.85, 0.0065)
	boltH := railThick * 1.1

	for _, sz := range spliceZs {
		for _, sx := range []float64{-1, 1} {
			px := sx * (halfW + plateThick*0.5)
			py := baseY + trayH*0.50
			m.trim.addBox(px, py, sz, plateThick, plateH, plateLen)

			// 4 hex bolt heads + washers per coupler plate
			for _, dz := range []float64{-plateLen * 0.30, plateLen * 0.30} {
				for _, dy := range []float64{-plateH * 0.26, plateH * 0.26} {
					bStart := mcbltVec3{sx * (halfW + plateThick), py + dy, sz + dz}
					bWash := bStart.add(mcbltVec3{sx * (boltH * 0.35), 0, 0})
					bEnd := bWash.add(mcbltVec3{sx * boltH, 0, 0})
					m.hardware.addCylinder(bStart, bWash, boltR*1.35, boltR*1.35, 10, true, true)
					m.hardware.addHexPrism(bWash, bEnd, boltR)
				}
			}

			// Compact splice junction status indicator LED on the coupler center
			m.statusLED.addBox(sx*(halfW+plateThick+boltH*0.25), py, sz, boltH*0.5, plateH*0.18, plateLen*0.14)
		}
	}
}

func mcbltAddRailOpticStrip(m *mcbltMeshes, x, y, z0, z1, stripH float64, _ bool) {
	stripW := math.Max(stripH*0.55, 0.006)
	cz := (z0 + z1) * 0.5
	span := z1 - z0
	// Dark backing channel
	m.ziptie.addBox(x, y, cz, stripW*0.8, stripH*1.35, span*0.98)
	// Glowing fiber-optic diffuser strip
	m.opticGlow.addBox(x, y, cz, stripW*1.15, stripH*0.78, span*0.96)
}

func mcbltBuildCableRuns(m *mcbltMeshes, opts mcbltOptions, rng *mcbltRNG, L, innerW, deckY, trayH float64, supportZs []float64, braided bool) {
	halfL := L * 0.5
	n := opts.Cables
	laneW := innerW / float64(n)
	baseR := math.Min(laneW*0.36, trayH*0.24)
	if baseR < 0.009 {
		baseR = 0.009
	}

	// Longitudinal sampling points for smooth catenary sag & organic weave
	segSteps := int(math.Max(18, math.Round(L*9.0)))
	if segSteps > 48 {
		segSteps = 48
	}

	for c := 0; c < n; c++ {
		bucket := m.cableBucket(c, opts.Style)
		laneCenterX := -innerW*0.5 + (float64(c)+0.5)*laneW
		radius := baseR * rng.rangeF(0.84, 1.12)
		sagAmp := radius * rng.rangeF(0.18, 0.42)
		weaveAmp := math.Min(laneW*0.12, radius*0.38)
		weaveFreq := rng.rangeF(1.2, 2.6)
		weavePhase := rng.rangeF(0, 2*math.Pi)

		// Compute centerline points
		pts := make([]mcbltVec3, segSteps+1)
		for i := 0; i <= segSteps; i++ {
			frac := float64(i) / float64(segSteps)
			z := -halfL + frac*L
			// Compute normalized sag between nearest supports
			sag := mcbltSupportSag(z, supportZs) * sagAmp
			wx := math.Sin(frac*math.Pi*weaveFreq+weavePhase) * weaveAmp
			y := deckY + radius + sag
			pts[i] = mcbltVec3{laneCenterX + wx, y, z}
		}

		if braided {
			// Data-center bundle: 3 closely combed strands twisted subtly together
			subR := radius * 0.56
			offsetR := subR * 0.88
			for s := 0; s < 3; s++ {
				phase0 := float64(s) * (2.0 * math.Pi / 3.0)
				subPts := make([]mcbltVec3, len(pts))
				for i, p := range pts {
					frac := float64(i) / float64(len(pts)-1)
					ang := phase0 + frac*2.0*math.Pi*1.5
					ox := math.Cos(ang) * offsetR
					oy := (math.Sin(ang) + 1.0) * offsetR * 0.55
					subPts[i] = mcbltVec3{p.x + ox, p.y - radius + subR + oy, p.z}
				}
				bucket.addTube(subPts, subR, 7, true)
			}
		} else {
			bucket.addTube(pts, radius, 10, true)

			// Add occasional stacked upper feeder cable on wide power lanes
			if c%2 == 0 && n <= 6 && rng.float64() > 0.35 {
				upperR := radius * 0.72
				upperPts := make([]mcbltVec3, len(pts))
				for i, p := range pts {
					upperPts[i] = mcbltVec3{p.x + rng.rangeF(-0.001, 0.001), p.y + radius + upperR*0.82, p.z}
				}
				m.cableBucket(c+3, opts.Style).addTube(upperPts, upperR, 8, true)
			}
		}

		// Zip-tie clamps and saddle collars anchoring each cable bundle at regular supports
		tieStep := 2
		if len(supportZs) > 10 {
			tieStep = 3
		}
		for idx := 0; idx < len(supportZs); idx += tieStep {
			tz := supportZs[idx]
			frac := (tz + halfL) / L
			if frac < 0.03 || frac > 0.97 {
				continue
			}
			wx := math.Sin(frac*math.Pi*weaveFreq+weavePhase) * weaveAmp
			cx := laneCenterX + wx
			cy := deckY + radius
			tieW := math.Max(radius*0.42, 0.008)
			tieR := radius * 1.14

			// Nylon zip-tie collar wrapping the cable
			m.ziptie.addCylinder(
				mcbltVec3{cx, cy, tz - tieW*0.5},
				mcbltVec3{cx, cy, tz + tieW*0.5},
				tieR, tieR, 10, true, true,
			)
			// Ratchet lock block on top of the zip-tie
			m.ziptie.addBox(cx, cy+tieR+tieW*0.25, tz, tieW*1.1, tieW*0.7, tieW*1.1)
			// Base saddle cleat anchoring to the rung/wire
			m.ziptie.addBox(cx, deckY-tieW*0.15, tz, tieR*1.6, tieW*0.6, tieW*1.3)
		}
	}
}

func mcbltSupportSag(z float64, supportZs []float64) float64 {
	if len(supportZs) < 2 {
		return 0
	}
	minDist := math.Inf(1)
	for _, sz := range supportZs {
		d := math.Abs(z - sz)
		if d < minDist {
			minDist = d
		}
	}
	pitch := math.Abs(supportZs[1] - supportZs[0])
	if pitch < 1e-6 {
		return 0
	}
	norm := math.Min(minDist/(pitch*0.5), 1.0)
	// Slight upward arch over supports (0) dipping gently between supports (-norm^2)
	return -0.5 * norm * norm
}

// ---------------------------------------------------------------------------
// Mounting Hardware: Trapeze Ceiling Hangers & Wall Cantilever Brackets
// ---------------------------------------------------------------------------

func mcbltBuildTrapezeHangers(m *mcbltMeshes, _ mcbltOptions, stations []float64, W, trayBaseY, trayH, strutH, H float64) {
	halfW := W * 0.5
	rodClearance := math.Max(W*0.08, 0.045)
	barW := W + 2*(rodClearance+0.03)
	barD := math.Max(strutH*1.15, 0.036)
	rodR := math.Max(math.Min(W*0.015, 0.009), 0.005)
	nutR := rodR * 1.95
	nutH := rodR * 1.6
	ceilPlateH := math.Max(strutH*0.32, 0.010)
	ceilPlateW := math.Max(rodR*10.0, 0.085)

	for _, sz := range stations {
		// Slotted U-channel trapeze crossbar beneath the tray (Y = 0 .. strutH)
		m.hardware.addBox(0, strutH*0.5, sz, barW, strutH, barD)
		// Tray hold-down J-clips clamping the tray side rails to the trapeze bar
		for _, sx := range []float64{-1, 1} {
			clipX := sx * (halfW + rodR*0.6)
			m.trim.addBox(clipX, trayBaseY+trayH*0.10, sz, rodR*2.4, trayH*0.24, barD*0.72)
		}

		// Pair of threaded vertical ceiling hanger rods
		for _, sx := range []float64{-1, 1} {
			rx := sx * (halfW + rodClearance)
			rodTopY := H - ceilPlateH

			// Main vertical threaded rod
			m.hardware.addCylinder(
				mcbltVec3{rx, -0.0, sz},
				mcbltVec3{rx, rodTopY, sz},
				rodR, rodR, 10, true, true,
			)

			// Threaded collar rings along rod for crisp industrial silhouette
			threadPitch := math.Max((rodTopY-strutH)/12.0, 0.035)
			for ty := strutH + nutH*2.2; ty < rodTopY-nutH*2.0; ty += threadPitch {
				m.hardware.addCylinder(
					mcbltVec3{rx, ty - rodR*0.25, sz},
					mcbltVec3{rx, ty + rodR*0.25, sz},
					rodR*1.14, rodR*1.14, 8, false, false,
				)
			}

			// Mid-height hex turnbuckle coupler sleeve
			midY := (strutH + rodTopY) * 0.56
			m.trim.addHexPrism(
				mcbltVec3{rx, midY - nutH*2.2, sz},
				mcbltVec3{rx, midY + nutH*2.2, sz},
				nutR*1.05,
			)

			// Square washer + hex lock-nut above crossbar
			m.hardware.addBox(rx, strutH+nutH*0.25, sz, nutR*2.4, nutH*0.45, nutR*2.4)
			m.hardware.addHexPrism(
				mcbltVec3{rx, strutH + nutH*0.48, sz},
				mcbltVec3{rx, strutH + nutH*1.55, sz},
				nutR,
			)

			// Ceiling anchor flange plate at Y = H
			m.trim.addBox(rx, H-ceilPlateH*0.5, sz, ceilPlateW, ceilPlateH, ceilPlateW)
			// Top lock-nut beneath ceiling plate
			m.hardware.addHexPrism(
				mcbltVec3{rx, rodTopY - nutH*1.2, sz},
				mcbltVec3{rx, rodTopY, sz},
				nutR,
			)
			// 4 ceiling anchor bolt heads
			anchorOff := ceilPlateW * 0.34
			for _, ax := range []float64{-anchorOff, anchorOff} {
				for _, az := range []float64{-anchorOff, anchorOff} {
					m.hardware.addHexPrism(
						mcbltVec3{rx + ax, rodTopY - nutH*0.75, sz + az},
						mcbltVec3{rx + ax, rodTopY, sz + az},
						rodR*1.1,
					)
				}
			}
		}
	}
}

func mcbltBuildCantileverBrackets(m *mcbltMeshes, _ mcbltOptions, stations []float64, W, trayBaseY, trayH, strutH, H float64) {
	halfW := W * 0.5
	wallOffset := math.Max(W*0.16, 0.095)
	wallX := -halfW - wallOffset
	plateThick := math.Max(strutH*0.38, 0.012)
	plateH := math.Min(math.Max(trayH*2.2, 0.24), H*0.48)
	plateD := math.Max(strutH*2.2, 0.075)
	armSpan := wallOffset + W*0.92
	armH := strutH * 0.92
	armD := strutH * 0.95
	boltR := math.Max(strutH*0.22, 0.007)

	for _, sz := range stations {
		// Vertical wall-mount backing flange plate on the -X wall side
		plateCenterY := trayBaseY + plateH*0.32
		if plateCenterY-plateH*0.5 < 0 {
			plateCenterY = plateH * 0.5
		}
		m.trim.addBox(wallX-plateThick*0.5, plateCenterY, sz, plateThick, plateH, plateD)

		// 4 hex wall-anchor bolt heads on the backing plate
		for _, dy := range []float64{-plateH * 0.34, plateH * 0.34} {
			for _, dz := range []float64{-plateD * 0.28, plateD * 0.28} {
				p0 := mcbltVec3{wallX, plateCenterY + dy, sz + dz}
				p1 := p0.add(mcbltVec3{plateThick * 0.9, 0, 0})
				m.hardware.addHexPrism(p0, p1, boltR)
			}
		}

		// Horizontal cantilever support arm extending beneath the tray from the wall plate
		armCenterX := wallX + armSpan*0.5
		armCenterY := strutH * 0.46
		m.trim.addBox(armCenterX, armCenterY, sz, armSpan, armH, armD)

		// Angled triangular gusset strut bracing the cantilever arm to the upper wall plate
		gussetTop := mcbltVec3{wallX + plateThick*0.2, plateCenterY + plateH*0.36, sz}
		gussetBot := mcbltVec3{wallX + wallOffset + W*0.14, armCenterY + armH*0.4, sz}
		m.hardware.addBeam(gussetTop, gussetBot, armD*0.55, armH*0.65)
	}
}

// ---------------------------------------------------------------------------
// Material Definitions & Scene Finalization
// ---------------------------------------------------------------------------

func mcbltMaterialPalette(opts mcbltOptions) (frameColor, trimColor math3d.Vec4, frameMet, frameRough, trimMet, trimRough float32) {
	switch opts.Material {
	case "painted":
		return math3d.Vec4{X: 0.16, Y: 0.19, Z: 0.23, W: 1.0},
			math3d.Vec4{X: 0.28, Y: 0.32, Z: 0.37, W: 1.0},
			0.35, 0.46, 0.55, 0.40
	case "titanium":
		return math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.44, W: 1.0},
			math3d.Vec4{X: 0.14, Y: 0.17, Z: 0.22, W: 1.0},
			0.82, 0.28, 0.70, 0.34
	case "weathered":
		return math3d.Vec4{X: 0.46, Y: 0.42, Z: 0.38, W: 1.0},
			math3d.Vec4{X: 0.34, Y: 0.26, Z: 0.21, W: 1.0},
			0.62, 0.64, 0.48, 0.72
	default: // galvanized
		return math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.74, W: 1.0},
			math3d.Vec4{X: 0.44, Y: 0.48, Z: 0.52, W: 1.0},
			0.86, 0.36, 0.78, 0.42
	}
}

func mcbltFinalizeScene(m *mcbltMeshes, opts mcbltOptions) (*scenemodel.Built, mcbltReport, error) {
	frameCol, trimCol, frameMet, frameRough, trimMet, trimRough := mcbltMaterialPalette(opts)

	var opticBase, ledBase math3d.Vec4
	var opticEmiss, ledEmiss math3d.Vec3
	switch opts.Style {
	case "scifi":
		opticBase = math3d.Vec4{X: 0.12, Y: 0.84, Z: 0.98, W: 1.0}
		ledBase = math3d.Vec4{X: 0.98, Y: 0.54, Z: 0.10, W: 1.0}
		if opts.Lit {
			opticEmiss = math3d.Vec3{X: 0.18, Y: 1.45, Z: 1.85}
			ledEmiss = math3d.Vec3{X: 1.55, Y: 0.72, Z: 0.12}
		}
	case "basket":
		opticBase = math3d.Vec4{X: 0.16, Y: 0.90, Z: 0.74, W: 1.0}
		ledBase = math3d.Vec4{X: 0.14, Y: 0.88, Z: 0.32, W: 1.0}
		if opts.Lit {
			opticEmiss = math3d.Vec3{X: 0.16, Y: 1.25, Z: 0.98}
			ledEmiss = math3d.Vec3{X: 0.18, Y: 1.35, Z: 0.38}
		}
	default: // ladder
		opticBase = math3d.Vec4{X: 0.22, Y: 0.78, Z: 0.94, W: 1.0}
		ledBase = math3d.Vec4{X: 0.94, Y: 0.66, Z: 0.12, W: 1.0}
		if opts.Lit {
			opticEmiss = math3d.Vec3{X: 0.20, Y: 1.05, Z: 1.40}
			ledEmiss = math3d.Vec3{X: 1.35, Y: 0.85, Z: 0.14}
		}
	}
	if !opts.Lit {
		opticBase = math3d.Vec4{X: 0.14, Y: 0.22, Z: 0.26, W: 1.0}
		ledBase = math3d.Vec4{X: 0.18, Y: 0.16, Z: 0.14, W: 1.0}
	}

	type mcbltMatDef struct {
		sub *mcbltSubmesh
		mat scenemodel.Material
	}

	matDefs := []mcbltMatDef{
		{
			sub: &m.frame,
			mat: scenemodel.Material{
				Name:      "cabletray_frame",
				BaseColor: frameCol,
				Metallic:  frameMet,
				Roughness: frameRough,
			},
		},
		{
			sub: &m.hardware,
			mat: scenemodel.Material{
				Name:      "cabletray_hardware",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1.0},
				Metallic:  0.90,
				Roughness: 0.30,
			},
		},
		{
			sub: &m.trim,
			mat: scenemodel.Material{
				Name:      "cabletray_trim",
				BaseColor: trimCol,
				Metallic:  trimMet,
				Roughness: trimRough,
			},
		},
		{
			sub: &m.cablePower,
			mat: scenemodel.Material{
				Name:      "cabletray_cable_power",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
				Metallic:  0.06,
				Roughness: 0.62,
			},
		},
		{
			sub: &m.cableBlue,
			mat: scenemodel.Material{
				Name:      "cabletray_cable_blue",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.42, Z: 0.84, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.44,
			},
		},
		{
			sub: &m.cableYellow,
			mat: scenemodel.Material{
				Name:      "cabletray_cable_yellow",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.76, Z: 0.10, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.42,
			},
		},
		{
			sub: &m.cableOrange,
			mat: scenemodel.Material{
				Name:      "cabletray_cable_orange",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.38, Z: 0.08, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.44,
			},
		},
		{
			sub: &m.cableRed,
			mat: scenemodel.Material{
				Name:      "cabletray_cable_red",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.14, Z: 0.14, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.46,
			},
		},
		{
			sub: &m.ziptie,
			mat: scenemodel.Material{
				Name:      "cabletray_ziptie",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.72,
			},
		},
		{
			sub: &m.opticGlow,
			mat: scenemodel.Material{
				Name:      "cabletray_optic_glow",
				BaseColor: opticBase,
				Metallic:  0.05,
				Roughness: 0.18,
				Emissive:  opticEmiss,
			},
		},
		{
			sub: &m.statusLED,
			mat: scenemodel.Material{
				Name:      "cabletray_status_led",
				BaseColor: ledBase,
				Metallic:  0.06,
				Roughness: 0.20,
				Emissive:  ledEmiss,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 || len(md.sub.indices) == 0 {
			continue
		}
		if md.mat.Emissive.X > 0 || md.mat.Emissive.Y > 0 || md.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   md.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "cabletray_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcbltReport{}, fmt.Errorf("gen mesh cabletray: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mcbltReport{
		Style:       opts.Style,
		Length:      opts.Length,
		Width:       opts.Width,
		Height:      opts.Height,
		Cables:      opts.Cables,
		Mount:       opts.Mount,
		Material:    opts.Material,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mcbltCleanVec3(bMin),
		BoundsMax:   mcbltCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcbltWriteGLB(outPath string, opts mcbltOptions) (mcbltReport, error) {
	built, rep, err := mcbltBuildScene(opts)
	if err != nil {
		return mcbltReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcbltReport{}, fmt.Errorf("gen mesh cabletray: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcbltReport{}, fmt.Errorf("gen mesh cabletray: mkdir: %w", err)
	}
	if err := mcbltWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcbltReport{}, fmt.Errorf("gen mesh cabletray: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mcbltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcabletray-*.tmp")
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
