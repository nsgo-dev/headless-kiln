package meshhu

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mhmwvDefaultStyle  = "guntruck"
	mhmwvDefaultWidth  = 2.16
	mhmwvDefaultDepth  = 4.65
	mhmwvDefaultHeight = 1.88
	mhmwvDefaultTurret = 0.0
	mhmwvDefaultLit    = false
	mhmwvDefaultSeed   = int64(1)

	mhmwvMinWidth  = 1.4
	mhmwvMaxWidth  = 3.6
	mhmwvMinDepth  = 3.2
	mhmwvMaxDepth  = 7.5
	mhmwvMinHeight = 1.3
	mhmwvMaxHeight = 3.2
	mhmwvMinTurret = -180.0
	mhmwvMaxTurret = 180.0
)

var MeshhumveeCommand = &clikit.Command{
	Name:    "meshhumvee",
	Summary: "Generate procedural military armored 4x4 HMMWV Humvee GLBs (up-armored gun-truck with roof turret, slant-back recon fastback, or open-bed cargo troop carrier)",
	Define:  mhmwvDefine,
}

type mhmwvOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Turret float64
	Lit    bool
	Seed   int64
}

type mhmwvReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Turret    float64    `json:"turret"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhmwvResult struct {
	clikit.Result
	mhmwvReport
}

func mhmwvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		turret  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhmwvDefaultStyle, "humvee `style`: guntruck, slantback, or cargo")
	fs.Float64Var(&width, "width", mhmwvDefaultWidth, "vehicle body `width` in meters (1.4..3.6)")
	fs.Float64Var(&depth, "depth", mhmwvDefaultDepth, "vehicle overall `depth` in meters (3.2..7.5)")
	fs.Float64Var(&height, "height", mhmwvDefaultHeight, "vehicle cabin roof `height` in meters (1.3..3.2)")
	fs.Float64Var(&turret, "turret", mhmwvDefaultTurret, "roof gunner turret yaw `degrees` (-180..180)")
	fs.BoolVar(&lit, "lit", mhmwvDefaultLit, "illuminate headlights, blackout taillights, and roof convoy beacon")
	fs.Int64Var(&seed, "seed", mhmwvDefaultSeed, "deterministic PRNG `seed` for detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh humvee takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh humvee needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "guntruck", "slantback", "cargo":
		default:
			return clikit.Usagef("-style must be guntruck, slantback, or cargo, got %q", style)
		}

		if !mhmwvIsFinite(width) || width < mhmwvMinWidth || width > mhmwvMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mhmwvMinWidth, mhmwvMaxWidth, width)
		}
		if !mhmwvIsFinite(depth) || depth < mhmwvMinDepth || depth > mhmwvMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mhmwvMinDepth, mhmwvMaxDepth, depth)
		}
		if !mhmwvIsFinite(height) || height < mhmwvMinHeight || height > mhmwvMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mhmwvMinHeight, mhmwvMaxHeight, height)
		}
		if !mhmwvIsFinite(turret) || turret < mhmwvMinTurret || turret > mhmwvMaxTurret {
			return clikit.Usagef("-turret must be in [%.1f, %.1f], got %v", mhmwvMinTurret, mhmwvMaxTurret, turret)
		}

		opts := mhmwvOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Turret: turret,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mhmwvWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhmwvResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhumvee"},
			mhmwvReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, turret=%.1f, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Turret, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG & Math Helpers
// ============================================================================

type mhmwvRNG struct {
	state uint64
}

func mhmwvNewRNG(seed int64) *mhmwvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhmwvRNG{state: s}
}

func (r *mhmwvRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mhmwvRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mhmwvRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mhmwvIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhmwvClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mhmwvAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mhmwvSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mhmwvScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mhmwvDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mhmwvCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mhmwvLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mhmwvNorm3(v [3]float64) [3]float64 {
	l := mhmwvLen3(v)
	if l < 1e-9 || !mhmwvIsFinite(l) {
		return [3]float64{0, 1, 0}
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}
}

func mhmwvCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mhmwvRotY(p, pivot [3]float64, yawRad float64) [3]float64 {
	dx := p[0] - pivot[0]
	dz := p[2] - pivot[2]
	c := math.Cos(yawRad)
	s := math.Sin(yawRad)
	return [3]float64{
		pivot[0] + dx*c + dz*s,
		p[1],
		pivot[2] - dx*s + dz*c,
	}
}

func mhmwvRotEuler(v [3]float64, pitchX, yawY, rollZ float64) [3]float64 {
	// Roll around Z
	cz, sz := math.Cos(rollZ), math.Sin(rollZ)
	x1 := v[0]*cz - v[1]*sz
	y1 := v[0]*sz + v[1]*cz
	z1 := v[2]
	// Pitch around X
	cx, sx := math.Cos(pitchX), math.Sin(pitchX)
	x2 := x1
	y2 := y1*cx - z1*sx
	z2 := y1*sx + z1*cx
	// Yaw around Y
	cy, sy := math.Cos(yawY), math.Sin(yawY)
	return [3]float64{
		x2*cy + z2*sy,
		y2,
		-x2*sy + z2*cy,
	}
}

// ============================================================================
// Submesh & Primitive Builders
// ============================================================================

type mhmwvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhmwvMeshSet struct {
	armor     *mhmwvSubmesh
	gunmetal  *mhmwvSubmesh
	rubber    *mhmwvSubmesh
	wheelHub  *mhmwvSubmesh
	glass     *mhmwvSubmesh
	canvas    *mhmwvSubmesh
	wood      *mhmwvSubmesh
	headlight *mhmwvSubmesh
	taillight *mhmwvSubmesh
	beacon    *mhmwvSubmesh
}

func mhmwvNewMeshSet() *mhmwvMeshSet {
	return &mhmwvMeshSet{
		armor:     &mhmwvSubmesh{},
		gunmetal:  &mhmwvSubmesh{},
		rubber:    &mhmwvSubmesh{},
		wheelHub:  &mhmwvSubmesh{},
		glass:     &mhmwvSubmesh{},
		canvas:    &mhmwvSubmesh{},
		wood:      &mhmwvSubmesh{},
		headlight: &mhmwvSubmesh{},
		taillight: &mhmwvSubmesh{},
		beacon:    &mhmwvSubmesh{},
	}
}

func (s *mhmwvSubmesh) addVertex(p, n [3]float64, uv [2]float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mhmwvSubmesh) addTri(p0, p1, p2 [3]float64) {
	e1 := mhmwvSub3(p1, p0)
	e2 := mhmwvSub3(p2, p0)
	c := mhmwvCross3(e1, e2)
	if mhmwvLen3(c) < 1e-10 {
		return
	}
	n := mhmwvNorm3(c)
	uLen := mhmwvLen3(e1)
	vLen := mhmwvLen3(e2)
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{0, vLen})
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mhmwvSubmesh) addQuad(p0, p1, p2, p3 [3]float64) {
	e1 := mhmwvSub3(p1, p0)
	e2 := mhmwvSub3(p2, p0)
	c := mhmwvCross3(e1, e2)
	if mhmwvLen3(c) < 1e-10 {
		e2 = mhmwvSub3(p3, p0)
		c = mhmwvCross3(e1, e2)
		if mhmwvLen3(c) < 1e-10 {
			return
		}
	}
	n := mhmwvNorm3(c)
	uLen := mhmwvLen3(e1)
	vLen := mhmwvLen3(mhmwvSub3(p3, p0))
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{uLen, vLen})
	i3 := s.addVertex(p3, n, [2]float64{0, vLen})
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mhmwvSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	mhmwvAddBoxRot(s, [3]float64{cx, cy, cz}, sx, sy, sz, 0, 0, 0)
}

func mhmwvAddBoxRot(s *mhmwvSubmesh, center [3]float64, sx, sy, sz, pitchX, yawY, rollZ float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	local := [8][3]float64{
		{-hx, -hy, -hz}, // 0: L B Back
		{+hx, -hy, -hz}, // 1: R B Back
		{+hx, +hy, -hz}, // 2: R T Back
		{-hx, +hy, -hz}, // 3: L T Back
		{-hx, -hy, +hz}, // 4: L B Front
		{+hx, -hy, +hz}, // 5: R B Front
		{+hx, +hy, +hz}, // 6: R T Front
		{-hx, +hy, +hz}, // 7: L T Front
	}
	var p [8][3]float64
	for i := 0; i < 8; i++ {
		r := mhmwvRotEuler(local[i], pitchX, yawY, rollZ)
		p[i] = mhmwvAdd3(center, r)
	}
	mhmwvAddHexa(s, p)
}

// mhmwvAddHexa emits a closed 6-face hexahedron from 8 corners:
// 0..3 = back (-Z): LB, RB, RT, LT; 4..7 = front (+Z): LB, RB, RT, LT.
func mhmwvAddHexa(s *mhmwvSubmesh, p [8][3]float64) {
	// Front (+Z)
	s.addQuad(p[4], p[5], p[6], p[7])
	// Back (-Z)
	s.addQuad(p[1], p[0], p[3], p[2])
	// Right (+X)
	s.addQuad(p[5], p[1], p[2], p[6])
	// Left (-X)
	s.addQuad(p[0], p[4], p[7], p[3])
	// Top (+Y)
	s.addQuad(p[7], p[6], p[2], p[3])
	// Bottom (-Y)
	s.addQuad(p[0], p[1], p[5], p[4])
}

func mhmwvAddBoxAroundPivot(s *mhmwvSubmesh, localCenter [3]float64, sx, sy, sz, pitchX, localYawY, rollZ float64, pivot [3]float64, turretYaw float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	local := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	var p [8][3]float64
	for i := 0; i < 8; i++ {
		r := mhmwvRotEuler(local[i], pitchX, localYawY, rollZ)
		world := mhmwvAdd3(localCenter, r)
		p[i] = mhmwvRotY(world, pivot, turretYaw)
	}
	mhmwvAddHexa(s, p)
}

func mhmwvAddTube(s *mhmwvSubmesh, a, b [3]float64, r float64, segs int) {
	mhmwvAddFrustumTube(s, a, b, r, r, segs)
}

func mhmwvAddFrustumTube(s *mhmwvSubmesh, a, b [3]float64, rA, rB float64, segs int) {
	dir := mhmwvSub3(b, a)
	length := mhmwvLen3(dir)
	if length < 1e-6 || segs < 3 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	axis := mhmwvScale3(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mhmwvDot3(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mhmwvNorm3(mhmwvCross3(ref, axis))
	v := mhmwvNorm3(mhmwvCross3(axis, u))

	ringA := make([][3]float64, segs)
	ringB := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mhmwvAdd3(mhmwvScale3(u, ca), mhmwvScale3(v, sa))
		ringA[i] = mhmwvAdd3(a, mhmwvScale3(radial, rA))
		ringB[i] = mhmwvAdd3(b, mhmwvScale3(radial, rB))
	}

	// Side faces (outward CCW when looking at tube from outside)
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		s.addQuad(ringA[i], ringA[ni], ringB[ni], ringB[i])
	}

	// Cap at A (normal = -axis)
	if rA > 1e-6 {
		nA := mhmwvScale3(axis, -1)
		cIdx := s.addVertex(a, nA, [2]float64{0.5, 0.5})
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			ang0 := 2.0 * math.Pi * float64(i) / float64(segs)
			ang1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			v0 := s.addVertex(ringA[ni], nA, [2]float64{0.5 + 0.5*math.Cos(ang1), 0.5 + 0.5*math.Sin(ang1)})
			v1 := s.addVertex(ringA[i], nA, [2]float64{0.5 + 0.5*math.Cos(ang0), 0.5 + 0.5*math.Sin(ang0)})
			s.indices = append(s.indices, cIdx, v0, v1)
		}
	}

	// Cap at B (normal = +axis)
	if rB > 1e-6 {
		nB := axis
		cIdx := s.addVertex(b, nB, [2]float64{0.5, 0.5})
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			ang0 := 2.0 * math.Pi * float64(i) / float64(segs)
			ang1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			v0 := s.addVertex(ringB[i], nB, [2]float64{0.5 + 0.5*math.Cos(ang0), 0.5 + 0.5*math.Sin(ang0)})
			v1 := s.addVertex(ringB[ni], nB, [2]float64{0.5 + 0.5*math.Cos(ang1), 0.5 + 0.5*math.Sin(ang1)})
			s.indices = append(s.indices, cIdx, v0, v1)
		}
	}
}

func mhmwvAddRingY(s *mhmwvSubmesh, cx, y0, y1, cz, rIn, rOut float64, segs int) {
	if y1 <= y0 || rOut <= rIn || segs < 6 {
		return
	}
	in0 := make([][3]float64, segs)
	in1 := make([][3]float64, segs)
	out0 := make([][3]float64, segs)
	out1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		in0[i] = [3]float64{cx + rIn*ca, y0, cz + rIn*sa}
		in1[i] = [3]float64{cx + rIn*ca, y1, cz + rIn*sa}
		out0[i] = [3]float64{cx + rOut*ca, y0, cz + rOut*sa}
		out1[i] = [3]float64{cx + rOut*ca, y1, cz + rOut*sa}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		// Outer wall
		s.addQuad(out0[ni], out0[i], out1[i], out1[ni])
		// Inner wall
		s.addQuad(in0[i], in0[ni], in1[ni], in1[i])
		// Top annular cap
		s.addQuad(in1[i], in1[ni], out1[ni], out1[i])
		// Bottom annular cap
		s.addQuad(out0[i], out0[ni], in0[ni], in0[i])
	}
}

// ============================================================================
// Vehicle Layout & Component Builders
// ============================================================================

type mhmwvLayout struct {
	w, l, h      float64
	wheelR       float64
	wheelW       float64
	wheelX       float64
	frontAxleZ   float64
	rearAxleZ    float64
	frameY       float64
	bodyBottomY  float64
	hoodY        float64
	beltY        float64
	roofY        float64
	noseZ        float64
	cowlZ        float64
	rearZ        float64
	cabRearZ     float64
	turretPivot  [3]float64
	turretYawRad float64
}

func mhmwvComputeLayout(opts mhmwvOptions) mhmwvLayout {
	w, l, h := opts.Width, opts.Depth, opts.Height
	wheelR := mhmwvClamp(0.24*h, 0.34, 0.56)
	wheelW := mhmwvClamp(0.145*w, 0.24, 0.40)
	wheelX := 0.5*w - 0.50*wheelW
	frontAxleZ := 0.345 * l
	rearAxleZ := -0.325 * l
	frameY := wheelR * 0.96
	bodyBottomY := wheelR * 1.12
	hoodY := mhmwvClamp(0.62*h, bodyBottomY+0.26, h-0.42)
	beltY := hoodY + 0.04*h
	roofY := h
	noseZ := 0.465 * l
	cowlZ := 0.135 * l
	rearZ := -0.465 * l
	cabRearZ := -0.14 * l
	if opts.Style == "cargo" {
		cabRearZ = -0.02 * l
	}

	turretZ := -0.06 * l
	if opts.Style == "cargo" {
		turretZ = 0.03 * l
	} else if opts.Style == "slantback" {
		turretZ = -0.01 * l
	}

	return mhmwvLayout{
		w:            w,
		l:            l,
		h:            h,
		wheelR:       wheelR,
		wheelW:       wheelW,
		wheelX:       wheelX,
		frontAxleZ:   frontAxleZ,
		rearAxleZ:    rearAxleZ,
		frameY:       frameY,
		bodyBottomY:  bodyBottomY,
		hoodY:        hoodY,
		beltY:        beltY,
		roofY:        roofY,
		noseZ:        noseZ,
		cowlZ:        cowlZ,
		rearZ:        rearZ,
		cabRearZ:     cabRearZ,
		turretPivot:  [3]float64{0, roofY, turretZ},
		turretYawRad: opts.Turret * math.Pi / 180.0,
	}
}

func mhmwvBuildWheel(ms *mhmwvMeshSet, cx, cy, cz, radius, width float64, sideSign float64, upright bool) {
	// If upright is true, axle is along X (normal driving wheel).
	// If upright is false, axle is along Z (rear-mounted spare tire).
	const segs = 24
	lugH := math.Min(0.024, radius*0.055)
	carcassR := radius - lugH
	rimR := radius * 0.56
	halfW := 0.5 * width
	shoulderW := halfW * 0.80

	if upright {
		// Tire carcass: beveled cylinder along X (left = cx-halfW, right = cx+halfW)
		x0 := cx - halfW
		x1 := cx - shoulderW
		x2 := cx + shoulderW
		x3 := cx + halfW

		// Build 4 rings around X axis starting at angle -pi/2 so a vertex lands exactly at bottom y = cy - carcassR
		makeRing := func(x, r float64) [][3]float64 {
			pts := make([][3]float64, segs)
			for i := 0; i < segs; i++ {
				ang := -0.5*math.Pi + 2.0*math.Pi*float64(i)/float64(segs)
				pts[i] = [3]float64{x, cy + r*math.Sin(ang), cz + r*math.Cos(ang)}
			}
			return pts
		}
		rInner0 := makeRing(x0, rimR)
		rSide0 := makeRing(x0, carcassR*0.92)
		rSh0 := makeRing(x1, carcassR)
		rSh1 := makeRing(x2, carcassR)
		rSide1 := makeRing(x3, carcassR*0.92)
		rInner1 := makeRing(x3, rimR)

		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			// Outer tread band
			ms.rubber.addQuad(rSh0[i], rSh1[i], rSh1[ni], rSh0[ni])
			// Left bevel & sidewall
			ms.rubber.addQuad(rSide0[i], rSh0[i], rSh0[ni], rSide0[ni])
			ms.rubber.addQuad(rInner0[i], rSide0[i], rSide0[ni], rInner0[ni])
			// Right bevel & sidewall
			ms.rubber.addQuad(rSh1[i], rSide1[i], rSide1[ni], rSh1[ni])
			ms.rubber.addQuad(rSide1[i], rInner1[i], rInner1[ni], rSide1[ni])
		}

		// Deep off-road tread lugs: 24 lugs, with lug 0 at angle -pi/2 (bottom y = cy - radius = 0)
		lugArc := (2.0 * math.Pi * radius / float64(segs)) * 0.56
		lugW := width * 0.42
		for i := 0; i < segs; i++ {
			ang := -0.5*math.Pi + 2.0*math.Pi*float64(i)/float64(segs)
			rMid := carcassR + 0.5*lugH
			ly := cy + rMid*math.Sin(ang)
			lz := cz + rMid*math.Cos(ang)
			// Alternate left/right staggered shoulder lugs, plus center block on bottom
			xOff := 0.22 * width
			if i%2 == 1 {
				xOff = -xOff
			}
			// Rotate around X so lug sits tangent to tire circumference
			pitch := ang + 0.5*math.Pi
			mhmwvAddBoxRot(ms.rubber, [3]float64{cx + xOff, ly, lz}, lugW, lugH, lugArc, pitch, 0, 0)
			// Opposite side smaller shoulder block for symmetric ground contact
			mhmwvAddBoxRot(ms.rubber, [3]float64{cx - xOff, ly, lz}, lugW*0.78, lugH, lugArc*0.86, pitch, 0, 0)
		}

		// Military beadlock rim & recessed hub
		mhmwvAddTube(ms.wheelHub, [3]float64{x0 + 0.02, cy, cz}, [3]float64{x3 - 0.02, cy, cz}, rimR, 16)
		hubOutX := cx + sideSign*(halfW*0.78)
		hubInX := cx + sideSign*(halfW*0.52)
		mhmwvAddTube(ms.gunmetal, [3]float64{hubInX, cy, cz}, [3]float64{hubOutX, cy, cz}, rimR*0.42, 12)
		// 8 beadlock bolts around outer face
		boltX := cx + sideSign*(halfW*0.76)
		boltR := rimR * 0.72
		for b := 0; b < 8; b++ {
			ang := 2.0 * math.Pi * float64(b) / 8.0
			by := cy + boltR*math.Sin(ang)
			bz := cz + boltR*math.Cos(ang)
			ms.gunmetal.addBox(boltX, by, bz, 0.024, 0.028, 0.028)
		}
		return
	}

	// Rear-mounted spare tire (axle along Z)
	z0 := cz - halfW
	z1 := cz + halfW
	mhmwvAddTube(ms.rubber, [3]float64{cx, cy, z0}, [3]float64{cx, cy, z1}, carcassR, 20)
	mhmwvAddTube(ms.wheelHub, [3]float64{cx, cy, z0 - 0.01}, [3]float64{cx, cy, z1 + 0.01}, rimR, 14)
	mhmwvAddTube(ms.gunmetal, [3]float64{cx, cy, z0 - 0.04}, [3]float64{cx, cy, z0 + 0.02}, rimR*0.42, 10)
	lugArc := (2.0 * math.Pi * radius / 18.0) * 0.52
	for i := 0; i < 18; i++ {
		ang := 2.0 * math.Pi * float64(i) / 18.0
		rMid := carcassR + 0.5*lugH
		lx := cx + rMid*math.Cos(ang)
		ly := cy + rMid*math.Sin(ang)
		mhmwvAddBoxRot(ms.rubber, [3]float64{lx, ly, cz}, lugH, lugArc, width*0.76, 0, 0, ang)
	}
}

func mhmwvBuildUndercarriage(ms *mhmwvMeshSet, lay mhmwvLayout) {
	// Twin steel ladder-frame rails
	railSpanX := lay.w * 0.24
	railW := 0.085
	railH := 0.11
	railLen := lay.l * 0.90
	for _, sgn := range []float64{-1, 1} {
		ms.gunmetal.addBox(sgn*railSpanX, lay.frameY, 0, railW, railH, railLen)
	}

	// Crossmembers
	for _, zFrac := range []float64{-0.40, -0.18, 0.04, 0.24, 0.42} {
		ms.gunmetal.addBox(0, lay.frameY, zFrac*lay.l, railSpanX*2.15, railH*0.85, 0.09)
	}

	// Portal axles & central differential housings
	for _, az := range []float64{lay.frontAxleZ, lay.rearAxleZ} {
		mhmwvAddTube(ms.gunmetal,
			[3]float64{-lay.wheelX, lay.wheelR, az},
			[3]float64{lay.wheelX, lay.wheelR, az},
			0.055, 10,
		)
		// Central differential pumpkin
		ms.gunmetal.addBox(0, lay.wheelR+0.02, az, 0.26, 0.22, 0.24)
		// Suspension control arms / coil springs
		for _, sgn := range []float64{-1, 1} {
			mhmwvAddTube(ms.gunmetal,
				[3]float64{sgn * (railSpanX + 0.04), lay.frameY + 0.04, az},
				[3]float64{sgn * (lay.wheelX - lay.wheelW*0.55), lay.wheelR + 0.04, az},
				0.032, 8,
			)
		}
	}

	// Central driveshaft & transfer case skid plate
	mhmwvAddTube(ms.gunmetal, [3]float64{0, lay.wheelR + 0.02, lay.rearAxleZ}, [3]float64{0, lay.wheelR + 0.02, lay.frontAxleZ}, 0.042, 8)
	ms.gunmetal.addBox(0, lay.frameY-0.06, 0.02*lay.l, railSpanX*1.85, 0.04, 0.42*lay.l)

	// Angled front belly skid plate
	mhmwvAddBoxRot(ms.gunmetal, [3]float64{0, lay.frameY + 0.04, lay.noseZ - 0.14}, lay.w*0.52, 0.035, 0.48, -0.42, 0, 0)

	// 4 Heavy Off-Road Wheels (resting exactly at y = 0)
	for _, az := range []float64{lay.frontAxleZ, lay.rearAxleZ} {
		for _, sgn := range []float64{-1, 1} {
			mhmwvBuildWheel(ms, sgn*lay.wheelX, lay.wheelR, az, lay.wheelR, lay.wheelW, sgn, true)
		}
	}

	// Heavy rubber mud flaps behind rear wheels
	for _, sgn := range []float64{-1, 1} {
		ms.rubber.addBox(sgn*lay.wheelX, lay.wheelR*0.62, lay.rearAxleZ-lay.wheelR-0.06, lay.wheelW*0.92, lay.wheelR*0.68, 0.024)
	}
}

func mhmwvBuildHoodAndFront(ms *mhmwvMeshSet, lay mhmwvLayout, opts mhmwvOptions) {
	w := lay.w
	noseZ := lay.noseZ
	cowlZ := lay.cowlZ
	hoodLen := noseZ - cowlZ
	hoodMidZ := 0.5 * (noseZ + cowlZ)
	hoodFrontY := lay.hoodY - 0.055
	hoodBackY := lay.hoodY + 0.015

	// Main sloped wide HMMWV hood hexahedron (flat wide nose, slightly tapered forward)
	hwBack := 0.5 * w
	hwFront := 0.475 * w
	botY := lay.bodyBottomY
	hoodHex := [8][3]float64{
		{-hwBack, botY, cowlZ},         // 0: L B Back
		{+hwBack, botY, cowlZ},         // 1: R B Back
		{+hwBack, hoodBackY, cowlZ},    // 2: R T Back
		{-hwBack, hoodBackY, cowlZ},    // 3: L T Back
		{-hwFront, botY + 0.03, noseZ}, // 4: L B Front
		{+hwFront, botY + 0.03, noseZ}, // 5: R B Front
		{+hwFront, hoodFrontY, noseZ},  // 6: R T Front
		{-hwFront, hoodFrontY, noseZ},  // 7: L T Front
	}
	mhmwvAddHexa(ms.armor, hoodHex)

	// Raised flat center hood bulge
	ms.armor.addBox(0, 0.5*(hoodFrontY+hoodBackY)+0.025, hoodMidZ, w*0.56, 0.055, hoodLen*0.86)

	// Recessed louvered hood radiator air vent grille on top of hood
	ventY := 0.5*(hoodFrontY+hoodBackY) + 0.056
	ventW := w * 0.42
	ventL := hoodLen * 0.38
	ventZ := hoodMidZ + 0.04*hoodLen
	ms.gunmetal.addBox(0, ventY, ventZ, ventW, 0.016, ventL)
	for i := 0; i < 6; i++ {
		fz := ventZ - 0.40*ventL + float64(i)*(0.80*ventL/5.0)
		mhmwvAddBoxRot(ms.armor, [3]float64{0, ventY + 0.012, fz}, ventW*0.92, 0.014, 0.036, 0.35, 0, 0)
	}

	// Hood side latches & tie-down rings
	for _, sgn := range []float64{-1, 1} {
		ms.gunmetal.addBox(sgn*(hwBack+0.012), lay.hoodY-0.14, cowlZ+0.20*hoodLen, 0.028, 0.09, 0.045)
		ms.gunmetal.addBox(sgn*(hwFront*0.72), hoodFrontY+0.045, noseZ-0.18, 0.04, 0.05, 0.04)
	}

	// Flared front fender arches over front wheels
	for _, sgn := range []float64{-1, 1} {
		ms.armor.addBox(sgn*(0.5*w+0.025), lay.hoodY-0.06, lay.frontAxleZ, 0.07, 0.055, lay.wheelR*2.05)
	}

	// Characteristic 7-slot vertical HMMWV front grille
	grilleW := w * 0.48
	grilleH := (hoodFrontY - (botY + 0.06)) * 0.68
	grilleY := 0.5*(hoodFrontY+botY+0.06) + 0.01
	ms.gunmetal.addBox(0, grilleY, noseZ+0.012, grilleW, grilleH, 0.024)
	for i := 0; i < 8; i++ {
		gx := -0.5*grilleW + float64(i)*(grilleW/7.0)
		ms.armor.addBox(gx, grilleY, noseZ+0.024, 0.024, grilleH*1.04, 0.024)
	}

	// Dual recessed circular headlights + bezel + blackout marker lamps
	hlX := w * 0.34
	hlY := grilleY + 0.01
	hlR := mhmwvClamp(0.065*w, 0.085, 0.14)
	for _, sgn := range []float64{-1, 1} {
		// Outer bezel
		mhmwvAddTube(ms.gunmetal, [3]float64{sgn * hlX, hlY, noseZ - 0.01}, [3]float64{sgn * hlX, hlY, noseZ + 0.032}, hlR*1.16, 12)
		// Headlight lens
		mhmwvAddTube(ms.headlight, [3]float64{sgn * hlX, hlY, noseZ + 0.012}, [3]float64{sgn * hlX, hlY, noseZ + 0.036}, hlR*0.92, 12)
		// Amber marker / turn indicator beside headlight
		ms.beacon.addBox(sgn*(hlX+hlR*1.55), hlY+0.02, noseZ+0.016, 0.055, 0.055, 0.032)
	}
	// Blackout drive light on left fender top
	ms.gunmetal.addBox(-w*0.36, hoodFrontY+0.05, noseZ-0.12, 0.09, 0.08, 0.11)
	ms.headlight.addBox(-w*0.36, hoodFrontY+0.05, noseZ-0.06, 0.06, 0.045, 0.016)

	// Heavy steel front bumper & tow shackles
	bumpZ := noseZ + 0.12
	bumpY := botY + 0.04
	ms.gunmetal.addBox(0, bumpY, bumpZ, w*0.98, 0.14, 0.15)
	for _, sgn := range []float64{-1, 1} {
		// Recovery D-ring tow shackle mount
		shX := sgn * w * 0.25
		ms.gunmetal.addBox(shX, bumpY+0.02, bumpZ+0.10, 0.06, 0.08, 0.09)
		mhmwvAddTube(ms.gunmetal, [3]float64{shX - 0.045, bumpY - 0.03, bumpZ + 0.13}, [3]float64{shX + 0.045, bumpY - 0.03, bumpZ + 0.13}, 0.018, 8)
	}

	// Front winch assembly on cargo style (or heavy bull-bar brush guard on guntruck/slantback)
	if opts.Style == "cargo" {
		// Heavy extended front winch bumper box with recessed drum & fairlead
		ms.gunmetal.addBox(0, bumpY+0.02, bumpZ+0.14, w*0.42, 0.16, 0.22)
		mhmwvAddTube(ms.gunmetal, [3]float64{-w * 0.14, bumpY + 0.04, bumpZ + 0.16}, [3]float64{w * 0.14, bumpY + 0.04, bumpZ + 0.16}, 0.065, 12)
		// Fairlead rollers
		ms.armor.addBox(0, bumpY+0.04, bumpZ+0.255, w*0.24, 0.07, 0.03)
		// Lighter tubular guard bar
		guardTopY := hoodFrontY + 0.01
		for _, sgn := range []float64{-1, 1} {
			mhmwvAddTube(ms.gunmetal, [3]float64{sgn * w * 0.23, bumpY + 0.06, bumpZ + 0.05}, [3]float64{sgn * w * 0.23, guardTopY, bumpZ + 0.04}, 0.028, 8)
		}
		mhmwvAddTube(ms.gunmetal, [3]float64{-w * 0.25, guardTopY, bumpZ + 0.04}, [3]float64{w * 0.25, guardTopY, bumpZ + 0.04}, 0.026, 8)
	} else {
		// Full heavy military tubular front brush-guard protecting grille & headlights
		guardZ := bumpZ + 0.05
		guardTopY := hoodFrontY + 0.04
		guardMidY := 0.5 * (bumpY + guardTopY)
		// Twin central push uprights
		for _, sgn := range []float64{-1, 1} {
			ux := sgn * w * 0.21
			mhmwvAddTube(ms.gunmetal, [3]float64{ux, bumpY + 0.04, guardZ}, [3]float64{ux, guardTopY, guardZ - 0.02}, 0.032, 8)
			// Outer headlight-protector wing uprights
			ox := sgn * w * 0.46
			mhmwvAddTube(ms.gunmetal, [3]float64{ox, bumpY + 0.04, guardZ - 0.04}, [3]float64{ox, guardTopY - 0.03, guardZ - 0.06}, 0.024, 8)
			// Upper & mid wrap-around bars to outer wing
			mhmwvAddTube(ms.gunmetal, [3]float64{ux, guardTopY, guardZ - 0.02}, [3]float64{ox, guardTopY - 0.03, guardZ - 0.06}, 0.024, 8)
			mhmwvAddTube(ms.gunmetal, [3]float64{ux, guardMidY, guardZ - 0.01}, [3]float64{ox, guardMidY, guardZ - 0.05}, 0.022, 8)
		}
		// Horizontal center crossbars
		mhmwvAddTube(ms.gunmetal, [3]float64{-w * 0.21, guardTopY, guardZ - 0.02}, [3]float64{w * 0.21, guardTopY, guardZ - 0.02}, 0.028, 8)
		mhmwvAddTube(ms.gunmetal, [3]float64{-w * 0.21, guardMidY, guardZ - 0.01}, [3]float64{w * 0.21, guardMidY, guardZ - 0.01}, 0.024, 8)
	}
}

func mhmwvBuildCabinAndWindshield(ms *mhmwvMeshSet, lay mhmwvLayout, opts mhmwvOptions) {
	w := lay.w
	hw := 0.5 * w
	roofHW := hw * 0.87
	cowlZ := lay.cowlZ
	wsTopZ := cowlZ - 0.16*lay.l*0.42
	if wsTopZ < cowlZ-0.30 {
		wsTopZ = cowlZ - 0.30
	}
	cabRearZ := lay.cabRearZ
	if opts.Style == "guntruck" {
		cabRearZ = lay.rearZ
	} else if opts.Style == "slantback" {
		cabRearZ = -0.10 * lay.l
	}

	// Lower armored tub running from cowlZ to rearZ
	tubLen := cowlZ - lay.rearZ
	tubMidZ := 0.5 * (cowlZ + lay.rearZ)
	tubH := lay.beltY - lay.bodyBottomY
	ms.armor.addBox(0, lay.bodyBottomY+0.5*tubH, tubMidZ, w, tubH, tubLen)

	// Rear wheel-arch flared fenders
	for _, sgn := range []float64{-1, 1} {
		ms.armor.addBox(sgn*(hw+0.025), lay.beltY-0.08, lay.rearAxleZ, 0.07, 0.055, lay.wheelR*2.05)
	}

	// Side running-board step bars between front and rear wheels
	stepLen := (lay.frontAxleZ - lay.wheelR - 0.10) - (lay.rearAxleZ + lay.wheelR + 0.10)
	if stepLen > 0.35 {
		stepZ := 0.5 * (lay.frontAxleZ + lay.rearAxleZ)
		for _, sgn := range []float64{-1, 1} {
			ms.gunmetal.addBox(sgn*(hw+0.045), lay.bodyBottomY-0.05, stepZ, 0.11, 0.04, stepLen)
		}
	}

	// Upper armored cabin greenhouse (tapered inward slightly from beltY to roofY)
	cabHex := [8][3]float64{
		{-hw, lay.beltY, cabRearZ},     // 0: L B Rear
		{+hw, lay.beltY, cabRearZ},     // 1: R B Rear
		{+roofHW, lay.roofY, cabRearZ}, // 2: R T Rear
		{-roofHW, lay.roofY, cabRearZ}, // 3: L T Rear
		{-hw, lay.beltY, cowlZ},        // 4: L B Front
		{+hw, lay.beltY, cowlZ},        // 5: R B Front
		{+roofHW, lay.roofY, wsTopZ},   // 6: R T Front
		{-roofHW, lay.roofY, wsTopZ},   // 7: L T Front
	}
	if opts.Style == "cargo" {
		// Cargo style has a canvas soft-top roof cap over the steel A/B-pillars
		mhmwvAddHexa(ms.armor, cabHex)
		// Heavy canvas soft-top roof cover with arched crown
		cabMidZ := 0.5 * (wsTopZ + cabRearZ)
		cabLen := wsTopZ - cabRearZ
		ms.canvas.addBox(0, lay.roofY+0.035, cabMidZ, roofHW*2.04, 0.075, cabLen+0.06)
		// Canvas rear cab curtain
		ms.canvas.addBox(0, 0.5*(lay.beltY+lay.roofY), cabRearZ-0.015, roofHW*1.86, (lay.roofY-lay.beltY)*0.86, 0.03)
		// Rear canvas window insert
		ms.glass.addBox(0, 0.5*(lay.beltY+lay.roofY)+0.04, cabRearZ-0.032, roofHW*0.82, (lay.roofY-lay.beltY)*0.44, 0.016)
	} else {
		mhmwvAddHexa(ms.armor, cabHex)
		// Thick roof armor plate overhang
		cabMidZ := 0.5 * (wsTopZ + cabRearZ)
		cabLen := wsTopZ - cabRearZ
		ms.armor.addBox(0, lay.roofY+0.022, cabMidZ, roofHW*2.02, 0.045, cabLen+0.04)
	}

	// Characteristic split rectangular ballistic windshield (left & right panes + central mullion)
	wsBotY := lay.beltY + 0.07
	wsTopY := lay.roofY - 0.07
	wsMidY := 0.5 * (wsBotY + wsTopY)
	wsMidZ := 0.5*(cowlZ+wsTopZ) + 0.018
	wsH := math.Hypot(wsTopY-wsBotY, cowlZ-wsTopZ)
	wsPitch := math.Atan2(cowlZ-wsTopZ, wsTopY-wsBotY)
	paneW := roofHW * 0.78
	for _, sgn := range []float64{-1, 1} {
		px := sgn * (0.5*paneW + 0.045)
		// Dark ballistic window gasket frame
		mhmwvAddBoxRot(ms.gunmetal, [3]float64{px, wsMidY, wsMidZ - 0.004}, paneW+0.05, wsH*0.86, 0.022, -wsPitch, 0, 0)
		// Ballistic glass pane
		mhmwvAddBoxRot(ms.glass, [3]float64{px, wsMidY, wsMidZ + 0.008}, paneW, wsH*0.78, 0.018, -wsPitch, 0, 0)
		// Windshield wiper arm
		mhmwvAddBoxRot(ms.gunmetal, [3]float64{px + sgn*0.04, wsBotY + 0.09, cowlZ - 0.01}, 0.24, 0.018, 0.018, -wsPitch, 0, 0.35*sgn)
	}

	// Side armored doors, hinges, handles, and side ballistic windows
	numDoors := 2
	if opts.Style == "cargo" {
		numDoors = 1
	}
	doorStartZ := cowlZ - 0.06
	doorEndZ := cabRearZ + 0.08
	if opts.Style == "guntruck" {
		doorEndZ = -0.18 * lay.l
	}
	doorSpan := (doorStartZ - doorEndZ) / float64(numDoors)
	winH := (lay.roofY - lay.beltY) * 0.62
	winY := lay.beltY + 0.5*(lay.roofY-lay.beltY) + 0.01
	tumbleRoll := math.Atan2(hw-roofHW, lay.roofY-lay.beltY)

	for _, sgn := range []float64{-1, 1} {
		for d := 0; d < numDoors; d++ {
			dz := doorStartZ - (float64(d)+0.5)*doorSpan
			winW := doorSpan * 0.72
			wx := sgn * (0.5*(hw+roofHW) + 0.006)
			// Window gasket + ballistic glass angled with cabin tumblehome
			mhmwvAddBoxRot(ms.gunmetal, [3]float64{wx, winY, dz}, 0.026, winH+0.05, winW+0.05, 0, 0, sgn*tumbleRoll)
			mhmwvAddBoxRot(ms.glass, [3]float64{wx + sgn*0.009, winY, dz}, 0.018, winH, winW, 0, 0, sgn*tumbleRoll)
			// Door seam frame & recessed handle
			ms.gunmetal.addBox(sgn*(hw+0.012), lay.beltY-0.08, dz-0.30*doorSpan, 0.022, 0.045, 0.11)
			// External heavy armor door hinges (2 per door)
			hingeZ := dz + 0.44*doorSpan
			ms.gunmetal.addBox(sgn*(hw+0.018), lay.beltY-0.14, hingeZ, 0.032, 0.055, 0.04)
			ms.gunmetal.addBox(sgn*(hw+0.018), lay.bodyBottomY+0.16, hingeZ, 0.032, 0.055, 0.04)
		}

		// Rectangular side wing mirrors on tubular brackets
		mirZ := cowlZ - 0.05
		mirY := lay.beltY + 0.24
		mhmwvAddTube(ms.gunmetal, [3]float64{sgn * hw, lay.beltY + 0.04, mirZ}, [3]float64{sgn * (hw + 0.16), mirY, mirZ}, 0.014, 6)
		mhmwvAddTube(ms.gunmetal, [3]float64{sgn * (hw - 0.04), lay.roofY - 0.14, mirZ - 0.04}, [3]float64{sgn * (hw + 0.16), mirY + 0.10, mirZ}, 0.014, 6)
		ms.gunmetal.addBox(sgn*(hw+0.17), mirY+0.04, mirZ-0.02, 0.038, 0.24, 0.14)
	}

	// Passenger-side (+X) Snorkel Air Intake climbing A-pillar with mushroom rain cap
	snkX := hw + 0.065
	mhmwvAddTube(ms.gunmetal, [3]float64{snkX, lay.hoodY - 0.12, cowlZ + 0.12}, [3]float64{snkX, lay.beltY + 0.04, cowlZ + 0.02}, 0.048, 10)
	mhmwvAddTube(ms.gunmetal, [3]float64{snkX, lay.beltY + 0.04, cowlZ + 0.02}, [3]float64{snkX - 0.05, lay.roofY + 0.18, wsTopZ + 0.02}, 0.048, 10)
	// Snorkel mushroom cap
	mhmwvAddTube(ms.gunmetal, [3]float64{snkX - 0.05, lay.roofY + 0.18, wsTopZ + 0.02}, [3]float64{snkX - 0.05, lay.roofY + 0.26, wsTopZ + 0.02}, 0.095, 12)

	// Driver-side (-X) deep-water fording exhaust stack
	exX := -(hw + 0.055)
	mhmwvAddTube(ms.gunmetal, [3]float64{exX, lay.bodyBottomY + 0.08, lay.rearAxleZ + 0.18}, [3]float64{exX, lay.roofY + 0.06, lay.rearAxleZ + 0.18}, 0.036, 10)
	mhmwvAddTube(ms.gunmetal, [3]float64{exX, lay.roofY + 0.06, lay.rearAxleZ + 0.18}, [3]float64{exX - 0.05, lay.roofY + 0.13, lay.rearAxleZ + 0.12}, 0.034, 8)
}

func mhmwvBuildRearBumperAndLights(ms *mhmwvMeshSet, lay mhmwvLayout) {
	w := lay.w
	rearZ := lay.rearZ
	bumpY := lay.bodyBottomY + 0.03

	// Heavy rear steel bumper + central pintle tow hitch
	ms.gunmetal.addBox(0, bumpY, rearZ-0.08, w*0.96, 0.13, 0.14)
	ms.gunmetal.addBox(0, bumpY-0.01, rearZ-0.18, 0.12, 0.10, 0.10)
	for _, sgn := range []float64{-1, 1} {
		// Rear recovery tow shackles
		ms.gunmetal.addBox(sgn*w*0.30, bumpY, rearZ-0.17, 0.055, 0.075, 0.08)
		// Rear bumperette guards
		ms.gunmetal.addBox(sgn*w*0.44, bumpY+0.02, rearZ-0.14, 0.09, 0.16, 0.10)
		// Red blackout taillights
		ms.gunmetal.addBox(sgn*w*0.39, lay.bodyBottomY+0.24, rearZ-0.012, 0.18, 0.09, 0.028)
		ms.taillight.addBox(sgn*w*0.39, lay.bodyBottomY+0.24, rearZ-0.026, 0.14, 0.065, 0.018)
	}
}

func mhmwvBuildGunTruckDetails(ms *mhmwvMeshSet, lay mhmwvLayout, rng *mhmwvRNG) {
	w := lay.w
	hw := 0.5 * w
	roofHW := hw * 0.87
	rearZ := lay.rearZ

	// Rear armored cargo side windows on gun-truck
	winH := (lay.roofY - lay.beltY) * 0.52
	winY := lay.beltY + 0.5*(lay.roofY-lay.beltY) + 0.02
	tumbleRoll := math.Atan2(hw-roofHW, lay.roofY-lay.beltY)
	rearWinZ := 0.5 * (-0.18*lay.l + rearZ + 0.10)
	rearWinW := math.Max(0.28, (-0.18*lay.l-rearZ)*0.52)
	for _, sgn := range []float64{-1, 1} {
		wx := sgn * (0.5*(hw+roofHW) + 0.006)
		mhmwvAddBoxRot(ms.gunmetal, [3]float64{wx, winY, rearWinZ}, 0.026, winH+0.05, rearWinW+0.05, 0, 0, sgn*tumbleRoll)
		mhmwvAddBoxRot(ms.glass, [3]float64{wx + sgn*0.009, winY, rearWinZ}, 0.018, winH, rearWinW, 0, 0, sgn*tumbleRoll)
	}

	// Rear armored hatch double doors
	ms.gunmetal.addBox(0, 0.5*(lay.bodyBottomY+lay.roofY), rearZ-0.012, 0.03, (lay.roofY-lay.bodyBottomY)*0.86, 0.02)
	ms.glass.addBox(0, lay.beltY+0.5*(lay.roofY-lay.beltY), rearZ-0.018, w*0.42, winH*0.75, 0.018)

	// Rear swing-out spare-tire rack & 20L jerry can
	spareX := -w * 0.18
	spareY := lay.bodyBottomY + 0.44
	spareZ := rearZ - 0.14 - 0.5*lay.wheelW*0.86
	// Tubular swing-arm bracket
	mhmwvAddTube(ms.gunmetal, [3]float64{-w * 0.42, lay.bodyBottomY + 0.08, rearZ - 0.12}, [3]float64{spareX, spareY, rearZ - 0.10}, 0.026, 8)
	mhmwvAddTube(ms.gunmetal, [3]float64{-w * 0.42, lay.bodyBottomY + 0.36, rearZ - 0.12}, [3]float64{spareX, spareY, rearZ - 0.10}, 0.026, 8)
	mhmwvBuildWheel(ms, spareX, spareY, spareZ, lay.wheelR*0.92, lay.wheelW*0.84, 1, false)

	// 20L Military Jerry Can on right rear rack
	jcX := w * 0.28
	jcY := lay.bodyBottomY + 0.34
	jcZ := rearZ - 0.18
	ms.gunmetal.addBox(jcX, jcY-0.22, jcZ, 0.24, 0.04, 0.22)
	ms.armor.addBox(jcX, jcY, jcZ, 0.18, 0.42, 0.32)
	ms.gunmetal.addBox(jcX, jcY+0.23, jcZ+0.06, 0.06, 0.05, 0.18)

	// Roof Ring-Mount Armored Gunner's Turret (rotates by turretYawRad)
	mhmwvBuildRoofTurret(ms, lay, rng)

	// Roof rear convoy beacon & comms whip antenna
	ms.gunmetal.addBox(-roofHW*0.72, lay.roofY+0.06, rearZ+0.18, 0.09, 0.05, 0.09)
	mhmwvAddTube(ms.beacon, [3]float64{-roofHW * 0.72, lay.roofY + 0.08, rearZ + 0.18}, [3]float64{-roofHW * 0.72, lay.roofY + 0.18, rearZ + 0.18}, 0.045, 10)
	// Rear-right comms whip antenna
	antBase := [3]float64{hw - 0.08, lay.beltY + 0.06, rearZ + 0.12}
	antTip := [3]float64{hw - 0.14 + rng.rangeFloat(-0.04, 0.04), lay.roofY + 1.05, rearZ - 0.16}
	mhmwvAddTube(ms.gunmetal, antBase, antTip, 0.010, 6)
}

func mhmwvBuildRoofTurret(ms *mhmwvMeshSet, lay mhmwvLayout, rng *mhmwvRNG) {
	piv := lay.turretPivot
	yaw := lay.turretYawRad
	ringR := mhmwvClamp(0.24*lay.w, 0.36, 0.62)
	ringH := 0.11

	// Circular turret ring base & ball-bearing collar
	mhmwvAddRingY(ms.gunmetal, piv[0], piv[1]+0.03, piv[1]+0.03+ringH, piv[2], ringR*0.80, ringR, 20)

	// OGPK Armored Gunner's Turret Shield (5 angled ballistic plates around turret ring)
	shieldH := mhmwvClamp(0.32*lay.h, 0.46, 0.72)
	shieldY := piv[1] + 0.03 + ringH + 0.5*shieldH
	plateThick := 0.042

	// Front lower shield plate + angled upper ballistic shield with gun cutout
	frontZ := piv[2] + ringR*0.92
	mhmwvAddBoxAroundPivot(ms.armor, [3]float64{piv[0], shieldY - 0.14*shieldH, frontZ}, ringR*1.12, shieldH*0.58, plateThick, 0.14, 0, 0, piv, yaw)
	// Left & right upper front cheek armor flanking gun slot
	for _, sgn := range []float64{-1, 1} {
		mhmwvAddBoxAroundPivot(ms.armor, [3]float64{piv[0] + sgn*ringR*0.38, shieldY + 0.24*shieldH, frontZ - 0.03}, ringR*0.42, shieldH*0.48, plateThick, 0.18, 0, 0, piv, yaw)
		// Ballistic vision viewport slit in front armor
		mhmwvAddBoxAroundPivot(ms.glass, [3]float64{piv[0] + sgn*ringR*0.38, shieldY + 0.24*shieldH, frontZ - 0.015}, ringR*0.24, shieldH*0.18, plateThick*0.9, 0.18, 0, 0, piv, yaw)
		// Angled side armor plates
		mhmwvAddBoxAroundPivot(ms.armor, [3]float64{piv[0] + sgn*ringR*0.90, shieldY, piv[2] + 0.05*ringR}, plateThick, shieldH*0.92, ringR*1.32, 0, sgn*0.16, sgn*0.12, piv, yaw)
	}
	// Rear gunner back-shield
	mhmwvAddBoxAroundPivot(ms.armor, [3]float64{piv[0], shieldY - 0.06*shieldH, piv[2] - ringR*0.90}, ringR*1.28, shieldH*0.78, plateThick, -0.15, 0, 0, piv, yaw)

	// Pintle-Mounted Heavy Machine Gun (M2 .50-cal style)
	gunY := piv[1] + 0.03 + ringH + shieldH*0.64
	gunZ := piv[2] + ringR*0.52
	// Pintle post & cradle
	pBot := mhmwvRotY([3]float64{piv[0], piv[1] + 0.03 + ringH, gunZ + 0.14}, piv, yaw)
	pTop := mhmwvRotY([3]float64{piv[0], gunY - 0.06, gunZ + 0.14}, piv, yaw)
	mhmwvAddTube(ms.gunmetal, pBot, pTop, 0.028, 8)
	// Receiver body
	mhmwvAddBoxAroundPivot(ms.gunmetal, [3]float64{piv[0], gunY, gunZ}, 0.11, 0.14, 0.62, 0, 0, 0, piv, yaw)
	// Heavy perforated cooling jacket + long barrel extending forward
	bStart := mhmwvRotY([3]float64{piv[0], gunY + 0.01, gunZ + 0.30}, piv, yaw)
	bMid := mhmwvRotY([3]float64{piv[0], gunY + 0.01, gunZ + 0.62}, piv, yaw)
	bTip := mhmwvRotY([3]float64{piv[0], gunY + 0.01, gunZ + 1.24 + rng.rangeFloat(-0.04, 0.04)}, piv, yaw)
	mhmwvAddTube(ms.gunmetal, bStart, bMid, 0.038, 10)
	mhmwvAddTube(ms.gunmetal, bMid, bTip, 0.022, 10)
	// Flash hider / muzzle brake
	bMuz := mhmwvRotY([3]float64{piv[0], gunY + 0.01, gunZ + 1.32}, piv, yaw)
	mhmwvAddFrustumTube(ms.gunmetal, bTip, bMuz, 0.028, 0.034, 8)
	// Rear spade grips
	for _, sgn := range []float64{-1, 1} {
		g0 := mhmwvRotY([3]float64{piv[0] + sgn*0.07, gunY - 0.06, gunZ - 0.36}, piv, yaw)
		g1 := mhmwvRotY([3]float64{piv[0] + sgn*0.07, gunY + 0.08, gunZ - 0.36}, piv, yaw)
		mhmwvAddTube(ms.gunmetal, g0, g1, 0.014, 6)
	}
	// Side-mounted metal ammo box & canvas brass-catcher pouch
	mhmwvAddBoxAroundPivot(ms.armor, [3]float64{piv[0] - 0.17, gunY - 0.04, gunZ + 0.06}, 0.16, 0.20, 0.28, 0, 0, 0, piv, yaw)
	mhmwvAddBoxAroundPivot(ms.canvas, [3]float64{piv[0] + 0.14, gunY - 0.08, gunZ + 0.02}, 0.12, 0.18, 0.20, 0, 0, 0, piv, yaw)
}

func mhmwvBuildSlantBackDetails(ms *mhmwvMeshSet, lay mhmwvLayout, rng *mhmwvRNG) {
	w := lay.w
	hw := 0.5 * w
	roofHW := hw * 0.87
	cabRearZ := -0.10 * lay.l
	rearZ := lay.rearZ

	// Iconic 45-degree sloped slant-back fastback armored rear hull
	slantHex := [8][3]float64{
		{-hw, lay.beltY, rearZ},            // 0: L B Rear
		{+hw, lay.beltY, rearZ},            // 1: R B Rear
		{+roofHW, lay.beltY + 0.06, rearZ}, // 2: R T Rear (low tailgate edge)
		{-roofHW, lay.beltY + 0.06, rearZ}, // 3: L T Rear
		{-hw, lay.beltY, cabRearZ},         // 4: L B Front
		{+hw, lay.beltY, cabRearZ},         // 5: R B Front
		{+roofHW, lay.roofY, cabRearZ},     // 6: R T Front
		{-roofHW, lay.roofY, cabRearZ},     // 7: L T Front
	}
	mhmwvAddHexa(ms.armor, slantHex)

	// Recessed louvered vents & armored hatchback seam on sloped rear deck
	slopeMidY := 0.5*(lay.roofY+lay.beltY+0.06) + 0.018
	slopeMidZ := 0.5 * (cabRearZ + rearZ)
	slopeDz := cabRearZ - rearZ
	slopeDy := lay.roofY - (lay.beltY + 0.06)
	slopeLen := math.Hypot(slopeDz, slopeDy)
	slopePitch := math.Atan2(slopeDy, slopeDz)
	// Hatch seam frame
	mhmwvAddBoxRot(ms.gunmetal, [3]float64{0, slopeMidY, slopeMidZ}, roofHW*1.24, 0.028, slopeLen*0.72, slopePitch, 0, 0)
	// Louver ribs on hatch
	for i := 0; i < 4; i++ {
		t := -0.22 + float64(i)*0.15
		ly := slopeMidY + t*slopeDy + 0.022
		lz := slopeMidZ + t*slopeDz
		mhmwvAddBoxRot(ms.armor, [3]float64{0, ly, lz}, roofHW*1.02, 0.025, 0.06, slopePitch, 0, 0)
	}

	// Roof expedition luggage rack with strapped gear cases & canvas roll
	rackZ0 := cabRearZ + 0.08
	rackZ1 := lay.cowlZ - 0.34
	rackMidZ := 0.5 * (rackZ0 + rackZ1)
	rackL := math.Max(0.45, rackZ1-rackZ0)
	rackW := roofHW * 1.80
	rackY := lay.roofY + 0.14
	for _, sgn := range []float64{-1, 1} {
		// Side rails
		mhmwvAddTube(ms.gunmetal, [3]float64{sgn * 0.5 * rackW, rackY, rackZ0}, [3]float64{sgn * 0.5 * rackW, rackY, rackZ1}, 0.018, 8)
		// Vertical stanchions
		for _, sz := range []float64{rackZ0 + 0.06, rackZ1 - 0.06} {
			mhmwvAddTube(ms.gunmetal, [3]float64{sgn * 0.5 * rackW, lay.roofY + 0.02, sz}, [3]float64{sgn * 0.5 * rackW, rackY, sz}, 0.016, 6)
		}
	}
	// Front & rear rack bars
	mhmwvAddTube(ms.gunmetal, [3]float64{-0.5 * rackW, rackY, rackZ0}, [3]float64{0.5 * rackW, rackY, rackZ0}, 0.018, 8)
	mhmwvAddTube(ms.gunmetal, [3]float64{-0.5 * rackW, rackY, rackZ1}, [3]float64{0.5 * rackW, rackY, rackZ1}, 0.018, 8)

	// Strapped tactical equipment case & rolled canvas tarp on rack sides
	ms.gunmetal.addBox(-rackW*0.30, lay.roofY+0.11, rackMidZ+0.04, rackW*0.28, 0.14, rackL*0.58)
	mhmwvAddTube(ms.canvas, [3]float64{rackW * 0.32, lay.roofY + 0.11, rackZ0 + 0.08}, [3]float64{rackW * 0.32, lay.roofY + 0.11, rackZ1 - 0.08}, 0.085, 10)

	// Rotating Roof Recon Optics / Pintle Ring (responds to -turret)
	piv := lay.turretPivot
	yaw := lay.turretYawRad
	ringR := mhmwvClamp(0.16*w, 0.24, 0.42)
	mhmwvAddRingY(ms.gunmetal, piv[0], piv[1]+0.03, piv[1]+0.11, piv[2], ringR*0.74, ringR, 16)
	// Rotating optics mast & thermal sensor pod
	mastTop := mhmwvRotY([3]float64{piv[0], piv[1] + 0.42, piv[2] + 0.06}, piv, yaw)
	mastBot := mhmwvRotY([3]float64{piv[0], piv[1] + 0.08, piv[2] + 0.06}, piv, yaw)
	mhmwvAddTube(ms.gunmetal, mastBot, mastTop, 0.036, 10)
	mhmwvAddBoxAroundPivot(ms.gunmetal, [3]float64{piv[0], piv[1] + 0.44, piv[2] + 0.12}, 0.24, 0.16, 0.22, 0, 0, 0, piv, yaw)
	mhmwvAddBoxAroundPivot(ms.glass, [3]float64{piv[0] - 0.05, piv[1] + 0.44, piv[2] + 0.235}, 0.075, 0.075, 0.018, 0, 0, 0, piv, yaw)
	mhmwvAddBoxAroundPivot(ms.headlight, [3]float64{piv[0] + 0.06, piv[1] + 0.44, piv[2] + 0.235}, 0.06, 0.06, 0.018, 0, 0, 0, piv, yaw)

	// Convoy roof beacon
	ms.gunmetal.addBox(roofHW*0.72, lay.roofY+0.05, cabRearZ+0.12, 0.08, 0.04, 0.08)
	mhmwvAddTube(ms.beacon, [3]float64{roofHW * 0.72, lay.roofY + 0.07, cabRearZ + 0.12}, [3]float64{roofHW * 0.72, lay.roofY + 0.16, cabRearZ + 0.12}, 0.04, 10)

	// Tall spring-mounted comms whip antenna on rear corner
	antBase := [3]float64{-hw + 0.10, lay.beltY + 0.06, rearZ + 0.12}
	ms.gunmetal.addBox(antBase[0], antBase[1], antBase[2], 0.08, 0.12, 0.08)
	antTip := [3]float64{-hw + 0.04 + rng.rangeFloat(-0.04, 0.04), lay.roofY + 1.25, rearZ - 0.18}
	mhmwvAddTube(ms.gunmetal, antBase, antTip, 0.010, 6)
}

func mhmwvBuildCargoDetails(ms *mhmwvMeshSet, lay mhmwvLayout, rng *mhmwvRNG) {
	w := lay.w
	hw := 0.5 * w
	bedFrontZ := lay.cabRearZ - 0.02
	bedRearZ := lay.rearZ
	bedLen := bedFrontZ - bedRearZ
	bedMidZ := 0.5 * (bedFrontZ + bedRearZ)
	bedFloorY := lay.beltY - 0.04
	wallH := 0.28

	// Open pickup cargo bed walls & fold-down tailgate
	for _, sgn := range []float64{-1, 1} {
		// Steel lower bed walls
		ms.armor.addBox(sgn*(hw-0.045), bedFloorY+0.5*wallH, bedMidZ, 0.09, wallH, bedLen)
		// Timber troop-carrier side slats (3 horizontal wooden planks on steel stakes)
		for _, stakeT := range []float64{-0.42, -0.14, 0.14, 0.42} {
			sz := bedMidZ + stakeT*bedLen
			ms.gunmetal.addBox(sgn*(hw-0.045), bedFloorY+wallH+0.24, sz, 0.042, 0.48, 0.042)
		}
		for slat := 0; slat < 3; slat++ {
			sy := bedFloorY + wallH + 0.08 + float64(slat)*0.155
			ms.wood.addBox(sgn*(hw-0.075), sy, bedMidZ, 0.032, 0.105, bedLen*0.94)
		}
	}
	// Rear tailgate panel & chains
	ms.armor.addBox(0, bedFloorY+0.5*wallH, bedRearZ+0.045, w-0.18, wallH, 0.08)

	// Cargo bed load: wooden military ammo/supply crates & strapped spare wheel
	crateW := w * 0.34
	crateH := 0.34
	crateL := bedLen * 0.36
	jitter := rng.rangeFloat(-0.04, 0.04)
	// Left rear crate
	c1X, c1Z := -w*0.21, bedMidZ-0.14*bedLen
	ms.wood.addBox(c1X, bedFloorY+0.5*crateH, c1Z, crateW, crateH, crateL)
	ms.gunmetal.addBox(c1X, bedFloorY+crateH-0.04, c1Z, crateW+0.02, 0.03, crateL+0.02)
	// Right rear crate (slightly angled)
	c2X, c2Z := w*0.20, bedMidZ-0.12*bedLen
	mhmwvAddBoxRot(ms.wood, [3]float64{c2X, bedFloorY + 0.5*crateH, c2Z}, crateW*0.92, crateH*0.90, crateL*0.94, 0, 0.12+jitter, 0)
	// Stacked smaller ammo box on top
	mhmwvAddBoxRot(ms.armor, [3]float64{c1X + 0.04, bedFloorY + crateH + 0.11, c1Z + 0.02}, crateW*0.62, 0.22, crateL*0.58, 0, -0.18+jitter, 0)

	// Rolled canvas bed tarp at front of bed
	mhmwvAddTube(ms.canvas, [3]float64{-hw + 0.18, bedFloorY + 0.16, bedFrontZ - 0.16}, [3]float64{hw - 0.18, bedFloorY + 0.16, bedFrontZ - 0.16}, 0.12, 10)

	// Rotating cab-top pintle spotlight / convoy mount (responds to -turret)
	piv := lay.turretPivot
	yaw := lay.turretYawRad
	ringR := mhmwvClamp(0.14*w, 0.20, 0.34)
	mhmwvAddRingY(ms.gunmetal, piv[0], piv[1]+0.06, piv[1]+0.12, piv[2], ringR*0.72, ringR, 14)
	postBot := mhmwvRotY([3]float64{piv[0], piv[1] + 0.11, piv[2] + 0.08}, piv, yaw)
	postTop := mhmwvRotY([3]float64{piv[0], piv[1] + 0.34, piv[2] + 0.08}, piv, yaw)
	mhmwvAddTube(ms.gunmetal, postBot, postTop, 0.024, 8)
	mhmwvAddBoxAroundPivot(ms.gunmetal, [3]float64{piv[0], piv[1] + 0.36, piv[2] + 0.12}, 0.18, 0.16, 0.14, 0, 0, 0, piv, yaw)
	mhmwvAddBoxAroundPivot(ms.headlight, [3]float64{piv[0], piv[1] + 0.36, piv[2] + 0.195}, 0.13, 0.11, 0.018, 0, 0, 0, piv, yaw)

	// Roof convoy beacon on cab rear corner
	ms.gunmetal.addBox(-hw*0.66, lay.roofY+0.08, lay.cabRearZ+0.12, 0.08, 0.04, 0.08)
	mhmwvAddTube(ms.beacon, [3]float64{-hw * 0.66, lay.roofY + 0.10, lay.cabRearZ + 0.12}, [3]float64{-hw * 0.66, lay.roofY + 0.19, lay.cabRearZ + 0.12}, 0.04, 10)

	// Rear-right comms whip antenna
	antBase := [3]float64{hw - 0.08, bedFloorY + wallH, bedRearZ + 0.10}
	antTip := [3]float64{hw - 0.12, lay.roofY + 0.95, bedRearZ - 0.14}
	mhmwvAddTube(ms.gunmetal, antBase, antTip, 0.010, 6)
}

// ============================================================================
// Scene Assembly & GLB Export
// ============================================================================

type mhmwvMatEntry struct {
	sub *mhmwvSubmesh
	mat scenemodel.Material
}

func mhmwvBuild(opts mhmwvOptions) (*scenemodel.Built, mhmwvReport, error) {
	rng := mhmwvNewRNG(opts.Seed)
	lay := mhmwvComputeLayout(opts)
	ms := mhmwvNewMeshSet()

	mhmwvBuildUndercarriage(ms, lay)
	mhmwvBuildHoodAndFront(ms, lay, opts)
	mhmwvBuildCabinAndWindshield(ms, lay, opts)
	mhmwvBuildRearBumperAndLights(ms, lay)

	switch opts.Style {
	case "guntruck":
		mhmwvBuildGunTruckDetails(ms, lay, rng)
	case "slantback":
		mhmwvBuildSlantBackDetails(ms, lay, rng)
	case "cargo":
		mhmwvBuildCargoDetails(ms, lay, rng)
	default:
		return nil, mhmwvReport{}, fmt.Errorf("gen mesh humvee: unsupported style %q", opts.Style)
	}

	// Style-appropriate armor & canvas color palettes
	armorColor := math3d.Vec4{X: 0.68, Y: 0.60, Z: 0.44, W: 1.0} // Matte Desert Tan
	hubColor := math3d.Vec4{X: 0.54, Y: 0.47, Z: 0.35, W: 1.0}
	canvasColor := math3d.Vec4{X: 0.56, Y: 0.50, Z: 0.37, W: 1.0}
	switch opts.Style {
	case "slantback":
		armorColor = math3d.Vec4{X: 0.30, Y: 0.34, Z: 0.23, W: 1.0} // CARC Olive Drab
		hubColor = math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.19, W: 1.0}
		canvasColor = math3d.Vec4{X: 0.42, Y: 0.40, Z: 0.30, W: 1.0}
	case "cargo":
		armorColor = math3d.Vec4{X: 0.36, Y: 0.37, Z: 0.26, W: 1.0} // Field Olive/Khaki
		hubColor = math3d.Vec4{X: 0.27, Y: 0.28, Z: 0.21, W: 1.0}
		canvasColor = math3d.Vec4{X: 0.54, Y: 0.49, Z: 0.36, W: 1.0}
	}

	headEmissive := math3d.Vec3{}
	tailEmissive := math3d.Vec3{}
	beaconEmissive := math3d.Vec3{}
	headColor := math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.78, W: 1.0}
	tailColor := math3d.Vec4{X: 0.52, Y: 0.08, Z: 0.06, W: 1.0}
	beaconColor := math3d.Vec4{X: 0.72, Y: 0.38, Z: 0.08, W: 1.0}
	if opts.Lit {
		headColor = math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.85, W: 1.0}
		headEmissive = math3d.Vec3{X: 2.40, Y: 2.15, Z: 1.65}
		tailColor = math3d.Vec4{X: 0.98, Y: 0.14, Z: 0.10, W: 1.0}
		tailEmissive = math3d.Vec3{X: 2.00, Y: 0.18, Z: 0.12}
		beaconColor = math3d.Vec4{X: 1.0, Y: 0.62, Z: 0.12, W: 1.0}
		beaconEmissive = math3d.Vec3{X: 2.20, Y: 1.15, Z: 0.14}
	}

	entries := []mhmwvMatEntry{
		{
			sub: ms.armor,
			mat: scenemodel.Material{
				Name:      "humvee_armor",
				BaseColor: armorColor,
				Roughness: 0.78,
				Metallic:  0.12,
			},
		},
		{
			sub: ms.gunmetal,
			mat: scenemodel.Material{
				Name:      "humvee_gunmetal",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.17, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.84,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "humvee_rubber",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.wheelHub,
			mat: scenemodel.Material{
				Name:      "humvee_wheel_hub",
				BaseColor: hubColor,
				Roughness: 0.52,
				Metallic:  0.55,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:      "humvee_ballistic_glass",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.16, Z: 0.18, W: 1.0},
				Roughness: 0.09,
				Metallic:  0.28,
			},
		},
		{
			sub: ms.canvas,
			mat: scenemodel.Material{
				Name:      "humvee_canvas",
				BaseColor: canvasColor,
				Roughness: 0.93,
				Metallic:  0.0,
			},
		},
		{
			sub: ms.wood,
			mat: scenemodel.Material{
				Name:      "humvee_timber",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.31, Z: 0.19, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.headlight,
			mat: scenemodel.Material{
				Name:      "humvee_headlight",
				BaseColor: headColor,
				Roughness: 0.14,
				Metallic:  0.10,
				Emissive:  headEmissive,
			},
		},
		{
			sub: ms.taillight,
			mat: scenemodel.Material{
				Name:      "humvee_taillight",
				BaseColor: tailColor,
				Roughness: 0.18,
				Metallic:  0.08,
				Emissive:  tailEmissive,
			},
		},
		{
			sub: ms.beacon,
			mat: scenemodel.Material{
				Name:      "humvee_beacon",
				BaseColor: beaconColor,
				Roughness: 0.20,
				Metallic:  0.06,
				Emissive:  beaconEmissive,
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
	node := scene3d.NewNode("humvee")
	if err := root.AddChild(node); err != nil {
		return nil, mhmwvReport{}, fmt.Errorf("gen mesh humvee: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"humvee": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "humvee",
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

	rep := mhmwvReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Turret:    opts.Turret,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhmwvCleanVec3(bMin),
		BoundsMax: mhmwvCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhmwvWriteGLB(outPath string, opts mhmwvOptions) (mhmwvReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhmwvReport{}, errors.New("gen mesh humvee: output path is required")
	}
	built, rep, err := mhmwvBuild(opts)
	if err != nil {
		return mhmwvReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhmwvReport{}, fmt.Errorf("gen mesh humvee: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhmwvReport{}, fmt.Errorf("gen mesh humvee: mkdir: %w", err)
	}
	if err := mhmwvWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhmwvReport{}, fmt.Errorf("gen mesh humvee: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhmwvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhumvee-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
