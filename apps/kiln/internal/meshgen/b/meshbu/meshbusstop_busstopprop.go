package meshbu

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
	mbsspStyleModern = "modern"
	mbsspStyleRural  = "rural"
	mbsspStyleCyber  = "cyber"

	mbsspMatCity      = "city"
	mbsspMatTimber    = "timber"
	mbsspMatNeon      = "neon"
	mbsspMatWeathered = "weathered"
	mbsspMatStainless = "stainless"

	mbsspDefaultStyle  = mbsspStyleModern
	mbsspDefaultWidth  = 3.8
	mbsspDefaultDepth  = 1.85
	mbsspDefaultHeight = 2.55
	mbsspDefaultLit    = true
	mbsspDefaultSeed   = int64(1)
	mbsspMaxDim        = 100.0
)

// mbsspCommand builds the arched-modern, timber-rural and cyber styles of kiln gen mesh busstop, the models kiln gen mesh busstopprop made before it was merged into busstop.
var mbsspCommand = &clikit.Command{
	Name:   "meshbusstop",
	Define: mbsspDefine,
}

type mbsspOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Material string
	Lit      bool
	Seed     int64
}

type mbsspReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbsspResult struct {
	clikit.Result
	mbsspReport
}

func mbsspDefaultMaterialForStyle(style string) string {
	switch style {
	case mbsspStyleRural:
		return mbsspMatTimber
	case mbsspStyleCyber:
		return mbsspMatNeon
	default:
		return mbsspMatCity
	}
}

func mbsspValidMaterial(mat string) bool {
	switch mat {
	case mbsspMatCity, mbsspMatTimber, mbsspMatNeon, mbsspMatWeathered, mbsspMatStainless:
		return true
	default:
		return false
	}
}

func mbsspDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbsspDefaultStyle, "bus stop shelter `style`: modern, rural, or cyber")
	fs.Float64Var(&width, "width", mbsspDefaultWidth, "overall shelter bay `width` in meters (> 0, <= 100)")
	fs.Float64Var(&depth, "depth", mbsspDefaultDepth, "overall cantilevered canopy `depth` in meters (> 0, <= 100)")
	fs.Float64Var(&height, "height", mbsspDefaultHeight, "overall shelter canopy `height` in meters (> 0, <= 100)")
	fs.StringVar(&material, "material", "", "material `preset`: city, timber, neon, weathered, or stainless (empty uses style default)")
	fs.BoolVar(&lit, "lit", mbsspDefaultLit, "illuminate backlit advertising lightbox, route-map display, canopy downlights, and signpost beacon")
	fs.Int64Var(&seed, "seed", mbsspDefaultSeed, "deterministic PRNG `seed` for structural and street-furniture variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh busstop takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh busstop needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mbsspStyleModern, mbsspStyleRural, mbsspStyleCyber:
		default:
			return clikit.Usagef("-style must be modern, rural, or cyber, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 || width > mbsspMaxDim {
			return clikit.Usagef("-width must be finite and in (0, %.0f], got %v", mbsspMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 || depth > mbsspMaxDim {
			return clikit.Usagef("-depth must be finite and in (0, %.0f], got %v", mbsspMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 || height > mbsspMaxDim {
			return clikit.Usagef("-height must be finite and in (0, %.0f], got %v", mbsspMaxDim, height)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mbsspDefaultMaterialForStyle(style)
		} else if !mbsspValidMaterial(material) {
			return clikit.Usagef("-material must be city, timber, neon, weathered, or stainless, got %q", material)
		}

		opts := mbsspOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mbsspWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbsspResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbusstop"},
			mbsspReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, lit=%t, width=%.2f, depth=%.2f, height=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Lit, rep.Width, rep.Depth, rep.Height,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Vector math & deterministic PRNG ---

type mbsspVec3 struct {
	x, y, z float64
}

func mbsspAdd(a, b mbsspVec3) mbsspVec3           { return mbsspVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mbsspSub(a, b mbsspVec3) mbsspVec3           { return mbsspVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mbsspScale(v mbsspVec3, s float64) mbsspVec3 { return mbsspVec3{v.x * s, v.y * s, v.z * s} }
func mbsspDot(a, b mbsspVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mbsspCross(a, b mbsspVec3) mbsspVec3 {
	return mbsspVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mbsspLen(v mbsspVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mbsspNorm(v mbsspVec3) mbsspVec3 {
	l := mbsspLen(v)
	if l < 1e-12 {
		return mbsspVec3{0, 1, 0}
	}
	return mbsspVec3{v.x / l, v.y / l, v.z / l}
}

func mbsspLerp(a, b mbsspVec3, t float64) mbsspVec3 {
	return mbsspVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

type mbsspRNG struct {
	state uint64
}

func mbsspNewRNG(seed int64) *mbsspRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xd1b54a32d192ed03
	}
	return &mbsspRNG{state: s}
}

func (r *mbsspRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbsspRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mbsspRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mbsspRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// --- Submesh & Geometry Primitives ---

type mbsspSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mbsspSubmesh) addVert(p, n mbsspVec3, u, v float64) uint32 {
	nn := mbsspNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mbsspSubmesh) addTriIdx(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mbsspSubmesh) addQuadFlat(p0, p1, p2, p3 mbsspVec3, uScale, vScale float64) {
	n := mbsspNorm(mbsspCross(mbsspSub(p1, p0), mbsspSub(p3, p0)))
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, uScale, 0)
	i2 := s.addVert(p2, n, uScale, vScale)
	i3 := s.addVert(p3, n, 0, vScale)
	s.addTriIdx(i0, i1, i2)
	s.addTriIdx(i0, i2, i3)
}

func (s *mbsspSubmesh) addBox(c mbsspVec3, sx, sy, sz float64) {
	s.addOrientedBox(c, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, sx, sy, sz)
}

func (s *mbsspSubmesh) addOrientedBox(c, ax, ay, az mbsspVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) mbsspVec3 {
		return mbsspAdd(c, mbsspAdd(mbsspScale(ax, lx), mbsspAdd(mbsspScale(ay, ly), mbsspScale(az, lz))))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	// +Z front
	s.addQuadFlat(p001, p101, p111, p011, sx, sy)
	// -Z back
	s.addQuadFlat(p100, p000, p010, p110, sx, sy)
	// +X right
	s.addQuadFlat(p101, p100, p110, p111, sz, sy)
	// -X left
	s.addQuadFlat(p000, p001, p011, p010, sz, sy)
	// +Y top
	s.addQuadFlat(p011, p111, p110, p010, sx, sz)
	// -Y bottom
	s.addQuadFlat(p000, p100, p101, p001, sx, sz)
}

// addBeam appends a rectangular beam from p0 to p1 with cross-section (w, h).
func (s *mbsspSubmesh) addBeam(p0, p1 mbsspVec3, w, h float64) {
	axis := mbsspSub(p1, p0)
	length := mbsspLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mbsspScale(axis, 1.0/length)
	up := mbsspVec3{0, 1, 0}
	if math.Abs(mbsspDot(dir, up)) > 0.92 {
		up = mbsspVec3{0, 0, 1}
	}
	ax := mbsspNorm(mbsspCross(up, dir))
	ay := mbsspNorm(mbsspCross(dir, ax))
	mid := mbsspLerp(p0, p1, 0.5)
	s.addOrientedBox(mid, ax, ay, dir, w, h, length)
}

// addBeveledBox appends a chamfered box centered at c with size (sx, sy, sz) and bevel bev.
func (s *mbsspSubmesh) addBeveledBox(c, ax, ay, az mbsspVec3, sx, sy, sz, bev float64) {
	maxB := math.Min(sx, math.Min(sy, sz)) * 0.35
	if bev <= 1e-6 {
		s.addOrientedBox(c, ax, ay, az, sx, sy, sz)
		return
	}
	if bev > maxB {
		bev = maxB
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iy, iz := hx-bev, hy-bev, hz-bev

	pt := func(lx, ly, lz float64) mbsspVec3 {
		return mbsspAdd(c, mbsspAdd(mbsspScale(ax, lx), mbsspAdd(mbsspScale(ay, ly), mbsspScale(az, lz))))
	}

	type mbsspLayer struct {
		y  float64
		rx float64
		rz float64
	}
	layers := []mbsspLayer{
		{-hy, ix, iz},
		{-iy, hx, hz},
		{iy, hx, hz},
		{hy, ix, iz},
	}

	ringPts := func(l mbsspLayer) [8]mbsspVec3 {
		bx := math.Min(bev, l.rx*0.35)
		bz := math.Min(bev, l.rz*0.35)
		return [8]mbsspVec3{
			pt(-l.rx+bx, l.y, l.rz),
			pt(l.rx-bx, l.y, l.rz),
			pt(l.rx, l.y, l.rz-bz),
			pt(l.rx, l.y, -l.rz+bz),
			pt(l.rx-bx, l.y, -l.rz),
			pt(-l.rx+bx, l.y, -l.rz),
			pt(-l.rx, l.y, -l.rz+bz),
			pt(-l.rx, l.y, l.rz-bz),
		}
	}

	var rings [4][8]mbsspVec3
	for i, l := range layers {
		rings[i] = ringPts(l)
	}

	for li := 0; li < 3; li++ {
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			s.addQuadFlat(rings[li][k], rings[li][kn], rings[li+1][kn], rings[li+1][k], 1, 1)
		}
	}

	// Top cap (+Y)
	topC := pt(0, hy, 0)
	topN := mbsspNorm(ay)
	tcIdx := s.addVert(topC, topN, 0.5, 0.5)
	var topIdx [8]uint32
	for k := 0; k < 8; k++ {
		topIdx[k] = s.addVert(rings[3][k], topN, float64(k)/8.0, 1.0)
	}
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		s.addTriIdx(tcIdx, topIdx[k], topIdx[kn])
	}

	// Bottom cap (-Y)
	botC := pt(0, -hy, 0)
	botN := mbsspScale(topN, -1)
	bcIdx := s.addVert(botC, botN, 0.5, 0.5)
	var botIdx [8]uint32
	for k := 0; k < 8; k++ {
		botIdx[k] = s.addVert(rings[0][k], botN, float64(k)/8.0, 0.0)
	}
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		s.addTriIdx(bcIdx, botIdx[kn], botIdx[k])
	}
}

// addCylinder appends a smooth cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func (s *mbsspSubmesh) addCylinder(p0, p1 mbsspVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	axis := mbsspSub(p1, p0)
	length := mbsspLen(axis)
	if length < 1e-7 {
		return
	}
	dir := mbsspScale(axis, 1.0/length)
	up := mbsspVec3{0, 1, 0}
	if math.Abs(mbsspDot(dir, up)) > 0.92 {
		up = mbsspVec3{1, 0, 0}
	}
	uAxis := mbsspNorm(mbsspCross(up, dir))
	vAxis := mbsspNorm(mbsspCross(dir, uAxis))

	dr := r0 - r1
	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbsspAdd(mbsspScale(uAxis, ca), mbsspScale(vAxis, sa))
		n := mbsspNorm(mbsspAdd(mbsspScale(radial, length), mbsspScale(dir, dr)))
		q0 := mbsspAdd(p0, mbsspScale(radial, r0))
		q1 := mbsspAdd(p1, mbsspScale(radial, r1))
		s.addVert(q0, n, t, 0)
		s.addVert(q1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.addTriIdx(a, c, d)
		s.addTriIdx(a, d, b)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mbsspScale(dir, -1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbsspAdd(mbsspScale(uAxis, ca), mbsspScale(vAxis, sa))
			s.addVert(mbsspAdd(p0, mbsspScale(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTriIdx(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbsspAdd(mbsspScale(uAxis, ca), mbsspScale(vAxis, sa))
			s.addVert(mbsspAdd(p1, mbsspScale(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTriIdx(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addArchSlab sweeps a thick curved canopy slab along X from x0 to x1, following YZ profile points.
func (s *mbsspSubmesh) addArchSlab(x0, x1 float64, pts []mbsspVec3, thickness float64) {
	if len(pts) < 2 {
		return
	}
	n := len(pts)
	top := make([]mbsspVec3, n)
	bot := make([]mbsspVec3, n)
	halfT := thickness * 0.5
	for i := 0; i < n; i++ {
		var tang mbsspVec3
		if i == 0 {
			tang = mbsspSub(pts[1], pts[0])
		} else if i == n-1 {
			tang = mbsspSub(pts[n-1], pts[n-2])
		} else {
			tang = mbsspSub(pts[i+1], pts[i-1])
		}
		// Tangent lies in YZ plane; outward up normal is cross((1,0,0), tang) or cross(tang, (1,0,0)).
		up := mbsspNorm(mbsspCross(mbsspVec3{1, 0, 0}, tang))
		if up.y < 0 {
			up = mbsspScale(up, -1)
		}
		top[i] = mbsspAdd(pts[i], mbsspScale(up, halfT))
		bot[i] = mbsspAdd(pts[i], mbsspScale(up, -halfT))
	}

	wSpan := x1 - x0
	for i := 0; i < n-1; i++ {
		t0L := mbsspVec3{x0, top[i].y, top[i].z}
		t0R := mbsspVec3{x1, top[i].y, top[i].z}
		t1R := mbsspVec3{x1, top[i+1].y, top[i+1].z}
		t1L := mbsspVec3{x0, top[i+1].y, top[i+1].z}

		b0L := mbsspVec3{x0, bot[i].y, bot[i].z}
		b0R := mbsspVec3{x1, bot[i].y, bot[i].z}
		b1R := mbsspVec3{x1, bot[i+1].y, bot[i+1].z}
		b1L := mbsspVec3{x0, bot[i+1].y, bot[i+1].z}

		segLen := mbsspLen(mbsspSub(pts[i+1], pts[i]))
		// Top surface (+Y)
		s.addQuadFlat(t0L, t1L, t1R, t0R, segLen, wSpan)
		// Bottom surface (-Y)
		s.addQuadFlat(b0R, b0L, b1L, b1R, wSpan, segLen)
		// Left edge (-X)
		s.addQuadFlat(b0L, b1L, t1L, t0L, segLen, thickness)
		// Right edge (+X)
		s.addQuadFlat(t0R, t1R, b1R, b0R, segLen, thickness)
	}

	// Back cap (i = 0) and Front cap (i = n-1)
	s.addQuadFlat(
		mbsspVec3{x0, bot[0].y, bot[0].z},
		mbsspVec3{x0, top[0].y, top[0].z},
		mbsspVec3{x1, top[0].y, top[0].z},
		mbsspVec3{x1, bot[0].y, bot[0].z},
		thickness, wSpan,
	)
	s.addQuadFlat(
		mbsspVec3{x1, bot[n-1].y, bot[n-1].z},
		mbsspVec3{x0, bot[n-1].y, bot[n-1].z},
		mbsspVec3{x0, top[n-1].y, top[n-1].z},
		mbsspVec3{x1, top[n-1].y, top[n-1].z},
		wSpan, thickness,
	)
}

// --- Material Rig ---

type mbsspRig struct {
	frame    *mbsspSubmesh
	roof     *mbsspSubmesh
	glass    *mbsspSubmesh
	bench    *mbsspSubmesh
	metal    *mbsspSubmesh
	accent   *mbsspSubmesh
	emissive *mbsspSubmesh
}

func mbsspNewRig() *mbsspRig {
	return &mbsspRig{
		frame:    &mbsspSubmesh{},
		roof:     &mbsspSubmesh{},
		glass:    &mbsspSubmesh{},
		bench:    &mbsspSubmesh{},
		metal:    &mbsspSubmesh{},
		accent:   &mbsspSubmesh{},
		emissive: &mbsspSubmesh{},
	}
}

func (r *mbsspRig) allSubmeshes() []*mbsspSubmesh {
	return []*mbsspSubmesh{r.frame, r.roof, r.glass, r.bench, r.metal, r.accent, r.emissive}
}

// --- Style 1: Modern Curved Glass & Aluminum City Bus Shelter ---

func mbsspBuildModern(rig *mbsspRig, opts mbsspOptions, rng *mbsspRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	zBack := -d * 0.34
	zFront := d * 0.66
	halfW := w * 0.5
	bayHalfW := w * 0.44

	// Subtle sidewalk concrete/metal curb plinth pads under structure.
	padH := 0.03
	rig.metal.addBox(mbsspVec3{0, padH * 0.5, zBack}, w*0.96, padH, 0.24)

	// Vertical extruded aluminum rear columns (3 or 4 based on width).
	colCount := 3
	if w >= 4.6 {
		colCount = 4
	}
	colW := math.Max(0.075, math.Min(0.11, w*0.025))
	colD := colW * 1.15
	colH := h * 0.90

	colXs := make([]float64, colCount)
	for i := 0; i < colCount; i++ {
		t := float64(i) / float64(colCount-1)
		x := -bayHalfW + t*(2.0*bayHalfW)
		colXs[i] = x
		// Main vertical post
		rig.frame.addBeveledBox(mbsspVec3{x, colH * 0.5, zBack}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, colW, colH, colD, 0.012)
		// Bolted steel baseplate flange
		rig.metal.addBox(mbsspVec3{x, 0.025, zBack}, colW*1.9, 0.02, colD*1.9)
		for _, bx := range []float64{-colW * 0.65, colW * 0.65} {
			for _, bz := range []float64{-colD * 0.65, colD * 0.65} {
				rig.metal.addCylinder(
					mbsspVec3{x + bx, 0.035, zBack + bz},
					mbsspVec3{x + bx, 0.052, zBack + bz},
					0.01, 0.01, 6, false, true,
				)
			}
		}
	}

	// Rear horizontal aluminum rails: bottom kick rail, mid handrail, top header beam.
	railYBot := 0.16
	railYTop := colH - 0.06
	rig.frame.addBox(mbsspVec3{0, railYBot, zBack}, 2.0*bayHalfW, 0.055, colD*0.7)
	rig.frame.addBox(mbsspVec3{0, railYTop, zBack}, 2.0*bayHalfW+colW, 0.09, colD*0.95)
	// Rear rain gutter trough behind header beam.
	rig.metal.addBox(mbsspVec3{0, railYTop - 0.02, zBack - colD*0.8}, w*0.98, 0.065, 0.085)

	// Rear tempered glass wind-screen panels between columns + spider clamps.
	glassH := railYTop - railYBot - 0.10
	glassCenterY := (railYTop + railYBot) * 0.5
	for i := 0; i < colCount-1; i++ {
		x0 := colXs[i] + colW*0.55
		x1 := colXs[i+1] - colW*0.55
		pw := x1 - x0
		if pw <= 0.1 {
			continue
		}
		cx := (x0 + x1) * 0.5
		rig.glass.addBox(mbsspVec3{cx, glassCenterY, zBack}, pw-0.02, glassH, 0.016)
		// Subtle horizontal etched transit safety stripe across glass.
		rig.accent.addBox(mbsspVec3{cx, h * 0.48, zBack + 0.011}, pw-0.04, 0.045, 0.004)
		// 4 stainless spider-clamp standoffs per panel.
		for _, sx := range []float64{x0 + 0.04, x1 - 0.04} {
			for _, sy := range []float64{railYBot + 0.18, railYTop - 0.18} {
				rig.metal.addCylinder(
					mbsspVec3{sx, sy, zBack - 0.025},
					mbsspVec3{sx, sy, zBack + 0.025},
					0.022, 0.022, 8, true, true,
				)
			}
		}
	}

	// Cantilevered curved aluminum roof ribs and curved barrel canopy sheet.
	archSegs := 10
	archPts := make([]mbsspVec3, archSegs+1)
	crownRise := math.Max(0.14, h*0.095)
	for i := 0; i <= archSegs; i++ {
		t := float64(i) / float64(archSegs)
		z := (zBack - 0.16) + t*(d+0.20)
		// Smooth asymmetric barrel arch peaking slightly forward of center.
		y := colH + crownRise*math.Sin(t*math.Pi) + 0.06*t
		archPts[i] = mbsspVec3{0, y, z}
	}

	// Curved translucent/metallic canopy roof deck.
	rig.roof.addArchSlab(-halfW, halfW, archPts, 0.045)

	// Curved cantilevered structural aluminum rafters beneath canopy.
	for _, rx := range colXs {
		for i := 0; i < archSegs; i++ {
			p0 := mbsspVec3{rx, archPts[i].y - 0.045, archPts[i].z}
			p1 := mbsspVec3{rx, archPts[i+1].y - 0.045, archPts[i+1].z}
			t := float64(i) / float64(archSegs)
			ribH := 0.085*(1.0-0.45*t) + 0.03
			rig.frame.addBeam(p0, p1, colW*0.72, ribH)
		}
	}
	// Front drip-edge fascia & transit livery accent band.
	frontTip := archPts[archSegs]
	rig.frame.addBox(mbsspVec3{0, frontTip.y - 0.015, frontTip.z + 0.025}, w+0.04, 0.08, 0.055)
	rig.accent.addBox(mbsspVec3{0, frontTip.y - 0.015, frontTip.z + 0.056}, w*0.92, 0.032, 0.008)

	// Recessed linear LED downlight bars in the canopy soffit.
	ledCount := 2
	if w >= 4.2 {
		ledCount = 3
	}
	midArch := archPts[archSegs/2]
	ledSpan := w * 0.72 / float64(ledCount)
	for i := 0; i < ledCount; i++ {
		lx := -w*0.36 + (float64(i)+0.5)*ledSpan
		rig.metal.addBox(mbsspVec3{lx, midArch.y - 0.032, midArch.z}, ledSpan*0.78, 0.02, 0.09)
		rig.emissive.addBox(mbsspVec3{lx, midArch.y - 0.044, midArch.z}, ledSpan*0.72, 0.008, 0.06)
	}

	// Left-side (-X) glazed wind-screen return wing.
	sideDepth := d * 0.72
	sideZCenter := zBack + sideDepth*0.5
	sideTopY := colH - 0.04
	rig.frame.addBox(mbsspVec3{-bayHalfW, sideTopY, sideZCenter}, colW*0.8, 0.065, sideDepth)
	rig.frame.addBox(mbsspVec3{-bayHalfW, railYBot, sideZCenter}, colW*0.8, 0.055, sideDepth)
	rig.frame.addBeveledBox(mbsspVec3{-bayHalfW, sideTopY * 0.5, zBack + sideDepth}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, colW*0.85, sideTopY, colW*0.85, 0.01)
	rig.metal.addBox(mbsspVec3{-bayHalfW, 0.02, zBack + sideDepth}, colW*1.6, 0.02, colW*1.6)
	rig.glass.addBox(mbsspVec3{-bayHalfW, (sideTopY + railYBot) * 0.5, sideZCenter}, 0.016, sideTopY-railYBot-0.08, sideDepth-colW*1.2)
	rig.accent.addBox(mbsspVec3{-bayHalfW + 0.011, h * 0.48, sideZCenter}, 0.004, 0.045, sideDepth-colW*1.4)

	// Right-side (+X) full-height backlit advertising lightbox cabinet (MUPI).
	lbW := 0.18
	lbD := math.Min(d*0.76, 1.32)
	lbH := colH - 0.08
	lbX := bayHalfW
	lbZ := zBack + lbD*0.5 + 0.04
	// Lightbox plinth & main chamfered aluminum chassis.
	rig.metal.addBox(mbsspVec3{lbX, 0.08, lbZ}, lbW*1.12, 0.16, lbD*1.02)
	rig.frame.addBeveledBox(mbsspVec3{lbX, 0.16 + (lbH-0.16)*0.5, lbZ}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, lbW, lbH-0.16, lbD, 0.018)
	// Top transit accent header band on lightbox.
	rig.accent.addBox(mbsspVec3{lbX, lbH - 0.08, lbZ}, lbW+0.012, 0.10, lbD-0.06)
	// Dual glowing backlit advertising poster faces (+X outer & -X inner).
	posterH := lbH - 0.46
	posterD := lbD - 0.16
	posterY := 0.24 + posterH*0.5
	rig.emissive.addBox(mbsspVec3{lbX + lbW*0.505, posterY, lbZ}, 0.012, posterH, posterD)
	rig.emissive.addBox(mbsspVec3{lbX - lbW*0.505, posterY, lbZ}, 0.012, posterH, posterD)
	// Subtle seeded horizontal poster graphic trim bar.
	barFrac := rng.rangeF(0.24, 0.36)
	rig.accent.addBox(mbsspVec3{lbX + lbW*0.514, 0.24 + posterH*barFrac, lbZ}, 0.006, 0.03, posterD-0.04)
	rig.accent.addBox(mbsspVec3{lbX - lbW*0.514, 0.24 + posterH*barFrac, lbZ}, 0.006, 0.03, posterD-0.04)

	// Rear-wall illuminated route-map & real-time arrival display case.
	mapW := math.Min(0.76, w*0.24)
	mapH := 0.88
	mapX := bayHalfW - mapW*0.62 - 0.12
	mapY := h * 0.56
	mapZ := zBack + 0.065
	rig.frame.addBeveledBox(mbsspVec3{mapX, mapY, mapZ}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, mapW, mapH, 0.065, 0.01)
	rig.emissive.addBox(mbsspVec3{mapX, mapY - 0.03, mapZ + 0.034}, mapW-0.08, mapH-0.16, 0.008)
	rig.accent.addBox(mbsspVec3{mapX, mapY + mapH*0.5 - 0.055, mapZ + 0.036}, mapW-0.06, 0.07, 0.01)

	// Integrated passenger bench along the rear wall (shifted slightly left of route map).
	benchW := math.Max(1.2, w*0.52)
	benchD := 0.44
	seatY := 0.46
	benchX := -bayHalfW*0.24 + rng.rangeF(-0.04, 0.04)
	benchZ := zBack + 0.28
	// Dual pedestal legs + baseplates.
	for _, lx := range []float64{benchX - benchW*0.36, benchX + benchW*0.36} {
		rig.metal.addBox(mbsspVec3{lx, seatY * 0.5, benchZ}, 0.06, seatY, 0.08)
		rig.metal.addBox(mbsspVec3{lx, 0.015, benchZ}, 0.14, 0.025, 0.22)
		// Rear cantilever tie bracket to rear wall.
		rig.metal.addBeam(mbsspVec3{lx, seatY - 0.06, zBack}, mbsspVec3{lx, seatY - 0.03, benchZ + benchD*0.38}, 0.04, 0.045)
	}
	// Slatted hardwood / composite seat planks.
	slatCount := 5
	for i := 0; i < slatCount; i++ {
		sz := benchZ - benchD*0.42 + float64(i)*(benchD*0.84/float64(slatCount-1))
		rig.bench.addBeveledBox(mbsspVec3{benchX, seatY + 0.022, sz}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, benchW, 0.032, 0.062, 0.006)
	}
	// Ergonomic sloped backrest slats + center anti-sleep armrest.
	backZ := benchZ - benchD*0.44
	for i := 0; i < 3; i++ {
		by := seatY + 0.22 + float64(i)*0.095
		rig.bench.addBeveledBox(mbsspVec3{benchX, by, backZ - float64(i)*0.012}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, benchW, 0.068, 0.028, 0.005)
	}
	// Armrests (left, center divider, right).
	for _, ax := range []float64{benchX - benchW*0.48, benchX, benchX + benchW*0.48} {
		rig.metal.addBeam(mbsspVec3{ax, seatY + 0.03, benchZ + benchD*0.34}, mbsspVec3{ax, seatY + 0.20, benchZ + benchD*0.26}, 0.025, 0.025)
		rig.metal.addBeam(mbsspVec3{ax, seatY + 0.20, benchZ + benchD*0.26}, mbsspVec3{ax, seatY + 0.20, backZ}, 0.03, 0.024)
	}

	// Bus-stop signpost pole (+X side, near curb edge).
	poleX := halfW + 0.44 + rng.rangeF(-0.04, 0.05)
	poleZ := zFront * 0.42
	poleH := math.Max(h+0.42, 2.85)
	mbsspBuildModernSignpost(rig, poleX, poleZ, poleH)

	// Slatted municipal trash receptacle (-X side).
	binX := -halfW - 0.36 + rng.rangeF(-0.04, 0.04)
	binZ := zBack + sideDepth*0.45
	mbsspBuildModernTrashBin(rig, binX, binZ)
}

func mbsspBuildModernSignpost(rig *mbsspRig, x, z, poleH float64) {
	// Bolted base collar & cylindrical stainless signpost mast.
	rig.metal.addCylinder(mbsspVec3{x, 0, z}, mbsspVec3{x, 0.05, z}, 0.11, 0.09, 12, true, true)
	rig.metal.addCylinder(mbsspVec3{x, 0.04, z}, mbsspVec3{x, poleH, z}, 0.042, 0.038, 12, false, true)
	// Top illuminated transit beacon finial.
	rig.emissive.addCylinder(mbsspVec3{x, poleH, z}, mbsspVec3{x, poleH + 0.09, z}, 0.044, 0.032, 12, false, true)
	// Double-sided transit bus-stop flag sign near top.
	signY := poleH - 0.34
	rig.frame.addBeveledBox(mbsspVec3{x + 0.22, signY, z}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, 0.42, 0.46, 0.045, 0.008)
	rig.accent.addBox(mbsspVec3{x + 0.22, signY, z + 0.025}, 0.36, 0.38, 0.008)
	rig.accent.addBox(mbsspVec3{x + 0.22, signY, z - 0.025}, 0.36, 0.38, 0.008)
	// Illuminated route-number header strip on sign.
	rig.emissive.addBox(mbsspVec3{x + 0.22, signY + 0.13, z + 0.03}, 0.30, 0.075, 0.006)
	rig.emissive.addBox(mbsspVec3{x + 0.22, signY + 0.13, z - 0.03}, 0.30, 0.075, 0.006)
	// Mid-height timetable display sleeve on pole.
	ttY := 1.48
	rig.frame.addBox(mbsspVec3{x, ttY, z + 0.06}, 0.24, 0.42, 0.045)
	rig.emissive.addBox(mbsspVec3{x, ttY, z + 0.085}, 0.19, 0.35, 0.008)
}

func mbsspBuildModernTrashBin(rig *mbsspRig, x, z float64) {
	binH := 0.86
	binR := 0.21
	// Grounded pedestal base.
	rig.metal.addCylinder(mbsspVec3{x, 0, z}, mbsspVec3{x, 0.06, z}, binR*0.86, binR*0.92, 14, true, true)
	// Inner dark drum liner.
	rig.frame.addCylinder(mbsspVec3{x, 0.06, z}, mbsspVec3{x, binH - 0.16, z}, binR*0.82, binR*0.84, 14, false, true)
	// Vertical slatted exterior ribs around drum.
	slats := 12
	for i := 0; i < slats; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(slats)
		sx := x + math.Cos(ang)*binR
		sz := z + math.Sin(ang)*binR
		radial := mbsspVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := mbsspVec3{-math.Sin(ang), 0, math.Cos(ang)}
		rig.metal.addOrientedBox(mbsspVec3{sx, 0.08 + (binH-0.26)*0.5, sz}, tang, mbsspVec3{0, 1, 0}, radial, 0.032, binH-0.26, 0.018)
	}
	// Accent rim collar & domed rain hood supported by 3 struts.
	rig.accent.addCylinder(mbsspVec3{x, binH - 0.18, z}, mbsspVec3{x, binH - 0.12, z}, binR*1.04, binR*1.04, 14, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + 0.5
		px := x + math.Cos(ang)*binR*0.92
		pz := z + math.Sin(ang)*binR*0.92
		rig.metal.addCylinder(mbsspVec3{px, binH - 0.14, pz}, mbsspVec3{px, binH + 0.02, pz}, 0.014, 0.014, 6, false, false)
	}
	rig.frame.addCylinder(mbsspVec3{x, binH + 0.01, z}, mbsspVec3{x, binH + 0.10, z}, binR*1.08, binR*0.32, 14, true, true)
}

// --- Style 2: Rustic Timber & Corrugated-Roof Rural Bus Stop ---

func mbsspBuildRural(rig *mbsspRig, opts mbsspOptions, rng *mbsspRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	zBack := -d * 0.36
	zFront := d * 0.64
	halfW := w * 0.5
	bayHalfW := w * 0.43

	postW := math.Max(0.11, math.Min(0.16, w*0.034))
	rearH := h * 0.84
	frontH := h * 0.96

	// Heavy timber rear & side posts on galvanized steel post-shoe brackets & stone plinths.
	rearXs := []float64{-bayHalfW, 0, bayHalfW}
	for _, px := range rearXs {
		rig.metal.addBox(mbsspVec3{px, 0.05, zBack}, postW*1.35, 0.10, postW*1.35)
		rig.frame.addBeveledBox(mbsspVec3{px, 0.08 + (rearH-0.08)*0.5, zBack}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, postW, rearH-0.08, postW, 0.01)
	}
	// Front side timber corner posts (shorter depth than full canopy so roof cantilevers forward).
	sideDepth := d * 0.68
	zSideFront := zBack + sideDepth
	for _, px := range []float64{-bayHalfW, bayHalfW} {
		rig.metal.addBox(mbsspVec3{px, 0.05, zSideFront}, postW*1.35, 0.10, postW*1.35)
		sidePostH := rearH + (frontH-rearH)*(sideDepth/d)
		rig.frame.addBeveledBox(mbsspVec3{px, 0.08 + (sidePostH-0.08)*0.5, zSideFront}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, postW, sidePostH-0.08, postW, 0.01)
		// Diagonal timber knee braces.
		rig.frame.addBeam(mbsspVec3{px, sidePostH - 0.46, zSideFront}, mbsspVec3{px, sidePostH - 0.06, zSideFront - 0.42}, postW*0.65, postW*0.65)
	}
	// Rear horizontal timber knee braces.
	rig.frame.addBeam(mbsspVec3{-bayHalfW, rearH - 0.44, zBack}, mbsspVec3{-bayHalfW + 0.44, rearH - 0.06, zBack}, postW*0.62, postW*0.62)
	rig.frame.addBeam(mbsspVec3{bayHalfW, rearH - 0.44, zBack}, mbsspVec3{bayHalfW - 0.44, rearH - 0.06, zBack}, postW*0.62, postW*0.62)

	// Rear & side timber wainscoting dado lower walls (vertical tongue-and-groove boards).
	dadoH := h * 0.38
	rig.frame.addBox(mbsspVec3{0, dadoH, zBack}, 2.0*bayHalfW, 0.075, postW*1.08)
	rig.frame.addBox(mbsspVec3{0, 0.10, zBack}, 2.0*bayHalfW, 0.075, postW*0.92)
	boardCount := int(math.Max(10, math.Round(w*5.5)))
	boardW := (2.0*bayHalfW - postW) / float64(boardCount)
	for i := 0; i < boardCount; i++ {
		bx := -bayHalfW + postW*0.5 + (float64(i)+0.5)*boardW
		thick := 0.032 + rng.rangeF(-0.003, 0.003)
		rig.bench.addBox(mbsspVec3{bx, 0.10 + (dadoH-0.10)*0.5, zBack}, boardW*0.92, dadoH-0.12, thick)
	}
	// Side wainscoting panels on left (-X) and right (+X).
	sideZCenter := zBack + sideDepth*0.5
	for _, sx := range []float64{-bayHalfW, bayHalfW} {
		rig.frame.addBox(mbsspVec3{sx, dadoH, sideZCenter}, postW*1.08, 0.075, sideDepth)
		rig.frame.addBox(mbsspVec3{sx, 0.10, sideZCenter}, postW*0.92, 0.075, sideDepth)
		sBoards := int(math.Max(4, math.Round(sideDepth*5.0)))
		sBoardD := (sideDepth - postW) / float64(sBoards)
		for i := 0; i < sBoards; i++ {
			bz := zBack + postW*0.5 + (float64(i)+0.5)*sBoardD
			rig.bench.addBox(mbsspVec3{sx, 0.10 + (dadoH-0.10)*0.5, bz}, 0.032, dadoH-0.12, sBoardD*0.92)
		}
	}

	// Upper rear & side glazed timber-mullion wind-screen windows.
	winTopY := rearH - 0.12
	winH := winTopY - dadoH - 0.06
	winMidY := (winTopY + dadoH) * 0.5
	rig.frame.addBox(mbsspVec3{0, rearH - 0.06, zBack}, 2.0*bayHalfW+postW, 0.11, postW*1.05)
	for i := 0; i < 2; i++ {
		x0 := rearXs[i] + postW*0.5
		x1 := rearXs[i+1] - postW*0.5
		cx := (x0 + x1) * 0.5
		pw := x1 - x0
		rig.glass.addBox(mbsspVec3{cx, winMidY, zBack}, pw-0.02, winH, 0.014)
		// Timber window mullions (vertical + horizontal crossbar).
		rig.frame.addBox(mbsspVec3{cx, winMidY, zBack}, 0.035, winH, 0.042)
		rig.frame.addBox(mbsspVec3{cx, winMidY, zBack}, pw, 0.035, 0.042)
	}
	// Left & right side glazed upper windows.
	for _, sx := range []float64{-bayHalfW, bayHalfW} {
		rig.glass.addBox(mbsspVec3{sx, winMidY, sideZCenter}, 0.014, winH, sideDepth-postW)
		rig.frame.addBox(mbsspVec3{sx, winMidY, sideZCenter}, 0.042, winH, 0.035)
		rig.frame.addBox(mbsspVec3{sx, winTopY, sideZCenter}, postW*0.9, 0.07, sideDepth)
	}

	// Cantilevered pitched timber rafters + purlins + corrugated galvanized metal roof.
	roofZBack := zBack - 0.24
	roofZFront := zFront + 0.16
	roofYBack := rearH - 0.02
	roofYFront := frontH + 0.06
	rafterCount := 5
	for i := 0; i < rafterCount; i++ {
		rx := -halfW*0.92 + float64(i)*(w*0.92/float64(rafterCount-1))
		rig.frame.addBeam(mbsspVec3{rx, roofYBack, roofZBack}, mbsspVec3{rx, roofYFront, roofZFront}, 0.065, 0.11)
	}
	// 3 horizontal timber purlins across rafters.
	for _, t := range []float64{0.12, 0.50, 0.88} {
		pz := roofZBack + t*(roofZFront-roofZBack)
		py := roofYBack + t*(roofYFront-roofYBack) + 0.06
		rig.frame.addBox(mbsspVec3{0, py, pz}, w+0.12, 0.055, 0.065)
	}
	// Corrugated galvanized metal roof panels with individual ribs running front-to-back.
	corrugCount := int(math.Max(16, math.Round(w*7.5)))
	ribSpan := (w + 0.20) / float64(corrugCount)
	roofSlopeDir := mbsspNorm(mbsspVec3{0, roofYFront - roofYBack, roofZFront - roofZBack})
	roofUp := mbsspNorm(mbsspCross(mbsspVec3{1, 0, 0}, roofSlopeDir))
	if roofUp.y < 0 {
		roofUp = mbsspScale(roofUp, -1)
	}
	roofLen := mbsspLen(mbsspVec3{0, roofYFront - roofYBack, roofZFront - roofZBack})
	roofMidZ := (roofZBack + roofZFront) * 0.5
	roofMidY := (roofYBack+roofYFront)*0.5 + 0.095
	for i := 0; i < corrugCount; i++ {
		cx := -(w+0.20)*0.5 + (float64(i)+0.5)*ribSpan
		crest := 0.018
		if i%2 == 1 {
			crest = -0.012
		}
		c := mbsspAdd(mbsspVec3{cx, roofMidY, roofMidZ}, mbsspScale(roofUp, crest))
		rig.roof.addOrientedBox(c, mbsspVec3{1, 0, 0}, roofUp, roofSlopeDir, ribSpan*0.94, 0.024, roofLen)
	}
	// Front eave fascia board & rear drip flashing.
	rig.frame.addBox(mbsspVec3{0, roofYFront + 0.04, roofZFront + 0.02}, w+0.24, 0.11, 0.035)
	rig.accent.addBox(mbsspVec3{0, roofYFront + 0.04, roofZFront + 0.042}, w*0.56, 0.065, 0.01)

	// Hanging rustic shelter barn lantern under front eave.
	lanternZ := zSideFront + 0.16
	lanternTopY := roofYBack + ((lanternZ-roofZBack)/(roofZFront-roofZBack))*(roofYFront-roofYBack)
	rig.metal.addCylinder(mbsspVec3{0, lanternTopY, lanternZ}, mbsspVec3{0, lanternTopY - 0.14, lanternZ}, 0.012, 0.012, 6, false, false)
	rig.metal.addCylinder(mbsspVec3{0, lanternTopY - 0.18, lanternZ}, mbsspVec3{0, lanternTopY - 0.12, lanternZ}, 0.14, 0.04, 12, true, true)
	rig.emissive.addCylinder(mbsspVec3{0, lanternTopY - 0.24, lanternZ}, mbsspVec3{0, lanternTopY - 0.17, lanternZ}, 0.045, 0.055, 10, true, false)

	// Rustic heavy timber plank passenger bench along rear wall.
	benchW := math.Max(1.3, w*0.64)
	benchD := 0.42
	seatY := 0.45
	benchZ := zBack + 0.30
	// Heavy timber trestle legs + bottom stretcher.
	for _, lx := range []float64{-benchW * 0.38, benchW * 0.38} {
		rig.frame.addBox(mbsspVec3{lx, seatY * 0.5, benchZ}, 0.08, seatY, benchD*0.86)
	}
	rig.frame.addBox(mbsspVec3{0, 0.16, benchZ}, benchW*0.80, 0.065, 0.07)
	// Two thick rustic seat planks + backrest plank.
	rig.bench.addBeveledBox(mbsspVec3{0, seatY + 0.028, benchZ - 0.10}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, benchW, 0.052, 0.18, 0.008)
	rig.bench.addBeveledBox(mbsspVec3{0, seatY + 0.028, benchZ + 0.10}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, benchW, 0.052, 0.18, 0.008)
	rig.bench.addBeveledBox(mbsspVec3{0, seatY + 0.34, zBack + 0.08}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, benchW, 0.18, 0.04, 0.007)

	// Right-side (+X) timber-framed backlit community notice & route-map display box.
	boxW := 0.11
	boxD := math.Min(0.86, sideDepth*0.72)
	boxH := 0.96
	boxX := bayHalfW + postW*0.5 + boxW*0.45
	boxY := 1.38
	rig.frame.addBeveledBox(mbsspVec3{boxX, boxY, sideZCenter}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, boxW, boxH, boxD, 0.01)
	rig.emissive.addBox(mbsspVec3{boxX + boxW*0.51, boxY - 0.03, sideZCenter}, 0.01, boxH-0.20, boxD-0.14)
	rig.accent.addBox(mbsspVec3{boxX + boxW*0.52, boxY + boxH*0.5 - 0.06, sideZCenter}, 0.012, 0.08, boxD-0.08)
	// Small interior route timetable plaque on rear wall.
	rig.frame.addBox(mbsspVec3{bayHalfW * 0.52, 1.46, zBack + 0.06}, 0.44, 0.56, 0.04)
	rig.emissive.addBox(mbsspVec3{bayHalfW * 0.52, 1.46, zBack + 0.084}, 0.36, 0.46, 0.008)

	// Rural timber signpost pole (+X side) with bolted enamel bus-stop blade.
	poleX := halfW + 0.48 + rng.rangeF(-0.04, 0.04)
	poleZ := zFront * 0.35
	poleH := math.Max(h+0.35, 2.75)
	rig.metal.addBox(mbsspVec3{poleX, 0.04, poleZ}, 0.16, 0.08, 0.16)
	rig.frame.addBeveledBox(mbsspVec3{poleX, poleH * 0.5, poleZ}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, 0.10, poleH, 0.10, 0.008)
	// Pitched wooden cap atop signpost.
	rig.roof.addCylinder(mbsspVec3{poleX, poleH, poleZ}, mbsspVec3{poleX, poleH + 0.08, poleZ}, 0.085, 0.01, 4, true, false)
	// Enamel bus-stop flag plate & small timetable box.
	rig.metal.addBox(mbsspVec3{poleX + 0.24, poleH - 0.32, poleZ}, 0.42, 0.34, 0.025)
	rig.accent.addBox(mbsspVec3{poleX + 0.24, poleH - 0.32, poleZ + 0.016}, 0.38, 0.30, 0.006)
	rig.accent.addBox(mbsspVec3{poleX + 0.24, poleH - 0.32, poleZ - 0.016}, 0.38, 0.30, 0.006)
	rig.frame.addBox(mbsspVec3{poleX, 1.42, poleZ + 0.07}, 0.24, 0.36, 0.045)
	rig.emissive.addBox(mbsspVec3{poleX, 1.42, poleZ + 0.095}, 0.18, 0.29, 0.008)

	// Rustic timber-slatted square trash bin (-X side).
	binX := -halfW - 0.40 + rng.rangeF(-0.03, 0.03)
	binZ := sideZCenter
	rig.frame.addBox(mbsspVec3{binX, 0.40, binZ}, 0.44, 0.80, 0.44)
	rig.bench.addBox(mbsspVec3{binX, 0.40, binZ}, 0.46, 0.68, 0.38)
	rig.bench.addBox(mbsspVec3{binX, 0.40, binZ}, 0.38, 0.68, 0.46)
	rig.metal.addBox(mbsspVec3{binX, 0.82, binZ}, 0.48, 0.05, 0.48)
	rig.roof.addCylinder(mbsspVec3{binX, 0.84, binZ}, mbsspVec3{binX, 0.96, binZ}, 0.32, 0.06, 4, true, true)
}

// --- Style 3: Cyberpunk Neo-Tokyo Holographic Transit Stop Canopy ---

func mbsspBuildCyber(rig *mbsspRig, opts mbsspOptions, rng *mbsspRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	zBack := -d * 0.34
	zFront := d * 0.66
	halfW := w * 0.5
	bayHalfW := w * 0.44

	// Armored beveled floor deck strip along rear wall.
	rig.metal.addBeveledBox(mbsspVec3{0, 0.03, zBack + 0.08}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, w*0.98, 0.06, 0.36, 0.015)
	rig.emissive.addBox(mbsspVec3{0, 0.062, zBack + 0.24}, w*0.90, 0.01, 0.018)

	// Swept-forward angular exoskeleton pylons (3 pylons).
	pylonXs := []float64{-bayHalfW, 0, bayHalfW}
	pylonTopY := h * 0.88
	for _, px := range pylonXs {
		// Armored floor anchor pod.
		rig.metal.addBeveledBox(mbsspVec3{px, 0.14, zBack}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, 0.22, 0.28, 0.30, 0.025)
		// Lower vertical armored trunk.
		rig.frame.addBeveledBox(mbsspVec3{px, pylonTopY * 0.38, zBack}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, 0.13, pylonTopY*0.76, 0.16, 0.02)
		// Upper angled swept-forward structural spine.
		rig.frame.addBeam(mbsspVec3{px, pylonTopY * 0.72, zBack}, mbsspVec3{px, pylonTopY, zBack + 0.24}, 0.12, 0.14)
		// Cantilevered forward canopy boom truss.
		rig.frame.addBeam(mbsspVec3{px, pylonTopY, zBack + 0.20}, mbsspVec3{px, h * 0.98, zFront}, 0.10, 0.13)
		// Diagonal hydraulic damper strut beneath boom.
		rig.metal.addCylinder(mbsspVec3{px, pylonTopY * 0.62, zBack + 0.08}, mbsspVec3{px, pylonTopY + 0.06, zBack + d*0.48}, 0.024, 0.024, 8, true, true)
		// Vertical neon accent conduit on rear of pylon.
		rig.emissive.addBox(mbsspVec3{px, pylonTopY * 0.45, zBack - 0.086}, 0.022, pylonTopY*0.64, 0.012)
	}

	// Rear structural headers & cable raceway conduits.
	rig.frame.addBox(mbsspVec3{0, 0.22, zBack}, 2.0*bayHalfW, 0.09, 0.12)
	rig.frame.addBox(mbsspVec3{0, pylonTopY - 0.08, zBack + 0.10}, 2.0*bayHalfW+0.14, 0.12, 0.18)
	rig.metal.addCylinder(mbsspVec3{-bayHalfW, pylonTopY - 0.18, zBack - 0.04}, mbsspVec3{bayHalfW, pylonTopY - 0.18, zBack - 0.04}, 0.022, 0.022, 8, true, true)

	// Multi-tiered split-wing armored canopy roof blades with cooling louvers & neon trim.
	roofSlope := mbsspNorm(mbsspVec3{0, h * 0.10, d})
	roofUp := mbsspNorm(mbsspCross(mbsspVec3{1, 0, 0}, roofSlope))
	if roofUp.y < 0 {
		roofUp = mbsspScale(roofUp, -1)
	}
	// Main rear armored deck.
	rig.roof.addOrientedBox(mbsspVec3{0, h * 0.94, zBack + d*0.32}, mbsspVec3{1, 0, 0}, roofUp, roofSlope, w+0.08, 0.065, d*0.58)
	// Forward cantilevered floating holographic wing blade (stepped slightly up).
	rig.roof.addOrientedBox(mbsspVec3{0, h * 1.00, zBack + d*0.76}, mbsspVec3{1, 0, 0}, roofUp, roofSlope, w+0.16, 0.055, d*0.44)
	// Translucent cyan holographic canopy visor strip along the leading edge.
	rig.glass.addOrientedBox(mbsspVec3{0, h * 1.02, zFront + 0.12}, mbsspVec3{1, 0, 0}, roofUp, roofSlope, w+0.12, 0.022, 0.24)
	// Glowing under-canopy neon light blades & front leading-edge neon strip.
	rig.emissive.addBox(mbsspVec3{0, h * 0.985, zFront + 0.02}, w+0.10, 0.024, 0.028)
	rig.accent.addBox(mbsspVec3{0, h * 0.96, zFront - 0.08}, w*0.86, 0.018, 0.04)
	for _, lx := range []float64{-w * 0.26, w * 0.26} {
		rig.emissive.addBox(mbsspVec3{lx, h * 0.905, zBack + d*0.45}, w*0.34, 0.016, 0.05)
	}
	// Overhead communications fin antennas & cooling louver ribs on roof top.
	louverCount := 5
	for i := 0; i < louverCount; i++ {
		lx := -w*0.36 + float64(i)*(w*0.72/float64(louverCount-1))
		rig.metal.addBox(mbsspVec3{lx, h * 0.98, zBack + d*0.26}, 0.045, 0.06, d*0.36)
	}
	antX := -bayHalfW*0.7 + rng.rangeF(-0.1, 0.1)
	rig.metal.addCylinder(mbsspVec3{antX, h * 0.96, zBack + 0.14}, mbsspVec3{antX, h + 0.42, zBack + 0.14}, 0.016, 0.008, 8, false, true)
	rig.emissive.addCylinder(mbsspVec3{antX, h + 0.40, zBack + 0.14}, mbsspVec3{antX, h + 0.46, zBack + 0.14}, 0.014, 0.014, 8, true, true)

	// Rear & left-side cyan-tinted holographic energy-glass wind-screen panels.
	glassH := pylonTopY - 0.44
	glassY := 0.28 + glassH*0.5
	for i := 0; i < 2; i++ {
		x0 := pylonXs[i] + 0.08
		x1 := pylonXs[i+1] - 0.08
		cx := (x0 + x1) * 0.5
		pw := x1 - x0
		rig.glass.addBox(mbsspVec3{cx, glassY, zBack + 0.02}, pw-0.04, glassH, 0.018)
		// Glowing horizontal holographic scanline accent bars.
		rig.emissive.addBox(mbsspVec3{cx, glassY + glassH*0.28, zBack + 0.034}, pw-0.12, 0.016, 0.006)
		rig.accent.addBox(mbsspVec3{cx, glassY - glassH*0.30, zBack + 0.034}, pw-0.12, 0.028, 0.006)
	}
	// Left-side (-X) angled cyber wind-screen wing.
	sideDepth := d * 0.72
	sideZCenter := zBack + sideDepth*0.5
	rig.frame.addBeam(mbsspVec3{-bayHalfW, 0.18, zBack + sideDepth}, mbsspVec3{-bayHalfW, pylonTopY - 0.06, zBack + sideDepth*0.86}, 0.08, 0.09)
	rig.glass.addBox(mbsspVec3{-bayHalfW, glassY, sideZCenter}, 0.018, glassH-0.06, sideDepth-0.16)
	rig.emissive.addBox(mbsspVec3{-bayHalfW + 0.014, glassY, sideZCenter}, 0.006, 0.022, sideDepth-0.22)

	// Right-side (+X) tall Neo-Tokyo vertical holographic ad lightbox totem.
	lbW := 0.22
	lbD := math.Min(d*0.78, 1.38)
	lbH := pylonTopY + 0.06
	lbX := bayHalfW + 0.02
	lbZ := zBack + lbD*0.5 + 0.04
	rig.metal.addBeveledBox(mbsspVec3{lbX, 0.11, lbZ}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, lbW*1.18, 0.22, lbD*1.04, 0.02)
	rig.frame.addBeveledBox(mbsspVec3{lbX, 0.22 + (lbH-0.22)*0.5, lbZ}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, lbW, lbH-0.22, lbD, 0.024)
	// Full-bleed dual holographic ad display panels (+X & -X).
	adH := lbH - 0.44
	adD := lbD - 0.18
	adY := 0.30 + adH*0.5
	rig.emissive.addBox(mbsspVec3{lbX + lbW*0.506, adY, lbZ}, 0.014, adH, adD)
	rig.emissive.addBox(mbsspVec3{lbX - lbW*0.506, adY, lbZ}, 0.014, adH, adD)
	// Vertical cyber neon side strips on front edge of lightbox totem.
	rig.accent.addBox(mbsspVec3{lbX, adY, lbZ + lbD*0.508}, 0.055, adH*0.86, 0.018)
	rig.emissive.addBox(mbsspVec3{lbX, adY, lbZ + lbD*0.52}, 0.02, adH*0.82, 0.01)

	// Floating cantilevered holographic route-map & arrival countdown display on rear wall.
	holoW := math.Min(0.84, w*0.26)
	holoH := 0.72
	holoX := bayHalfW * 0.44
	holoY := h * 0.58
	holoZ := zBack + 0.14
	rig.metal.addBeam(mbsspVec3{holoX, holoY, zBack}, mbsspVec3{holoX, holoY, holoZ - 0.03}, 0.06, 0.06)
	rig.frame.addBeveledBox(mbsspVec3{holoX, holoY, holoZ - 0.02}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, holoW+0.06, holoH+0.06, 0.04, 0.012)
	rig.emissive.addBox(mbsspVec3{holoX, holoY, holoZ + 0.008}, holoW-0.02, holoH-0.06, 0.01)
	rig.glass.addBox(mbsspVec3{holoX, holoY, holoZ + 0.045}, holoW+0.08, holoH+0.04, 0.008)

	// Cantilevered angular monoblock cyber passenger bench with under-seat neon strip.
	benchW := math.Max(1.25, w*0.50)
	benchD := 0.45
	seatY := 0.46
	benchX := -bayHalfW * 0.26
	benchZ := zBack + 0.30
	for _, lx := range []float64{benchX - benchW*0.36, benchX + benchW*0.36} {
		rig.metal.addBeam(mbsspVec3{lx, 0.04, zBack + 0.08}, mbsspVec3{lx, seatY - 0.04, benchZ + 0.06}, 0.075, 0.09)
	}
	rig.bench.addBeveledBox(mbsspVec3{benchX, seatY, benchZ}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, benchW, 0.085, benchD, 0.018)
	// Ribbed seat cushions & glowing under-seat strip.
	for i := 0; i < 3; i++ {
		px := benchX - benchW*0.32 + float64(i)*benchW*0.32
		rig.frame.addBeveledBox(mbsspVec3{px, seatY + 0.052, benchZ}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, benchW*0.28, 0.025, benchD*0.84, 0.006)
	}
	rig.emissive.addBox(mbsspVec3{benchX, seatY - 0.048, benchZ + benchD*0.44}, benchW*0.88, 0.016, 0.014)
	// Angled glowing-trimmed backrest bar.
	rig.bench.addBeveledBox(mbsspVec3{benchX, seatY + 0.30, zBack + 0.10}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, benchW*0.92, 0.16, 0.045, 0.01)

	// Twin-rail cyber transit beacon totem signpost (+X side).
	poleX := halfW + 0.48 + rng.rangeF(-0.04, 0.05)
	poleZ := zFront * 0.44
	poleH := math.Max(h+0.55, 3.05)
	rig.metal.addBeveledBox(mbsspVec3{poleX, 0.07, poleZ}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, 0.24, 0.14, 0.22, 0.02)
	for _, ox := range []float64{-0.045, 0.045} {
		rig.frame.addBox(mbsspVec3{poleX + ox, poleH * 0.5, poleZ}, 0.036, poleH, 0.055)
	}
	// Glowing vertical holographic blade sign & directional transit chevron.
	rig.emissive.addBox(mbsspVec3{poleX, poleH - 0.52, poleZ}, 0.028, 0.72, 0.04)
	rig.frame.addBeveledBox(mbsspVec3{poleX + 0.22, poleH - 0.42, poleZ}, mbsspVec3{1, 0, 0}, mbsspVec3{0, 1, 0}, mbsspVec3{0, 0, 1}, 0.36, 0.64, 0.05, 0.012)
	rig.emissive.addBox(mbsspVec3{poleX + 0.22, poleH - 0.42, poleZ + 0.028}, 0.28, 0.54, 0.008)
	rig.emissive.addBox(mbsspVec3{poleX + 0.22, poleH - 0.42, poleZ - 0.028}, 0.28, 0.54, 0.008)
	rig.accent.addBox(mbsspVec3{poleX + 0.22, poleH - 0.14, poleZ}, 0.38, 0.07, 0.062)
	// Top sensor dome & comms spike.
	rig.metal.addCylinder(mbsspVec3{poleX, poleH, poleZ}, mbsspVec3{poleX, poleH + 0.08, poleZ}, 0.07, 0.045, 8, true, true)
	rig.emissive.addCylinder(mbsspVec3{poleX, poleH + 0.08, poleZ}, mbsspVec3{poleX, poleH + 0.14, poleZ}, 0.042, 0.022, 8, false, true)

	// Faceted hexagonal smart-recycling trash receptacle (-X side).
	binX := -halfW - 0.38 + rng.rangeF(-0.04, 0.04)
	binZ := sideZCenter
	rig.metal.addCylinder(mbsspVec3{binX, 0, binZ}, mbsspVec3{binX, 0.78, binZ}, 0.23, 0.21, 6, true, true)
	rig.frame.addCylinder(mbsspVec3{binX, 0.78, binZ}, mbsspVec3{binX, 0.94, binZ}, 0.22, 0.16, 6, true, true)
	rig.emissive.addCylinder(mbsspVec3{binX, 0.74, binZ}, mbsspVec3{binX, 0.78, binZ}, 0.222, 0.222, 6, false, false)
	rig.accent.addBox(mbsspVec3{binX, 0.84, binZ + 0.17}, 0.18, 0.09, 0.04)
}

// --- Material Presets ---

func mbsspBuildMaterials(preset string, lit bool) (frame, roof, glass, bench, metal, accent, emissive scenemodel.Material) {
	switch preset {
	case mbsspMatTimber:
		frame = scenemodel.Material{
			Name:      "timber_cedar_frame",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.26, Z: 0.14, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.02,
		}
		roof = scenemodel.Material{
			Name:      "timber_corrugated_zinc",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.61, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.76,
		}
		glass = scenemodel.Material{
			Name:        "timber_windscreen_glass",
			BaseColor:   math3d.Vec4{X: 0.76, Y: 0.84, Z: 0.82, W: 0.34},
			Roughness:   0.10,
			Metallic:    0.04,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
		bench = scenemodel.Material{
			Name:      "timber_oak_planks",
			BaseColor: math3d.Vec4{X: 0.55, Y: 0.36, Z: 0.19, W: 1.0},
			Roughness: 0.70,
			Metallic:  0.02,
		}
		metal = scenemodel.Material{
			Name:      "timber_galvanized_hardware",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.50, Z: 0.52, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.82,
		}
		accent = scenemodel.Material{
			Name:      "timber_enamel_green",
			BaseColor: math3d.Vec4{X: 0.13, Y: 0.36, Z: 0.22, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.14,
		}
		emissive = scenemodel.Material{
			Name:      "timber_warm_lantern_display",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.88, Z: 0.68, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.02,
		}
		if lit {
			emissive.Emissive = math3d.Vec3{X: 1.85, Y: 1.48, Z: 0.88}
		}

	case mbsspMatNeon:
		frame = scenemodel.Material{
			Name:      "neon_obsidian_chassis",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.16, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.84,
		}
		roof = scenemodel.Material{
			Name:      "neon_titanium_canopy",
			BaseColor: math3d.Vec4{X: 0.19, Y: 0.21, Z: 0.27, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.88,
		}
		glass = scenemodel.Material{
			Name:        "neon_holo_barrier_glass",
			BaseColor:   math3d.Vec4{X: 0.12, Y: 0.78, Z: 0.92, W: 0.30},
			Roughness:   0.06,
			Metallic:    0.10,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
		bench = scenemodel.Material{
			Name:      "neon_carbon_bench",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.21, W: 1.0},
			Roughness: 0.48,
			Metallic:  0.42,
		}
		metal = scenemodel.Material{
			Name:      "neon_gunmetal_alloy",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.37, Z: 0.44, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.90,
		}
		accent = scenemodel.Material{
			Name:      "neon_magenta_livery",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.14, Z: 0.56, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.20,
		}
		emissive = scenemodel.Material{
			Name:      "neon_cyan_holo_display",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.92, Z: 1.00, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.04,
		}
		if lit {
			emissive.Emissive = math3d.Vec3{X: 0.42, Y: 2.15, Z: 2.45}
			accent.Emissive = math3d.Vec3{X: 0.85, Y: 0.12, Z: 0.52}
		}

	case mbsspMatWeathered:
		frame = scenemodel.Material{
			Name:      "weathered_oxide_steel",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.26, Z: 0.21, W: 1.0},
			Roughness: 0.72,
			Metallic:  0.54,
		}
		roof = scenemodel.Material{
			Name:      "weathered_dull_zinc",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.45, Z: 0.43, W: 1.0},
			Roughness: 0.64,
			Metallic:  0.62,
		}
		glass = scenemodel.Material{
			Name:        "weathered_dusty_glass",
			BaseColor:   math3d.Vec4{X: 0.64, Y: 0.68, Z: 0.64, W: 0.40},
			Roughness:   0.26,
			Metallic:    0.04,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
		bench = scenemodel.Material{
			Name:      "weathered_aged_wood",
			BaseColor: math3d.Vec4{X: 0.38, Y: 0.33, Z: 0.27, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.02,
		}
		metal = scenemodel.Material{
			Name:      "weathered_iron_hardware",
			BaseColor: math3d.Vec4{X: 0.32, Y: 0.30, Z: 0.28, W: 1.0},
			Roughness: 0.60,
			Metallic:  0.72,
		}
		accent = scenemodel.Material{
			Name:      "weathered_faded_ochre",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.48, Z: 0.16, W: 1.0},
			Roughness: 0.66,
			Metallic:  0.10,
		}
		emissive = scenemodel.Material{
			Name:      "weathered_amber_lightbox",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.78, Z: 0.56, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.02,
		}
		if lit {
			emissive.Emissive = math3d.Vec3{X: 1.45, Y: 1.10, Z: 0.58}
		}

	case mbsspMatStainless:
		frame = scenemodel.Material{
			Name:      "stainless_brushed_frame",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.94,
		}
		roof = scenemodel.Material{
			Name:      "stainless_satin_canopy",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.85, Z: 0.88, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.88,
		}
		glass = scenemodel.Material{
			Name:        "stainless_clear_tempered_glass",
			BaseColor:   math3d.Vec4{X: 0.68, Y: 0.84, Z: 0.94, W: 0.30},
			Roughness:   0.06,
			Metallic:    0.05,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
		bench = scenemodel.Material{
			Name:      "stainless_perforated_bench",
			BaseColor: math3d.Vec4{X: 0.54, Y: 0.57, Z: 0.60, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.84,
		}
		metal = scenemodel.Material{
			Name:      "stainless_machined_steel",
			BaseColor: math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.85, W: 1.0},
			Roughness: 0.20,
			Metallic:  0.95,
		}
		accent = scenemodel.Material{
			Name:      "stainless_signal_red",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.14, Z: 0.14, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.12,
		}
		emissive = scenemodel.Material{
			Name:      "stainless_daylight_lightbox",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.97, Z: 1.00, W: 1.0},
			Roughness: 0.20,
			Metallic:  0.02,
		}
		if lit {
			emissive.Emissive = math3d.Vec3{X: 1.90, Y: 2.00, Z: 2.15}
		}

	default: // city
		frame = scenemodel.Material{
			Name:      "city_anodized_aluminum",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.84,
		}
		roof = scenemodel.Material{
			Name:      "city_canopy_aluminum",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.70, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.82,
		}
		glass = scenemodel.Material{
			Name:        "city_tempered_windscreen_glass",
			BaseColor:   math3d.Vec4{X: 0.58, Y: 0.78, Z: 0.88, W: 0.32},
			Roughness:   0.07,
			Metallic:    0.05,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
		bench = scenemodel.Material{
			Name:      "city_hardwood_slats",
			BaseColor: math3d.Vec4{X: 0.54, Y: 0.34, Z: 0.18, W: 1.0},
			Roughness: 0.52,
			Metallic:  0.04,
		}
		metal = scenemodel.Material{
			Name:      "city_stainless_hardware",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.78, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.92,
		}
		accent = scenemodel.Material{
			Name:      "city_transit_blue",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.42, Z: 0.78, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.14,
		}
		emissive = scenemodel.Material{
			Name:      "city_backlit_lightbox",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.95, Z: 0.98, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.02,
		}
		if lit {
			emissive.Emissive = math3d.Vec3{X: 1.80, Y: 1.92, Z: 2.10}
		}
	}

	if !lit {
		emissive.BaseColor = math3d.Vec4{
			X: emissive.BaseColor.X * 0.32,
			Y: emissive.BaseColor.Y * 0.32,
			Z: emissive.BaseColor.Z * 0.32,
			W: 1.0,
		}
		emissive.Roughness = 0.46
	}
	return
}

// --- Build & GLB Export ---

func mbsspBuild(opts mbsspOptions) (*scenemodel.Built, mbsspReport, error) {
	if opts.Material == "" {
		opts.Material = mbsspDefaultMaterialForStyle(opts.Style)
	}
	rng := mbsspNewRNG(opts.Seed)
	rig := mbsspNewRig()

	switch opts.Style {
	case mbsspStyleModern:
		mbsspBuildModern(rig, opts, rng)
	case mbsspStyleRural:
		mbsspBuildRural(rig, opts, rng)
	case mbsspStyleCyber:
		mbsspBuildCyber(rig, opts, rng)
	default:
		return nil, mbsspReport{}, fmt.Errorf("gen mesh busstop: unknown style %q", opts.Style)
	}

	// Ground cleanly so lowest baseplate rests at Y = 0.
	minY := math.Inf(1)
	for _, sm := range rig.allSubmeshes() {
		for _, p := range sm.positions {
			if y := float64(p.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(-minY)
		for _, sm := range rig.allSubmeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shiftY
			}
		}
	}

	frameMat, roofMat, glassMat, benchMat, metalMat, accentMat, emissiveMat := mbsspBuildMaterials(opts.Material, opts.Lit)
	type mbsspGroup struct {
		mesh *mbsspSubmesh
		mat  scenemodel.Material
	}
	groups := []mbsspGroup{
		{rig.frame, frameMat},
		{rig.roof, roofMat},
		{rig.glass, glassMat},
		{rig.bench, benchMat},
		{rig.metal, metalMat},
		{rig.accent, accentMat},
		{rig.emissive, emissiveMat},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bus_stop_shelter")
	if err := root.AddChild(node); err != nil {
		return nil, mbsspReport{}, fmt.Errorf("gen mesh busstop: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bus_stop_shelter": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bus_stop_shelter",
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

	rep := mbsspReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbsspCleanVec3(bMin),
		BoundsMax: mbsspCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbsspCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbsspWriteGLB(outPath string, opts mbsspOptions) (mbsspReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbsspReport{}, errors.New("gen mesh busstop: output path is required")
	}
	built, rep, err := mbsspBuild(opts)
	if err != nil {
		return mbsspReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbsspReport{}, fmt.Errorf("gen mesh busstop: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbsspReport{}, fmt.Errorf("gen mesh busstop: mkdir: %w", err)
	}
	if err := mbsspWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbsspReport{}, fmt.Errorf("gen mesh busstop: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mbsspWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbusstop-*.tmp")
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
