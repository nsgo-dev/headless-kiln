package meshho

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

var MeshhotdogcartCommand = &clikit.Command{
	Name:    "meshhotdogcart",
	Summary: "Generate procedural NYC hot-dog, pretzel, ice-cream, coffee, boardwalk, and taco vendor cart GLBs",
	Define:  mhdcDefine,
}

type mhdcResult struct {
	clikit.Result
	Output     string     `json:"output"`
	Preset     string     `json:"preset"`
	Color      string     `json:"color"`
	Scale      float64    `json:"scale"`
	Umbrella   bool       `json:"umbrella"`
	Condiments bool       `json:"condiments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mhdcOptions struct {
	preset     string
	scale      float64
	umbrella   bool
	condiments bool
	color      string
	seed       int64
}

func mhdcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		umbrella   bool
		condiments bool
		colorTheme string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", "nyc", "vendor cart `style`: nyc, pretzel, icecream, coffee, boardwalk, or taco; kiln gen mesh icecreamcart is the full version of icecream")
	fs.Float64Var(&scale, "scale", 1.0, "uniform `scale` factor (> 0)")
	fs.BoolVar(&umbrella, "umbrella", true, "include tall striped octagonal vendor umbrella or canopy")
	fs.BoolVar(&condiments, "condiments", true, "include ketchup/mustard bottles, napkin box, and beverage cooler")
	fs.StringVar(&colorTheme, "color", "", "umbrella and accent `color` theme: nyc, red, yellow, pink, or green (empty uses style default)")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hotdogcart takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hotdogcart needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "nyc", "pretzel", "icecream", "coffee", "boardwalk", "taco":
		default:
			return clikit.Usagef("-style must be nyc, pretzel, icecream, coffee, boardwalk, or taco, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		colorTheme = strings.ToLower(strings.TrimSpace(colorTheme))
		switch colorTheme {
		case "", "nyc", "red", "yellow", "pink", "green":
		default:
			return clikit.Usagef("-color must be nyc, red, yellow, pink, or green, got %q", colorTheme)
		}

		opts := mhdcOptions{
			preset:     preset,
			scale:      scale,
			umbrella:   umbrella,
			condiments: condiments,
			color:      colorTheme,
			seed:       seed,
		}

		rep, err := mhdcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshhotdogcart"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, umbrella=%t, condiments=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Color, doc.Scale, doc.Umbrella, doc.Condiments, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG & Palette
// ============================================================================

type mhdcRNG struct {
	state uint64
}

func mhdcNewRNG(seed int64) *mhdcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhdcRNG{state: s}
}

func (r *mhdcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mhdcRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mhdcRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mhdcPalette struct {
	colorName    string
	bodyColor    [3]float64
	bodyRough    float64
	bodyMetal    float64
	chromeColor  [3]float64
	umbrellaPri  [3]float64
	umbrellaSec  [3]float64
	rubberColor  [3]float64
	condimentRed [3]float64
	condimentYel [3]float64
	chalkColor   [3]float64
	glassColor   [3]float64
}

func mhdcResolveColorTheme(preset, requested string) string {
	if requested != "" {
		return requested
	}
	switch preset {
	case "nyc":
		return "nyc"
	case "pretzel":
		return "yellow"
	case "icecream":
		return "pink"
	case "coffee":
		return "green"
	case "boardwalk":
		return "red"
	case "taco":
		return "red"
	default:
		return "nyc"
	}
}

func mhdcBuildPalette(preset, colorTheme string) mhdcPalette {
	effColor := mhdcResolveColorTheme(preset, colorTheme)
	p := mhdcPalette{
		colorName:    effColor,
		bodyColor:    [3]float64{0.76, 0.78, 0.81}, // brushed stainless steel
		bodyRough:    0.28,
		bodyMetal:    0.85,
		chromeColor:  [3]float64{0.88, 0.90, 0.92},
		rubberColor:  [3]float64{0.06, 0.06, 0.07},
		condimentRed: [3]float64{0.62, 0.04, 0.04},
		condimentYel: [3]float64{0.82, 0.56, 0.04},
		chalkColor:   [3]float64{0.05, 0.06, 0.07},
		glassColor:   [3]float64{0.68, 0.84, 0.90},
	}

	switch preset {
	case "icecream":
		p.bodyColor = [3]float64{0.93, 0.91, 0.88} // glossy pastel cream-white enamel
		p.bodyRough = 0.22
		p.bodyMetal = 0.05
	case "coffee":
		p.bodyColor = [3]float64{0.24, 0.13, 0.07} // warm walnut timber panels
		p.bodyRough = 0.62
		p.bodyMetal = 0.0
	case "boardwalk":
		p.bodyColor = [3]float64{0.86, 0.82, 0.72} // painted boardwalk cream wood
		p.bodyRough = 0.52
		p.bodyMetal = 0.0
	}

	switch effColor {
	case "nyc":
		p.umbrellaPri = [3]float64{0.05, 0.16, 0.52} // iconic NYC royal blue
		p.umbrellaSec = [3]float64{0.90, 0.64, 0.05} // NYC taxi yellow
	case "red":
		p.umbrellaPri = [3]float64{0.64, 0.05, 0.05} // classic vendor crimson
		p.umbrellaSec = [3]float64{0.92, 0.90, 0.85} // crisp canvas white
	case "yellow":
		p.umbrellaPri = [3]float64{0.88, 0.60, 0.04} // warm golden yellow
		p.umbrellaSec = [3]float64{0.94, 0.91, 0.82} // cream stripe
	case "pink":
		p.umbrellaPri = [3]float64{0.85, 0.28, 0.48} // pastel strawberry pink
		p.umbrellaSec = [3]float64{0.95, 0.92, 0.91} // soft cream white
	case "green":
		p.umbrellaPri = [3]float64{0.05, 0.30, 0.14} // sidewalk cafe forest green
		p.umbrellaSec = [3]float64{0.92, 0.89, 0.82} // warm canvas cream
	}

	return p
}

// ============================================================================
// Geometry Builder Primitives
// ============================================================================

type mhdcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhdcBuckets struct {
	body         *mhdcSubmesh
	chrome       *mhdcSubmesh
	umbrellaPri  *mhdcSubmesh
	umbrellaSec  *mhdcSubmesh
	rubber       *mhdcSubmesh
	condimentRed *mhdcSubmesh
	condimentYel *mhdcSubmesh
	chalkboard   *mhdcSubmesh
	glass        *mhdcSubmesh
}

func mhdcNewBuckets() *mhdcBuckets {
	return &mhdcBuckets{
		body:         &mhdcSubmesh{},
		chrome:       &mhdcSubmesh{},
		umbrellaPri:  &mhdcSubmesh{},
		umbrellaSec:  &mhdcSubmesh{},
		rubber:       &mhdcSubmesh{},
		condimentRed: &mhdcSubmesh{},
		condimentYel: &mhdcSubmesh{},
		chalkboard:   &mhdcSubmesh{},
		glass:        &mhdcSubmesh{},
	}
}

func (b *mhdcBuckets) all() []*mhdcSubmesh {
	return []*mhdcSubmesh{
		b.body, b.chrome, b.umbrellaPri, b.umbrellaSec,
		b.rubber, b.condimentRed, b.condimentYel, b.chalkboard, b.glass,
	}
}

func mhdcV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mhdcV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mhdcNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mhdcCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func (s *mhdcSubmesh) addVert(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mhdcSubmesh) addTriFlat(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mhdcCross(e1x, e1y, e1z, e2x, e2y, e2z)
	n := mhdcNorm3(nx, ny, nz)
	i0 := s.addVert(mhdcV3(p0[0], p0[1], p0[2]), n, mhdcV2(uv0[0], uv0[1]))
	i1 := s.addVert(mhdcV3(p1[0], p1[1], p1[2]), n, mhdcV2(uv1[0], uv1[1]))
	i2 := s.addVert(mhdcV3(p2[0], p2[1], p2[2]), n, mhdcV2(uv2[0], uv2[1]))
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mhdcSubmesh) addQuadFlat(p0, p1, p2, p3 [3]float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mhdcCross(e1x, e1y, e1z, e2x, e2y, e2z)
	n := mhdcNorm3(nx, ny, nz)
	i0 := s.addVert(mhdcV3(p0[0], p0[1], p0[2]), n, mhdcV2(0, 0))
	i1 := s.addVert(mhdcV3(p1[0], p1[1], p1[2]), n, mhdcV2(1, 0))
	i2 := s.addVert(mhdcV3(p2[0], p2[1], p2[2]), n, mhdcV2(1, 1))
	i3 := s.addVert(mhdcV3(p3[0], p3[1], p3[2]), n, mhdcV2(0, 1))
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mhdcSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mhdcRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, sn := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*sn, y*sn+z*c
	}
	if ry != 0 {
		c, sn := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*sn, -x*sn+z*c
	}
	if rz != 0 {
		c, sn := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*sn, x*sn+y*c
	}
	return x, y, z
}

func (s *mhdcSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, // 0
		{hx, -hy, -hz},  // 1
		{hx, hy, -hz},   // 2
		{-hx, hy, -hz},  // 3
		{-hx, -hy, hz},  // 4
		{hx, -hy, hz},   // 5
		{hx, hy, hz},    // 6
		{-hx, hy, hz},   // 7
	}
	for i := range corners {
		x, y, z := mhdcRotateXYZ(corners[i][0], corners[i][1], corners[i][2], rx, ry, rz)
		corners[i] = [3]float64{cx + x, cy + y, cz + z}
	}
	// 6 faces with outward CCW winding.
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		s.addQuadFlat(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]])
	}
}

func (s *mhdcSubmesh) addCylinderY(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	nySlope := dr / slopeLen
	nrSlope := height / slopeLen

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhdcNorm3(ca*nrSlope, nySlope, sa*nrSlope)
		s.addVert(mhdcV3(cx+ca*rBot, y0, cz+sa*rBot), n, mhdcV2(u, 0))
		s.addVert(mhdcV3(cx+ca*rTop, y1, cz+sa*rTop), n, mhdcV2(u, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i1, i3, i0, i3, i2)
	}
	if capBot && rBot > 1e-6 {
		nDown := math3d.Vec3{Y: -1}
		center := s.addVert(mhdcV3(cx, y0, cz), nDown, mhdcV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mhdcV3(cx+ca*rBot, y0, cz+sa*rBot), nDown, mhdcV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && rTop > 1e-6 {
		nUp := math3d.Vec3{Y: 1}
		center := s.addVert(mhdcV3(cx, y1, cz), nUp, mhdcV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mhdcV3(cx+ca*rTop, y1, cz+sa*rTop), nUp, mhdcV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

func (s *mhdcSubmesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Build orthonormal basis (u, v, axis).
	upx, upy, upz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		upx, upy, upz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mhdcCross(upy, upz, upx, ax, ay, az)
	// Recompute cleanly with standard cross(up, a).
	ux, uy, uz = mhdcCross(upx, upy, upz, ax, ay, az)
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx, vy, vz := mhdcCross(ax, ay, az, ux, uy, uz)

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		n := mhdcNorm3(rx, ry, rz)
		s.addVert(mhdcV3(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0), n, mhdcV2(frac, 0))
		s.addVert(mhdcV3(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1), n, mhdcV2(frac, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}
	if capEnds && r0 > 1e-6 {
		n0 := mhdcNorm3(-ax, -ay, -az)
		c0 := s.addVert(mhdcV3(p0[0], p0[1], p0[2]), n0, mhdcV2(0.5, 0.5))
		rs := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx, ry, rz := ca*ux+sa*vx, ca*uy+sa*vy, ca*uz+sa*vz
			s.addVert(mhdcV3(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0), n0, mhdcV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, c0, rs+uint32(i+1), rs+uint32(i))
		}
	}
	if capEnds && r1 > 1e-6 {
		n1 := mhdcNorm3(ax, ay, az)
		c1 := s.addVert(mhdcV3(p1[0], p1[1], p1[2]), n1, mhdcV2(0.5, 0.5))
		rs := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx, ry, rz := ca*ux+sa*vx, ca*uy+sa*vy, ca*uz+sa*vz
			s.addVert(mhdcV3(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1), n1, mhdcV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, c1, rs+uint32(i), rs+uint32(i+1))
		}
	}
}

// addTorus adds a torus centered at (cx, cy, cz) whose hole axis is 'x', 'y', or 'z'.
func (s *mhdcSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis byte) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			rr := majorR + minorR*cp
			// Default hole axis = Z (wheel lying in XY plane).
			lx := rr * ct
			ly := rr * st
			lz := minorR * sp
			nx := cp * ct
			ny := cp * st
			nz := sp

			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case 'x':
				// Wheel lying in YZ plane (hole along X).
				px, py, pz = lz, ly, lx
				rnx, rny, rnz = nz, ny, nx
			case 'y':
				// Ring lying in XZ plane (hole along Y).
				px, py, pz = lx, lz, ly
				rnx, rny, rnz = nx, nz, ny
			default:
				// Wheel lying in XY plane (hole along Z).
				px, py, pz = lx, ly, lz
				rnx, rny, rnz = nx, ny, nz
			}
			s.addVert(mhdcV3(cx+px, cy+py, cz+pz), mhdcNorm3(rnx, rny, rnz), mhdcV2(u, v))
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			c := b + 1
			d := a + 1
			if axis == 'x' || axis == 'y' {
				s.indices = append(s.indices, a, d, c, a, c, b)
			} else {
				s.indices = append(s.indices, a, b, c, a, c, d)
			}
		}
	}
}

func (s *mhdcSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 3 || lonSegs < 3 {
		return
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(lonSegs + 1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			s.addVert(
				mhdcV3(cx+rx*dx, cy+ry*dy, cz+rz*dz),
				mhdcNorm3(dx/math.Max(rx, 1e-6), dy/math.Max(ry, 1e-6), dz/math.Max(rz, 1e-6)),
				mhdcV2(u, v),
			)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			c := b + 1
			d := a + 1
			s.indices = append(s.indices, a, d, c, a, c, b)
		}
	}
}

// ============================================================================
// Reusable Vendor Cart Component Builders
// ============================================================================

// mhdcAddSpokedWheel adds a bicycle-style spoked wheel centered at (cx, cy, cz)
// with axle along axis ('z' for standard side wheels, 'x' for sideways).
func mhdcAddSpokedWheel(b *mhdcBuckets, cx, cy, cz, radius, tireR float64, spokes int, axis byte) {
	rimR := radius - tireR
	b.rubber.addTorus(cx, cy, cz, rimR, tireR, 24, 10, axis)
	b.chrome.addTorus(cx, cy, cz, rimR-tireR*0.65, tireR*0.35, 20, 8, axis)

	hubHalf := tireR * 1.4
	if axis == 'z' {
		b.chrome.addCylinderAxis([3]float64{cx, cy, cz - hubHalf}, [3]float64{cx, cy, cz + hubHalf}, tireR*0.75, tireR*0.75, 12, true)
	} else {
		b.chrome.addCylinderAxis([3]float64{cx - hubHalf, cy, cz}, [3]float64{cx + hubHalf, cy, cz}, tireR*0.75, tireR*0.75, 12, true)
	}

	spokeR := math.Max(0.004, tireR*0.14)
	for i := 0; i < spokes; i++ {
		ang := float64(i) / float64(spokes) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		outer := rimR - tireR*0.65
		var p1 [3]float64
		if axis == 'z' {
			p1 = [3]float64{cx + ca*outer, cy + sa*outer, cz}
		} else {
			p1 = [3]float64{cx, cy + sa*outer, cz + ca*outer}
		}
		b.chrome.addCylinderAxis([3]float64{cx, cy, cz}, p1, spokeR, spokeR, 6, false)
	}
}

// mhdcAddSwivelCaster adds a grounded front caster wheel and chrome fork reaching topY.
func mhdcAddSwivelCaster(b *mhdcBuckets, cx, cz, wheelR, topY float64, yaw float64) {
	tireR := wheelR * 0.28
	b.rubber.addTorus(cx, wheelR, cz, wheelR-tireR, tireR, 16, 8, 'z')
	b.chrome.addCylinderAxis([3]float64{cx, wheelR, cz - tireR*1.6}, [3]float64{cx, wheelR, cz + tireR*1.6}, wheelR*0.22, wheelR*0.22, 10, true)

	// Fork arms and vertical leg post.
	forkTop := wheelR*2.0 + 0.04
	for _, sz := range []float64{-1, 1} {
		offZ := sz * tireR * 1.45
		b.chrome.addCylinderAxis([3]float64{cx, wheelR, cz + offZ}, [3]float64{cx + math.Sin(yaw)*0.015, forkTop, cz + offZ*0.5}, 0.010, 0.010, 8, true)
	}
	b.chrome.addCylinderY(cx, forkTop-0.01, cz, 0.024, 0.024, 0.02, 12, true, true)
	if topY > forkTop {
		b.chrome.addCylinderY(cx, forkTop, cz, 0.018, 0.018, topY-forkTop, 10, true, true)
	}
}

// mhdcAddPushHandle adds a tubular chrome push handlebar with rubber grips on the -X end.
func mhdcAddPushHandle(b *mhdcBuckets, cartLeftX, mountY, handleY, halfWidth float64) {
	handleX := cartLeftX - 0.24
	for _, sz := range []float64{-1, 1} {
		z := sz * halfWidth
		b.chrome.addCylinderAxis([3]float64{cartLeftX, mountY, z}, [3]float64{handleX, handleY, z}, 0.016, 0.016, 10, true)
		b.chrome.addCylinderAxis([3]float64{cartLeftX, mountY - 0.14, z}, [3]float64{handleX + 0.04, handleY - 0.03, z}, 0.012, 0.012, 8, true)
	}
	// Crossbar + rubber grips.
	b.chrome.addCylinderAxis([3]float64{handleX, handleY, -halfWidth}, [3]float64{handleX, handleY, halfWidth}, 0.016, 0.016, 10, true)
	b.rubber.addCylinderAxis([3]float64{handleX, handleY, -halfWidth * 0.85}, [3]float64{handleX, handleY, -halfWidth * 0.25}, 0.022, 0.022, 10, true)
	b.rubber.addCylinderAxis([3]float64{handleX, handleY, halfWidth * 0.25}, [3]float64{handleX, handleY, halfWidth * 0.85}, 0.022, 0.022, 10, true)
}

// mhdcAddOctagonalUmbrella adds a tall chrome pole and alternating-stripe 8-gore vendor umbrella.
func mhdcAddOctagonalUmbrella(b *mhdcBuckets, px, baseY, pz, poleTopY, radius, canopyDrop, valanceH float64) {
	// Pole and mounting collar.
	b.chrome.addCylinderY(px, baseY, pz, 0.024, 0.022, poleTopY-baseY, 12, true, true)
	b.chrome.addCylinderY(px, baseY, pz, 0.042, 0.036, 0.06, 12, true, true)

	apexY := poleTopY + 0.04
	eaveY := apexY - canopyDrop
	const panels = 8

	// Finial cap at apex.
	b.condimentRed.addSphere(px, apexY+0.045, pz, 0.042, 0.052, 0.042, 8, 12)

	// Under-canopy runner hub & 8 chrome ribs.
	runnerY := eaveY - 0.14
	b.chrome.addCylinderY(px, runnerY-0.02, pz, 0.036, 0.036, 0.05, 10, true, true)

	thick := 0.012
	for i := 0; i < panels; i++ {
		a0 := float64(i) / float64(panels) * 2 * math.Pi
		a1 := float64(i+1) / float64(panels) * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		sub := b.umbrellaPri
		if i%2 == 1 {
			sub = b.umbrellaSec
		}

		// Top face of gore (CCW looking from above).
		apexTop := [3]float64{px, apexY, pz}
		p0Top := [3]float64{px + radius*c0, eaveY, pz + radius*s0}
		p1Top := [3]float64{px + radius*c1, eaveY, pz + radius*s1}
		sub.addTriFlat(apexTop, p1Top, p0Top, [2]float64{0.5, 1}, [2]float64{1, 0}, [2]float64{0, 0})

		// Underside face so canopy is solid from below.
		apexBot := [3]float64{px, apexY - thick, pz}
		p0Bot := [3]float64{px + radius*c0, eaveY - thick, pz + radius*s0}
		p1Bot := [3]float64{px + radius*c1, eaveY - thick, pz + radius*s1}
		sub.addTriFlat(apexBot, p0Bot, p1Bot, [2]float64{0.5, 1}, [2]float64{0, 0}, [2]float64{1, 0})

		// Hanging valance flap around outer perimeter (double-sided thin panel).
		if valanceH > 0 {
			v0 := [3]float64{p0Top[0], eaveY - valanceH, p0Top[2]}
			v1 := [3]float64{p1Top[0], eaveY - valanceH, p1Top[2]}
			sub.addQuadFlat(p0Top, p1Top, v1, v0)
			// Inner face slightly inset.
			inR := radius - 0.008
			vi0Top := [3]float64{px + inR*c0, eaveY, pz + inR*s0}
			vi1Top := [3]float64{px + inR*c1, eaveY, pz + inR*s1}
			vi0Bot := [3]float64{px + inR*c0, eaveY - valanceH, pz + inR*s0}
			vi1Bot := [3]float64{px + inR*c1, eaveY - valanceH, pz + inR*s1}
			sub.addQuadFlat(vi1Top, vi0Top, vi0Bot, vi1Bot)
		}

		// Chrome rib + spreader strut.
		b.chrome.addCylinderAxis([3]float64{px, apexY - 0.02, pz}, [3]float64{px + radius*0.96*c0, eaveY - 0.015, pz + radius*0.96*s0}, 0.008, 0.006, 6, false)
		b.chrome.addCylinderAxis([3]float64{px, runnerY, pz}, [3]float64{px + radius*0.48*c0, (apexY+eaveY)*0.5 - 0.02, pz + radius*0.48*s0}, 0.007, 0.007, 6, false)
	}
}

// mhdcAddPitchedAwning adds a 4-post rectangular striped canvas awning canopy.
func mhdcAddPitchedAwning(b *mhdcBuckets, cx, baseY, cz, width, depth, eaveY, peakH, valanceH float64, stripes int) {
	hw, hd := width*0.5, depth*0.5
	postX := hw - 0.06
	postZ := hd - 0.06
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.chrome.addCylinderY(cx+sx*postX, baseY, cz+sz*postZ, 0.018, 0.018, eaveY-baseY, 10, true, true)
		}
	}
	// Perimeter frame rails.
	b.chrome.addCylinderAxis([3]float64{cx - postX, eaveY, cz + postZ}, [3]float64{cx + postX, eaveY, cz + postZ}, 0.014, 0.014, 8, false)
	b.chrome.addCylinderAxis([3]float64{cx - postX, eaveY, cz - postZ}, [3]float64{cx + postX, eaveY, cz - postZ}, 0.014, 0.014, 8, false)
	b.chrome.addCylinderAxis([3]float64{cx - postX, eaveY, cz - postZ}, [3]float64{cx - postX, eaveY, cz + postZ}, 0.014, 0.014, 8, false)
	b.chrome.addCylinderAxis([3]float64{cx + postX, eaveY, cz - postZ}, [3]float64{cx + postX, eaveY, cz + postZ}, 0.014, 0.014, 8, false)

	// Alternating stripe roof panels (front +Z slope and rear -Z slope).
	if stripes < 2 {
		stripes = 6
	}
	sw := width / float64(stripes)
	peakY := eaveY + peakH
	thick := 0.014
	for i := 0; i < stripes; i++ {
		x0 := cx - hw + float64(i)*sw
		x1 := x0 + sw
		sub := b.umbrellaPri
		if i%2 == 1 {
			sub = b.umbrellaSec
		}
		// Front slope (+Z).
		sub.addQuadFlat([3]float64{x0, peakY, cz}, [3]float64{x0, eaveY, cz + hd}, [3]float64{x1, eaveY, cz + hd}, [3]float64{x1, peakY, cz})
		sub.addQuadFlat([3]float64{x1, peakY - thick, cz}, [3]float64{x1, eaveY - thick, cz + hd}, [3]float64{x0, eaveY - thick, cz + hd}, [3]float64{x0, peakY - thick, cz})
		// Back slope (-Z).
		sub.addQuadFlat([3]float64{x1, peakY, cz}, [3]float64{x1, eaveY, cz - hd}, [3]float64{x0, eaveY, cz - hd}, [3]float64{x0, peakY, cz})
		sub.addQuadFlat([3]float64{x0, peakY - thick, cz}, [3]float64{x0, eaveY - thick, cz - hd}, [3]float64{x1, eaveY - thick, cz - hd}, [3]float64{x1, peakY - thick, cz})

		// Front and back hanging valance flaps.
		if valanceH > 0 {
			sub.addQuadFlat([3]float64{x0, eaveY, cz + hd}, [3]float64{x0, eaveY - valanceH, cz + hd}, [3]float64{x1, eaveY - valanceH, cz + hd}, [3]float64{x1, eaveY, cz + hd})
			sub.addQuadFlat([3]float64{x1, eaveY, cz - hd}, [3]float64{x1, eaveY - valanceH, cz - hd}, [3]float64{x0, eaveY - valanceH, cz - hd}, [3]float64{x0, eaveY, cz - hd})
		}
	}
	// Side gable triangles.
	b.umbrellaPri.addTriFlat([3]float64{cx - hw, eaveY, cz - hd}, [3]float64{cx - hw, eaveY, cz + hd}, [3]float64{cx - hw, peakY, cz}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	b.umbrellaPri.addTriFlat([3]float64{cx + hw, eaveY, cz + hd}, [3]float64{cx + hw, eaveY, cz - hd}, [3]float64{cx + hw, peakY, cz}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
}

// mhdcAddSqueezeBottle adds a condiment squeeze bottle (body + shoulder + nozzle) at (x, y, z).
func mhdcAddSqueezeBottle(sub *mhdcSubmesh, x, y, z float64) {
	sub.addCylinderY(x, y, z, 0.032, 0.032, 0.14, 12, true, true)
	sub.addCylinderY(x, y+0.14, z, 0.032, 0.018, 0.025, 12, false, true)
	sub.addCylinderY(x, y+0.165, z, 0.014, 0.005, 0.045, 10, false, true)
}

// mhdcAddCondiments adds ketchup/mustard bottles, chrome napkin box, and red soda cooler.
func mhdcAddCondiments(b *mhdcBuckets, trayX, counterY, trayZ, coolerX, coolerY, coolerZ float64, rng *mhdcRNG) {
	// Shallow chrome condiment caddy tray.
	b.chrome.addBox(trayX, counterY+0.012, trayZ, 0.30, 0.024, 0.18)

	// Red ketchup and yellow mustard squeeze bottles with deterministic micro-jitter.
	kx := trayX - 0.085 + rng.rangeFloat(-0.010, 0.010)
	kz := trayZ + rng.rangeFloat(-0.015, 0.015)
	mhdcAddSqueezeBottle(b.condimentRed, kx, counterY+0.024, kz)

	mx := trayX - 0.005 + rng.rangeFloat(-0.010, 0.010)
	mz := trayZ + rng.rangeFloat(-0.015, 0.015)
	mhdcAddSqueezeBottle(b.condimentYel, mx, counterY+0.024, mz)

	// Chrome napkin dispenser box with dark slot.
	nx := trayX + 0.095
	b.chrome.addBox(nx, counterY+0.088, trayZ, 0.095, 0.13, 0.115)
	b.chalkboard.addBox(nx, counterY+0.095, trayZ+0.059, 0.065, 0.075, 0.004)

	// Insulated beverage cooler box (red body, white lid, chrome latch & handles).
	b.condimentRed.addBox(coolerX, coolerY+0.17, coolerZ, 0.36, 0.34, 0.44)
	b.umbrellaSec.addBox(coolerX, coolerY+0.36, coolerZ, 0.38, 0.045, 0.46)
	b.chrome.addBox(coolerX, coolerY+0.34, coolerZ+0.23, 0.06, 0.04, 0.016)
	b.chrome.addBox(coolerX-0.19, coolerY+0.26, coolerZ, 0.02, 0.025, 0.14)
	b.chrome.addBox(coolerX+0.19, coolerY+0.26, coolerZ, 0.02, 0.025, 0.14)
}

// mhdcAddChalkboardSign adds a framed chalkboard menu/price sign mounted on the front (+Z) face.
func mhdcAddChalkboardSign(b *mhdcBuckets, cx, cy, z, w, h float64) {
	b.chrome.addBox(cx, cy, z, w+0.04, h+0.04, 0.022)
	b.chalkboard.addBox(cx, cy, z+0.011, w, h, 0.010)
	// Chalk ledge strip at bottom.
	b.chrome.addBox(cx, cy-h*0.5-0.012, z+0.025, w+0.04, 0.014, 0.032)
}

// ============================================================================
// Preset Builders
// ============================================================================

// mhdcBuildNYC builds the iconic NYC stainless-steel sidewalk hot-dog pushcart.
func mhdcBuildNYC(b *mhdcBuckets, opts mhdcOptions, rng *mhdcRNG) {
	// Grounded twin spoked bicycle wheels (left/right sides) + front swivel caster.
	wheelR := 0.34
	axleX := -0.14
	bodyBaseY := 0.34
	bodyH := 0.64
	counterY := bodyBaseY + bodyH // 0.98m
	bodyLen := 1.38
	bodyDep := 0.68

	mhdcAddSpokedWheel(b, axleX, wheelR, bodyDep*0.5+0.07, wheelR, 0.032, 12, 'z')
	mhdcAddSpokedWheel(b, axleX, wheelR, -(bodyDep*0.5 + 0.07), wheelR, 0.032, 12, 'z')
	b.chrome.addCylinderAxis([3]float64{axleX, wheelR, -(bodyDep*0.5 + 0.10)}, [3]float64{axleX, wheelR, bodyDep*0.5 + 0.10}, 0.018, 0.018, 10, true)

	casterYaw := rng.rangeFloat(-0.25, 0.25)
	mhdcAddSwivelCaster(b, bodyLen*0.36, 0, 0.085, bodyBaseY+0.02, casterYaw)
	// Rear fold-down stabilizer leg near push handle.
	b.chrome.addCylinderY(-bodyLen*0.42, 0.02, bodyDep*0.34, 0.014, 0.014, bodyBaseY, 8, true, true)
	b.chrome.addCylinderY(-bodyLen*0.42, 0.02, -bodyDep*0.34, 0.014, 0.014, bodyBaseY, 8, true, true)
	b.rubber.addCylinderY(-bodyLen*0.42, 0, bodyDep*0.34, 0.022, 0.022, 0.025, 8, true, true)
	b.rubber.addCylinderY(-bodyLen*0.42, 0, -bodyDep*0.34, 0.022, 0.022, 0.025, 8, true, true)

	// Main brushed stainless-steel cart body and lower storage tray.
	b.body.addBox(0, bodyBaseY+bodyH*0.5, 0, bodyLen, bodyH, bodyDep)
	b.chrome.addBox(0, counterY+0.018, 0, bodyLen+0.06, 0.036, bodyDep+0.06)
	b.body.addBox(0.18, bodyBaseY-0.08, 0, 0.62, 0.03, bodyDep*0.82)

	// Side protective bumper rails.
	b.chrome.addBox(0, bodyBaseY+0.12, bodyDep*0.5+0.015, bodyLen+0.04, 0.026, 0.022)
	b.chrome.addBox(0, bodyBaseY+0.12, -(bodyDep*0.5 + 0.015), bodyLen+0.04, 0.026, 0.022)

	// 3 steam-well bays on top counter with hinged chrome lids (middle lid slightly propped open).
	wellBaseY := counterY + 0.036
	lidTilt := rng.rangeFloat(0.28, 0.48)
	for i := 0; i < 3; i++ {
		wx := -0.42 + float64(i)*0.27
		b.chrome.addBox(wx, wellBaseY+0.018, -0.05, 0.23, 0.036, 0.34)
		if i == 1 {
			// Propped open lid showing golden buns/dogs inside.
			b.condimentYel.addBox(wx, wellBaseY+0.028, -0.05, 0.18, 0.024, 0.26)
			b.chrome.addRotatedBox(wx, wellBaseY+0.095, -0.17, 0.22, 0.014, 0.30, -lidTilt, 0, 0)
		} else {
			b.chrome.addBox(wx, wellBaseY+0.044, -0.05, 0.22, 0.016, 0.32)
			b.chrome.addBox(wx, wellBaseY+0.066, 0.05, 0.08, 0.016, 0.018)
		}
	}

	// Front glass sneeze guard with chrome corner posts.
	guardH := 0.26
	for _, gx := range []float64{-0.56, 0.18} {
		b.chrome.addCylinderY(gx, wellBaseY, bodyDep*0.44, 0.010, 0.010, guardH, 8, true, true)
	}
	b.glass.addBox(-0.19, wellBaseY+guardH*0.5, bodyDep*0.44, 0.74, guardH-0.02, 0.012)
	b.chrome.addBox(-0.19, wellBaseY+guardH, bodyDep*0.44, 0.76, 0.018, 0.024)

	// Front chalkboard menu/price sign.
	mhdcAddChalkboardSign(b, 0.10, bodyBaseY+bodyH*0.52, bodyDep*0.5+0.012, 0.62, 0.36)

	// Rear push handlebar.
	mhdcAddPushHandle(b, -bodyLen*0.5, counterY-0.08, counterY+0.06, bodyDep*0.40)

	// Condiments & side soda cooler.
	if opts.condiments {
		mhdcAddCondiments(b, 0.44, wellBaseY, 0.08, bodyLen*0.5+0.19, bodyBaseY+0.16, 0, rng)
	}

	// Iconic tall striped octagonal umbrella.
	if opts.umbrella {
		mhdcAddOctagonalUmbrella(b, 0.02, wellBaseY, -0.22, 2.26, 1.04, 0.32, 0.15)
	}
}

// mhdcBuildPretzel builds a street-vendor warm-pretzel glass showcase pushcart.
func mhdcBuildPretzel(b *mhdcBuckets, opts mhdcOptions, rng *mhdcRNG) {
	wheelR := 0.32
	bodyBaseY := 0.32
	bodyH := 0.56
	counterY := bodyBaseY + bodyH // 0.88m
	bodyLen := 1.18
	bodyDep := 0.64

	mhdcAddSpokedWheel(b, -0.10, wheelR, bodyDep*0.5+0.06, wheelR, 0.030, 12, 'z')
	mhdcAddSpokedWheel(b, -0.10, wheelR, -(bodyDep*0.5 + 0.06), wheelR, 0.030, 12, 'z')
	b.chrome.addCylinderAxis([3]float64{-0.10, wheelR, -(bodyDep*0.5 + 0.09)}, [3]float64{-0.10, wheelR, bodyDep*0.5 + 0.09}, 0.016, 0.016, 10, true)

	// Twin front swivel casters.
	for _, sz := range []float64{-1, 1} {
		mhdcAddSwivelCaster(b, bodyLen*0.36, sz*bodyDep*0.34, 0.075, bodyBaseY+0.02, rng.rangeFloat(-0.2, 0.2))
	}

	// Stainless lower warmer box with vent louvers.
	b.body.addBox(0, bodyBaseY+bodyH*0.5, 0, bodyLen, bodyH, bodyDep)
	b.chrome.addBox(0, counterY+0.018, 0, bodyLen+0.05, 0.036, bodyDep+0.05)
	for i := 0; i < 4; i++ {
		ly := bodyBaseY + 0.14 + float64(i)*0.07
		b.chalkboard.addBox(-0.34, ly, bodyDep*0.5+0.008, 0.26, 0.022, 0.010)
	}

	// Tall 4-sided glass pretzel display showcase with chrome corner frame.
	caseBaseY := counterY + 0.036
	caseH := 0.62
	caseLen := 0.78
	caseDep := 0.52
	caseCX := -0.06

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.chrome.addBox(caseCX+sx*caseLen*0.5, caseBaseY+caseH*0.5, sz*caseDep*0.5, 0.026, caseH, 0.026)
		}
	}
	// Top showcase roof frame.
	b.chrome.addBox(caseCX, caseBaseY+caseH+0.018, 0, caseLen+0.04, 0.036, caseDep+0.04)
	// Four glass walls.
	b.glass.addBox(caseCX, caseBaseY+caseH*0.5, caseDep*0.5, caseLen-0.02, caseH-0.02, 0.012)
	b.glass.addBox(caseCX, caseBaseY+caseH*0.5, -caseDep*0.5, caseLen-0.02, caseH-0.02, 0.012)
	b.glass.addBox(caseCX-caseLen*0.5, caseBaseY+caseH*0.5, 0, 0.012, caseH-0.02, caseDep-0.02)
	b.glass.addBox(caseCX+caseLen*0.5, caseBaseY+caseH*0.5, 0, 0.012, caseH-0.02, caseDep-0.02)

	// Horizontal hanging rods & golden salted pretzels inside the showcase.
	rodY := caseBaseY + caseH - 0.12
	for _, rz := range []float64{-0.11, 0.11} {
		b.chrome.addCylinderAxis([3]float64{caseCX - caseLen*0.46, rodY, rz}, [3]float64{caseCX + caseLen*0.46, rodY, rz}, 0.009, 0.009, 8, false)
		for i := 0; i < 4; i++ {
			px := caseCX - 0.25 + float64(i)*0.165
			py := rodY - 0.11 + rng.rangeFloat(-0.012, 0.012)
			// Golden pretzel loop + crossed dough arms.
			b.condimentYel.addTorus(px, py, rz, 0.068, 0.017, 16, 8, 'z')
			b.condimentYel.addRotatedBox(px, py-0.01, rz, 0.11, 0.022, 0.024, 0, 0, 0.45)
			b.condimentYel.addRotatedBox(px, py-0.01, rz, 0.11, 0.022, 0.024, 0, 0, -0.45)
		}
	}
	// Bottom warming rack with stacked pretzels.
	b.chrome.addBox(caseCX, caseBaseY+0.04, 0, caseLen-0.08, 0.014, caseDep-0.08)
	for i := 0; i < 3; i++ {
		px := caseCX - 0.20 + float64(i)*0.20
		b.condimentYel.addTorus(px, caseBaseY+0.075, 0.02, 0.065, 0.016, 14, 8, 'y')
	}

	// Front price board & rear push handle.
	mhdcAddChalkboardSign(b, 0.16, bodyBaseY+bodyH*0.52, bodyDep*0.5+0.012, 0.50, 0.34)
	mhdcAddPushHandle(b, -bodyLen*0.5, counterY-0.06, counterY+0.08, bodyDep*0.38)

	if opts.condiments {
		mhdcAddCondiments(b, 0.45, caseBaseY, 0.04, bodyLen*0.5+0.18, bodyBaseY+0.14, 0, rng)
	}
	if opts.umbrella {
		mhdcAddOctagonalUmbrella(b, 0.36, caseBaseY, -0.18, 2.22, 0.98, 0.28, 0.14)
	}
}

// mhdcBuildIceCream builds a pastel tricycle freezer-chest ice-cream street vendor cart.
func mhdcBuildIceCream(b *mhdcBuckets, opts mhdcOptions, rng *mhdcRNG) {
	frontWheelR := 0.32
	rearWheelR := 0.30
	chestBaseY := 0.34
	chestH := 0.58
	chestTopY := chestBaseY + chestH // 0.92m
	chestLen := 0.94
	chestDep := 0.72
	chestCX := 0.28

	// Twin front tricycle spoked wheels flanking the insulated freezer chest.
	mhdcAddSpokedWheel(b, chestCX, frontWheelR, chestDep*0.5+0.07, frontWheelR, 0.030, 12, 'z')
	mhdcAddSpokedWheel(b, chestCX, frontWheelR, -(chestDep*0.5 + 0.07), frontWheelR, 0.030, 12, 'z')
	b.chrome.addCylinderAxis([3]float64{chestCX, frontWheelR, -(chestDep*0.5 + 0.10)}, [3]float64{chestCX, frontWheelR, chestDep*0.5 + 0.10}, 0.018, 0.018, 10, true)

	// Rear bicycle drive wheel & tubular tricycle frame.
	rearX := -0.78
	mhdcAddSpokedWheel(b, rearX, rearWheelR, 0, rearWheelR, 0.030, 12, 'z')

	// Frame tubes from chest underside to seat post and rear axle.
	seatPostX := -0.36
	seatY := 0.90
	bbY := 0.32
	b.chrome.addCylinderAxis([3]float64{chestCX - chestLen*0.48, chestBaseY + 0.06, 0}, [3]float64{seatPostX, bbY, 0}, 0.020, 0.020, 8, true)
	b.chrome.addCylinderAxis([3]float64{seatPostX, bbY, 0}, [3]float64{seatPostX - 0.08, seatY, 0}, 0.018, 0.016, 8, true)
	// Rear triangle stays.
	for _, sz := range []float64{-1, 1} {
		b.chrome.addCylinderAxis([3]float64{seatPostX, bbY, sz * 0.04}, [3]float64{rearX, rearWheelR, sz * 0.055}, 0.012, 0.012, 8, false)
		b.chrome.addCylinderAxis([3]float64{seatPostX - 0.06, seatY - 0.16, sz * 0.03}, [3]float64{rearX, rearWheelR, sz * 0.055}, 0.012, 0.012, 8, false)
	}
	// Bicycle saddle & pedals.
	b.rubber.addSphere(seatPostX-0.08, seatY+0.03, 0, 0.12, 0.035, 0.075, 8, 12)
	b.chrome.addCylinderAxis([3]float64{seatPostX, bbY, -0.14}, [3]float64{seatPostX, bbY, 0.14}, 0.012, 0.012, 8, true)
	b.rubber.addBox(seatPostX, bbY-0.02, 0.15, 0.09, 0.024, 0.06)
	b.rubber.addBox(seatPostX, bbY+0.02, -0.15, 0.09, 0.024, 0.06)

	// Swept tricycle steering handlebar + chrome vendor bell.
	stemX := chestCX - chestLen*0.5 - 0.04
	b.chrome.addCylinderY(stemX, chestBaseY+0.25, 0, 0.018, 0.016, 0.72, 10, true, true)
	b.chrome.addCylinderAxis([3]float64{stemX, chestTopY + 0.08, -0.26}, [3]float64{stemX, chestTopY + 0.08, 0.26}, 0.014, 0.014, 8, true)
	b.rubber.addCylinderAxis([3]float64{stemX, chestTopY + 0.08, -0.27}, [3]float64{stemX, chestTopY + 0.08, -0.16}, 0.020, 0.020, 8, true)
	b.rubber.addCylinderAxis([3]float64{stemX, chestTopY + 0.08, 0.16}, [3]float64{stemX, chestTopY + 0.08, 0.27}, 0.020, 0.020, 8, true)
	// Iconic chrome handlebar bell dome.
	b.chrome.addSphere(stemX+0.01, chestTopY+0.12, 0.12, 0.032, 0.026, 0.032, 8, 12)

	// Insulated pastel freezer chest with colored accent stripe band.
	b.body.addBox(chestCX, chestBaseY+chestH*0.5, 0, chestLen, chestH, chestDep)
	b.umbrellaPri.addBox(chestCX, chestBaseY+chestH*0.5, 0, chestLen+0.016, 0.14, chestDep+0.016)
	b.chrome.addBox(chestCX, chestTopY+0.018, 0, chestLen+0.04, 0.036, chestDep+0.04)

	// Twin insulated top flip lids with chrome handles.
	lidY := chestTopY + 0.048
	for _, lx := range []float64{chestCX - 0.22, chestCX + 0.22} {
		b.body.addBox(lx, lidY, 0, 0.40, 0.032, chestDep-0.08)
		b.chrome.addBox(lx, lidY+0.028, 0.22, 0.12, 0.018, 0.020)
	}

	// Front menu board on +Z side of freezer chest.
	mhdcAddChalkboardSign(b, chestCX, chestBaseY+chestH*0.50, chestDep*0.5+0.016, 0.56, 0.30)

	if opts.condiments {
		// Side tray with syrup bottles, cone tube dispenser, and napkin holder.
		trayX := chestCX + chestLen*0.5 + 0.12
		b.chrome.addBox(trayX, chestTopY-0.02, 0, 0.24, 0.024, 0.46)
		mhdcAddSqueezeBottle(b.condimentRed, trayX, chestTopY-0.008, -0.14+rng.rangeFloat(-0.01, 0.01))
		mhdcAddSqueezeBottle(b.condimentYel, trayX, chestTopY-0.008, -0.05+rng.rangeFloat(-0.01, 0.01))
		// Acrylic ice-cream cone dispenser cylinder.
		b.glass.addCylinderY(trayX, chestTopY-0.008, 0.12, 0.045, 0.045, 0.28, 12, true, true)
		b.chrome.addCylinderY(trayX, chestTopY+0.27, 0.12, 0.048, 0.048, 0.02, 12, true, true)
	}

	if opts.umbrella {
		mhdcAddOctagonalUmbrella(b, chestCX, chestTopY+0.03, -0.22, 2.24, 1.02, 0.30, 0.15)
	}
}

// mhdcBuildCoffee builds an urban morning sidewalk espresso & pastry wooden-and-steel vendor cart.
func mhdcBuildCoffee(b *mhdcBuckets, opts mhdcOptions, rng *mhdcRNG) {
	bodyBaseY := 0.18
	bodyH := 0.76
	counterY := bodyBaseY + bodyH // 0.94m
	bodyLen := 1.44
	bodyDep := 0.74

	// Four heavy-duty rubber swivel casters.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhdcAddSwivelCaster(b, sx*(bodyLen*0.42), sz*(bodyDep*0.38), 0.075, bodyBaseY+0.02, rng.rangeFloat(-0.2, 0.2))
		}
	}

	// Warm walnut wooden paneled cabinet with brushed chrome frame trim and counter.
	b.body.addBox(0, bodyBaseY+bodyH*0.5, 0, bodyLen, bodyH, bodyDep)
	b.chrome.addBox(0, counterY+0.020, 0, bodyLen+0.08, 0.040, bodyDep+0.08)
	// Decorative vertical wood slat ribs along front (+Z).
	for i := -4; i <= 4; i++ {
		rx := float64(i) * 0.14
		b.body.addBox(rx, bodyBaseY+bodyH*0.5, bodyDep*0.5+0.010, 0.04, bodyH-0.06, 0.016)
	}

	topY := counterY + 0.040

	// Commercial dual-group espresso machine on left side of counter.
	espX := -0.34
	b.chrome.addBox(espX, topY+0.19, -0.06, 0.50, 0.38, 0.38)
	b.chalkboard.addBox(espX, topY+0.03, 0.15, 0.48, 0.06, 0.14) // drip tray
	for _, gx := range []float64{espX - 0.12, espX + 0.12} {
		b.chrome.addCylinderY(gx, topY+0.18, 0.14, 0.042, 0.042, 0.06, 12, true, true)
		b.rubber.addCylinderAxis([3]float64{gx, topY + 0.19, 0.18}, [3]float64{gx, topY + 0.16, 0.29}, 0.012, 0.015, 8, true)
	}
	// Stacked espresso cups on top warmer rail.
	for i := 0; i < 3; i++ {
		cx := espX - 0.14 + float64(i)*0.11
		b.umbrellaSec.addCylinderY(cx, topY+0.38, -0.06, 0.032, 0.038, 0.065, 10, true, true)
	}

	// Glass pastry display cloche dome with golden croissants inside.
	pastryX := 0.24
	b.chrome.addCylinderY(pastryX, topY, 0.04, 0.19, 0.19, 0.022, 16, true, true)
	b.condimentYel.addSphere(pastryX-0.06, topY+0.055, 0.02, 0.065, 0.032, 0.042, 8, 10)
	b.condimentYel.addSphere(pastryX+0.06, topY+0.055, 0.06, 0.065, 0.032, 0.042, 8, 10)
	b.glass.addCylinderY(pastryX, topY+0.022, 0.04, 0.175, 0.165, 0.18, 16, false, true)
	b.chrome.addSphere(pastryX, topY+0.22, 0.04, 0.024, 0.024, 0.024, 8, 10)

	// Front chalkboard menu sign.
	mhdcAddChalkboardSign(b, 0.0, bodyBaseY+bodyH*0.50, bodyDep*0.5+0.022, 0.72, 0.40)
	mhdcAddPushHandle(b, -bodyLen*0.5, counterY-0.06, counterY+0.06, bodyDep*0.38)

	if opts.condiments {
		mhdcAddCondiments(b, 0.56, topY, 0.06, bodyLen*0.5+0.19, bodyBaseY+0.12, 0, rng)
	}

	// Striped canvas awning supported on 4 corner posts.
	if opts.umbrella {
		mhdcAddPitchedAwning(b, 0, topY, 0, bodyLen+0.26, bodyDep+0.32, 2.08, 0.28, 0.16, 8)
	}
}

// mhdcBuildBoardwalk builds a festive striped-canopy beach boardwalk hot-dog & lemonade cart.
func mhdcBuildBoardwalk(b *mhdcBuckets, opts mhdcOptions, rng *mhdcRNG) {
	wheelR := 0.36
	bodyBaseY := 0.36
	bodyH := 0.60
	counterY := bodyBaseY + bodyH // 0.96m
	bodyLen := 1.54
	bodyDep := 0.74

	// Twin large decorative spoked wheels + front legs.
	mhdcAddSpokedWheel(b, -0.16, wheelR, bodyDep*0.5+0.07, wheelR, 0.034, 14, 'z')
	mhdcAddSpokedWheel(b, -0.16, wheelR, -(bodyDep*0.5 + 0.07), wheelR, 0.034, 14, 'z')
	b.chrome.addCylinderAxis([3]float64{-0.16, wheelR, -(bodyDep*0.5 + 0.10)}, [3]float64{-0.16, wheelR, bodyDep*0.5 + 0.10}, 0.018, 0.018, 10, true)

	for _, sz := range []float64{-1, 1} {
		b.body.addBox(bodyLen*0.40, bodyBaseY*0.5, sz*bodyDep*0.38, 0.055, bodyBaseY, 0.055)
		b.rubber.addBox(bodyLen*0.40, 0.015, sz*bodyDep*0.38, 0.07, 0.03, 0.07)
	}

	// Painted boardwalk wood cart body with festive vertical color stripes on front skirt.
	b.body.addBox(0, bodyBaseY+bodyH*0.5, 0, bodyLen, bodyH, bodyDep)
	for i := 0; i < 7; i++ {
		sx := -bodyLen*0.42 + float64(i)*(bodyLen*0.84/6.0)
		if i%2 == 0 {
			b.umbrellaPri.addBox(sx, bodyBaseY+bodyH*0.5, bodyDep*0.5+0.008, 0.10, bodyH-0.06, 0.012)
		}
	}
	b.chrome.addBox(0, counterY+0.020, 0, bodyLen+0.08, 0.040, bodyDep+0.08)

	topY := counterY + 0.040

	// Wide stainless hot-dog steamer bay on left.
	b.chrome.addBox(-0.36, topY+0.045, -0.04, 0.58, 0.09, 0.42)
	b.chrome.addBox(-0.36, topY+0.105, 0.08, 0.16, 0.018, 0.020)

	// Glass-and-chrome lemonade dispenser cylinder filled with bright yellow lemonade.
	lemX := 0.22
	b.chrome.addCylinderY(lemX, topY, -0.04, 0.14, 0.15, 0.10, 14, true, true)
	b.condimentYel.addCylinderY(lemX, topY+0.10, -0.04, 0.125, 0.125, 0.24, 14, true, true)
	b.glass.addCylinderY(lemX, topY+0.10, -0.04, 0.14, 0.14, 0.30, 16, false, true)
	b.chrome.addCylinderY(lemX, topY+0.40, -0.04, 0.145, 0.145, 0.03, 14, true, true)
	// Spigot nozzle.
	b.chrome.addCylinderAxis([3]float64{lemX, topY + 0.14, 0.09}, [3]float64{lemX, topY + 0.14, 0.17}, 0.012, 0.010, 8, true)

	// Front chalkboard menu sign & rear push handle.
	mhdcAddChalkboardSign(b, 0.04, bodyBaseY+bodyH*0.50, bodyDep*0.5+0.018, 0.66, 0.34)
	mhdcAddPushHandle(b, -bodyLen*0.5, counterY-0.06, counterY+0.08, bodyDep*0.40)

	if opts.condiments {
		mhdcAddCondiments(b, 0.56, topY, 0.08, bodyLen*0.5+0.19, bodyBaseY+0.16, 0, rng)
	}

	// Festive peaked striped boardwalk canopy.
	if opts.umbrella {
		mhdcAddPitchedAwning(b, 0, topY, 0, bodyLen+0.34, bodyDep+0.38, 2.16, 0.36, 0.18, 10)
	}
}

// mhdcBuildTaco builds a street-corner plancha grill taco/skewer vendor cart with propane tank.
func mhdcBuildTaco(b *mhdcBuckets, opts mhdcOptions, rng *mhdcRNG) {
	wheelR := 0.33
	bodyBaseY := 0.33
	bodyH := 0.61
	counterY := bodyBaseY + bodyH // 0.94m
	bodyLen := 1.42
	bodyDep := 0.70

	mhdcAddSpokedWheel(b, -0.12, wheelR, bodyDep*0.5+0.07, wheelR, 0.032, 12, 'z')
	mhdcAddSpokedWheel(b, -0.12, wheelR, -(bodyDep*0.5 + 0.07), wheelR, 0.032, 12, 'z')
	b.chrome.addCylinderAxis([3]float64{-0.12, wheelR, -(bodyDep*0.5 + 0.10)}, [3]float64{-0.12, wheelR, bodyDep*0.5 + 0.10}, 0.018, 0.018, 10, true)

	for _, sz := range []float64{-1, 1} {
		mhdcAddSwivelCaster(b, bodyLen*0.38, sz*bodyDep*0.34, 0.080, bodyBaseY+0.02, rng.rangeFloat(-0.2, 0.2))
	}

	// Rugged stainless-steel body and counter.
	b.body.addBox(0, bodyBaseY+bodyH*0.5, 0, bodyLen, bodyH, bodyDep)
	b.chrome.addBox(0, counterY+0.018, 0, bodyLen+0.06, 0.036, bodyDep+0.06)

	topY := counterY + 0.036

	// Heavy dark-iron flat-top plancha grill plate + side wind guards.
	grillX := -0.26
	b.chalkboard.addBox(grillX, topY+0.030, -0.02, 0.68, 0.048, 0.48)
	b.chrome.addBox(grillX, topY+0.095, -0.26, 0.70, 0.11, 0.016)
	b.chrome.addBox(grillX-0.35, topY+0.095, -0.02, 0.016, 0.11, 0.48)
	b.chrome.addBox(grillX+0.35, topY+0.095, -0.02, 0.016, 0.11, 0.48)

	// Stacked golden tortillas & skewer rack on prep counter.
	for i := 0; i < 4; i++ {
		ty := topY + 0.010 + float64(i)*0.016
		b.condimentYel.addCylinderY(0.24+rng.rangeFloat(-0.008, 0.008), ty, -0.08, 0.095, 0.095, 0.012, 14, true, true)
	}
	// Salsa bowl (red) next to tortillas.
	b.chrome.addCylinderY(0.24, topY, 0.14, 0.065, 0.082, 0.065, 12, true, true)
	b.condimentRed.addCylinderY(0.24, topY+0.048, 0.14, 0.072, 0.072, 0.022, 12, true, true)

	// Glass sneeze shield along service edge.
	b.glass.addBox(-0.04, topY+0.14, bodyDep*0.44, 0.96, 0.24, 0.012)
	b.chrome.addBox(-0.04, topY+0.26, bodyDep*0.44, 0.98, 0.016, 0.022)

	// Vertical propane cylinder strapped in rear (-X) chrome cage with rubber regulator hose.
	tankX := -bodyLen*0.5 - 0.17
	b.body.addCylinderY(tankX, bodyBaseY+0.04, 0, 0.135, 0.135, 0.42, 16, true, true)
	b.body.addSphere(tankX, bodyBaseY+0.46, 0, 0.135, 0.065, 0.135, 8, 14)
	b.chrome.addCylinderY(tankX, bodyBaseY+0.50, 0, 0.075, 0.075, 0.07, 12, false, false)
	b.condimentRed.addCylinderY(tankX, bodyBaseY+0.53, 0, 0.032, 0.032, 0.02, 10, true, true)
	// Support tray + cage straps.
	b.chrome.addBox(tankX+0.03, bodyBaseY+0.02, 0, 0.32, 0.03, 0.32)
	b.chrome.addTorus(tankX, bodyBaseY+0.30, 0, 0.148, 0.010, 16, 6, 'y')
	// Rubber gas hose into cart burner compartment.
	b.rubber.addCylinderAxis([3]float64{tankX, bodyBaseY + 0.52, 0}, [3]float64{-bodyLen * 0.5, bodyBaseY + 0.46, 0}, 0.012, 0.012, 8, true)

	// Front menu sign & push handlebar.
	mhdcAddChalkboardSign(b, 0.08, bodyBaseY+bodyH*0.50, bodyDep*0.5+0.014, 0.64, 0.36)
	mhdcAddPushHandle(b, -bodyLen*0.5, counterY-0.06, counterY+0.08, bodyDep*0.40)

	if opts.condiments {
		mhdcAddCondiments(b, 0.52, topY, 0.06, bodyLen*0.5+0.19, bodyBaseY+0.16, 0, rng)
	}
	if opts.umbrella {
		mhdcAddOctagonalUmbrella(b, 0.04, topY, -0.22, 2.26, 1.05, 0.32, 0.15)
	}
}

// ============================================================================
// Scene Assembly & Atomic GLB Export
// ============================================================================

func mhdcBuildScene(opts mhdcOptions) (*scenemodel.Built, mhdcResult, error) {
	rng := mhdcNewRNG(opts.seed)
	pal := mhdcBuildPalette(opts.preset, opts.color)
	b := mhdcNewBuckets()

	switch opts.preset {
	case "nyc":
		mhdcBuildNYC(b, opts, rng)
	case "pretzel":
		mhdcBuildPretzel(b, opts, rng)
	case "icecream":
		mhdcBuildIceCream(b, opts, rng)
	case "coffee":
		mhdcBuildCoffee(b, opts, rng)
	case "boardwalk":
		mhdcBuildBoardwalk(b, opts, rng)
	case "taco":
		mhdcBuildTaco(b, opts, rng)
	default:
		return nil, mhdcResult{}, fmt.Errorf("gen mesh hotdogcart: unknown style %q", opts.preset)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		minY = 0
	}
	s := float32(opts.scale)
	shiftY := float32(-minY)
	for _, sub := range b.all() {
		for i := range sub.positions {
			sub.positions[i].X *= s
			sub.positions[i].Y = (sub.positions[i].Y + shiftY) * s
			sub.positions[i].Z *= s
		}
	}

	type matEntry struct {
		sub *mhdcSubmesh
		mat scenemodel.Material
	}
	vec4 := func(c [3]float64, a float64) math3d.Vec4 {
		return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(a)}
	}
	entries := []matEntry{
		{
			sub: b.body,
			mat: scenemodel.Material{
				Name:      "cart_body",
				BaseColor: vec4(pal.bodyColor, 1),
				Roughness: float32(pal.bodyRough),
				Metallic:  float32(pal.bodyMetal),
			},
		},
		{
			sub: b.chrome,
			mat: scenemodel.Material{
				Name:        "cart_chrome",
				DoubleSided: true,
				BaseColor:   vec4(pal.chromeColor, 1),
				Roughness:   0.16,
				Metallic:    0.95,
			},
		},
		{
			sub: b.umbrellaPri,
			mat: scenemodel.Material{
				Name:        "umbrella_primary",
				DoubleSided: true,
				BaseColor:   vec4(pal.umbrellaPri, 1),
				Roughness:   0.78,
				Metallic:    0.0,
			},
		},
		{
			sub: b.umbrellaSec,
			mat: scenemodel.Material{
				Name:        "umbrella_secondary",
				DoubleSided: true,
				BaseColor:   vec4(pal.umbrellaSec, 1),
				Roughness:   0.78,
				Metallic:    0.0,
			},
		},
		{
			sub: b.rubber,
			mat: scenemodel.Material{
				Name:      "rubber_tire",
				BaseColor: vec4(pal.rubberColor, 1),
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			sub: b.condimentRed,
			mat: scenemodel.Material{
				Name:      "condiment_red",
				BaseColor: vec4(pal.condimentRed, 1),
				Roughness: 0.34,
				Metallic:  0.0,
			},
		},
		{
			sub: b.condimentYel,
			mat: scenemodel.Material{
				Name:      "condiment_yellow",
				BaseColor: vec4(pal.condimentYel, 1),
				Roughness: 0.38,
				Metallic:  0.0,
			},
		},
		{
			sub: b.chalkboard,
			mat: scenemodel.Material{
				Name:      "chalkboard_sign",
				BaseColor: vec4(pal.chalkColor, 1),
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:      "glass_panel",
				BaseColor: vec4(pal.glassColor, 0.55),
				Roughness: 0.08,
				Metallic:  0.10,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hotdog_cart")
	if err := root.AddChild(node); err != nil {
		return nil, mhdcResult{}, fmt.Errorf("gen mesh hotdogcart: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hotdog_cart": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hotdog_cart",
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

	rep := mhdcResult{
		Preset:     opts.preset,
		Color:      pal.colorName,
		Scale:      opts.scale,
		Umbrella:   opts.umbrella,
		Condiments: opts.condiments,
		Seed:       opts.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mhdcCleanVec3(bMin),
		BoundsMax:  mhdcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhdcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mhdcWriteGLB(outPath string, opts mhdcOptions) (mhdcResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhdcResult{}, errors.New("gen mesh hotdogcart: output path is required")
	}
	built, rep, err := mhdcBuildScene(opts)
	if err != nil {
		return mhdcResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhdcResult{}, fmt.Errorf("gen mesh hotdogcart: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhdcResult{}, fmt.Errorf("gen mesh hotdogcart: mkdir: %w", err)
	}
	if err := mhdcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhdcResult{}, fmt.Errorf("gen mesh hotdogcart: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhdcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhotdogcart-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}
