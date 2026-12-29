package meshx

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
	mxrysDefaultStyle    = "airport"
	mxrysDefaultMaterial = "auto"
	mxrysDefaultTrays    = 3
	mxrysDefaultLit      = true
	mxrysDefaultSeed     = int64(1)

	mxrysMinTrays = 0
	mxrysMaxTrays = 6
)

var MeshxrayscannerCommand = &clikit.Command{
	Name:    "meshxrayscanner",
	Summary: "Generate procedural airport security, cargo pallet, and full-body X-ray scanner GLBs (airport, cargo, fullbody)",
	Define:  mxrysDefine,
}

type mxrysOptions struct {
	Style    string
	Material string
	Length   float64
	Width    float64
	Height   float64
	Trays    int
	Lit      bool
	Seed     int64
}

type mxrysReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Trays       int        `json:"trays"`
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

type mxrysResult struct {
	clikit.Result
	mxrysReport
}

func mxrysDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		length   float64
		width    float64
		height   float64
		trays    int
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mxrysDefaultStyle, "scanner `style`: airport, cargo, or fullbody; kiln gen mesh metaldetector is the full version of fullbody")
	fs.StringVar(&material, "material", mxrysDefaultMaterial, "material `preset`: auto, tsa, customs, industrial, scifi, or weathered")
	fs.Float64Var(&length, "length", 0, "overall scanner `length` in meters along X (0 uses style default)")
	fs.Float64Var(&width, "width", 0, "overall scanner `width` in meters along Z (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall scanner `height` in meters along Y (0 uses style default)")
	fs.IntVar(&trays, "trays", mxrysDefaultTrays, "number of plastic security `trays` or cargo pallets (0..6)")
	fs.BoolVar(&lit, "lit", mxrysDefaultLit, "illuminate false-color X-ray displays, scan strips, and red radiation warning beacons")
	fs.Int64Var(&seed, "seed", mxrysDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh xrayscanner takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh xrayscanner needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mxrysValidStyle(styleNorm) {
			return clikit.Usagef("-style must be airport, cargo, or fullbody, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mxrysValidMaterial(matNorm) {
			return clikit.Usagef("-material must be auto, tsa, customs, industrial, scifi, or weathered, got %q", material)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["length"] && (!mxrysFinite(length) || length <= 0) {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if visited["width"] && (!mxrysFinite(width) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["height"] && (!mxrysFinite(height) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if trays < mxrysMinTrays || trays > mxrysMaxTrays {
			return clikit.Usagef("-trays must be in [%d, %d], got %d", mxrysMinTrays, mxrysMaxTrays, trays)
		}

		opts := mxrysOptions{
			Style:    styleNorm,
			Material: matNorm,
			Length:   length,
			Width:    width,
			Height:   height,
			Trays:    trays,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mxrysWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mxrysResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshxrayscanner"},
			mxrysReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2f, trays=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Trays, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mxrysValidStyle(s string) bool {
	switch s {
	case "airport", "cargo", "fullbody":
		return true
	default:
		return false
	}
}

func mxrysValidMaterial(s string) bool {
	switch s {
	case "auto", "tsa", "customs", "industrial", "scifi", "weathered":
		return true
	default:
		return false
	}
}

func mxrysStyleDefaults(style string) (length, width, height float64) {
	switch style {
	case "cargo":
		return 5.60, 2.40, 2.85
	case "fullbody":
		return 2.20, 1.95, 2.45
	default: // airport
		return 4.20, 1.35, 1.85
	}
}

func mxrysResolveMaterial(style, mat string) string {
	if mat != "" && mat != "auto" {
		return mat
	}
	switch style {
	case "cargo":
		return "industrial"
	case "fullbody":
		return "scifi"
	default:
		return "tsa"
	}
}

func mxrysResolveOptions(opts mxrysOptions) mxrysOptions {
	if opts.Style == "" {
		opts.Style = mxrysDefaultStyle
	}
	opts.Material = mxrysResolveMaterial(opts.Style, opts.Material)
	dl, dw, dh := mxrysStyleDefaults(opts.Style)
	if opts.Length <= 0 {
		opts.Length = dl
	}
	if opts.Width <= 0 {
		opts.Width = dw
	}
	if opts.Height <= 0 {
		opts.Height = dh
	}
	if opts.Trays < mxrysMinTrays {
		opts.Trays = mxrysMinTrays
	}
	if opts.Trays > mxrysMaxTrays {
		opts.Trays = mxrysMaxTrays
	}
	return opts
}

func mxrysFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mxrysRNG struct {
	state uint64
}

func mxrysNewRNG(seed int64) *mxrysRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mxrysRNG{state: s}
}

func (r *mxrysRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mxrysRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mxrysRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Vector & Geometry Helpers
// -----------------------------------------------------------------------------

type mxrysV3 struct {
	x, y, z float64
}

func mxrysAdd(a, b mxrysV3) mxrysV3 { return mxrysV3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mxrysSub(a, b mxrysV3) mxrysV3 { return mxrysV3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mxrysMul(a mxrysV3, s float64) mxrysV3 {
	return mxrysV3{a.x * s, a.y * s, a.z * s}
}
func mxrysDot(a, b mxrysV3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mxrysCross(a, b mxrysV3) mxrysV3 {
	return mxrysV3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mxrysLen(a mxrysV3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mxrysNorm(a mxrysV3) mxrysV3 {
	l := mxrysLen(a)
	if l < 1e-12 {
		return mxrysV3{0, 1, 0}
	}
	return mxrysMul(a, 1.0/l)
}

func mxrysRotXYZ(v mxrysV3, rx, ry, rz float64) mxrysV3 {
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

func mxrysCleanVec3(v [3]float64) [3]float64 {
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

type mxrysSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mxrysSubmesh) addVertex(p, n mxrysV3, u, v float64) uint32 {
	n = mxrysNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mxrysSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mxrysSubmesh) addQuad(a, b, c, d mxrysV3, u0, v0, u1, v1 float64) {
	n := mxrysNorm(mxrysCross(mxrysSub(b, a), mxrysSub(c, a)))
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mxrysSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mxrysSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) mxrysV3 {
		r := mxrysRotXYZ(mxrysV3{lx, ly, lz}, rx, ry, rz)
		return mxrysV3{cx + r.x, cy + r.y, cz + r.z}
	}
	c := [8]mxrysV3{
		xf(-hx, -hy, -hz), // 0
		xf(+hx, -hy, -hz), // 1
		xf(+hx, +hy, -hz), // 2
		xf(-hx, +hy, -hz), // 3
		xf(-hx, -hy, +hz), // 4
		xf(+hx, -hy, +hz), // 5
		xf(+hx, +hy, +hz), // 6
		xf(-hx, +hy, +hz), // 7
	}
	// +Z front
	m.addQuad(c[4], c[5], c[6], c[7], 0, 0, sx, sy)
	// -Z back
	m.addQuad(c[1], c[0], c[3], c[2], 0, 0, sx, sy)
	// +X right
	m.addQuad(c[5], c[1], c[2], c[6], 0, 0, sz, sy)
	// -X left
	m.addQuad(c[0], c[4], c[7], c[3], 0, 0, sz, sy)
	// +Y top
	m.addQuad(c[7], c[6], c[2], c[3], 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(c[0], c[1], c[5], c[4], 0, 0, sx, sz)
}

func (m *mxrysSubmesh) addCylinder(p0, p1 mxrysV3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mxrysSub(p1, p0)
	length := mxrysLen(axis)
	if length < 1e-8 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dir := mxrysMul(axis, 1.0/length)
	ref := mxrysV3{0, 1, 0}
	if math.Abs(mxrysDot(dir, ref)) > 0.95 {
		ref = mxrysV3{1, 0, 0}
	}
	uAxis := mxrysNorm(mxrysCross(ref, dir))
	vAxis := mxrysCross(dir, uAxis)

	ring0 := make([]mxrysV3, segs)
	ring1 := make([]mxrysV3, segs)
	radDir := make([]mxrysV3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := mxrysAdd(mxrysMul(uAxis, ca), mxrysMul(vAxis, sa))
		radDir[i] = rd
		ring0[i] = mxrysAdd(p0, mxrysMul(rd, r0))
		ring1[i] = mxrysAdd(p1, mxrysMul(rd, r1))
	}

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		n0 := mxrysNorm(mxrysAdd(radDir[i], mxrysMul(dir, slope)))
		n1 := mxrysNorm(mxrysAdd(radDir[j], mxrysMul(dir, slope)))

		v0 := m.addVertex(ring0[i], n0, u0, 0)
		v1 := m.addVertex(ring0[j], n1, u1, 0)
		v2 := m.addVertex(ring1[j], n1, u1, length)
		v3 := m.addVertex(ring1[i], n0, u0, length)
		m.addTri(v0, v1, v2)
		m.addTri(v0, v2, v3)
	}

	if cap0 && r0 > 1e-8 {
		nDown := mxrysMul(dir, -1)
		cIdx := m.addVertex(p0, nDown, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			ia := m.addVertex(ring0[j], nDown, 0.5+0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))
			ib := m.addVertex(ring0[i], nDown, 0.5+0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))
			m.addTri(cIdx, ia, ib)
		}
	}
	if cap1 && r1 > 1e-8 {
		cIdx := m.addVertex(p1, dir, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			ia := m.addVertex(ring1[i], dir, 0.5+0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))
			ib := m.addVertex(ring1[j], dir, 0.5+0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))
			m.addTri(cIdx, ia, ib)
		}
	}
}

func (m *mxrysSubmesh) addDome(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || latSegs < 2 || lonSegs < 4 {
		return
	}
	for lat := 0; lat < latSegs; lat++ {
		phi0 := (math.Pi * 0.5) * float64(lat) / float64(latSegs)
		phi1 := (math.Pi * 0.5) * float64(lat+1) / float64(latSegs)
		y0, r0 := math.Sin(phi0), math.Cos(phi0)
		y1, r1 := math.Sin(phi1), math.Cos(phi1)
		for lon := 0; lon < lonSegs; lon++ {
			th0 := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			th1 := 2.0 * math.Pi * float64(lon+1) / float64(lonSegs)
			c0, s0 := math.Cos(th0), math.Sin(th0)
			c1, s1 := math.Cos(th1), math.Sin(th1)

			pt := func(r, y, c, s float64) (mxrysV3, mxrysV3) {
				p := mxrysV3{cx + rx*r*c, cy + ry*y, cz + rz*r*s}
				n := mxrysNorm(mxrysV3{r * c / rx, y / ry, r * s / rz})
				return p, n
			}
			p00, n00 := pt(r0, y0, c0, s0)
			p10, n10 := pt(r0, y0, c1, s1)
			p11, n11 := pt(r1, y1, c1, s1)
			p01, n01 := pt(r1, y1, c0, s0)

			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			v0 := float64(lat) / float64(latSegs)
			v1 := float64(lat+1) / float64(latSegs)

			i00 := m.addVertex(p00, n00, u0, v0)
			i10 := m.addVertex(p10, n10, u1, v0)
			i11 := m.addVertex(p11, n11, u1, v1)
			i01 := m.addVertex(p01, n01, u0, v1)
			m.addTri(i00, i11, i10)
			if lat < latSegs-1 {
				m.addTri(i00, i01, i11)
			}
		}
	}
}

func (m *mxrysSubmesh) addCurvedArcWall(cx, baseY, cz, rIn, rOut, height, angStart, angEnd float64, segs int) {
	if segs < 2 || rOut <= rIn || height <= 0 {
		return
	}
	topY := baseY + height
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := angStart + (angEnd-angStart)*t0
		a1 := angStart + (angEnd-angStart)*t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0b := mxrysV3{cx + rOut*c0, baseY, cz + rOut*s0}
		o1b := mxrysV3{cx + rOut*c1, baseY, cz + rOut*s1}
		o1t := mxrysV3{cx + rOut*c1, topY, cz + rOut*s1}
		o0t := mxrysV3{cx + rOut*c0, topY, cz + rOut*s0}

		i0b := mxrysV3{cx + rIn*c0, baseY, cz + rIn*s0}
		i1b := mxrysV3{cx + rIn*c1, baseY, cz + rIn*s1}
		i1t := mxrysV3{cx + rIn*c1, topY, cz + rIn*s1}
		i0t := mxrysV3{cx + rIn*c0, topY, cz + rIn*s0}

		// Outer curved face
		m.addQuad(o0b, o1b, o1t, o0t, t0, 0, t1, height)
		// Inner curved face
		m.addQuad(i1b, i0b, i0t, i1t, t1, 0, t0, height)
		// Top rim
		m.addQuad(o0t, o1t, i1t, i0t, t0, 0, t1, rOut-rIn)
		// Bottom rim
		m.addQuad(i0b, i1b, o1b, o0b, t0, 0, t1, rOut-rIn)

		if i == 0 {
			m.addQuad(i0b, o0b, o0t, i0t, 0, 0, rOut-rIn, height)
		}
		if i == segs-1 {
			m.addQuad(o1b, i1b, i1t, o1t, 0, 0, rOut-rIn, height)
		}
	}
}

func (m *mxrysSubmesh) addTaperedTray(cx, baseY, cz, lenX, lenZ, height, wallT float64) {
	// Bottom floor slab.
	botX := lenX * 0.88
	botZ := lenZ * 0.88
	m.addBox(cx, baseY+wallT*0.5, cz, botX, wallT, botZ)
	// Four slightly flared walls.
	wallCY := baseY + height*0.5
	m.addRotBox(cx, wallCY, cz+lenZ*0.47, lenX*0.95, height, wallT, 0.14, 0, 0)
	m.addRotBox(cx, wallCY, cz-lenZ*0.47, lenX*0.95, height, wallT, -0.14, 0, 0)
	m.addRotBox(cx+lenX*0.47, wallCY, cz, wallT, height, lenZ*0.95, 0, 0, -0.14)
	m.addRotBox(cx-lenX*0.47, wallCY, cz, wallT, height, lenZ*0.95, 0, 0, 0.14)
	// Rolled top lip rim around perimeter.
	rimY := baseY + height
	rimW := wallT * 1.9
	m.addBox(cx, rimY, cz+lenZ*0.50, lenX+rimW, wallT*1.1, rimW)
	m.addBox(cx, rimY, cz-lenZ*0.50, lenX+rimW, wallT*1.1, rimW)
	m.addBox(cx+lenX*0.50, rimY, cz, rimW, wallT*1.1, lenZ)
	m.addBox(cx-lenX*0.50, rimY, cz, rimW, wallT*1.1, lenZ)
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mxrysPalette struct {
	housing     scenemodel.Material
	accent      scenemodel.Material
	steel       scenemodel.Material
	darkMetal   scenemodel.Material
	rubber      scenemodel.Material
	curtain     scenemodel.Material
	tray        scenemodel.Material
	estopRed    scenemodel.Material
	xrayScreen  scenemodel.Material
	xrayOrganic scenemodel.Material
	beaconRed   scenemodel.Material
	scanGlow    scenemodel.Material
}

func mxrysMaterialsForPreset(preset string, lit bool) mxrysPalette {
	var (
		screenBase, organicBase, beaconBase, scanBase                 math3d.Vec4
		screenEmissive, organicEmissive, beaconEmissive, scanEmissive math3d.Vec3
		screenRough, beaconRough                                      float32
	)

	if lit {
		screenBase = math3d.Vec4{X: 0.10, Y: 0.56, Z: 0.88, W: 1.0}
		screenEmissive = math3d.Vec3{X: 0.28, Y: 1.35, Z: 2.10}
		organicBase = math3d.Vec4{X: 0.96, Y: 0.52, Z: 0.12, W: 1.0}
		organicEmissive = math3d.Vec3{X: 2.05, Y: 1.02, Z: 0.18}
		beaconBase = math3d.Vec4{X: 0.98, Y: 0.14, Z: 0.10, W: 1.0}
		beaconEmissive = math3d.Vec3{X: 2.80, Y: 0.28, Z: 0.18}
		scanBase = math3d.Vec4{X: 0.18, Y: 0.92, Z: 0.85, W: 1.0}
		scanEmissive = math3d.Vec3{X: 0.35, Y: 1.95, Z: 1.80}
		screenRough = 0.14
		beaconRough = 0.14
	} else {
		screenBase = math3d.Vec4{X: 0.08, Y: 0.11, Z: 0.14, W: 1.0}
		organicBase = math3d.Vec4{X: 0.18, Y: 0.16, Z: 0.14, W: 1.0}
		beaconBase = math3d.Vec4{X: 0.44, Y: 0.08, Z: 0.07, W: 1.0}
		scanBase = math3d.Vec4{X: 0.16, Y: 0.24, Z: 0.26, W: 1.0}
		screenRough = 0.22
		beaconRough = 0.26
	}

	p := mxrysPalette{
		steel: scenemodel.Material{
			Name:      "xrayscanner_brushed_stainless",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.85, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.90,
		},
		darkMetal: scenemodel.Material{
			Name:      "xrayscanner_dark_steel",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0},
			Roughness: 0.48,
			Metallic:  0.72,
		},
		rubber: scenemodel.Material{
			Name:      "xrayscanner_conveyor_rubber",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.02,
		},
		curtain: scenemodel.Material{
			Name:      "xrayscanner_lead_vinyl_curtain",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.29, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.14,
		},
		estopRed: scenemodel.Material{
			Name:      "xrayscanner_estop_red",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.10, Z: 0.10, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.08,
		},
		xrayScreen: scenemodel.Material{
			Name:      "xrayscanner_falsecolor_display",
			BaseColor: screenBase,
			Roughness: screenRough,
			Metallic:  0.08,
			Emissive:  screenEmissive,
		},
		xrayOrganic: scenemodel.Material{
			Name:      "xrayscanner_falsecolor_organic",
			BaseColor: organicBase,
			Roughness: screenRough,
			Metallic:  0.06,
			Emissive:  organicEmissive,
		},
		beaconRed: scenemodel.Material{
			Name:      "xrayscanner_radiation_beacon",
			BaseColor: beaconBase,
			Roughness: beaconRough,
			Metallic:  0.06,
			Emissive:  beaconEmissive,
		},
		scanGlow: scenemodel.Material{
			Name:      "xrayscanner_status_emitter",
			BaseColor: scanBase,
			Roughness: screenRough,
			Metallic:  0.06,
			Emissive:  scanEmissive,
		},
	}

	switch preset {
	case "customs":
		p.housing = scenemodel.Material{
			Name:      "xrayscanner_customs_enamel",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.77, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.22,
		}
		p.accent = scenemodel.Material{
			Name:      "xrayscanner_customs_navy",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.20, Z: 0.38, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.18,
		}
		p.tray = scenemodel.Material{
			Name:      "xrayscanner_customs_tray",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.14, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.04,
		}
	case "industrial":
		p.housing = scenemodel.Material{
			Name:      "xrayscanner_industrial_steel",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.42, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.58,
		}
		p.accent = scenemodel.Material{
			Name:      "xrayscanner_hazard_yellow",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.69, Z: 0.08, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.14,
		}
		p.tray = scenemodel.Material{
			Name:      "xrayscanner_cargo_crate",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.26, W: 1.0},
			Roughness: 0.68,
			Metallic:  0.06,
		}
	case "scifi":
		p.housing = scenemodel.Material{
			Name:      "xrayscanner_scifi_composite",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.91, Z: 0.95, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.16,
		}
		p.accent = scenemodel.Material{
			Name:      "xrayscanner_scifi_titanium",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.32, Z: 0.44, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.65,
		}
		p.curtain = scenemodel.Material{
			Name:      "xrayscanner_radome_polymer",
			BaseColor: math3d.Vec4{X: 0.32, Y: 0.42, Z: 0.52, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.18,
		}
		p.tray = scenemodel.Material{
			Name:      "xrayscanner_scifi_tray",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.52, Z: 0.66, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.14,
		}
	case "weathered":
		p.housing = scenemodel.Material{
			Name:      "xrayscanner_weathered_enamel",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.60, Z: 0.56, W: 1.0},
			Roughness: 0.64,
			Metallic:  0.24,
		}
		p.accent = scenemodel.Material{
			Name:      "xrayscanner_weathered_ochre",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.52, Z: 0.14, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.16,
		}
		p.steel.BaseColor = math3d.Vec4{X: 0.62, Y: 0.62, Z: 0.60, W: 1.0}
		p.steel.Roughness = 0.48
		p.tray = scenemodel.Material{
			Name:      "xrayscanner_weathered_tray",
			BaseColor: math3d.Vec4{X: 0.30, Y: 0.39, Z: 0.48, W: 1.0},
			Roughness: 0.66,
			Metallic:  0.04,
		}
	default: // tsa
		p.housing = scenemodel.Material{
			Name:      "xrayscanner_tsa_powdercoat",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.14,
		}
		p.accent = scenemodel.Material{
			Name:      "xrayscanner_tsa_hazard_trim",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.10, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.10,
		}
		p.tray = scenemodel.Material{
			Name:      "xrayscanner_security_tray_blue",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.34, Z: 0.62, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.04,
		}
	}

	return p
}

// -----------------------------------------------------------------------------
// Builder & Shared Mechanical Assemblies
// -----------------------------------------------------------------------------

type mxrysBuilder struct {
	housing     mxrysSubmesh
	accent      mxrysSubmesh
	steel       mxrysSubmesh
	darkMetal   mxrysSubmesh
	rubber      mxrysSubmesh
	curtain     mxrysSubmesh
	tray        mxrysSubmesh
	estopRed    mxrysSubmesh
	xrayScreen  mxrysSubmesh
	xrayOrganic mxrysSubmesh
	beaconRed   mxrysSubmesh
	scanGlow    mxrysSubmesh
	rng         *mxrysRNG
}

func (b *mxrysBuilder) allSubmeshes() []*mxrysSubmesh {
	return []*mxrysSubmesh{
		&b.housing,
		&b.accent,
		&b.steel,
		&b.darkMetal,
		&b.rubber,
		&b.curtain,
		&b.tray,
		&b.estopRed,
		&b.xrayScreen,
		&b.xrayOrganic,
		&b.beaconRed,
		&b.scanGlow,
	}
}

// addEStop places a yellow safety collar and red mushroom emergency stop button.
// dir should be a unit vector along the mounting surface normal.
func (b *mxrysBuilder) addEStop(cx, cy, cz float64, dir mxrysV3) {
	dir = mxrysNorm(dir)
	p0 := mxrysV3{cx, cy, cz}
	p1 := mxrysAdd(p0, mxrysMul(dir, 0.022))
	p2 := mxrysAdd(p0, mxrysMul(dir, 0.042))
	p3 := mxrysAdd(p0, mxrysMul(dir, 0.060))
	// Yellow safety collar base box/cylinder.
	b.accent.addCylinder(p0, p1, 0.036, 0.034, 12, true, true)
	// Dark recessed stem.
	b.darkMetal.addCylinder(p1, p2, 0.014, 0.014, 10, false, false)
	// Red mushroom-head E-stop cap.
	b.estopRed.addCylinder(p2, p3, 0.027, 0.024, 14, true, true)
}

// addWarningBeacon adds a red radiation warning beacon with cylindrical pedestal and dome.
func (b *mxrysBuilder) addWarningBeacon(cx, baseY, cz, radius, height float64) {
	// Dark steel mounting flange & riser.
	b.darkMetal.addCylinder(
		mxrysV3{cx, baseY, cz},
		mxrysV3{cx, baseY + height*0.32, cz},
		radius*1.18, radius*1.02, 16, true, true,
	)
	// Glowing red lens cylinder + hemisphere dome.
	lensBase := baseY + height*0.32
	lensTop := baseY + height*0.76
	b.beaconRed.addCylinder(
		mxrysV3{cx, lensBase, cz},
		mxrysV3{cx, lensTop, cz},
		radius*0.92, radius*0.90, 16, false, false,
	)
	b.beaconRed.addDome(cx, lensTop, cz, radius*0.90, height*0.24, radius*0.90, 5, 16)
	// Thin protective metal bezel ring around base of lens.
	b.steel.addCylinder(
		mxrysV3{cx, lensBase - 0.004, cz},
		mxrysV3{cx, lensBase + 0.010, cz},
		radius*1.04, radius*1.04, 16, true, true,
	)
}

// addCurtainRow hangs segmented lead-vinyl radiation curtain strips across a tunnel opening.
func (b *mxrysBuilder) addCurtainRow(xPos, topY, bottomY, zMin, zMax float64, strips int, thickness float64, partZ float64, partAmt float64) {
	span := zMax - zMin
	if strips < 2 || span <= 0 || topY <= bottomY {
		return
	}
	// Stainless steel header rail with mounting bolts.
	b.steel.addBox(xPos, topY+0.018, (zMin+zMax)*0.5, thickness*2.6, 0.036, span+0.04)
	stripW := (span / float64(strips)) * 1.06
	stripH := topY - bottomY
	midY := (topY + bottomY) * 0.5

	for i := 0; i < strips; i++ {
		z := zMin + (float64(i)+0.5)*(span/float64(strips))
		// Subtle deterministic flutter + parting when a tray passes near partZ.
		swayX := b.rng.rangeF(-0.018, 0.018)
		pitchZ := b.rng.rangeF(-0.04, 0.04)
		if partAmt > 0 {
			dist := math.Abs(z - partZ)
			if dist < 0.28 {
				k := (1.0 - dist/0.28) * partAmt
				pitchZ += 0.28 * k
				swayX += 0.05 * k
			}
		}
		// Alternate slight X offset so overlapping strips do not z-fight.
		xOff := 0.0
		if i%2 == 1 {
			xOff = thickness * 0.85
		}
		b.curtain.addRotBox(xPos+xOff+swayX, midY, z, thickness, stripH, stripW, 0, 0, pitchZ)
	}
}

// addRollerTable builds a stainless steel roller extension table along [xStart, xEnd].
func (b *mxrysBuilder) addRollerTable(xStart, xEnd, deckY, widthZ, rollerR float64, heavy bool) {
	length := xEnd - xStart
	if length <= 0.1 {
		return
	}
	cx := (xStart + xEnd) * 0.5
	railH := 0.075
	railT := 0.032
	if heavy {
		railH = 0.11
		railT = 0.048
	}
	halfZ := widthZ * 0.5

	// Left and right side C-channel rails.
	for _, s := range []float64{-1, 1} {
		rz := s * (halfZ - railT*0.5)
		b.steel.addBox(cx, deckY-railH*0.35, rz, length, railH, railT)
		// Guard lip slightly above rollers.
		b.steel.addBox(cx, deckY+rollerR*0.65, rz, length, 0.022, railT*0.75)
	}

	// End bumper rail.
	endX := xEnd
	if math.Abs(xStart) > math.Abs(xEnd) {
		endX = xStart
	}
	b.darkMetal.addBox(endX, deckY+0.015, 0, 0.032, 0.065, widthZ+0.02)

	// Cylindrical steel rollers evenly spaced along X.
	spacing := rollerR * 3.2
	count := int(math.Floor((length - rollerR*2) / spacing))
	if count < 2 {
		count = 2
	}
	rollerSpanZ := widthZ - railT*2.2
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		rx := xStart + t*length
		b.steel.addCylinder(
			mxrysV3{rx, deckY, -rollerSpanZ * 0.5},
			mxrysV3{rx, deckY, rollerSpanZ * 0.5},
			rollerR, rollerR, 12, true, true,
		)
	}

	// Support legs near outer end of table.
	legX := endX
	if endX > 0 {
		legX -= 0.12
	} else {
		legX += 0.12
	}
	legR := 0.024
	if heavy {
		legR = 0.038
	}
	legTop := deckY - railH*0.6
	for _, s := range []float64{-1, 1} {
		lz := s * (halfZ - 0.05)
		b.steel.addCylinder(mxrysV3{legX, 0.025, lz}, mxrysV3{legX, legTop, lz}, legR, legR, 10, true, true)
		// Rubber leveling foot pad.
		b.rubber.addCylinder(mxrysV3{legX, 0.0, lz}, mxrysV3{legX, 0.028, lz}, legR*1.65, legR*1.45, 12, true, true)
	}
	// Horizontal cross-brace between legs.
	b.steel.addCylinder(
		mxrysV3{legX, legTop * 0.36, -(halfZ - 0.05)},
		mxrysV3{legX, legTop * 0.36, +(halfZ - 0.05)},
		legR*0.75, legR*0.75, 10, true, true,
	)
}

// addSecurityTrayWithBag places a molded plastic security tray with optional stylized luggage/items.
func (b *mxrysBuilder) addSecurityTrayWithBag(cx, baseY, cz float64, variant int) {
	trayL := 0.54
	trayW := 0.40
	trayH := 0.11
	b.tray.addTaperedTray(cx, baseY, cz, trayL, trayW, trayH, 0.012)

	innerY := baseY + 0.014
	switch variant % 4 {
	case 0:
		// Stylized laptop + small pouch inside tray.
		b.darkMetal.addBox(cx-0.02, innerY+0.012, cz, 0.34, 0.022, 0.24)
		b.steel.addBox(cx-0.02, innerY+0.024, cz, 0.32, 0.005, 0.22)
		b.rubber.addBox(cx+0.19, innerY+0.022, cz+0.04, 0.08, 0.042, 0.14)
	case 1:
		// Compact carry-on backpack resting in tray.
		b.darkMetal.addBox(cx, innerY+0.075, cz, 0.40, 0.14, 0.28)
		b.accent.addBox(cx+0.12, innerY+0.095, cz, 0.14, 0.09, 0.22)
		b.rubber.addBox(cx-0.21, innerY+0.075, cz, 0.025, 0.06, 0.14)
	case 2:
		// Hard-shell briefcase with chrome latches.
		b.darkMetal.addBox(cx, innerY+0.065, cz, 0.42, 0.12, 0.30)
		b.steel.addBox(cx, innerY+0.065, cz+0.155, 0.12, 0.025, 0.025)
		b.steel.addBox(cx-0.12, innerY+0.115, cz+0.152, 0.04, 0.02, 0.015)
		b.steel.addBox(cx+0.12, innerY+0.115, cz+0.152, 0.04, 0.02, 0.015)
	default:
		// Empty stacked pair of security trays.
		b.tray.addTaperedTray(cx, baseY+0.032, cz, trayL, trayW, trayH, 0.012)
	}
}

// addDualMonitorArm builds an articulated swivel mast with dual false-color X-ray LCD displays.
func (b *mxrysBuilder) addDualMonitorArm(anchorX, anchorY, anchorZ, facingSign float64, bodyScan bool) {
	// Heavy mounting flange.
	b.darkMetal.addCylinder(
		mxrysV3{anchorX, anchorY, anchorZ},
		mxrysV3{anchorX, anchorY + 0.04, anchorZ},
		0.055, 0.048, 14, true, true,
	)
	// Vertical tubular steel mast.
	mastTop := anchorY + 0.36
	b.steel.addCylinder(
		mxrysV3{anchorX, anchorY + 0.04, anchorZ},
		mxrysV3{anchorX, mastTop, anchorZ},
		0.026, 0.026, 12, true, true,
	)
	// Articulated swivel elbow extending toward operator side.
	elbowX := anchorX + 0.14
	elbowY := mastTop + 0.06
	elbowZ := anchorZ + facingSign*0.16
	b.darkMetal.addCylinder(
		mxrysV3{anchorX, mastTop - 0.02, anchorZ},
		mxrysV3{anchorX, mastTop + 0.05, anchorZ},
		0.036, 0.036, 12, true, true,
	)
	b.steel.addCylinder(
		mxrysV3{anchorX, mastTop + 0.015, anchorZ},
		mxrysV3{elbowX, elbowY, elbowZ},
		0.022, 0.022, 12, true, true,
	)
	// Elbow knuckle joint & horizontal dual-monitor VESA crossbar.
	b.darkMetal.addCylinder(
		mxrysV3{elbowX, elbowY - 0.035, elbowZ},
		mxrysV3{elbowX, elbowY + 0.035, elbowZ},
		0.034, 0.034, 12, true, true,
	)

	barHalf := 0.27
	b.steel.addCylinder(
		mxrysV3{elbowX - barHalf, elbowY, elbowZ},
		mxrysV3{elbowX + barHalf, elbowY, elbowZ},
		0.016, 0.016, 10, true, true,
	)

	// Dual angled widescreen LCD monitors.
	monW := 0.48
	monH := 0.30
	monD := 0.036
	baseYaw := 0.0
	if facingSign < 0 {
		baseYaw = math.Pi
	}

	for idx, side := range []float64{-1, 1} {
		mx := elbowX + side*0.26
		my := elbowY + 0.06
		mz := elbowZ + facingSign*0.045
		yaw := baseYaw - side*facingSign*0.18
		pitch := -0.08 * facingSign

		// VESA mount block behind monitor.
		b.darkMetal.addRotBox(mx, my, mz-facingSign*0.03, 0.10, 0.10, 0.035, pitch, yaw, 0)
		// Outer dark chassis & bezel.
		b.darkMetal.addRotBox(mx, my, mz, monW, monH, monD, pitch, yaw, 0)

		// Screen surface local offset along monitor +Z (forward).
		fwd := mxrysRotXYZ(mxrysV3{0, 0, monD*0.5 + 0.002}, pitch, yaw, 0)
		right := mxrysRotXYZ(mxrysV3{1, 0, 0}, pitch, yaw, 0)
		up := mxrysRotXYZ(mxrysV3{0, 1, 0}, pitch, yaw, 0)

		scPos := mxrysAdd(mxrysV3{mx, my, mz}, fwd)
		b.xrayScreen.addRotBox(scPos.x, scPos.y, scPos.z, monW-0.04, monH-0.04, 0.005, pitch, yaw, 0)

		// False-color X-ray organic/contraband silhouettes on screen face.
		ovFwd := mxrysRotXYZ(mxrysV3{0, 0, monD*0.5 + 0.006}, pitch, yaw, 0)
		ovBase := mxrysAdd(mxrysV3{mx, my, mz}, ovFwd)

		if bodyScan {
			// Stylized full-body millimeter-wave silhouette + highlight zone.
			headP := mxrysAdd(ovBase, mxrysMul(up, 0.08))
			torsoP := mxrysAdd(ovBase, mxrysMul(up, 0.01))
			legLP := mxrysAdd(mxrysAdd(ovBase, mxrysMul(up, -0.075)), mxrysMul(right, -0.028))
			legRP := mxrysAdd(mxrysAdd(ovBase, mxrysMul(up, -0.075)), mxrysMul(right, 0.028))
			b.xrayOrganic.addRotBox(headP.x, headP.y, headP.z, 0.042, 0.045, 0.004, pitch, yaw, 0)
			b.xrayOrganic.addRotBox(torsoP.x, torsoP.y, torsoP.z, 0.088, 0.095, 0.004, pitch, yaw, 0)
			b.xrayOrganic.addRotBox(legLP.x, legLP.y, legLP.z, 0.028, 0.075, 0.004, pitch, yaw, 0)
			b.xrayOrganic.addRotBox(legRP.x, legRP.y, legRP.z, 0.028, 0.075, 0.004, pitch, yaw, 0)
		} else {
			// False-color baggage X-ray shapes: organic orange pouch + dense blue/metal frame.
			bagOffX := -0.05 + float64(idx)*0.08
			p1 := mxrysAdd(ovBase, mxrysMul(right, bagOffX))
			p2 := mxrysAdd(mxrysAdd(ovBase, mxrysMul(right, -bagOffX*0.9)), mxrysMul(up, 0.03))
			b.xrayOrganic.addRotBox(p1.x, p1.y, p1.z, 0.16, 0.10, 0.004, pitch, yaw, 0.12)
			b.xrayOrganic.addRotBox(p2.x, p2.y, p2.z, 0.09, 0.06, 0.004, pitch, yaw, -0.18)
			// Status bar strip along bottom of screen.
			barP := mxrysAdd(ovBase, mxrysMul(up, -(monH*0.5-0.034)))
			b.scanGlow.addRotBox(barP.x, barP.y, barP.z, monW-0.08, 0.014, 0.004, pitch, yaw, 0)
		}
	}
}

// addOperatorConsole places a side-mounted security operator keypad/trackball console.
func (b *mxrysBuilder) addOperatorConsole(cx, baseY, cz, facingSign float64) {
	// Pedestal post & base plate.
	b.darkMetal.addBox(cx, baseY+0.02, cz, 0.34, 0.04, 0.30)
	b.steel.addCylinder(
		mxrysV3{cx, baseY + 0.04, cz},
		mxrysV3{cx, baseY + 0.86, cz},
		0.032, 0.032, 12, true, true,
	)
	// Angled keyboard deck.
	deckY := baseY + 0.88
	tilt := 0.20 * facingSign
	b.housing.addRotBox(cx, deckY, cz, 0.50, 0.07, 0.32, tilt, 0, 0)
	// Recessed dark keypad grid.
	b.darkMetal.addRotBox(cx-0.06, deckY+0.04, cz, 0.28, 0.016, 0.18, tilt, 0, 0)
	// Trackball & status indicator strip.
	b.steel.addDome(cx+0.14, deckY+0.04, cz+facingSign*0.02, 0.026, 0.022, 0.026, 4, 12)
	b.scanGlow.addRotBox(cx-0.06, deckY+0.042, cz-facingSign*0.11, 0.24, 0.010, 0.022, tilt, 0, 0)
	// Console E-stop button.
	b.addEStop(cx+0.18, deckY+0.038, cz-facingSign*0.08, mxrysV3{0, 1, 0})
}

// -----------------------------------------------------------------------------
// Style 1: Airport TSA Conveyor-Belt X-Ray Tunnel
// -----------------------------------------------------------------------------

func (b *mxrysBuilder) buildAirport(opts mxrysOptions) {
	// Canonical dimensions before final axis-fit scaling:
	// Length = 4.20m (X: -2.10..+2.10), Width = 1.35m (Z: -0.675..+0.675), Height = 1.85m (Y: 0..1.85).
	beltY := 0.74
	beltW := 0.68
	tunnelLen := 1.86
	tunnelW := 1.06
	tunnelBaseY := 0.14
	tunnelTopY := 1.48
	apertureH := 0.56
	apertureW := 0.74

	// 1. Central lead-lined tunnel housing (base pedestal + side walls + thick shielded roof).
	// Heavy lower generator/drive chassis under the conveyor belt.
	b.housing.addBox(0, (tunnelBaseY+beltY-0.06)*0.5, 0, tunnelLen, (beltY-0.06)-tunnelBaseY, tunnelW)
	// Four lockable caster / leveling legs under tunnel chassis.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (tunnelLen*0.5 - 0.18)
			lz := sz * (tunnelW*0.5 - 0.14)
			b.steel.addCylinder(mxrysV3{lx, 0.035, lz}, mxrysV3{lx, tunnelBaseY + 0.02, lz}, 0.036, 0.036, 12, true, true)
			b.rubber.addCylinder(mxrysV3{lx, 0.0, lz}, mxrysV3{lx, 0.038, lz}, 0.052, 0.048, 12, true, true)
		}
	}

	// Left and right shielded side walls flanking the baggage aperture.
	sideWallT := (tunnelW - apertureW) * 0.5
	wallBot := beltY - 0.06
	wallTop := beltY + apertureH
	for _, s := range []float64{-1, 1} {
		wz := s * (apertureW*0.5 + sideWallT*0.5)
		b.housing.addBox(0, (wallBot+wallTop)*0.5, wz, tunnelLen, wallTop-wallBot, sideWallT)
	}

	// Thick top X-ray detector arch & sloped crown shroud.
	roofH := tunnelTopY - wallTop
	b.housing.addBox(0, wallTop+roofH*0.5, 0, tunnelLen, roofH, tunnelW)
	b.housing.addBox(0, tunnelTopY+0.03, 0, tunnelLen*0.82, 0.06, tunnelW*0.86)

	// Side ventilation louvers, service access hatches, and yellow/black hazard trim stripes.
	for _, s := range []float64{-1, 1} {
		sz := s * (tunnelW*0.5 + 0.008)
		// Hazard stripe along upper fascia.
		b.accent.addBox(0, tunnelTopY-0.09, sz, tunnelLen*0.94, 0.065, 0.014)
		// Lower recessed service hatch door.
		b.darkMetal.addBox(0, 0.44, sz, 0.72, 0.40, 0.012)
		b.steel.addBox(0.28, 0.44, sz+s*0.012, 0.025, 0.10, 0.018)
		// Ventilation louver slats.
		for v := 0; v < 5; v++ {
			vy := 0.28 + float64(v)*0.055
			b.darkMetal.addBox(-0.62, vy, sz+s*0.005, 0.34, 0.022, 0.014)
		}
	}

	// Portal collar frames at both ends of tunnel (infeed -X and outfeed +X).
	for _, sx := range []float64{-1, 1} {
		px := sx * (tunnelLen*0.5 + 0.02)
		b.darkMetal.addBox(px, wallTop+0.03, 0, 0.05, 0.06, apertureW+0.12)
		for _, sz := range []float64{-1, 1} {
			b.darkMetal.addBox(px, (wallBot+wallTop)*0.5, sz*(apertureW*0.5+0.03), 0.05, wallTop-wallBot, 0.06)
		}
		// Status illumination bar inside portal lintel.
		b.scanGlow.addBox(sx*(tunnelLen*0.5-0.02), wallTop-0.015, 0, 0.03, 0.02, apertureW*0.76)
		// Red radiation warning beacon on top corners of portal roof.
		b.addWarningBeacon(sx*(tunnelLen*0.5-0.14), tunnelTopY, 0, 0.052, 0.12)
		// Red mushroom E-stop button on yellow collar at each portal side.
		b.addEStop(sx*(tunnelLen*0.5+0.015), beltY+0.26, tunnelW*0.5-0.09, mxrysV3{sx, 0, 0})
	}

	// 2. Motorized ribbed rubber conveyor belt running through the tunnel & drive bed.
	beltLen := tunnelLen + 0.64
	b.rubber.addBox(0, beltY-0.025, 0, beltLen, 0.05, beltW)
	// Ribbed grip cleats across conveyor belt surface.
	cleatCount := 18
	for i := 0; i < cleatCount; i++ {
		cx := -beltLen*0.48 + (float64(i)+0.5)*(beltLen*0.96/float64(cleatCount))
		b.darkMetal.addBox(cx, beltY+0.003, 0, 0.012, 0.006, beltW*0.92)
	}
	// Stainless steel belt side guide rails & end drive drums.
	for _, s := range []float64{-1, 1} {
		b.steel.addBox(0, beltY-0.01, s*(beltW*0.5+0.02), beltLen, 0.075, 0.032)
	}
	for _, sx := range []float64{-1, 1} {
		dx := sx * (beltLen * 0.5)
		b.steel.addCylinder(mxrysV3{dx, beltY - 0.025, -beltW * 0.5}, mxrysV3{dx, beltY - 0.025, beltW * 0.5}, 0.034, 0.034, 14, true, true)
	}

	// 3. Infeed (-X) and Outfeed (+X) stainless steel roller table extensions.
	rollerR := 0.022
	b.addRollerTable(-2.10, -beltLen*0.5-0.02, beltY-0.02, beltW+0.06, rollerR, false)
	b.addRollerTable(beltLen*0.5+0.02, 2.10, beltY-0.02, beltW+0.06, rollerR, false)

	// 4. Segmented hanging lead-vinyl radiation curtain strips at both portals.
	trayPartZ := 0.0
	partAmt := 0.0
	if opts.Trays > 0 {
		partAmt = 0.65
	}
	b.addCurtainRow(-tunnelLen*0.5-0.01, wallTop-0.02, beltY+0.015, -apertureW*0.48, apertureW*0.48, 9, 0.008, trayPartZ, partAmt)
	b.addCurtainRow(tunnelLen*0.5+0.01, wallTop-0.02, beltY+0.015, -apertureW*0.48, apertureW*0.48, 9, 0.008, trayPartZ, partAmt*0.5)

	// 5. Plastic security trays & baggage items placed along roller tables and belt.
	if opts.Trays > 0 {
		traySlots := []float64{-1.68, -1.04, 1.08, 1.66, -1.36, 1.38}
		for i := 0; i < opts.Trays && i < len(traySlots); i++ {
			tx := traySlots[i] + b.rng.rangeF(-0.04, 0.04)
			tz := b.rng.rangeF(-0.04, 0.04)
			b.addSecurityTrayWithBag(tx, beltY+0.002, tz, i+int(opts.Seed&3))
		}
	}

	// 6. Articulated dual monitor arm on tunnel roof & side operator console.
	b.addDualMonitorArm(0.26, tunnelTopY+0.04, tunnelW*0.30, 1.0, false)
	b.addOperatorConsole(0.32, 0.0, tunnelW*0.5+0.26, 1.0)
}

// -----------------------------------------------------------------------------
// Style 2: Heavy Industrial Cargo-Pallet Security Scanner Arch
// -----------------------------------------------------------------------------

func (b *mxrysBuilder) buildCargo(opts mxrysOptions) {
	// Canonical dimensions: Length = 5.60m (X), Width = 2.40m (Z), Height = 2.85m (Y).
	deckY := 0.52
	beltW := 1.48
	archLen := 2.30
	archW := 2.28
	apertureW := 1.62
	apertureTopY := 2.18
	archTopY := 2.66

	// 1. Massive reinforced structural steel portal arch & radiation shielding walls.
	sideW := (archW - apertureW) * 0.5
	for _, s := range []float64{-1, 1} {
		wz := s * (apertureW*0.5 + sideW*0.5)
		// Main shielded vertical side tower.
		b.housing.addBox(0, archTopY*0.5, wz, archLen, archTopY, sideW)
		// Heavy base anchor plinth.
		b.darkMetal.addBox(0, 0.08, wz, archLen+0.18, 0.16, sideW+0.12)
		// External steel reinforcement ribs (3 per side).
		for _, rx := range []float64{-0.92, 0.0, 0.92} {
			b.darkMetal.addBox(rx, archTopY*0.5, s*(archW*0.5+0.03), 0.12, archTopY-0.20, 0.06)
		}
		// High-visibility hazard bumper strip along lower side.
		b.accent.addBox(0, 0.24, s*(archW*0.5+0.035), archLen+0.04, 0.16, 0.05)
	}

	// Heavy overhead X-ray source bridge & cooling housing.
	bridgeH := archTopY - apertureTopY
	b.housing.addBox(0, apertureTopY+bridgeH*0.5, 0, archLen, bridgeH, archW)
	// Top cooling heat-sink unit & generator hood.
	b.darkMetal.addBox(0, archTopY+0.07, 0, archLen*0.76, 0.14, archW*0.64)
	for i := -4; i <= 4; i++ {
		b.steel.addBox(float64(i)*0.18, archTopY+0.15, 0, 0.025, 0.04, archW*0.58)
	}

	// Side X-ray generator & HVAC cooling cabinet mounted on -Z flank.
	b.housing.addBox(-0.18, 1.05, -(archW*0.5 + 0.16), 1.30, 1.65, 0.28)
	for _, fx := range []float64{-0.52, 0.14} {
		b.darkMetal.addCylinder(
			mxrysV3{fx, 1.42, -(archW*0.5 + 0.28)},
			mxrysV3{fx, 1.42, -(archW*0.5 + 0.32)},
			0.22, 0.22, 16, true, true,
		)
		b.steel.addCylinder(
			mxrysV3{fx, 1.42, -(archW*0.5 + 0.31)},
			mxrysV3{fx, 1.42, -(archW*0.5 + 0.33)},
			0.07, 0.07, 12, true, true,
		)
	}

	// Portal lintel hazard bars, red radiation beacons, safety bollards, and E-stops.
	for _, sx := range []float64{-1, 1} {
		px := sx * (archLen*0.5 + 0.03)
		b.accent.addBox(px, apertureTopY+0.06, 0, 0.07, 0.12, apertureW+0.24)
		b.scanGlow.addBox(sx*(archLen*0.5-0.02), apertureTopY-0.02, 0, 0.04, 0.03, apertureW*0.82)
		// Dual overhead red radiation warning beacons.
		b.addWarningBeacon(sx*(archLen*0.5-0.18), archTopY, -0.58, 0.068, 0.16)
		b.addWarningBeacon(sx*(archLen*0.5-0.18), archTopY, +0.58, 0.068, 0.16)
		// Corner industrial E-stop pushbuttons.
		b.addEStop(sx*(archLen*0.5+0.015), 1.18, apertureW*0.5+sideW*0.48, mxrysV3{sx, 0, 0})
		// Heavy yellow steel crash bollards guarding roller table flanks.
		for _, sz := range []float64{-1, 1} {
			bx := sx * 2.58
			bz := sz * (beltW*0.5 + 0.22)
			b.accent.addCylinder(mxrysV3{bx, 0.02, bz}, mxrysV3{bx, 0.78, bz}, 0.055, 0.055, 12, true, true)
			b.darkMetal.addCylinder(mxrysV3{bx, 0.0, bz}, mxrysV3{bx, 0.04, bz}, 0.095, 0.095, 12, true, true)
		}
	}

	// 2. Heavy-duty motorized freight conveyor bed & reinforced roller extensions.
	beltLen := archLen + 0.80
	b.darkMetal.addBox(0, deckY*0.5, 0, beltLen, deckY-0.06, beltW+0.12)
	b.rubber.addBox(0, deckY-0.03, 0, beltLen, 0.06, beltW)
	for i := 0; i < 16; i++ {
		cx := -beltLen*0.48 + (float64(i)+0.5)*(beltLen*0.96/16.0)
		b.steel.addBox(cx, deckY+0.004, 0, 0.024, 0.008, beltW*0.94)
	}
	b.addRollerTable(-2.80, -beltLen*0.5-0.02, deckY-0.02, beltW+0.10, 0.036, true)
	b.addRollerTable(beltLen*0.5+0.02, 2.80, deckY-0.02, beltW+0.10, 0.036, true)

	// 3. Tall heavy-duty segmented lead-vinyl curtain strips at both cargo portals.
	partAmt := 0.0
	if opts.Trays > 0 {
		partAmt = 0.55
	}
	b.addCurtainRow(-archLen*0.5-0.02, apertureTopY-0.03, deckY+0.03, -apertureW*0.48, apertureW*0.48, 12, 0.012, 0.0, partAmt)
	b.addCurtainRow(archLen*0.5+0.02, apertureTopY-0.03, deckY+0.03, -apertureW*0.48, apertureW*0.48, 12, 0.012, 0.0, partAmt*0.4)

	// 4. Euro-pallets & strapped cargo crates on roller bed (controlled by -trays).
	if opts.Trays > 0 {
		palletX := []float64{-2.10, 2.10, -1.35, 1.35, -2.45, 2.45}
		for i := 0; i < opts.Trays && i < len(palletX); i++ {
			px := palletX[i] + b.rng.rangeF(-0.04, 0.04)
			pz := b.rng.rangeF(-0.06, 0.06)
			// Wooden/composite pallet base slats.
			b.tray.addBox(px, deckY+0.05, pz, 0.86, 0.09, 0.96)
			// Cargo crate on pallet with dark steel strapping bands.
			crateH := 0.56 + b.rng.rangeF(0.0, 0.28)
			b.tray.addBox(px, deckY+0.095+crateH*0.5, pz, 0.78, crateH, 0.86)
			for _, bandZ := range []float64{-0.24, 0.24} {
				b.darkMetal.addBox(px, deckY+0.095+crateH*0.5, pz+bandZ, 0.80, crateH+0.012, 0.028)
			}
		}
	}

	// 5. Industrial operator kiosk & articulated dual-monitor arm on +Z flank.
	b.addDualMonitorArm(0.36, 1.42, archW*0.5+0.02, 1.0, false)
	b.addOperatorConsole(0.42, 0.0, archW*0.5+0.34, 1.0)
}

// -----------------------------------------------------------------------------
// Style 3: Sci-Fi Bio-Contraband Walk-Through Full-Body Millimeter-Wave Scanner
// -----------------------------------------------------------------------------

func (b *mxrysBuilder) buildFullBody(opts mxrysOptions) {
	// Canonical dimensions: Length = 2.20m (X), Width = 1.95m (Z), Height = 2.45m (Y).
	// Walk-through cylindrical booth centered at (-0.28, 0, 0), flanked by operator console & mini tray chute at +X.
	cx := -0.26
	cz := 0.0
	outerR := 0.84
	innerR := 0.72
	floorH := 0.14
	canopyBaseY := 2.14
	canopyTopY := 2.38

	// 1. Raised circular floor platform with entry/exit ramps and glowing footprint markers.
	b.housing.addCylinder(mxrysV3{cx, 0.0, cz}, mxrysV3{cx, floorH, cz}, outerR+0.08, outerR+0.04, 32, true, true)
	b.rubber.addCylinder(mxrysV3{cx, floorH, cz}, mxrysV3{cx, floorH + 0.016, cz}, innerR, innerR, 32, false, true)
	// Circular floor track groove for rotating millimeter-wave masts.
	b.darkMetal.addCurvedArcWall(cx, floorH+0.008, cz, innerR-0.06, innerR-0.01, 0.016, 0, 2*math.Pi, 32)
	// Entry (-Z) and Exit (+Z) sloped ramp thresholds.
	for _, s := range []float64{-1, 1} {
		b.darkMetal.addRotBox(cx, floorH*0.42, cz+s*(outerR+0.12), 0.78, 0.05, 0.24, -s*0.36, 0, 0)
	}
	// Illuminated footprint alignment pads on booth deck.
	for _, sx := range []float64{-0.16, 0.16} {
		b.scanGlow.addBox(cx+sx, floorH+0.022, cz, 0.12, 0.008, 0.28)
	}

	// 2. Twin curved millimeter-wave radome walls on -X and +X sides (leaving -Z / +Z walk-through portals open).
	wallH := canopyBaseY - floorH
	// Left curved radome shell (-X quadrant).
	b.curtain.addCurvedArcWall(cx, floorH, cz, innerR+0.03, outerR-0.02, wallH, math.Pi*0.68, math.Pi*1.32, 18)
	// Right curved radome shell (+X quadrant).
	b.curtain.addCurvedArcWall(cx, floorH, cz, innerR+0.03, outerR-0.02, wallH, -math.Pi*0.32, math.Pi*0.32, 18)

	// Four structural vertical titanium/composite portal pillars framing the walk-through openings.
	pillarAngles := []float64{math.Pi * 0.32, math.Pi * 0.68, math.Pi * 1.32, math.Pi * 1.68}
	for _, ang := range pillarAngles {
		px := cx + outerR*math.Cos(ang)
		pz := cz + outerR*math.Sin(ang)
		b.housing.addCylinder(mxrysV3{px, floorH, pz}, mxrysV3{px, canopyBaseY, pz}, 0.065, 0.065, 14, true, true)
		b.accent.addCylinder(mxrysV3{px, floorH + 0.15, pz}, mxrysV3{px, canopyBaseY - 0.15, pz}, 0.072, 0.072, 14, true, true)
	}

	// 3. Overhead circular ring-drive canopy & sensor crown.
	b.housing.addCylinder(mxrysV3{cx, canopyBaseY, cz}, mxrysV3{cx, canopyTopY, cz}, outerR+0.08, outerR+0.02, 32, true, true)
	b.accent.addCurvedArcWall(cx, canopyBaseY+0.04, cz, outerR+0.04, outerR+0.10, 0.07, 0, 2*math.Pi, 32)
	// Glowing overhead status ring inside canopy ceiling.
	b.scanGlow.addCurvedArcWall(cx, canopyBaseY-0.02, cz, innerR-0.10, innerR-0.04, 0.025, 0, 2*math.Pi, 28)

	// 4. Dual rotating internal vertical millimeter-wave transceiver masts (angle varied by seed).
	mastAngle := b.rng.rangeF(-0.35, 0.35)
	for _, offset := range []float64{0, math.Pi} {
		ang := mastAngle + offset
		mx := cx + (innerR-0.04)*math.Cos(ang)
		mz := cz + (innerR-0.04)*math.Sin(ang)
		b.darkMetal.addCylinder(mxrysV3{mx, floorH + 0.02, mz}, mxrysV3{mx, canopyBaseY - 0.02, mz}, 0.036, 0.036, 12, true, true)
		// Glowing vertical millimeter-wave scan emitter strip facing booth center.
		inX := cx + (innerR-0.075)*math.Cos(ang)
		inZ := cz + (innerR-0.075)*math.Sin(ang)
		b.scanGlow.addRotBox(inX, floorH+wallH*0.5, inZ, 0.018, wallH*0.86, 0.024, 0, -ang, 0)
	}

	// Red radiation / active-scan beacons on top of canopy & E-stops on entry/exit pillars.
	b.addWarningBeacon(cx, canopyTopY, cz+outerR*0.58, 0.048, 0.11)
	b.addWarningBeacon(cx, canopyTopY, cz-outerR*0.58, 0.048, 0.11)
	b.addEStop(cx+outerR*math.Cos(math.Pi*0.32), 1.18, cz+outerR*math.Sin(math.Pi*0.32)+0.06, mxrysV3{0, 0, 1})
	b.addEStop(cx+outerR*math.Cos(math.Pi*1.68), 1.18, cz+outerR*math.Sin(math.Pi*1.68)-0.06, mxrysV3{0, 0, -1})

	// 5. Side compact hand-luggage tray chute + mini lead curtain & operator console pod on +X side.
	chuteX := 0.86
	chuteY := 0.78
	b.housing.addBox(chuteX, chuteY*0.5, -0.34, 0.62, chuteY, 0.64)
	b.rubber.addBox(chuteX, chuteY+0.015, -0.34, 0.58, 0.03, 0.54)
	// Mini arch & lead-vinyl curtain strips over personal-item chute.
	b.housing.addBox(chuteX, chuteY+0.28, -0.34, 0.34, 0.42, 0.62)
	b.addCurtainRow(chuteX+0.18, chuteY+0.36, chuteY+0.04, -0.58, -0.10, 5, 0.006, -0.34, 0.3)

	// Security trays placed on/beside the personal-item chute (controlled by -trays).
	if opts.Trays > 0 {
		b.addSecurityTrayWithBag(chuteX, chuteY+0.03, -0.34, int(opts.Seed&3))
		for i := 1; i < opts.Trays && i < 4; i++ {
			b.tray.addTaperedTray(chuteX+0.04, 0.01+float64(i-1)*0.045, 0.68, 0.46, 0.36, 0.10, 0.010)
		}
	}

	// Articulated dual-monitor bio-scan operator console beside the exit.
	b.addOperatorConsole(chuteX+0.02, 0.0, 0.32, 1.0)
	b.addDualMonitorArm(chuteX-0.08, 0.90, 0.24, 1.0, true)
}

// -----------------------------------------------------------------------------
// Scene Assembly, Scaling, Grounding, and GLB Export
// -----------------------------------------------------------------------------

func mxrysBuildScene(opts mxrysOptions) (*scenemodel.Built, mxrysReport, error) {
	opts = mxrysResolveOptions(opts)
	rng := mxrysNewRNG(opts.Seed)
	b := &mxrysBuilder{rng: rng}

	switch opts.Style {
	case "cargo":
		b.buildCargo(opts)
	case "fullbody":
		b.buildFullBody(opts)
	default:
		b.buildAirport(opts)
	}

	// Compute raw bounds across all submeshes so we can ground at y=0, center X/Z, and match requested dimensions.
	subs := b.allSubmeshes()
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range subs {
		for _, v := range s.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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

	rawSizeX := rawMax[0] - rawMin[0]
	rawSizeY := rawMax[1] - rawMin[1]
	rawSizeZ := rawMax[2] - rawMin[2]
	if rawSizeX < 1e-6 {
		rawSizeX = 1
	}
	if rawSizeY < 1e-6 {
		rawSizeY = 1
	}
	if rawSizeZ < 1e-6 {
		rawSizeZ = 1
	}

	scaleX := opts.Length / rawSizeX
	scaleY := opts.Height / rawSizeY
	scaleZ := opts.Width / rawSizeZ
	midX := (rawMin[0] + rawMax[0]) * 0.5
	midZ := (rawMin[2] + rawMax[2]) * 0.5

	invSX := 1.0 / scaleX
	invSY := 1.0 / scaleY
	invSZ := 1.0 / scaleZ

	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - midX) * scaleX),
				Y: float32((float64(p.Y) - rawMin[1]) * scaleY),
				Z: float32((float64(p.Z) - midZ) * scaleZ),
			}
			n := s.normals[i]
			nn := mxrysNorm(mxrysV3{
				float64(n.X) * invSX,
				float64(n.Y) * invSY,
				float64(n.Z) * invSZ,
			})
			s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}

	pal := mxrysMaterialsForPreset(opts.Material, opts.Lit)
	type mxrysSlot struct {
		sub *mxrysSubmesh
		mat scenemodel.Material
	}
	slots := []mxrysSlot{
		{&b.housing, pal.housing},
		{&b.accent, pal.accent},
		{&b.steel, pal.steel},
		{&b.darkMetal, pal.darkMetal},
		{&b.rubber, pal.rubber},
		{&b.curtain, pal.curtain},
		{&b.tray, pal.tray},
		{&b.estopRed, pal.estopRed},
		{&b.xrayScreen, pal.xrayScreen},
		{&b.xrayOrganic, pal.xrayOrganic},
		{&b.beaconRed, pal.beaconRed},
		{&b.scanGlow, pal.scanGlow},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	nodeName := "xrayscanner_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mxrysReport{}, fmt.Errorf("gen mesh xrayscanner: build scene graph: %w", err)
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

	rep := mxrysReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Length:      opts.Length,
		Width:       opts.Width,
		Height:      opts.Height,
		Trays:       opts.Trays,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mxrysCleanVec3(bMin),
		BoundsMax:   mxrysCleanVec3(bMax),
	}
	return built, rep, nil
}

func mxrysWriteGLB(outPath string, opts mxrysOptions) (mxrysReport, error) {
	built, rep, err := mxrysBuildScene(opts)
	if err != nil {
		return mxrysReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mxrysReport{}, fmt.Errorf("gen mesh xrayscanner: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mxrysReport{}, fmt.Errorf("gen mesh xrayscanner: mkdir: %w", err)
	}
	if err := mxrysWriteFileAtomic(outPath, glbBytes); err != nil {
		return mxrysReport{}, fmt.Errorf("gen mesh xrayscanner: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mxrysWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshxrayscanner-*.tmp")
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
