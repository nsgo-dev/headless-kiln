package mesho

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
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

var MesholivepressCommand = &clikit.Command{
	Name:    "mesholivepress",
	Summary: "Generate procedural ancient Mediterranean stone mill and screw olive-oil press GLBs (roman, millstone, courtyard)",
	Define:  molprDefine,
}

const (
	molprStyleRoman     = "roman"
	molprStyleMillstone = "millstone"
	molprStyleCourtyard = "courtyard"

	molprDefaultStyle  = molprStyleRoman
	molprDefaultWidth  = 2.6
	molprDefaultDepth  = 1.6
	molprDefaultHeight = 2.2
	molprDefaultPress  = 0.5
	molprDefaultJars   = 2
	molprDefaultSeed   = int64(1)

	molprMinDim   = 0.5
	molprMaxDim   = 20.0
	molprMinPress = 0.0
	molprMaxPress = 1.0
	molprMinJars  = 0
	molprMaxJars  = 8
)

type molprOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Press  float64
	Jars   int
	Seed   int64
}

type molprReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Press     float64    `json:"press"`
	Jars      int        `json:"jars"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type molprResult struct {
	clikit.Result
	molprReport
}

func molprDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		press   float64
		jars    int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", molprDefaultStyle, "olive press `style`: roman, millstone, or courtyard")
	fs.Float64Var(&width, "width", molprDefaultWidth, "overall footprint `width` in meters (0.5..20.0)")
	fs.Float64Var(&depth, "depth", molprDefaultDepth, "overall footprint `depth` in meters (0.5..20.0)")
	fs.Float64Var(&height, "height", molprDefaultHeight, "overall structure `height` in meters (0.5..20.0)")
	fs.Float64Var(&press, "press", molprDefaultPress, "screw compression, lever angle, or millstone sweep `progress` (0.0..1.0)")
	fs.IntVar(&jars, "jars", molprDefaultJars, "number of terracotta amphorae or oil collection `jars` (0..8)")
	fs.Int64Var(&seed, "seed", molprDefaultSeed, "deterministic PRNG `seed` for organic placement and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh olivepress takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh olivepress needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !molprValidStyle(style) {
			return clikit.Usagef("-style must be roman, millstone, or courtyard, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < molprMinDim || width > molprMaxDim {
			return clikit.Usagef("-width must be finite in [0.5, 20.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < molprMinDim || depth > molprMaxDim {
			return clikit.Usagef("-depth must be finite in [0.5, 20.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < molprMinDim || height > molprMaxDim {
			return clikit.Usagef("-height must be finite in [0.5, 20.0], got %v", height)
		}
		if math.IsNaN(press) || math.IsInf(press, 0) || press < molprMinPress || press > molprMaxPress {
			return clikit.Usagef("-press must be finite in [0.0, 1.0], got %v", press)
		}
		if jars < molprMinJars || jars > molprMaxJars {
			return clikit.Usagef("-jars must be in [0, 8], got %d", jars)
		}

		opts := molprOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Press:  press,
			Jars:   jars,
			Seed:   seed,
		}

		rep, err := molprWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := molprResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "mesholivepress"},
			molprReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, press=%.2f, jars=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Press, rep.Jars, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func molprValidStyle(s string) bool {
	switch s {
	case molprStyleRoman, molprStyleMillstone, molprStyleCourtyard:
		return true
	default:
		return false
	}
}

// --- Material palette ---

type molprMatSpec struct {
	name      string
	color     [4]float32
	metallic  float32
	roughness float32
	doubleSid bool
}

type molprPalette struct {
	limestone  molprMatSpec
	wood       molprMatSpec
	fiber      molprMatSpec
	iron       molprMatSpec
	oil        molprMatSpec
	terracotta molprMatSpec
}

func molprBuildPalette(style string) molprPalette {
	stoneColor := [4]float32{0.76, 0.71, 0.61, 1.0}
	woodColor := [4]float32{0.34, 0.24, 0.15, 1.0}
	if style == molprStyleMillstone {
		stoneColor = [4]float32{0.68, 0.65, 0.58, 1.0}
		woodColor = [4]float32{0.38, 0.27, 0.17, 1.0}
	} else if style == molprStyleCourtyard {
		stoneColor = [4]float32{0.80, 0.75, 0.66, 1.0}
		woodColor = [4]float32{0.30, 0.20, 0.12, 1.0}
	}

	return molprPalette{
		limestone: molprMatSpec{
			name:      "olivepress_limestone",
			color:     stoneColor,
			metallic:  0.0,
			roughness: 0.88,
		},
		wood: molprMatSpec{
			name:      "olivepress_olivewood",
			color:     woodColor,
			metallic:  0.0,
			roughness: 0.78,
		},
		fiber: molprMatSpec{
			name:      "olivepress_esparto_fiber",
			color:     [4]float32{0.58, 0.47, 0.28, 1.0},
			metallic:  0.0,
			roughness: 0.92,
		},
		iron: molprMatSpec{
			name:      "olivepress_wrought_iron",
			color:     [4]float32{0.18, 0.17, 0.16, 1.0},
			metallic:  0.86,
			roughness: 0.46,
		},
		oil: molprMatSpec{
			name:      "olivepress_golden_oil",
			color:     [4]float32{0.48, 0.50, 0.08, 1.0},
			metallic:  0.04,
			roughness: 0.08,
			doubleSid: true,
		},
		terracotta: molprMatSpec{
			name:      "olivepress_terracotta",
			color:     [4]float32{0.66, 0.32, 0.19, 1.0},
			metallic:  0.0,
			roughness: 0.74,
		},
	}
}

// --- Geometry builder ---

type molprSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type molprBuilder struct {
	limestone  *molprSubmesh
	wood       *molprSubmesh
	fiber      *molprSubmesh
	iron       *molprSubmesh
	oil        *molprSubmesh
	terracotta *molprSubmesh
}

func molprNewBuilder() *molprBuilder {
	return &molprBuilder{
		limestone:  &molprSubmesh{},
		wood:       &molprSubmesh{},
		fiber:      &molprSubmesh{},
		iron:       &molprSubmesh{},
		oil:        &molprSubmesh{},
		terracotta: &molprSubmesh{},
	}
}

func molprNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func molprCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func (m *molprSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = molprNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *molprSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *molprSubmesh) addQuad(p0, p1, p2, p3 [3]float64, nx, ny, nz float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *molprSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 0, 0, 1)
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 0, 0, -1)
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 1, 0, 0)
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, -1, 0, 0)
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 0, 1, 0)
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 0, -1, 0)
}

func (m *molprSubmesh) addBoxCenter(cx, cy, cz, sx, sy, sz float64) {
	m.addBox(cx-sx*0.5, cy-sy*0.5, cz-sz*0.5, cx+sx*0.5, cy+sy*0.5, cz+sz*0.5)
}

func (m *molprSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	rotPt := func(p [3]float64) [3]float64 {
		x, y, z := p[0], p[1], p[2]
		if rx != 0 {
			c, s := math.Cos(rx), math.Sin(rx)
			y, z = y*c-z*s, y*s+z*c
		}
		if ry != 0 {
			c, s := math.Cos(ry), math.Sin(ry)
			x, z = x*c+z*s, -x*s+z*c
		}
		if rz != 0 {
			c, s := math.Cos(rz), math.Sin(rz)
			x, y = x*c-y*s, x*s+y*c
		}
		return [3]float64{x, y, z}
	}
	world := [8][3]float64{}
	for i, c := range corners {
		r := rotPt(c)
		world[i] = [3]float64{r[0] + cx, r[1] + cy, r[2] + cz}
	}
	faces := [6]struct {
		idx [4]int
		n   [3]float64
	}{
		{[4]int{4, 5, 6, 7}, [3]float64{0, 0, 1}},
		{[4]int{1, 0, 3, 2}, [3]float64{0, 0, -1}},
		{[4]int{5, 1, 2, 6}, [3]float64{1, 0, 0}},
		{[4]int{0, 4, 7, 3}, [3]float64{-1, 0, 0}},
		{[4]int{7, 6, 2, 3}, [3]float64{0, 1, 0}},
		{[4]int{0, 1, 5, 4}, [3]float64{0, -1, 0}},
	}
	for _, f := range faces {
		rn := rotPt(f.n)
		m.addQuad(world[f.idx[0]], world[f.idx[1]], world[f.idx[2]], world[f.idx[3]], rn[0], rn[1], rn[2])
	}
}

// addCylinder adds a vertical cylinder/frustum along +Y from y0 to y0+h.
func (m *molprSubmesh) addCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 3 || h <= 0 {
		return
	}
	y1 := y0 + h
	slopeY := (rBot - rTop) / h

	// Side surface
	sideBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		nx, ny, nz := molprNormalize3(ca, slopeY, sa)
		m.addVertex(cx+rBot*ca, y0, cz+rBot*sa, nx, ny, nz, u, 0)
		m.addVertex(cx+rTop*ca, y1, cz+rTop*sa, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := sideBase + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.addTri(b0, t0, t1)
		m.addTri(b0, t1, b1)
	}

	if capTop && rTop > 1e-6 {
		cIdx := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			m.addVertex(cx+rTop*ca, y1, cz+rTop*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	if capBot && rBot > 1e-6 {
		cIdx := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			m.addVertex(cx+rBot*ca, y0, cz+rBot*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

// addCylinderAlong adds a cylinder/frustum from p0 to p1 with radii r0 and r1.
func (m *molprSubmesh) addCylinderAlong(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if segs < 3 || length < 1e-7 {
		return
	}
	wx, wy, wz := dx/length, dy/length, dz/length
	upx, upy, upz := 0.0, 1.0, 0.0
	if math.Abs(wy) > 0.98 {
		upx, upy, upz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := molprCross3(upx, upy, upz, wx, wy, wz)
	ux, uy, uz = molprNormalize3(ux, uy, uz)
	vx, vy, vz := molprCross3(wx, wy, wz, ux, uy, uz)
	vx, vy, vz = molprNormalize3(vx, vy, vz)

	slope := (r0 - r1) / length
	sideBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		nx, ny, nz := molprNormalize3(rx+slope*wx, ry+slope*wy, rz+slope*wz)
		m.addVertex(p0[0]+r0*rx, p0[1]+r0*ry, p0[2]+r0*rz, nx, ny, nz, u, 0)
		m.addVertex(p1[0]+r1*rx, p1[1]+r1*ry, p1[2]+r1*rz, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := sideBase + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.addTri(b0, b1, t1)
		m.addTri(b0, t1, t0)
	}

	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1[0], p1[1], p1[2], wx, wy, wz, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			m.addVertex(p1[0]+r1*rx, p1[1]+r1*ry, p1[2]+r1*rz, wx, wy, wz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}

	if cap0 && r0 > 1e-6 {
		cIdx := m.addVertex(p0[0], p0[1], p0[2], -wx, -wy, -wz, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			m.addVertex(p0[0]+r0*rx, p0[1]+r0*ry, p0[2]+r0*rz, -wx, -wy, -wz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
}

// addHollowCylinder adds an annular ring wall (outer wall, inner wall, top/bottom annular caps).
func (m *molprSubmesh) addHollowCylinder(cx, y0, cz, rOuter, rInner, h float64, segs int) {
	if segs < 3 || h <= 0 || rOuter <= rInner {
		return
	}
	y1 := y0 + h
	// Outer wall
	m.addCylinder(cx, y0, cz, rOuter, rOuter, h, segs, false, false)

	// Inner wall (inward normals)
	inBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		m.addVertex(cx+rInner*ca, y0, cz+rInner*sa, -ca, 0, -sa, u, 0)
		m.addVertex(cx+rInner*ca, y1, cz+rInner*sa, -ca, 0, -sa, u, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := inBase + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.addTri(b0, b1, t1)
		m.addTri(b0, t1, t0)
	}

	// Top annular cap (+Y)
	topBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		m.addVertex(cx+rInner*ca, y1, cz+rInner*sa, 0, 1, 0, u, 0)
		m.addVertex(cx+rOuter*ca, y1, cz+rOuter*sa, 0, 1, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		in0 := topBase + uint32(i*2)
		out0 := in0 + 1
		in1 := in0 + 2
		out1 := in0 + 3
		m.addTri(in0, out1, out0)
		m.addTri(in0, in1, out1)
	}

	// Bottom annular cap (-Y)
	botBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		m.addVertex(cx+rInner*ca, y0, cz+rInner*sa, 0, -1, 0, u, 0)
		m.addVertex(cx+rOuter*ca, y0, cz+rOuter*sa, 0, -1, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		in0 := botBase + uint32(i*2)
		out0 := in0 + 1
		in1 := in0 + 2
		out1 := in0 + 3
		m.addTri(in0, out0, out1)
		m.addTri(in0, out1, in1)
	}
}

// addTorus adds a torus centered at (cx,cy,cz) with hole axis 'y' (horizontal ring), 'x', or 'z'.
func (m *molprSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis byte) {
	if majorSegs < 4 || minorSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			rr := majorR + minorR*cp
			// Local Y-axis torus:
			lx, ly, lz := rr*ct, minorR*sp, rr*st
			lnx, lny, lnz := cp*ct, sp, cp*st

			var px, py, pz, nx, ny, nz float64
			switch axis {
			case 'x':
				px, py, pz = ly, lx, lz
				nx, ny, nz = lny, lnx, lnz
			case 'z':
				px, py, pz = lx, lz, ly
				nx, ny, nz = lnx, lnz, lny
			default: // 'y'
				px, py, pz = lx, ly, lz
				nx, ny, nz = lnx, lny, lnz
			}
			m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			if axis == 'x' || axis == 'z' {
				m.addTri(a, b, c)
				m.addTri(a, c, d)
			} else {
				m.addTri(a, d, c)
				m.addTri(a, c, b)
			}
		}
	}
}

// addLathe revolves a profile of (radius, y) points around the vertical axis (cx, *, cz).
// Profile points should run bottom-to-top.
func (m *molprSubmesh) addLathe(cx, y0, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	n := len(profile)
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)

	for j := 0; j < n; j++ {
		r := profile[j][0]
		y := y0 + profile[j][1]
		v := float64(j) / float64(n-1)

		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case j == n-1:
			dr = profile[n-1][0] - profile[n-2][0]
			dy = profile[n-1][1] - profile[n-2][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		if math.Abs(dr) < 1e-9 && math.Abs(dy) < 1e-9 {
			dy = 1.0
		}

		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			a := u * 2.0 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			nx, ny, nz := molprNormalize3(dy*ca, -dr, dy*sa)
			m.addVertex(cx+r*ca, y, cz+r*sa, nx, ny, nz, u, v)
		}
	}

	for j := 0; j < n-1; j++ {
		for i := 0; i < segs; i++ {
			b0 := base + uint32(j)*stride + uint32(i)
			b1 := b0 + 1
			t0 := b0 + stride
			t1 := t0 + 1
			m.addTri(b0, t0, t1)
			m.addTri(b0, t1, b1)
		}
	}
}

// addThreadedScrew builds a carved wooden screw shaft with deep trapezoidal threads.
func (m *molprSubmesh) addThreadedScrew(cx, y0, cz, coreR, threadR, h float64, turns, segs int) {
	if turns < 2 {
		turns = 2
	}
	profile := make([][2]float64, 0, turns*4+4)
	profile = append(profile, [2]float64{0, 0}, [2]float64{coreR, 0})
	pitch := h / float64(turns)
	for i := 0; i < turns; i++ {
		yb := float64(i) * pitch
		profile = append(profile,
			[2]float64{coreR, yb + pitch*0.12},
			[2]float64{threadR, yb + pitch*0.35},
			[2]float64{threadR, yb + pitch*0.65},
			[2]float64{coreR, yb + pitch*0.88},
		)
	}
	profile = append(profile, [2]float64{coreR, h}, [2]float64{0, h})
	m.addLathe(cx, y0, cz, profile, segs)
}

// --- Shared Mediterranean props ---

// molprAddAmphora builds a Mediterranean terracotta olive-oil amphora or jar at (cx, y0, cz).
func molprAddAmphora(b *molprBuilder, cx, y0, cz, height, yaw float64, twoHandles bool) {
	rScale := height * 0.34
	profile := [][2]float64{
		{0.0, 0.0},
		{0.34 * rScale, 0.0},
		{0.42 * rScale, 0.06 * height},
		{0.68 * rScale, 0.22 * height},
		{0.96 * rScale, 0.44 * height},
		{1.00 * rScale, 0.56 * height},
		{0.82 * rScale, 0.70 * height},
		{0.40 * rScale, 0.80 * height},
		{0.36 * rScale, 0.90 * height},
		{0.48 * rScale, 0.96 * height},
		{0.46 * rScale, 1.00 * height},
		{0.32 * rScale, 1.00 * height},
		{0.28 * rScale, 0.90 * height},
		{0.0, 0.88 * height},
	}
	b.terracotta.addLathe(cx, y0, cz, profile, 16)

	// Curved handles from shoulder to neck
	handleCount := 1
	if twoHandles {
		handleCount = 2
	}
	hr := height * 0.028
	for i := 0; i < handleCount; i++ {
		ang := yaw + float64(i)*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{cx + ca*0.72*rScale, y0 + 0.68*height, cz + sa*0.72*rScale}
		p1 := [3]float64{cx + ca*1.04*rScale, y0 + 0.79*height, cz + sa*1.04*rScale}
		p2 := [3]float64{cx + ca*0.92*rScale, y0 + 0.91*height, cz + sa*0.92*rScale}
		p3 := [3]float64{cx + ca*0.38*rScale, y0 + 0.91*height, cz + sa*0.38*rScale}
		b.terracotta.addCylinderAlong(p0, p1, hr, hr, 8, true, true)
		b.terracotta.addCylinderAlong(p1, p2, hr, hr, 8, true, true)
		b.terracotta.addCylinderAlong(p2, p3, hr, hr, 8, true, true)
	}

	// Oil sheen visible inside neck
	b.oil.addCylinder(cx, y0+0.885*height, cz, 0.25*rScale, 0.25*rScale, 0.01*height, 12, false, true)
}

// molprAddFrailStack builds a vertical stack of woven esparto-grass pressing mats (frails)
// compressed according to press (0..1), oozing golden-green olive oil between layers.
func molprAddFrailStack(b *molprBuilder, cx, y0, cz, radius, uncompressedH, press float64, count int, rng *rand.Rand) float64 {
	comp := 1.0 - 0.34*press
	totalH := uncompressedH * comp
	matH := totalH / float64(count)
	curY := y0
	for i := 0; i < count; i++ {
		ox := (rng.Float64()*2 - 1) * radius * 0.025
		oz := (rng.Float64()*2 - 1) * radius * 0.025
		// Slightly bulging under higher compression
		bulge := 1.0 + 0.08*press
		r := radius * bulge * (0.97 + 0.05*rng.Float64())
		b.fiber.addCylinder(cx+ox, curY, cz+oz, r*0.96, r*0.96, matH*0.92, 20, true, true)
		b.fiber.addTorus(cx+ox, curY+matH*0.46, cz+oz, r*0.93, matH*0.44, 20, 8, 'y')
		// Thin gleaming oil seepage ring between compressed mats
		if press > 0.1 && i < count-1 {
			b.oil.addTorus(cx+ox, curY+matH*0.94, cz+oz, r*0.94, matH*0.10*(0.4+0.6*press), 16, 6, 'y')
		}
		curY += matH
	}
	return curY
}

// molprAddPressBed builds a carved circular limestone press bed with raised rim,
// circular drainage channel, runoff spout along +Z, and golden oil pool.
func molprAddPressBed(b *molprBuilder, cx, y0, cz, bedR, bedH, press float64) float64 {
	// Solid circular stone base
	b.limestone.addCylinder(cx, y0, cz, bedR*1.02, bedR, bedH*0.72, 28, true, true)
	// Raised outer drainage rim
	b.limestone.addHollowCylinder(cx, y0+bedH*0.72, cz, bedR, bedR*0.86, bedH*0.28, 28)
	// Inner pressing island where frails sit
	b.limestone.addCylinder(cx, y0+bedH*0.72, cz, bedR*0.74, bedR*0.74, bedH*0.18, 24, false, true)

	// Carved stone runoff spout projecting along +Z
	spoutW := bedR * 0.22
	spoutLen := bedR * 0.42
	spoutY := y0 + bedH*0.74
	b.limestone.addBox(cx-spoutW*0.5, spoutY-bedH*0.14, cz+bedR*0.82, cx+spoutW*0.5, spoutY, cz+bedR+spoutLen)
	b.limestone.addBox(cx-spoutW*0.5, spoutY, cz+bedR*0.82, cx-spoutW*0.32, spoutY+bedH*0.16, cz+bedR+spoutLen)
	b.limestone.addBox(cx+spoutW*0.32, spoutY, cz+bedR*0.82, cx+spoutW*0.5, spoutY+bedH*0.16, cz+bedR+spoutLen)

	// Golden-green olive oil pooled in the drainage channel and flowing down the spout
	oilLevel := y0 + bedH*(0.76+0.08*press)
	b.oil.addHollowCylinder(cx, y0+bedH*0.73, cz, bedR*0.855, bedR*0.745, oilLevel-(y0+bedH*0.73), 24)
	b.oil.addBox(cx-spoutW*0.30, spoutY+0.004, cz+bedR*0.78, cx+spoutW*0.30, spoutY+0.025+0.015*press, cz+bedR+spoutLen*0.98)

	return y0 + bedH*0.90
}

// --- Style 1: Roman Beam Lever Press (Torcular) ---

func molprBuildRoman(b *molprBuilder, opts molprOptions, rng *rand.Rand) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	press := opts.Press

	// Stepped limestone foundation slab
	slabH := math.Min(0.18, h*0.09)
	b.limestone.addBoxCenter(0, slabH*0.5, 0, w*0.96, slabH, d*0.88)

	// Twin carved stone/timber anchor uprights (arbores) on the left (-X)
	anchorX := -w * 0.36
	uprightGap := math.Min(d*0.34, 0.44)
	uprightW := math.Min(w*0.08, 0.22)
	uprightD := math.Min(d*0.11, 0.18)
	uprightH := h * 0.86

	for _, side := range []float64{-1, 1} {
		uz := side * uprightGap * 0.5
		// Stone socket base
		b.limestone.addBoxCenter(anchorX, slabH+0.12, uz, uprightW*1.35, 0.24, uprightD*1.35)
		// Heavy olive-wood upright post
		b.wood.addBoxCenter(anchorX, slabH+uprightH*0.5, uz, uprightW, uprightH, uprightD)
		// Iron binding straps around upright
		for _, frac := range []float64{0.28, 0.72, 0.92} {
			b.iron.addBoxCenter(anchorX, slabH+uprightH*frac, uz, uprightW*1.08, 0.045, uprightD*1.08)
		}
	}
	// Timber crosshead tying the twin arbores
	capY := slabH + uprightH + 0.06
	b.wood.addBoxCenter(anchorX, capY, 0, uprightW*1.25, 0.14, uprightGap+uprightD*1.5)
	// Heavy iron fulcrum pivot pin
	pivotY := slabH + h*0.44
	b.iron.addCylinderAlong(
		[3]float64{anchorX, pivotY, -uprightGap*0.5 - uprightD*0.7},
		[3]float64{anchorX, pivotY, uprightGap*0.5 + uprightD*0.7},
		0.04, 0.04, 12, true, true,
	)

	// Carved limestone circular press bed in the center-left
	bedX := -w * 0.08
	bedR := math.Min(d*0.34, w*0.20)
	bedH := math.Min(0.36, h*0.17)
	frailBaseY := molprAddPressBed(b, bedX, slabH, 0, bedR, bedH, press)

	// Stacked woven esparto-grass frails
	frailR := bedR * 0.66
	frailUncompH := math.Min(h*0.28, 0.60)
	frailTopY := molprAddFrailStack(b, bedX, frailBaseY, 0, frailR, frailUncompH, press, 6, rng)

	// Heavy circular olive-wood pressing lid (orbis) on top of frails
	platenH := 0.07
	b.wood.addCylinder(bedX, frailTopY, 0, frailR*1.06, frailR*1.02, platenH, 22, true, true)
	b.iron.addHollowCylinder(bedX, frailTopY+0.015, 0, frailR*1.08, frailR*1.03, platenH*0.55, 22)

	// Timber thrust block between platen and lever beam
	beamContactY := frailTopY + platenH + 0.10
	b.wood.addBoxCenter(bedX, frailTopY+platenH+0.05, 0, frailR*0.6, 0.10, frailR*0.6)

	// Massive Roman timber lever beam (prelum) pivoting from arbores to capstan screw
	beamLen := w * 0.78
	beamH := math.Min(h*0.11, 0.22)
	beamD := math.Min(uprightGap*0.62, 0.24)
	// Compute beam angle so it rests on the thrust block at bedX
	dxBed := bedX - anchorX
	dyBed := (beamContactY + beamH*0.5) - pivotY
	beamAngle := math.Atan2(dyBed, dxBed)

	beamCenterX := anchorX + math.Cos(beamAngle)*(beamLen*0.46)
	beamCenterY := pivotY + math.Sin(beamAngle)*(beamLen*0.46)
	b.wood.addRotatedBox(beamCenterX, beamCenterY, 0, beamLen, beamH, beamD, 0, 0, beamAngle)

	// Wrought-iron reinforcing bands along the lever beam
	for _, f := range []float64{0.18, 0.42, 0.72, 0.90} {
		bx := anchorX + math.Cos(beamAngle)*(beamLen*f)
		by := pivotY + math.Sin(beamAngle)*(beamLen*f)
		b.iron.addRotatedBox(bx, by, 0, 0.05, beamH*1.08, beamD*1.08, 0, 0, beamAngle)
	}

	// Screw & stone counterweight assembly on the right (+X)
	screwX := anchorX + math.Cos(beamAngle)*(beamLen*0.86)
	screwBeamY := pivotY + math.Sin(beamAngle)*(beamLen*0.86)

	// Heavy carved cylindrical limestone counterweight stone
	cwR := math.Min(d*0.24, w*0.13)
	cwH := math.Min(h*0.22, 0.44)
	cwLift := 0.02 + 0.14*press
	b.limestone.addCylinder(screwX, slabH+cwLift, 0, cwR*1.04, cwR, cwH, 20, true, true)
	// Iron mortise collar on counterweight top
	b.iron.addCylinder(screwX, slabH+cwLift+cwH, 0, cwR*0.36, cwR*0.34, 0.05, 14, false, true)

	// Vertical threaded wooden capstan screw rising from counterweight through lever beam
	screwBotY := slabH + cwLift + cwH + 0.03
	screwTopY := math.Max(screwBeamY+beamH*1.1, h*0.88)
	screwR := math.Min(cwR*0.24, 0.075)
	b.wood.addThreadedScrew(screwX, screwBotY, 0, screwR*0.72, screwR*1.08, screwTopY-screwBotY, 10, 14)

	// Capstan nut & iron lever handles below the beam
	hubY := screwBotY + (screwBeamY-screwBotY)*0.45
	b.wood.addCylinder(screwX, hubY-0.08, 0, screwR*1.9, screwR*1.9, 0.16, 16, true, true)
	b.iron.addHollowCylinder(screwX, hubY-0.06, 0, screwR*1.98, screwR*1.88, 0.12, 16)
	barLen := math.Min(d*0.36, 0.52)
	barAngle := press * math.Pi * 1.5
	for _, offset := range []float64{0, math.Pi * 0.5} {
		ang := barAngle + offset
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{screwX - ca*barLen, hubY, -sa * barLen}
		p1 := [3]float64{screwX + ca*barLen, hubY, sa * barLen}
		b.iron.addCylinderAlong(p0, p1, 0.022, 0.022, 10, true, true)
	}

	// Oil stream falling from spout into primary catch basin / amphora
	spoutTipZ := bedR + bedR*0.40
	spoutTipY := slabH + bedH*0.74
	catchVatR := math.Min(d*0.16, 0.24)
	catchVatH := math.Min(spoutTipY-slabH-0.04, 0.30)
	if catchVatH > 0.08 {
		b.limestone.addHollowCylinder(bedX, slabH, spoutTipZ+0.02, catchVatR, catchVatR*0.80, catchVatH, 18)
		b.limestone.addCylinder(bedX, slabH, spoutTipZ+0.02, catchVatR, catchVatR, 0.04, 18, true, true)
		oilH := catchVatH * (0.45 + 0.40*press)
		b.oil.addCylinder(bedX, slabH+0.04, spoutTipZ+0.02, catchVatR*0.79, catchVatR*0.79, oilH, 18, false, true)
		// Flowing stream of golden olive oil
		b.oil.addCylinderAlong(
			[3]float64{bedX, spoutTipY, spoutTipZ},
			[3]float64{bedX, slabH + 0.04 + oilH, spoutTipZ + 0.02},
			0.016+0.008*press, 0.012+0.006*press, 10, true, true,
		)
	}

	// Surrounding terracotta amphorae
	molprPlaceJars(b, opts.Jars, w*0.44, d*0.44, slabH, h*0.28, rng)
}

// --- Style 2: Circular Stone Trapetum / Mola Olearia Millstone ---

func molprBuildMillstone(b *molprBuilder, opts molprOptions, rng *rand.Rand) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	press := opts.Press

	basinR := math.Min(w, d) * 0.40
	plinthH := math.Min(0.16, h*0.10)
	basinBaseH := math.Min(0.46, h*0.26)
	wallH := math.Min(0.32, h*0.18)

	// Octagonal/circular limestone foundation plinth
	b.limestone.addCylinder(0, 0, 0, basinR*1.12, basinR*1.08, plinthH, 16, true, true)

	// Carved circular trapetum crushing basin
	b.limestone.addCylinder(0, plinthH, 0, basinR*1.03, basinR, basinBaseH, 32, true, true)
	// Raised stone rim wall around the crushing trough
	troughY := plinthH + basinBaseH
	b.limestone.addHollowCylinder(0, troughY, 0, basinR, basinR*0.84, wallH, 32)
	// Decorative carved stone molding lip
	b.limestone.addTorus(0, troughY+wallH, 0, basinR*0.92, basinR*0.045, 32, 8, 'y')

	// Central stone column (miliarium) rising inside the basin
	colR := basinR * 0.24
	colH := wallH * 1.45
	b.limestone.addCylinder(0, troughY, 0, colR*1.12, colR, colH, 20, false, true)
	// Iron bearing cap on top of central column
	b.iron.addCylinder(0, troughY+colH, 0, colR*0.72, colR*0.64, 0.06, 16, false, true)

	// Crushed olive paste bed & glistening golden-green olive oil pool inside trough
	mashH := wallH * 0.34
	b.fiber.addHollowCylinder(0, troughY, 0, basinR*0.835, colR*1.08, mashH, 28)
	b.oil.addHollowCylinder(0, troughY+mashH*0.82, 0, basinR*0.83, colR*1.12, mashH*0.28, 28)

	// Central vertical iron/timber pivot post
	axleTopY := math.Max(troughY+colH+h*0.36, h*0.92)
	pivotR := math.Min(colR*0.32, 0.065)
	b.wood.addCylinder(0, troughY+colH+0.04, 0, pivotR, pivotR*0.92, axleTopY-(troughY+colH+0.04), 14, false, true)
	b.iron.addCylinder(0, troughY+colH+0.02, 0, pivotR*1.35, pivotR*1.35, 0.08, 14, false, true)
	b.iron.addCylinder(0, axleTopY-0.06, 0, pivotR*1.30, pivotR*1.30, 0.07, 14, false, true)

	// Vertical upright cylindrical grinding millstone wheel rotating around the basin
	sweepAngle := press * math.Pi * 1.65
	ca, sa := math.Cos(sweepAngle), math.Sin(sweepAngle)
	wheelDist := (colR + basinR*0.84) * 0.52
	wheelR := math.Min(h*0.26, basinR*0.44)
	wheelThick := math.Min(basinR*0.22, 0.24)
	wheelCenterY := troughY + mashH*0.65 + wheelR

	wx, wz := ca*wheelDist, sa*wheelDist
	// Horizontal axle from center column through the wheel and outward to harness sweep beam
	pInner := [3]float64{-ca * basinR * 0.42, wheelCenterY, -sa * basinR * 0.42}
	pOuter := [3]float64{ca * (basinR * 1.38), wheelCenterY, sa * (basinR * 1.38)}
	b.wood.addCylinderAlong(pInner, pOuter, 0.052, 0.044, 12, true, true)
	// Iron collar straps on the horizontal sweep beam
	for _, t := range []float64{0.25, 0.50, 0.88} {
		sx := pInner[0] + (pOuter[0]-pInner[0])*t
		sz := pInner[2] + (pOuter[2]-pInner[2])*t
		pA := [3]float64{sx - ca*0.03, wheelCenterY, sz - sa*0.03}
		pB := [3]float64{sx + ca*0.03, wheelCenterY, sz + sa*0.03}
		b.iron.addCylinderAlong(pA, pB, 0.060, 0.060, 12, true, true)
	}

	// Upright stone grinding wheel cylinder along radial direction (ca, 0, sa)
	w0 := [3]float64{wx - ca*wheelThick*0.5, wheelCenterY, wz - sa*wheelThick*0.5}
	w1 := [3]float64{wx + ca*wheelThick*0.5, wheelCenterY, wz + sa*wheelThick*0.5}
	b.limestone.addCylinderAlong(w0, w1, wheelR, wheelR, 28, true, true)
	// Iron hub plates on both faces of the millstone wheel
	h0 := [3]float64{wx - ca*(wheelThick*0.5+0.03), wheelCenterY, wz - sa*(wheelThick*0.5+0.03)}
	h1 := [3]float64{wx + ca*(wheelThick*0.5+0.03), wheelCenterY, wz + sa*(wheelThick*0.5+0.03)}
	b.iron.addCylinderAlong(h0, h1, wheelR*0.28, wheelR*0.28, 16, true, true)

	// Angled wooden brace from top of pivot post to sweep beam
	braceEnd := [3]float64{ca * basinR * 0.96, wheelCenterY + 0.02, sa * basinR * 0.96}
	b.wood.addCylinderAlong([3]float64{0, axleTopY - 0.10, 0}, braceEnd, 0.036, 0.036, 10, true, true)

	// Wooden harness yoke crossbar at the outer sweep tip
	tx, tz := -sa, ca
	yokeHalf := math.Min(basinR*0.36, 0.34)
	b.wood.addCylinderAlong(
		[3]float64{pOuter[0] - tx*yokeHalf, wheelCenterY, pOuter[2] - tz*yokeHalf},
		[3]float64{pOuter[0] + tx*yokeHalf, wheelCenterY, pOuter[2] + tz*yokeHalf},
		0.032, 0.032, 10, true, true,
	)

	// Woven esparto olive harvest basket sitting beside the plinth
	basketAng := sweepAngle + math.Pi*0.75
	bx := math.Cos(basketAng) * (basinR * 1.18)
	bz := math.Sin(basketAng) * (basinR * 1.18)
	basketH := math.Min(0.42, h*0.24)
	basketR := basketH * 0.58
	b.fiber.addLathe(bx, 0, bz, [][2]float64{
		{0, 0},
		{basketR * 0.72, 0},
		{basketR * 0.86, basketH * 0.35},
		{basketR * 1.00, basketH * 0.88},
		{basketR * 1.05, basketH},
		{basketR * 0.88, basketH},
		{basketR * 0.80, basketH * 0.85},
		{0, basketH * 0.82},
	}, 18)

	// Surrounding terracotta oil jars
	molprPlaceJars(b, opts.Jars, basinR*1.26, basinR*1.26, 0, h*0.30, rng)
}

// --- Style 3: Twin-Upright Renaissance Courtyard Screw Press ---

func molprBuildCourtyard(b *molprBuilder, opts molprOptions, rng *rand.Rand) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	press := opts.Press

	// Stepped carved limestone courtyard plinth
	plinth1H := math.Min(0.14, h*0.07)
	plinth2H := math.Min(0.12, h*0.06)
	b.limestone.addBoxCenter(0, plinth1H*0.5, 0, w*0.92, plinth1H, d*0.86)
	b.limestone.addBoxCenter(0, plinth1H+plinth2H*0.5, -d*0.04, w*0.76, plinth2H, d*0.66)
	deckY := plinth1H + plinth2H

	// Circular stone press bed with runoff spout along +Z
	bedR := math.Min(w*0.26, d*0.28)
	bedH := math.Min(0.32, h*0.15)
	frailBaseY := molprAddPressBed(b, 0, deckY, -d*0.04, bedR, bedH, press)

	// Twin massive olive-wood vertical uprights flanking the press bed
	uprightSpan := bedR*2.22 + 0.16
	if uprightSpan > w*0.72 {
		uprightSpan = w * 0.72
	}
	postW := math.Min(w*0.09, 0.22)
	postD := math.Min(d*0.14, 0.24)
	postH := h - deckY - 0.20
	if postH < 0.6 {
		postH = 0.6
	}
	postZ := -d * 0.04

	for _, side := range []float64{-1, 1} {
		px := side * uprightSpan * 0.5
		// Carved stone plinth collar for each upright
		b.limestone.addBoxCenter(px, deckY+0.09, postZ, postW*1.32, 0.18, postD*1.32)
		// Main olive-wood upright column
		b.wood.addBoxCenter(px, deckY+postH*0.5, postZ, postW, postH, postD)
		// Wrought-iron reinforcement straps & corner bolts
		for _, frac := range []float64{0.20, 0.55, 0.88} {
			b.iron.addBoxCenter(px, deckY+postH*frac, postZ, postW*1.08, 0.05, postD*1.08)
		}
		// Diagonal knee braces up to crosshead
		braceStart := [3]float64{px - side*postW*0.45, deckY + postH*0.74, postZ}
		braceEnd := [3]float64{px - side*(uprightSpan*0.24), deckY + postH*0.95, postZ}
		b.wood.addCylinderAlong(braceStart, braceEnd, 0.045, 0.045, 8, true, true)
	}

	// Heavy mortised crosshead beam spanning the twin uprights
	headY := deckY + postH
	headH := math.Min(0.24, h*0.11)
	b.wood.addBoxCenter(0, headY+headH*0.42, postZ, uprightSpan+postW*2.2, headH, postD*1.28)
	// Iron tension plates on crosshead ends and central screw nut collar
	for _, side := range []float64{-1, 1} {
		b.iron.addBoxCenter(side*(uprightSpan*0.5+postW*0.6), headY+headH*0.42, postZ, 0.04, headH*1.06, postD*1.34)
	}
	b.iron.addCylinder(0, headY-0.02, postZ, postD*0.52, postD*0.52, headH*0.95, 18, true, true)

	// Stacked woven fiber frails under the screw
	frailR := bedR * 0.68
	frailUncompH := math.Min((headY-frailBaseY)*0.56, 0.58)
	frailTopY := molprAddFrailStack(b, 0, frailBaseY, postZ, frailR, frailUncompH, press, 6, rng)

	// Heavy oak pressing platen & iron guide collar
	platenH := 0.08
	b.wood.addCylinder(0, frailTopY, postZ, frailR*1.06, frailR*1.02, platenH, 22, true, true)
	b.iron.addHollowCylinder(0, frailTopY+0.015, postZ, frailR*1.09, frailR*1.03, platenH*0.60, 22)

	// Central vertical threaded wooden screw descending from above crosshead to platen
	screwR := math.Min(postD*0.30, 0.085)
	screwBotY := frailTopY + platenH
	screwTopY := headY + headH + 0.14 + (1.0-press)*0.18
	b.wood.addThreadedScrew(0, screwBotY, postZ, screwR*0.72, screwR*1.12, screwTopY-screwBotY, 12, 16)

	// Spoked wrought-iron hand-wheel mounted above the platen
	wheelY := screwBotY + math.Min(0.24, (headY-screwBotY)*0.34)
	wheelR := math.Min(uprightSpan*0.36, 0.42)
	b.iron.addCylinder(0, wheelY-0.05, postZ, screwR*1.85, screwR*1.85, 0.10, 16, true, true)
	b.iron.addTorus(0, wheelY, postZ, wheelR, 0.024, 28, 10, 'y')
	wheelRot := press * math.Pi * 2.0
	for i := 0; i < 6; i++ {
		ang := wheelRot + float64(i)*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * screwR * 1.6, wheelY, postZ + sa*screwR*1.6}
		p1 := [3]float64{ca * wheelR, wheelY, postZ + sa*wheelR}
		b.iron.addCylinderAlong(p0, p1, 0.016, 0.014, 8, false, false)
		// Vertical grip knob on rim
		b.iron.addCylinder(ca*wheelR, wheelY+0.02, postZ+sa*wheelR, 0.018, 0.016, 0.08, 8, false, true)
	}

	// Stone settling vat directly beneath the runoff spout (+Z)
	spoutTipZ := postZ + bedR + bedR*0.40
	spoutTipY := deckY + bedH*0.74
	vatW := math.Min(w*0.30, 0.56)
	vatD := math.Min(d*0.24, 0.38)
	vatH := math.Min(spoutTipY-plinth1H-0.05, 0.36)
	if vatH > 0.08 {
		vatZ := spoutTipZ + 0.02
		wallT := 0.05
		b.limestone.addBoxCenter(0, plinth1H+0.025, vatZ, vatW, 0.05, vatD)
		b.limestone.addBoxCenter(0, plinth1H+vatH*0.5, vatZ+vatD*0.5-wallT*0.5, vatW, vatH, wallT)
		b.limestone.addBoxCenter(0, plinth1H+vatH*0.5, vatZ-vatD*0.5+wallT*0.5, vatW, vatH, wallT)
		b.limestone.addBoxCenter(-vatW*0.5+wallT*0.5, plinth1H+vatH*0.5, vatZ, wallT, vatH, vatD-wallT*2)
		b.limestone.addBoxCenter(vatW*0.5-wallT*0.5, plinth1H+vatH*0.5, vatZ, wallT, vatH, vatD-wallT*2)
		oilDepth := vatH * (0.42 + 0.42*press)
		b.oil.addBoxCenter(0, plinth1H+0.05+oilDepth*0.5, vatZ, vatW-wallT*2.1, oilDepth, vatD-wallT*2.1)
		// Falling stream of golden olive oil
		b.oil.addCylinderAlong(
			[3]float64{0, spoutTipY, spoutTipZ},
			[3]float64{0, plinth1H + 0.05 + oilDepth, vatZ},
			0.016+0.008*press, 0.012+0.006*press, 10, true, true,
		)
	}

	// Ceramic oil jugs and amphorae around the courtyard plinth
	molprPlaceJars(b, opts.Jars, w*0.42, d*0.40, plinth1H, h*0.24, rng)
}

func molprPlaceJars(b *molprBuilder, count int, halfW, halfD, baseY, baseH float64, rng *rand.Rand) {
	if count <= 0 {
		return
	}
	// Deterministic candidate slots around the front-left, front-right, and flanks
	slots := [8][2]float64{
		{-halfW * 0.78, halfD * 0.78},
		{halfW * 0.78, halfD * 0.78},
		{-halfW * 0.96, halfD * 0.36},
		{halfW * 0.96, halfD * 0.36},
		{-halfW * 0.88, -halfD * 0.64},
		{halfW * 0.88, -halfD * 0.64},
		{-halfW * 0.42, halfD * 0.94},
		{halfW * 0.42, halfD * 0.94},
	}
	for i := 0; i < count && i < len(slots); i++ {
		jx := slots[i][0] + (rng.Float64()*2-1)*0.05
		jz := slots[i][1] + (rng.Float64()*2-1)*0.05
		jh := baseH * (0.84 + 0.34*rng.Float64())
		if jh < 0.24 {
			jh = 0.24
		}
		if jh > 0.85 {
			jh = 0.85
		}
		yaw := rng.Float64() * 2.0 * math.Pi
		molprAddAmphora(b, jx, baseY, jz, jh, yaw, i%2 == 0)
	}
}

// --- Scene assembly & GLB export ---

func molprBuildScene(opts molprOptions) (*scenemodel.Built, molprReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = molprDefaultStyle
	}
	if !molprValidStyle(style) {
		return nil, molprReport{}, fmt.Errorf("gen mesh olivepress: unsupported style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < molprMinDim || opts.Width > molprMaxDim {
		return nil, molprReport{}, fmt.Errorf("gen mesh olivepress: width must be in [0.5, 20.0], got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < molprMinDim || opts.Depth > molprMaxDim {
		return nil, molprReport{}, fmt.Errorf("gen mesh olivepress: depth must be in [0.5, 20.0], got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < molprMinDim || opts.Height > molprMaxDim {
		return nil, molprReport{}, fmt.Errorf("gen mesh olivepress: height must be in [0.5, 20.0], got %v", opts.Height)
	}
	if math.IsNaN(opts.Press) || math.IsInf(opts.Press, 0) || opts.Press < molprMinPress || opts.Press > molprMaxPress {
		return nil, molprReport{}, fmt.Errorf("gen mesh olivepress: press must be in [0.0, 1.0], got %v", opts.Press)
	}
	if opts.Jars < molprMinJars || opts.Jars > molprMaxJars {
		return nil, molprReport{}, fmt.Errorf("gen mesh olivepress: jars must be in [0, 8], got %d", opts.Jars)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	b := molprNewBuilder()

	switch style {
	case molprStyleRoman:
		molprBuildRoman(b, opts, rng)
	case molprStyleMillstone:
		molprBuildMillstone(b, opts, rng)
	case molprStyleCourtyard:
		molprBuildCourtyard(b, opts, rng)
	}

	pal := molprBuildPalette(style)
	slots := []struct {
		spec molprMatSpec
		sub  *molprSubmesh
	}{
		{pal.limestone, b.limestone},
		{pal.wood, b.wood},
		{pal.fiber, b.fiber},
		{pal.iron, b.iron},
		{pal.oil, b.oil},
		{pal.terracotta, b.terracotta},
	}

	// Ground cleanly at Y=0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for i := range sl.sub.positions {
			if float64(sl.sub.positions[i].Y) < minY {
				minY = float64(sl.sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.sub.positions {
				sl.sub.positions[i].Y += shiftY
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.spec.name,
			BaseColor: math3d.Vec4{
				X: sl.spec.color[0],
				Y: sl.spec.color[1],
				Z: sl.spec.color[2],
				W: sl.spec.color[3],
			},
			Metallic:    sl.spec.metallic,
			Roughness:   sl.spec.roughness,
			DoubleSided: sl.spec.doubleSid,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("olivepress")
	if err := root.AddChild(node); err != nil {
		return nil, molprReport{}, fmt.Errorf("gen mesh olivepress: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"olivepress": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "olivepress",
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

	rep := molprReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Press:     opts.Press,
		Jars:      opts.Jars,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: molprCleanVec3(bMin),
		BoundsMax: molprCleanVec3(bMax),
	}
	return built, rep, nil
}

func molprWriteGLB(outPath string, opts molprOptions) (molprReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return molprReport{}, errors.New("gen mesh olivepress: output path is required")
	}

	built, rep, err := molprBuildScene(opts)
	if err != nil {
		return molprReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return molprReport{}, fmt.Errorf("gen mesh olivepress: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return molprReport{}, fmt.Errorf("gen mesh olivepress: mkdir: %w", err)
	}
	if err := molprWriteFileAtomic(outPath, glbBytes); err != nil {
		return molprReport{}, fmt.Errorf("gen mesh olivepress: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func molprWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-molpr-*.tmp")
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

func molprCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}
