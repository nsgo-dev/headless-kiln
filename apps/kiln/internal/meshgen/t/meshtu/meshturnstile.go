package meshtu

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshturnstileCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshturnstile",
	Summary: "Generate procedural subway, speedgate, full-height, vintage, stadium, and cyber turnstile and subway ticket gate GLBs, rows of ticket gates with flap, tripod or canopied full-height barriers, and metro, New York and cyber fare gate banks",
	Define:  mtrnstDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"flap-gate", "subway"}, {"tripod", "tripod"}, {"canopy-fullheight", "fullheight"}},
	Command: mtckgCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"metro", "metro"}, {"nyc", "nyc"}, {"cyber-gantry", "cyber"}},
	Command: msbgCommand,
})

const (
	mtrnstPresetSubway     = "subway"
	mtrnstPresetSpeedgate  = "speedgate"
	mtrnstPresetFullheight = "fullheight"
	mtrnstPresetVintage    = "vintage"
	mtrnstPresetStadium    = "stadium"
	mtrnstPresetCyber      = "cyber"

	mtrnstFinishSteel  = "steel"
	mtrnstFinishDark   = "dark"
	mtrnstFinishBrass  = "brass"
	mtrnstFinishYellow = "yellow"
	mtrnstFinishCyber  = "cyber"

	mtrnstDefaultPreset = mtrnstPresetSubway
	mtrnstDefaultScale  = 1.0
	mtrnstDefaultLanes  = 1
	mtrnstDefaultOpen   = false
	mtrnstDefaultLit    = true
	mtrnstDefaultSeed   = int64(1)

	mtrnstMinScale = 0.1
	mtrnstMaxScale = 10.0
	mtrnstMinLanes = 1
	mtrnstMaxLanes = 4
)

type mtrnstOptions struct {
	Preset string
	Scale  float64
	Lanes  int
	Open   bool
	Lit    bool
	Finish string
	Seed   int64
}

type mtrnstReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Lanes     int        `json:"lanes"`
	Open      bool       `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtrnstResult struct {
	clikit.Result
	mtrnstReport
}

func mtrnstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lanes   int
		open    bool
		lit     bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtrnstDefaultPreset, "turnstile `style`: subway, speedgate, fullheight, vintage, stadium, or cyber")
	fs.Float64Var(&scale, "scale", mtrnstDefaultScale, "uniform `scale` multiplier (0.1..10.0)")
	fs.IntVar(&lanes, "lanes", mtrnstDefaultLanes, "number of side-by-side passage `lanes` (1..4)")
	clikit.OpenSwitchVar(fs, &open, "open", mtrnstDefaultOpen, "open `fraction`, 0 or 1: retract speedgate wings / cyber barriers and show green go status")
	fs.BoolVar(&lit, "lit", mtrnstDefaultLit, "include emissive green/red lane status arrows and contactless card pad glow")
	fs.StringVar(&finish, "finish", "", "cabinet housing `finish`: steel, dark, brass, yellow, or cyber (empty uses style default)")
	fs.Int64Var(&seed, "seed", mtrnstDefaultSeed, "deterministic PRNG `seed` for subtle rotor angle and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh turnstile takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh turnstile needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mtrnstValidPreset(preset) {
			return clikit.Usagef("-style must be subway, speedgate, fullheight, vintage, stadium, or cyber, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mtrnstMinScale || scale > mtrnstMaxScale {
			return clikit.Usagef("-scale must be finite in [0.1, 10.0], got %v", scale)
		}
		if lanes < mtrnstMinLanes || lanes > mtrnstMaxLanes {
			return clikit.Usagef("-lanes must be in [1, 4], got %d", lanes)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mtrnstValidFinish(finish) {
			return clikit.Usagef("-finish must be steel, dark, brass, yellow, or cyber, got %q", finish)
		}

		opts := mtrnstOptions{
			Preset: preset,
			Scale:  scale,
			Lanes:  lanes,
			Open:   open,
			Lit:    lit,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mtrnstWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrnstResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "meshturnstile"},
			mtrnstReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, lanes=%d, scale=%.2f, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Lanes, rep.Scale, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtrnstValidPreset(p string) bool {
	switch p {
	case mtrnstPresetSubway, mtrnstPresetSpeedgate, mtrnstPresetFullheight,
		mtrnstPresetVintage, mtrnstPresetStadium, mtrnstPresetCyber:
		return true
	default:
		return false
	}
}

func mtrnstValidFinish(f string) bool {
	switch f {
	case mtrnstFinishSteel, mtrnstFinishDark, mtrnstFinishBrass, mtrnstFinishYellow, mtrnstFinishCyber:
		return true
	default:
		return false
	}
}

func mtrnstDefaultFinishForPreset(preset string) string {
	switch preset {
	case mtrnstPresetVintage:
		return mtrnstFinishBrass
	case mtrnstPresetStadium:
		return mtrnstFinishYellow
	case mtrnstPresetCyber:
		return mtrnstFinishCyber
	default:
		return mtrnstFinishSteel
	}
}

// --- Material palette ---

type mtrnstMatSpec struct {
	name      string
	color     [4]float32
	metallic  float32
	roughness float32
	emissive  math3d.Vec3
	alpha     render3d.AlphaMode
	doubleSid bool
}

type mtrnstPalette struct {
	housing mtrnstMatSpec
	metal   mtrnstMatSpec
	dark    mtrnstMatSpec
	glass   mtrnstMatSpec
	ledGo   mtrnstMatSpec
	ledStop mtrnstMatSpec
}

func mtrnstBuildPalette(preset, finish string, lit bool) mtrnstPalette {
	var housingColor [4]float32
	var housingMet, housingRough float32
	switch finish {
	case mtrnstFinishDark:
		housingColor = [4]float32{0.10, 0.11, 0.13, 1.0}
		housingMet = 0.55
		housingRough = 0.42
	case mtrnstFinishBrass:
		housingColor = [4]float32{0.58, 0.43, 0.16, 1.0}
		housingMet = 0.85
		housingRough = 0.30
	case mtrnstFinishYellow:
		housingColor = [4]float32{0.78, 0.56, 0.05, 1.0}
		housingMet = 0.25
		housingRough = 0.36
	case mtrnstFinishCyber:
		housingColor = [4]float32{0.07, 0.09, 0.14, 1.0}
		housingMet = 0.72
		housingRough = 0.28
	default: // steel
		housingColor = [4]float32{0.62, 0.65, 0.68, 1.0}
		housingMet = 0.88
		housingRough = 0.26
	}

	metalColor := [4]float32{0.78, 0.80, 0.83, 1.0}
	metalMet := float32(0.95)
	metalRough := float32(0.16)
	if preset == mtrnstPresetVintage {
		metalColor = [4]float32{0.72, 0.55, 0.20, 1.0}
		metalRough = 0.24
	} else if preset == mtrnstPresetFullheight {
		metalColor = [4]float32{0.56, 0.59, 0.62, 1.0}
		metalRough = 0.32
	}

	darkColor := [4]float32{0.06, 0.065, 0.075, 1.0}
	darkMet := float32(0.08)
	darkRough := float32(0.65)
	if preset == mtrnstPresetVintage {
		// Turned hardwood arms & dark iron base trim.
		darkColor = [4]float32{0.24, 0.12, 0.05, 1.0}
		darkMet = 0.02
		darkRough = 0.48
	}

	glassColor := [4]float32{0.18, 0.52, 0.74, 0.42}
	glassEmissive := math3d.Vec3{}
	if preset == mtrnstPresetCyber {
		glassColor = [4]float32{0.06, 0.72, 0.95, 0.48}
		if lit {
			glassEmissive = math3d.Vec3{X: 0.12, Y: 1.15, Z: 1.65}
		}
	}

	goColor := [4]float32{0.08, 0.78, 0.30, 1.0}
	goEmissive := math3d.Vec3{}
	if preset == mtrnstPresetCyber {
		goColor = [4]float32{0.06, 0.82, 0.96, 1.0}
	}
	if lit {
		if preset == mtrnstPresetCyber {
			goEmissive = math3d.Vec3{X: 0.15, Y: 1.80, Z: 2.20}
		} else {
			goEmissive = math3d.Vec3{X: 0.15, Y: 1.95, Z: 0.45}
		}
	}

	stopColor := [4]float32{0.82, 0.10, 0.10, 1.0}
	stopEmissive := math3d.Vec3{}
	if lit {
		stopEmissive = math3d.Vec3{X: 2.10, Y: 0.18, Z: 0.14}
	}

	return mtrnstPalette{
		housing: mtrnstMatSpec{
			name:      "turnstile_housing",
			color:     housingColor,
			metallic:  housingMet,
			roughness: housingRough,
		},
		metal: mtrnstMatSpec{
			name:      "turnstile_metal",
			color:     metalColor,
			metallic:  metalMet,
			roughness: metalRough,
		},
		dark: mtrnstMatSpec{
			name:      "turnstile_dark",
			color:     darkColor,
			metallic:  darkMet,
			roughness: darkRough,
		},
		glass: mtrnstMatSpec{
			name:      "turnstile_glass",
			color:     glassColor,
			metallic:  0.05,
			roughness: 0.08,
			emissive:  glassEmissive,
			alpha:     render3d.AlphaBlend,
			doubleSid: true,
		},
		ledGo: mtrnstMatSpec{
			name:      "turnstile_led_go",
			color:     goColor,
			metallic:  0.0,
			roughness: 0.18,
			emissive:  goEmissive,
		},
		ledStop: mtrnstMatSpec{
			name:      "turnstile_led_stop",
			color:     stopColor,
			metallic:  0.0,
			roughness: 0.18,
			emissive:  stopEmissive,
		},
	}
}

// --- Geometry builder ---

type mtrnstSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtrnstBuilder struct {
	housing *mtrnstSubmesh
	metal   *mtrnstSubmesh
	dark    *mtrnstSubmesh
	glass   *mtrnstSubmesh
	ledGo   *mtrnstSubmesh
	ledStop *mtrnstSubmesh
}

func mtrnstNewBuilder() *mtrnstBuilder {
	return &mtrnstBuilder{
		housing: &mtrnstSubmesh{},
		metal:   &mtrnstSubmesh{},
		dark:    &mtrnstSubmesh{},
		glass:   &mtrnstSubmesh{},
		ledGo:   &mtrnstSubmesh{},
		ledStop: &mtrnstSubmesh{},
	}
}

func mtrnstNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func (m *mtrnstSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtrnstNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtrnstSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuad adds a CCW quad (v0, v1, v2, v3) with a single flat normal.
func (m *mtrnstSubmesh) addQuad(p0, p1, p2, p3 [3]float64, nx, ny, nz float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

// addBox adds an axis-aligned box from (x0,y0,z0) to (x1,y1,z1) with outward normals.
func (m *mtrnstSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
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

// addBoxCenter adds a centered axis-aligned box at (cx,cy,cz) with dimensions (sx,sy,sz).
func (m *mtrnstSubmesh) addBoxCenter(cx, cy, cz, sx, sy, sz float64) {
	m.addBox(cx-sx*0.5, cy-sy*0.5, cz-sz*0.5, cx+sx*0.5, cy+sy*0.5, cz+sz*0.5)
}

// addRotatedBox adds a box centered at (cx,cy,cz) with size (sx,sy,sz), rotated by rx around X, ry around Y, rz around Z.
func (m *mtrnstSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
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
	var pts [8][3]float64
	for i, c := range corners {
		r := rotPt(c)
		pts[i] = [3]float64{cx + r[0], cy + r[1], cz + r[2]}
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
		m.addQuad(pts[f.idx[0]], pts[f.idx[1]], pts[f.idx[2]], pts[f.idx[3]], rn[0], rn[1], rn[2])
	}
}

// addCylinderSegment adds a capped cylinder (or frustum) between p0 and p1 with radii r0 and r1.
func (m *mtrnstSubmesh) addCylinderSegment(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, a).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mtrnstNormalize3(
		refY*az-refZ*ay,
		refZ*ax-refX*az,
		refX*ay-refY*ax,
	)
	vx, vy, vz := mtrnstNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	// Side wall.
	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		nx, ny, nz := mtrnstNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		ring0[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, t, 0)
		ring1[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// Start cap (normal -a).
	if r0 > 1e-7 {
		c0 := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		cap0 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			cap0[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, cap0[i+1], cap0[i])
		}
	}

	// End cap (normal +a).
	if r1 > 1e-7 {
		c1 := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		cap1 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			cap1[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, cap1[i], cap1[i+1])
		}
	}
}

// addVerticalCylinder adds a vertical cylinder along Y from y0 to y1.
func (m *mtrnstSubmesh) addVerticalCylinder(cx, cz, y0, y1, r0, r1 float64, segs int) {
	m.addCylinderSegment([3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, r0, r1, segs)
}

// addStatusArrow adds a glowing forward chevron/arrow indicator on a front/back Z face.
func (m *mtrnstSubmesh) addStatusArrow(cx, cy, cz, size, depth float64) {
	barW := size * 0.24
	barL := size * 0.72
	// Left and right chevron strokes forming an upward/entry arrow.
	m.addRotatedBox(cx-size*0.22, cy, cz, barW, barL, depth, 0, 0, -0.58)
	m.addRotatedBox(cx+size*0.22, cy, cz, barW, barL, depth, 0, 0, 0.58)
}

// addStatusCross adds a glowing red X indicator on a front/back Z face.
func (m *mtrnstSubmesh) addStatusCross(cx, cy, cz, size, depth float64) {
	barW := size * 0.22
	barL := size * 0.92
	m.addRotatedBox(cx, cy, cz, barW, barL, depth, 0, 0, math.Pi*0.25)
	m.addRotatedBox(cx, cy, cz, barW, barL, depth, 0, 0, -math.Pi*0.25)
}

// addTripodRotor adds an angled 3-arm stainless tripod rotor mounted on the side of a pedestal.
// sideDir is +1 if mounted on the +X face pointing into a lane to the right, or -1 for -X.
func mtrnstAddTripodRotor(b *mtrnstBuilder, mountX, mountY, mountZ, sideDir, armLen, phase float64, segs int) {
	// Mounting collar plate on the pedestal wall.
	b.dark.addCylinderSegment(
		[3]float64{mountX, mountY, mountZ},
		[3]float64{mountX + sideDir*0.035, mountY, mountZ},
		0.105, 0.095, segs,
	)

	// Angled hub shaft tilting downward 38 degrees into the passage lane.
	tilt := 0.66
	hubDirX := sideDir * math.Cos(tilt)
	hubDirY := -math.Sin(tilt)
	hubLen := 0.12
	hubStart := [3]float64{mountX + sideDir*0.02, mountY, mountZ}
	hubEnd := [3]float64{hubStart[0] + hubDirX*hubLen, hubStart[1] + hubDirY*hubLen, mountZ}
	b.metal.addCylinderSegment(hubStart, hubEnd, 0.058, 0.048, segs)
	// Decorative hub nose cap.
	hubTip := [3]float64{hubEnd[0] + hubDirX*0.025, hubEnd[1] + hubDirY*0.025, mountZ}
	b.dark.addCylinderSegment(hubEnd, hubTip, 0.044, 0.026, segs)

	// Orthonormal basis perpendicular to hub axis.
	// Axis a = (hubDirX, hubDirY, 0), u = (0, 0, 1), v = a x u = (hubDirY, -hubDirX, 0)
	// Actually we want arms splaying at ~52 deg from hub axis so the top arm is nearly horizontal across the lane.
	ux, uy, uz := 0.0, 0.0, 1.0
	vx, vy, vz := -hubDirY, hubDirX, 0.0

	armSplay := 0.92 // angle from hub axis
	cs, sn := math.Cos(armSplay), math.Sin(armSplay)
	hubPivot := [3]float64{
		hubStart[0] + hubDirX*0.075,
		hubStart[1] + hubDirY*0.075,
		mountZ,
	}

	for i := 0; i < 3; i++ {
		ang := phase + float64(i)*2.0*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Direction of arm.
		dx := hubDirX*cs + (ca*vx+sa*ux)*sn
		dy := hubDirY*cs + (ca*vy+sa*uy)*sn
		dz := (ca*vz + sa*uz) * sn
		dx, dy, dz = mtrnstNormalize3(dx, dy, dz)

		p0 := [3]float64{hubPivot[0] + dx*0.03, hubPivot[1] + dy*0.03, hubPivot[2] + dz*0.03}
		p1 := [3]float64{hubPivot[0] + dx*armLen, hubPivot[1] + dy*armLen, hubPivot[2] + dz*armLen}
		b.metal.addCylinderSegment(p0, p1, 0.020, 0.018, segs)
		// Rubber tip cap on end of arm.
		p2 := [3]float64{p1[0] + dx*0.022, p1[1] + dy*0.022, p1[2] + dz*0.022}
		b.dark.addCylinderSegment(p1, p2, 0.019, 0.014, segs)
	}
}

// --- Preset Builders ---

// mtrnstBuildSubway builds a classic NYC/urban brushed stainless-steel subway faregate row.
func mtrnstBuildSubway(b *mtrnstBuilder, opts mtrnstOptions, rng *rand.Rand) {
	pedW := 0.24
	pedH := 0.96
	pedD := 1.32
	laneW := 0.58
	pitch := pedW + laneW
	numPeds := opts.Lanes + 1
	startX := -0.5 * float64(opts.Lanes) * pitch

	// Floor guide rail / threshold plate across entire row.
	totalW := float64(opts.Lanes)*pitch + pedW + 0.16
	b.dark.addBoxCenter(0, 0.008, 0, totalW, 0.016, pedD+0.08)

	for i := 0; i < numPeds; i++ {
		px := startX + float64(i)*pitch

		// Recessed dark kick plinth.
		b.dark.addBoxCenter(px, 0.055, 0, pedW-0.02, 0.09, pedD-0.04)

		// Main stainless cabinet body.
		b.housing.addBoxCenter(px, 0.50, 0, pedW, 0.80, pedD-0.16)

		// Rounded/beveled front and rear nose columns.
		b.housing.addVerticalCylinder(px, pedD*0.5-0.08, 0.10, 0.90, pedW*0.5, pedW*0.5, 16)
		b.housing.addVerticalCylinder(px, -pedD*0.5+0.08, 0.10, 0.90, pedW*0.5, pedW*0.5, 16)

		// Chamfered top deck cap.
		b.metal.addBoxCenter(px, pedH-0.03, 0, pedW+0.012, 0.06, pedD-0.14)
		b.metal.addVerticalCylinder(px, pedD*0.5-0.08, pedH-0.06, pedH, pedW*0.5+0.006, pedW*0.5-0.008, 16)
		b.metal.addVerticalCylinder(px, -pedD*0.5+0.08, pedH-0.06, pedH, pedW*0.5+0.006, pedW*0.5-0.008, 16)

		// Dark side service panel recess strips.
		b.dark.addBoxCenter(px, 0.48, 0, pedW+0.006, 0.56, 0.52)

		// Front and rear status indicator housings.
		for _, zSign := range []float64{1.0, -1.0} {
			zFace := zSign * (pedD*0.5 + 0.042)
			b.dark.addBoxCenter(px, 0.72, zFace, 0.14, 0.14, 0.025)
			if opts.Open {
				b.ledGo.addStatusArrow(px, 0.72, zFace+zSign*0.014, 0.085, 0.012)
			} else if zSign > 0 {
				b.ledStop.addStatusCross(px, 0.72, zFace+zSign*0.014, 0.085, 0.012)
			} else {
				// Exit side shows green go arrow even when entry is gated.
				b.ledGo.addStatusArrow(px, 0.72, zFace+zSign*0.014, 0.085, 0.012)
			}
		}

		// Contactless NFC card swipe reader pad on top front of each right-hand pedestal (i > 0).
		if i > 0 {
			padZ := pedD*0.5 - 0.24
			b.dark.addRotatedBox(px, pedH+0.018, padZ, 0.14, 0.032, 0.18, 0.18, 0, 0)
			b.ledGo.addRotatedBox(px, pedH+0.036, padZ, 0.10, 0.008, 0.12, 0.18, 0, 0)
			// Magnetic card swipe slot along inner top edge.
			b.dark.addBoxCenter(px-pedW*0.32, pedH+0.018, padZ-0.22, 0.036, 0.036, 0.24)
		}
	}

	// Angled 3-arm tripod rotor in each lane (mounted on the left pedestal of the lane).
	for lane := 0; lane < opts.Lanes; lane++ {
		leftPedX := startX + float64(lane)*pitch
		phase := (rng.Float64() - 0.5) * 0.14
		if opts.Open {
			phase += 0.42
		}
		mtrnstAddTripodRotor(b, leftPedX+pedW*0.5, 0.78, 0.04, 1.0, laneW*0.86, phase, 12)
	}
}

// mtrnstBuildSpeedgate builds a sleek corporate lobby / Tokyo metro optical speedgate with glass wing flaps.
func mtrnstBuildSpeedgate(b *mtrnstBuilder, opts mtrnstOptions, rng *rand.Rand) {
	pedW := 0.18
	pedH := 0.98
	pedD := 1.56
	laneW := 0.64
	pitch := pedW + laneW
	numPeds := opts.Lanes + 1
	startX := -0.5 * float64(opts.Lanes) * pitch

	// Sleek flush threshold base strip.
	totalW := float64(opts.Lanes)*pitch + pedW + 0.12
	b.dark.addBoxCenter(0, 0.005, 0, totalW, 0.010, pedD-0.06)

	for i := 0; i < numPeds; i++ {
		px := startX + float64(i)*pitch

		// Slim recessed base skirt.
		b.dark.addBoxCenter(px, 0.035, 0, pedW-0.024, 0.06, pedD-0.12)

		// Brushed stainless steel cabinet body.
		b.housing.addBoxCenter(px, 0.51, 0, pedW, 0.89, pedD-0.20)
		// Rounded vertical end noses.
		b.housing.addVerticalCylinder(px, pedD*0.5-0.10, 0.065, 0.955, pedW*0.5, pedW*0.5, 18)
		b.housing.addVerticalCylinder(px, -pedD*0.5+0.10, 0.065, 0.955, pedW*0.5, pedW*0.5, 18)

		// Smoked dark acrylic top lid inlay.
		b.dark.addBoxCenter(px, pedH-0.012, 0, pedW-0.016, 0.024, pedD-0.18)
		b.dark.addVerticalCylinder(px, pedD*0.5-0.10, pedH-0.024, pedH, pedW*0.5-0.008, pedW*0.5-0.008, 18)
		b.dark.addVerticalCylinder(px, -pedD*0.5+0.10, pedH-0.024, pedH, pedW*0.5-0.008, pedW*0.5-0.008, 18)

		// Optical infrared sensor dark bands along both inner sides.
		b.dark.addBoxCenter(px, 0.36, 0, pedW+0.006, 0.032, pedD-0.42)
		b.dark.addBoxCenter(px, 0.68, 0, pedW+0.006, 0.032, pedD-0.42)

		// Glowing RFID tap pad on front top deck.
		if i > 0 {
			padZ := pedD*0.5 - 0.28
			b.ledGo.addBoxCenter(px, pedH+0.004, padZ, 0.095, 0.008, 0.13)
			b.metal.addBoxCenter(px, pedH+0.002, padZ, 0.115, 0.006, 0.15)
		}

		// Front and rear status indicator lens on the curved end noses.
		for _, zSign := range []float64{1.0, -1.0} {
			zFace := zSign * (pedD*0.5 - 0.005)
			b.dark.addBoxCenter(px, 0.78, zFace, 0.10, 0.12, 0.022)
			if opts.Open || zSign < 0 {
				b.ledGo.addStatusArrow(px, 0.78, zFace+zSign*0.013, 0.068, 0.010)
			} else {
				b.ledStop.addStatusCross(px, 0.78, zFace+zSign*0.013, 0.068, 0.010)
			}
		}
	}

	// Retractable tinted glass wing flaps in each lane.
	wingH := 0.74
	wingY := 0.54
	wingThick := 0.018
	for lane := 0; lane < opts.Lanes; lane++ {
		leftPedX := startX + float64(lane)*pitch
		rightPedX := leftPedX + pitch
		jitter := (rng.Float64() - 0.5) * 0.008

		var wingSpan float64
		if opts.Open {
			// Retracted into cabinet slots, only a slim polished edge visible.
			wingSpan = 0.035
		} else {
			// Extended across the lane leaving a crisp 0.04m center gap.
			wingSpan = laneW*0.5 - 0.02 + jitter
		}

		// Left wing & chrome hinge clamp.
		lx0 := leftPedX + pedW*0.5 - 0.01
		b.glass.addBox(lx0, wingY-wingH*0.5, -wingThick*0.5, lx0+wingSpan, wingY+wingH*0.5, wingThick*0.5)
		b.metal.addBox(lx0-0.01, wingY-wingH*0.36, -0.022, lx0+0.025, wingY+wingH*0.36, 0.022)

		// Right wing & chrome hinge clamp.
		rx1 := rightPedX - pedW*0.5 + 0.01
		b.glass.addBox(rx1-wingSpan, wingY-wingH*0.5, -wingThick*0.5, rx1, wingY+wingH*0.5, wingThick*0.5)
		b.metal.addBox(rx1-0.025, wingY-wingH*0.36, -0.022, rx1+0.01, wingY+wingH*0.36, 0.022)
	}
}

// mtrnstBuildFullheight builds a heavy galvanized full-height industrial/stadium/prison revolving cage turnstile.
func mtrnstBuildFullheight(b *mtrnstBuilder, opts mtrnstOptions, rng *rand.Rand) {
	cageW := 1.38
	cageH := 2.26
	cageD := 1.38
	headerH := 0.20
	rotorTop := cageH - headerH
	startX := -0.5 * float64(opts.Lanes-1) * cageW

	for lane := 0; lane < opts.Lanes; lane++ {
		cx := startX + float64(lane)*cageW
		halfW := cageW * 0.5
		halfD := cageD * 0.5

		// Heavy floor base frame rails.
		b.dark.addBoxCenter(cx, 0.02, 0, cageW, 0.04, cageD)

		// Overhead mechanical header box.
		b.housing.addBoxCenter(cx, cageH-headerH*0.5, 0, cageW, headerH, cageD)
		// Header trim lip.
		b.metal.addBoxCenter(cx, rotorTop, 0, cageW+0.02, 0.024, cageD+0.02)

		// Four structural corner posts.
		postR := 0.036
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.housing.addVerticalCylinder(cx+sx*(halfW-0.05), sz*(halfD-0.05), 0.04, rotorTop, postR, postR, 12)
			}
		}

		// Curved outer cage vertical guard bars enclosing the left (-X) semicircular side.
		cageR := halfW - 0.06
		barCount := 9
		for k := 0; k < barCount; k++ {
			t := float64(k) / float64(barCount-1)
			ang := math.Pi*0.5 + t*math.Pi // from +Z around -X to -Z
			bx := cx + math.Cos(ang)*cageR
			bz := math.Sin(ang) * cageR
			b.metal.addVerticalCylinder(bx, bz, 0.04, rotorTop, 0.017, 0.017, 8)
		}
		// Horizontal stiffening rings around the curved cage side.
		for _, ry := range []float64{0.68, 1.38} {
			for k := 0; k < barCount-1; k++ {
				a0 := math.Pi*0.5 + float64(k)/float64(barCount-1)*math.Pi
				a1 := math.Pi*0.5 + float64(k+1)/float64(barCount-1)*math.Pi
				p0 := [3]float64{cx + math.Cos(a0)*cageR, ry, math.Sin(a0) * cageR}
				p1 := [3]float64{cx + math.Cos(a1)*cageR, ry, math.Sin(a1) * cageR}
				b.housing.addCylinderSegment(p0, p1, 0.018, 0.018, 8)
			}
		}

		// Stationary stator comb column on the right (+X) side with horizontal teeth.
		statorX := cx + halfW - 0.06
		b.housing.addVerticalCylinder(statorX, 0, 0.04, rotorTop, 0.042, 0.042, 12)
		numArms := 9
		for a := 0; a < numArms; a++ {
			ay := 0.24 + float64(a)*0.19
			b.metal.addCylinderSegment(
				[3]float64{statorX, ay, 0},
				[3]float64{cx + 0.14, ay, 0},
				0.014, 0.014, 8,
			)
		}

		// Central heavy vertical rotor shaft + 3 radial arm wings (120 degrees apart).
		b.housing.addVerticalCylinder(cx, 0, 0.04, rotorTop, 0.055, 0.055, 16)
		b.dark.addVerticalCylinder(cx, 0, 0.04, 0.12, 0.09, 0.07, 16)

		basePhase := 0.35 + (rng.Float64()-0.5)*0.18
		if opts.Open {
			basePhase += 0.55
		}
		armLen := cageR - 0.08
		for w := 0; w < 3; w++ {
			ang := basePhase + float64(w)*2.0*math.Pi/3.0
			dx, dz := math.Cos(ang), math.Sin(ang)
			for a := 0; a < numArms; a++ {
				// Stagger vertically by half-step from stator comb bars so rotor arms interlock cleanly.
				ay := 0.335 + float64(a)*0.19
				p0 := [3]float64{cx + dx*0.045, ay, dz * 0.045}
				p1 := [3]float64{cx + dx*armLen, ay, dz * armLen}
				b.metal.addCylinderSegment(p0, p1, 0.015, 0.014, 8)
			}
		}

		// Overhead LED status boxes on front (+Z) and rear (-Z) header faces.
		for _, zSign := range []float64{1.0, -1.0} {
			zFace := zSign * (halfD + 0.012)
			b.dark.addBoxCenter(cx+0.24, cageH-headerH*0.5, zFace, 0.22, 0.13, 0.024)
			if opts.Open || zSign < 0 {
				b.ledGo.addStatusArrow(cx+0.24, cageH-headerH*0.5, zFace+zSign*0.014, 0.085, 0.012)
			} else {
				b.ledStop.addStatusCross(cx+0.24, cageH-headerH*0.5, zFace+zSign*0.014, 0.085, 0.012)
			}
		}

		// Side RFID card reader box on the front-right corner post.
		b.dark.addBoxCenter(statorX, 1.12, halfD-0.02, 0.10, 0.16, 0.05)
		b.ledGo.addBoxCenter(statorX, 1.16, halfD+0.008, 0.055, 0.035, 0.008)
	}
}

// mtrnstBuildVintage builds a retro 1930s cast-iron & brass wooden-arm subway/amusement-park token turnstile.
func mtrnstBuildVintage(b *mtrnstBuilder, opts mtrnstOptions, rng *rand.Rand) {
	laneW := 0.62
	pedW := 0.28
	pitch := pedW + laneW
	numPeds := opts.Lanes + 1
	startX := -0.5 * float64(opts.Lanes) * pitch

	for i := 0; i < numPeds; i++ {
		px := startX + float64(i)*pitch

		// Heavy octagonal cast-iron plinth base.
		b.dark.addVerticalCylinder(px, 0, 0.0, 0.06, 0.19, 0.17, 8)
		b.housing.addVerticalCylinder(px, 0, 0.06, 0.14, 0.16, 0.13, 8)

		// Fluted pedestal column with decorative brass collar rings.
		b.housing.addVerticalCylinder(px, 0, 0.14, 0.86, 0.115, 0.105, 16)
		b.metal.addVerticalCylinder(px, 0, 0.24, 0.27, 0.128, 0.128, 16)
		b.metal.addVerticalCylinder(px, 0, 0.74, 0.77, 0.124, 0.124, 16)

		// Upper token mechanism box & brass dome cap.
		b.housing.addBoxCenter(px, 0.88, 0, 0.24, 0.18, 0.30)
		b.metal.addVerticalCylinder(px, 0, 0.97, 1.03, 0.11, 0.04, 16)

		// Token slot faceplate on front.
		b.metal.addBoxCenter(px, 0.88, 0.155, 0.10, 0.11, 0.016)
		b.dark.addBoxCenter(px, 0.89, 0.165, 0.018, 0.052, 0.010)

		// Jeweled vintage indicator lamp atop dome.
		b.metal.addVerticalCylinder(px, 0, 1.03, 1.055, 0.036, 0.036, 12)
		if opts.Open {
			b.ledGo.addVerticalCylinder(px, 0, 1.055, 1.095, 0.030, 0.018, 12)
		} else if i%2 == 0 {
			b.ledStop.addVerticalCylinder(px, 0, 1.055, 1.095, 0.030, 0.018, 12)
		} else {
			b.ledGo.addVerticalCylinder(px, 0, 1.055, 1.095, 0.030, 0.018, 12)
		}

		// Decorative horizontal cast-iron side guard bar extending front/back on outer posts.
		if i == 0 || i == numPeds-1 {
			b.metal.addCylinderSegment([3]float64{px, 0.78, -0.44}, [3]float64{px, 0.78, 0.44}, 0.020, 0.020, 10)
			for _, sz := range []float64{-0.44, 0.44} {
				b.housing.addVerticalCylinder(px, sz, 0.0, 0.80, 0.026, 0.022, 10)
				b.dark.addVerticalCylinder(px, sz, 0.0, 0.035, 0.065, 0.055, 8)
				b.metal.addVerticalCylinder(px, sz, 0.80, 0.84, 0.034, 0.016, 10)
			}
		}
	}

	// 4-arm wooden cross-bar rotor with brass ferrules in each lane.
	for lane := 0; lane < opts.Lanes; lane++ {
		leftPedX := startX + float64(lane)*pitch
		hubX := leftPedX + 0.12
		hubY := 0.80
		b.housing.addCylinderSegment([3]float64{hubX, hubY, 0}, [3]float64{hubX + 0.14, hubY, 0}, 0.068, 0.056, 14)

		phase := 0.25 + (rng.Float64()-0.5)*0.16
		if opts.Open {
			phase += 0.55
		}
		armLen := laneW * 0.84
		pivotX := hubX + 0.09
		for a := 0; a < 4; a++ {
			ang := phase + float64(a)*math.Pi*0.5
			// Arms rotate in YZ plane angled slightly into the lane.
			dy := math.Cos(ang) * 0.65
			dz := math.Sin(ang) * 0.65
			dx := 0.76
			dx, dy, dz = mtrnstNormalize3(dx, dy, dz)

			p0 := [3]float64{pivotX, hubY, 0}
			pMid := [3]float64{pivotX + dx*0.09, hubY + dy*0.09, dz * 0.09}
			pEnd := [3]float64{pivotX + dx*armLen, hubY + dy*armLen, dz * armLen}
			pTip := [3]float64{pEnd[0] + dx*0.035, pEnd[1] + dy*0.035, pEnd[2] + dz*0.035}

			b.metal.addCylinderSegment(p0, pMid, 0.024, 0.022, 10)
			b.dark.addCylinderSegment(pMid, pEnd, 0.023, 0.020, 10)
			b.metal.addCylinderSegment(pEnd, pTip, 0.021, 0.014, 10)
		}
	}
}

// mtrnstBuildStadium builds a compact portable stainless tripod event turnstile with counter display and queue stanchion.
func mtrnstBuildStadium(b *mtrnstBuilder, opts mtrnstOptions, rng *rand.Rand) {
	pedW := 0.28
	pedH := 0.96
	pedD := 0.62
	laneW := 0.56
	pitch := pedW + laneW
	numPeds := opts.Lanes + 1
	startX := -0.5 * float64(opts.Lanes) * pitch

	for i := 0; i < numPeds; i++ {
		px := startX + float64(i)*pitch

		// Wide bolted portable steel baseplate.
		b.dark.addBoxCenter(px, 0.012, 0, pedW+0.16, 0.024, pedD+0.20)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.metal.addVerticalCylinder(px+sx*(pedW*0.5+0.045), sz*(pedD*0.5+0.06), 0.024, 0.038, 0.012, 0.012, 6)
			}
		}

		// Compact waist-high bridge pedestal housing.
		b.housing.addBoxCenter(px, 0.48, 0, pedW, 0.88, pedD)
		// Rounded stainless top bridge cap.
		b.metal.addBoxCenter(px, pedH-0.02, 0, pedW+0.016, 0.04, pedD+0.02)

		// Tilted digital counter & ticket scanner console on top.
		b.dark.addRotatedBox(px, pedH+0.045, 0.06, 0.20, 0.09, 0.22, 0.28, 0, 0)
		if opts.Open {
			b.ledGo.addRotatedBox(px, pedH+0.088, 0.09, 0.14, 0.012, 0.10, 0.28, 0, 0)
		} else {
			b.ledStop.addRotatedBox(px, pedH+0.088, 0.09, 0.14, 0.012, 0.10, 0.28, 0, 0)
		}
		// Barcode/NFC scan light window on front bezel.
		b.dark.addBoxCenter(px, 0.72, pedD*0.5+0.012, 0.14, 0.11, 0.024)
		b.ledGo.addStatusArrow(px, 0.72, pedD*0.5+0.026, 0.072, 0.010)
	}

	// Tripod rotors in each lane.
	for lane := 0; lane < opts.Lanes; lane++ {
		leftPedX := startX + float64(lane)*pitch
		phase := (rng.Float64() - 0.5) * 0.16
		if opts.Open {
			phase += 0.45
		}
		mtrnstAddTripodRotor(b, leftPedX+pedW*0.5, 0.76, 0.0, 1.0, laneW*0.86, phase, 12)
	}

	// Queue stanchion posts & horizontal retractable belt rails extending forward on outer edges.
	for _, endIdx := range []int{0, numPeds - 1} {
		px := startX + float64(endIdx)*pitch
		stanchionZ := pedD*0.5 + 0.72
		b.dark.addVerticalCylinder(px, stanchionZ, 0.0, 0.032, 0.15, 0.13, 14)
		b.metal.addVerticalCylinder(px, stanchionZ, 0.032, 0.92, 0.028, 0.028, 12)
		b.dark.addVerticalCylinder(px, stanchionZ, 0.86, 0.94, 0.036, 0.036, 12)
		// Retractable queue tape belt connecting pedestal to stanchion.
		b.housing.addBoxCenter(px, 0.84, pedD*0.5+0.36, 0.012, 0.052, 0.70)
	}
}

// mtrnstBuildCyber builds a futuristic dark-metal biometric transit security gate with holographic barrier beams.
func mtrnstBuildCyber(b *mtrnstBuilder, opts mtrnstOptions, rng *rand.Rand) {
	pedW := 0.24
	pedH := 1.42
	pedD := 1.44
	laneW := 0.68
	pitch := pedW + laneW
	numPeds := opts.Lanes + 1
	startX := -0.5 * float64(opts.Lanes) * pitch

	// Illuminated floor deck rail.
	totalW := float64(opts.Lanes)*pitch + pedW + 0.20
	b.dark.addBoxCenter(0, 0.012, 0, totalW, 0.024, pedD+0.12)

	for i := 0; i < numPeds; i++ {
		px := startX + float64(i)*pitch

		// Heavy armored base plinth.
		b.dark.addBoxCenter(px, 0.06, 0, pedW+0.04, 0.096, pedD-0.06)

		// Lower core pylon.
		b.housing.addBoxCenter(px, 0.56, 0, pedW, 0.92, pedD-0.16)

		// Angled upper biometric scanner hood.
		b.housing.addRotatedBox(px, 1.18, 0.06, pedW-0.02, 0.44, pedD*0.64, -0.14, 0, 0)
		// Metallic armor trim ribs along top and sides.
		b.metal.addBoxCenter(px, 1.02, 0, pedW+0.022, 0.036, pedD-0.12)
		b.metal.addBoxCenter(px, 0.24, 0, pedW+0.022, 0.028, pedD-0.14)

		// Vertical neon trim channels on front and rear noses.
		for _, zSign := range []float64{1.0, -1.0} {
			zNose := zSign * (pedD*0.5 - 0.07)
			if opts.Open || zSign < 0 {
				b.ledGo.addBoxCenter(px, 0.62, zNose, 0.032, 0.78, 0.020)
			} else {
				b.ledStop.addBoxCenter(px, 0.62, zNose, 0.032, 0.78, 0.020)
			}
		}

		// Front overhead chevron indicator visor.
		b.dark.addBoxCenter(px, pedH-0.10, pedD*0.36, 0.16, 0.14, 0.04)
		if opts.Open {
			b.ledGo.addStatusArrow(px, pedH-0.10, pedD*0.36+0.024, 0.088, 0.012)
		} else {
			b.ledStop.addStatusCross(px, pedH-0.10, pedD*0.36+0.024, 0.088, 0.012)
		}

		// Biometric retinal / palm scanner pad on right-hand pylons.
		if i > 0 {
			scanZ := pedD*0.5 - 0.24
			b.dark.addRotatedBox(px, 1.08, scanZ, 0.15, 0.045, 0.18, 0.36, 0, 0)
			b.ledGo.addRotatedBox(px, 1.105, scanZ+0.01, 0.10, 0.010, 0.12, 0.36, 0, 0)
		}
	}

	// Holographic barrier beams and energy curtain in each lane.
	for lane := 0; lane < opts.Lanes; lane++ {
		leftPedX := startX + float64(lane)*pitch
		rightPedX := leftPedX + pitch
		lx := leftPedX + pedW*0.5
		rx := rightPedX - pedW*0.5
		_ = rng.Float64()

		// Emitter nozzles mounted on inner lane walls at 3 heights.
		for _, by := range []float64{0.44, 0.76, 1.08} {
			b.metal.addCylinderSegment([3]float64{lx, by, 0}, [3]float64{lx + 0.035, by, 0}, 0.028, 0.020, 10)
			b.metal.addCylinderSegment([3]float64{rx, by, 0}, [3]float64{rx - 0.035, by, 0}, 0.028, 0.020, 10)

			if !opts.Open {
				// Active glowing barrier beam spanning the lane.
				b.ledStop.addCylinderSegment([3]float64{lx + 0.032, by, 0}, [3]float64{rx - 0.032, by, 0}, 0.012, 0.012, 8)
			}
		}

		// Translucent holographic barrier screen when closed; retracted strips when open.
		if !opts.Open {
			b.glass.addBox(lx+0.03, 0.36, -0.008, rx-0.03, 1.16, 0.008)
		} else {
			b.glass.addBox(lx+0.01, 0.36, -0.008, lx+0.045, 1.16, 0.008)
			b.glass.addBox(rx-0.045, 0.36, -0.008, rx-0.01, 1.16, 0.008)
		}
	}
}

// --- Build & Export ---

func mtrnstBuildScene(opts mtrnstOptions) (*scenemodel.Built, mtrnstReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtrnstDefaultPreset
	}
	if !mtrnstValidPreset(preset) {
		return nil, mtrnstReport{}, fmt.Errorf("gen mesh turnstile: unsupported style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale < mtrnstMinScale || opts.Scale > mtrnstMaxScale {
		return nil, mtrnstReport{}, fmt.Errorf("gen mesh turnstile: scale must be in [0.1, 10.0], got %v", opts.Scale)
	}
	if opts.Lanes < mtrnstMinLanes || opts.Lanes > mtrnstMaxLanes {
		return nil, mtrnstReport{}, fmt.Errorf("gen mesh turnstile: lanes must be in [1, 4], got %d", opts.Lanes)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mtrnstDefaultFinishForPreset(preset)
	}
	if !mtrnstValidFinish(finish) {
		return nil, mtrnstReport{}, fmt.Errorf("gen mesh turnstile: unsupported finish %q", opts.Finish)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	b := mtrnstNewBuilder()

	switch preset {
	case mtrnstPresetSubway:
		mtrnstBuildSubway(b, opts, rng)
	case mtrnstPresetSpeedgate:
		mtrnstBuildSpeedgate(b, opts, rng)
	case mtrnstPresetFullheight:
		mtrnstBuildFullheight(b, opts, rng)
	case mtrnstPresetVintage:
		mtrnstBuildVintage(b, opts, rng)
	case mtrnstPresetStadium:
		mtrnstBuildStadium(b, opts, rng)
	case mtrnstPresetCyber:
		mtrnstBuildCyber(b, opts, rng)
	}

	pal := mtrnstBuildPalette(preset, finish, opts.Lit)
	slots := []struct {
		spec mtrnstMatSpec
		sub  *mtrnstSubmesh
	}{
		{pal.housing, b.housing},
		{pal.metal, b.metal},
		{pal.dark, b.dark},
		{pal.glass, b.glass},
		{pal.ledGo, b.ledGo},
		{pal.ledStop, b.ledStop},
	}

	// Apply uniform scale and ground cleanly at Y=0.
	minY := math.Inf(1)
	scaleF := float32(opts.Scale)
	for _, sl := range slots {
		for i := range sl.sub.positions {
			sl.sub.positions[i].X *= scaleF
			sl.sub.positions[i].Y *= scaleF
			sl.sub.positions[i].Z *= scaleF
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
			Emissive:    sl.spec.emissive,
			AlphaMode:   sl.spec.alpha,
			DoubleSided: sl.spec.doubleSid,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("turnstile")
	if err := root.AddChild(node); err != nil {
		return nil, mtrnstReport{}, fmt.Errorf("gen mesh turnstile: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"turnstile": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "turnstile",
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

	rep := mtrnstReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Lanes:     opts.Lanes,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtrnstCleanVec3(bMin),
		BoundsMax: mtrnstCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtrnstWriteGLB(outPath string, opts mtrnstOptions) (mtrnstReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrnstReport{}, errors.New("gen mesh turnstile: output path is required")
	}

	built, rep, err := mtrnstBuildScene(opts)
	if err != nil {
		return mtrnstReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrnstReport{}, fmt.Errorf("gen mesh turnstile: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrnstReport{}, fmt.Errorf("gen mesh turnstile: mkdir: %w", err)
	}
	if err := mtrnstWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrnstReport{}, fmt.Errorf("gen mesh turnstile: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtrnstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mtrnst-*.tmp")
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

func mtrnstCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}
