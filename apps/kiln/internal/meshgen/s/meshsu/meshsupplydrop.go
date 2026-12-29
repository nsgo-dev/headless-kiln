package meshsu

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
	mspldDefaultStyle    = "military"
	mspldDefaultMaterial = "default"
	mspldDefaultOpen     = 0.0
	mspldDefaultLit      = true
	mspldDefaultSeed     = int64(1)

	mspldMinWidth  = 0.6
	mspldMaxWidth  = 4.0
	mspldMinDepth  = 0.6
	mspldMaxDepth  = 4.0
	mspldMinHeight = 0.6
	mspldMaxHeight = 4.5
)

var MeshsupplydropCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshsupplydrop",
	Summary: "Generate procedural airdrop and orbital tactical supply crate GLBs (military parachute pallet, battle-royale care package, sci-fi orbital drop pod), and an orbital drop crate on legs, a strapped airdrop pallet and a medical drop crate",
	Define:  mspldDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"orbital-crate", "orbital"}, {"airdrop", "airdrop"}, {"medical", "medical"}},
	Command: mdprcCommand,
})

type mspldOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mspldReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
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

type mspldResult struct {
	clikit.Result
	mspldReport
}

func mspldDefaultOptions() mspldOptions {
	return mspldOptions{
		Style:    mspldDefaultStyle,
		Material: mspldDefaultMaterial,
		Width:    0,
		Depth:    0,
		Height:   0,
		Open:     mspldDefaultOpen,
		Lit:      mspldDefaultLit,
		Seed:     mspldDefaultSeed,
	}
}

func mspldDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mspldDefaultOptions()
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		open     float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "supply drop `style`: military, carepackage, or orbital")
	fs.StringVar(&material, "material", defaults.Material, "material `preset`: default, olive, desert, arctic, crimson, cobalt, or titanium")
	fs.Float64Var(&width, "width", defaults.Width, "target overall `width` in meters (0 uses style default; 0.6..4.0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "target overall `depth` in meters (0 uses style default; 0.6..4.0)")
	fs.Float64Var(&height, "height", defaults.Height, "target overall `height` in meters (0 uses style default; 0.6..4.5)")
	fs.Float64Var(&open, "open", defaults.Open, "hinged access doors/petals opening `fraction` (0.0=closed .. 1.0=open)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "enable glowing locator beacon and smoke flare canister emissive lights")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for loot and smoke variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh supplydrop takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh supplydrop needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "military", "carepackage", "orbital":
		default:
			return clikit.Usagef("-style must be military, carepackage, or orbital, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "default", "olive", "desert", "arctic", "crimson", "cobalt", "titanium":
		default:
			return clikit.Usagef("-material must be default, olive, desert, arctic, crimson, cobalt, or titanium, got %q", material)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mspldMinWidth || width > mspldMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mspldMinWidth, mspldMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < mspldMinDepth || depth > mspldMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mspldMinDepth, mspldMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mspldMinHeight || height > mspldMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mspldMinHeight, mspldMaxHeight, height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be in [0.0, 1.0], got %v", open)
		}

		opts := mspldOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     open,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mspldWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mspldResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsupplydrop"},
			mspldReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mspldRNG struct {
	state uint64
}

func mspldNewRNG(seed int64) *mspldRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mspldRNG{state: s}
}

func (r *mspldRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mspldRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mspldRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// --- Vector & Mesh Helpers ---

type mspldVec3 struct {
	x, y, z float64
}

func mspldAdd3(a, b mspldVec3) mspldVec3 {
	return mspldVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mspldSub3(a, b mspldVec3) mspldVec3 {
	return mspldVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mspldScale3(a mspldVec3, s float64) mspldVec3 {
	return mspldVec3{a.x * s, a.y * s, a.z * s}
}

func mspldCross3(a, b mspldVec3) mspldVec3 {
	return mspldVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mspldNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mspldTriNormal(a, b, c mspldVec3) (float64, float64, float64) {
	u := mspldSub3(b, a)
	v := mspldSub3(c, a)
	n := mspldCross3(u, v)
	return mspldNormalize3(n.x, n.y, n.z)
}

func mspldRotateXYZ(v mspldVec3, rx, ry, rz float64) mspldVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v.y, v.z = v.y*c-v.z*s, v.y*s+v.z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v.x, v.z = v.x*c+v.z*s, -v.x*s+v.z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v.x, v.y = v.x*c-v.y*s, v.x*s+v.y*c
	}
	return v
}

func mspldRotateAroundAxis(v, pivot, axis mspldVec3, angle float64) mspldVec3 {
	if math.Abs(angle) < 1e-9 {
		return v
	}
	ax, ay, az := mspldNormalize3(axis.x, axis.y, axis.z)
	p := mspldSub3(v, pivot)
	c, s := math.Cos(angle), math.Sin(angle)
	dot := p.x*ax + p.y*ay + p.z*az
	cx := ay*p.z - az*p.y
	cy := az*p.x - ax*p.z
	cz := ax*p.y - ay*p.x
	rx := p.x*c + cx*s + ax*dot*(1-c)
	ry := p.y*c + cy*s + ay*dot*(1-c)
	rz := p.z*c + cz*s + az*dot*(1-c)
	return mspldVec3{pivot.x + rx, pivot.y + ry, pivot.z + rz}
}

func mspldCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return out
}

func mspldClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// mspldSubmesh accumulates indexed triangles with unit normals and UVs.
type mspldSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mspldSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mspldNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mspldSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mspldSubmesh) addQuad(a, b, c, d mspldVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mspldTriNormal(a, b, c)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mspldSubmesh) appendSubmesh(other *mspldSubmesh) {
	if len(other.positions) == 0 {
		return
	}
	base := uint32(len(m.positions))
	m.positions = append(m.positions, other.positions...)
	m.normals = append(m.normals, other.normals...)
	m.uvs = append(m.uvs, other.uvs...)
	for _, idx := range other.indices {
		m.indices = append(m.indices, base+idx)
	}
}

func (m *mspldSubmesh) rotateAroundAxis(pivot, axis mspldVec3, angle float64) {
	if math.Abs(angle) < 1e-9 || len(m.positions) == 0 {
		return
	}
	zero := mspldVec3{}
	for i := range m.positions {
		p := mspldVec3{float64(m.positions[i].X), float64(m.positions[i].Y), float64(m.positions[i].Z)}
		pr := mspldRotateAroundAxis(p, pivot, axis, angle)
		m.positions[i] = math3d.Vec3{X: float32(pr.x), Y: float32(pr.y), Z: float32(pr.z)}

		n := mspldVec3{float64(m.normals[i].X), float64(m.normals[i].Y), float64(m.normals[i].Z)}
		nr := mspldRotateAroundAxis(n, zero, axis, angle)
		nx, ny, nz := mspldNormalize3(nr.x, nr.y, nr.z)
		m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

func (m *mspldSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mspldSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]mspldVec3{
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
		r := mspldRotateXYZ(corners[i], rx, ry, rz)
		corners[i] = mspldVec3{cx + r.x, cy + r.y, cz + r.z}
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
		m.addQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

// addFrustum appends a vertical frustum/cylinder along Y from y0 to y1.
func (m *mspldSubmesh) addFrustum(cx, cz, y0, y1, r0, r1 float64, segs int, phase float64) {
	if segs < 3 || y1 <= y0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	ring0 := make([]mspldVec3, segs)
	ring1 := make([]mspldVec3, segs)
	for i := 0; i < segs; i++ {
		ang := phase + 2*math.Pi*float64(i)/float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = mspldVec3{cx + r0*ca, y0, cz + r0*sa}
		ring1[i] = mspldVec3{cx + r1*ca, y1, cz + r1*sa}
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		if r0 > 1e-6 && r1 > 1e-6 {
			m.addQuad(ring0[j], ring0[i], ring1[i], ring1[j], u0, 0, u1, 1)
		} else if r0 > 1e-6 {
			apex := mspldVec3{cx, y1, cz}
			nx, ny, nz := mspldTriNormal(ring0[j], ring0[i], apex)
			ia := m.addVertex(ring0[j].x, ring0[j].y, ring0[j].z, nx, ny, nz, u0, 0)
			ib := m.addVertex(ring0[i].x, ring0[i].y, ring0[i].z, nx, ny, nz, u1, 0)
			ic := m.addVertex(apex.x, apex.y, apex.z, nx, ny, nz, (u0+u1)*0.5, 1)
			m.addTri(ia, ib, ic)
		} else if r1 > 1e-6 {
			apex := mspldVec3{cx, y0, cz}
			nx, ny, nz := mspldTriNormal(apex, ring1[i], ring1[j])
			ia := m.addVertex(apex.x, apex.y, apex.z, nx, ny, nz, (u0+u1)*0.5, 0)
			ib := m.addVertex(ring1[i].x, ring1[i].y, ring1[i].z, nx, ny, nz, u0, 1)
			ic := m.addVertex(ring1[j].x, ring1[j].y, ring1[j].z, nx, ny, nz, u1, 1)
			m.addTri(ia, ib, ic)
		}
	}
	// Bottom cap (-Y)
	if r0 > 1e-6 {
		cIdx := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := phase + 2*math.Pi*float64(i)/float64(segs)
			capRing[i] = m.addVertex(ring0[i].x, y0, ring0[i].z, 0, -1, 0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[j])
		}
	}
	// Top cap (+Y)
	if r1 > 1e-6 {
		cIdx := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := phase + 2*math.Pi*float64(i)/float64(segs)
			capRing[i] = m.addVertex(ring1[i].x, y1, ring1[i].z, 0, 1, 0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[j], capRing[i])
		}
	}
}

// addBeamBetween appends a rectangular strut or cylindrical tube connecting p0 to p1.
func (m *mspldSubmesh) addBeamBetween(p0, p1 mspldVec3, radius float64, segs int) {
	diff := mspldSub3(p1, p0)
	length := math.Sqrt(diff.x*diff.x + diff.y*diff.y + diff.z*diff.z)
	if length < 1e-6 || radius <= 0 || segs < 3 {
		return
	}
	ax, ay, az := diff.x/length, diff.y/length, diff.z/length
	axis := mspldVec3{ax, ay, az}
	ref := mspldVec3{0, 1, 0}
	if math.Abs(ay) > 0.92 {
		ref = mspldVec3{1, 0, 0}
	}
	u := mspldCross3(axis, ref)
	ux, uy, uz := mspldNormalize3(u.x, u.y, u.z)
	u = mspldVec3{ux, uy, uz}
	v := mspldCross3(axis, u)

	ring0 := make([]mspldVec3, segs)
	ring1 := make([]mspldVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang)*radius, math.Sin(ang)*radius
		off := mspldAdd3(mspldScale3(u, ca), mspldScale3(v, sa))
		ring0[i] = mspldAdd3(p0, off)
		ring1[i] = mspldAdd3(p1, off)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[i], ring0[j], ring1[j], ring1[i], u0, 0, u1, 1)
	}
	// End caps
	c0 := m.addVertex(p0.x, p0.y, p0.z, -ax, -ay, -az, 0.5, 0.5)
	c1 := m.addVertex(p1.x, p1.y, p1.z, ax, ay, az, 0.5, 0.5)
	cap0 := make([]uint32, segs)
	cap1 := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		cap0[i] = m.addVertex(ring0[i].x, ring0[i].y, ring0[i].z, -ax, -ay, -az, 0.5, 0.5)
		cap1[i] = m.addVertex(ring1[i].x, ring1[i].y, ring1[i].z, ax, ay, az, 0.5, 0.5)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		m.addTri(c0, cap0[j], cap0[i])
		m.addTri(c1, cap1[i], cap1[j])
	}
}

// addTorus appends a torus centered at (cx, cy, cz) with its hole along the Y axis (or rotated via rx, ry, rz).
func (m *mspldSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	pts := make([][]mspldVec3, majorSegs)
	for i := 0; i < majorSegs; i++ {
		phi := 2 * math.Pi * float64(i) / float64(majorSegs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		pts[i] = make([]mspldVec3, minorSegs)
		for j := 0; j < minorSegs; j++ {
			theta := 2 * math.Pi * float64(j) / float64(minorSegs)
			ct, st := math.Cos(theta), math.Sin(theta)
			r := majorR + minorR*ct
			local := mspldVec3{r * cp, minorR * st, r * sp}
			rot := mspldRotateXYZ(local, rx, ry, rz)
			pts[i][j] = mspldVec3{cx + rot.x, cy + rot.y, cz + rot.z}
		}
	}
	for i := 0; i < majorSegs; i++ {
		ni := (i + 1) % majorSegs
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			nj := (j + 1) % minorSegs
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			m.addQuad(pts[ni][j], pts[i][j], pts[i][nj], pts[ni][nj], u0, v0, u1, v1)
		}
	}
}

// addEllipsoid appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mspldSubmesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || rings < 3 || segs < 4 {
		return
	}
	grid := make([][]mspldVec3, rings+1)
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]mspldVec3, segs)
		for s := 0; s < segs; s++ {
			th := 2 * math.Pi * float64(s) / float64(segs)
			grid[r][s] = mspldVec3{
				cx + rx*sp*math.Cos(th),
				cy + ry*cp,
				cz + rz*sp*math.Sin(th),
			}
		}
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			if r == 0 {
				a, b, c := grid[0][0], grid[1][ns], grid[1][s]
				nx, ny, nz := mspldTriNormal(a, b, c)
				ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, (u0+u1)*0.5, v0)
				ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v1)
				ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, u0, v1)
				m.addTri(ia, ib, ic)
			} else if r == rings-1 {
				a, b, c := grid[r][s], grid[r][ns], grid[rings][0]
				nx, ny, nz := mspldTriNormal(a, b, c)
				ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
				ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
				ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, (u0+u1)*0.5, v1)
				m.addTri(ia, ib, ic)
			} else {
				m.addQuad(grid[r][s], grid[r][ns], grid[r+1][ns], grid[r+1][s], u0, v0, u1, v1)
			}
		}
	}
}

// --- Material Buckets & Palettes ---

type mspldMaterials struct {
	hull     *mspldSubmesh
	frame    *mspldSubmesh
	accent   *mspldSubmesh
	skid     *mspldSubmesh
	canopy   *mspldSubmesh
	loot     *mspldSubmesh
	hardware *mspldSubmesh
	beacon   *mspldSubmesh
	flare    *mspldSubmesh
}

func mspldNewMaterials() *mspldMaterials {
	return &mspldMaterials{
		hull:     &mspldSubmesh{},
		frame:    &mspldSubmesh{},
		accent:   &mspldSubmesh{},
		skid:     &mspldSubmesh{},
		canopy:   &mspldSubmesh{},
		loot:     &mspldSubmesh{},
		hardware: &mspldSubmesh{},
		beacon:   &mspldSubmesh{},
		flare:    &mspldSubmesh{},
	}
}

func (m *mspldMaterials) allSubmeshes() []*mspldSubmesh {
	return []*mspldSubmesh{
		m.hull,
		m.frame,
		m.accent,
		m.skid,
		m.canopy,
		m.loot,
		m.hardware,
		m.beacon,
		m.flare,
	}
}

func (m *mspldMaterials) appendRotated(other *mspldMaterials, pivot, axis mspldVec3, angle float64) {
	dst := m.allSubmeshes()
	src := other.allSubmeshes()
	for i := range dst {
		if len(src[i].positions) == 0 {
			continue
		}
		src[i].rotateAroundAxis(pivot, axis, angle)
		dst[i].appendSubmesh(src[i])
	}
}

type mspldPalette struct {
	hullColor     math3d.Vec4
	hullRough     float32
	hullMetal     float32
	frameColor    math3d.Vec4
	accentColor   math3d.Vec4
	skidColor     math3d.Vec4
	canopyColor   math3d.Vec4
	lootColor     math3d.Vec4
	hardwareColor math3d.Vec4
	beaconColor   math3d.Vec4
	beaconEmit    math3d.Vec3
	flareColor    math3d.Vec4
	flareEmit     math3d.Vec3
}

func mspldResolvePalette(style, material string, lit bool, rng *mspldRNG) mspldPalette {
	eff := material
	if eff == "default" {
		switch style {
		case "carepackage":
			eff = "crimson"
		case "orbital":
			eff = "titanium"
		default:
			eff = "olive"
		}
	}

	jit := func(v float32, amp float64) float32 {
		return float32(mspldClamp01(float64(v) + rng.rangeF(-amp, amp)))
	}

	p := mspldPalette{
		hullColor:     math3d.Vec4{X: jit(0.24, 0.02), Y: jit(0.30, 0.02), Z: jit(0.18, 0.02), W: 1},
		hullRough:     0.54,
		hullMetal:     0.28,
		frameColor:    math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.18, W: 1},
		accentColor:   math3d.Vec4{X: 0.84, Y: 0.68, Z: 0.14, W: 1},
		skidColor:     math3d.Vec4{X: 0.22, Y: 0.19, Z: 0.15, W: 1},
		canopyColor:   math3d.Vec4{X: 0.44, Y: 0.42, Z: 0.34, W: 1},
		lootColor:     math3d.Vec4{X: 0.28, Y: 0.34, Z: 0.26, W: 1},
		hardwareColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.77, W: 1},
		beaconColor:   math3d.Vec4{X: 0.95, Y: 0.62, Z: 0.12, W: 1},
		beaconEmit:    math3d.Vec3{X: 2.2, Y: 1.25, Z: 0.18},
		flareColor:    math3d.Vec4{X: 0.90, Y: 0.24, Z: 0.14, W: 1},
		flareEmit:     math3d.Vec3{X: 2.4, Y: 0.45, Z: 0.20},
	}

	switch eff {
	case "olive":
		// Military OD green + hazard amber
		p.hullColor = math3d.Vec4{X: jit(0.23, 0.02), Y: jit(0.29, 0.02), Z: jit(0.17, 0.02), W: 1}
		p.accentColor = math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.14, W: 1}
		p.skidColor = math3d.Vec4{X: 0.36, Y: 0.27, Z: 0.18, W: 1}
		p.canopyColor = math3d.Vec4{X: 0.42, Y: 0.44, Z: 0.32, W: 1}
		p.beaconColor = math3d.Vec4{X: 0.25, Y: 0.92, Z: 0.38, W: 1}
		p.beaconEmit = math3d.Vec3{X: 0.45, Y: 2.3, Z: 0.70}
		p.flareColor = math3d.Vec4{X: 0.92, Y: 0.48, Z: 0.12, W: 1}
		p.flareEmit = math3d.Vec3{X: 2.4, Y: 1.05, Z: 0.20}
	case "desert":
		p.hullColor = math3d.Vec4{X: jit(0.64, 0.02), Y: jit(0.54, 0.02), Z: jit(0.37, 0.02), W: 1}
		p.accentColor = math3d.Vec4{X: 0.78, Y: 0.32, Z: 0.12, W: 1}
		p.skidColor = math3d.Vec4{X: 0.32, Y: 0.25, Z: 0.18, W: 1}
		p.canopyColor = math3d.Vec4{X: 0.76, Y: 0.68, Z: 0.52, W: 1}
		p.lootColor = math3d.Vec4{X: 0.42, Y: 0.36, Z: 0.25, W: 1}
		p.beaconColor = math3d.Vec4{X: 0.98, Y: 0.65, Z: 0.14, W: 1}
		p.beaconEmit = math3d.Vec3{X: 2.5, Y: 1.4, Z: 0.20}
		p.flareColor = math3d.Vec4{X: 0.92, Y: 0.22, Z: 0.16, W: 1}
		p.flareEmit = math3d.Vec3{X: 2.6, Y: 0.35, Z: 0.22}
	case "arctic":
		p.hullColor = math3d.Vec4{X: jit(0.84, 0.02), Y: jit(0.87, 0.02), Z: jit(0.90, 0.02), W: 1}
		p.hullRough = 0.44
		p.frameColor = math3d.Vec4{X: 0.26, Y: 0.30, Z: 0.35, W: 1}
		p.accentColor = math3d.Vec4{X: 0.92, Y: 0.36, Z: 0.10, W: 1}
		p.skidColor = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1}
		p.canopyColor = math3d.Vec4{X: 0.92, Y: 0.44, Z: 0.12, W: 1}
		p.lootColor = math3d.Vec4{X: 0.32, Y: 0.40, Z: 0.48, W: 1}
		p.beaconColor = math3d.Vec4{X: 0.22, Y: 0.84, Z: 0.98, W: 1}
		p.beaconEmit = math3d.Vec3{X: 0.35, Y: 2.0, Z: 2.6}
		p.flareColor = math3d.Vec4{X: 0.96, Y: 0.24, Z: 0.14, W: 1}
		p.flareEmit = math3d.Vec3{X: 2.7, Y: 0.42, Z: 0.18}
	case "crimson":
		// Battle-royale iconic red & tactical blue care package
		p.hullColor = math3d.Vec4{X: jit(0.76, 0.02), Y: jit(0.14, 0.015), Z: jit(0.14, 0.015), W: 1}
		p.hullRough = 0.42
		p.hullMetal = 0.22
		p.frameColor = math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.20, W: 1}
		p.accentColor = math3d.Vec4{X: 0.14, Y: 0.36, Z: 0.78, W: 1}
		p.skidColor = math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.18, W: 1}
		p.canopyColor = math3d.Vec4{X: 0.90, Y: 0.88, Z: 0.84, W: 1}
		p.lootColor = math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.32, W: 1}
		p.beaconColor = math3d.Vec4{X: 0.20, Y: 0.65, Z: 1.0, W: 1}
		p.beaconEmit = math3d.Vec3{X: 0.30, Y: 1.5, Z: 2.8}
		p.flareColor = math3d.Vec4{X: 0.96, Y: 0.16, Z: 0.18, W: 1}
		p.flareEmit = math3d.Vec3{X: 2.8, Y: 0.28, Z: 0.24}
	case "cobalt":
		// Battle-royale blue/cyan flare variant
		p.hullColor = math3d.Vec4{X: jit(0.14, 0.015), Y: jit(0.32, 0.02), Z: jit(0.68, 0.02), W: 1}
		p.hullRough = 0.40
		p.hullMetal = 0.30
		p.frameColor = math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.22, W: 1}
		p.accentColor = math3d.Vec4{X: 0.94, Y: 0.72, Z: 0.14, W: 1}
		p.skidColor = math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.19, W: 1}
		p.canopyColor = math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.92, W: 1}
		p.lootColor = math3d.Vec4{X: 0.28, Y: 0.32, Z: 0.36, W: 1}
		p.beaconColor = math3d.Vec4{X: 0.98, Y: 0.76, Z: 0.18, W: 1}
		p.beaconEmit = math3d.Vec3{X: 2.5, Y: 1.7, Z: 0.25}
		p.flareColor = math3d.Vec4{X: 0.16, Y: 0.56, Z: 0.98, W: 1}
		p.flareEmit = math3d.Vec3{X: 0.25, Y: 1.35, Z: 2.8}
	case "titanium":
		// Sci-fi orbital drop pod titanium ceramic + cyan plasma beacon
		p.hullColor = math3d.Vec4{X: jit(0.72, 0.02), Y: jit(0.75, 0.02), Z: jit(0.79, 0.02), W: 1}
		p.hullRough = 0.34
		p.hullMetal = 0.62
		p.frameColor = math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.20, W: 1}
		p.accentColor = math3d.Vec4{X: 0.92, Y: 0.44, Z: 0.10, W: 1}
		p.skidColor = math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.24, W: 1}
		p.canopyColor = math3d.Vec4{X: 0.86, Y: 0.52, Z: 0.18, W: 1}
		p.lootColor = math3d.Vec4{X: 0.22, Y: 0.28, Z: 0.34, W: 1}
		p.beaconColor = math3d.Vec4{X: 0.18, Y: 0.88, Z: 0.98, W: 1}
		p.beaconEmit = math3d.Vec3{X: 0.35, Y: 2.2, Z: 2.8}
		p.flareColor = math3d.Vec4{X: 0.24, Y: 0.86, Z: 0.98, W: 1}
		p.flareEmit = math3d.Vec3{X: 0.40, Y: 2.1, Z: 2.6}
	}

	if !lit {
		p.beaconColor = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1}
		p.beaconEmit = math3d.Vec3{}
		p.flareColor = math3d.Vec4{X: 0.28, Y: 0.22, Z: 0.22, W: 1}
		p.flareEmit = math3d.Vec3{}
	}

	return p
}

// --- Shared Tactical Detail Builders ---

// mspldAddLootBay populates interior supply crates, ammo boxes, med-pack, and canisters.
func mspldAddLootBay(m *mspldMaterials, floorY, bayW, bayD, bayH float64, rng *mspldRNG) {
	// Left stack: 2 military ammo boxes
	ammoW := bayW * 0.36
	ammoD := bayD * 0.42
	ammoH := bayH * 0.26
	for layer := 0; layer < 2; layer++ {
		jy := floorY + ammoH*0.5 + float64(layer)*(ammoH+0.012)
		jx := -bayW*0.24 + rng.rangeF(-0.012, 0.012)
		jz := bayD*0.14 + rng.rangeF(-0.012, 0.012)
		yaw := rng.rangeF(-0.06, 0.06)
		m.loot.addRotatedBox(jx, jy, jz, ammoW, ammoH, ammoD, 0, yaw, 0)
		// Lid lip & clasps
		m.frame.addRotatedBox(jx, jy+ammoH*0.44, jz, ammoW*1.04, ammoH*0.16, ammoD*1.04, 0, yaw, 0)
		m.hardware.addRotatedBox(jx, jy+ammoH*0.30, jz+ammoD*0.52, ammoW*0.22, ammoH*0.24, 0.025, 0, yaw, 0)
	}

	// Right front: tactical medkit / medical pack with cross emblem
	medW := bayW * 0.32
	medD := bayD * 0.34
	medH := bayH * 0.28
	mx := bayW*0.24 + rng.rangeF(-0.01, 0.01)
	mz := bayD*0.16 + rng.rangeF(-0.01, 0.01)
	my := floorY + medH*0.5
	m.accent.addBox(mx, my, mz, medW, medH, medD)
	// Cross emblem on top & front
	m.canopy.addBox(mx, floorY+medH+0.008, mz, medW*0.42, 0.014, medD*0.12)
	m.canopy.addBox(mx, floorY+medH+0.008, mz, medW*0.12, 0.014, medD*0.42)
	m.hardware.addBox(mx, my, mz+medD*0.51, medW*0.30, 0.022, 0.020)

	// Rear bay: cylindrical ordnance / energy supply tubes
	tubeR := math.Min(bayW, bayD) * 0.095
	tubeH := bayH * 0.54
	for i := -1; i <= 1; i++ {
		tx := float64(i) * (tubeR * 2.35)
		tz := -bayD * 0.22
		m.loot.addFrustum(tx, tz, floorY, floorY+tubeH, tubeR, tubeR, 10, 0)
		m.hardware.addFrustum(tx, tz, floorY+tubeH-0.025, floorY+tubeH+0.018, tubeR*1.08, tubeR*0.92, 10, 0)
		m.accent.addFrustum(tx, tz, floorY+tubeH*0.55, floorY+tubeH*0.72, tubeR*1.04, tubeR*1.04, 10, 0)
	}

	// Top strapped rifle/gear case resting across rear-left
	caseW := bayW * 0.62
	caseD := bayD * 0.24
	caseH := bayH * 0.16
	m.frame.addBox(0, floorY+tubeH+caseH*0.5+0.01, -bayD*0.22, caseW, caseH, caseD)
	m.hardware.addBox(-caseW*0.32, floorY+tubeH+caseH*0.5+0.01, -bayD*0.22+caseD*0.52, 0.04, caseH*0.45, 0.02)
	m.hardware.addBox(caseW*0.32, floorY+tubeH+caseH*0.5+0.01, -bayD*0.22+caseD*0.52, 0.04, caseH*0.45, 0.02)
}

// mspldAddParachutePack builds a folded parachute canopy pack, 4 rigging straps, and a heavy central rigging ring.
func mspldAddParachutePack(m *mspldMaterials, topY, packW, packD, packH, spanX, spanZ float64) {
	// Folded canopy cushion pack (rounded loaf + compression bands)
	m.canopy.addBox(0, topY+packH*0.46, 0, packW, packH*0.82, packD)
	m.canopy.addEllipsoid(0, topY+packH*0.78, 0, packW*0.50, packH*0.28, packD*0.50, 6, 12)
	// Compression straps across the folded pack
	for _, sx := range []float64{-packW * 0.28, packW * 0.28} {
		m.frame.addBox(sx, topY+packH*0.50, 0, 0.032, packH*0.92, packD*1.04)
	}
	for _, sz := range []float64{-packD * 0.26, packD * 0.26} {
		m.frame.addBox(0, topY+packH*0.50, sz, packW*1.04, packH*0.92, 0.032)
	}

	// Central rigging collar & heavy parachute steel D-ring above pack
	ringY := topY + packH + 0.16
	m.hardware.addFrustum(0, 0, topY+packH*0.86, ringY-0.05, 0.055, 0.042, 10, 0)
	m.hardware.addTorus(0, ringY+0.03, 0, 0.075, 0.018, 16, 8, math.Pi*0.5, 0, 0)

	// 4 corner tie-down shackles & diagonal riser straps to rigging ring
	corners := [4][2]float64{
		{-spanX, -spanZ},
		{+spanX, -spanZ},
		{+spanX, +spanZ},
		{-spanX, +spanZ},
	}
	apex := mspldVec3{0, ringY - 0.03, 0}
	for _, c := range corners {
		anchor := mspldVec3{c[0], topY + 0.02, c[1]}
		m.hardware.addTorus(anchor.x, anchor.y, anchor.z, 0.032, 0.009, 10, 6, math.Pi*0.5, 0, 0)
		m.canopy.addBeamBetween(anchor, apex, 0.016, 6)
	}
}

// mspldAddSmokeFlareCanister builds a smoke flare canister and, when lit, a stylized glowing flare plume.
func mspldAddSmokeFlareCanister(m *mspldMaterials, cx, baseY, cz, scale float64, lit bool, rng *mspldRNG) {
	canR := 0.045 * scale
	canH := 0.19 * scale
	// Canister body & mounting clamp
	m.hardware.addFrustum(cx, cz, baseY, baseY+canH*0.76, canR, canR, 12, 0)
	m.frame.addFrustum(cx, cz, baseY+canH*0.22, baseY+canH*0.36, canR*1.16, canR*1.16, 12, 0)
	m.accent.addFrustum(cx, cz, baseY+canH*0.44, baseY+canH*0.62, canR*1.04, canR*1.04, 12, 0)
	// Flare nozzle cap
	m.flare.addFrustum(cx, cz, baseY+canH*0.76, baseY+canH, canR*0.92, canR*0.68, 12, 0)

	if lit {
		// Glowing flare vent core + rising stylized smoke plume puffs
		y := baseY + canH + 0.02*scale
		driftX := rng.rangeF(-0.04, 0.04) * scale
		driftZ := rng.rangeF(-0.04, 0.04) * scale
		for i := 0; i < 4; i++ {
			t := float64(i)
			puffR := (0.042 + t*0.026) * scale
			px := cx + driftX*(t+0.5)
			pz := cz + driftZ*(t+0.5)
			py := y + t*0.085*scale
			m.flare.addEllipsoid(px, py, pz, puffR, puffR*1.15, puffR, 5, 10)
		}
	}
}

// mspldAddLocatorBeacon builds a protective strobe cage and glowing locator dome.
func mspldAddLocatorBeacon(m *mspldMaterials, cx, baseY, cz, scale float64) {
	r := 0.055 * scale
	h := 0.11 * scale
	m.frame.addFrustum(cx, cz, baseY, baseY+h*0.32, r*1.18, r*1.08, 12, 0)
	m.beacon.addFrustum(cx, cz, baseY+h*0.32, baseY+h*0.86, r*0.88, r*0.82, 12, 0)
	m.beacon.addEllipsoid(cx, baseY+h*0.86, cz, r*0.82, r*0.45, r*0.82, 5, 12)
	// Protective wire-cage bars
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		bx := cx + math.Cos(ang)*r*1.06
		bz := cz + math.Sin(ang)*r*1.06
		m.hardware.addBeamBetween(
			mspldVec3{bx, baseY + h*0.28, bz},
			mspldVec3{bx, baseY + h*1.04, bz},
			0.007*scale, 6,
		)
	}
	m.frame.addTorus(cx, baseY+h*1.04, cz, r*1.06, 0.008*scale, 12, 6, 0, 0, 0)
}

// --- Style 1: Military Parachute Pallet Supply Drop ---

func mspldBuildMilitary(m *mspldMaterials, opts mspldOptions, rng *mspldRNG) {
	const (
		baseW = 1.50
		baseD = 1.30
		bodyH = 0.88
	)

	// 1. Shock-absorbing airdrop pallet & runner skids (Y: 0.00 .. 0.16)
	skidH := 0.09
	deckH := 0.07
	deckY := skidH + deckH*0.5
	// 3 longitudinal shock-absorbing skids with honeycomb impact pads
	for _, sx := range []float64{-baseW * 0.40, 0, baseW * 0.40} {
		m.skid.addBox(sx, skidH*0.5, 0, 0.14, skidH, baseD*0.96)
		// Rubberized corner crush pads under skids
		for _, sz := range []float64{-baseD * 0.40, baseD * 0.40} {
			m.frame.addBox(sx, 0.025, sz, 0.16, 0.05, 0.16)
		}
	}
	// Pallet deck platform + perimeter steel tie-down rail
	m.skid.addBox(0, deckY, 0, baseW-0.01, deckH, baseD-0.01)
	m.frame.addBox(0, deckY, baseD*0.5-0.025, baseW+0.02, deckH*1.12, 0.05)
	m.frame.addBox(0, deckY, -baseD*0.5+0.025, baseW+0.02, deckH*1.12, 0.05)
	m.frame.addBox(baseW*0.5-0.025, deckY, 0, 0.05, deckH*1.12, baseD+0.02)
	m.frame.addBox(-baseW*0.5+0.025, deckY, 0, 0.05, deckH*1.12, baseD+0.02)
	// Side tie-down D-rings along pallet edge
	for _, sx := range []float64{-baseW * 0.34, 0, baseW * 0.34} {
		for _, sz := range []float64{-baseD * 0.51, baseD * 0.51} {
			m.hardware.addTorus(sx, deckY, sz, 0.028, 0.008, 10, 6, 0, 0, 0)
		}
	}

	// 2. Main armored military cargo crate (hollow bay so interior loot is visible when open)
	crateFloorY := skidH + deckH
	crateW := baseW * 0.86
	crateD := baseD * 0.84
	wallT := 0.055
	crateTopY := crateFloorY + bodyH

	// Floor plate, roof plate, left and right armored walls
	m.hull.addBox(0, crateFloorY+wallT*0.5, 0, crateW, wallT, crateD)
	m.hull.addBox(0, crateTopY-wallT*0.5, 0, crateW, wallT, crateD)
	m.hull.addBox(-crateW*0.5+wallT*0.5, crateFloorY+bodyH*0.5, 0, wallT, bodyH, crateD)
	m.hull.addBox(crateW*0.5-wallT*0.5, crateFloorY+bodyH*0.5, 0, wallT, bodyH, crateD)

	// External horizontal corrugation ribs & tactical hazard stripes on side walls
	for _, ry := range []float64{0.24, 0.50, 0.76} {
		y := crateFloorY + bodyH*ry
		m.frame.addBox(-crateW*0.5-0.016, y, 0, 0.032, 0.045, crateD*0.92)
		m.frame.addBox(crateW*0.5+0.016, y, 0, 0.032, 0.045, crateD*0.92)
	}
	m.accent.addBox(-crateW*0.5-0.008, crateFloorY+bodyH*0.64, 0, 0.016, 0.09, crateD*0.72)
	m.accent.addBox(crateW*0.5+0.008, crateFloorY+bodyH*0.64, 0, 0.016, 0.09, crateD*0.72)

	// Corner steel exo-frame posts & top perimeter frame
	postW := 0.08
	for _, sx := range []float64{-crateW * 0.5, crateW * 0.5} {
		for _, sz := range []float64{-crateD * 0.5, crateD * 0.5} {
			m.frame.addBox(sx, crateFloorY+bodyH*0.5, sz, postW, bodyH+0.02, postW)
		}
	}
	m.frame.addBox(0, crateTopY+0.015, crateD*0.5, crateW+postW, 0.06, 0.07)
	m.frame.addBox(0, crateTopY+0.015, -crateD*0.5, crateW+postW, 0.06, 0.07)
	m.frame.addBox(-crateW*0.5, crateTopY+0.015, 0, 0.07, 0.06, crateD+postW)
	m.frame.addBox(crateW*0.5, crateTopY+0.015, 0, 0.07, 0.06, crateD+postW)

	// Side recessed carry handles
	for _, side := range []float64{-1, 1} {
		hx := side * (crateW*0.5 + 0.035)
		hy := crateFloorY + bodyH*0.36
		m.hardware.addBeamBetween(mspldVec3{hx, hy, -0.14}, mspldVec3{hx, hy, 0.14}, 0.014, 8)
		m.frame.addBox(side*(crateW*0.5+0.018), hy, -0.14, 0.036, 0.04, 0.03)
		m.frame.addBox(side*(crateW*0.5+0.018), hy, 0.14, 0.036, 0.04, 0.03)
	}

	// 3. Interior loot / ammo packs
	mspldAddLootBay(m, crateFloorY+wallT, crateW-wallT*2.4, crateD-wallT*2.4, bodyH-wallT*2.2, rng)

	// 4. Articulated bottom-hinged front & rear access doors (-open 0..1)
	doorAngle := opts.Open * (82.0 * math.Pi / 180.0)
	doorW := crateW - postW*1.15
	doorH := bodyH - 0.08
	doorT := 0.05
	for _, sign := range []float64{1, -1} {
		door := mspldNewMaterials()
		pivotZ := sign * (crateD * 0.5)
		pivotY := crateFloorY + 0.04
		// Door panel
		door.hull.addBox(0, pivotY+doorH*0.5, pivotZ, doorW, doorH, doorT)
		// Stiffener ribs & stencil accent bar
		door.frame.addBox(0, pivotY+doorH*0.5, pivotZ+sign*0.028, doorW*0.92, 0.045, 0.025)
		door.frame.addBox(0, pivotY+doorH*0.86, pivotZ+sign*0.028, doorW*0.92, 0.045, 0.025)
		door.accent.addBox(0, pivotY+doorH*0.68, pivotZ+sign*0.026, doorW*0.56, 0.085, 0.018)
		// Heavy top latch bar & handle
		door.hardware.addBox(-doorW*0.26, pivotY+doorH-0.06, pivotZ+sign*0.042, 0.05, 0.12, 0.03)
		door.hardware.addBox(doorW*0.26, pivotY+doorH-0.06, pivotZ+sign*0.042, 0.05, 0.12, 0.03)
		// Bottom hinge knuckles
		for _, hx := range []float64{-doorW * 0.34, 0, doorW * 0.34} {
			door.hardware.addBox(hx, pivotY, pivotZ+sign*0.022, 0.08, 0.045, 0.045)
		}
		// Rotate door outward around bottom horizontal hinge
		m.appendRotated(door, mspldVec3{0, pivotY, pivotZ}, mspldVec3{1, 0, 0}, sign*doorAngle)

		// Hydraulic stay piston visible when open
		if opts.Open > 0.04 {
			frameAnchor := mspldVec3{-doorW * 0.44, crateFloorY + bodyH*0.62, sign * (crateD*0.5 - 0.06)}
			doorAnchorLocal := mspldVec3{-doorW * 0.44, pivotY + doorH*0.55, pivotZ - sign*0.02}
			doorAnchor := mspldRotateAroundAxis(doorAnchorLocal, mspldVec3{0, pivotY, pivotZ}, mspldVec3{1, 0, 0}, sign*doorAngle)
			m.hardware.addBeamBetween(frameAnchor, doorAnchor, 0.014, 8)
		}
	}

	// 5. Top parachute rigging ring & folded canopy pack
	mspldAddParachutePack(m, crateTopY+0.03, crateW*0.56, crateD*0.54, 0.22, crateW*0.46, crateD*0.46)

	// 6. Roof locator beacon & smoke flare canister
	mspldAddLocatorBeacon(m, -crateW*0.36, crateTopY+0.02, crateD*0.34, 1.0)
	mspldAddSmokeFlareCanister(m, crateW*0.36, crateTopY+0.02, crateD*0.34, 1.0, opts.Lit, rng)
}

// --- Style 2: Battle-Royale Red/Blue Smoke Flare Care Package ---

func mspldBuildCarePackage(m *mspldMaterials, opts mspldOptions, rng *mspldRNG) {
	const (
		crateW = 1.24
		crateD = 1.24
		bodyH  = 0.86
	)

	// 1. Shock-absorbing landing airbags & cushioned steel skid base (Y: 0.00 .. 0.16)
	padY := 0.065
	// 4 inflatable corner landing airbag bolsters
	for _, sx := range []float64{-crateW * 0.40, crateW * 0.40} {
		for _, sz := range []float64{-crateD * 0.40, crateD * 0.40} {
			m.skid.addEllipsoid(sx, padY, sz, 0.21, 0.065, 0.21, 6, 12)
		}
	}
	// Reinforced steel base skid plate
	baseY := 0.12
	m.frame.addBox(0, baseY, 0, crateW*1.04, 0.07, crateD*1.04)
	m.accent.addBox(0, baseY, crateD*0.525, crateW*0.72, 0.04, 0.02)
	m.accent.addBox(0, baseY, -crateD*0.525, crateW*0.72, 0.04, 0.02)

	// 2. Chamfered Battle-Royale Care Package body (hollow interior for loot bay)
	floorY := baseY + 0.035
	topY := floorY + bodyH
	wallT := 0.055

	// Floor, left, right, back walls
	m.hull.addBox(0, floorY+wallT*0.5, 0, crateW, wallT, crateD)
	m.hull.addBox(-crateW*0.5+wallT*0.5, floorY+bodyH*0.5, 0, wallT, bodyH, crateD)
	m.hull.addBox(crateW*0.5-wallT*0.5, floorY+bodyH*0.5, 0, wallT, bodyH, crateD)
	m.hull.addBox(0, floorY+bodyH*0.5, -crateD*0.5+wallT*0.5, crateW, bodyH, wallT)

	// Iconic two-tone accent band around lower third (blue on red carepackage)
	bandH := bodyH * 0.30
	bandY := floorY + bandH*0.5 + 0.02
	m.accent.addBox(-crateW*0.5-0.008, bandY, 0, 0.018, bandH, crateD*0.92)
	m.accent.addBox(crateW*0.5+0.008, bandY, 0, 0.018, bandH, crateD*0.92)
	m.accent.addBox(0, bandY, -crateD*0.5-0.008, crateW*0.92, bandH, 0.018)

	// Heavy chamfered corner bumpers & diagonal X-straps on sides
	for _, sx := range []float64{-crateW * 0.5, crateW * 0.5} {
		for _, sz := range []float64{-crateD * 0.5, crateD * 0.5} {
			m.frame.addRotatedBox(sx, floorY+bodyH*0.5, sz, 0.095, bodyH+0.02, 0.095, 0, math.Pi*0.25, 0)
			// Glowing corner status LED strip
			m.beacon.addBox(sx*1.04, floorY+bodyH*0.80, sz*1.04, 0.026, 0.14, 0.026)
		}
	}
	// Side X-bracing straps
	for _, side := range []float64{-1, 1} {
		x := side * (crateW*0.5 + 0.016)
		m.frame.addBeamBetween(
			mspldVec3{x, floorY + 0.12, -crateD * 0.38},
			mspldVec3{x, topY - 0.12, crateD * 0.38},
			0.020, 6,
		)
		m.frame.addBeamBetween(
			mspldVec3{x, floorY + 0.12, crateD * 0.38},
			mspldVec3{x, topY - 0.12, -crateD * 0.38},
			0.020, 6,
		)
	}

	// 3. Interior high-tier loot tray & gear
	mspldAddLootBay(m, floorY+wallT, crateW-wallT*2.4, crateD-wallT*2.4, bodyH-wallT*2.0, rng)

	// 4. Articulated front double-doors (side-hinged) + top hinged lid (-open 0..1)
	doorAngle := opts.Open * (105.0 * math.Pi / 180.0)
	halfDoorW := (crateW - 0.12) * 0.5
	doorH := bodyH - 0.08
	frontZ := crateD * 0.5

	for _, side := range []float64{-1, 1} {
		door := mspldNewMaterials()
		pivotX := side * (crateW*0.5 - 0.05)
		centerX := pivotX - side*(halfDoorW*0.5)
		door.hull.addBox(centerX, floorY+bodyH*0.5, frontZ, halfDoorW-0.012, doorH, 0.048)
		door.accent.addBox(centerX, bandY, frontZ+0.025, halfDoorW*0.86, bandH, 0.016)
		// Chrome latch & handle near center seam
		door.hardware.addBox(pivotX-side*(halfDoorW-0.06), floorY+bodyH*0.56, frontZ+0.036, 0.04, 0.14, 0.028)
		// Hinge barrels
		for _, hy := range []float64{floorY + 0.18, topY - 0.18} {
			door.hardware.addFrustum(pivotX, frontZ+0.024, hy-0.035, hy+0.035, 0.018, 0.018, 8, 0)
		}
		m.appendRotated(door, mspldVec3{pivotX, floorY + bodyH*0.5, frontZ}, mspldVec3{0, 1, 0}, side*doorAngle)
	}

	// Top hinged clamshell lid (lifts upward around rear edge -Z)
	lidAngle := opts.Open * (62.0 * math.Pi / 180.0)
	lid := mspldNewMaterials()
	lidPivot := mspldVec3{0, topY, -crateD * 0.5}
	lid.hull.addBox(0, topY+0.035, 0, crateW*1.02, 0.07, crateD*1.02)
	lid.frame.addBox(0, topY+0.072, 0, crateW*0.88, 0.024, crateD*0.88)
	// Folded parachute pack & rigging ring mounted on top lid
	mspldAddParachutePack(lid, topY+0.08, crateW*0.52, crateD*0.50, 0.19, crateW*0.44, crateD*0.44)
	// Prominent red/blue smoke flare canister & strobe beacon on top lid corners
	mspldAddSmokeFlareCanister(lid, crateW*0.33, topY+0.075, crateD*0.33, 1.15, opts.Lit, rng)
	mspldAddLocatorBeacon(lid, -crateW*0.33, topY+0.075, crateD*0.33, 1.0)

	m.appendRotated(lid, lidPivot, mspldVec3{1, 0, 0}, -lidAngle)
}

// --- Style 3: Sci-Fi Orbital Drop Pod Supply Beacon ---

func mspldBuildOrbital(m *mspldMaterials, opts mspldOptions, rng *mspldRNG) {
	const (
		podR  = 0.56
		baseH = 0.24
		bayH  = 1.12
	)

	// 1. Ablative heat-shield base cone & 4 splayed shock-absorbing landing skids (Y: 0.00 .. 0.26)
	m.skid.addFrustum(0, 0, 0.06, baseH, podR*0.74, podR*1.06, 8, math.Pi/8)
	m.frame.addFrustum(0, 0, baseH, baseH+0.08, podR*1.08, podR*1.02, 8, math.Pi/8)

	// 4 radially splayed pneumatic landing skids/legs
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		footX, footZ := ca*0.66, sa*0.66
		// Foot skid pad resting on y=0
		m.skid.addRotatedBox(footX, 0.032, footZ, 0.22, 0.064, 0.15, 0, -ang, 0)
		// Main structural strut from foot to pod waist
		m.frame.addBeamBetween(
			mspldVec3{footX * 0.96, 0.055, footZ * 0.96},
			mspldVec3{ca * podR * 0.96, baseH + 0.10, sa * podR * 0.96},
			0.032, 8,
		)
		// Hydraulic shock piston cylinder
		m.hardware.addBeamBetween(
			mspldVec3{footX * 0.84, 0.06, footZ * 0.84},
			mspldVec3{ca * podR * 0.88, baseH + 0.30, sa * podR * 0.88},
			0.020, 8,
		)
	}

	// 2. Central armored spine core & interior tactical supply rack
	bayFloorY := baseH + 0.08
	bayTopY := bayFloorY + bayH
	// Core pillar & shelving decks
	m.frame.addFrustum(0, 0, bayFloorY, bayTopY, 0.14, 0.14, 8, 0)
	m.frame.addFrustum(0, 0, bayFloorY, bayFloorY+0.04, podR*0.78, podR*0.78, 8, math.Pi/8)
	m.frame.addFrustum(0, 0, bayFloorY+bayH*0.48, bayFloorY+bayH*0.52, podR*0.68, podR*0.68, 8, math.Pi/8)
	// Glowing vertical core status strips
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		m.beacon.addRotatedBox(math.Cos(ang)*0.15, bayFloorY+bayH*0.5, math.Sin(ang)*0.15, 0.022, bayH*0.82, 0.022, 0, -ang, 0)
	}

	// Interior orbital supply modules arranged radially on 2 tiers
	for tier := 0; tier < 2; tier++ {
		ty := bayFloorY + 0.04 + float64(tier)*(bayH*0.48)
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25 + rng.rangeF(-0.04, 0.04)
			dist := podR * 0.44
			lx, lz := math.Cos(ang)*dist, math.Sin(ang)*dist
			if (i+tier)%2 == 0 {
				// Tactical ammo / energy pack
				m.loot.addRotatedBox(lx, ty+0.16, lz, 0.20, 0.30, 0.16, 0, -ang, 0)
				m.accent.addRotatedBox(lx*1.08, ty+0.20, lz*1.08, 0.03, 0.18, 0.12, 0, -ang, 0)
			} else {
				// Pressurized med-gel / plasma cell cylinder
				m.hardware.addFrustum(lx, lz, ty, ty+0.34, 0.075, 0.075, 10, 0)
				m.beacon.addFrustum(lx, lz, ty+0.10, ty+0.24, 0.080, 0.080, 10, 0)
			}
		}
	}

	// 3. 4 articulated hinged armored drop-pod petals (-open 0..1)
	petalAngle := opts.Open * (76.0 * math.Pi / 180.0)
	petalH := bayH * 0.94
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Outward radial normal is (ca, 0, sa); hinge tangent axis is (-sa, 0, ca)
		pivot := mspldVec3{ca * podR * 0.94, bayFloorY + 0.02, sa * podR * 0.94}
		hingeAxis := mspldVec3{-sa, 0, ca}

		petal := mspldNewMaterials()
		// Build petal panel at angle `ang`
		midR := podR * 0.90
		// Outer armored hull shell (slightly tapered upward via 2 stacked segments)
		petal.hull.addRotatedBox(ca*midR, bayFloorY+petalH*0.28, sa*midR, 0.07, petalH*0.52, podR*1.08, 0, -ang, 0)
		petal.hull.addRotatedBox(ca*(midR*0.92), bayFloorY+petalH*0.76, sa*(midR*0.92), 0.065, petalH*0.46, podR*0.92, 0, -ang, 0)
		// Exterior heat-shield ribs & orange hazard stripe
		petal.frame.addRotatedBox(ca*(midR+0.036), bayFloorY+petalH*0.48, sa*(midR+0.036), 0.03, petalH*0.86, 0.09, 0, -ang, 0)
		petal.accent.addRotatedBox(ca*(midR+0.026), bayFloorY+petalH*0.64, sa*(midR+0.026), 0.022, 0.14, podR*0.72, 0, -ang, 0)
		// Interior hinge bracket
		petal.hardware.addRotatedBox(pivot.x, pivot.y, pivot.z, 0.08, 0.06, 0.18, 0, -ang, 0)

		m.appendRotated(petal, pivot, hingeAxis, -petalAngle)

		// Telescopic hydraulic actuator visible when petals open
		if opts.Open > 0.04 {
			innerPt := mspldVec3{ca * 0.18, bayFloorY + 0.14, sa * 0.18}
			outerLocal := mspldVec3{ca * (midR - 0.04), bayFloorY + petalH*0.36, sa * (midR - 0.04)}
			outerPt := mspldRotateAroundAxis(outerLocal, pivot, hingeAxis, -petalAngle)
			m.hardware.addBeamBetween(innerPt, outerPt, 0.015, 8)
		}
	}

	// 4. Upper conical retro-thruster nose cap, drogue chute pack & orbital rigging ring
	capH := 0.34
	m.hull.addFrustum(0, 0, bayTopY, bayTopY+capH, podR*0.94, podR*0.46, 8, math.Pi/8)
	m.frame.addFrustum(0, 0, bayTopY-0.04, bayTopY+0.05, podR*0.98, podR*0.96, 8, math.Pi/8)

	// 4 retro-thruster vernier nozzles & stabilizing fins around upper cap
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, nz := ca*podR*0.76, sa*podR*0.76
		m.hardware.addBeamBetween(
			mspldVec3{nx * 0.85, bayTopY + 0.12, nz * 0.85},
			mspldVec3{nx * 1.18, bayTopY + 0.24, nz * 1.18},
			0.042, 8,
		)
		// Stabilization fin
		m.frame.addRotatedBox(ca*podR*0.92, bayTopY+0.14, sa*podR*0.92, 0.18, 0.24, 0.028, 0, -ang, 0)
	}

	// Compact folded drogue parachute pack & orbital recovery rigging ring
	drogueY := bayTopY + capH
	m.canopy.addFrustum(0, 0, drogueY, drogueY+0.12, podR*0.36, podR*0.28, 10, 0)
	m.hardware.addTorus(0, drogueY+0.14, 0, 0.14, 0.020, 16, 8, 0, 0, 0)

	// 5. Orbital locator beacon spire & plasma/smoke flare vent canister
	mastTopY := drogueY + 0.38
	m.frame.addFrustum(0, 0, drogueY+0.10, mastTopY-0.08, 0.045, 0.028, 10, 0)
	m.beacon.addTorus(0, mastTopY-0.12, 0, 0.095, 0.018, 16, 8, 0, 0, 0)
	m.beacon.addEllipsoid(0, mastTopY, 0, 0.058, 0.072, 0.058, 6, 12)

	// Base-mounted flare canister emitting signal plume on orbital deck
	mspldAddSmokeFlareCanister(m, podR*0.86, baseH+0.06, 0, 0.95, opts.Lit, rng)
}

// --- Normalization, Scaling & GLB Export ---

func mspldBounds(m *mspldMaterials) (bMin, bMax [3]float64, verts int) {
	bMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range m.allSubmeshes() {
		verts += len(sm.positions)
		for _, v := range sm.positions {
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
	if verts == 0 {
		return [3]float64{}, [3]float64{}, 0
	}
	return bMin, bMax, verts
}

// mspldFitAndGround scales the mesh to match requested target dimensions (if non-zero)
// and translates it so X/Z are centered and Y rests cleanly on 0.
func mspldFitAndGround(m *mspldMaterials, opts mspldOptions) {
	bMin, bMax, verts := mspldBounds(m)
	if verts == 0 {
		return
	}
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && curW > 1e-6 {
		sx = opts.Width / curW
	}
	if opts.Depth > 0 && curD > 1e-6 {
		sz = opts.Depth / curD
	}
	if opts.Height > 0 && curH > 1e-6 {
		sy = opts.Height / curH
	}

	cx := (bMin[0] + bMax[0]) * 0.5
	cz := (bMin[2] + bMax[2]) * 0.5
	minY := bMin[1]

	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sm := range m.allSubmeshes() {
		for i := range sm.positions {
			px := (float64(sm.positions[i].X) - cx) * sx
			py := (float64(sm.positions[i].Y) - minY) * sy
			pz := (float64(sm.positions[i].Z) - cz) * sz
			sm.positions[i] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}

			nx := float64(sm.normals[i].X) * invSX
			ny := float64(sm.normals[i].Y) * invSY
			nz := float64(sm.normals[i].Z) * invSZ
			nx, ny, nz = mspldNormalize3(nx, ny, nz)
			sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

func mspldBuild(opts mspldOptions) (*scenemodel.Built, mspldReport, error) {
	rng := mspldNewRNG(opts.Seed)
	mats := mspldNewMaterials()

	switch opts.Style {
	case "military":
		mspldBuildMilitary(mats, opts, rng)
	case "carepackage":
		mspldBuildCarePackage(mats, opts, rng)
	case "orbital":
		mspldBuildOrbital(mats, opts, rng)
	default:
		return nil, mspldReport{}, fmt.Errorf("gen mesh supplydrop: unknown style %q", opts.Style)
	}

	mspldFitAndGround(mats, opts)
	pal := mspldResolvePalette(opts.Style, opts.Material, opts.Lit, rng)

	type mspldSlot struct {
		name      string
		sub       *mspldSubmesh
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mspldSlot{
		{name: "supplydrop_hull", sub: mats.hull, color: pal.hullColor, roughness: pal.hullRough, metallic: pal.hullMetal},
		{name: "supplydrop_frame", sub: mats.frame, color: pal.frameColor, roughness: 0.36, metallic: 0.78},
		{name: "supplydrop_accent", sub: mats.accent, color: pal.accentColor, roughness: 0.45, metallic: 0.16},
		{name: "supplydrop_skid", sub: mats.skid, color: pal.skidColor, roughness: 0.84, metallic: 0.05},
		{name: "supplydrop_canopy", sub: mats.canopy, color: pal.canopyColor, roughness: 0.88, metallic: 0.02},
		{name: "supplydrop_loot", sub: mats.loot, color: pal.lootColor, roughness: 0.52, metallic: 0.22},
		{name: "supplydrop_hardware", sub: mats.hardware, color: pal.hardwareColor, roughness: 0.22, metallic: 0.88},
		{name: "supplydrop_beacon", sub: mats.beacon, color: pal.beaconColor, roughness: 0.18, metallic: 0.10, emissive: pal.beaconEmit},
		{name: "supplydrop_flare", sub: mats.flare, color: pal.flareColor, roughness: 0.35, metallic: 0.05, emissive: pal.flareEmit},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false

	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "supplydrop_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mspldReport{}, fmt.Errorf("gen mesh supplydrop: build scene graph: %w", err)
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
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax, _ := mspldBounds(mats)
	bMin = mspldCleanVec3(bMin)
	bMax = mspldCleanVec3(bMax)

	rep := mspldReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       math.Round((bMax[0]-bMin[0])*1e4) / 1e4,
		Depth:       math.Round((bMax[2]-bMin[2])*1e4) / 1e4,
		Height:      math.Round((bMax[1]-bMin[1])*1e4) / 1e4,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mspldWriteGLB(outPath string, opts mspldOptions) (mspldReport, error) {
	built, rep, err := mspldBuild(opts)
	if err != nil {
		return mspldReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mspldReport{}, fmt.Errorf("gen mesh supplydrop: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mspldReport{}, fmt.Errorf("gen mesh supplydrop: mkdir: %w", err)
	}
	if err := mspldWriteFileAtomic(outPath, glbBytes); err != nil {
		return mspldReport{}, fmt.Errorf("gen mesh supplydrop: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mspldWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsupplydrop-*.tmp")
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
