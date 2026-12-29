package meshv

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mvntdDefaultStyle    = "rect"
	mvntdDefaultLength   = 3.6
	mvntdDefaultWidth    = 0.72
	mvntdDefaultHeight   = 0.48
	mvntdDefaultSections = 3
	mvntdMinSections     = 1
	mvntdMaxSections     = 6
	mvntdDefaultHangers  = true
	mvntdDefaultOpen     = false
	mvntdDefaultFan      = true
	mvntdDefaultLit      = true
	mvntdDefaultMaterial = "galvanized"
	mvntdDefaultSeed     = int64(1)
)

var MeshventductCommand = &clikit.Command{
	Name:    "meshventduct",
	Summary: "Generate procedural rectangular galvanized ceiling ductwork, spiral-seam exposed loft air ducts with 90-degree elbow, and sci-fi armored bulkhead exhaust shafts with louvered grilles and exhaust fans",
	Define:  mvntdDefine,
}

type mvntdOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Sections int
	Hangers  bool
	Open     bool
	Fan      bool
	Lit      bool
	Material string
	Seed     int64
}

type mvntdReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Sections  int        `json:"sections"`
	Hangers   bool       `json:"hangers"`
	Open      bool       `json:"open"`
	Fan       bool       `json:"fan"`
	Lit       bool       `json:"lit"`
	Material  string     `json:"material"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mvntdResult struct {
	clikit.Result
	mvntdReport
}

func mvntdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		sections int
		hangers  bool
		open     bool
		fan      bool
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mvntdDefaultStyle, "ventilation duct `style`: rect, spiral, or scifi")
	fs.Float64Var(&length, "length", mvntdDefaultLength, "overall duct run `length` in meters (> 0)")
	fs.Float64Var(&width, "width", mvntdDefaultWidth, "duct cross-section `width` in meters (> 0)")
	fs.Float64Var(&height, "height", mvntdDefaultHeight, "duct cross-section `height` in meters (> 0)")
	fs.IntVar(&sections, "sections", mvntdDefaultSections, "number of modular flanged duct `sections` (1..6)")
	fs.BoolVar(&hangers, "hangers", mvntdDefaultHangers, "include threaded steel ceiling hanger trapeze brackets")
	clikit.OpenSwitchVar(fs, &open, "open", mvntdDefaultOpen, "open `fraction`, 0 or 1: swing hinged access vent cover open for crawlspace entry")
	fs.BoolVar(&fan, "fan", mvntdDefaultFan, "include interior exhaust fan rotor and shroud assembly")
	fs.BoolVar(&lit, "lit", mvntdDefaultLit, "enable warning beacon and status indicator lights")
	fs.StringVar(&material, "material", mvntdDefaultMaterial, "surface `material` preset: galvanized, brushed, painted, weathered, or gunmetal (spiral defaults to brushed, scifi defaults to gunmetal)")
	fs.Int64Var(&seed, "seed", mvntdDefaultSeed, "deterministic PRNG `seed` for blade angle and mechanical detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ventduct takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ventduct needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "rect", "spiral", "scifi":
		default:
			return clikit.Usagef("-style must be rect, spiral, or scifi, got %q", style)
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
		if sections < mvntdMinSections || sections > mvntdMaxSections {
			return clikit.Usagef("-sections must be in [%d, %d], got %d", mvntdMinSections, mvntdMaxSections, sections)
		}

		setFlags := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		material = strings.ToLower(strings.TrimSpace(material))
		if !setFlags["material"] {
			switch style {
			case "spiral":
				material = "brushed"
			case "scifi":
				material = "gunmetal"
			default:
				material = "galvanized"
			}
		}
		switch material {
		case "galvanized", "brushed", "painted", "weathered", "gunmetal":
		default:
			return clikit.Usagef("-material must be galvanized, brushed, painted, weathered, or gunmetal, got %q", material)
		}

		opts := mvntdOptions{
			Style:    style,
			Length:   length,
			Width:    width,
			Height:   height,
			Sections: sections,
			Hangers:  hangers,
			Open:     open,
			Fan:      fan,
			Lit:      lit,
			Material: material,
			Seed:     seed,
		}

		rep, err := mvntdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvntdResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshventduct"},
			mvntdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2f, width=%.2f, height=%.2f, sections=%d, material=%s, open=%t, fan=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.Height, rep.Sections, rep.Material, rep.Open, rep.Fan, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mvntdRNG struct {
	state uint64
}

func mvntdNewRNG(seed int64) *mvntdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mvntdRNG{state: s}
}

func (r *mvntdRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mvntdRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mvntdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mvntdVec3 struct {
	x, y, z float64
}

func (v mvntdVec3) add(o mvntdVec3) mvntdVec3 { return mvntdVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mvntdVec3) sub(o mvntdVec3) mvntdVec3 { return mvntdVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mvntdVec3) scale(s float64) mvntdVec3 { return mvntdVec3{v.x * s, v.y * s, v.z * s} }
func (v mvntdVec3) dot(o mvntdVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mvntdVec3) cross(o mvntdVec3) mvntdVec3 {
	return mvntdVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mvntdVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mvntdVec3) norm() mvntdVec3 {
	l := v.len()
	if l < 1e-12 {
		return mvntdVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mvntdOrthoBasis(dir mvntdVec3) (mvntdVec3, mvntdVec3) {
	d := dir.norm()
	ref := mvntdVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mvntdVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mvntdRotateAroundAxis(p, pivot, axis mvntdVec3, angle float64) mvntdVec3 {
	k := axis.norm()
	v := p.sub(pivot)
	c := math.Cos(angle)
	s := math.Sin(angle)
	// Rodrigues' rotation formula.
	rot := v.scale(c).add(k.cross(v).scale(s)).add(k.scale(k.dot(v) * (1.0 - c)))
	return pivot.add(rot)
}

func mvntdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Submesh & Geometry Primitives
// ---------------------------------------------------------------------------

type mvntdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mvntdSubmesh) addVert(p, n mvntdVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mvntdSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mvntdSubmesh) addFlatTri(p0, p1, p2 mvntdVec3, uv0, uv1, uv2 [2]float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	i0 := s.addVert(p0, n, uv0[0], uv0[1])
	i1 := s.addVert(p1, n, uv1[0], uv1[1])
	i2 := s.addVert(p2, n, uv2[0], uv2[1])
	s.addTri(i0, i1, i2)
}

func (s *mvntdSubmesh) addFlatQuad(p0, p1, p2, p3 mvntdVec3, uScale, vScale float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < 1e-12 {
		n = p2.sub(p0).cross(p3.sub(p0))
		if n.len() < 1e-12 {
			return
		}
	}
	n = n.norm()
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, uScale, 0)
	i2 := s.addVert(p2, n, uScale, vScale)
	i3 := s.addVert(p3, n, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

// addCrossBreakQuad adds a sheet-metal panel with an X-shaped diagonal cross-break crease.
func (s *mvntdSubmesh) addCrossBreakQuad(p0, p1, p2, p3 mvntdVec3, bulge, uScale, vScale float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	center := p0.add(p1).add(p2).add(p3).scale(0.25).add(n.scale(bulge))
	uv0 := [2]float64{0, 0}
	uv1 := [2]float64{uScale, 0}
	uv2 := [2]float64{uScale, vScale}
	uv3 := [2]float64{0, vScale}
	uvC := [2]float64{uScale * 0.5, vScale * 0.5}

	s.addFlatTri(p0, p1, center, uv0, uv1, uvC)
	s.addFlatTri(p1, p2, center, uv1, uv2, uvC)
	s.addFlatTri(p2, p3, center, uv2, uv3, uvC)
	s.addFlatTri(p3, p0, center, uv3, uv0, uvC)
}

func (s *mvntdSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	s.addFlatQuad(mvntdVec3{x1, y0, z1}, mvntdVec3{x1, y0, z0}, mvntdVec3{x1, y1, z0}, mvntdVec3{x1, y1, z1}, sz, sy)
	// -X
	s.addFlatQuad(mvntdVec3{x0, y0, z0}, mvntdVec3{x0, y0, z1}, mvntdVec3{x0, y1, z1}, mvntdVec3{x0, y1, z0}, sz, sy)
	// +Y
	s.addFlatQuad(mvntdVec3{x0, y1, z1}, mvntdVec3{x1, y1, z1}, mvntdVec3{x1, y1, z0}, mvntdVec3{x0, y1, z0}, sx, sz)
	// -Y
	s.addFlatQuad(mvntdVec3{x0, y0, z0}, mvntdVec3{x1, y0, z0}, mvntdVec3{x1, y0, z1}, mvntdVec3{x0, y0, z1}, sx, sz)
	// +Z
	s.addFlatQuad(mvntdVec3{x0, y0, z1}, mvntdVec3{x1, y0, z1}, mvntdVec3{x1, y1, z1}, mvntdVec3{x0, y1, z1}, sx, sy)
	// -Z
	s.addFlatQuad(mvntdVec3{x1, y0, z0}, mvntdVec3{x0, y0, z0}, mvntdVec3{x0, y1, z0}, mvntdVec3{x1, y1, z0}, sx, sy)
}

func (s *mvntdSubmesh) addOrientedBox(center, axU, axV, axW mvntdVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	u := axU.norm().scale(sx * 0.5)
	v := axV.norm().scale(sy * 0.5)
	w := axW.norm().scale(sz * 0.5)

	// Ensure right-handed frame so quads face outward.
	if u.cross(v).dot(w) < 0 {
		w = w.scale(-1)
	}

	p := func(su, sv, sw float64) mvntdVec3 {
		return center.add(u.scale(su)).add(v.scale(sv)).add(w.scale(sw))
	}
	// +U
	s.addFlatQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), sz, sy)
	// -U
	s.addFlatQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), sz, sy)
	// +V
	s.addFlatQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), sx, sz)
	// -V
	s.addFlatQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), sx, sz)
	// +W
	s.addFlatQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), sx, sy)
	// -W
	s.addFlatQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), sx, sy)
}

func (s *mvntdSubmesh) addCylinder(p0, p1 mvntdVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-8 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mvntdOrthoBasis(dir)

	base := uint32(len(s.positions))
	slope := (r0 - r1) / length
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.scale(ca).add(v.scale(sa))
		n := radDir.add(dir.scale(slope)).norm()
		s.addVert(p0.add(radDir.scale(r0)), n, t*2.0*math.Pi*math.Max(r0, r1), 0)
		s.addVert(p1.add(radDir.scale(r1)), n, t*2.0*math.Pi*math.Max(r0, r1), length)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.addTri(a, c, b)
		s.addTri(b, c, d)
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.scale(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			s.addVert(p0.add(radDir.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			s.addVert(p1.add(radDir.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (s *mvntdSubmesh) addHollowCylinder(p0, p1 mvntdVec3, rOuter, rInner float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-8 || segs < 3 || rOuter <= rInner {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mvntdOrthoBasis(dir)

	// Outer wall
	s.addCylinder(p0, p1, rOuter, rOuter, segs, false, false)

	// Inner wall (inward normals)
	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.scale(ca).add(v.scale(sa))
		n := radDir.scale(-1)
		s.addVert(p0.add(radDir.scale(rInner)), n, t*2.0*math.Pi*rInner, 0)
		s.addVert(p1.add(radDir.scale(rInner)), n, t*2.0*math.Pi*rInner, length)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.addTri(a, b, c)
		s.addTri(b, d, c)
	}

	// End annular rings
	if cap0 {
		n0 := dir.scale(-1)
		rBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			s.addVert(p0.add(radDir.scale(rOuter)), n0, t, 1)
			s.addVert(p0.add(radDir.scale(rInner)), n0, t, 0)
		}
		for i := 0; i < segs; i++ {
			a := rBase + uint32(i*2)
			b := a + 1
			c := a + 2
			d := a + 3
			s.addTri(a, b, c)
			s.addTri(b, d, c)
		}
	}
	if cap1 {
		n1 := dir
		rBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			s.addVert(p1.add(radDir.scale(rOuter)), n1, t, 1)
			s.addVert(p1.add(radDir.scale(rInner)), n1, t, 0)
		}
		for i := 0; i < segs; i++ {
			a := rBase + uint32(i*2)
			b := a + 1
			c := a + 2
			d := a + 3
			s.addTri(a, c, b)
			s.addTri(b, c, d)
		}
	}
}

func (s *mvntdSubmesh) addSphere(center mvntdVec3, radius float64, rings, segs int) {
	if radius <= 0 || rings < 3 || segs < 4 {
		return
	}
	base := uint32(len(s.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for seg := 0; seg <= segs; seg++ {
			u := float64(seg) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			n := mvntdVec3{sp * ct, cp, sp * st}
			p := center.add(n.scale(radius))
			s.addVert(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for seg := 0; seg < segs; seg++ {
			a := base + uint32(r)*stride + uint32(seg)
			b := a + stride
			c := a + 1
			d := b + 1
			if r > 0 {
				s.addTri(a, c, b)
			}
			if r < rings-1 {
				s.addTri(b, c, d)
			}
		}
	}
}

func (s *mvntdSubmesh) addHexBolt(pos, dir mvntdVec3, headR, headH, shankLen float64) {
	d := dir.norm()
	// Hex head
	s.addCylinder(pos, pos.add(d.scale(headH)), headR, headR, 6, true, true)
	// Washer beneath head
	s.addCylinder(pos.sub(d.scale(headH*0.25)), pos, headR*1.28, headR*1.28, 10, true, true)
	if shankLen > 0 {
		s.addCylinder(pos.sub(d.scale(shankLen)), pos, headR*0.52, headR*0.52, 8, true, false)
	}
}

// addHelicalSeam wraps a raised spiral lock-seam ridge along a cylinder oriented on Z.
func (s *mvntdSubmesh) addHelicalSeam(cx, cy, z0, z1, radius, pitch, ridgeW, ridgeH float64, segsPerTurn int) {
	span := z1 - z0
	if span <= 0 || pitch <= 0 || segsPerTurn < 8 {
		return
	}
	turns := span / pitch
	steps := int(math.Ceil(turns * float64(segsPerTurn)))
	if steps < 4 {
		steps = 4
	}
	hw := ridgeW * 0.5
	rIn := radius - 0.001
	rOut := radius + ridgeH

	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		za := z0 + t0*span
		zb := z0 + t1*span
		a0 := t0 * turns * 2.0 * math.Pi
		a1 := t1 * turns * 2.0 * math.Pi

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Outer crest quad
		o0 := mvntdVec3{cx + rOut*c0, cy + rOut*s0, za - hw}
		o1 := mvntdVec3{cx + rOut*c1, cy + rOut*s1, zb - hw}
		o2 := mvntdVec3{cx + rOut*c1, cy + rOut*s1, zb + hw}
		o3 := mvntdVec3{cx + rOut*c0, cy + rOut*s0, za + hw}
		s.addFlatQuad(o0, o1, o2, o3, ridgeW, 0.05)

		// Leading bevel flank (-Z side)
		b0 := mvntdVec3{cx + rIn*c0, cy + rIn*s0, za - hw*1.4}
		b1 := mvntdVec3{cx + rIn*c1, cy + rIn*s1, zb - hw*1.4}
		s.addFlatQuad(b0, b1, o1, o0, ridgeW, ridgeH)

		// Trailing bevel flank (+Z side)
		f0 := mvntdVec3{cx + rIn*c0, cy + rIn*s0, za + hw*1.4}
		f1 := mvntdVec3{cx + rIn*c1, cy + rIn*s1, zb + hw*1.4}
		s.addFlatQuad(o3, o2, f1, f0, ridgeW, ridgeH)
	}
}

// ---------------------------------------------------------------------------
// Material Palette
// ---------------------------------------------------------------------------

type mvntdMats struct {
	sheet    *mvntdSubmesh
	flange   *mvntdSubmesh
	hardware *mvntdSubmesh
	gasket   *mvntdSubmesh
	interior *mvntdSubmesh
	grille   *mvntdSubmesh
	fan      *mvntdSubmesh
	accent   *mvntdSubmesh
	light    *mvntdSubmesh
	status   *mvntdSubmesh
}

func mvntdNewMats() *mvntdMats {
	return &mvntdMats{
		sheet:    &mvntdSubmesh{},
		flange:   &mvntdSubmesh{},
		hardware: &mvntdSubmesh{},
		gasket:   &mvntdSubmesh{},
		interior: &mvntdSubmesh{},
		grille:   &mvntdSubmesh{},
		fan:      &mvntdSubmesh{},
		accent:   &mvntdSubmesh{},
		light:    &mvntdSubmesh{},
		status:   &mvntdSubmesh{},
	}
}

func mvntdAllSubmeshes(m *mvntdMats) []*mvntdSubmesh {
	return []*mvntdSubmesh{
		m.sheet, m.flange, m.hardware, m.gasket, m.interior,
		m.grille, m.fan, m.accent, m.light, m.status,
	}
}

func mvntdSheetPreset(preset string) (math3d.Vec4, float32, float32) {
	switch preset {
	case "brushed":
		return math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.80, W: 1.0}, 0.92, 0.26
	case "painted":
		return math3d.Vec4{X: 0.74, Y: 0.75, Z: 0.72, W: 1.0}, 0.16, 0.56
	case "weathered":
		return math3d.Vec4{X: 0.48, Y: 0.46, Z: 0.43, W: 1.0}, 0.62, 0.64
	case "gunmetal":
		return math3d.Vec4{X: 0.27, Y: 0.30, Z: 0.34, W: 1.0}, 0.84, 0.42
	default: // galvanized
		return math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.74, W: 1.0}, 0.86, 0.36
	}
}

// ---------------------------------------------------------------------------
// Shared Mechanical Sub-Assemblies
// ---------------------------------------------------------------------------

// mvntdAddExhaustFan builds a detailed axial exhaust fan assembly centered at
// (cx, cy, cz) blowing along +Z.
func mvntdAddExhaustFan(m *mvntdMats, cx, cy, cz, fanR, depth float64, bladeCount int, baseAngle float64, scifi bool) {
	if fanR < 0.04 {
		return
	}
	shroudR := fanR * 1.03
	wallT := math.Max(0.01, fanR*0.06)
	hubR := fanR * 0.28
	if scifi {
		hubR = fanR * 0.33
	}

	// Circular shroud ring
	m.flange.addHollowCylinder(
		mvntdVec3{cx, cy, cz - depth*0.5},
		mvntdVec3{cx, cy, cz + depth*0.5},
		shroudR, shroudR-wallT, 24, true, true,
	)

	// Central motor housing cylinder
	m.fan.addCylinder(
		mvntdVec3{cx, cy, cz - depth*0.42},
		mvntdVec3{cx, cy, cz + depth*0.36},
		hubR, hubR*0.92, 18, true, true,
	)
	// Aerodynamic spinner nose cone on front
	m.hardware.addSphere(mvntdVec3{cx, cy, cz + depth*0.36}, hubR*0.78, 8, 14)

	// Radial stator support struts (4 struts holding motor hub to shroud)
	strutCount := 4
	strutR := math.Max(0.006, fanR*0.032)
	for i := 0; i < strutCount; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pIn := mvntdVec3{cx + hubR*0.85*ca, cy + hubR*0.85*sa, cz - depth*0.28}
		pOut := mvntdVec3{cx + (shroudR-wallT*0.5)*ca, cy + (shroudR-wallT*0.5)*sa, cz - depth*0.28}
		m.hardware.addCylinder(pIn, pOut, strutR, strutR, 8, true, true)
	}

	// Pitched impeller blades
	bladeLen := (shroudR - wallT*1.4) - hubR*0.85
	bladeChord := fanR * 0.32
	if scifi {
		bladeChord = fanR * 0.38
	}
	bladeThick := math.Max(0.004, fanR*0.022)
	pitchAng := 0.52 // ~30 deg pitch

	for i := 0; i < bladeCount; i++ {
		ang := baseAngle + float64(i)*2.0*math.Pi/float64(bladeCount)
		rad := mvntdVec3{math.Cos(ang), math.Sin(ang), 0}
		tan := mvntdVec3{-math.Sin(ang), math.Cos(ang), 0}
		zAx := mvntdVec3{0, 0, 1}

		// Pitch the blade chord around its radial axis.
		chordDir := tan.scale(math.Cos(pitchAng)).add(zAx.scale(math.Sin(pitchAng))).norm()
		thickDir := rad.cross(chordDir).norm()

		midR := hubR*0.85 + bladeLen*0.5
		bCenter := mvntdVec3{cx + rad.x*midR, cy + rad.y*midR, cz + depth*0.04}
		m.fan.addOrientedBox(bCenter, rad, chordDir, thickDir, bladeLen, bladeChord, bladeThick)
	}
}

// mvntdAddHingedLouverGrille builds a recessed rectangular register frame with
// an angled louvered vent cover on the +X face of a duct, hinged on its bottom edge.
func mvntdAddHingedLouverGrille(m *mvntdMats, faceX, cy, cz, grilleLen, grilleH, frameDepth float64, open, scifi bool) {
	frameT := math.Max(0.018, math.Min(grilleH, grilleLen)*0.08)
	// Outer bezel frame (4 bars around opening)
	m.grille.addBox(faceX+frameDepth*0.35, cy+grilleH*0.5+frameT*0.5, cz, frameDepth, frameT, grilleLen+frameT*2)
	m.grille.addBox(faceX+frameDepth*0.35, cy-grilleH*0.5-frameT*0.5, cz, frameDepth, frameT, grilleLen+frameT*2)
	m.grille.addBox(faceX+frameDepth*0.35, cy, cz-grilleLen*0.5-frameT*0.5, frameDepth, grilleH, frameT)
	m.grille.addBox(faceX+frameDepth*0.35, cy, cz+grilleLen*0.5+frameT*0.5, frameDepth, grilleH, frameT)

	// Recessed dark interior opening sleeve
	m.interior.addBox(faceX-frameDepth*0.3, cy, cz, frameDepth*0.7, grilleH*0.98, grilleLen*0.98)

	// Corner mounting screws on bezel
	boltR := math.Max(0.005, frameT*0.24)
	for _, sy := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bp := mvntdVec3{
				faceX + frameDepth*0.85,
				cy + sy*(grilleH*0.5+frameT*0.5),
				cz + sz*(grilleLen*0.5+frameT*0.5),
			}
			m.hardware.addHexBolt(bp, mvntdVec3{1, 0, 0}, boltR, boltR*0.7, 0)
		}
	}

	// Barrel hinges along the bottom edge (z-axis pivot)
	pivot := mvntdVec3{faceX + frameDepth*0.85, cy - grilleH*0.5 - frameT*0.15, cz}
	hingeR := math.Max(0.007, frameT*0.34)
	for _, hz := range []float64{-grilleLen * 0.32, grilleLen * 0.32} {
		m.hardware.addCylinder(
			mvntdVec3{pivot.x, pivot.y, cz + hz - frameT*0.7},
			mvntdVec3{pivot.x, pivot.y, cz + hz + frameT*0.7},
			hingeR, hingeR, 10, true, true,
		)
	}

	// Cover door rotation: closed = 0 rad, open = swings downward/outward ~102 deg around Z axis.
	openAngle := 0.0
	if open {
		openAngle = -1.78
	}

	// Helper to emit a box on the hinged door, rotated around the bottom Z pivot.
	addDoorBox := func(sub *mvntdSubmesh, localCenter mvntdVec3, sx, sy, sz float64, localTiltX float64) {
		// Base axes in closed door frame: +X outward, +Y upward, +Z along duct.
		u := mvntdVec3{1, 0, 0}
		v := mvntdVec3{0, 1, 0}
		w := mvntdVec3{0, 0, 1}
		if localTiltX != 0 {
			// Tilt louver slat around Z axis so air deflects downward.
			c, sn := math.Cos(localTiltX), math.Sin(localTiltX)
			u2 := u.scale(c).add(v.scale(sn))
			v2 := u.scale(-sn).add(v.scale(c))
			u, v = u2, v2
		}
		worldPos := mvntdRotateAroundAxis(localCenter, pivot, mvntdVec3{0, 0, 1}, openAngle)
		rotU := mvntdRotateAroundAxis(pivot.add(u), pivot, mvntdVec3{0, 0, 1}, openAngle).sub(pivot)
		rotV := mvntdRotateAroundAxis(pivot.add(v), pivot, mvntdVec3{0, 0, 1}, openAngle).sub(pivot)
		rotW := mvntdRotateAroundAxis(pivot.add(w), pivot, mvntdVec3{0, 0, 1}, openAngle).sub(pivot)
		sub.addOrientedBox(worldPos, rotU, rotV, rotW, sx, sy, sz)
	}

	doorX := faceX + frameDepth*0.72
	doorT := math.Max(0.012, frameDepth*0.42)
	stileT := frameT * 0.72

	// Door perimeter frame
	addDoorBox(m.grille, mvntdVec3{doorX, cy + grilleH*0.5 - stileT*0.5, cz}, doorT, stileT, grilleLen, 0)
	addDoorBox(m.grille, mvntdVec3{doorX, cy - grilleH*0.5 + stileT*0.5, cz}, doorT, stileT, grilleLen, 0)
	addDoorBox(m.grille, mvntdVec3{doorX, cy, cz - grilleLen*0.5 + stileT*0.5}, doorT, grilleH-stileT*2, stileT, 0)
	addDoorBox(m.grille, mvntdVec3{doorX, cy, cz + grilleLen*0.5 - stileT*0.5}, doorT, grilleH-stileT*2, stileT, 0)

	// Center vertical mullion on wide grilles
	if grilleLen > 0.35 {
		addDoorBox(m.grille, mvntdVec3{doorX, cy, cz}, doorT*0.8, grilleH-stileT*2, stileT*0.65, 0)
	}

	// Angled horizontal louver slats
	slatCount := 5
	if scifi {
		slatCount = 4
	}
	innerH := grilleH - stileT*2.2
	slatPitch := innerH / float64(slatCount+1)
	slatDepth := doorT * 1.45
	slatThick := math.Max(0.004, stileT*0.24)
	if scifi {
		slatThick = math.Max(0.008, stileT*0.42)
	}
	for i := 1; i <= slatCount; i++ {
		sy := (cy - innerH*0.5) + float64(i)*slatPitch
		addDoorBox(m.grille, mvntdVec3{doorX, sy, cz}, slatDepth, slatThick, grilleLen-stileT*1.6, 0.58)
	}

	// Quarter-turn stealth latches / grab handle on top edge of door
	latchY := cy + grilleH*0.5 - stileT*0.5
	for _, lz := range []float64{-grilleLen * 0.28, grilleLen * 0.28} {
		addDoorBox(m.hardware, mvntdVec3{doorX + doorT*0.75, latchY, cz + lz}, doorT*0.8, stileT*0.55, stileT*1.1, 0)
	}
	if scifi {
		// Armored pull-handle bar
		addDoorBox(m.accent, mvntdVec3{doorX + doorT*1.15, latchY - stileT*0.15, cz}, doorT*0.45, stileT*0.45, grilleLen*0.36, 0)
	}
}

// mvntdAddWarningBeacon adds an industrial caged warning indicator light box.
func mvntdAddWarningBeacon(m *mvntdMats, bx, by, bz float64, sideSign float64, scale float64) {
	boxS := 0.075 * scale
	// Junction box
	m.flange.addBox(bx, by, bz, boxS*0.8, boxS, boxS)
	// Armored conduit stub into duct wall
	m.hardware.addCylinder(
		mvntdVec3{bx - sideSign*boxS*0.4, by, bz},
		mvntdVec3{bx - sideSign*boxS*1.1, by, bz},
		boxS*0.16, boxS*0.16, 8, true, true,
	)
	// Lamp bezel ring
	lampX := bx + sideSign*boxS*0.52
	m.accent.addCylinder(
		mvntdVec3{bx + sideSign*boxS*0.35, by, bz},
		mvntdVec3{lampX, by, bz},
		boxS*0.38, boxS*0.34, 12, true, true,
	)
	// Glowing lens dome
	m.light.addSphere(mvntdVec3{lampX + sideSign*boxS*0.12, by, bz}, boxS*0.29, 8, 12)
	// Protective wire cage cross-bars
	cageX := lampX + sideSign*boxS*0.42
	m.hardware.addCylinder(
		mvntdVec3{cageX, by - boxS*0.32, bz},
		mvntdVec3{cageX, by + boxS*0.32, bz},
		boxS*0.04, boxS*0.04, 6, true, true,
	)
	m.hardware.addCylinder(
		mvntdVec3{cageX, by, bz - boxS*0.32},
		mvntdVec3{cageX, by, bz + boxS*0.32},
		boxS*0.04, boxS*0.04, 6, true, true,
	)
}

// ---------------------------------------------------------------------------
// Style 1: Rectangular Galvanized Sheet-Metal Ceiling Duct Run ("rect")
// ---------------------------------------------------------------------------

func mvntdBuildRect(m *mvntdMats, opts mvntdOptions, rng *mvntdRNG) {
	L := opts.Length
	W := opts.Width
	H := opts.Height
	sections := opts.Sections

	wallT := math.Max(0.012, math.Min(W, H)*0.032)
	flangeOut := math.Max(0.032, math.Min(W, H)*0.085)
	flangeThick := math.Max(0.016, flangeOut*0.45)
	gasketT := flangeThick * 0.22
	bulge := math.Max(0.005, math.Min(W, H)*0.016)
	secLen := L / float64(sections)
	zStart := -L * 0.5
	cy := H * 0.5

	// Build each rectangular sheet-metal section with X cross-break creases and interior shell.
	for i := 0; i < sections; i++ {
		z0 := zStart + float64(i)*secLen
		z1 := z0 + secLen
		inZ0 := z0 + flangeThick*0.4
		inZ1 := z1 - flangeThick*0.4
		if inZ1 <= inZ0 {
			inZ0, inZ1 = z0, z1
		}

		hx := W * 0.5
		hy := H * 0.5
		ihx := math.Max(0.02, hx-wallT)
		ihy := math.Max(0.02, hy-wallT)

		// Exterior faces with cross-break creases
		// Top (+Y)
		m.sheet.addCrossBreakQuad(
			mvntdVec3{-hx, cy + hy, inZ1}, mvntdVec3{hx, cy + hy, inZ1},
			mvntdVec3{hx, cy + hy, inZ0}, mvntdVec3{-hx, cy + hy, inZ0},
			bulge, W, secLen,
		)
		// Bottom (-Y)
		m.sheet.addCrossBreakQuad(
			mvntdVec3{-hx, cy - hy, inZ0}, mvntdVec3{hx, cy - hy, inZ0},
			mvntdVec3{hx, cy - hy, inZ1}, mvntdVec3{-hx, cy - hy, inZ1},
			bulge, W, secLen,
		)
		// Right (+X)
		m.sheet.addCrossBreakQuad(
			mvntdVec3{hx, cy - hy, inZ1}, mvntdVec3{hx, cy - hy, inZ0},
			mvntdVec3{hx, cy + hy, inZ0}, mvntdVec3{hx, cy + hy, inZ1},
			bulge, secLen, H,
		)
		// Left (-X)
		m.sheet.addCrossBreakQuad(
			mvntdVec3{-hx, cy - hy, inZ0}, mvntdVec3{-hx, cy - hy, inZ1},
			mvntdVec3{-hx, cy + hy, inZ1}, mvntdVec3{-hx, cy + hy, inZ0},
			bulge, secLen, H,
		)

		// Interior dark lining (4 inward-facing quads so open ends & open hatch show hollow interior)
		// Interior Top (faces -Y)
		m.interior.addFlatQuad(
			mvntdVec3{-ihx, cy + ihy, z0}, mvntdVec3{ihx, cy + ihy, z0},
			mvntdVec3{ihx, cy + ihy, z1}, mvntdVec3{-ihx, cy + ihy, z1},
			W, secLen,
		)
		// Interior Bottom (faces +Y)
		m.interior.addFlatQuad(
			mvntdVec3{-ihx, cy - ihy, z1}, mvntdVec3{ihx, cy - ihy, z1},
			mvntdVec3{ihx, cy - ihy, z0}, mvntdVec3{-ihx, cy - ihy, z0},
			W, secLen,
		)
		// Interior +X wall (faces -X)
		m.interior.addFlatQuad(
			mvntdVec3{ihx, cy - ihy, z0}, mvntdVec3{ihx, cy - ihy, z1},
			mvntdVec3{ihx, cy + ihy, z1}, mvntdVec3{ihx, cy + ihy, z0},
			secLen, H,
		)
		// Interior -X wall (faces +X)
		m.interior.addFlatQuad(
			mvntdVec3{-ihx, cy - ihy, z1}, mvntdVec3{-ihx, cy - ihy, z0},
			mvntdVec3{-ihx, cy + ihy, z0}, mvntdVec3{-ihx, cy + ihy, z1},
			secLen, H,
		)
	}

	// End wall thickness caps at zStart and zStart+L so duct walls have solid rims.
	for _, zEnd := range []float64{zStart, zStart + L} {
		m.flange.addBox(0, cy+H*0.5-wallT*0.5, zEnd, W, wallT, wallT*0.9)
		m.flange.addBox(0, cy-H*0.5+wallT*0.5, zEnd, W, wallT, wallT*0.9)
		m.flange.addBox(W*0.5-wallT*0.5, cy, zEnd, wallT, H-wallT*2, wallT*0.9)
		m.flange.addBox(-W*0.5+wallT*0.5, cy, zEnd, wallT, H-wallT*2, wallT*0.9)
	}

	// Bolted TDF joint flanges at every section boundary (0..sections).
	boltR := math.Max(0.007, flangeOut*0.18)
	for i := 0; i <= sections; i++ {
		zf := zStart + float64(i)*secLen
		isJoint := i > 0 && i < sections
		fW := W + flangeOut*2

		// Perimeter flange bars (top, bottom, left, right)
		addFlangeRing := func(zc, thick float64) {
			m.flange.addBox(0, cy+H*0.5+flangeOut*0.5, zc, fW, flangeOut, thick)
			m.flange.addBox(0, cy-H*0.5-flangeOut*0.5, zc, fW, flangeOut, thick)
			m.flange.addBox(W*0.5+flangeOut*0.5, cy, zc, flangeOut, H, thick)
			m.flange.addBox(-W*0.5-flangeOut*0.5, cy, zc, flangeOut, H, thick)
		}

		if isJoint {
			// Mating double flange with neoprene gasket sandwiched between
			addFlangeRing(zf-flangeThick*0.55, flangeThick*0.85)
			addFlangeRing(zf+flangeThick*0.55, flangeThick*0.85)
			m.gasket.addBox(0, cy+H*0.5+flangeOut*0.48, zf, fW*0.99, flangeOut*0.96, gasketT)
			m.gasket.addBox(0, cy-H*0.5-flangeOut*0.48, zf, fW*0.99, flangeOut*0.96, gasketT)
			m.gasket.addBox(W*0.5+flangeOut*0.48, cy, zf, flangeOut*0.96, H, gasketT)
			m.gasket.addBox(-W*0.5-flangeOut*0.48, cy, zf, flangeOut*0.96, H, gasketT)
		} else {
			addFlangeRing(zf, flangeThick)
		}

		// Corner clip cleats and hex bolts
		cleatS := flangeOut * 1.15
		boltOffZ := flangeThick * 0.65
		if isJoint {
			boltOffZ = flangeThick * 1.05
		}
		for _, sx := range []float64{-1, 1} {
			for _, sy := range []float64{-1, 1} {
				cxPos := sx * (W*0.5 + flangeOut*0.52)
				cyPos := cy + sy*(H*0.5+flangeOut*0.52)
				m.hardware.addBox(cxPos, cyPos, zf, cleatS*0.7, cleatS*0.7, boltOffZ*1.85)
				m.hardware.addHexBolt(mvntdVec3{cxPos, cyPos, zf + boltOffZ}, mvntdVec3{0, 0, 1}, boltR, boltR*0.85, 0)
				m.hardware.addHexBolt(mvntdVec3{cxPos, cyPos, zf - boltOffZ}, mvntdVec3{0, 0, -1}, boltR, boltR*0.85, 0)
			}
		}

		// Mid-span flange cleat bolts along top and bottom
		m.hardware.addHexBolt(mvntdVec3{0, cy + H*0.5 + flangeOut*0.55, zf + boltOffZ}, mvntdVec3{0, 0, 1}, boltR*0.85, boltR*0.75, 0)
		m.hardware.addHexBolt(mvntdVec3{0, cy - H*0.5 - flangeOut*0.55, zf + boltOffZ}, mvntdVec3{0, 0, 1}, boltR*0.85, boltR*0.75, 0)
	}

	// Threaded steel ceiling hanger trapeze brackets
	if opts.Hangers {
		strutH := math.Max(0.028, math.Min(W, H)*0.07)
		strutW := strutH * 1.1
		rodR := math.Max(0.007, strutH*0.26)
		rodDrop := math.Max(0.32, H*0.78)
		trapezeSpan := W + flangeOut*2 + strutH*3.2
		rodX := trapezeSpan*0.5 - strutH*0.65

		var hangerZs []float64
		if sections == 1 {
			hangerZs = []float64{zStart + L*0.25, zStart + L*0.75}
		} else {
			for i := 0; i < sections; i++ {
				hangerZs = append(hangerZs, zStart+(float64(i)+0.5)*secLen)
			}
		}

		for _, hz := range hangerZs {
			strutY := cy - H*0.5 - strutH*0.5 - 0.008
			// Unistrut C-channel bottom bar
			m.hardware.addBox(0, strutY, hz, trapezeSpan, strutH, strutW)
			// Neoprene vibration-isolation pad between duct and strut
			m.gasket.addBox(0, cy-H*0.5-0.004, hz, W*0.96, 0.008, strutW*1.1)

			topY := cy + H*0.5 + rodDrop
			for _, sx := range []float64{-1, 1} {
				rx := sx * rodX
				// Threaded hanger rod
				m.hardware.addCylinder(
					mvntdVec3{rx, strutY - strutH*0.75, hz},
					mvntdVec3{rx, topY, hz},
					rodR, rodR, 10, true, true,
				)
				// Lower & upper lock nuts on strut bar
				m.hardware.addHexBolt(mvntdVec3{rx, strutY - strutH*0.52, hz}, mvntdVec3{0, -1, 0}, rodR*1.9, rodR*1.4, 0)
				m.hardware.addHexBolt(mvntdVec3{rx, strutY + strutH*0.52, hz}, mvntdVec3{0, 1, 0}, rodR*1.9, rodR*1.4, 0)
				// Ceiling anchor plate & top lock nut
				m.flange.addBox(rx, topY+strutH*0.25, hz, strutH*2.2, strutH*0.45, strutH*2.2)
				m.hardware.addHexBolt(mvntdVec3{rx, topY - strutH*0.05, hz}, mvntdVec3{0, -1, 0}, rodR*1.9, rodR*1.4, 0)
			}
		}
	}

	// Side louvered register grille & hinged access vent cover on middle section (+X face)
	midIdx := sections / 2
	grilleZ := zStart + (float64(midIdx)+0.5)*secLen
	grilleLen := math.Min(secLen*0.62, math.Max(0.28, H*1.15))
	grilleH := H * 0.68
	mvntdAddHingedLouverGrille(m, W*0.5, cy, grilleZ, grilleLen, grilleH, math.Max(0.024, wallT*1.8), opts.Open, false)

	// Optional interior exhaust fan near the +Z end
	if opts.Fan {
		fanR := math.Min(W, H)*0.41 - wallT
		fanZ := zStart + L - math.Min(secLen*0.32, 0.35)
		// Square internal mounting baffle around fan shroud
		baffleT := wallT * 0.9
		m.interior.addBox(0, cy+(H*0.5+fanR)*0.5, fanZ, W-wallT*2, H*0.5-fanR, baffleT)
		m.interior.addBox(0, cy-(H*0.5+fanR)*0.5, fanZ, W-wallT*2, H*0.5-fanR, baffleT)
		mvntdAddExhaustFan(m, 0, cy, fanZ, fanR, math.Min(0.18, secLen*0.22), 6, rng.rangeF(0, math.Pi*2), false)
	}

	// Warning/airflow indicator light box mounted on +X side near the +Z flange
	beaconZ := zStart + L - flangeThick*2.6 - 0.08
	beaconScale := math.Max(0.75, math.Min(1.35, H/0.48))
	mvntdAddWarningBeacon(m, W*0.5+0.045*beaconScale, cy+H*0.18, beaconZ, 1.0, beaconScale)
}

// ---------------------------------------------------------------------------
// Style 2: Cylindrical Spiral-Seam Exposed Loft Air Duct ("spiral")
// ---------------------------------------------------------------------------

func mvntdBuildSpiral(m *mvntdMats, opts mvntdOptions, rng *mvntdRNG) {
	L := opts.Length
	W := opts.Width
	H := opts.Height
	sections := opts.Sections

	radius := 0.5 * math.Min(W, H)
	wallT := math.Max(0.01, radius*0.055)
	rIn := math.Max(0.02, radius-wallT)
	cy := radius

	// Reserve end span for a 90-degree 5-gore stamped elbow turning toward +X.
	elbowR := math.Max(radius*1.35, math.Min(L*0.28, radius*1.85))
	straightLen := math.Max(radius*1.4, L-elbowR)
	secLen := straightLen / float64(sections)
	zStart := -L * 0.5
	zElbowStart := zStart + straightLen

	// Build modular cylindrical spiral-seam straight sections along Z.
	pitch := math.Max(0.10, radius*0.62)
	ridgeW := math.Max(0.012, radius*0.045)
	ridgeH := math.Max(0.004, radius*0.022)

	for i := 0; i < sections; i++ {
		z0 := zStart + float64(i)*secLen
		z1 := z0 + secLen
		// Main hollow cylindrical shell
		m.sheet.addHollowCylinder(
			mvntdVec3{0, cy, z0}, mvntdVec3{0, cy, z1},
			radius, rIn, 28, i == 0, false,
		)
		// Dark interior liner slightly inside
		m.interior.addHollowCylinder(
			mvntdVec3{0, cy, z0 + 0.005}, mvntdVec3{0, cy, z1 - 0.005},
			rIn+0.001, math.Max(0.01, rIn-0.003), 24, false, false,
		)
		// Helical spiral lock-seam ridge
		m.flange.addHelicalSeam(0, cy, z0+0.03, z1-0.03, radius, pitch, ridgeW, ridgeH, 24)
	}

	// Bolted coupling bands at section joints and intake end.
	bandW := math.Max(0.055, radius*0.24)
	bandR := radius + math.Max(0.012, radius*0.045)
	boltR := math.Max(0.007, radius*0.028)
	for i := 0; i <= sections; i++ {
		zb := zStart + float64(i)*secLen
		m.flange.addHollowCylinder(
			mvntdVec3{0, cy, zb - bandW*0.5},
			mvntdVec3{0, cy, zb + bandW*0.5},
			bandR, radius-0.002, 28, true, true,
		)
		// Raised bead ribs on both edges of the coupling band
		for _, dz := range []float64{-bandW * 0.34, bandW * 0.34} {
			m.hardware.addHollowCylinder(
				mvntdVec3{0, cy, zb + dz - bandW*0.08},
				mvntdVec3{0, cy, zb + dz + bandW*0.08},
				bandR+0.005, bandR-0.002, 24, true, true,
			)
		}
		// Draw-latch clamp ears on +X side of coupling band
		m.hardware.addBox(bandR+0.014, cy+0.014, zb, 0.026, 0.012, bandW*0.7)
		m.hardware.addBox(bandR+0.014, cy-0.014, zb, 0.026, 0.012, bandW*0.7)
		m.hardware.addHexBolt(mvntdVec3{bandR + 0.018, cy + 0.022, zb}, mvntdVec3{0, 1, 0}, boltR, boltR*0.8, 0.044)
	}

	// 90-degree segmented 5-gore stamped sheet-metal elbow turning from +Z to +X.
	// Center of curvature is at (elbowR, cy, zElbowStart).
	elbowCenter := mvntdVec3{elbowR, cy, zElbowStart}
	gores := 5
	for g := 0; g < gores; g++ {
		a0 := float64(g) / float64(gores) * (math.Pi * 0.5)
		a1 := float64(g+1) / float64(gores) * (math.Pi * 0.5)
		p0 := mvntdVec3{elbowCenter.x - elbowR*math.Cos(a0), cy, elbowCenter.z + elbowR*math.Sin(a0)}
		p1 := mvntdVec3{elbowCenter.x - elbowR*math.Cos(a1), cy, elbowCenter.z + elbowR*math.Sin(a1)}

		m.sheet.addHollowCylinder(p0, p1, radius, rIn, 24, false, g == gores-1)
		// Raised stamped gore bead seam at each miter joint
		if g > 0 {
			dir := p1.sub(p0).norm()
			m.flange.addHollowCylinder(
				p0.sub(dir.scale(0.012)),
				p0.add(dir.scale(0.012)),
				radius+0.01, radius-0.002, 24, true, true,
			)
		}
	}
	// Terminal flanged collar at the +X elbow outlet
	outletPos := mvntdVec3{elbowCenter.x, cy, elbowCenter.z + elbowR}
	m.flange.addHollowCylinder(
		outletPos.sub(mvntdVec3{0.03, 0, 0}),
		outletPos.add(mvntdVec3{0.03, 0, 0}),
		bandR+0.012, rIn, 28, true, true,
	)

	// Side saddle tap collar & louvered diffuser register / hinged cleanout access door on +X side
	midIdx := sections / 2
	regZ := zStart + (float64(midIdx)+0.5)*secLen
	saddleLen := math.Min(secLen*0.58, radius*1.85)
	saddleH := radius * 1.15
	saddleOut := radius * 0.28
	// Rectangular saddle takeoff housing protruding from +X wall of cylinder
	m.flange.addBox(radius*0.82+saddleOut*0.5, cy, regZ, radius*0.36+saddleOut, saddleH+0.03, saddleLen+0.03)
	mvntdAddHingedLouverGrille(m, radius+saddleOut, cy, regZ, saddleLen, saddleH, 0.026, opts.Open, false)

	// Ceiling hanger clevis saddle straps & threaded suspension rods
	if opts.Hangers {
		strapW := math.Max(0.03, radius*0.14)
		strapR := radius + math.Max(0.014, radius*0.05)
		rodR := math.Max(0.007, radius*0.028)
		rodDrop := math.Max(0.34, radius*1.55)
		topY := cy + radius + rodDrop

		var hangerZs []float64
		if sections == 1 {
			hangerZs = []float64{zStart + straightLen*0.28, zStart + straightLen*0.72}
		} else {
			for i := 0; i < sections; i++ {
				hangerZs = append(hangerZs, zStart+(float64(i)+0.5)*secLen)
			}
		}

		for _, hz := range hangerZs {
			// Circular saddle hanger strap
			m.hardware.addHollowCylinder(
				mvntdVec3{0, cy, hz - strapW*0.5},
				mvntdVec3{0, cy, hz + strapW*0.5},
				strapR, radius+0.002, 24, true, true,
			)
			// Neoprene isolation liner inside strap
			m.gasket.addHollowCylinder(
				mvntdVec3{0, cy, hz - strapW*0.55},
				mvntdVec3{0, cy, hz + strapW*0.55},
				radius+0.004, radius-0.001, 24, false, false,
			)
			// Top clevis ear & pinch bolt
			earY := cy + strapR + 0.026
			m.hardware.addBox(-0.012, earY, hz, 0.008, 0.048, strapW*0.85)
			m.hardware.addBox(0.012, earY, hz, 0.008, 0.048, strapW*0.85)
			m.hardware.addHexBolt(mvntdVec3{0.02, earY, hz}, mvntdVec3{1, 0, 0}, boltR*0.9, boltR*0.8, 0.04)
			// Vertical threaded steel suspension rod
			m.hardware.addCylinder(
				mvntdVec3{0, earY + 0.01, hz},
				mvntdVec3{0, topY, hz},
				rodR, rodR, 10, true, true,
			)
			// Ceiling anchor plate & lock nut
			m.flange.addBox(0, topY+0.01, hz, strapW*2.2, 0.016, strapW*2.2)
			m.hardware.addHexBolt(mvntdVec3{0, topY - 0.008, hz}, mvntdVec3{0, -1, 0}, rodR*1.9, rodR*1.4, 0)
		}
	}

	// Interior inline booster exhaust fan near intake end (-Z)
	if opts.Fan {
		fanZ := zStart + math.Min(secLen*0.35, 0.36)
		mvntdAddExhaustFan(m, 0, cy, fanZ, rIn*0.94, math.Min(0.18, secLen*0.24), 7, rng.rangeF(0, math.Pi*2), false)
	}

	// Airflow sensor box & warning beacon on -X side
	beaconZ := zStart + straightLen*0.22
	beaconScale := math.Max(0.75, math.Min(1.3, radius/0.24))
	mvntdAddWarningBeacon(m, -(radius + 0.04*beaconScale), cy+radius*0.25, beaconZ, -1.0, beaconScale)
}

// ---------------------------------------------------------------------------
// Style 3: Sci-Fi Heavy Armored Bulkhead Exhaust Shaft ("scifi")
// ---------------------------------------------------------------------------

func mvntdBuildSciFi(m *mvntdMats, opts mvntdOptions, rng *mvntdRNG) {
	L := opts.Length
	W := opts.Width
	H := opts.Height
	sections := opts.Sections

	wallT := math.Max(0.022, math.Min(W, H)*0.055)
	chamfer := math.Min(W, H) * 0.16
	ribOut := math.Max(0.045, math.Min(W, H)*0.115)
	ribThick := math.Max(0.036, ribOut*0.72)
	secLen := L / float64(sections)
	zStart := -L * 0.5
	cy := H * 0.5

	hx := W * 0.5
	hy := H * 0.5
	ihx := math.Max(0.03, hx-wallT)
	ihy := math.Max(0.03, hy-wallT)

	// Chamfered octagonal cross-section helper (8 corners CCW in XY plane).
	octRing := func(rx, ry, ch float64) [8][2]float64 {
		return [8][2]float64{
			{rx - ch, cy + ry},
			{-rx + ch, cy + ry},
			{-rx, cy + ry - ch},
			{-rx, cy - ry + ch},
			{-rx + ch, cy - ry},
			{rx - ch, cy - ry},
			{rx, cy - ry + ch},
			{rx, cy + ry - ch},
		}
	}

	outerPts := octRing(hx, hy, chamfer)
	innerPts := octRing(ihx, ihy, chamfer*0.75)

	// Build each armored shaft section with chamfered octagonal hull and recessed side armor panels.
	for i := 0; i < sections; i++ {
		z0 := zStart + float64(i)*secLen
		z1 := z0 + secLen

		// Outer armored hull walls
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			p0 := mvntdVec3{outerPts[k][0], outerPts[k][1], z0}
			p1 := mvntdVec3{outerPts[k][0], outerPts[k][1], z1}
			p2 := mvntdVec3{outerPts[kn][0], outerPts[kn][1], z1}
			p3 := mvntdVec3{outerPts[kn][0], outerPts[kn][1], z0}
			m.sheet.addFlatQuad(p0, p3, p2, p1, math.Hypot(p3.x-p0.x, p3.y-p0.y), secLen)
		}

		// Inner dark crawl-shaft liner walls (reversed winding for inward normals)
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			p0 := mvntdVec3{innerPts[k][0], innerPts[k][1], z0}
			p1 := mvntdVec3{innerPts[kn][0], innerPts[kn][1], z0}
			p2 := mvntdVec3{innerPts[kn][0], innerPts[kn][1], z1}
			p3 := mvntdVec3{innerPts[k][0], innerPts[k][1], z1}
			m.interior.addFlatQuad(p0, p3, p2, p1, secLen, math.Hypot(p1.x-p0.x, p1.y-p0.y))
		}

		// Raised armor plating pads on top, bottom, and -X faces
		zMid := (z0 + z1) * 0.5
		padLen := secLen * 0.66
		padT := wallT * 0.42
		m.sheet.addBox(0, cy+hy+padT*0.5, zMid, W-chamfer*2.4, padT, padLen)
		m.sheet.addBox(0, cy-hy-padT*0.5, zMid, W-chamfer*2.4, padT, padLen)
		m.sheet.addBox(-hx-padT*0.5, cy, zMid, padT, H-chamfer*2.4, padLen)

		// Interior recessed cyan/amber floor guide-light strips along the bottom inner corners
		stripY := cy - ihy + 0.008
		for _, sx := range []float64{-1, 1} {
			m.status.addBox(sx*(ihx-chamfer*0.85), stripY, zMid, 0.014, 0.01, secLen*0.55)
		}
	}

	// Solid end rims at zStart and zStart+L
	for _, zEnd := range []float64{zStart, zStart + L} {
		isBack := zEnd == zStart
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			o0 := mvntdVec3{outerPts[k][0], outerPts[k][1], zEnd}
			o1 := mvntdVec3{outerPts[kn][0], outerPts[kn][1], zEnd}
			i1 := mvntdVec3{innerPts[kn][0], innerPts[kn][1], zEnd}
			i0 := mvntdVec3{innerPts[k][0], innerPts[k][1], zEnd}
			if isBack {
				m.flange.addFlatQuad(o0, i0, i1, o1, wallT, 0.2)
			} else {
				m.flange.addFlatQuad(o1, i1, i0, o0, wallT, 0.2)
			}
		}
	}

	// Heavy armored bulkhead structural rib collars at every section joint (0..sections)
	ribOuter := octRing(hx+ribOut, hy+ribOut, chamfer*1.15)
	boltR := math.Max(0.009, ribOut*0.20)
	for i := 0; i <= sections; i++ {
		zf := zStart + float64(i)*secLen
		z0 := zf - ribThick*0.5
		z1 := zf + ribThick*0.5

		// Collar outer shell & front/back annular faces
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			r0a := mvntdVec3{ribOuter[k][0], ribOuter[k][1], z0}
			r1a := mvntdVec3{ribOuter[kn][0], ribOuter[kn][1], z0}
			r0b := mvntdVec3{ribOuter[k][0], ribOuter[k][1], z1}
			r1b := mvntdVec3{ribOuter[kn][0], ribOuter[kn][1], z1}

			o0a := mvntdVec3{outerPts[k][0], outerPts[k][1], z0}
			o1a := mvntdVec3{outerPts[kn][0], outerPts[kn][1], z0}
			o0b := mvntdVec3{outerPts[k][0], outerPts[k][1], z1}
			o1b := mvntdVec3{outerPts[kn][0], outerPts[kn][1], z1}

			m.flange.addFlatQuad(r0a, r1a, r1b, r0b, 0.2, ribThick)
			m.flange.addFlatQuad(r0a, o0a, o1a, r1a, ribOut, 0.2)
			m.flange.addFlatQuad(r1b, o1b, o0b, r0b, ribOut, 0.2)
		}

		// Industrial hazard accent bands on top & bottom collar flats
		m.accent.addBox(0, cy+hy+ribOut+0.004, zf, (W-chamfer*2)*0.75, 0.008, ribThick*0.55)
		m.accent.addBox(0, cy-hy-ribOut-0.004, zf, (W-chamfer*2)*0.75, 0.008, ribThick*0.55)

		// Oversized hex bulkhead bolts on the 4 chamfered corners
		for _, sx := range []float64{-1, 1} {
			for _, sy := range []float64{-1, 1} {
				bx := sx * (hx + ribOut*0.55 - chamfer*0.32)
				by := cy + sy*(hy+ribOut*0.55-chamfer*0.32)
				m.hardware.addHexBolt(mvntdVec3{bx, by, z1}, mvntdVec3{0, 0, 1}, boltR, boltR*0.9, 0)
				m.hardware.addHexBolt(mvntdVec3{bx, by, z0}, mvntdVec3{0, 0, -1}, boltR, boltR*0.9, 0)
			}
		}
	}

	// External coolant/hydraulic bypass pipes running along the upper two chamfers
	pipeR := math.Max(0.014, math.Min(W, H)*0.036)
	for _, sx := range []float64{-1, 1} {
		px := sx * (hx - chamfer*0.32 + pipeR*1.2)
		py := cy + hy - chamfer*0.32 + pipeR*1.2
		m.accent.addCylinder(
			mvntdVec3{px, py, zStart + ribThick*0.5},
			mvntdVec3{px, py, zStart + L - ribThick*0.5},
			pipeR, pipeR, 12, true, true,
		)
	}

	// Heavy armored overhead trapeze hanger yokes & turnbuckle suspension rods
	if opts.Hangers {
		yokeH := math.Max(0.038, math.Min(W, H)*0.09)
		yokeW := yokeH * 1.15
		rodR := math.Max(0.011, yokeH*0.28)
		rodDrop := math.Max(0.36, H*0.82)
		span := W + ribOut*2 + yokeH*3.2
		rodX := span*0.5 - yokeH*0.65

		var hangerZs []float64
		if sections == 1 {
			hangerZs = []float64{zStart + L*0.25, zStart + L*0.75}
		} else {
			for i := 0; i < sections; i++ {
				hangerZs = append(hangerZs, zStart+(float64(i)+0.5)*secLen)
			}
		}

		for _, hz := range hangerZs {
			botY := cy - hy - yokeH*0.5 - 0.01
			topY := cy + hy + rodDrop
			// Heavy lower armored cradle beam
			m.flange.addBox(0, botY, hz, span, yokeH, yokeW)
			m.gasket.addBox(0, cy-hy-0.005, hz, W-chamfer*1.8, 0.01, yokeW*1.08)

			for _, sx := range []float64{-1, 1} {
				rx := sx * rodX
				// Thick suspension rod
				m.hardware.addCylinder(
					mvntdVec3{rx, botY - yokeH*0.65, hz},
					mvntdVec3{rx, topY, hz},
					rodR, rodR, 10, true, true,
				)
				// Mid-rod turnbuckle tensioner sleeve
				tbY := cy + hy + rodDrop*0.48
				m.accent.addCylinder(
					mvntdVec3{rx, tbY - yokeH*1.1, hz},
					mvntdVec3{rx, tbY + yokeH*1.1, hz},
					rodR*1.65, rodR*1.65, 6, true, true,
				)
				// Heavy ceiling bulkhead mounting gusset
				m.flange.addBox(rx, topY+yokeH*0.3, hz, yokeH*2.4, yokeH*0.55, yokeH*2.4)
				m.hardware.addHexBolt(mvntdVec3{rx, botY - yokeH*0.55, hz}, mvntdVec3{0, -1, 0}, rodR*1.9, rodR*1.4, 0)
			}
		}
	}

	// Armored side louvered exhaust grate / hinged stealth access hatch on +X face
	midIdx := sections / 2
	grilleZ := zStart + (float64(midIdx)+0.5)*secLen
	grilleLen := math.Min(secLen*0.64, math.Max(0.32, H*1.18))
	grilleH := H - chamfer*2.2
	if grilleH < H*0.45 {
		grilleH = H * 0.55
	}
	mvntdAddHingedLouverGrille(m, hx, cy, grilleZ, grilleLen, grilleH, math.Max(0.032, wallT*1.6), opts.Open, true)

	// Heavy armored turbine exhaust fan inside the +Z bulkhead end
	if opts.Fan {
		fanR := math.Min(ihx, ihy) * 0.86
		fanZ := zStart + L - math.Min(secLen*0.34, 0.38)
		mvntdAddExhaustFan(m, 0, cy, fanZ, fanR, math.Min(0.24, secLen*0.28), 8, rng.rangeF(0, math.Pi*2), true)
	}

	// Dual caged hazard warning beacons flanking the front bulkhead collar
	beaconZ := zStart + L - ribThick*1.6 - 0.06
	beaconScale := math.Max(0.85, math.Min(1.4, H/0.48))
	mvntdAddWarningBeacon(m, hx+0.045*beaconScale, cy+hy*0.24, beaconZ, 1.0, beaconScale)
	mvntdAddWarningBeacon(m, -(hx + 0.045*beaconScale), cy+hy*0.24, beaconZ, -1.0, beaconScale)
}

// ---------------------------------------------------------------------------
// Scene Assembly, Grounding, and GLB Export
// ---------------------------------------------------------------------------

func mvntdGroundSubmeshes(subs []*mvntdSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

func mvntdBuildScene(opts mvntdOptions) (*scenemodel.Built, mvntdReport, error) {
	rng := mvntdNewRNG(opts.Seed)
	mats := mvntdNewMats()

	switch opts.Style {
	case "rect":
		mvntdBuildRect(mats, opts, rng)
	case "spiral":
		mvntdBuildSpiral(mats, opts, rng)
	case "scifi":
		mvntdBuildSciFi(mats, opts, rng)
	default:
		return nil, mvntdReport{}, fmt.Errorf("gen mesh ventduct: unknown style %q", opts.Style)
	}

	mvntdGroundSubmeshes(mvntdAllSubmeshes(mats))

	sheetColor, sheetMetal, sheetRough := mvntdSheetPreset(opts.Material)
	flangeColor := math3d.Vec4{
		X: sheetColor.X * 0.84,
		Y: sheetColor.Y * 0.85,
		Z: sheetColor.Z * 0.87,
		W: 1.0,
	}

	accentColor := math3d.Vec4{X: 0.78, Y: 0.56, Z: 0.14, W: 1.0}
	if opts.Style == "scifi" {
		accentColor = math3d.Vec4{X: 0.86, Y: 0.62, Z: 0.08, W: 1.0}
	}

	fanColor := math3d.Vec4{X: 0.24, Y: 0.30, Z: 0.36, W: 1.0}
	if opts.Style == "scifi" {
		fanColor = math3d.Vec4{X: 0.32, Y: 0.26, Z: 0.22, W: 1.0}
	}

	var lightEm, statusEm math3d.Vec3
	lightBase := math3d.Vec4{X: 0.36, Y: 0.18, Z: 0.06, W: 1.0}
	statusBase := math3d.Vec4{X: 0.10, Y: 0.24, Z: 0.28, W: 1.0}
	if opts.Lit {
		lightBase = math3d.Vec4{X: 0.98, Y: 0.54, Z: 0.08, W: 1.0}
		lightEm = math3d.Vec3{X: 1.85, Y: 0.82, Z: 0.12}
		statusBase = math3d.Vec4{X: 0.18, Y: 0.88, Z: 0.96, W: 1.0}
		statusEm = math3d.Vec3{X: 0.28, Y: 1.35, Z: 1.55}
	}

	type mvntdMatDef struct {
		sub *mvntdSubmesh
		mat scenemodel.Material
	}

	matDefs := []mvntdMatDef{
		{
			sub: mats.sheet,
			mat: scenemodel.Material{
				Name:        "ventduct_sheet",
				DoubleSided: true,
				BaseColor:   sheetColor,
				Metallic:    sheetMetal,
				Roughness:   sheetRough,
			},
		},
		{
			sub: mats.flange,
			mat: scenemodel.Material{
				Name:        "ventduct_flange",
				DoubleSided: true,
				BaseColor:   flangeColor,
				Metallic:    0.84,
				Roughness:   0.42,
			},
		},
		{
			sub: mats.hardware,
			mat: scenemodel.Material{
				Name:      "ventduct_hardware",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.76, W: 1.0},
				Metallic:  0.90,
				Roughness: 0.30,
			},
		},
		{
			sub: mats.gasket,
			mat: scenemodel.Material{
				Name:      "ventduct_gasket",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.13, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.86,
			},
		},
		{
			sub: mats.interior,
			mat: scenemodel.Material{
				Name:      "ventduct_interior",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
				Metallic:  0.48,
				Roughness: 0.76,
			},
		},
		{
			sub: mats.grille,
			mat: scenemodel.Material{
				Name:      "ventduct_grille",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1.0},
				Metallic:  0.76,
				Roughness: 0.44,
			},
		},
		{
			sub: mats.fan,
			mat: scenemodel.Material{
				Name:      "ventduct_fan",
				BaseColor: fanColor,
				Metallic:  0.80,
				Roughness: 0.36,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "ventduct_accent",
				BaseColor: accentColor,
				Metallic:  0.34,
				Roughness: 0.46,
			},
		},
		{
			sub: mats.light,
			mat: scenemodel.Material{
				Name:      "ventduct_light",
				BaseColor: lightBase,
				Metallic:  0.08,
				Roughness: 0.18,
				Emissive:  lightEm,
			},
		},
		{
			sub: mats.status,
			mat: scenemodel.Material{
				Name:      "ventduct_status",
				BaseColor: statusBase,
				Metallic:  0.10,
				Roughness: 0.20,
				Emissive:  statusEm,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   authorwinding.FaceOutward(md.sub.positions, md.sub.normals, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "ventduct_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mvntdReport{}, fmt.Errorf("gen mesh ventduct: build scene graph: %w", err)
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

	rep := mvntdReport{
		Style:     opts.Style,
		Length:    opts.Length,
		Width:     opts.Width,
		Height:    opts.Height,
		Sections:  opts.Sections,
		Hangers:   opts.Hangers,
		Open:      opts.Open,
		Fan:       opts.Fan,
		Lit:       opts.Lit,
		Material:  opts.Material,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mvntdCleanVec3(bMin),
		BoundsMax: mvntdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mvntdWriteGLB(outPath string, opts mvntdOptions) (mvntdReport, error) {
	built, rep, err := mvntdBuildScene(opts)
	if err != nil {
		return mvntdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mvntdReport{}, fmt.Errorf("gen mesh ventduct: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mvntdReport{}, fmt.Errorf("gen mesh ventduct: mkdir: %w", err)
	}
	if err := mvntdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mvntdReport{}, fmt.Errorf("gen mesh ventduct: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mvntdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshventduct-*.tmp")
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
