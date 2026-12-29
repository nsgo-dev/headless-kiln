package meshpi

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mpgpDefaultPreset  = "tournament"
	mpgpDefaultScale   = 1.0
	mpgpDefaultPaddles = 2
	mpgpDefaultBalls   = 3
	mpgpDefaultSeed    = int64(1)

	mpgpMinPaddles = 0
	mpgpMaxPaddles = 4
	mpgpMinBalls   = 0
	mpgpMaxBalls   = 12
)

var MeshpingpongCommand = &clikit.Command{
	Name:    "meshpingpong",
	Summary: "Generate procedural table-tennis (ping-pong) table, net, paddles, balls, and scoreboard GLBs (tournament, recroom, outdoor, folded, arena, mini)",
	Define:  mpgpDefine,
}

type mpgpOptions struct {
	preset     string
	scale      float64
	paddles    int
	balls      int
	scoreboard bool
	color      string
	seed       int64
}

type mpgpReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Color      string     `json:"color"`
	Scale      float64    `json:"scale"`
	Paddles    int        `json:"paddles"`
	Balls      int        `json:"balls"`
	Scoreboard bool       `json:"scoreboard"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mpgpResult struct {
	clikit.Result
	mpgpReport
}

func mpgpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		paddles    int
		balls      int
		scoreboard bool
		color      string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpgpDefaultPreset, "table `style`: tournament, recroom, outdoor, folded, arena, or mini")
	fs.Float64Var(&scale, "scale", mpgpDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&paddles, "paddles", mpgpDefaultPaddles, "number of paddles placed on the table (0..4)")
	fs.IntVar(&balls, "balls", mpgpDefaultBalls, "number of ping-pong balls placed on the table (0..12)")
	fs.BoolVar(&scoreboard, "scoreboard", false, "include a flip scoreboard prop beside the table")
	fs.StringVar(&color, "color", "", "tabletop surface `color`: blue, green, charcoal, or concrete (empty uses style default)")
	fs.Int64Var(&seed, "seed", mpgpDefaultSeed, "deterministic PRNG `seed` for paddle and ball placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pingpong takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pingpong needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "tournament", "recroom", "outdoor", "folded", "arena", "mini":
		default:
			return clikit.Usagef("-style must be tournament, recroom, outdoor, folded, arena, or mini, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if paddles < mpgpMinPaddles || paddles > mpgpMaxPaddles {
			return clikit.Usagef("-paddles must be in [%d, %d], got %d", mpgpMinPaddles, mpgpMaxPaddles, paddles)
		}
		if balls < mpgpMinBalls || balls > mpgpMaxBalls {
			return clikit.Usagef("-balls must be in [%d, %d], got %d", mpgpMinBalls, mpgpMaxBalls, balls)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "blue", "green", "charcoal", "concrete":
		default:
			return clikit.Usagef("-color must be blue, green, charcoal, or concrete, got %q", color)
		}

		opts := mpgpOptions{
			preset:     preset,
			scale:      scale,
			paddles:    paddles,
			balls:      balls,
			scoreboard: scoreboard,
			color:      color,
			seed:       seed,
		}

		rep, err := mpgpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpgpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpingpong"},
			mpgpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, paddles=%d, balls=%d, scoreboard=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Paddles, rep.Balls, rep.Scoreboard, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mpgpDefaultColorForPreset(preset string) string {
	switch preset {
	case "recroom", "mini":
		return "green"
	case "outdoor":
		return "concrete"
	default:
		return "blue"
	}
}

func mpgpSurfaceMaterial(colorName string) (rgb [3]float64, roughness float32, metallic float32) {
	switch colorName {
	case "green":
		return mpgpSRGBColor(0x1f, 0x5c, 0x3e), 0.56, 0.02
	case "charcoal":
		return mpgpSRGBColor(0x27, 0x2c, 0x33), 0.54, 0.03
	case "concrete":
		return mpgpSRGBColor(0x8e, 0x92, 0x96), 0.86, 0.02
	default: // blue
		return mpgpSRGBColor(0x19, 0x3b, 0x6e), 0.58, 0.02
	}
}

type mpgpVec3 struct {
	x, y, z float64
}

func mpgpAdd(a, b mpgpVec3) mpgpVec3 { return mpgpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mpgpSub(a, b mpgpVec3) mpgpVec3 { return mpgpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mpgpMul(a mpgpVec3, s float64) mpgpVec3 {
	return mpgpVec3{a.x * s, a.y * s, a.z * s}
}
func mpgpCross(a, b mpgpVec3) mpgpVec3 {
	return mpgpVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mpgpNorm(v mpgpVec3) mpgpVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l <= 1e-12 {
		return mpgpVec3{0, 1, 0}
	}
	return mpgpVec3{v.x / l, v.y / l, v.z / l}
}

type mpgpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mpgpSubmesh) addVertex(p, n mpgpVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	nn := mpgpNorm(n)
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mpgpSubmesh) addQuad(p0, p1, p2, p3, n mpgpVec3, uScale, vScale float64) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, uScale, 0)
	i2 := s.addVertex(p2, n, uScale, vScale)
	i3 := s.addVertex(p3, n, 0, vScale)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mpgpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z
	s.addQuad(mpgpVec3{x0, y0, z1}, mpgpVec3{x1, y0, z1}, mpgpVec3{x1, y1, z1}, mpgpVec3{x0, y1, z1}, mpgpVec3{0, 0, 1}, sx, sy)
	// -Z
	s.addQuad(mpgpVec3{x1, y0, z0}, mpgpVec3{x0, y0, z0}, mpgpVec3{x0, y1, z0}, mpgpVec3{x1, y1, z0}, mpgpVec3{0, 0, -1}, sx, sy)
	// +X
	s.addQuad(mpgpVec3{x1, y0, z1}, mpgpVec3{x1, y0, z0}, mpgpVec3{x1, y1, z0}, mpgpVec3{x1, y1, z1}, mpgpVec3{1, 0, 0}, sz, sy)
	// -X
	s.addQuad(mpgpVec3{x0, y0, z0}, mpgpVec3{x0, y0, z1}, mpgpVec3{x0, y1, z1}, mpgpVec3{x0, y1, z0}, mpgpVec3{-1, 0, 0}, sz, sy)
	// +Y
	s.addQuad(mpgpVec3{x0, y1, z1}, mpgpVec3{x1, y1, z1}, mpgpVec3{x1, y1, z0}, mpgpVec3{x0, y1, z0}, mpgpVec3{0, 1, 0}, sx, sz)
	// -Y
	s.addQuad(mpgpVec3{x0, y0, z0}, mpgpVec3{x1, y0, z0}, mpgpVec3{x1, y0, z1}, mpgpVec3{x0, y0, z1}, mpgpVec3{0, -1, 0}, sx, sz)
}

// addBoxRotatedZ adds an axis-aligned box centered at (cx, cy, cz) rotated around pivot by angleZ radians in the XY plane.
func (s *mpgpSubmesh) addBoxRotatedZ(cx, cy, cz, sx, sy, sz float64, pivot mpgpVec3, angleZ float64) {
	ca, sa := math.Cos(angleZ), math.Sin(angleZ)
	rotP := func(p mpgpVec3) mpgpVec3 {
		dx := p.x - pivot.x
		dy := p.y - pivot.y
		return mpgpVec3{
			x: pivot.x + dx*ca - dy*sa,
			y: pivot.y + dx*sa + dy*ca,
			z: p.z,
		}
	}
	rotN := func(n mpgpVec3) mpgpVec3 {
		return mpgpVec3{
			x: n.x*ca - n.y*sa,
			y: n.x*sa + n.y*ca,
			z: n.z,
		}
	}

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	s.addQuad(rotP(mpgpVec3{x0, y0, z1}), rotP(mpgpVec3{x1, y0, z1}), rotP(mpgpVec3{x1, y1, z1}), rotP(mpgpVec3{x0, y1, z1}), rotN(mpgpVec3{0, 0, 1}), sx, sy)
	s.addQuad(rotP(mpgpVec3{x1, y0, z0}), rotP(mpgpVec3{x0, y0, z0}), rotP(mpgpVec3{x0, y1, z0}), rotP(mpgpVec3{x1, y1, z0}), rotN(mpgpVec3{0, 0, -1}), sx, sy)
	s.addQuad(rotP(mpgpVec3{x1, y0, z1}), rotP(mpgpVec3{x1, y0, z0}), rotP(mpgpVec3{x1, y1, z0}), rotP(mpgpVec3{x1, y1, z1}), rotN(mpgpVec3{1, 0, 0}), sz, sy)
	s.addQuad(rotP(mpgpVec3{x0, y0, z0}), rotP(mpgpVec3{x0, y0, z1}), rotP(mpgpVec3{x0, y1, z1}), rotP(mpgpVec3{x0, y1, z0}), rotN(mpgpVec3{-1, 0, 0}), sz, sy)
	s.addQuad(rotP(mpgpVec3{x0, y1, z1}), rotP(mpgpVec3{x1, y1, z1}), rotP(mpgpVec3{x1, y1, z0}), rotP(mpgpVec3{x0, y1, z0}), rotN(mpgpVec3{0, 1, 0}), sx, sz)
	s.addQuad(rotP(mpgpVec3{x0, y0, z0}), rotP(mpgpVec3{x1, y0, z0}), rotP(mpgpVec3{x1, y0, z1}), rotP(mpgpVec3{x0, y0, z1}), rotN(mpgpVec3{0, -1, 0}), sx, sz)
}

// addBoxYaw adds a box centered at (cx, cy, cz) rotated around Y by yaw radians.
func (s *mpgpSubmesh) addBoxYaw(cx, cy, cz, sx, sy, sz, yaw float64) {
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	rotP := func(lx, ly, lz float64) mpgpVec3 {
		return mpgpVec3{
			x: cx + lx*ca + lz*sa,
			y: cy + ly,
			z: cz - lx*sa + lz*ca,
		}
	}
	rotN := func(nx, ny, nz float64) mpgpVec3 {
		return mpgpVec3{
			x: nx*ca + nz*sa,
			y: ny,
			z: -nx*sa + nz*ca,
		}
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	s.addQuad(rotP(-hx, -hy, hz), rotP(hx, -hy, hz), rotP(hx, hy, hz), rotP(-hx, hy, hz), rotN(0, 0, 1), sx, sy)
	s.addQuad(rotP(hx, -hy, -hz), rotP(-hx, -hy, -hz), rotP(-hx, hy, -hz), rotP(hx, hy, -hz), rotN(0, 0, -1), sx, sy)
	s.addQuad(rotP(hx, -hy, hz), rotP(hx, -hy, -hz), rotP(hx, hy, -hz), rotP(hx, hy, hz), rotN(1, 0, 0), sz, sy)
	s.addQuad(rotP(-hx, -hy, -hz), rotP(-hx, -hy, hz), rotP(-hx, hy, hz), rotP(-hx, hy, -hz), rotN(-1, 0, 0), sz, sy)
	s.addQuad(rotP(-hx, hy, hz), rotP(hx, hy, hz), rotP(hx, hy, -hz), rotP(-hx, hy, -hz), rotN(0, 1, 0), sx, sz)
	s.addQuad(rotP(-hx, -hy, -hz), rotP(hx, -hy, -hz), rotP(hx, -hy, hz), rotP(-hx, -hy, hz), rotN(0, -1, 0), sx, sz)
}

func (s *mpgpSubmesh) addCylinder(p0, p1 mpgpVec3, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	axis := mpgpSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length <= 1e-8 {
		return
	}
	d := mpgpMul(axis, 1.0/length)
	ref := mpgpVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mpgpVec3{1, 0, 0}
	}
	u := mpgpNorm(mpgpCross(ref, d))
	v := mpgpCross(d, u)

	slope := (r0 - r1) / length
	ringBot := make([]mpgpVec3, segs+1)
	ringTop := make([]mpgpVec3, segs+1)
	ringN := make([]mpgpVec3, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mpgpAdd(mpgpMul(u, ca), mpgpMul(v, sa))
		ringBot[i] = mpgpAdd(p0, mpgpMul(radial, r0))
		ringTop[i] = mpgpAdd(p1, mpgpMul(radial, r1))
		ringN[i] = mpgpNorm(mpgpAdd(radial, mpgpMul(d, slope)))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		b0 := s.addVertex(ringBot[i], ringN[i], u0, 0)
		b1 := s.addVertex(ringBot[i+1], ringN[i+1], u1, 0)
		t1 := s.addVertex(ringTop[i+1], ringN[i+1], u1, length)
		t0 := s.addVertex(ringTop[i], ringN[i], u0, length)
		s.indices = append(s.indices, b0, b1, t1, b0, t1, t0)
	}

	if capTop && r1 > 1e-7 {
		cIdx := s.addVertex(p1, d, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = s.addVertex(ringTop[i], d, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i], capRing[i+1])
		}
	}
	if capBot && r0 > 1e-7 {
		negD := mpgpMul(d, -1)
		cIdx := s.addVertex(p0, negD, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = s.addVertex(ringBot[i], negD, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i+1], capRing[i])
		}
	}
}

func (s *mpgpSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 8 {
		segs = 8
	}
	if rings < 6 {
		rings = 6
	}
	base := uint32(len(s.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px, py, pz := cx+rx*nx, cy+ry*ny, cz+rz*nz
			// Account for ellipsoid normal scaling.
			nn := mpgpNorm(mpgpVec3{nx / rx, ny / ry, nz / rz})
			s.addVertex(mpgpVec3{px, py, pz}, nn, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(r)*stride + uint32(i)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			if r > 0 {
				s.indices = append(s.indices, a, b, c)
			}
			if r < rings-1 {
				s.indices = append(s.indices, a, c, d)
			}
		}
	}
}

type mpgpMaterials struct {
	surface     *mpgpSubmesh
	lines       *mpgpSubmesh
	frame       *mpgpSubmesh
	netHardware *mpgpSubmesh
	netMesh     *mpgpSubmesh
	wood        *mpgpSubmesh
	rubberRed   *mpgpSubmesh
	rubberBlack *mpgpSubmesh
	ball        *mpgpSubmesh
}

func mpgpNewMaterials() *mpgpMaterials {
	return &mpgpMaterials{
		surface:     &mpgpSubmesh{},
		lines:       &mpgpSubmesh{},
		frame:       &mpgpSubmesh{},
		netHardware: &mpgpSubmesh{},
		netMesh:     &mpgpSubmesh{},
		wood:        &mpgpSubmesh{},
		rubberRed:   &mpgpSubmesh{},
		rubberBlack: &mpgpSubmesh{},
		ball:        &mpgpSubmesh{},
	}
}

func (m *mpgpMaterials) all() []*mpgpSubmesh {
	return []*mpgpSubmesh{
		m.surface, m.lines, m.frame, m.netHardware, m.netMesh,
		m.wood, m.rubberRed, m.rubberBlack, m.ball,
	}
}

// mpgpBuild constructs the procedural table-tennis scene model and summary report.
func mpgpBuild(opts mpgpOptions) (*scenemodel.Built, mpgpReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.preset))
	if preset == "" {
		preset = mpgpDefaultPreset
	}
	switch preset {
	case "tournament", "recroom", "outdoor", "folded", "arena", "mini":
	default:
		return nil, mpgpReport{}, fmt.Errorf("gen mesh pingpong: unsupported style %q", opts.preset)
	}
	if math.IsNaN(opts.scale) || math.IsInf(opts.scale, 0) || opts.scale <= 0 {
		return nil, mpgpReport{}, fmt.Errorf("gen mesh pingpong: scale must be finite and > 0, got %v", opts.scale)
	}
	if opts.paddles < mpgpMinPaddles || opts.paddles > mpgpMaxPaddles {
		return nil, mpgpReport{}, fmt.Errorf("gen mesh pingpong: paddles must be in [%d, %d], got %d", mpgpMinPaddles, mpgpMaxPaddles, opts.paddles)
	}
	if opts.balls < mpgpMinBalls || opts.balls > mpgpMaxBalls {
		return nil, mpgpReport{}, fmt.Errorf("gen mesh pingpong: balls must be in [%d, %d], got %d", mpgpMinBalls, mpgpMaxBalls, opts.balls)
	}

	colorName := strings.ToLower(strings.TrimSpace(opts.color))
	if colorName == "" {
		colorName = mpgpDefaultColorForPreset(preset)
	}
	switch colorName {
	case "blue", "green", "charcoal", "concrete":
	default:
		return nil, mpgpReport{}, fmt.Errorf("gen mesh pingpong: unsupported color %q", opts.color)
	}

	mats := mpgpNewMaterials()
	rng := mpgpNewRNG(opts.seed)

	// Regulation ITTF dimensions (meters).
	L := 2.74
	W := 1.525
	H := 0.76
	topT := 0.025
	netH := 0.1525
	netOver := 0.1525
	includeScoreboard := opts.scoreboard || preset == "arena"

	switch preset {
	case "tournament":
		mpgpBuildTournamentTable(mats, L, W, H, topT, netH, netOver)
	case "recroom":
		topT = 0.018
		mpgpBuildRecroomTable(mats, L, W, H, topT, netH, netOver)
	case "outdoor":
		topT = 0.065
		mpgpBuildOutdoorTable(mats, L, W, H, topT, netH)
	case "folded":
		mpgpBuildFoldedTable(mats, L, W, H, topT, netH, netOver)
	case "arena":
		mpgpBuildTournamentTable(mats, L, W, H, topT, netH, netOver)
		mpgpBuildArenaBarriers(mats, L, W)
		mpgpBuildUmpireScoreboardTable(mats, 0, -(W*0.5 + 0.72), 0.72, 0.0)
	case "mini":
		L = 1.37
		W = 0.76
		H = 0.68
		topT = 0.015
		netH = 0.10
		netOver = 0.06
		mpgpBuildMiniTable(mats, L, W, H, topT, netH, netOver)
	}

	// Standalone flip scoreboard on a compact pedestal stand for non-arena presets when -scoreboard is set.
	if includeScoreboard && preset != "arena" {
		standZ := -(W*0.5 + 0.44)
		standH := math.Min(H-0.02, 0.72)
		mpgpBuildScoreboardStand(mats, 0, standZ, standH)
	}

	// Place paddles and balls cleanly on the horizontal playing surface.
	halfOnly := preset == "folded"
	paddleScale := 1.0
	if preset == "mini" {
		paddleScale = 0.82
	}
	mpgpPlacePaddles(mats, rng, opts.paddles, L, W, H, halfOnly, paddleScale)
	mpgpPlaceBalls(mats, rng, opts.balls, L, W, H, halfOnly)

	// Apply uniform scale and snap minimum Y cleanly to 0.0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for i := range sub.positions {
			sub.positions[i].X *= float32(opts.scale)
			sub.positions[i].Y *= float32(opts.scale)
			sub.positions[i].Z *= float32(opts.scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	surfRGB, surfRough, surfMetal := mpgpSurfaceMaterial(colorName)
	netRGB := mpgpSRGBColor(0x16, 0x1a, 0x20)
	netRough, netMetal := float32(0.88), float32(0.02)
	if preset == "outdoor" {
		netRGB = mpgpSRGBColor(0x5c, 0x62, 0x6a)
		netRough, netMetal = 0.42, 0.78
	}
	ballRGB := mpgpSRGBColor(0xf5, 0xf4, 0xee)
	if preset == "outdoor" {
		ballRGB = mpgpSRGBColor(0xf2, 0x8c, 0x24)
	}

	matDefs := []struct {
		sub *mpgpSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.surface,
			mat: scenemodel.Material{
				Name:      "table_surface",
				BaseColor: mpgpColorVec4(surfRGB),
				Roughness: surfRough,
				Metallic:  surfMetal,
			},
		},
		{
			sub: mats.lines,
			mat: scenemodel.Material{
				Name:      "court_lines",
				BaseColor: mpgpColorVec4(mpgpSRGBColor(0xf2, 0xf3, 0xf5)),
				Roughness: 0.48,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "steel_frame",
				BaseColor: mpgpColorVec4(mpgpSRGBColor(0x1d, 0x20, 0x25)),
				Roughness: 0.38,
				Metallic:  0.78,
			},
		},
		{
			sub: mats.netHardware,
			mat: scenemodel.Material{
				Name:      "net_hardware",
				BaseColor: mpgpColorVec4(mpgpSRGBColor(0x4c, 0x52, 0x5b)),
				Roughness: 0.32,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.netMesh,
			mat: scenemodel.Material{
				Name:      "net_mesh",
				BaseColor: mpgpColorVec4(netRGB),
				Roughness: netRough,
				Metallic:  netMetal,
			},
		},
		{
			sub: mats.wood,
			mat: scenemodel.Material{
				Name:      "paddle_wood",
				BaseColor: mpgpColorVec4(mpgpSRGBColor(0xc4, 0x9a, 0x6c)),
				Roughness: 0.65,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.rubberRed,
			mat: scenemodel.Material{
				Name:      "paddle_red",
				BaseColor: mpgpColorVec4(mpgpSRGBColor(0xc4, 0x28, 0x28)),
				Roughness: 0.40,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.rubberBlack,
			mat: scenemodel.Material{
				Name:      "paddle_black",
				BaseColor: mpgpColorVec4(mpgpSRGBColor(0x17, 0x18, 0x1b)),
				Roughness: 0.60,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.ball,
			mat: scenemodel.Material{
				Name:      "ball_celluloid",
				BaseColor: mpgpColorVec4(ballRGB),
				Roughness: 0.34,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pingpong_table")
	if err := root.AddChild(node); err != nil {
		return nil, mpgpReport{}, fmt.Errorf("gen mesh pingpong: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pingpong_table": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pingpong_table",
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

	rep := mpgpReport{
		Preset:     preset,
		Color:      colorName,
		Scale:      opts.scale,
		Paddles:    opts.paddles,
		Balls:      opts.balls,
		Scoreboard: includeScoreboard,
		Seed:       opts.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mpgpCleanVec3(bMin),
		BoundsMax:  mpgpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpgpWriteGLB(outPath string, opts mpgpOptions) (mpgpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpgpReport{}, errors.New("gen mesh pingpong: output path is required")
	}
	built, rep, err := mpgpBuild(opts)
	if err != nil {
		return mpgpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpgpReport{}, fmt.Errorf("gen mesh pingpong: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpgpReport{}, fmt.Errorf("gen mesh pingpong: mkdir: %w", err)
	}
	if err := mpgpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpgpReport{}, fmt.Errorf("gen mesh pingpong: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// mpgpAddTabletopHalf builds one horizontal half of a split ping-pong tabletop with painted white court lines and perimeter apron.
func mpgpAddTabletopHalf(mats *mpgpMaterials, sideSign float64, L, W, H, topT, apronH float64, addApron bool) {
	halfL := L*0.5 - 0.002
	cx := sideSign * (L*0.25 + 0.001)
	cy := H - topT*0.5

	// Playing surface slab.
	mats.surface.addBox(cx, cy, 0, halfL, topT, W)

	// Painted white court lines (raised 1.2mm to prevent z-fighting).
	lineH := 0.0014
	lineY := H + lineH*0.5
	lineW := 0.020
	if L < 1.8 {
		lineW = 0.014
	}
	// Outer endline.
	endX := sideSign * (L*0.5 - lineW*0.5)
	mats.lines.addBox(endX, lineY, 0, lineW, lineH, W)
	// Two sidelines.
	for _, zs := range []float64{-1, 1} {
		mats.lines.addBox(cx, lineY, zs*(W*0.5-lineW*0.5), halfL, lineH, lineW)
	}
	// Center doubles line.
	mats.lines.addBox(cx, lineY, 0, halfL, lineH, 0.006)

	if !addApron {
		return
	}
	apronY := H - topT - apronH*0.5
	railT := 0.026
	// Side aprons.
	for _, zs := range []float64{-1, 1} {
		mats.frame.addBox(cx, apronY, zs*(W*0.5-railT*0.5-0.015), halfL-0.02, apronH, railT)
	}
	// End apron.
	mats.frame.addBox(sideSign*(L*0.5-railT*0.5-0.015), apronY, 0, railT, apronH, W-0.03)
	// Inner transverse brace near hinge.
	mats.frame.addBox(sideSign*0.035, apronY, 0, railT, apronH, W-0.06)
}

// mpgpAddNetAssembly builds clamp-on net posts, tension screws, braided net mesh, and white top tape.
func mpgpAddNetAssembly(mats *mpgpMaterials, W, H, topT, netH, netOver float64) {
	halfSpan := W*0.5 + netOver
	postZ := halfSpan - 0.012
	clampZ := W * 0.5

	for _, zs := range []float64{-1, 1} {
		// C-clamp gripping tabletop edge.
		mats.netHardware.addBox(0, H+0.006, zs*(clampZ-0.022), 0.032, 0.010, 0.055)
		mats.netHardware.addBox(0, H-topT-0.010, zs*(clampZ-0.022), 0.032, 0.012, 0.055)
		mats.netHardware.addBox(0, H-topT*0.5-0.002, zs*(clampZ+0.012), 0.032, topT+0.028, 0.016)
		// Clamp thumbscrew under the table.
		mats.netHardware.addCylinder(
			mpgpVec3{0, H - topT - 0.055, zs * (clampZ - 0.028)},
			mpgpVec3{0, H - topT - 0.010, zs * (clampZ - 0.028)},
			0.005, 0.005, 8, true, true,
		)
		mats.rubberBlack.addCylinder(
			mpgpVec3{0, H - topT - 0.066, zs * (clampZ - 0.028)},
			mpgpVec3{0, H - topT - 0.052, zs * (clampZ - 0.028)},
			0.014, 0.014, 10, true, true,
		)
		// Outrigger arm extending to overhang post.
		armMidZ := zs * (clampZ + netOver*0.5)
		mats.netHardware.addBox(0, H+0.008, armMidZ, 0.018, 0.014, netOver+0.015)
		// Vertical net post.
		mats.netHardware.addCylinder(
			mpgpVec3{0, H + 0.004, zs * postZ},
			mpgpVec3{0, H + netH + 0.006, zs * postZ},
			0.009, 0.008, 10, true, true,
		)
		// Top tension cap.
		mats.rubberBlack.addCylinder(
			mpgpVec3{0, H + netH + 0.004, zs * postZ},
			mpgpVec3{0, H + netH + 0.014, zs * postZ},
			0.011, 0.010, 10, true, true,
		)
	}

	// Net core web panel.
	tapeH := 0.015
	meshH := netH - tapeH
	meshSpan := postZ * 2.0
	mats.netMesh.addBox(0, H+meshH*0.5+0.002, 0, 0.003, meshH, meshSpan)

	// Horizontal braided cord ribs for visual texture.
	rows := 4
	for r := 1; r <= rows; r++ {
		ry := H + 0.002 + meshH*float64(r)/float64(rows+1)
		mats.netMesh.addBox(0, ry, 0, 0.005, 0.003, meshSpan)
	}
	// Vertical braided ribs.
	cols := 22
	if W < 1.0 {
		cols = 12
	}
	for c := 1; c < cols; c++ {
		rz := -postZ + meshSpan*float64(c)/float64(cols)
		mats.netMesh.addBox(0, H+meshH*0.5+0.002, rz, 0.005, meshH, 0.003)
	}

	// White canvas top tape strip.
	mats.lines.addBox(0, H+netH-tapeH*0.5+0.002, 0, 0.0065, tapeH, meshSpan+0.004)
}

// mpgpAddCaster adds a locking swivel caster wheel grounded cleanly on y=0.
func mpgpAddCaster(mats *mpgpMaterials, x, z, wheelR float64, withBrake bool) {
	wheelW := wheelR * 0.55
	axleY := wheelR
	// Rubber tire.
	mats.rubberBlack.addCylinder(
		mpgpVec3{x, axleY, z - wheelW*0.5},
		mpgpVec3{x, axleY, z + wheelW*0.5},
		wheelR, wheelR, 14, true, true,
	)
	// Steel wheel hub.
	mats.netHardware.addCylinder(
		mpgpVec3{x, axleY, z - wheelW*0.55},
		mpgpVec3{x, axleY, z + wheelW*0.55},
		wheelR*0.45, wheelR*0.45, 10, true, true,
	)
	// Steel fork arms & mounting plate.
	forkTopY := wheelR*2.0 + 0.025
	for _, zs := range []float64{-1, 1} {
		mats.netHardware.addBox(x, (axleY+forkTopY)*0.5, z+zs*(wheelW*0.5+0.005), 0.022, forkTopY-axleY, 0.006)
	}
	mats.netHardware.addBox(x, forkTopY+0.005, z, 0.055, 0.010, 0.055)
	if withBrake {
		mats.rubberRed.addBox(x+wheelR*0.75, axleY+wheelR*0.55, z, 0.024, 0.009, wheelW*0.9)
	}
}

func mpgpBuildTournamentTable(mats *mpgpMaterials, L, W, H, topT, netH, netOver float64) {
	apronH := 0.052
	mpgpAddTabletopHalf(mats, -1, L, W, H, topT, apronH, true)
	mpgpAddTabletopHalf(mats, 1, L, W, H, topT, apronH, true)
	mpgpAddNetAssembly(mats, W, H, topT, netH, netOver)

	underY := H - topT - apronH
	wheelR := 0.050
	carriageY := wheelR*2.0 + 0.040

	// Central folding trolley carriage with 4 locking casters.
	for _, xs := range []float64{-1, 1} {
		cx := xs * 0.22
		for _, zs := range []float64{-1, 1} {
			cz := zs * (W*0.5 - 0.16)
			mpgpAddCaster(mats, cx, cz, wheelR, true)
		}
		// Lower transverse carriage beam connecting caster pairs.
		mats.frame.addBox(cx, carriageY, 0, 0.045, 0.045, W-0.24)
		// Vertical trolley posts rising to hinge pivot.
		for _, zs := range []float64{-1, 1} {
			cz := zs * (W*0.5 - 0.20)
			mats.frame.addBox(cx, (carriageY+underY)*0.5, cz, 0.042, underY-carriageY, 0.042)
		}
		// Upper carriage crossbar.
		mats.frame.addBox(cx, underY-0.02, 0, 0.036, 0.036, W-0.36)
	}
	// Longitudinal tie beams linking the two trolley sides.
	for _, zs := range []float64{-1, 1} {
		cz := zs * (W*0.5 - 0.20)
		mats.frame.addBox(0, carriageY, cz, 0.44, 0.040, 0.040)
		mats.frame.addBox(0, carriageY+0.26, cz, 0.44, 0.030, 0.030)
	}

	// 4 outer heavy square-tube folding legs with rubber leveling feet and diagonal struts.
	legX := L*0.5 - 0.34
	legZ := W*0.5 - 0.15
	footH := 0.022
	for _, xs := range []float64{-1, 1} {
		lx := xs * legX
		for _, zs := range []float64{-1, 1} {
			lz := zs * legZ
			// Rubber leveling foot pad grounded on y=0.
			mats.rubberBlack.addCylinder(
				mpgpVec3{lx, 0, lz},
				mpgpVec3{lx, footH, lz},
				0.032, 0.028, 12, true, true,
			)
			// Main square-tube vertical leg.
			mats.frame.addBox(lx, (footH+underY)*0.5, lz, 0.046, underY-footH, 0.046)
			// Diagonal folding linkage strut from lower trolley to upper outer leg.
			mats.netHardware.addCylinder(
				mpgpVec3{xs * 0.22, carriageY + 0.14, zs * (W*0.5 - 0.20)},
				mpgpVec3{lx, underY - 0.06, lz},
				0.011, 0.011, 8, true, true,
			)
		}
		// Horizontal leg cross-brace.
		mats.frame.addBox(lx, 0.22, 0, 0.036, 0.036, legZ*2.0-0.04)
	}
}

func mpgpBuildRecroomTable(mats *mpgpMaterials, L, W, H, topT, netH, netOver float64) {
	apronH := 0.036
	mpgpAddTabletopHalf(mats, -1, L, W, H, topT, apronH, true)
	mpgpAddTabletopHalf(mats, 1, L, W, H, topT, apronH, true)
	mpgpAddNetAssembly(mats, W, H, topT, netH, netOver)

	underY := H - topT - apronH
	wheelR := 0.038
	carriageY := wheelR*2.0 + 0.032

	// Central folding hinge undercarriage with 4 medium casters.
	for _, xs := range []float64{-1, 1} {
		cx := xs * 0.14
		for _, zs := range []float64{-1, 1} {
			cz := zs * (W*0.5 - 0.18)
			mpgpAddCaster(mats, cx, cz, wheelR, false)
			mats.frame.addCylinder(
				mpgpVec3{cx, carriageY, cz},
				mpgpVec3{cx, underY, cz},
				0.016, 0.016, 10, true, true,
			)
		}
		mats.frame.addCylinder(
			mpgpVec3{cx, carriageY, -(W*0.5 - 0.18)},
			mpgpVec3{cx, carriageY, W*0.5 - 0.18},
			0.016, 0.016, 10, true, true,
		)
	}

	// Classic tubular steel U-frame folding legs on both ends.
	legX := L*0.5 - 0.30
	legZ := W*0.5 - 0.16
	footH := 0.018
	for _, xs := range []float64{-1, 1} {
		lx := xs * legX
		for _, zs := range []float64{-1, 1} {
			lz := zs * legZ
			// Rubber foot cap on y=0.
			mats.rubberBlack.addCylinder(
				mpgpVec3{lx, 0, lz},
				mpgpVec3{lx, footH, lz},
				0.022, 0.020, 10, true, true,
			)
			// Tubular steel leg.
			mats.frame.addCylinder(
				mpgpVec3{lx, footH, lz},
				mpgpVec3{lx, underY + 0.01, lz},
				0.017, 0.017, 10, true, true,
			)
			// Folding stay rod.
			mats.netHardware.addCylinder(
				mpgpVec3{xs * 0.14, carriageY + 0.18, zs * (W*0.5 - 0.18)},
				mpgpVec3{lx, underY - 0.18, lz},
				0.008, 0.008, 8, true, true,
			)
		}
		// Horizontal tubular crossbar.
		mats.frame.addCylinder(
			mpgpVec3{lx, 0.24, -legZ},
			mpgpVec3{lx, 0.24, legZ},
			0.014, 0.014, 10, true, true,
		)
	}

	// Side-mounted paddle & ball storage tray beneath the +Z apron.
	trayZ := W*0.5 - 0.04
	trayY := underY - 0.032
	mats.frame.addBox(-0.55, trayY, trayZ, 0.36, 0.010, 0.075)
	mats.frame.addBox(-0.55, trayY+0.016, trayZ+0.034, 0.36, 0.032, 0.008)
	mats.frame.addBox(-0.73, trayY+0.016, trayZ, 0.008, 0.032, 0.075)
	mats.frame.addBox(-0.37, trayY+0.016, trayZ, 0.008, 0.032, 0.075)
}

func mpgpBuildOutdoorTable(mats *mpgpMaterials, L, W, H, topT, netH float64) {
	// Monolithic weatherproof poured concrete slab.
	mats.surface.addBox(0, H-topT*0.5, 0, L, topT, W)
	// Beveled underside concrete sub-plinth for structural depth.
	mats.surface.addBox(0, H-topT-0.025, 0, L-0.14, 0.050, W-0.14)

	// Painted white court lines flush on top.
	lineH := 0.0014
	lineY := H + lineH*0.5
	lineW := 0.022
	for _, xs := range []float64{-1, 1} {
		mats.lines.addBox(xs*(L*0.5-lineW*0.5), lineY, 0, lineW, lineH, W)
	}
	for _, zs := range []float64{-1, 1} {
		mats.lines.addBox(0, lineY, zs*(W*0.5-lineW*0.5), L, lineH, lineW)
	}
	mats.lines.addBox(0, lineY, 0, L, lineH, 0.006)

	// Two heavy poured-concrete park pedestal legs with central cutout and ground plinth footings.
	underY := H - topT - 0.050
	pedX := L*0.5 - 0.52
	pedT := 0.14
	pedW := W - 0.32
	footH := 0.07
	for _, xs := range []float64{-1, 1} {
		px := xs * pedX
		// Ground concrete footing pad at y=0.
		mats.surface.addBox(px, footH*0.5, 0, pedT+0.12, footH, pedW+0.10)
		// Twin vertical concrete piers forming a portal frame.
		pierW := 0.24
		for _, zs := range []float64{-1, 1} {
			mats.surface.addBox(px, (footH+underY)*0.5, zs*(pedW*0.5-pierW*0.5), pedT, underY-footH, pierW)
		}
		// Upper concrete lintel beam.
		mats.surface.addBox(px, underY-0.06, 0, pedT, 0.12, pedW)
	}
	// Longitudinal concrete tie beam connecting the two pedestals.
	mats.surface.addBox(0, 0.22, 0, pedX*2.0-pedT, 0.12, 0.16)

	// Permanent vandal-resistant perforated galvanized steel net plate bolted to concrete slab.
	plateW := W + 0.02
	// Side steel mounting flanges.
	for _, zs := range []float64{-1, 1} {
		mats.netHardware.addBox(0, H-topT*0.35, zs*(W*0.5+0.012), 0.06, topT*0.7+0.03, 0.024)
		mats.netHardware.addBox(0, H+netH*0.5, zs*(W*0.5+0.006), 0.026, netH, 0.018)
	}
	// Perforated steel net plate represented with recessed core + raised louver ribs.
	mats.netMesh.addBox(0, H+netH*0.5, 0, 0.008, netH-0.014, plateW)
	for c := -8; c <= 8; c++ {
		rz := float64(c) * (W * 0.5 / 9.0)
		mats.netMesh.addBox(0, H+netH*0.5, rz, 0.013, netH-0.016, 0.014)
	}
	// Heavy top steel rail bar.
	mats.netHardware.addBox(0, H+netH-0.008, 0, 0.018, 0.018, plateW+0.012)
}

func mpgpBuildFoldedTable(mats *mpgpMaterials, L, W, H, topT, netH, netOver float64) {
	apronH := 0.050
	// Left half (-X) stays horizontal in single-player playback mode.
	mpgpAddTabletopHalf(mats, -1, L, W, H, topT, apronH, true)

	underY := H - topT - apronH
	wheelR := 0.050
	carriageY := wheelR*2.0 + 0.040

	// Central folding trolley carriage with 4 locking casters on y=0.
	for _, xs := range []float64{-1, 1} {
		cx := xs * 0.20
		for _, zs := range []float64{-1, 1} {
			cz := zs * (W*0.5 - 0.16)
			mpgpAddCaster(mats, cx, cz, wheelR, true)
			mats.frame.addBox(cx, (carriageY+underY)*0.5, cz, 0.040, underY-carriageY, 0.040)
		}
		mats.frame.addBox(cx, carriageY, 0, 0.042, 0.042, W-0.24)
		mats.frame.addBox(cx, underY-0.02, 0, 0.036, 0.036, W-0.36)
	}
	for _, zs := range []float64{-1, 1} {
		cz := zs * (W*0.5 - 0.18)
		mats.frame.addBox(0, carriageY, cz, 0.40, 0.038, 0.038)
	}

	// Outer legs on the horizontal (-X) half grounded on y=0.
	legX := -(L*0.5 - 0.34)
	legZ := W*0.5 - 0.15
	footH := 0.022
	for _, zs := range []float64{-1, 1} {
		lz := zs * legZ
		mats.rubberBlack.addCylinder(mpgpVec3{legX, 0, lz}, mpgpVec3{legX, footH, lz}, 0.030, 0.026, 12, true, true)
		mats.frame.addBox(legX, (footH+underY)*0.5, lz, 0.044, underY-footH, 0.044)
		mats.netHardware.addCylinder(
			mpgpVec3{-0.20, carriageY + 0.14, zs * (W*0.5 - 0.18)},
			mpgpVec3{legX, underY - 0.06, lz},
			0.011, 0.011, 8, true, true,
		)
	}
	mats.frame.addBox(legX, 0.22, 0, 0.034, 0.034, legZ*2.0-0.04)

	// Right half (+X) folded upright (~87 degrees) as playback backboard facing -X.
	halfL := L*0.5 - 0.002
	pivot := mpgpVec3{0.055, H - topT*0.5, 0}
	// Angle +87 deg in XY plane tilts the +X half upward with its +Y top face turning toward -X.
	foldAngle := 87.0 * math.Pi / 180.0
	// Shift slab slightly downward along its length so the folded bottom sits cleanly above the trolley.
	slabCx := pivot.x + halfL*0.5 - 0.42
	slabCy := pivot.y
	mats.surface.addBoxRotatedZ(slabCx, slabCy, 0, halfL, topT, W, pivot, foldAngle)

	// Painted white court lines on the folded half's playing face.
	lineH := 0.0014
	lineY := slabCy + topT*0.5 + lineH*0.5
	lineW := 0.020
	mats.lines.addBoxRotatedZ(slabCx+halfL*0.5-lineW*0.5, lineY, 0, lineW, lineH, W, pivot, foldAngle)
	for _, zs := range []float64{-1, 1} {
		mats.lines.addBoxRotatedZ(slabCx, lineY, zs*(W*0.5-lineW*0.5), halfL, lineH, lineW, pivot, foldAngle)
	}
	mats.lines.addBoxRotatedZ(slabCx, lineY, 0, halfL, lineH, 0.006, pivot, foldAngle)

	// Steel apron & tucked folded leg on the back (+X side) of the upright half.
	apronCy := slabCy - topT*0.5 - apronH*0.5
	for _, zs := range []float64{-1, 1} {
		mats.frame.addBoxRotatedZ(slabCx, apronCy, zs*(W*0.5-0.028), halfL-0.02, apronH, 0.026, pivot, foldAngle)
		// Tucked leg strut folded flat against the underside.
		mats.frame.addBoxRotatedZ(slabCx+0.12, apronCy-0.042, zs*legZ, 0.62, 0.040, 0.040, pivot, foldAngle)
	}
	mats.frame.addBoxRotatedZ(slabCx+halfL*0.5-0.028, apronCy, 0, 0.026, apronH, W-0.03, pivot, foldAngle)

	// Net assembly mounted at the center line.
	mpgpAddNetAssembly(mats, W, H, topT, netH, netOver)
}

func mpgpBuildMiniTable(mats *mpgpMaterials, L, W, H, topT, netH, netOver float64) {
	apronH := 0.024
	mpgpAddTabletopHalf(mats, -1, L, W, H, topT, apronH, true)
	mpgpAddTabletopHalf(mats, 1, L, W, H, topT, apronH, true)
	mpgpAddNetAssembly(mats, W, H, topT, netH, netOver)

	underY := H - topT - apronH
	legX := L*0.5 - 0.14
	legZ := W*0.5 - 0.10
	footH := 0.014
	for _, xs := range []float64{-1, 1} {
		lx := xs * legX
		for _, zs := range []float64{-1, 1} {
			lz := zs * legZ
			mats.rubberBlack.addCylinder(mpgpVec3{lx, 0, lz}, mpgpVec3{lx, footH, lz}, 0.015, 0.013, 10, true, true)
			mats.frame.addCylinder(mpgpVec3{lx, footH, lz}, mpgpVec3{lx, underY + 0.008, lz}, 0.012, 0.012, 10, true, true)
			// Lightweight folding stay brace.
			mats.netHardware.addCylinder(
				mpgpVec3{xs * (legX - 0.18), underY, lz},
				mpgpVec3{lx, underY - 0.18, lz},
				0.006, 0.006, 8, true, true,
			)
		}
		mats.frame.addCylinder(mpgpVec3{lx, 0.22, -legZ}, mpgpVec3{lx, 0.22, legZ}, 0.010, 0.010, 10, true, true)
	}
}

// mpgpBuildArenaBarriers adds low tournament court surround barrier panels around the table.
func mpgpBuildArenaBarriers(mats *mpgpMaterials, L, W float64) {
	panelH := 0.72
	panelT := 0.036
	footY := 0.016
	addPanel := func(cx, cz, length, yaw float64) {
		// Padded blue/surface fabric barrier panel.
		mats.surface.addBoxYaw(cx, footY+panelH*0.5, cz, length-0.04, panelH-0.04, panelT, yaw)
		// White horizontal trim stripe across upper panel.
		mats.lines.addBoxYaw(cx, footY+panelH*0.76, cz, length-0.08, 0.045, panelT+0.006, yaw)
		// Black steel top & bottom frame bars.
		mats.frame.addBoxYaw(cx, footY+panelH-0.014, cz, length, 0.028, panelT+0.012, yaw)
		mats.frame.addBoxYaw(cx, footY+0.014, cz, length, 0.028, panelT+0.012, yaw)
		// Side posts & A-frame stabilizing feet grounded on y=0.
		ca, sa := math.Cos(yaw), math.Sin(yaw)
		for _, ls := range []float64{-1, 1} {
			ox := ls * (length*0.5 - 0.06)
			px := cx + ox*ca
			pz := cz - ox*sa
			mats.frame.addBoxYaw(px, footY+panelH*0.5, pz, 0.026, panelH, 0.026, yaw)
			// Stabilizer base foot resting on y=0.
			mats.frame.addBoxYaw(px, footY*0.5, pz, 0.032, footY, 0.28, yaw)
		}
	}

	endX := L*0.5 + 1.35
	sideZ := W*0.5 + 1.15
	// End court barriers (two panels per end).
	for _, xs := range []float64{-1, 1} {
		addPanel(xs*endX, -0.78, 1.45, math.Pi*0.5)
		addPanel(xs*endX, 0.78, 1.45, math.Pi*0.5)
	}
	// Side court barriers (two panels on +Z side, two flanking panels on -Z side leaving room for umpire table).
	addPanel(-0.82, sideZ, 1.50, 0)
	addPanel(0.82, sideZ, 1.50, 0)
	addPanel(-1.12, -sideZ, 1.15, 0)
	addPanel(1.12, -sideZ, 1.15, 0)
}

// mpgpBuildUmpireScoreboardTable adds a compact umpire table with a flip scoreboard on top, grounded on y=0.
func mpgpBuildUmpireScoreboardTable(mats *mpgpMaterials, cx, cz, tableH, yaw float64) {
	tw, td, topT := 0.66, 0.40, 0.022
	mats.frame.addBoxYaw(cx, tableH-topT*0.5, cz, tw, topT, td, yaw)
	// Four steel legs grounded on y=0.
	for _, xs := range []float64{-1, 1} {
		for _, zs := range []float64{-1, 1} {
			lx := cx + xs*(tw*0.5-0.04)
			lz := cz + zs*(td*0.5-0.04)
			mats.rubberBlack.addCylinder(mpgpVec3{lx, 0, lz}, mpgpVec3{lx, 0.015, lz}, 0.016, 0.015, 8, true, true)
			mats.frame.addBox(lx, (0.015+tableH-topT)*0.5, lz, 0.026, tableH-topT-0.015, 0.026)
		}
	}
	// Modesty panel on front of umpire table.
	mats.surface.addBoxYaw(cx, tableH*0.56, cz+td*0.5-0.025, tw-0.08, tableH*0.52, 0.016, yaw)
	mpgpAddFlipScoreboard(mats, cx, tableH, cz)
}

// mpgpBuildScoreboardStand adds a slim pedestal stand with a flip scoreboard on top, grounded on y=0.
func mpgpBuildScoreboardStand(mats *mpgpMaterials, cx, cz, standH float64) {
	// Weighted floor base plate on y=0.
	mats.frame.addBox(cx, 0.012, cz, 0.34, 0.024, 0.26)
	// Vertical steel pedestal column.
	mats.frame.addCylinder(mpgpVec3{cx, 0.024, cz}, mpgpVec3{cx, standH - 0.018, cz}, 0.020, 0.018, 10, true, true)
	// Top tray platform.
	mats.frame.addBox(cx, standH-0.009, cz, 0.44, 0.018, 0.22)
	mpgpAddFlipScoreboard(mats, cx, standH, cz)
}

// mpgpAddFlipScoreboard places an A-frame table-tennis flip scoreboard resting on baseY.
func mpgpAddFlipScoreboard(mats *mpgpMaterials, cx, baseY, cz float64) {
	sbW := 0.38
	sbH := 0.19
	sbD := 0.14
	// A-frame base plinth.
	mats.frame.addBox(cx, baseY+0.007, cz, sbW, 0.014, sbD)
	// Slanted front & back backing boards forming an A-frame tent.
	mats.frame.addBox(cx, baseY+sbH*0.5+0.010, cz, sbW-0.01, sbH, 0.024)
	// Top spine bar + twin metal binder rings.
	spineY := baseY + sbH + 0.014
	mats.netHardware.addCylinder(
		mpgpVec3{cx - sbW*0.46, spineY, cz},
		mpgpVec3{cx + sbW*0.46, spineY, cz},
		0.007, 0.007, 10, true, true,
	)
	for _, rx := range []float64{-0.12, -0.05, 0.05, 0.12} {
		mats.netHardware.addCylinder(
			mpgpVec3{cx + rx - 0.004, spineY + 0.004, cz},
			mpgpVec3{cx + rx + 0.004, spineY + 0.004, cz},
			0.014, 0.014, 10, true, true,
		)
	}

	// Large left & right score flip cards (facing both +Z and -Z).
	cardH := 0.135
	cardW := 0.105
	cardY := baseY + 0.014 + cardH*0.5 + 0.018
	for _, zs := range []float64{-1, 1} {
		faceZ := cz + zs*0.016
		// Left player dark card with white digit bar.
		mats.rubberBlack.addBox(cx-0.115, cardY, faceZ, cardW, cardH, 0.006)
		mats.lines.addBox(cx-0.115, cardY, faceZ+zs*0.004, cardW*0.48, cardH*0.62, 0.003)
		// Right player dark card with white digit bar.
		mats.rubberBlack.addBox(cx+0.115, cardY, faceZ, cardW, cardH, 0.006)
		mats.lines.addBox(cx+0.115, cardY, faceZ+zs*0.004, cardW*0.48, cardH*0.62, 0.003)
		// Center set-score red flip cards.
		mats.rubberRed.addBox(cx-0.026, cardY+0.016, faceZ, 0.040, 0.068, 0.006)
		mats.rubberRed.addBox(cx+0.026, cardY+0.016, faceZ, 0.040, 0.068, 0.006)
	}
}

// mpgpAddPaddle places a multi-material table-tennis paddle flat on the tabletop at y=surfaceY.
func mpgpAddPaddle(mats *mpgpMaterials, cx, surfaceY, cz, yaw, sc float64) {
	bladeR := 0.078 * sc
	woodT := 0.006 * sc
	rubT := 0.0025 * sc
	baseY := surfaceY + 0.0005

	ca, sa := math.Cos(yaw), math.Sin(yaw)
	dir := mpgpVec3{ca, 0, -sa}

	// Bottom black rubber sheet.
	mats.rubberBlack.addCylinder(
		mpgpVec3{cx, baseY, cz},
		mpgpVec3{cx, baseY + rubT, cz},
		bladeR*0.97, bladeR*0.97, 18, true, true,
	)
	// Plywood blade core.
	mats.wood.addCylinder(
		mpgpVec3{cx, baseY + rubT, cz},
		mpgpVec3{cx, baseY + rubT + woodT, cz},
		bladeR, bladeR, 18, true, true,
	)
	// Top red rubber sheet.
	mats.rubberRed.addCylinder(
		mpgpVec3{cx, baseY + rubT + woodT, cz},
		mpgpVec3{cx, baseY + rubT*2 + woodT, cz},
		bladeR*0.97, bladeR*0.97, 18, true, true,
	)

	// Ergonomic flared wooden handle extending along +dir.
	handleY := baseY + rubT + woodT*0.5
	neckStart := mpgpAdd(mpgpVec3{cx, handleY, cz}, mpgpMul(dir, bladeR*0.82))
	handleEnd := mpgpAdd(mpgpVec3{cx, handleY, cz}, mpgpMul(dir, bladeR*0.82+0.105*sc))
	mats.wood.addCylinder(neckStart, handleEnd, 0.011*sc, 0.015*sc, 10, true, true)
}

func mpgpPlacePaddles(mats *mpgpMaterials, rng *mpgpRNG, count int, L, W, H float64, halfOnly bool, sc float64) {
	if count <= 0 {
		return
	}
	slots := [][3]float64{
		{-L * 0.34, W * 0.24, 0.35},
		{L * 0.34, -W * 0.24, math.Pi + 0.30},
		{-L * 0.32, -W * 0.26, -0.45},
		{L * 0.32, W * 0.26, math.Pi - 0.40},
	}
	if halfOnly {
		slots = [][3]float64{
			{-L * 0.35, W * 0.24, 0.35},
			{-L * 0.34, -W * 0.24, -0.42},
			{-L * 0.19, W * 0.30, 0.90},
			{-L * 0.19, -W * 0.30, -0.95},
		}
	}
	for i := 0; i < count && i < len(slots); i++ {
		jx := (rng.float64() - 0.5) * 0.08 * (L / 2.74)
		jz := (rng.float64() - 0.5) * 0.08 * (W / 1.525)
		jyaw := (rng.float64() - 0.5) * 0.55
		mpgpAddPaddle(mats, slots[i][0]+jx, H, slots[i][1]+jz, slots[i][2]+jyaw, sc)
	}
}

func mpgpPlaceBalls(mats *mpgpMaterials, rng *mpgpRNG, count int, L, W, H float64, halfOnly bool) {
	if count <= 0 {
		return
	}
	ballR := 0.020
	minX := -L*0.5 + 0.14
	maxX := L*0.5 - 0.14
	if halfOnly {
		maxX = -0.14
	}
	minZ := -W*0.5 + 0.14
	maxZ := W*0.5 - 0.14

	for i := 0; i < count; i++ {
		var bx float64
		if halfOnly {
			bx = minX + rng.float64()*(maxX-minX)
		} else {
			// Alternate halves and avoid the net strip near x=0.
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			bx = side * (0.14 + rng.float64()*(L*0.5-0.28))
		}
		bz := minZ + rng.float64()*(maxZ-minZ)
		mats.ball.addSphere(bx, H+ballR, bz, ballR, ballR, ballR, 12, 8)
	}
}

type mpgpRNG struct {
	state uint64
}

func mpgpNewRNG(seed int64) *mpgpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpgpRNG{state: s}
}

func (r *mpgpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpgpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mpgpSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mpgpSRGBColor(r, g, b uint8) [3]float64 {
	return [3]float64{
		mpgpSRGBToLinear(float64(r) / 255.0),
		mpgpSRGBToLinear(float64(g) / 255.0),
		mpgpSRGBToLinear(float64(b) / 255.0),
	}
}

func mpgpColorVec4(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mpgpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpgpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpgpCleanZero(v[0]), mpgpCleanZero(v[1]), mpgpCleanZero(v[2])}
}

func mpgpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpingpong-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
