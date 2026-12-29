package meshban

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
	mdnngDefaultStyle    = "medieval"
	mdnngDefaultSettings = true
	mdnngDefaultLit      = true
	mdnngDefaultSeed     = int64(1)
)

// mdnngCommand builds the medieval, victorian and tavern-benches styles of kiln gen mesh banquet, the models kiln gen mesh diningtable made before it was merged into banquet.
var mdnngCommand = &clikit.Command{
	Name:   "meshbanquet",
	Define: mdnngDefine,
}

type mdnngOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Settings bool
	Lit      bool
	Seed     int64
}

type mdnngReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Settings    bool       `json:"settings"`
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

type mdnngResult struct {
	clikit.Result
	mdnngReport
}

func mdnngDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "victorian":
		return 2.60, 1.12, 0.76
	case "tavern":
		return 2.20, 0.96, 0.76
	default: // medieval
		return 2.80, 1.04, 0.78
	}
}

func mdnngDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		settings bool
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdnngDefaultStyle, "dining table `style`: medieval, victorian, or tavern")
	fs.Float64Var(&width, "width", 0, "tabletop `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "tabletop `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "tabletop `height` in meters (0 uses style default)")
	fs.BoolVar(&settings, "settings", mdnngDefaultSettings, "include table place settings, plates, goblets/tankards, platters, and centerpiece candelabra")
	fs.BoolVar(&lit, "lit", mdnngDefaultLit, "enable glowing emissive candle flames on centerpiece candelabra")
	fs.Int64Var(&seed, "seed", mdnngDefaultSeed, "deterministic PRNG `seed` for subtle plank and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh banquet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh banquet needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "medieval", "victorian", "tavern":
		default:
			return clikit.Usagef("-style must be medieval, victorian, or tavern, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		defW, defD, defH := mdnngDefaultDims(style)
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		opts := mdnngOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Settings: settings,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mdnngWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdnngResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbanquet"},
			mdnngReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, settings=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Settings, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mdnngRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type mdnngRNG struct {
	state uint64
}

func mdnngNewRNG(seed int64) *mdnngRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mdnngRNG{state: s}
}

func (r *mdnngRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdnngRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mdnngRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mdnngVec3 struct {
	x, y, z float64
}

func mdnngAdd3(a, b mdnngVec3) mdnngVec3 { return mdnngVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mdnngSub3(a, b mdnngVec3) mdnngVec3 { return mdnngVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mdnngScale3(a mdnngVec3, s float64) mdnngVec3 {
	return mdnngVec3{a.x * s, a.y * s, a.z * s}
}
func mdnngCross3(a, b mdnngVec3) mdnngVec3 {
	return mdnngVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mdnngNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mdnngNormVec(v mdnngVec3) mdnngVec3 {
	nx, ny, nz := mdnngNormalize3(v.x, v.y, v.z)
	return mdnngVec3{nx, ny, nz}
}

func mdnngTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mdnngNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mdnngRotateXYZ(v mdnngVec3, rx, ry, rz float64) mdnngVec3 {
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

func mdnngCleanVec3(v [3]float64) [3]float64 {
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

// mdnngSubmesh accumulates indexed triangles with unit normals and UVs.
type mdnngSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdnngSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdnngNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdnngSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdnngSubmesh) addQuad(a, b, c, d mdnngVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mdnngTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mdnngSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mdnngSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]mdnngVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	center := mdnngVec3{cx, cy, cz}
	for i := range corners {
		corners[i] = mdnngAdd3(mdnngRotateXYZ(corners[i], rx, ry, rz), center)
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

func (m *mdnngSubmesh) addBeveledBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.25)
	if b <= 1e-5 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	// Core slab plus chamfered upper and lower plates for crisp silhouette highlights.
	m.addBox(cx, cy, cz, sx, sy-2*b, sz-2*b)
	m.addBox(cx, cy, cz, sx-2*b, sy-2*b, sz)
	m.addBox(cx, cy+sy*0.5-b*0.5, cz, sx-2*b, b, sz-2*b)
	m.addBox(cx, cy-sy*0.5+b*0.5, cz, sx-2*b, b, sz-2*b)
}

func (m *mdnngSubmesh) addCylinder(cx, y0, cz, rBottom, rTop, height float64, segs int, capBottom, capTop bool) {
	if segs < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	dr := rBottom - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-12 {
		ny = dr / slopeLen
		nr = height / slopeLen
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(cx+rBottom*c0, y0, cz+rBottom*s0, c0*nr, ny, s0*nr, u0, 0)
		i1 := m.addVertex(cx+rBottom*c1, y0, cz+rBottom*s1, c1*nr, ny, s1*nr, u1, 0)
		i2 := m.addVertex(cx+rTop*c1, y1, cz+rTop*s1, c1*nr, ny, s1*nr, u1, 1)
		i3 := m.addVertex(cx+rTop*c0, y1, cz+rTop*s0, c0*nr, ny, s0*nr, u0, 1)
		m.addTri(i0, i2, i1)
		m.addTri(i0, i3, i2)
	}

	if capBottom && rBottom > 1e-6 {
		ic := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+rBottom*c, y0, cz+rBottom*s, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ic, ring[i], ring[(i+1)%segs])
		}
	}

	if capTop && rTop > 1e-6 {
		ic := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+rTop*c, y1, cz+rTop*s, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ic, ring[(i+1)%segs], ring[i])
		}
	}
}

type mdnngLathePt struct {
	r, y float64
}

func (m *mdnngSubmesh) addLathe(cx, yBase, cz float64, profile []mdnngLathePt, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	n := len(profile)
	ringIdx := make([][]uint32, n)
	for j := 0; j < n; j++ {
		var dy, dr float64
		if j == 0 {
			dy = profile[1].y - profile[0].y
			dr = profile[1].r - profile[0].r
		} else if j == n-1 {
			dy = profile[n-1].y - profile[n-2].y
			dr = profile[n-1].r - profile[n-2].r
		} else {
			dy = profile[j+1].y - profile[j-1].y
			dr = profile[j+1].r - profile[j-1].r
		}
		nr, ny := dy, -dr
		l := math.Sqrt(nr*nr + ny*ny)
		if l < 1e-12 {
			nr, ny = 1, 0
		} else {
			nr /= l
			ny /= l
		}
		vCoord := float64(j) / float64(n-1)
		ringIdx[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			uCoord := float64(i) / float64(segs)
			ringIdx[j][i] = m.addVertex(
				cx+profile[j].r*c, yBase+profile[j].y, cz+profile[j].r*s,
				nr*c, ny, nr*s,
				uCoord, vCoord,
			)
		}
	}
	for j := 0; j < n-1; j++ {
		for i := 0; i < segs; i++ {
			a := ringIdx[j][i]
			b := ringIdx[j][i+1]
			c := ringIdx[j+1][i+1]
			d := ringIdx[j+1][i]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
	if capBottom && profile[0].r > 1e-6 {
		ic := m.addVertex(cx, yBase+profile[0].y, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+profile[0].r*c, yBase+profile[0].y, cz+profile[0].r*s, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ic, ring[i], ring[(i+1)%segs])
		}
	}
	if capTop && profile[n-1].r > 1e-6 {
		ic := m.addVertex(cx, yBase+profile[n-1].y, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+profile[n-1].r*c, yBase+profile[n-1].y, cz+profile[n-1].r*s, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ic, ring[(i+1)%segs], ring[i])
		}
	}
}

func (m *mdnngSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		phi := math.Pi * float64(j) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		v := float64(j) / float64(rings)
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := 2.0 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx, ny, nz := mdnngNormalize3(sp*ct/math.Max(rx, 1e-6), cp/math.Max(ry, 1e-6), sp*st/math.Max(rz, 1e-6))
			u := float64(i) / float64(segs)
			grid[j][i] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := grid[j][i]
			b := grid[j][i+1]
			c := grid[j+1][i+1]
			d := grid[j+1][i]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func (m *mdnngSubmesh) addTube(pts []mdnngVec3, radii []float64, segs int) {
	if len(pts) < 2 || len(pts) != len(radii) || segs < 3 {
		return
	}
	n := len(pts)
	rings := make([][]uint32, n)
	for j := 0; j < n; j++ {
		var tangent mdnngVec3
		if j == 0 {
			tangent = mdnngSub3(pts[1], pts[0])
		} else if j == n-1 {
			tangent = mdnngSub3(pts[n-1], pts[n-2])
		} else {
			tangent = mdnngSub3(pts[j+1], pts[j-1])
		}
		tangent = mdnngNormVec(tangent)
		up := mdnngVec3{0, 1, 0}
		if math.Abs(tangent.y) > 0.92 {
			up = mdnngVec3{1, 0, 0}
		}
		right := mdnngNormVec(mdnngCross3(tangent, up))
		binorm := mdnngNormVec(mdnngCross3(right, tangent))
		r := radii[j]
		vCoord := float64(j) / float64(n-1)
		rings[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			nrm := mdnngAdd3(mdnngScale3(right, c), mdnngScale3(binorm, s))
			pos := mdnngAdd3(pts[j], mdnngScale3(nrm, r))
			rings[j][i] = m.addVertex(pos.x, pos.y, pos.z, nrm.x, nrm.y, nrm.z, float64(i)/float64(segs), vCoord)
		}
	}
	for j := 0; j < n-1; j++ {
		for i := 0; i < segs; i++ {
			a := rings[j][i]
			b := rings[j][i+1]
			c := rings[j+1][i+1]
			d := rings[j+1][i]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

type mdnngBuilder struct {
	primaryWood mdnngSubmesh
	accentWood  mdnngSubmesh
	darkMetal   mdnngSubmesh
	brightMetal mdnngSubmesh
	cloth       mdnngSubmesh
	ceramic     mdnngSubmesh
	glass       mdnngSubmesh
	food        mdnngSubmesh
	wax         mdnngSubmesh
	flame       mdnngSubmesh
}

func (b *mdnngBuilder) allSubmeshes() []*mdnngSubmesh {
	return []*mdnngSubmesh{
		&b.primaryWood,
		&b.accentWood,
		&b.darkMetal,
		&b.brightMetal,
		&b.cloth,
		&b.ceramic,
		&b.glass,
		&b.food,
		&b.wax,
		&b.flame,
	}
}

type mdnngMatSlot struct {
	name      string
	sub       *mdnngSubmesh
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

// mdnngAddCandle adds a taper/pillar candle with wax drips and either a glowing flame or unlit wick.
func mdnngAddCandle(b *mdnngBuilder, x, yBase, z, radius, height float64, lit bool, rng *mdnngRNG) {
	b.wax.addCylinder(x, yBase, z, radius*1.06, radius*0.96, height, 10, true, true)
	// Wax drip beads along the candle shaft.
	for i := 0; i < 3; i++ {
		a := rng.rangeF(0, 2*math.Pi)
		dripH := height * rng.rangeF(0.35, 0.78)
		dx := x + math.Cos(a)*radius*0.95
		dz := z + math.Sin(a)*radius*0.95
		b.wax.addSphere(dx, yBase+dripH, dz, radius*0.26, radius*0.42, radius*0.26, 5, 6)
	}
	if lit {
		flameProfile := []mdnngLathePt{
			{0.001, 0.0},
			{radius * 0.52, radius * 0.65},
			{radius * 0.62, radius * 1.35},
			{radius * 0.36, radius * 2.30},
			{0.001, radius * 3.15},
		}
		b.flame.addLathe(x, yBase+height+0.004, z, flameProfile, 8, false, false)
	} else {
		// Short charred wick when unlit.
		b.flame.addCylinder(x, yBase+height, z, radius*0.14, radius*0.10, 0.016, 6, true, true)
	}
}

// mdnngAddPlate adds a rimmed plate or trencher onto the given submesh.
func mdnngAddPlate(sub *mdnngSubmesh, x, y, z, radius float64) {
	profile := []mdnngLathePt{
		{radius * 0.56, 0.0},
		{radius * 0.64, 0.004},
		{radius * 0.94, 0.015},
		{radius, 0.020},
		{radius * 0.94, 0.022},
		{radius * 0.62, 0.009},
		{0.001, 0.008},
	}
	sub.addLathe(x, y, z, profile, 16, true, false)
}

// mdnngAddGoblet adds a stemmed goblet/chalice.
func mdnngAddGoblet(sub *mdnngSubmesh, x, y, z, scale float64) {
	profile := []mdnngLathePt{
		{0.032 * scale, 0.0},
		{0.030 * scale, 0.005 * scale},
		{0.010 * scale, 0.014 * scale},
		{0.007 * scale, 0.055 * scale},
		{0.012 * scale, 0.072 * scale},
		{0.030 * scale, 0.095 * scale},
		{0.038 * scale, 0.135 * scale},
		{0.036 * scale, 0.165 * scale},
		{0.032 * scale, 0.165 * scale},
		{0.026 * scale, 0.100 * scale},
		{0.001, 0.088 * scale},
	}
	sub.addLathe(x, y, z, profile, 14, true, false)
}

// mdnngAddTankard adds a wooden tavern ale tankard with iron hoops and side handle.
func mdnngAddTankard(b *mdnngBuilder, x, y, z, yaw float64) {
	h := 0.145
	rBot := 0.044
	rTop := 0.038
	b.accentWood.addCylinder(x, y, z, rBot, rTop, h, 12, true, true)
	// Iron hoops around bottom and top.
	b.darkMetal.addCylinder(x, y+0.022, z, rBot*1.04, rBot*1.03, 0.014, 12, false, false)
	b.darkMetal.addCylinder(x, y+h-0.034, z, rTop*1.05, rTop*1.04, 0.014, 12, false, false)
	// Pewter lip rim.
	b.brightMetal.addCylinder(x, y+h-0.008, z, rTop*1.03, rTop*1.04, 0.009, 12, false, true)
	// Curved D-handle rotated by yaw.
	handlePts := []mdnngVec3{
		{rTop * 0.92, h * 0.80, 0},
		{rTop + 0.032, h * 0.78, 0},
		{rBot + 0.036, h * 0.50, 0},
		{rBot + 0.028, h * 0.24, 0},
		{rBot * 0.92, h * 0.22, 0},
	}
	radii := []float64{0.007, 0.008, 0.008, 0.008, 0.007}
	origin := mdnngVec3{x, y, z}
	for i := range handlePts {
		handlePts[i] = mdnngAdd3(mdnngRotateXYZ(handlePts[i], 0, yaw, 0), origin)
	}
	b.accentWood.addTube(handlePts, radii, 6)
}

// mdnngAddBottle adds a blown-glass wine bottle.
func mdnngAddBottle(sub *mdnngSubmesh, x, y, z, scale float64) {
	profile := []mdnngLathePt{
		{0.042 * scale, 0.0},
		{0.044 * scale, 0.012 * scale},
		{0.044 * scale, 0.160 * scale},
		{0.036 * scale, 0.200 * scale},
		{0.016 * scale, 0.235 * scale},
		{0.015 * scale, 0.295 * scale},
		{0.018 * scale, 0.305 * scale},
		{0.014 * scale, 0.312 * scale},
	}
	sub.addLathe(x, y, z, profile, 12, true, true)
}

// mdnngAddTableRunner adds a center cloth runner that drapes cleanly over both ends of the tabletop.
func mdnngAddTableRunner(sub *mdnngSubmesh, w, topY, runnerW, dropH float64, fringed bool) {
	t := 0.005
	// Top flat span.
	sub.addBox(0, topY+t*0.5, 0, w+0.012, t, runnerW)
	// Draped flaps over -X and +X ends.
	for _, sign := range []float64{-1, 1} {
		edgeX := sign * (w*0.5 + 0.006)
		// Rounded drape shoulder.
		sub.addBox(edgeX, topY-0.008, 0, 0.012, 0.018, runnerW)
		// Hanging cloth panel.
		sub.addBox(edgeX+sign*0.004, topY-0.016-dropH*0.5, 0, t, dropH, runnerW)
		if fringed {
			// Decorative scalloped lace/tassel tabs along bottom edge.
			tabs := 7
			tabW := runnerW / float64(tabs)
			for i := 0; i < tabs; i++ {
				tz := -runnerW*0.5 + (float64(i)+0.5)*tabW
				sub.addBox(edgeX+sign*0.004, topY-0.016-dropH-0.014, tz, t*0.8, 0.028, tabW*0.62)
			}
		}
	}
}

// mdnngBuildMedieval constructs a long castle-hall oak plank trestle banquet table.
func mdnngBuildMedieval(b *mdnngBuilder, opts mdnngOptions, rng *mdnngRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	topThick := math.Max(0.055, h*0.078)
	topBottom := h - topThick

	// Heavy multi-plank oak tabletop with subtle plank seams and seed-driven wear.
	numPlanks := 5
	gap := 0.005
	plankD := (d - gap*float64(numPlanks-1)) / float64(numPlanks)
	for i := 0; i < numPlanks; i++ {
		pz := -d*0.5 + plankD*0.5 + float64(i)*(plankD+gap)
		jy := rng.rangeF(-0.0018, 0.0018)
		jw := w + rng.rangeF(-0.006, 0.006)
		b.primaryWood.addBeveledBox(0, topBottom+topThick*0.5+jy, pz, jw, topThick, plankD, 0.006)
	}

	// Beveled oak apron frame and transverse under-battens.
	apronH := math.Max(0.075, h*0.105)
	apronT := 0.042
	apronY := topBottom - apronH*0.5
	b.accentWood.addBox(0, apronY, d*0.5-0.08, w-0.22, apronH, apronT)
	b.accentWood.addBox(0, apronY, -d*0.5+0.08, w-0.22, apronH, apronT)
	b.accentWood.addBox(-w*0.5+0.13, apronY, 0, apronT, apronH, d-0.16)
	b.accentWood.addBox(w*0.5-0.13, apronY, 0, apronT, apronH, d-0.16)

	// Wrought-iron corner strap brackets and forged stud rivets on tabletop ends.
	strapW := 0.045
	strapT := 0.008
	for _, sx := range []float64{-1, 1} {
		endX := sx * (w*0.5 - strapW*0.5 - 0.02)
		b.darkMetal.addBox(endX, h+strapT*0.4, 0, strapW, strapT, d-0.02)
		b.darkMetal.addBox(sx*(w*0.5+strapT*0.4), topBottom+topThick*0.5, 0, strapT, topThick+0.006, d-0.02)
		for i := 0; i < numPlanks; i++ {
			rz := -d*0.5 + plankD*0.5 + float64(i)*(plankD+gap)
			b.darkMetal.addSphere(endX, h+strapT*0.9, rz, 0.011, 0.007, 0.011, 5, 8)
		}
	}

	// Heavy trestle leg assemblies (two for standard tables, three for very long banquet tables).
	trestleXs := []float64{-w * 0.34, w * 0.34}
	if w >= 3.6 {
		trestleXs = []float64{-w * 0.37, 0, w * 0.37}
	}
	footH := 0.085
	footW := 0.11
	footD := d * 0.84
	postW := 0.105
	postD := 0.125
	postH := topBottom - footH
	stretcherY := footH + postH*0.28

	for _, tx := range trestleXs {
		// Grounded trestle shoe foot with chamfered ends.
		b.accentWood.addBeveledBox(tx, footH*0.5, 0, footW, footH, footD, 0.012)
		// Twin vertical trestle standards.
		for _, sz := range []float64{-1, 1} {
			pz := sz * (footD * 0.28)
			b.primaryWood.addBox(tx, footH+postH*0.5, pz, postW, postH, postD)
			// Angled knee brace from post up to tabletop underside.
			braceZ := sz * (footD * 0.36)
			b.accentWood.addRotatedBox(tx, topBottom-0.12, braceZ, postW*0.72, 0.24, 0.065, sz*0.52, 0, 0)
		}
		// Upper cross bolster beam under tabletop.
		b.accentWood.addBox(tx, topBottom-0.045, 0, postW*1.12, 0.09, d*0.86)
		// Iron collar band around trestle waist.
		b.darkMetal.addBox(tx, stretcherY, 0, postW+0.016, 0.045, footD*0.72)
	}

	// Pegged through-stretcher beam locking the trestles together.
	stretcherLen := (trestleXs[len(trestleXs)-1] - trestleXs[0]) + 0.42
	b.primaryWood.addBeveledBox(0, stretcherY, 0, stretcherLen, 0.085, 0.095, 0.008)
	// Protruding oak locking wedges/pegs at outer ends of the stretcher.
	for _, sx := range []float64{-1, 1} {
		pegX := sx * (stretcherLen*0.5 - 0.07)
		b.accentWood.addRotatedBox(pegX, stretcherY+0.01, 0, 0.036, 0.18, 0.036, 0, 0, sx*0.14)
	}

	if !opts.Settings {
		return
	}

	// Woven burgundy cloth runner draping over both ends.
	runnerW := math.Min(d*0.34, 0.36)
	mdnngAddTableRunner(&b.cloth, w, h, runnerW, math.Min(0.24, h*0.32), false)
	// Decorative pewter hem bars on runner ends.
	for _, sx := range []float64{-1, 1} {
		b.brightMetal.addBox(sx*(w*0.5+0.010), h-math.Min(0.24, h*0.32)-0.014, 0, 0.008, 0.012, runnerW)
	}

	// Place settings along both long sides: pewter trenchers, goblets, and cutlery.
	seatsPerSide := int(math.Max(2, math.Min(5, math.Floor(w/0.68))))
	spanX := w - 0.56
	for side := -1; side <= 1; side += 2 {
		zPlate := float64(side) * (d*0.5 - 0.19)
		for i := 0; i < seatsPerSide; i++ {
			t := 0.5
			if seatsPerSide > 1 {
				t = float64(i) / float64(seatsPerSide-1)
			}
			px := -spanX*0.5 + t*spanX + rng.rangeF(-0.012, 0.012)
			pz := zPlate + rng.rangeF(-0.008, 0.008)
			mdnngAddPlate(&b.brightMetal, px, h, pz, 0.115)
			// Pewter wine goblet offset to the right of each trencher.
			gx := px + float64(side)*0.145
			gz := pz - float64(side)*0.075
			mdnngAddGoblet(&b.brightMetal, gx, h, gz, 1.0)
			// Iron knife beside plate.
			b.darkMetal.addBox(px+float64(side)*0.15, h+0.005, pz, 0.012, 0.004, 0.16)
		}
	}

	// Centerpiece bread platter with crusty loaf and blown-glass wine bottle.
	platterX := -w * 0.20
	b.ceramic.addCylinder(platterX, h+0.005, 0, 0.135, 0.155, 0.022, 16, true, true)
	b.food.addSphere(platterX-0.02, h+0.056, 0.01, 0.095, 0.044, 0.068, 8, 12)
	b.food.addSphere(platterX+0.06, h+0.042, -0.04, 0.042, 0.026, 0.036, 6, 10)
	mdnngAddBottle(&b.glass, w*0.21, h+0.005, 0.04, 0.95)

	// Tall wrought-iron castle candelabra in the center (3 candles).
	mdnngAddIronCandelabra(b, 0, h+0.005, 0, opts.Lit, rng)
}

func mdnngAddIronCandelabra(b *mdnngBuilder, x, yBase, z float64, lit bool, rng *mdnngRNG) {
	// Tripod scrolled feet.
	for i := 0; i < 3; i++ {
		a := 2.0*math.Pi*float64(i)/3.0 + 0.3
		pts := []mdnngVec3{
			{x, yBase + 0.065, z},
			{x + math.Cos(a)*0.055, yBase + 0.038, z + math.Sin(a)*0.055},
			{x + math.Cos(a)*0.105, yBase + 0.008, z + math.Sin(a)*0.105},
		}
		b.darkMetal.addTube(pts, []float64{0.011, 0.009, 0.010}, 6)
	}
	// Central ringed shaft.
	shaftH := 0.34
	b.darkMetal.addCylinder(x, yBase+0.04, z, 0.018, 0.013, shaftH, 10, true, true)
	b.darkMetal.addSphere(x, yBase+0.16, z, 0.028, 0.020, 0.028, 6, 10)
	b.darkMetal.addSphere(x, yBase+0.28, z, 0.024, 0.016, 0.024, 6, 10)

	// Center candle drip pan & candle.
	b.darkMetal.addCylinder(x, yBase+0.04+shaftH, z, 0.020, 0.044, 0.016, 12, true, true)
	mdnngAddCandle(b, x, yBase+0.056+shaftH, z, 0.015, 0.14, lit, rng)

	// Two sweeping wrought-iron side arms with drip pans & candles.
	for _, sx := range []float64{-1, 1} {
		armPts := []mdnngVec3{
			{x, yBase + 0.25, z},
			{x + sx*0.075, yBase + 0.23, z},
			{x + sx*0.135, yBase + 0.27, z},
			{x + sx*0.155, yBase + 0.33, z},
		}
		b.darkMetal.addTube(armPts, []float64{0.009, 0.008, 0.008, 0.009}, 6)
		cx := x + sx*0.155
		cy := yBase + 0.33
		b.darkMetal.addCylinder(cx, cy, z, 0.018, 0.040, 0.015, 12, true, true)
		mdnngAddCandle(b, cx, cy+0.015, z, 0.014, 0.115, lit, rng)
	}
}

// mdnngBuildVictorian constructs a glossy mahogany formal dining table on carved twin pedestals.
func mdnngBuildVictorian(b *mdnngBuilder, opts mdnngOptions, rng *mdnngRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	topThick := math.Max(0.048, h*0.066)
	topBottom := h - topThick

	// Polished mahogany tabletop with stepped ogee-beveled rim molding and inlaid walnut border.
	b.primaryWood.addBeveledBox(0, topBottom+topThick*0.5, 0, w, topThick, d, 0.012)
	// Decorative lower ogee molding lip.
	b.accentWood.addBeveledBox(0, topBottom-0.012, 0, w-0.04, 0.024, d-0.04, 0.006)
	// Subtle recessed inlay accent strip on top surface.
	inlayT := 0.0025
	inlayInset := 0.075
	b.accentWood.addBox(0, h+inlayT*0.4, d*0.5-inlayInset, w-2*inlayInset, inlayT, 0.018)
	b.accentWood.addBox(0, h+inlayT*0.4, -d*0.5+inlayInset, w-2*inlayInset, inlayT, 0.018)
	b.accentWood.addBox(w*0.5-inlayInset, h+inlayT*0.4, 0, 0.018, inlayT, d-2*inlayInset)
	b.accentWood.addBox(-w*0.5+inlayInset, h+inlayT*0.4, 0, 0.018, inlayT, d-2*inlayInset)

	// Deep formal mahogany apron with brass rosette corner medallions.
	apronH := math.Max(0.085, h*0.115)
	apronY := topBottom - 0.024 - apronH*0.5
	b.primaryWood.addBeveledBox(0, apronY, 0, w-0.16, apronH, d-0.16, 0.008)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.brightMetal.addSphere(sx*(w*0.5-0.10), apronY, sz*(d*0.5-0.08), 0.018, 0.018, 0.008, 6, 8)
		}
	}

	// Twin carved lathe-turned pedestals with 4 saber claw feet each.
	pedXs := []float64{-w * 0.27, w * 0.27}
	pedTop := apronY - apronH*0.5
	pedFootH := 0.14
	pedShaftH := math.Max(0.22, pedTop-pedFootH)

	for _, px := range pedXs {
		// Multi-ring turned urn baluster column.
		colProfile := []mdnngLathePt{
			{0.095, 0.0},
			{0.105, pedShaftH * 0.08},
			{0.072, pedShaftH * 0.22},
			{0.112, pedShaftH * 0.44},
			{0.102, pedShaftH * 0.56},
			{0.062, pedShaftH * 0.72},
			{0.082, pedShaftH * 0.84},
			{0.068, pedShaftH * 0.92},
			{0.115, pedShaftH},
		}
		b.primaryWood.addLathe(px, pedFootH, 0, colProfile, 16, true, true)
		// Decorative brass collar ring at pedestal waist.
		b.brightMetal.addCylinder(px, pedFootH+pedShaftH*0.70, 0, 0.068, 0.068, 0.018, 16, false, false)

		// Four curved saber legs ending in antique bronze/brass claw feet grounded at y = 0.
		legSpan := math.Min(0.36, d*0.36)
		for i := 0; i < 4; i++ {
			a := math.Pi*0.25 + float64(i)*math.Pi*0.5
			ca, sa := math.Cos(a), math.Sin(a)
			pts := []mdnngVec3{
				{px + ca*0.06, pedFootH + 0.04, sa * 0.06},
				{px + ca*legSpan*0.48, pedFootH * 0.78, sa * legSpan * 0.48},
				{px + ca*legSpan*0.84, pedFootH * 0.34, sa * legSpan * 0.84},
				{px + ca*legSpan, 0.022, sa * legSpan},
			}
			b.primaryWood.addTube(pts, []float64{0.036, 0.030, 0.024, 0.020}, 8)
			// Sculpted brass/bronze claw foot cap resting on y = 0.
			fx := px + ca*legSpan
			fz := sa * legSpan
			b.darkMetal.addSphere(fx, 0.018, fz, 0.028, 0.018, 0.028, 6, 8)
			b.brightMetal.addCylinder(fx, 0.0, fz, 0.026, 0.022, 0.012, 8, true, true)
		}
	}

	// Turned stretcher rail joining the two pedestals.
	stretcherY := pedFootH + 0.07
	stretcherLen := pedXs[1] - pedXs[0]
	b.accentWood.addRotatedBox(0, stretcherY, 0, stretcherLen, 0.052, 0.052, 0, 0, 0)
	b.brightMetal.addSphere(0, stretcherY, 0, 0.042, 0.042, 0.042, 8, 12)

	if !opts.Settings {
		return
	}

	// White lace runner with scalloped overhanging fringe.
	runnerW := math.Min(d*0.30, 0.34)
	mdnngAddTableRunner(&b.cloth, w, h, runnerW, math.Min(0.22, h*0.30), true)

	// Formal place settings: stacked porcelain plates, crystal goblets, brass cutlery.
	seatsPerSide := int(math.Max(2, math.Min(5, math.Floor(w/0.66))))
	spanX := w - 0.54
	for side := -1; side <= 1; side += 2 {
		zPlate := float64(side) * (d*0.5 - 0.21)
		for i := 0; i < seatsPerSide; i++ {
			t := 0.5
			if seatsPerSide > 1 {
				t = float64(i) / float64(seatsPerSide-1)
			}
			px := -spanX*0.5 + t*spanX + rng.rangeF(-0.005, 0.005)
			// Dinner plate + smaller soup/salad plate stacked cleanly.
			mdnngAddPlate(&b.ceramic, px, h, zPlate, 0.125)
			mdnngAddPlate(&b.ceramic, px, h+0.010, zPlate, 0.088)
			// Crystal wine goblet.
			mdnngAddGoblet(&b.glass, px+float64(side)*0.15, h, zPlate-float64(side)*0.08, 1.08)
			// Burnished brass knife & fork.
			b.brightMetal.addBox(px+float64(side)*0.16, h+0.004, zPlate, 0.010, 0.004, 0.18)
			b.brightMetal.addBox(px-float64(side)*0.16, h+0.004, zPlate, 0.011, 0.004, 0.17)
		}
	}

	// 3-branch ornate brass candelabra at table center.
	mdnngAddBrassCandelabra(b, 0, h+0.005, 0, opts.Lit, rng)

	// Flanking porcelain fruit/pastry compote bowls.
	for _, sx := range []float64{-1, 1} {
		bx := sx * math.Min(w*0.24, 0.58)
		bowlProfile := []mdnngLathePt{
			{0.055, 0.0},
			{0.048, 0.012},
			{0.018, 0.032},
			{0.020, 0.068},
			{0.095, 0.095},
			{0.115, 0.125},
			{0.106, 0.128},
			{0.082, 0.096},
			{0.001, 0.084},
		}
		b.ceramic.addLathe(bx, h+0.005, 0, bowlProfile, 16, true, false)
		// Fruit arrangement inside bowl.
		for k := 0; k < 4; k++ {
			a := float64(k)*math.Pi*0.5 + 0.4
			b.food.addSphere(bx+math.Cos(a)*0.042, h+0.118, math.Sin(a)*0.042, 0.028, 0.026, 0.028, 6, 8)
		}
		b.food.addSphere(bx, h+0.142, 0, 0.030, 0.028, 0.030, 6, 8)
	}
}

func mdnngAddBrassCandelabra(b *mdnngBuilder, x, yBase, z float64, lit bool, rng *mdnngRNG) {
	// Stepped circular base & turned baluster stem.
	stemProfile := []mdnngLathePt{
		{0.088, 0.0},
		{0.085, 0.014},
		{0.064, 0.028},
		{0.032, 0.055},
		{0.016, 0.110},
		{0.028, 0.165},
		{0.015, 0.220},
		{0.022, 0.275},
		{0.014, 0.320},
		{0.036, 0.340},
		{0.032, 0.348},
	}
	b.brightMetal.addLathe(x, yBase, z, stemProfile, 14, true, true)
	// Center ivory taper candle.
	mdnngAddCandle(b, x, yBase+0.346, z, 0.012, 0.155, lit, rng)

	// Two graceful S-curved brass arms.
	for _, sx := range []float64{-1, 1} {
		pts := []mdnngVec3{
			{x, yBase + 0.23, z},
			{x + sx*0.065, yBase + 0.19, z},
			{x + sx*0.130, yBase + 0.23, z},
			{x + sx*0.160, yBase + 0.30, z},
		}
		b.brightMetal.addTube(pts, []float64{0.008, 0.007, 0.007, 0.008}, 8)
		cx := x + sx*0.160
		cy := yBase + 0.30
		b.brightMetal.addCylinder(cx, cy, z, 0.014, 0.034, 0.018, 12, true, true)
		mdnngAddCandle(b, cx, cy+0.018, z, 0.012, 0.135, lit, rng)
	}
}

// mdnngBuildTavern constructs a weathered pine inn table flanked by two tucked-in benches.
func mdnngBuildTavern(b *mdnngBuilder, opts mdnngOptions, rng *mdnngRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	topThick := math.Max(0.052, h*0.072)
	topBottom := h - topThick

	// 4 thick rustic pine planks with slight uneven edges.
	numPlanks := 4
	gap := 0.006
	plankD := (d - gap*float64(numPlanks-1)) / float64(numPlanks)
	for i := 0; i < numPlanks; i++ {
		pz := -d*0.5 + plankD*0.5 + float64(i)*(plankD+gap)
		jy := rng.rangeF(-0.0022, 0.0022)
		jw := w + rng.rangeF(-0.010, 0.010)
		b.primaryWood.addBeveledBox(0, topBottom+topThick*0.5+jy, pz, jw, topThick, plankD, 0.005)
	}

	// Apron frame and heavy square timber legs.
	apronH := math.Max(0.080, h*0.11)
	apronY := topBottom - apronH*0.5
	legSize := 0.085
	legX := w*0.5 - 0.16
	legZ := d*0.5 - 0.13

	b.primaryWood.addBox(0, apronY, legZ, legX*2, apronH, 0.036)
	b.primaryWood.addBox(0, apronY, -legZ, legX*2, apronH, 0.036)
	b.primaryWood.addBox(legX, apronY, 0, 0.036, apronH, legZ*2)
	b.primaryWood.addBox(-legX, apronY, 0, 0.036, apronH, legZ*2)

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legX, sz*legZ
			b.primaryWood.addBeveledBox(lx, topBottom*0.5, lz, legSize, topBottom, legSize, 0.006)
			// Iron corner bracket wrapping upper leg/apron joint.
			b.darkMetal.addBox(lx, apronY, lz, legSize+0.014, 0.042, legSize+0.014)
		}
		// Side end cross-stretcher between front/back legs.
		b.accentWood.addBox(sx*legX, 0.18, 0, 0.055, 0.062, legZ*2)
	}
	// Central low longitudinal stretcher beam.
	b.accentWood.addBox(0, 0.18, 0, legX*2, 0.060, 0.065)

	// Two matching tucked-in wooden benches flanking both long sides, grounded at y = 0.
	benchW := w * 0.82
	benchD := 0.30
	benchH := h * 0.59
	benchSeatT := 0.040
	benchZOffset := d*0.5 + benchD*0.18 // partially tucked under tabletop overhang
	for _, sz := range []float64{-1, 1} {
		bz := sz * benchZOffset
		// Two-plank bench seat.
		b.accentWood.addBeveledBox(0, benchH-benchSeatT*0.5, bz-0.075, benchW, benchSeatT, 0.142, 0.004)
		b.accentWood.addBeveledBox(0, benchH-benchSeatT*0.5, bz+0.075, benchW, benchSeatT, 0.142, 0.004)
		// Splayed A-frame bench end legs grounded at y = 0.
		legH := benchH - benchSeatT
		for _, sx := range []float64{-1, 1} {
			bx := sx * (benchW*0.5 - 0.18)
			b.accentWood.addBox(bx, legH*0.5, bz, 0.055, legH, benchD*0.82)
			b.accentWood.addBox(bx, 0.032, bz, 0.068, 0.064, benchD*0.92)
		}
		// Bench longitudinal under-stretcher.
		b.primaryWood.addBox(0, legH*0.42, bz, benchW-0.36, 0.048, 0.044)
	}

	if !opts.Settings {
		return
	}

	// Rustic unbleached linen cloth mat under centerpiece platter.
	b.cloth.addBox(0, h+0.003, 0, 0.56, 0.006, 0.38)

	// Wooden serving board with aged cheese wheel (missing a cut wedge) & bread.
	boardX := -0.08
	b.accentWood.addBeveledBox(boardX, h+0.015, 0.02, 0.34, 0.020, 0.24, 0.004)
	// Cheese wheel + separate cut wedge.
	b.food.addCylinder(boardX-0.05, h+0.025, 0.02, 0.082, 0.080, 0.062, 14, true, true)
	b.food.addRotatedBox(boardX+0.09, h+0.048, -0.02, 0.075, 0.046, 0.055, 0, 0.42, 0)
	// Crusty tavern loaf.
	b.food.addSphere(boardX+0.06, h+0.058, 0.07, 0.068, 0.036, 0.048, 6, 10)

	// Dripping wax bottle-candle right of centerpiece.
	bottleX := 0.24
	bottleZ := -0.04
	mdnngAddBottle(&b.glass, bottleX, h+0.006, bottleZ, 0.82)
	// Wax collar cascading down bottle neck.
	b.wax.addSphere(bottleX, h+0.252, bottleZ, 0.024, 0.016, 0.024, 6, 8)
	b.wax.addSphere(bottleX+0.015, h+0.228, bottleZ+0.008, 0.009, 0.022, 0.009, 5, 6)
	mdnngAddCandle(b, bottleX, h+0.258, bottleZ, 0.013, 0.095, opts.Lit, rng)

	// Wooden ale tankards & earthenware trenchers scattered organically along both sides.
	seatsPerSide := int(math.Max(2, math.Min(4, math.Floor(w/0.62))))
	spanX := w - 0.52
	for side := -1; side <= 1; side += 2 {
		zBase := float64(side) * (d*0.5 - 0.19)
		for i := 0; i < seatsPerSide; i++ {
			t := 0.5
			if seatsPerSide > 1 {
				t = float64(i) / float64(seatsPerSide-1)
			}
			px := -spanX*0.5 + t*spanX + rng.rangeF(-0.03, 0.03)
			pz := zBase + rng.rangeF(-0.025, 0.025)
			mdnngAddPlate(&b.ceramic, px, h, pz, 0.105)
			tx := px + float64(side)*0.135 + rng.rangeF(-0.015, 0.015)
			tz := pz - float64(side)*0.065 + rng.rangeF(-0.015, 0.015)
			mdnngAddTankard(b, tx, h, tz, rng.rangeF(0, 2*math.Pi))
		}
	}
}

func mdnngMaterialsForStyle(b *mdnngBuilder, opts mdnngOptions) []mdnngMatSlot {
	flameColor := math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.40, W: 1}
	flameEmissive := math3d.Vec3{X: 3.8, Y: 2.1, Z: 0.45}
	flameRough := float32(0.12)
	if !opts.Lit {
		flameColor = math3d.Vec4{X: 0.14, Y: 0.12, Z: 0.11, W: 1}
		flameEmissive = math3d.Vec3{}
		flameRough = 0.85
	}

	switch opts.Style {
	case "victorian":
		return []mdnngMatSlot{
			{name: "polished_mahogany", sub: &b.primaryWood, color: math3d.Vec4{X: 0.30, Y: 0.10, Z: 0.08, W: 1}, roughness: 0.22, metallic: 0.04},
			{name: "walnut_inlay", sub: &b.accentWood, color: math3d.Vec4{X: 0.42, Y: 0.18, Z: 0.12, W: 1}, roughness: 0.30, metallic: 0.03},
			{name: "antique_bronze", sub: &b.darkMetal, color: math3d.Vec4{X: 0.24, Y: 0.19, Z: 0.14, W: 1}, roughness: 0.40, metallic: 0.86},
			{name: "burnished_brass", sub: &b.brightMetal, color: math3d.Vec4{X: 0.84, Y: 0.68, Z: 0.30, W: 1}, roughness: 0.22, metallic: 0.92},
			{name: "ivory_lace_runner", sub: &b.cloth, color: math3d.Vec4{X: 0.95, Y: 0.93, Z: 0.88, W: 1}, roughness: 0.78, metallic: 0.0},
			{name: "fine_porcelain", sub: &b.ceramic, color: math3d.Vec4{X: 0.96, Y: 0.95, Z: 0.93, W: 1}, roughness: 0.16, metallic: 0.02},
			{name: "crystal_glass", sub: &b.glass, color: math3d.Vec4{X: 0.84, Y: 0.90, Z: 0.94, W: 0.42}, roughness: 0.08, metallic: 0.08},
			{name: "compote_fruit", sub: &b.food, color: math3d.Vec4{X: 0.78, Y: 0.52, Z: 0.22, W: 1}, roughness: 0.52, metallic: 0.0},
			{name: "ivory_candle_wax", sub: &b.wax, color: math3d.Vec4{X: 0.95, Y: 0.92, Z: 0.84, W: 1}, roughness: 0.50, metallic: 0.0},
			{name: "candle_flame", sub: &b.flame, color: flameColor, roughness: flameRough, metallic: 0.0, emissive: flameEmissive},
		}
	case "tavern":
		return []mdnngMatSlot{
			{name: "weathered_pine", sub: &b.primaryWood, color: math3d.Vec4{X: 0.49, Y: 0.34, Z: 0.20, W: 1}, roughness: 0.72, metallic: 0.02},
			{name: "tavern_oak", sub: &b.accentWood, color: math3d.Vec4{X: 0.36, Y: 0.23, Z: 0.13, W: 1}, roughness: 0.70, metallic: 0.02},
			{name: "hammered_iron", sub: &b.darkMetal, color: math3d.Vec4{X: 0.17, Y: 0.18, Z: 0.19, W: 1}, roughness: 0.58, metallic: 0.80},
			{name: "tarnished_pewter", sub: &b.brightMetal, color: math3d.Vec4{X: 0.56, Y: 0.58, Z: 0.60, W: 1}, roughness: 0.44, metallic: 0.82},
			{name: "coarse_linen", sub: &b.cloth, color: math3d.Vec4{X: 0.80, Y: 0.74, Z: 0.63, W: 1}, roughness: 0.88, metallic: 0.0},
			{name: "earthenware_clay", sub: &b.ceramic, color: math3d.Vec4{X: 0.65, Y: 0.42, Z: 0.27, W: 1}, roughness: 0.54, metallic: 0.02},
			{name: "olive_bottle_glass", sub: &b.glass, color: math3d.Vec4{X: 0.17, Y: 0.33, Z: 0.19, W: 0.78}, roughness: 0.14, metallic: 0.05},
			{name: "aged_cheese_bread", sub: &b.food, color: math3d.Vec4{X: 0.88, Y: 0.70, Z: 0.28, W: 1}, roughness: 0.62, metallic: 0.0},
			{name: "dripping_beeswax", sub: &b.wax, color: math3d.Vec4{X: 0.92, Y: 0.87, Z: 0.72, W: 1}, roughness: 0.54, metallic: 0.0},
			{name: "candle_flame", sub: &b.flame, color: flameColor, roughness: flameRough, metallic: 0.0, emissive: flameEmissive},
		}
	default: // medieval
		return []mdnngMatSlot{
			{name: "aged_castle_oak", sub: &b.primaryWood, color: math3d.Vec4{X: 0.33, Y: 0.22, Z: 0.13, W: 1}, roughness: 0.64, metallic: 0.02},
			{name: "dark_timber_frame", sub: &b.accentWood, color: math3d.Vec4{X: 0.23, Y: 0.15, Z: 0.09, W: 1}, roughness: 0.68, metallic: 0.02},
			{name: "wrought_iron", sub: &b.darkMetal, color: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1}, roughness: 0.56, metallic: 0.84},
			{name: "pewter_tableware", sub: &b.brightMetal, color: math3d.Vec4{X: 0.58, Y: 0.60, Z: 0.63, W: 1}, roughness: 0.38, metallic: 0.86},
			{name: "burgundy_cloth_runner", sub: &b.cloth, color: math3d.Vec4{X: 0.44, Y: 0.09, Z: 0.13, W: 1}, roughness: 0.84, metallic: 0.0},
			{name: "stoneware_platter", sub: &b.ceramic, color: math3d.Vec4{X: 0.71, Y: 0.66, Z: 0.58, W: 1}, roughness: 0.42, metallic: 0.02},
			{name: "green_wine_glass", sub: &b.glass, color: math3d.Vec4{X: 0.14, Y: 0.29, Z: 0.17, W: 0.72}, roughness: 0.12, metallic: 0.05},
			{name: "crusty_bread", sub: &b.food, color: math3d.Vec4{X: 0.73, Y: 0.49, Z: 0.24, W: 1}, roughness: 0.78, metallic: 0.0},
			{name: "beeswax_candle", sub: &b.wax, color: math3d.Vec4{X: 0.94, Y: 0.90, Z: 0.78, W: 1}, roughness: 0.52, metallic: 0.0},
			{name: "candle_flame", sub: &b.flame, color: flameColor, roughness: flameRough, metallic: 0.0, emissive: flameEmissive},
		}
	}
}

func mdnngBuild(opts mdnngOptions) (*scenemodel.Built, mdnngReport, error) {
	rng := mdnngNewRNG(opts.Seed)
	var b mdnngBuilder

	switch opts.Style {
	case "medieval":
		mdnngBuildMedieval(&b, opts, rng)
	case "victorian":
		mdnngBuildVictorian(&b, opts, rng)
	case "tavern":
		mdnngBuildTavern(&b, opts, rng)
	default:
		return nil, mdnngReport{}, fmt.Errorf("gen mesh banquet: unknown style %q", opts.Style)
	}

	// Measure raw bounds, center horizontally on X/Z, and ground minY = 0.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range b.allSubmeshes() {
		for _, p := range sub.positions {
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

	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5
	for _, sub := range b.allSubmeshes() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) - cx),
				Y: float32(float64(p.Y) - rawMin[1]),
				Z: float32(float64(p.Z) - cz),
			}
		}
	}

	slots := mdnngMaterialsForStyle(&b, opts)
	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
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

	nodeName := "diningtable_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mdnngReport{}, fmt.Errorf("gen mesh banquet: build scene graph: %w", err)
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

	rep := mdnngReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Settings:    opts.Settings,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mdnngCleanVec3(bMin),
		BoundsMax:   mdnngCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdnngWriteGLB(outPath string, opts mdnngOptions) (mdnngReport, error) {
	built, rep, err := mdnngBuild(opts)
	if err != nil {
		return mdnngReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdnngReport{}, fmt.Errorf("gen mesh banquet: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mdnngReport{}, fmt.Errorf("gen mesh banquet: mkdir: %w", err)
	}
	if err := mdnngWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdnngReport{}, fmt.Errorf("gen mesh banquet: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mdnngWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbanquet-*.tmp")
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
