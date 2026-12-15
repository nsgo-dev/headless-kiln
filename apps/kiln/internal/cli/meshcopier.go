package cli

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var meshcopierCommand = &command{
	name:    "meshcopier",
	summary: "Generate procedural office photocopier, retro Xerox, blueprint plotter, desktop printer, shredder, and jammed copier GLBs",
	define:  mcopDefine,
}

const (
	mcopDefaultPreset = "office"
	mcopDefaultScale  = 1.0
	mcopDefaultSeed   = int64(1)
	mcopRadialSegs    = 14
)

type mcopOptions struct {
	Preset string
	Scale  float64
	Open   bool
	Lit    bool
	Paper  bool
	Color  string
	Seed   int64
}

type mcopReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Open      bool       `json:"open"`
	Lit       bool       `json:"lit"`
	Paper     bool       `json:"paper"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcopResult struct {
	result
	mcopReport
}

func mcopDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		openLid bool
		lit     bool
		paper   bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "out", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", mcopDefaultPreset, "copier `preset`: office, retro, plotter, desktop, shredder, or jammed")
	fs.Float64Var(&scale, "scale", mcopDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&openLid, "open", false, "raise top scanner/feeder lid exposing glass platen and scan bar")
	fs.BoolVar(&lit, "lit", true, "include lit touchscreen, scanner lamp, and status LEDs")
	fs.BoolVar(&paper, "paper", true, "include stacked output pages, blueprint rolls, and paper reams")
	fs.StringVar(&color, "color", "", "body housing `color`: white, beige, gray, or black (empty uses preset default)")
	fs.Int64Var(&seed, "seed", mcopDefaultSeed, "deterministic PRNG `seed` for paper scatter and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshcopier takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcopier needs -out <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mcopValidPreset(preset) {
			return usagef("-preset must be office, retro, plotter, desktop, shredder, or jammed, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" && !mcopValidColor(color) {
			return usagef("-color must be white, beige, gray, or black, got %q", color)
		}

		opts := mcopOptions{
			Preset: preset,
			Scale:  scale,
			Open:   openLid,
			Lit:    lit,
			Paper:  paper,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mcopWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcopResult{
			result:     result{Version: jsonVersion, Command: "meshcopier"},
			mcopReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, color=%s, scale=%.2f, open=%t, lit=%t, paper=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Open, rep.Lit, rep.Paper, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func mcopValidPreset(p string) bool {
	switch p {
	case "office", "retro", "plotter", "desktop", "shredder", "jammed":
		return true
	default:
		return false
	}
}

func mcopValidColor(c string) bool {
	switch c {
	case "white", "beige", "gray", "black":
		return true
	default:
		return false
	}
}

func mcopDefaultColorForPreset(preset string) string {
	switch preset {
	case "retro":
		return "beige"
	case "plotter", "shredder":
		return "gray"
	default:
		return "white"
	}
}

func mcopBodyLinearRGB(color string) [3]float32 {
	switch color {
	case "beige":
		return mcopSRGBToLinear(0.84, 0.79, 0.68)
	case "gray":
		return mcopSRGBToLinear(0.70, 0.73, 0.76)
	case "black":
		return mcopSRGBToLinear(0.18, 0.19, 0.21)
	default: // white
		return mcopSRGBToLinear(0.90, 0.91, 0.92)
	}
}

func mcopSRGBToLinear(r, g, b float64) [3]float32 {
	conv := func(c float64) float32 {
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return [3]float32{conv(r), conv(g), conv(b)}
}

// Deterministic splitmix64 PRNG.
type mcopRNG struct {
	state uint64
}

func mcopNewRNG(seed int64) *mcopRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcopRNG{state: s}
}

func (r *mcopRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcopRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcopRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// Submesh geometry accumulator.
type mcopSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcopBuilderSet struct {
	body      mcopSubmesh
	trim      mcopSubmesh
	metal     mcopSubmesh
	glass     mcopSubmesh
	screen    mcopSubmesh
	scanbar   mcopSubmesh
	alert     mcopSubmesh
	paper     mcopSubmesh
	blueprint mcopSubmesh
}

func (bs *mcopBuilderSet) all() []*mcopSubmesh {
	return []*mcopSubmesh{
		&bs.body,
		&bs.trim,
		&bs.metal,
		&bs.glass,
		&bs.screen,
		&bs.scanbar,
		&bs.alert,
		&bs.paper,
		&bs.blueprint,
	}
}

func (sm *mcopSubmesh) addQuad(p0, p1, p2, p3 [3]float64, n [3]float64, uScale, vScale float64) {
	base := uint32(len(sm.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4]math3d.Vec2{
		{X: 0, Y: 0},
		{X: float32(uScale), Y: 0},
		{X: float32(uScale), Y: float32(vScale)},
		{X: 0, Y: float32(vScale)},
	}
	for i := 0; i < 4; i++ {
		sm.positions = append(sm.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		sm.normals = append(sm.normals, nv)
		sm.uvs = append(sm.uvs, uvs[i])
	}
	sm.indices = append(sm.indices,
		base, base+1, base+2,
		base, base+2, base+3,
	)
}

func (sm *mcopSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addRotBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mcopRotateXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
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

func (sm *mcopSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	xf := func(lx, ly, lz float64) [3]float64 {
		r := mcopRotateXYZ([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}
	nf := func(nx, ny, nz float64) [3]float64 {
		return mcopRotateXYZ([3]float64{nx, ny, nz}, rx, ry, rz)
	}

	// +Z front
	sm.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1), sx, sy)
	// -Z back
	sm.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1), sx, sy)
	// +X right
	sm.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0), sz, sy)
	// -X left
	sm.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0), sz, sy)
	// +Y top
	sm.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0), sx, sz)
	// -Y bottom
	sm.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0), sx, sz)
}

// addHingedBox places a box with local offset (ox, oy, oz) relative to a hinge at (hx, hy, hz),
// rotated by angleX around the X axis (negative angleX lifts +Z upward).
func (sm *mcopSubmesh) addHingedBox(hx, hy, hz, ox, oy, oz, sx, sy, sz, angleX float64) {
	rotOff := mcopRotateXYZ([3]float64{ox, oy, oz}, angleX, 0, 0)
	sm.addRotBox(hx+rotOff[0], hy+rotOff[1], hz+rotOff[2], sx, sy, sz, angleX, 0, 0)
}

// addCylinder adds a capped cylinder centered at (cx, cy, cz) along axis 'x', 'y', or 'z'.
func (sm *mcopSubmesh) addCylinder(cx, cy, cz, radius, length float64, axis byte, segs int) {
	if radius <= 0 || length <= 0 || segs < 3 {
		return
	}
	half := length * 0.5
	pt := func(u, v, h float64) [3]float64 {
		switch axis {
		case 'x':
			return [3]float64{cx + h, cy + u, cz + v}
		case 'z':
			return [3]float64{cx + u, cy + v, cz + h}
		default: // 'y'
			return [3]float64{cx + u, cy + h, cz + v}
		}
	}
	nm := func(u, v, h float64) [3]float64 {
		switch axis {
		case 'x':
			return [3]float64{h, u, v}
		case 'z':
			return [3]float64{u, v, h}
		default:
			return [3]float64{u, h, v}
		}
	}

	// Side wall
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := pt(c0*radius, s0*radius, -half)
		p1 := pt(c1*radius, s1*radius, -half)
		p2 := pt(c1*radius, s1*radius, half)
		p3 := pt(c0*radius, s0*radius, half)

		base := uint32(len(sm.positions))
		n0 := nm(c0, s0, 0)
		n1 := nm(c1, s1, 0)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		verts := [4][3]float64{p0, p1, p2, p3}
		norms := [4][3]float64{n0, n1, n1, n0}
		uvs := [4]math3d.Vec2{{X: u0, Y: 0}, {X: u1, Y: 0}, {X: u1, Y: 1}, {X: u0, Y: 1}}
		for k := 0; k < 4; k++ {
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(verts[k][0]), Y: float32(verts[k][1]), Z: float32(verts[k][2])})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(norms[k][0]), Y: float32(norms[k][1]), Z: float32(norms[k][2])})
			sm.uvs = append(sm.uvs, uvs[k])
		}
		if axis == 'y' {
			sm.indices = append(sm.indices, base, base+2, base+1, base, base+3, base+2)
		} else {
			sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
		}
	}

	// End caps
	for _, sign := range []float64{-1, 1} {
		h := sign * half
		capN := nm(0, 0, sign)
		centerIdx := uint32(len(sm.positions))
		cp := pt(0, 0, h)
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(cp[0]), Y: float32(cp[1]), Z: float32(cp[2])})
		sm.normals = append(sm.normals, math3d.Vec3{X: float32(capN[0]), Y: float32(capN[1]), Z: float32(capN[2])})
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})

		ringStart := uint32(len(sm.positions))
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			p := pt(c*radius, s*radius, h)
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(capN[0]), Y: float32(capN[1]), Z: float32(capN[2])})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		flip := (sign < 0)
		if axis == 'y' {
			flip = !flip
		}
		for i := 0; i < segs; i++ {
			i0 := ringStart + uint32(i)
			i1 := ringStart + uint32((i+1)%segs)
			if flip {
				sm.indices = append(sm.indices, centerIdx, i1, i0)
			} else {
				sm.indices = append(sm.indices, centerIdx, i0, i1)
			}
		}
	}
}

// addCaster adds a grounded swivel caster wheel at (x, z) with wheel bottom at y=0.
func mcopAddCaster(bs *mcopBuilderSet, x, z, radius float64) {
	// Rubber wheel centered at y = radius
	bs.trim.addCylinder(x, radius, z, radius, radius*0.72, 'x', 12)
	// Metal axle hub
	bs.metal.addCylinder(x, radius, z, radius*0.36, radius*0.86, 'x', 8)
	// Metal fork & top mounting stem
	forkH := radius * 1.15
	bs.metal.addBox(x-radius*0.44, radius+forkH*0.35, z, radius*0.16, forkH, radius*0.65)
	bs.metal.addBox(x+radius*0.44, radius+forkH*0.35, z, radius*0.16, forkH, radius*0.65)
	bs.metal.addBox(x, radius*2.05, z, radius*1.3, radius*0.25, radius*1.3)
}

// mcopAddPaperStack adds a neat or messy stack of individual paper sheets.
func mcopAddPaperStack(sm *mcopSubmesh, cx, yBase, cz, w, d float64, count int, rng *mcopRNG, messy bool) {
	sheetH := 0.0022
	for i := 0; i < count; i++ {
		ox, oz, yaw := 0.0, 0.0, 0.0
		if messy {
			ox = rng.rangeF(-0.025, 0.025)
			oz = rng.rangeF(-0.025, 0.030)
			yaw = rng.rangeF(-0.22, 0.22)
		} else {
			ox = rng.rangeF(-0.003, 0.003)
			oz = rng.rangeF(-0.003, 0.003)
			yaw = rng.rangeF(-0.02, 0.02)
		}
		y := yBase + float64(i)*sheetH + sheetH*0.5
		sm.addRotBox(cx+ox, y, cz+oz, w, sheetH*0.92, d, 0, yaw, 0)
	}
}

// mcopAddReam adds a solid sealed ream of paper (~500 sheets, 0.052m thick).
func mcopAddReam(bs *mcopBuilderSet, cx, yBase, cz, w, d, yaw float64) {
	h := 0.052
	bs.paper.addRotBox(cx, yBase+h*0.5, cz, w, h, d, 0, yaw, 0)
	// Paper wrapper band around the middle
	bs.trim.addRotBox(cx, yBase+h*0.5, cz, w*1.005, h*0.22, d*1.005, 0, yaw, 0)
}

// mcopBuildOffice builds a modern white-and-charcoal floor-standing multifunction corporate photocopier.
func mcopBuildOffice(opts mcopOptions, rng *mcopRNG, bs *mcopBuilderSet, jammed bool) {
	w, d := 0.62, 0.64
	casterR := 0.026
	baseY := casterR * 2.15

	// 4 caster wheels
	mcopAddCaster(bs, -w*0.38, -d*0.38, casterR)
	mcopAddCaster(bs, w*0.38, -d*0.38, casterR)
	mcopAddCaster(bs, -w*0.38, d*0.38, casterR)
	mcopAddCaster(bs, w*0.38, d*0.38, casterR)

	// Base skirt & lower plinth
	bs.trim.addBox(0, baseY+0.025, 0, w*0.96, 0.05, d*0.96)
	drawerBaseY := baseY + 0.05

	// Outer chassis frame (left, right, back walls enclosing the 4 paper cassettes)
	cassetteSectionH := 0.56
	bs.body.addBox(-w*0.46, drawerBaseY+cassetteSectionH*0.5, 0, w*0.08, cassetteSectionH, d)
	bs.body.addBox(w*0.46, drawerBaseY+cassetteSectionH*0.5, 0, w*0.08, cassetteSectionH, d)
	bs.body.addBox(0, drawerBaseY+cassetteSectionH*0.5, -d*0.44, w*0.84, cassetteSectionH, d*0.12)

	// 4 stacked paper cassettes
	drawerH := cassetteSectionH / 4.0
	for i := 0; i < 4; i++ {
		dy := drawerBaseY + (float64(i)+0.5)*drawerH
		pullOut := 0.0
		if jammed && i == 2 {
			pullOut = 0.21
		}
		// Drawer body
		bs.body.addBox(0, dy, 0.02+pullOut, w*0.82, drawerH-0.012, d*0.86)
		// Dark front trim strip & recessed handle
		bs.trim.addBox(0, dy+drawerH*0.18, d*0.46+pullOut, w*0.36, 0.022, 0.016)
		// Metal paper-size indicator plate
		bs.metal.addBox(-w*0.28, dy, d*0.455+pullOut, 0.055, 0.026, 0.008)
		// Paper inside pulled-out jammed drawer
		if jammed && i == 2 && opts.Paper {
			bs.trim.addBox(0, dy-drawerH*0.25, 0.04+pullOut, w*0.76, 0.018, d*0.76)
			mcopAddPaperStack(&bs.paper, 0, dy-drawerH*0.18, 0.08+pullOut, 0.29, 0.21, 10, rng, true)
			// Protruding jammed sheet bent upward
			bs.paper.addRotBox(0.04, dy+0.055, d*0.38+pullOut, 0.21, 0.003, 0.26, -0.42, 0.25, 0.14)
		}
	}

	// Mid print-engine housing with recessed output bin
	midBaseY := drawerBaseY + cassetteSectionH
	midH := 0.29
	// Right pillar housing (fuser/toner bay)
	bs.body.addBox(w*0.24, midBaseY+midH*0.5, 0, w*0.52, midH, d)
	// Rear wall behind output bin
	bs.body.addBox(-w*0.22, midBaseY+midH*0.5, -d*0.32, w*0.56, midH, d*0.36)
	// Left slim column supporting scanner deck
	bs.body.addBox(-w*0.45, midBaseY+midH*0.5, d*0.06, w*0.10, midH, d*0.88)
	// Dark recessed output tray floor & angled ramp
	bs.trim.addBox(-w*0.18, midBaseY+0.025, d*0.08, w*0.46, 0.04, d*0.54)
	bs.trim.addRotBox(-w*0.06, midBaseY+0.065, d*0.06, w*0.22, 0.016, d*0.44, 0, 0, -0.22)

	// Output paper sheets in recessed bin
	if opts.Paper {
		if jammed {
			mcopAddPaperStack(&bs.paper, -w*0.16, midBaseY+0.048, d*0.14, 0.26, 0.21, 12, rng, true)
			// Spilling sheet overhanging front of output bin
			bs.paper.addRotBox(-w*0.14, midBaseY+0.075, d*0.38, 0.22, 0.003, 0.28, 0.35, -0.18, 0.12)
		} else {
			mcopAddPaperStack(&bs.paper, -w*0.17, midBaseY+0.048, d*0.10, 0.26, 0.21, 7, rng, false)
		}
	}

	// Right-side fold-out bypass tray
	bs.trim.addRotBox(w*0.50+0.08, midBaseY+0.12, 0.0, 0.20, 0.016, 0.32, 0, 0, 0.34)
	bs.metal.addRotBox(w*0.50+0.08, midBaseY+0.135, -0.12, 0.18, 0.018, 0.010, 0, 0, 0.34)
	bs.metal.addRotBox(w*0.50+0.08, midBaseY+0.135, 0.12, 0.18, 0.018, 0.010, 0, 0, 0.34)
	if opts.Paper {
		bs.paper.addRotBox(w*0.50+0.07, midBaseY+0.132, 0.0, 0.17, 0.008, 0.21, 0, 0, 0.34)
	}

	// Upper scanner deck (flatbed platen frame)
	scanBaseY := midBaseY + midH
	scanH := 0.095
	// Perimeter walls around recessed platen glass
	bs.body.addBox(0, scanBaseY+scanH*0.5, -d*0.42, w, scanH, d*0.16)
	bs.body.addBox(0, scanBaseY+scanH*0.5, d*0.42, w, scanH, d*0.16)
	bs.body.addBox(-w*0.42, scanBaseY+scanH*0.5, 0, w*0.16, scanH, d*0.68)
	bs.body.addBox(w*0.42, scanBaseY+scanH*0.5, 0, w*0.16, scanH, d*0.68)
	// Dark interior scanner bed floor
	bs.trim.addBox(0, scanBaseY+0.025, 0, w*0.72, 0.04, d*0.72)
	// Metal guide rails inside scanner bed
	bs.metal.addBox(0, scanBaseY+0.052, -d*0.24, w*0.64, 0.008, 0.010)
	bs.metal.addBox(0, scanBaseY+0.052, d*0.24, w*0.64, 0.008, 0.010)
	// Glowing green scanner light bar carriage
	barX := rng.rangeF(-0.14, 0.14)
	bs.trim.addBox(barX, scanBaseY+0.058, 0, 0.036, 0.018, d*0.62)
	bs.scanbar.addBox(barX, scanBaseY+0.071, 0, 0.016, 0.010, d*0.58)
	// Clear scanner platen glass sitting flush at top of scanner deck
	bs.glass.addBox(0, scanBaseY+scanH-0.008, 0, w*0.72, 0.008, d*0.70)

	// Jammed sheet caught diagonally on the glass platen
	if jammed && opts.Paper {
		bs.paper.addRotBox(-0.04, scanBaseY+scanH+0.004, 0.04, 0.22, 0.003, 0.29, 0.02, 0.34, -0.03)
	}

	// Hinged top Automatic Document Feeder (ADF) lid
	hingeY := scanBaseY + scanH
	hingeZ := -d * 0.45
	lidAngle := 0.0
	if jammed {
		lidAngle = -0.96 // ~55 degrees open
	} else if opts.Open {
		lidAngle = -0.82 // ~47 degrees open
	}
	// Rear hinges
	bs.metal.addBox(-w*0.30, hingeY+0.015, hingeZ, 0.05, 0.03, 0.04)
	bs.metal.addBox(w*0.30, hingeY+0.015, hingeZ, 0.05, 0.03, 0.04)
	// Main lid slab
	bs.body.addHingedBox(0, hingeY, hingeZ, 0, 0.022, d*0.45, w*0.98, 0.044, d*0.94, lidAngle)
	// White foam backing pad on underside of lid
	bs.paper.addHingedBox(0, hingeY, hingeZ, 0, 0.004, d*0.45, w*0.72, 0.006, d*0.68, lidAngle)
	// ADF roller hump on left side of lid
	bs.body.addHingedBox(0, hingeY, hingeZ, -w*0.24, 0.072, d*0.45, w*0.42, 0.064, d*0.78, lidAngle)
	// Dark ADF paper input tray on right side of lid
	bs.trim.addHingedBox(0, hingeY, hingeZ, w*0.18, 0.062, d*0.45, w*0.44, 0.014, d*0.62, lidAngle)
	if opts.Paper && !jammed {
		bs.paper.addHingedBox(0, hingeY, hingeZ, w*0.18, 0.072, d*0.45, 0.22, 0.008, 0.28, lidAngle)
	}

	// Front-right tilting touchscreen console
	conX := w * 0.26
	conY := scanBaseY + scanH + 0.02
	conZ := d*0.50 + 0.06
	// Support arm
	bs.trim.addBox(conX, scanBaseY+scanH*0.7, d*0.48, 0.07, 0.05, 0.09)
	// Tilted console bezel (angled back toward user)
	tilt := -0.58
	bs.trim.addRotBox(conX, conY, conZ, 0.28, 0.026, 0.17, tilt, 0, 0)
	// Backlit touchscreen panel
	bs.screen.addRotBox(conX-0.04, conY+0.012, conZ+0.006, 0.16, 0.006, 0.11, tilt, 0, 0)
	// Physical Start button (green) and Stop button (red)
	bs.scanbar.addRotBox(conX+0.09, conY+0.014, conZ+0.025, 0.030, 0.010, 0.030, tilt, 0, 0)
	bs.alert.addRotBox(conX+0.09, conY+0.014, conZ-0.025, 0.026, 0.010, 0.026, tilt, 0, 0)

	// Jammed preset: glowing red error LED beacon + scattered floor paper sheets
	if jammed {
		bs.trim.addCylinder(w*0.42, scanBaseY+scanH+0.012, d*0.42, 0.022, 0.024, 'y', 12)
		bs.alert.addCylinder(w*0.42, scanBaseY+scanH+0.040, d*0.42, 0.018, 0.036, 'y', 12)
		bs.alert.addRotBox(conX-0.04, conY+0.016, conZ-0.062, 0.14, 0.008, 0.014, tilt, 0, 0)

		if opts.Paper {
			// Scattered paper sheets on the floor around the front and sides
			for i := 0; i < 10; i++ {
				angle := rng.rangeF(-0.9, 0.9) * math.Pi
				dist := rng.rangeF(0.46, 0.78)
				px := math.Sin(angle) * dist
				pz := math.Abs(math.Cos(angle))*dist + 0.12
				if i%3 == 0 {
					px = rng.rangeF(-0.52, 0.52)
					pz = rng.rangeF(0.42, 0.76)
				}
				yaw := rng.rangeF(0, 2*math.Pi)
				bs.paper.addRotBox(px, 0.002+float64(i)*0.0004, pz, 0.21, 0.002, 0.29, 0, yaw, 0)
			}
		}
	}
}

// mcopBuildRetro builds a chunky 1980s beige Xerox photocopier with angled button panel and side sorter bins.
func mcopBuildRetro(opts mcopOptions, rng *mcopRNG, bs *mcopBuilderSet) {
	w, d := 0.68, 0.60
	casterR := 0.024
	baseY := casterR * 2.1

	// 4 caster wheels under main cabinet
	mcopAddCaster(bs, -w*0.40, -d*0.38, casterR)
	mcopAddCaster(bs, w*0.40, -d*0.38, casterR)
	mcopAddCaster(bs, -w*0.40, d*0.38, casterR)
	mcopAddCaster(bs, w*0.40, d*0.38, casterR)

	// Dark recessed toe-kick base
	bs.trim.addBox(0, baseY+0.03, 0, w*0.92, 0.06, d*0.90)

	// Lower storage cabinet with twin doors
	cabY := baseY + 0.06
	cabH := 0.44
	bs.body.addBox(0, cabY+cabH*0.5, 0, w, cabH, d)
	// Door seam & vertical dark handles
	bs.trim.addBox(0, cabY+cabH*0.5, d*0.502, 0.008, cabH*0.90, 0.006)
	bs.trim.addBox(-0.04, cabY+cabH*0.55, d*0.512, 0.016, 0.12, 0.020)
	bs.trim.addBox(0.04, cabY+cabH*0.55, d*0.512, 0.016, 0.12, 0.020)

	// Chunky upper Xerox engine body
	engY := cabY + cabH
	engH := 0.36
	bs.body.addBox(0, engY+engH*0.5, 0, w*1.04, engH, d*1.02)
	// Front paper cassette drawer
	bs.trim.addBox(-w*0.14, engY+0.11, d*0.515, w*0.54, 0.11, 0.022)
	bs.body.addBox(-w*0.14, engY+0.11, d*0.525, w*0.48, 0.085, 0.014)
	bs.trim.addBox(-w*0.14, engY+0.11, d*0.535, 0.16, 0.022, 0.014)

	// Side louver vents on left side
	for i := 0; i < 6; i++ {
		vy := engY + 0.07 + float64(i)*0.042
		bs.trim.addBox(-w*0.525, vy, 0, 0.014, 0.016, d*0.58)
	}

	// Angled 1980s front button control panel
	panelY := engY + engH - 0.04
	panelZ := d*0.52 + 0.05
	bs.trim.addRotBox(0, panelY, panelZ, w*0.96, 0.055, 0.15, -0.52, 0, 0)
	// Retro LED counter display
	bs.screen.addRotBox(-w*0.26, panelY+0.028, panelZ+0.010, 0.13, 0.008, 0.048, -0.52, 0, 0)
	// Chunky keypad buttons (3x4 grid)
	for row := 0; row < 3; row++ {
		for col := 0; col < 4; col++ {
			bx := -0.02 + float64(col)*0.032
			bz := panelZ - 0.022 + float64(row)*0.024
			by := panelY + 0.028 + float64(1-row)*0.012
			bs.body.addRotBox(bx, by, bz, 0.022, 0.012, 0.018, -0.52, 0, 0)
		}
	}
	// Big green Copy button & red Clear/Stop button
	bs.scanbar.addRotBox(w*0.32, panelY+0.032, panelZ+0.018, 0.052, 0.014, 0.042, -0.52, 0, 0)
	bs.alert.addRotBox(w*0.22, panelY+0.030, panelZ+0.018, 0.034, 0.012, 0.032, -0.52, 0, 0)

	// Glass platen & scanner lamp bar at top
	topY := engY + engH
	bs.trim.addBox(0, topY+0.015, 0, w*0.80, 0.03, d*0.76)
	bs.scanbar.addBox(rng.rangeF(-0.12, 0.12), topY+0.026, 0, 0.018, 0.010, d*0.64)
	bs.glass.addBox(0, topY+0.032, 0, w*0.76, 0.008, d*0.72)

	// Hinged flat platen cover lid
	hingeZ := -d * 0.48
	lidAngle := 0.0
	if opts.Open {
		lidAngle = -0.84
	}
	bs.metal.addBox(-w*0.30, topY+0.04, hingeZ, 0.05, 0.025, 0.035)
	bs.metal.addBox(w*0.30, topY+0.04, hingeZ, 0.05, 0.025, 0.035)
	bs.body.addHingedBox(0, topY+0.036, hingeZ, 0, 0.025, d*0.48, w*0.98, 0.048, d*0.94, lidAngle)
	bs.paper.addHingedBox(0, topY+0.036, hingeZ, 0, 0.003, d*0.48, w*0.74, 0.006, d*0.70, lidAngle)

	// Right-side 6-bin collator/sorter tower
	sortX := w*0.52 + 0.17
	sortW := 0.30
	sortH := 0.72
	sortBaseY := baseY + 0.14
	bs.body.addBox(sortX-sortW*0.42, sortBaseY+sortH*0.5, 0, 0.045, sortH, d*0.76)
	bs.metal.addBox(sortX, baseY+0.07, -d*0.26, 0.03, 0.14, 0.03)
	bs.metal.addBox(sortX, baseY+0.07, d*0.26, 0.03, 0.14, 0.03)
	mcopAddCaster(bs, sortX+sortW*0.28, -d*0.26, casterR)
	mcopAddCaster(bs, sortX+sortW*0.28, d*0.26, casterR)
	bs.trim.addBox(sortX, baseY+0.015, 0, sortW, 0.03, d*0.64)

	for i := 0; i < 6; i++ {
		ty := sortBaseY + 0.07 + float64(i)*0.105
		bs.trim.addRotBox(sortX+0.02, ty, 0, sortW*0.86, 0.014, d*0.68, 0, 0, 0.24)
		if opts.Paper && (i%2 == 0 || i == 1) {
			bs.paper.addRotBox(sortX+0.03, ty+0.014, rng.rangeF(-0.02, 0.02), 0.22, 0.006, 0.28, 0, 0, 0.24)
		}
	}
}

// mcopBuildPlotter builds an architectural wide-format roll-fed blueprint plotter on wheeled steel legs.
func mcopBuildPlotter(opts mcopOptions, rng *mcopRNG, bs *mcopBuilderSet) {
	w := 1.32
	d := 0.56
	casterR := 0.028
	legBaseY := casterR * 2.1
	chassisY := 0.76

	// 4 caster wheels
	legX := w * 0.44
	legZ := d * 0.40
	mcopAddCaster(bs, -legX, -legZ, casterR)
	mcopAddCaster(bs, legX, -legZ, casterR)
	mcopAddCaster(bs, -legX, legZ, casterR)
	mcopAddCaster(bs, legX, legZ, casterR)

	// Tubular steel stand legs, side feet bars, and horizontal crossbar
	bs.metal.addBox(-legX, legBaseY+0.02, 0, 0.045, 0.04, d*0.86)
	bs.metal.addBox(legX, legBaseY+0.02, 0, 0.045, 0.04, d*0.86)
	legH := chassisY - legBaseY
	bs.metal.addCylinder(-legX, legBaseY+legH*0.5, 0, 0.024, legH, 'y', 12)
	bs.metal.addCylinder(legX, legBaseY+legH*0.5, 0, 0.024, legH, 'y', 12)
	// Lower stability crossbar
	bs.metal.addCylinder(0, legBaseY+0.20, -0.06, 0.018, legX*2.0, 'x', 10)
	// Catch basket frame & sling
	bs.metal.addCylinder(0, legBaseY+0.34, legZ*0.75, 0.012, legX*1.92, 'x', 10)
	bs.trim.addRotBox(0, legBaseY+0.28, legZ*0.36, legX*1.86, 0.010, d*0.48, 0.28, 0, 0)

	// Main wide-format printer gantry chassis
	chH := 0.25
	chD := 0.34
	bs.body.addBox(0, chassisY+chH*0.5, 0, w, chH, chD)
	// End caps in dark trim
	bs.trim.addBox(-w*0.48, chassisY+chH*0.5, 0, w*0.06, chH*1.04, chD*1.04)
	bs.trim.addBox(w*0.48, chassisY+chH*0.5, 0, w*0.06, chH*1.04, chD*1.04)
	// Front output slot bezel
	bs.trim.addBox(0, chassisY+0.06, chD*0.505, w*0.84, 0.048, 0.024)
	// Internal steel printhead carriage rail & printhead carriage
	bs.metal.addCylinder(0, chassisY+chH*0.72, 0.04, 0.012, w*0.84, 'x', 10)
	headX := rng.rangeF(-0.32, 0.32)
	bs.trim.addBox(headX, chassisY+chH*0.72, 0.04, 0.11, 0.065, 0.075)
	bs.scanbar.addBox(headX, chassisY+chH*0.76, 0.08, 0.030, 0.012, 0.008)

	// Hinged transparent top viewing cover
	hingeZ := -chD * 0.35
	lidAngle := 0.0
	if opts.Open {
		lidAngle = -0.88
	}
	bs.glass.addHingedBox(0, chassisY+chH, hingeZ, 0, 0.010, chD*0.42, w*0.82, 0.012, chD*0.64, lidAngle)
	bs.trim.addHingedBox(0, chassisY+chH, hingeZ, 0, 0.012, chD*0.74, w*0.84, 0.018, 0.024, lidAngle)

	// Rear roll-feed media housing & visible paper roll
	bs.body.addBox(0, chassisY+0.12, -chD*0.58, w*0.88, 0.14, 0.16)
	bs.metal.addCylinder(0, chassisY+0.12, -chD*0.66, 0.016, w*0.92, 'x', 10)
	if opts.Paper {
		bs.paper.addCylinder(0, chassisY+0.12, -chD*0.66, 0.056, w*0.82, 'x', mcopRadialSegs)
	}

	// Right-side operator console panel
	bs.trim.addRotBox(w*0.44, chassisY+chH+0.02, chD*0.32, 0.14, 0.022, 0.11, -0.45, 0, 0)
	bs.screen.addRotBox(w*0.44, chassisY+chH+0.032, chD*0.32, 0.085, 0.006, 0.055, -0.45, 0, 0)
	bs.scanbar.addRotBox(w*0.44+0.048, chassisY+chH+0.032, chD*0.35, 0.014, 0.008, 0.014, -0.45, 0, 0)

	// Overhanging rolled cyan blueprint emerging from front output slot
	if opts.Paper {
		bpW := w * 0.72
		// Angled upper sheet emerging from slot
		bs.blueprint.addRotBox(0, chassisY-0.02, chD*0.58, bpW, 0.004, 0.22, 0.88, 0, 0)
		// Vertical hanging mid section
		bs.blueprint.addBox(0, chassisY-0.22, chD*0.66, bpW, 0.28, 0.004)
		// Curled cyan blueprint scroll at bottom edge
		bs.blueprint.addCylinder(0, chassisY-0.36, chD*0.635, 0.028, bpW, 'x', mcopRadialSegs)
		// Crisp white blueprint border/title-block accent strips
		bs.paper.addBox(0, chassisY-0.22, chD*0.663, bpW*0.92, 0.012, 0.002)
		bs.paper.addBox(bpW*0.32, chassisY-0.29, chD*0.663, bpW*0.24, 0.06, 0.002)
	}
}

// mcopBuildDesktop builds a compact workgroup laser printer + scanner combo resting on a rolling file cart.
func mcopBuildDesktop(opts mcopOptions, rng *mcopRNG, bs *mcopBuilderSet) {
	cartW, cartD := 0.56, 0.48
	casterR := 0.022
	cartBaseY := casterR * 2.1
	cartH := 0.64

	// 4 casters under file cart
	mcopAddCaster(bs, -cartW*0.42, -cartD*0.40, casterR)
	mcopAddCaster(bs, cartW*0.42, -cartD*0.40, casterR)
	mcopAddCaster(bs, -cartW*0.42, cartD*0.40, casterR)
	mcopAddCaster(bs, cartW*0.42, cartD*0.40, casterR)

	// 4 metal tubular cart posts
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.metal.addCylinder(sx*cartW*0.44, cartBaseY+cartH*0.5, sz*cartD*0.42, 0.014, cartH, 'y', 10)
		}
	}
	// Lower shelf & upper shelf
	lowShelfY := cartBaseY + 0.06
	topShelfY := cartBaseY + cartH
	bs.trim.addBox(0, lowShelfY, 0, cartW, 0.024, cartD)
	bs.trim.addBox(0, topShelfY, 0, cartW, 0.026, cartD)
	// Side safety rails on lower shelf
	bs.metal.addBox(-cartW*0.46, lowShelfY+0.08, 0, 0.010, 0.010, cartD*0.86)
	bs.metal.addBox(cartW*0.46, lowShelfY+0.08, 0, 0.010, 0.010, cartD*0.86)

	// Paper reams stored on lower shelf
	if opts.Paper {
		mcopAddReam(bs, -0.12, lowShelfY+0.012, 0.02, 0.22, 0.30, rng.rangeF(-0.04, 0.04))
		mcopAddReam(bs, -0.12, lowShelfY+0.064, 0.02, 0.22, 0.30, rng.rangeF(-0.04, 0.04))
		mcopAddReam(bs, 0.13, lowShelfY+0.012, -0.01, 0.22, 0.30, rng.rangeF(-0.05, 0.05))
	}

	// Compact desktop laser printer + flatbed scanner on top shelf
	pw, pd := 0.46, 0.40
	pBaseY := topShelfY + 0.013
	// Lower paper cassette & body
	bs.body.addBox(0, pBaseY+0.11, 0, pw, 0.22, pd)
	bs.trim.addBox(0, pBaseY+0.045, pd*0.505, pw*0.78, 0.065, 0.018)
	// Recessed output bay
	bs.trim.addBox(0, pBaseY+0.19, pd*0.18, pw*0.74, 0.05, pd*0.58)
	if opts.Paper {
		mcopAddPaperStack(&bs.paper, 0, pBaseY+0.215, pd*0.20, 0.21, 0.26, 5, rng, false)
	}

	// Flatbed scanner module on top
	scanY := pBaseY + 0.22
	bs.body.addBox(0, scanY+0.04, 0, pw*1.02, 0.08, pd*1.02)
	bs.trim.addBox(0, scanY+0.068, 0, pw*0.80, 0.02, pd*0.76)
	bs.scanbar.addBox(rng.rangeF(-0.08, 0.08), scanY+0.075, 0, 0.014, 0.008, pd*0.66)
	bs.glass.addBox(0, scanY+0.082, 0, pw*0.78, 0.006, pd*0.74)

	// Front tilted LCD control strip
	bs.trim.addRotBox(0, scanY+0.04, pd*0.53, pw*0.88, 0.024, 0.075, -0.55, 0, 0)
	bs.screen.addRotBox(-0.06, scanY+0.050, pd*0.54, 0.11, 0.006, 0.042, -0.55, 0, 0)
	bs.scanbar.addRotBox(0.12, scanY+0.050, pd*0.54, 0.022, 0.008, 0.022, -0.55, 0, 0)

	// Hinged top scanner lid
	hingeZ := -pd * 0.48
	lidAngle := 0.0
	if opts.Open {
		lidAngle = -0.82
	}
	bs.body.addHingedBox(0, scanY+0.084, hingeZ, 0, 0.016, pd*0.48, pw*1.00, 0.032, pd*0.96, lidAngle)
	bs.paper.addHingedBox(0, scanY+0.084, hingeZ, 0, 0.002, pd*0.48, pw*0.76, 0.004, pd*0.72, lidAngle)
}

// mcopBuildShredder builds a heavy-duty office paper shredder paired with a recycling bin and ream stack.
func mcopBuildShredder(opts mcopOptions, rng *mcopRNG, bs *mcopBuilderSet) {
	// Heavy-duty shredder positioned at X = -0.22
	sx := -0.22
	sw, sd := 0.42, 0.34
	casterR := 0.022
	baseY := casterR * 2.1

	mcopAddCaster(bs, sx-sw*0.38, -sd*0.36, casterR)
	mcopAddCaster(bs, sx+sw*0.38, -sd*0.36, casterR)
	mcopAddCaster(bs, sx-sw*0.38, sd*0.36, casterR)
	mcopAddCaster(bs, sx+sw*0.38, sd*0.36, casterR)

	// Shredder outer cabinet (left, right, back, top head)
	cabH := 0.60
	bs.body.addBox(sx-sw*0.44, baseY+cabH*0.5, 0, sw*0.12, cabH, sd)
	bs.body.addBox(sx+sw*0.44, baseY+cabH*0.5, 0, sw*0.12, cabH, sd)
	bs.body.addBox(sx, baseY+cabH*0.5, -sd*0.44, sw*0.76, cabH, sd*0.12)
	bs.trim.addBox(sx, baseY+0.015, 0, sw, 0.03, sd)

	// Pull-out waste bin (slides forward if -open is set)
	binPull := 0.0
	if opts.Open {
		binPull = 0.16
	}
	binH := cabH - 0.06
	bs.body.addBox(sx, baseY+0.03+binH*0.5, 0.02+binPull, sw*0.74, binH, sd*0.84)
	// Front handle & vertical fill-level window
	bs.trim.addBox(sx, baseY+binH-0.02, sd*0.45+binPull, sw*0.36, 0.024, 0.020)
	bs.glass.addBox(sx, baseY+0.03+binH*0.46, sd*0.445+binPull, 0.065, binH*0.64, 0.008)
	if opts.Paper {
		// Shredded paper fill visible behind window
		bs.paper.addBox(sx, baseY+0.03+binH*0.32, sd*0.42+binPull, 0.056, binH*0.42, 0.012)
	}

	// Upper shredder cutter head
	headY := baseY + cabH
	headH := 0.14
	bs.trim.addBox(sx, headY+headH*0.5, 0, sw*1.02, headH, sd*1.02)
	// Angled top deck with paper feed throat slot
	bs.body.addRotBox(sx, headY+headH+0.01, -0.02, sw*0.94, 0.024, sd*0.86, 0.12, 0, 0)
	bs.trim.addBox(sx, headY+headH+0.022, 0.02, sw*0.72, 0.014, 0.022)
	// Control LEDs (ready green, bin-full/jam red)
	bs.scanbar.addBox(sx+sw*0.32, headY+headH+0.028, sd*0.26, 0.020, 0.008, 0.014)
	bs.alert.addBox(sx+sw*0.24, headY+headH+0.028, sd*0.26, 0.016, 0.008, 0.014)

	// Paper sheet actively feeding into the shredder throat
	if opts.Paper {
		bs.paper.addRotBox(sx, headY+headH+0.11, 0.01, 0.21, 0.18, 0.003, -0.18, rng.rangeF(-0.04, 0.04), 0)
	}

	// Paired office recycling bin on the right (X = +0.26)
	rx := 0.26
	rw, rd, rh := 0.34, 0.26, 0.44
	bs.blueprint.addBox(rx, 0.015, 0, rw*0.88, 0.03, rd*0.88)
	bs.blueprint.addBox(rx-rw*0.44, rh*0.5, 0, 0.022, rh, rd)
	bs.blueprint.addBox(rx+rw*0.44, rh*0.5, 0, 0.022, rh, rd)
	bs.blueprint.addBox(rx, rh*0.5, -rd*0.44, rw, rh, 0.022)
	bs.blueprint.addBox(rx, rh*0.5, rd*0.44, rw, rh, 0.022)
	// Top rim
	bs.blueprint.addBox(rx, rh+0.012, 0, rw*1.06, 0.024, rd*1.06)
	if opts.Paper {
		// Discarded angled sheets inside recycling bin
		for i := 0; i < 6; i++ {
			px := rx + rng.rangeF(-0.08, 0.08)
			pz := rng.rangeF(-0.05, 0.05)
			py := 0.26 + float64(i)*0.032
			bs.paper.addRotBox(px, py, pz, 0.20, 0.003, 0.22, rng.rangeF(-0.5, 0.5), rng.rangeF(-0.6, 0.6), rng.rangeF(-0.4, 0.4))
		}
	}

	// Ream stack of fresh paper resting beside the recycling bin
	if opts.Paper {
		stackX := 0.26
		stackZ := 0.28
		bs.trim.addBox(stackX, 0.008, stackZ, 0.26, 0.016, 0.34)
		for i := 0; i < 3; i++ {
			mcopAddReam(bs, stackX, 0.016+float64(i)*0.052, stackZ, 0.22, 0.30, rng.rangeF(-0.05, 0.05))
		}
	}
}

func mcopBuild(opts mcopOptions) (*scenemodel.Built, mcopReport, error) {
	if !mcopValidPreset(opts.Preset) {
		return nil, mcopReport{}, fmt.Errorf("meshcopier: unsupported preset %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mcopReport{}, fmt.Errorf("meshcopier: scale must be finite and > 0, got %v", opts.Scale)
	}
	color := opts.Color
	if color == "" {
		color = mcopDefaultColorForPreset(opts.Preset)
	}
	if !mcopValidColor(color) {
		return nil, mcopReport{}, fmt.Errorf("meshcopier: unsupported color %q", color)
	}

	bs := &mcopBuilderSet{}
	rng := mcopNewRNG(opts.Seed)

	switch opts.Preset {
	case "office":
		mcopBuildOffice(opts, rng, bs, false)
	case "jammed":
		mcopBuildOffice(opts, rng, bs, true)
	case "retro":
		mcopBuildRetro(opts, rng, bs)
	case "plotter":
		mcopBuildPlotter(opts, rng, bs)
	case "desktop":
		mcopBuildDesktop(opts, rng, bs)
	case "shredder":
		mcopBuildShredder(opts, rng, bs)
	}

	// Apply uniform scale and ground cleanly onto Y = 0.
	minY := math.Inf(1)
	for _, sm := range bs.all() {
		for i := range sm.positions {
			sm.positions[i].X *= float32(opts.Scale)
			sm.positions[i].Y *= float32(opts.Scale)
			sm.positions[i].Z *= float32(opts.Scale)
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && minY != 0 {
		shift := float32(minY)
		for _, sm := range bs.all() {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
		}
	}

	bodyLin := mcopBodyLinearRGB(color)
	trimLin := mcopSRGBToLinear(0.16, 0.17, 0.19)
	metalLin := mcopSRGBToLinear(0.76, 0.78, 0.81)
	glassLin := mcopSRGBToLinear(0.82, 0.92, 0.96)
	paperLin := mcopSRGBToLinear(0.96, 0.96, 0.94)
	blueprintLin := mcopSRGBToLinear(0.12, 0.44, 0.78)

	screenLin := mcopSRGBToLinear(0.10, 0.12, 0.15)
	var screenEmissive math3d.Vec3
	if opts.Lit {
		screenLin = mcopSRGBToLinear(0.22, 0.68, 0.95)
		screenEmissive = math3d.Vec3{X: screenLin[0] * 2.2, Y: screenLin[1] * 2.2, Z: screenLin[2] * 2.2}
	}

	scanLin := mcopSRGBToLinear(0.16, 0.30, 0.18)
	var scanEmissive math3d.Vec3
	if opts.Lit {
		scanLin = mcopSRGBToLinear(0.18, 0.95, 0.36)
		scanEmissive = math3d.Vec3{X: scanLin[0] * 3.0, Y: scanLin[1] * 3.0, Z: scanLin[2] * 3.0}
	}

	alertLin := mcopSRGBToLinear(0.36, 0.10, 0.10)
	var alertEmissive math3d.Vec3
	if opts.Lit {
		alertLin = mcopSRGBToLinear(0.98, 0.16, 0.14)
		strength := float32(1.8)
		if opts.Preset == "jammed" {
			strength = 3.6
		}
		alertEmissive = math3d.Vec3{X: alertLin[0] * strength, Y: alertLin[1] * strength, Z: alertLin[2] * strength}
	}

	type mcopSlot struct {
		name string
		mesh *mcopSubmesh
		mat  scenemodel.Material
	}
	slots := []mcopSlot{
		{
			name: "copier_body",
			mesh: &bs.body,
			mat: scenemodel.Material{
				Name:      "copier_body",
				BaseColor: math3d.Vec4{X: bodyLin[0], Y: bodyLin[1], Z: bodyLin[2], W: 1.0},
				Roughness: 0.48,
				Metallic:  0.04,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "copier_trim",
			mesh: &bs.trim,
			mat: scenemodel.Material{
				Name:      "copier_trim",
				BaseColor: math3d.Vec4{X: trimLin[0], Y: trimLin[1], Z: trimLin[2], W: 1.0},
				Roughness: 0.62,
				Metallic:  0.06,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "copier_metal",
			mesh: &bs.metal,
			mat: scenemodel.Material{
				Name:      "copier_metal",
				BaseColor: math3d.Vec4{X: metalLin[0], Y: metalLin[1], Z: metalLin[2], W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "copier_glass",
			mesh: &bs.glass,
			mat: scenemodel.Material{
				Name:        "copier_glass",
				BaseColor:   math3d.Vec4{X: glassLin[0], Y: glassLin[1], Z: glassLin[2], W: 0.34},
				Roughness:   0.08,
				Metallic:    0.05,
				IOR:         1.5,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			name: "copier_screen",
			mesh: &bs.screen,
			mat: scenemodel.Material{
				Name:      "copier_screen",
				BaseColor: math3d.Vec4{X: screenLin[0], Y: screenLin[1], Z: screenLin[2], W: 1.0},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  screenEmissive,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "copier_scanbar",
			mesh: &bs.scanbar,
			mat: scenemodel.Material{
				Name:      "copier_scanbar",
				BaseColor: math3d.Vec4{X: scanLin[0], Y: scanLin[1], Z: scanLin[2], W: 1.0},
				Roughness: 0.16,
				Metallic:  0.04,
				Emissive:  scanEmissive,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "copier_alert",
			mesh: &bs.alert,
			mat: scenemodel.Material{
				Name:      "copier_alert",
				BaseColor: math3d.Vec4{X: alertLin[0], Y: alertLin[1], Z: alertLin[2], W: 1.0},
				Roughness: 0.18,
				Metallic:  0.04,
				Emissive:  alertEmissive,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "copier_paper",
			mesh: &bs.paper,
			mat: scenemodel.Material{
				Name:      "copier_paper",
				BaseColor: math3d.Vec4{X: paperLin[0], Y: paperLin[1], Z: paperLin[2], W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "copier_blueprint",
			mesh: &bs.blueprint,
			mat: scenemodel.Material{
				Name:      "copier_blueprint",
				BaseColor: math3d.Vec4{X: blueprintLin[0], Y: blueprintLin[1], Z: blueprintLin[2], W: 1.0},
				Roughness: 0.72,
				Metallic:  0.02,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make(map[uint32]string, len(slots))
	usedMats := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		m := render3d.Mesh{
			Positions: sl.mesh.positions,
			Normals:   sl.mesh.normals,
			UVs:       sl.mesh.uvs,
			Indices:   sl.mesh.indices,
		}
		for _, v := range m.Positions {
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
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		nextID++
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	nodeName := "copier_" + opts.Preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcopReport{}, fmt.Errorf("meshcopier: build scene graph: %w", err)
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
	scene.NameMaterials(built, matNames)

	rep := mcopReport{
		Preset:    opts.Preset,
		Color:     color,
		Scale:     opts.Scale,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Paper:     opts.Paper,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: usedMats,
		BoundsMin: mcopCleanVec3(bMin),
		BoundsMax: mcopCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcopCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mcopWriteGLB(outPath string, opts mcopOptions) (mcopReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcopReport{}, errors.New("meshcopier: output path is required")
	}
	built, rep, err := mcopBuild(opts)
	if err != nil {
		return mcopReport{}, err
	}
	glbBytes, _, err := scene.ExportGLB(built, nil)
	if err != nil {
		return mcopReport{}, fmt.Errorf("meshcopier: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return mcopReport{}, fmt.Errorf("meshcopier: create output dir: %w", err)
		}
	}
	tmp, err := os.CreateTemp(dir, ".meshcopier-*.glb")
	if err != nil {
		return mcopReport{}, fmt.Errorf("meshcopier: create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		return mcopReport{}, fmt.Errorf("meshcopier: write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return mcopReport{}, fmt.Errorf("meshcopier: close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return mcopReport{}, fmt.Errorf("meshcopier: rename output file: %w", err)
	}
	cleanup = false

	rep.Output = outPath
	return rep, nil
}
