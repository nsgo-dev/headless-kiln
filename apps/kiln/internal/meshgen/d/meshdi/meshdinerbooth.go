package meshdi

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
	mdnbDefaultPreset = "retro"
	mdnbDefaultScale  = 1.0
	mdnbDefaultSeed   = int64(1)
	mdnbMinScale      = 0.05
	mdnbMaxScale      = 50.0
)

var MeshdinerboothCommand = &clikit.Command{
	Name:    "meshdinerbooth",
	Summary: "Generate procedural retro diner, curved lounge, cafe, fast-food, noir, and cyber booth setpiece GLBs",
	Define:  mdnbDefine,
}

type mdnbOptions struct {
	preset string
	scale  float64
	props  bool
	lamp   bool
	color  string
	seed   int64
}

type mdnbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Props     bool       `json:"props"`
	Lamp      bool       `json:"lamp"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdnbResult struct {
	clikit.Result
	mdnbReport
}

func mdnbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		props   bool
		lamp    bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mdnbDefaultPreset, "booth `style`: retro, curved, cafe, fastfood, noir, or cyber")
	fs.Float64Var(&scale, "scale", mdnbDefaultScale, "uniform scale `factor` (0.05..50)")
	fs.BoolVar(&props, "props", true, "populate tabletop with napkin dispenser, condiments, mugs, or wallbox")
	fs.BoolVar(&lamp, "lamp", true, "include warm tabletop, wall, or neon booth lamp")
	fs.StringVar(&color, "color", "", "upholstery `color` override: red, teal, burgundy, tan, black, or cyber (empty = style default)")
	fs.Int64Var(&seed, "seed", mdnbDefaultSeed, "deterministic PRNG `seed` for tabletop prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dinerbooth takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dinerbooth needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mdnbValidPreset(preset) {
			return clikit.Usagef("-style must be retro, curved, cafe, fastfood, noir, or cyber, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mdnbMinScale || scale > mdnbMaxScale {
			return clikit.Usagef("-scale must be in [%g, %g], got %v", mdnbMinScale, mdnbMaxScale, scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" && !mdnbValidColor(color) {
			return clikit.Usagef("-color must be red, teal, burgundy, tan, black, or cyber, got %q", color)
		}

		opts := mdnbOptions{
			preset: preset,
			scale:  scale,
			props:  props,
			lamp:   lamp,
			color:  color,
			seed:   seed,
		}

		rep, err := mdnbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdnbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdinerbooth"},
			mdnbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, props=%t, lamp=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Props, rep.Lamp, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdnbValidPreset(p string) bool {
	switch p {
	case "retro", "curved", "cafe", "fastfood", "noir", "cyber":
		return true
	default:
		return false
	}
}

func mdnbValidColor(c string) bool {
	switch c {
	case "red", "teal", "burgundy", "tan", "black", "cyber":
		return true
	default:
		return false
	}
}

func mdnbDefaultColorForPreset(preset string) string {
	switch preset {
	case "retro":
		return "red"
	case "curved":
		return "teal"
	case "cafe":
		return "tan"
	case "fastfood":
		return "red"
	case "noir":
		return "burgundy"
	case "cyber":
		return "cyber"
	default:
		return "red"
	}
}

func mdnbUpholsteryLinear(name string) [3]float32 {
	switch name {
	case "red":
		return mdnbSRGBToLinear3(0.76, 0.11, 0.12)
	case "teal":
		return mdnbSRGBToLinear3(0.10, 0.56, 0.58)
	case "burgundy":
		return mdnbSRGBToLinear3(0.36, 0.06, 0.10)
	case "tan":
		return mdnbSRGBToLinear3(0.64, 0.43, 0.25)
	case "black":
		return mdnbSRGBToLinear3(0.11, 0.11, 0.12)
	case "cyber":
		return mdnbSRGBToLinear3(0.14, 0.16, 0.24)
	default:
		return mdnbSRGBToLinear3(0.76, 0.11, 0.12)
	}
}

func mdnbSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mdnbSRGBToLinear3(r, g, b float64) [3]float32 {
	return [3]float32{mdnbSRGBToLinear(r), mdnbSRGBToLinear(g), mdnbSRGBToLinear(b)}
}

// mdnbRNG is a deterministic SplitMix64 generator.
type mdnbRNG struct {
	state uint64
}

func mdnbNewRNG(seed int64) *mdnbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mdnbRNG{state: s}
}

func (r *mdnbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdnbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mdnbRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mdnbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdnbParts struct {
	upholstery *mdnbSubmesh
	tabletop   *mdnbSubmesh
	chrome     *mdnbSubmesh
	wood       *mdnbSubmesh
	ketchup    *mdnbSubmesh
	mustard    *mdnbSubmesh
	ceramic    *mdnbSubmesh
	lamp       *mdnbSubmesh
}

func mdnbNewParts() *mdnbParts {
	return &mdnbParts{
		upholstery: &mdnbSubmesh{},
		tabletop:   &mdnbSubmesh{},
		chrome:     &mdnbSubmesh{},
		wood:       &mdnbSubmesh{},
		ketchup:    &mdnbSubmesh{},
		mustard:    &mdnbSubmesh{},
		ceramic:    &mdnbSubmesh{},
		lamp:       &mdnbSubmesh{},
	}
}

func (p *mdnbParts) all() []*mdnbSubmesh {
	return []*mdnbSubmesh{
		p.upholstery,
		p.tabletop,
		p.chrome,
		p.wood,
		p.ketchup,
		p.mustard,
		p.ceramic,
		p.lamp,
	}
}

func mdnbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func (sm *mdnbSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdnbNormalize3(nx, ny, nz)
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mdnbSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mdnbSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

// mdnbAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mdnbAddBox(sm *mdnbSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mdnbAddRotBoxY(sm, cx, cy, cz, sx, sy, sz, 0)
}

// mdnbAddRotBoxY appends a box centered at (cx, cy, cz), sized (sx, sy, sz), rotated around Y by yaw radians.
func mdnbAddRotBoxY(sm *mdnbSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	co, si := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*co + lz*si, cy + ly, cz - lx*si + lz*co
	}
	nf := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*co + nz*si, ny, -nx*si + nz*co
	}

	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		// +Z
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		// +X
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := nf(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xf(f.v[i][0], f.v[i][1], f.v[i][2])
			idx[i] = sm.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		sm.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// mdnbAddCylinder appends a vertical frustum/cylinder along Y from y0 to y1 with radii r0 and r1.
func mdnbAddCylinder(sm *mdnbSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	h := y1 - y0
	if h <= 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	slope := (r0 - r1) / h

	// Side wall.
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		co, si := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mdnbNormalize3(co, slope, si)
		sm.addVertex(cx+r0*co, y0, cz+r0*si, nx, ny, nz, u, 0)
		sm.addVertex(cx+r1*co, y1, cz+r1*si, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.addQuad(i0, i1, i3, i2)
	}

	if capTop && r1 > 1e-7 {
		center := sm.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			co, si := math.Cos(ang), math.Sin(ang)
			sm.addVertex(cx+r1*co, y1, cz+r1*si, 0, 1, 0, 0.5+0.5*co, 0.5+0.5*si)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capBot && r0 > 1e-7 {
		center := sm.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			co, si := math.Cos(ang), math.Sin(ang)
			sm.addVertex(cx+r0*co, y0, cz+r0*si, 0, -1, 0, 0.5+0.5*co, 0.5+0.5*si)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// mdnbAddCylinderX appends a horizontal cylinder aligned with the X axis from x0 to x1.
func mdnbAddCylinderX(sm *mdnbSubmesh, x0, x1, cy, cz, r float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if x1-x0 <= 1e-7 || r <= 1e-7 {
		return
	}
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		co, si := math.Cos(ang), math.Sin(ang)
		sm.addVertex(x0, cy+r*co, cz+r*si, 0, co, si, 0, u)
		sm.addVertex(x1, cy+r*co, cz+r*si, 0, co, si, 1, u)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		sm.addQuad(i0, i0+2, i0+3, i0+1)
	}
	// End caps.
	c0 := sm.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
	r0 := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		co, si := math.Cos(ang), math.Sin(ang)
		sm.addVertex(x0, cy+r*co, cz+r*si, -1, 0, 0, 0.5+0.5*co, 0.5+0.5*si)
	}
	for i := 0; i < segs; i++ {
		sm.addTri(c0, r0+uint32(i+1), r0+uint32(i))
	}
	c1 := sm.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
	r1 := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		co, si := math.Cos(ang), math.Sin(ang)
		sm.addVertex(x1, cy+r*co, cz+r*si, 1, 0, 0, 0.5+0.5*co, 0.5+0.5*si)
	}
	for i := 0; i < segs; i++ {
		sm.addTri(c1, r1+uint32(i), r1+uint32(i+1))
	}
}

// mdnbAddSphere appends a UV sphere centered at (cx, cy, cz) with radii (rx, ry, rz).
func mdnbAddSphere(sm *mdnbSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(sm.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			sm.addVertex(cx+rx*nx, cy+ry*ny, cz+rz*nz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				sm.addTri(i0, i1, i2)
			}
			if r < rings-1 {
				sm.addTri(i1, i3, i2)
			}
		}
	}
}

// mdnbAddArcWall appends a curved annular prism around (cx, cz) from angle a0 to a1, inner radius rIn, outer radius rOut, Y from y0 to y1.
func mdnbAddArcWall(sm *mdnbSubmesh, cx, cz, rIn, rOut, y0, y1, a0, a1 float64, segs int) {
	if segs < 4 || rOut <= rIn || y1 <= y0 {
		return
	}
	// Outer wall.
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := a0 + u*(a1-a0)
		co, si := math.Cos(ang), math.Sin(ang)
		sm.addVertex(cx+rOut*co, y0, cz+rOut*si, co, 0, si, u, 0)
		sm.addVertex(cx+rOut*co, y1, cz+rOut*si, co, 0, si, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		sm.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// Inner wall.
	base = uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := a0 + u*(a1-a0)
		co, si := math.Cos(ang), math.Sin(ang)
		sm.addVertex(cx+rIn*co, y0, cz+rIn*si, -co, 0, -si, u, 0)
		sm.addVertex(cx+rIn*co, y1, cz+rIn*si, -co, 0, -si, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		sm.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// Top cap.
	base = uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := a0 + u*(a1-a0)
		co, si := math.Cos(ang), math.Sin(ang)
		sm.addVertex(cx+rIn*co, y1, cz+rIn*si, 0, 1, 0, u, 0)
		sm.addVertex(cx+rOut*co, y1, cz+rOut*si, 0, 1, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		sm.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// Bottom cap.
	base = uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := a0 + u*(a1-a0)
		co, si := math.Cos(ang), math.Sin(ang)
		sm.addVertex(cx+rIn*co, y0, cz+rIn*si, 0, -1, 0, u, 0)
		sm.addVertex(cx+rOut*co, y0, cz+rOut*si, 0, -1, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		sm.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// Start end cap (at a0).
	co0, si0 := math.Cos(a0), math.Sin(a0)
	nx0, nz0 := si0, -co0
	v0 := sm.addVertex(cx+rIn*co0, y0, cz+rIn*si0, nx0, 0, nz0, 0, 0)
	v1 := sm.addVertex(cx+rOut*co0, y0, cz+rOut*si0, nx0, 0, nz0, 1, 0)
	v2 := sm.addVertex(cx+rOut*co0, y1, cz+rOut*si0, nx0, 0, nz0, 1, 1)
	v3 := sm.addVertex(cx+rIn*co0, y1, cz+rIn*si0, nx0, 0, nz0, 0, 1)
	sm.addQuad(v0, v3, v2, v1)

	// End cap (at a1).
	co1, si1 := math.Cos(a1), math.Sin(a1)
	nx1, nz1 := -si1, co1
	e0 := sm.addVertex(cx+rOut*co1, y0, cz+rOut*si1, nx1, 0, nz1, 0, 0)
	e1 := sm.addVertex(cx+rIn*co1, y0, cz+rIn*si1, nx1, 0, nz1, 1, 0)
	e2 := sm.addVertex(cx+rIn*co1, y1, cz+rIn*si1, nx1, 0, nz1, 1, 1)
	e3 := sm.addVertex(cx+rOut*co1, y1, cz+rOut*si1, nx1, 0, nz1, 0, 1)
	sm.addQuad(e0, e3, e2, e1)
}

// mdnbBuildStraightBench builds one facing diner bench centered along X, facing inward toward Z=0.
// zSign is -1 for the bench at -Z (facing +Z) and +1 for the bench at +Z (facing -Z).
func mdnbBuildStraightBench(mp *mdnbParts, width, seatDepth, seatY, backH, zFront, zSign float64, channels int, chromeTrim bool) {
	// zFront is the front edge of the seat cushion; back extends further along zSign.
	zCenter := zFront + zSign*(seatDepth*0.5)
	zBackOuter := zFront + zSign*(seatDepth+0.12)
	zBackCenter := zFront + zSign*(seatDepth+0.06)

	// Recessed kick-plate plinth at floor level.
	plinthH := seatY - 0.14
	mdnbAddBox(mp.wood, 0, plinthH*0.5, zCenter+zSign*0.03, width-0.06, plinthH, seatDepth-0.04)

	// Side end-panels (arms/cheeks).
	panelH := backH
	for _, xSign := range []float64{-1, 1} {
		xPanel := xSign * (width*0.5 + 0.022)
		mdnbAddBox(mp.wood, xPanel, panelH*0.5, zCenter+zSign*0.04, 0.044, panelH, seatDepth+0.14)
		if chromeTrim {
			mdnbAddBox(mp.chrome, xPanel+xSign*0.015, panelH*0.5, zFront-zSign*0.01, 0.022, panelH*0.96, 0.022)
			mdnbAddBox(mp.chrome, xPanel, panelH+0.012, zCenter+zSign*0.04, 0.052, 0.024, seatDepth+0.15)
		}
	}

	// Seat base cushion + rounded front roll.
	mdnbAddBox(mp.upholstery, 0, seatY-0.07, zCenter, width, 0.14, seatDepth)
	mdnbAddCylinderX(mp.upholstery, -width*0.5, width*0.5, seatY-0.055, zFront, 0.068, 12)

	// Rear structural backing board.
	mdnbAddBox(mp.wood, 0, backH*0.5, zBackOuter, width+0.04, backH, 0.04)

	// Vertical channel-tufted backrest cushions.
	if channels < 3 {
		channels = 3
	}
	chW := width / float64(channels)
	tuftBottom := seatY + 0.02
	tuftTop := backH - 0.04
	tuftH := tuftTop - tuftBottom
	tuftMidY := (tuftBottom + tuftTop) * 0.5
	for i := 0; i < channels; i++ {
		cx := -width*0.5 + (float64(i)+0.5)*chW
		// Slightly convex ribbed cushion per channel.
		mdnbAddBox(mp.upholstery, cx, tuftMidY, zBackCenter-zSign*0.005, chW*0.92, tuftH, 0.09)
		mdnbAddCylinder(mp.upholstery, cx, zBackCenter-zSign*0.036, tuftBottom+0.01, tuftTop-0.01, chW*0.44, chW*0.44, 10, true, true)
	}

	// Headrest roll at top of backrest.
	mdnbAddCylinderX(mp.upholstery, -width*0.5, width*0.5, backH-0.02, zBackCenter, 0.062, 12)

	// Optional chrome top rail & kick-strip.
	if chromeTrim {
		mdnbAddCylinderX(mp.chrome, -width*0.5-0.02, width*0.5+0.02, backH+0.045, zBackOuter, 0.016, 10)
		mdnbAddBox(mp.chrome, 0, 0.04, zFront+zSign*0.05, width-0.05, 0.05, 0.018)
	}
}

// mdnbBuildRectTable builds a Formica-topped chrome pedestal diner table centered at (0, 0).
func mdnbBuildRectTable(mp *mdnbParts, width, depth, topY, thickness float64, ribbedChrome bool) {
	// Tabletop slab.
	mdnbAddBox(mp.tabletop, 0, topY-thickness*0.5, 0, width, thickness, depth)

	// Ribbed aluminum/chrome edge banding around all four sides.
	if ribbedChrome {
		bandH := thickness + 0.008
		bandT := 0.016
		mdnbAddBox(mp.chrome, 0, topY-thickness*0.5, depth*0.5+bandT*0.4, width+bandT*2, bandH, bandT)
		mdnbAddBox(mp.chrome, 0, topY-thickness*0.5, -depth*0.5-bandT*0.4, width+bandT*2, bandH, bandT)
		mdnbAddBox(mp.chrome, width*0.5+bandT*0.4, topY-thickness*0.5, 0, bandT, bandH, depth)
		mdnbAddBox(mp.chrome, -width*0.5-bandT*0.4, topY-thickness*0.5, 0, bandT, bandH, depth)
		// Subtle ribbed trim lines along the front and back aluminum banding.
		for _, yOff := range []float64{-0.012, 0.0, 0.012} {
			mdnbAddBox(mp.chrome, 0, topY-thickness*0.5+yOff, depth*0.5+bandT, width+bandT*2, 0.004, 0.004)
			mdnbAddBox(mp.chrome, 0, topY-thickness*0.5+yOff, -depth*0.5-bandT, width+bandT*2, 0.004, 0.004)
		}
	}

	// Central chrome pedestal column, flared base, and under-table spider bracket.
	mdnbAddCylinder(mp.chrome, 0, 0, 0.0, 0.032, 0.25, 0.21, 20, true, true)
	mdnbAddCylinder(mp.chrome, 0, 0, 0.032, 0.075, 0.14, 0.065, 18, false, true)
	mdnbAddCylinder(mp.chrome, 0, 0, 0.075, topY-thickness-0.025, 0.044, 0.044, 16, false, false)
	// Under-table spider mounting plate and crossbars.
	mdnbAddBox(mp.chrome, 0, topY-thickness-0.014, 0, width*0.52, 0.028, 0.055)
	mdnbAddBox(mp.chrome, 0, topY-thickness-0.014, 0, 0.055, 0.028, depth*0.52)
}

// mdnbBuildTabletopProps places classic diner tabletop items: chrome napkin dispenser,
// ketchup and mustard squeeze bottles, salt and pepper shakers, coffee mugs, and optional wallbox.
func mdnbBuildTabletopProps(mp *mdnbParts, topY, tableW, tableD float64, rng *mdnbRNG, includeWallbox bool) {
	// Place condiments near the -X wall edge of the table.
	condX := -tableW*0.5 + 0.16
	if condX > -0.18 {
		condX = -0.18
	}

	// Chrome napkin dispenser.
	napX := condX + rng.rangeFloat(-0.02, 0.02)
	napZ := rng.rangeFloat(-0.04, 0.04)
	napYaw := rng.rangeFloat(-0.18, 0.18)
	mdnbAddRotBoxY(mp.chrome, napX, topY+0.075, napZ, 0.095, 0.15, 0.115, napYaw)
	// Base lip and recessed paper slot.
	mdnbAddRotBoxY(mp.chrome, napX, topY+0.008, napZ, 0.105, 0.016, 0.125, napYaw)
	mdnbAddRotBoxY(mp.ceramic, napX+0.002, topY+0.078, napZ, 0.098, 0.105, 0.075, napYaw)

	// Ketchup squeeze bottle (red).
	ketX := condX + 0.12 + rng.rangeFloat(-0.015, 0.015)
	ketZ := -0.10 + rng.rangeFloat(-0.02, 0.02)
	mdnbAddCylinder(mp.ketchup, ketX, ketZ, topY, topY+0.145, 0.029, 0.027, 14, true, true)
	mdnbAddCylinder(mp.ketchup, ketX, ketZ, topY+0.145, topY+0.175, 0.025, 0.012, 12, false, true)
	mdnbAddCylinder(mp.ketchup, ketX, ketZ, topY+0.175, topY+0.205, 0.010, 0.003, 10, false, true)

	// Mustard squeeze bottle (yellow).
	musX := condX + 0.13 + rng.rangeFloat(-0.015, 0.015)
	musZ := 0.08 + rng.rangeFloat(-0.02, 0.02)
	mdnbAddCylinder(mp.mustard, musX, musZ, topY, topY+0.140, 0.028, 0.026, 14, true, true)
	mdnbAddCylinder(mp.mustard, musX, musZ, topY+0.140, topY+0.170, 0.024, 0.012, 12, false, true)
	mdnbAddCylinder(mp.mustard, musX, musZ, topY+0.170, topY+0.198, 0.010, 0.003, 10, false, true)

	// Salt and pepper shakers.
	for i, dz := range []float64{-0.18, -0.13} {
		sx := condX + 0.03 + float64(i)*0.045 + rng.rangeFloat(-0.008, 0.008)
		sz := dz + rng.rangeFloat(-0.01, 0.01)
		mdnbAddCylinder(mp.ceramic, sx, sz, topY, topY+0.068, 0.017, 0.015, 10, true, true)
		mdnbAddCylinder(mp.chrome, sx, sz, topY+0.068, topY+0.084, 0.016, 0.013, 10, false, true)
	}

	// Twin ceramic coffee mugs on opposite sides of the table.
	mugOffsets := [][2]float64{
		{0.18 + rng.rangeFloat(-0.04, 0.04), -tableD*0.26 + rng.rangeFloat(-0.03, 0.03)},
		{0.24 + rng.rangeFloat(-0.04, 0.04), tableD*0.26 + rng.rangeFloat(-0.03, 0.03)},
	}
	for idx, pos := range mugOffsets {
		mx, mz := pos[0], pos[1]
		mdnbAddCylinder(mp.ceramic, mx, mz, topY, topY+0.092, 0.038, 0.041, 14, true, true)
		// Dark coffee interior disk at top of mug.
		mdnbAddCylinder(mp.wood, mx, mz, topY+0.085, topY+0.089, 0.033, 0.033, 12, false, true)
		// C-shaped mug handle.
		hSign := 1.0
		if idx == 1 {
			hSign = -1.0
		}
		mdnbAddBox(mp.ceramic, mx+hSign*0.046, topY+0.068, mz, 0.024, 0.012, 0.012)
		mdnbAddBox(mp.ceramic, mx+hSign*0.046, topY+0.026, mz, 0.024, 0.012, 0.012)
		mdnbAddBox(mp.ceramic, mx+hSign*0.056, topY+0.047, mz, 0.012, 0.052, 0.012)
	}

	// Optional tabletop mini jukebox wallbox at the -X end of the table.
	if includeWallbox {
		wbX := -tableW*0.5 + 0.085
		wbZ := tableD*0.30 + rng.rangeFloat(-0.02, 0.02)
		mdnbAddBox(mp.chrome, wbX, topY+0.12, wbZ, 0.11, 0.24, 0.22)
		mdnbAddCylinderX(mp.chrome, wbX-0.055, wbX+0.055, topY+0.24, wbZ, 0.11, 14)
		// Glowing title selector pages and red accent strip.
		mdnbAddBox(mp.lamp, wbX+0.056, topY+0.155, wbZ, 0.008, 0.12, 0.16)
		mdnbAddBox(mp.ketchup, wbX+0.057, topY+0.06, wbZ, 0.010, 0.032, 0.17)
	}
}

// mdnbBuildRetro builds the classic 1950s American chrome-and-vinyl twin diner booth.
func mdnbBuildRetro(mp *mdnbParts, opts mdnbOptions, rng *mdnbRNG) {
	benchW := 1.32
	seatDepth := 0.48
	seatY := 0.46
	backH := 1.06
	tableW := 1.24
	tableD := 0.72
	tableY := 0.76

	// Twin facing channel-tufted vinyl benches.
	mdnbBuildStraightBench(mp, benchW, seatDepth, seatY, backH, -tableD*0.5-0.06, -1, 6, true)
	mdnbBuildStraightBench(mp, benchW, seatDepth, seatY, backH, tableD*0.5+0.06, 1, 6, true)

	// White Formica tabletop with ribbed aluminum edge banding and chrome pedestal.
	mdnbBuildRectTable(mp, tableW, tableD, tableY, 0.042, true)

	if opts.props {
		mdnbBuildTabletopProps(mp, tableY, tableW, tableD, rng, true)
	}

	if opts.lamp {
		// Chrome wall-side booth lamp post and retro conical warm shade at -X edge.
		postX := -tableW*0.5 - 0.06
		mdnbAddCylinder(mp.chrome, postX, 0, 0.0, 1.44, 0.022, 0.022, 12, true, true)
		mdnbAddCylinder(mp.chrome, postX, 0, 0.0, 0.03, 0.09, 0.07, 14, true, true)
		// Curved arm reaching over the table.
		mdnbAddBox(mp.chrome, postX+0.18, 1.43, 0, 0.36, 0.022, 0.022)
		mdnbAddCylinder(mp.chrome, postX+0.34, 0, 1.34, 1.43, 0.012, 0.012, 10, false, true)
		// Retro chrome reflector dome + glowing bulb.
		mdnbAddCylinder(mp.chrome, postX+0.34, 0, 1.24, 1.35, 0.14, 0.042, 16, false, true)
		mdnbAddSphere(mp.lamp, postX+0.34, 1.25, 0, 0.048, 0.048, 0.048, 8, 12)
	}
}

// mdnbBuildCurved builds a luxurious U-shaped semicircular corner lounge booth around a round pedestal table.
func mdnbBuildCurved(mp *mdnbParts, opts mdnbOptions, rng *mdnbRNG) {
	// Semicircular U-booth open toward +Z, wrapping from -pi*0.12 to pi*1.12 in XZ (Wait: angle 0 is +X, pi is -X, -pi/2 is -Z).
	// Use angles from -pi to 0 so the back wraps around -Z and opens toward +Z.
	a0 := -math.Pi - 0.18
	a1 := 0.18
	rSeatIn := 0.68
	rSeatOut := 1.18
	rBackIn := 1.14
	rBackOut := 1.32
	seatY := 0.46
	backH := 1.08
	tableR := 0.56
	tableY := 0.76
	segs := 24

	// Curved wooden/chrome plinth under seat.
	mdnbAddArcWall(mp.wood, 0, 0, rSeatIn+0.06, rBackOut, 0.0, seatY-0.12, a0, a1, segs)
	mdnbAddArcWall(mp.chrome, 0, 0, rSeatIn+0.045, rSeatIn+0.065, 0.0, 0.055, a0, a1, segs)

	// Curved upholstered seat cushion.
	mdnbAddArcWall(mp.upholstery, 0, 0, rSeatIn, rSeatOut, seatY-0.12, seatY, a0, a1, segs)

	// Curved outer wooden shell behind backrest.
	mdnbAddArcWall(mp.wood, 0, 0, rBackOut-0.05, rBackOut, 0.0, backH, a0, a1, segs)
	// Curved chrome top rail along backrest crest.
	mdnbAddArcWall(mp.chrome, 0, 0, rBackOut-0.055, rBackOut+0.005, backH, backH+0.028, a0, a1, segs)

	// Radially segmented tufted backrest bolsters.
	tuftCount := 11
	for i := 0; i < tuftCount; i++ {
		t0 := a0 + (float64(i)+0.06)/float64(tuftCount)*(a1-a0)
		t1 := a0 + (float64(i)+0.94)/float64(tuftCount)*(a1-a0)
		mdnbAddArcWall(mp.upholstery, 0, 0, rBackIn-0.04, rBackOut-0.05, seatY, backH-0.02, t0, t1, 4)
	}

	// Round pedestal table centered inside the U-booth.
	mdnbAddCylinder(mp.tabletop, 0, 0.06, tableY-0.042, tableY, tableR, tableR, 28, true, true)
	// Ribbed chrome outer ring around round tabletop.
	mdnbAddArcWall(mp.chrome, 0, 0.06, tableR-0.002, tableR+0.016, tableY-0.046, tableY+0.003, 0, 2*math.Pi, 28)
	// Central chrome pedestal.
	mdnbAddCylinder(mp.chrome, 0, 0.06, 0.0, 0.036, 0.28, 0.22, 22, true, true)
	mdnbAddCylinder(mp.chrome, 0, 0.06, 0.036, 0.09, 0.14, 0.065, 18, false, true)
	mdnbAddCylinder(mp.chrome, 0, 0.06, 0.09, tableY-0.042, 0.048, 0.048, 16, false, false)

	if opts.props {
		// Centerpiece napkin caddy + condiments + radial coffee mugs.
		mdnbAddBox(mp.chrome, 0, tableY+0.065, 0.02, 0.09, 0.13, 0.11)
		mdnbAddCylinder(mp.ketchup, -0.10, -0.05, tableY, tableY+0.16, 0.026, 0.012, 12, true, true)
		mdnbAddCylinder(mp.mustard, 0.10, -0.05, tableY, tableY+0.155, 0.026, 0.012, 12, true, true)
		for i := 0; i < 3; i++ {
			ang := -math.Pi*0.85 + float64(i)*math.Pi*0.35 + rng.rangeFloat(-0.08, 0.08)
			r := 0.34 + rng.rangeFloat(-0.03, 0.03)
			mx, mz := r*math.Cos(ang), 0.06+r*math.Sin(ang)
			mdnbAddCylinder(mp.ceramic, mx, mz, tableY, tableY+0.085, 0.036, 0.039, 12, true, true)
			mdnbAddCylinder(mp.wood, mx, mz, tableY+0.078, tableY+0.082, 0.031, 0.031, 10, false, true)
		}
	}

	if opts.lamp {
		// Arched chrome lounge lamp rising from behind the center of the U-booth.
		mdnbAddCylinder(mp.chrome, 0, -rBackOut-0.06, 0.0, 1.56, 0.024, 0.020, 12, true, true)
		mdnbAddBox(mp.chrome, 0, 1.56, -rBackOut*0.48, 0.026, 0.026, rBackOut+0.12)
		mdnbAddCylinder(mp.chrome, 0, 0.06, 1.38, 1.56, 0.014, 0.014, 10, false, true)
		// Warm glowing globe pendant over the round table.
		mdnbAddSphere(mp.lamp, 0, 1.30, 0.06, 0.13, 0.11, 0.13, 12, 16)
	}
}

// mdnbBuildCafe builds a warm modern wood-and-leather bistro banquette booth with brass pendant lamp.
func mdnbBuildCafe(mp *mdnbParts, opts mdnbOptions, rng *mdnbRNG) {
	benchW := 1.28
	seatDepth := 0.46
	seatY := 0.45
	backH := 1.02
	tableW := 1.18
	tableD := 0.68
	tableY := 0.75

	// Twin facing leather-and-oak benches without heavy 50s chrome trim.
	mdnbBuildStraightBench(mp, benchW, seatDepth, seatY, backH, -tableD*0.5-0.05, -1, 4, false)
	mdnbBuildStraightBench(mp, benchW, seatDepth, seatY, backH, tableD*0.5+0.05, 1, 4, false)

	// Vertical timber slat privacy backs behind each bench.
	for _, zSign := range []float64{-1, 1} {
		zSlat := zSign * (tableD*0.5 + 0.05 + seatDepth + 0.15)
		for i := 0; i < 9; i++ {
			sx := -benchW*0.46 + float64(i)*(benchW*0.92/8.0)
			mdnbAddBox(mp.wood, sx, 0.68, zSlat, 0.055, 1.24, 0.028)
		}
		mdnbAddBox(mp.wood, 0, 1.30, zSlat, benchW+0.04, 0.04, 0.036)
	}

	// Warm oak tabletop on matte metal pedestal.
	mdnbBuildRectTable(mp, tableW, tableD, tableY, 0.048, false)

	if opts.props {
		// Bistro espresso cups on saucers + small ceramic sugar jar.
		mdnbAddCylinder(mp.ceramic, -0.34, 0.0, tableY, tableY+0.085, 0.036, 0.032, 14, true, true)
		mdnbAddSphere(mp.wood, -0.34, tableY+0.092, 0.0, 0.032, 0.016, 0.032, 6, 12)
		for _, dz := range []float64{-0.17, 0.17} {
			cx := 0.14 + rng.rangeFloat(-0.05, 0.05)
			cz := dz + rng.rangeFloat(-0.02, 0.02)
			// Saucer.
			mdnbAddCylinder(mp.ceramic, cx, cz, tableY, tableY+0.012, 0.058, 0.068, 14, true, true)
			// Espresso cup.
			mdnbAddCylinder(mp.ceramic, cx, cz, tableY+0.012, tableY+0.072, 0.028, 0.036, 14, true, true)
			mdnbAddCylinder(mp.wood, cx, cz, tableY+0.065, tableY+0.069, 0.029, 0.029, 10, false, true)
		}
	}

	if opts.lamp {
		// Brass overhang bistro pendant post at -X side.
		postX := -tableW*0.5 - 0.08
		mdnbAddCylinder(mp.chrome, postX, 0, 0.0, 1.55, 0.020, 0.018, 12, true, true)
		mdnbAddBox(mp.chrome, postX+0.32, 1.55, 0, 0.64, 0.020, 0.020)
		mdnbAddCylinder(mp.chrome, postX+0.62, 0, 1.38, 1.55, 0.009, 0.009, 8, false, true)
		mdnbAddCylinder(mp.chrome, postX+0.62, 0, 1.28, 1.39, 0.15, 0.048, 18, false, true)
		mdnbAddSphere(mp.lamp, postX+0.62, 1.29, 0, 0.055, 0.055, 0.055, 8, 12)
	}
}

// mdnbBuildFastFood builds a compact molded fiberglass/laminate cantilevered 4-seater burger-joint booth.
func mdnbBuildFastFood(mp *mdnbParts, opts mdnbOptions, rng *mdnbRNG) {
	benchW := 1.12
	tableW := 1.10
	tableD := 0.64
	tableY := 0.74
	seatY := 0.44

	// Central floor-bolted steel stanchion spine connecting table and cantilevered benches.
	for _, xPos := range []float64{-0.34, 0.34} {
		mdnbAddBox(mp.chrome, xPos, 0.025, 0, 0.07, 0.05, 1.48)
		mdnbAddCylinder(mp.chrome, xPos, 0, 0.05, tableY-0.036, 0.032, 0.032, 12, false, false)
		// Cantilevered seat brackets extending to both benches.
		for _, zSign := range []float64{-1, 1} {
			mdnbAddBox(mp.chrome, xPos, 0.22, zSign*0.44, 0.04, 0.34, 0.04)
			mdnbAddBox(mp.chrome, xPos, seatY-0.05, zSign*0.56, 0.04, 0.04, 0.34)
		}
	}

	// Molded fiberglass contoured benches on both sides.
	for _, zSign := range []float64{-1, 1} {
		zSeat := zSign * 0.56
		zBack := zSign * 0.75
		mdnbAddBox(mp.upholstery, 0, seatY-0.02, zSeat, benchW, 0.055, 0.38)
		mdnbAddCylinderX(mp.upholstery, -benchW*0.5, benchW*0.5, seatY-0.02, zSeat-zSign*0.19, 0.028, 10)
		// Molded backrest shell.
		mdnbAddBox(mp.upholstery, 0, seatY+0.22, zBack, benchW, 0.44, 0.05)
		mdnbAddCylinderX(mp.upholstery, -benchW*0.5, benchW*0.5, seatY+0.44, zBack, 0.026, 10)
	}

	// Compact laminate tabletop with protective bumper edge.
	mdnbAddBox(mp.tabletop, 0, tableY-0.018, 0, tableW, 0.036, tableD)
	mdnbAddBox(mp.wood, 0, tableY-0.018, tableD*0.5+0.008, tableW+0.016, 0.038, 0.016)
	mdnbAddBox(mp.wood, 0, tableY-0.018, -tableD*0.5-0.008, tableW+0.016, 0.038, 0.016)

	if opts.props {
		// Twin plastic food trays with soda cups, straws, and burger cartons.
		for idx, dz := range []float64{-0.16, 0.16} {
			tx := (float64(idx)*2.0-1.0)*0.22 + rng.rangeFloat(-0.02, 0.02)
			tz := dz + rng.rangeFloat(-0.015, 0.015)
			yaw := rng.rangeFloat(-0.08, 0.08)
			// Plastic tray.
			mdnbAddRotBoxY(mp.ketchup, tx, tableY+0.008, tz, 0.34, 0.016, 0.24, yaw)
			// Burger box.
			mdnbAddRotBoxY(mp.mustard, tx-0.06, tableY+0.044, tz, 0.11, 0.056, 0.11, yaw+0.12)
			// Paper soda cup + lid + straw.
			mdnbAddCylinder(mp.ceramic, tx+0.09, tz+0.03, tableY+0.016, tableY+0.135, 0.026, 0.036, 12, true, true)
			mdnbAddCylinder(mp.ketchup, tx+0.09, tz+0.03, tableY+0.135, tableY+0.195, 0.004, 0.004, 6, false, true)
		}
		// Napkin dispenser in center.
		mdnbAddBox(mp.chrome, -0.44, tableY+0.06, 0, 0.08, 0.12, 0.10)
	}

	if opts.lamp {
		// Compact utilitarian side lamp post with warm diffuser bar.
		postX := -tableW*0.5 - 0.05
		mdnbAddCylinder(mp.chrome, postX, 0, 0.0, 1.32, 0.018, 0.018, 10, true, true)
		mdnbAddBox(mp.chrome, postX+0.18, 1.32, 0, 0.36, 0.024, 0.05)
		mdnbAddBox(mp.lamp, postX+0.24, 1.295, 0, 0.24, 0.022, 0.042)
	}
}

// mdnbBuildNoir builds a moody 1940s dark-mahogany and burgundy leather detective-bar booth
// with high privacy wainscoting partitions and a classic green-shaded brass banker lamp.
func mdnbBuildNoir(mp *mdnbParts, opts mdnbOptions, rng *mdnbRNG) {
	benchW := 1.36
	seatDepth := 0.50
	seatY := 0.45
	backH := 1.26
	tableW := 1.24
	tableD := 0.74
	tableY := 0.75

	// High-backed leather benches.
	mdnbBuildStraightBench(mp, benchW, seatDepth, seatY, backH, -tableD*0.5-0.06, -1, 5, false)
	mdnbBuildStraightBench(mp, benchW, seatDepth, seatY, backH, tableD*0.5+0.06, 1, 5, false)

	// High dark-mahogany privacy wainscoting wall on the -X side with brass cap rail.
	wallX := -benchW*0.5 - 0.06
	wallD := tableD + 2.0*(seatDepth+0.18)
	mdnbAddBox(mp.wood, wallX, 0.72, 0, 0.07, 1.44, wallD)
	// Wainscot recessed moldings.
	mdnbAddBox(mp.wood, wallX+0.04, 0.08, 0, 0.02, 0.16, wallD-0.04)
	mdnbAddBox(mp.wood, wallX+0.04, 1.40, 0, 0.03, 0.08, wallD)
	mdnbAddCylinder(mp.chrome, wallX+0.05, -wallD*0.48, 1.44, 1.54, 0.016, 0.016, 10, true, true)
	mdnbAddCylinder(mp.chrome, wallX+0.05, wallD*0.48, 1.44, 1.54, 0.016, 0.016, 10, true, true)
	mdnbAddBox(mp.chrome, wallX+0.05, 1.54, 0, 0.022, 0.022, wallD*0.96)

	// Dark lacquered mahogany tabletop with brass trim and fluted pedestal.
	mdnbBuildRectTable(mp, tableW, tableD, tableY, 0.050, false)
	// Brass gallery trim around tabletop perimeter.
	mdnbAddBox(mp.chrome, 0, tableY-0.025, tableD*0.5+0.008, tableW+0.016, 0.016, 0.012)
	mdnbAddBox(mp.chrome, 0, tableY-0.025, -tableD*0.5-0.008, tableW+0.016, 0.016, 0.012)

	if opts.props {
		// Whiskey tumblers / ceramic mugs, ashtray, and folded menu stand.
		for _, dz := range []float64{-0.20, 0.19} {
			mx := 0.22 + rng.rangeFloat(-0.06, 0.06)
			mz := dz + rng.rangeFloat(-0.03, 0.03)
			mdnbAddCylinder(mp.ceramic, mx, mz, tableY, tableY+0.088, 0.034, 0.038, 14, true, true)
			mdnbAddCylinder(mp.wood, mx, mz, tableY+0.075, tableY+0.079, 0.029, 0.029, 10, false, true)
		}
		// Brass ashtray.
		mdnbAddCylinder(mp.chrome, 0.02, 0.03, tableY, tableY+0.024, 0.056, 0.062, 16, true, true)
		// Menu stand near wall.
		mdnbAddRotBoxY(mp.wood, -0.36, tableY+0.095, 0.16, 0.04, 0.19, 0.13, 0.18)
		mdnbAddRotBoxY(mp.ceramic, -0.34, tableY+0.095, 0.16, 0.01, 0.16, 0.10, 0.18)
	}

	if opts.lamp {
		// Classic green-shaded brass tabletop banker lamp near the -X wall end.
		lx := -tableW*0.5 + 0.18
		lz := -0.02
		// Heavy stepped brass base + stem.
		mdnbAddBox(mp.chrome, lx, tableY+0.018, lz, 0.13, 0.036, 0.18)
		mdnbAddCylinder(mp.chrome, lx, lz, tableY+0.036, tableY+0.30, 0.014, 0.012, 12, false, true)
		// Brass shade arms.
		mdnbAddBox(mp.chrome, lx, tableY+0.31, lz, 0.022, 0.022, 0.24)
		// Classic banker curved shade (emissive warm green-tinted glass).
		mdnbAddCylinder(mp.lamp, lx+0.02, lz, tableY+0.27, tableY+0.36, 0.09, 0.055, 14, true, true)
		mdnbAddBox(mp.lamp, lx+0.02, tableY+0.315, lz, 0.14, 0.08, 0.22)
	}
}

// mdnbBuildCyber builds a sleek futuristic neon-trimmed synth-diner booth with glowing
// holographic menu screen and neon light arch.
func mdnbBuildCyber(mp *mdnbParts, opts mdnbOptions, rng *mdnbRNG) {
	benchW := 1.34
	seatDepth := 0.48
	seatY := 0.45
	backH := 1.12
	tableW := 1.26
	tableD := 0.72
	tableY := 0.76

	// Angular dark chassis benches with metallic side bolsters and neon accent strips.
	mdnbBuildStraightBench(mp, benchW, seatDepth, seatY, backH, -tableD*0.5-0.06, -1, 5, true)
	mdnbBuildStraightBench(mp, benchW, seatDepth, seatY, backH, tableD*0.5+0.06, 1, 5, true)

	// Under-bench and backrest neon edge strips.
	for _, zSign := range []float64{-1, 1} {
		zFront := zSign * (tableD*0.5 + 0.06)
		zBack := zSign * (tableD*0.5 + 0.06 + seatDepth + 0.14)
		mdnbAddBox(mp.lamp, 0, 0.06, zFront+zSign*0.04, benchW-0.08, 0.022, 0.020)
		mdnbAddBox(mp.lamp, 0, backH+0.02, zBack, benchW+0.02, 0.024, 0.024)
	}

	// Dark composite tabletop with neon perimeter groove and heavy angular pedestal.
	mdnbAddBox(mp.tabletop, 0, tableY-0.024, 0, tableW, 0.048, tableD)
	// Glowing neon tabletop edge rail.
	mdnbAddBox(mp.lamp, 0, tableY-0.024, tableD*0.5+0.008, tableW+0.016, 0.016, 0.012)
	mdnbAddBox(mp.lamp, 0, tableY-0.024, -tableD*0.5-0.008, tableW+0.016, 0.016, 0.012)
	// Angular pedestal column.
	mdnbAddBox(mp.chrome, 0, 0.03, 0, 0.42, 0.06, 0.42)
	mdnbAddBox(mp.wood, 0, tableY*0.5, 0, 0.14, tableY-0.08, 0.22)
	mdnbAddBox(mp.lamp, 0, tableY*0.5, 0.115, 0.03, tableY-0.16, 0.012)
	mdnbAddBox(mp.lamp, 0, tableY*0.5, -0.115, 0.03, tableY-0.16, 0.012)

	if opts.props {
		// Glowing tabletop holographic menu projector + floating holo screen.
		hx := -tableW*0.5 + 0.18
		mdnbAddBox(mp.chrome, hx, tableY+0.022, 0, 0.12, 0.044, 0.26)
		mdnbAddBox(mp.lamp, hx, tableY+0.19, 0, 0.014, 0.24, 0.34)
		// Synth-drink canisters and glowing noodle bowl.
		for _, dz := range []float64{-0.20, 0.20} {
			cx := 0.22 + rng.rangeFloat(-0.05, 0.05)
			cz := dz + rng.rangeFloat(-0.02, 0.02)
			mdnbAddCylinder(mp.chrome, cx, cz, tableY, tableY+0.12, 0.032, 0.032, 12, true, true)
			mdnbAddCylinder(mp.lamp, cx, cz, tableY+0.08, tableY+0.10, 0.034, 0.034, 12, false, false)
		}
		// Condiment capsules.
		mdnbAddCylinder(mp.ketchup, -0.12, -0.14, tableY, tableY+0.13, 0.024, 0.014, 10, true, true)
		mdnbAddCylinder(mp.mustard, -0.12, 0.14, tableY, tableY+0.13, 0.024, 0.014, 10, true, true)
	}

	if opts.lamp {
		// Sleek neon light arch spanning over the booth from the -X edge.
		archX := -tableW*0.5 - 0.06
		mdnbAddBox(mp.chrome, archX, 0.80, 0, 0.06, 1.60, 0.12)
		mdnbAddBox(mp.chrome, archX+0.42, 1.58, 0, 0.84, 0.05, 0.10)
		mdnbAddBox(mp.lamp, archX+0.44, 1.545, 0, 0.72, 0.028, 0.06)
	}
}

func mdnbMaterialsForPreset(preset, colorName string) [8]scenemodel.Material {
	upholRGB := mdnbUpholsteryLinear(colorName)

	// Defaults tuned for classic 1950s retro vinyl diner.
	tableRGB := mdnbSRGBToLinear3(0.92, 0.91, 0.87) // white Formica
	tableRough := float32(0.18)
	chromeRGB := mdnbSRGBToLinear3(0.84, 0.86, 0.89) // polished chrome
	chromeRough := float32(0.10)
	chromeMetal := float32(0.96)
	woodRGB := mdnbSRGBToLinear3(0.24, 0.22, 0.21) // dark plinth / trim
	woodRough := float32(0.55)
	upholRough := float32(0.28)
	upholCoat := float32(0.45)
	lampRGB := mdnbSRGBToLinear3(1.00, 0.86, 0.56)
	lampEmissive := float32(2.4)

	switch preset {
	case "curved":
		tableRGB = mdnbSRGBToLinear3(0.94, 0.92, 0.88)
		woodRGB = mdnbSRGBToLinear3(0.32, 0.18, 0.10)
		woodRough = 0.36
		upholRough = 0.32
	case "cafe":
		tableRGB = mdnbSRGBToLinear3(0.56, 0.37, 0.21) // warm oak
		tableRough = 0.34
		chromeRGB = mdnbSRGBToLinear3(0.82, 0.66, 0.32) // brushed brass
		chromeRough = 0.22
		chromeMetal = 0.92
		woodRGB = mdnbSRGBToLinear3(0.44, 0.28, 0.15)
		woodRough = 0.42
		upholRough = 0.46
		upholCoat = 0.15
	case "fastfood":
		tableRGB = mdnbSRGBToLinear3(0.90, 0.88, 0.82)
		tableRough = 0.24
		woodRGB = mdnbSRGBToLinear3(0.20, 0.20, 0.22)
		upholRough = 0.22 // glossy molded fiberglass
		upholCoat = 0.65
	case "noir":
		tableRGB = mdnbSRGBToLinear3(0.20, 0.09, 0.06) // dark mahogany
		tableRough = 0.22
		chromeRGB = mdnbSRGBToLinear3(0.76, 0.60, 0.28) // antique brass
		chromeRough = 0.26
		chromeMetal = 0.90
		woodRGB = mdnbSRGBToLinear3(0.16, 0.07, 0.05)
		woodRough = 0.30
		upholRough = 0.38
		upholCoat = 0.25
		lampRGB = mdnbSRGBToLinear3(0.24, 0.82, 0.44) // green banker lamp shade
		lampEmissive = 2.0
	case "cyber":
		tableRGB = mdnbSRGBToLinear3(0.12, 0.14, 0.18) // dark composite glass
		tableRough = 0.14
		chromeRGB = mdnbSRGBToLinear3(0.46, 0.50, 0.56) // brushed titanium
		chromeRough = 0.24
		chromeMetal = 0.88
		woodRGB = mdnbSRGBToLinear3(0.08, 0.09, 0.13)
		woodRough = 0.40
		upholRough = 0.30
		upholCoat = 0.35
		lampRGB = mdnbSRGBToLinear3(0.12, 0.92, 1.00) // cyan neon / holo
		lampEmissive = 3.2
	}

	ketchupRGB := mdnbSRGBToLinear3(0.78, 0.08, 0.08)
	mustardRGB := mdnbSRGBToLinear3(0.92, 0.72, 0.08)
	ceramicRGB := mdnbSRGBToLinear3(0.93, 0.91, 0.86)

	return [8]scenemodel.Material{
		{
			Name:               "diner_upholstery",
			BaseColor:          math3d.Vec4{X: upholRGB[0], Y: upholRGB[1], Z: upholRGB[2], W: 1},
			Roughness:          upholRough,
			Metallic:           0.02,
			Clearcoat:          upholCoat,
			ClearcoatRoughness: 0.18,
		},
		{
			Name:               "diner_tabletop",
			BaseColor:          math3d.Vec4{X: tableRGB[0], Y: tableRGB[1], Z: tableRGB[2], W: 1},
			Roughness:          tableRough,
			Metallic:           0.04,
			Clearcoat:          0.40,
			ClearcoatRoughness: 0.14,
		},
		{
			Name:      "diner_chrome",
			BaseColor: math3d.Vec4{X: chromeRGB[0], Y: chromeRGB[1], Z: chromeRGB[2], W: 1},
			Roughness: chromeRough,
			Metallic:  chromeMetal,
		},
		{
			Name:      "diner_wood",
			BaseColor: math3d.Vec4{X: woodRGB[0], Y: woodRGB[1], Z: woodRGB[2], W: 1},
			Roughness: woodRough,
			Metallic:  0.02,
		},
		{
			Name:               "diner_ketchup",
			BaseColor:          math3d.Vec4{X: ketchupRGB[0], Y: ketchupRGB[1], Z: ketchupRGB[2], W: 1},
			Roughness:          0.22,
			Metallic:           0.0,
			Clearcoat:          0.40,
			ClearcoatRoughness: 0.15,
		},
		{
			Name:               "diner_mustard",
			BaseColor:          math3d.Vec4{X: mustardRGB[0], Y: mustardRGB[1], Z: mustardRGB[2], W: 1},
			Roughness:          0.24,
			Metallic:           0.0,
			Clearcoat:          0.35,
			ClearcoatRoughness: 0.18,
		},
		{
			Name:               "diner_ceramic",
			BaseColor:          math3d.Vec4{X: ceramicRGB[0], Y: ceramicRGB[1], Z: ceramicRGB[2], W: 1},
			Roughness:          0.16,
			Metallic:           0.0,
			Clearcoat:          0.55,
			ClearcoatRoughness: 0.10,
		},
		{
			Name:               "diner_lamp",
			BaseColor:          math3d.Vec4{X: lampRGB[0], Y: lampRGB[1], Z: lampRGB[2], W: 1},
			Roughness:          0.14,
			Metallic:           0.0,
			Clearcoat:          0.50,
			ClearcoatRoughness: 0.10,
			Emissive: math3d.Vec3{
				X: lampRGB[0] * lampEmissive,
				Y: lampRGB[1] * lampEmissive,
				Z: lampRGB[2] * lampEmissive,
			},
		},
	}
}

func mdnbBuild(opts mdnbOptions) (*scenemodel.Built, mdnbReport, error) {
	if !mdnbValidPreset(opts.preset) {
		return nil, mdnbReport{}, fmt.Errorf("gen mesh dinerbooth: invalid style %q", opts.preset)
	}
	if math.IsNaN(opts.scale) || math.IsInf(opts.scale, 0) || opts.scale < mdnbMinScale || opts.scale > mdnbMaxScale {
		return nil, mdnbReport{}, fmt.Errorf("gen mesh dinerbooth: invalid scale %v", opts.scale)
	}
	colorName := opts.color
	if colorName == "" {
		colorName = mdnbDefaultColorForPreset(opts.preset)
	}
	if !mdnbValidColor(colorName) {
		return nil, mdnbReport{}, fmt.Errorf("gen mesh dinerbooth: invalid color %q", colorName)
	}

	rng := mdnbNewRNG(opts.seed)
	mp := mdnbNewParts()

	switch opts.preset {
	case "retro":
		mdnbBuildRetro(mp, opts, rng)
	case "curved":
		mdnbBuildCurved(mp, opts, rng)
	case "cafe":
		mdnbBuildCafe(mp, opts, rng)
	case "fastfood":
		mdnbBuildFastFood(mp, opts, rng)
	case "noir":
		mdnbBuildNoir(mp, opts, rng)
	case "cyber":
		mdnbBuildCyber(mp, opts, rng)
	}

	// Ground cleanly at Y=0 and apply uniform scale.
	all := mp.all()
	minY := math.Inf(1)
	for _, sm := range all {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		for _, sm := range all {
			for i := range sm.positions {
				sm.positions[i].X = float32(float64(sm.positions[i].X) * opts.scale)
				sm.positions[i].Y = float32((float64(sm.positions[i].Y) - minY) * opts.scale)
				sm.positions[i].Z = float32(float64(sm.positions[i].Z) * opts.scale)
			}
		}
	}

	mats := mdnbMaterialsForPreset(opts.preset, colorName)
	parts := make([]scenemodel.Part, 0, len(all))
	matNames := make([]string, 0, len(all))
	for i, sm := range all {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[i],
		})
		matNames = append(matNames, mats[i].Name)
	}

	objName := "dinerbooth_" + opts.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, mdnbReport{}, fmt.Errorf("gen mesh dinerbooth: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{objName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: objName,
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

	rep := mdnbReport{
		Preset:    opts.preset,
		Color:     colorName,
		Scale:     opts.scale,
		Props:     opts.props,
		Lamp:      opts.lamp,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdnbCleanVec3(bMin),
		BoundsMax: mdnbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdnbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mdnbWriteGLB(outPath string, opts mdnbOptions) (mdnbReport, error) {
	built, rep, err := mdnbBuild(opts)
	if err != nil {
		return mdnbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdnbReport{}, fmt.Errorf("gen mesh dinerbooth: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdnbReport{}, fmt.Errorf("gen mesh dinerbooth: create output dir: %w", err)
	}
	if err := mdnbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdnbReport{}, fmt.Errorf("gen mesh dinerbooth: write output: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdnbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdinerbooth-*.tmp")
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
