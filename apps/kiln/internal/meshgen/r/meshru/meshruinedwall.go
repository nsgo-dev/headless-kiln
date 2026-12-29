package meshru

import (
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

const (
	mrwlDefaultStyle  = "castle"
	mrwlDefaultWidth  = 6.0
	mrwlDefaultDepth  = 0.7
	mrwlDefaultHeight = 3.6
	mrwlDefaultDamage = 0.55
	mrwlDefaultSeed   = int64(1)

	mrwlMinWidth  = 1.5
	mrwlMaxWidth  = 30.0
	mrwlMinDepth  = 0.25
	mrwlMaxDepth  = 4.0
	mrwlMinHeight = 1.2
	mrwlMaxHeight = 16.0
)

var MeshruinedwallCommand = &clikit.Command{
	Name:    "meshruinedwall",
	Summary: "Generate procedural ruined wall modular kit GLBs (castle, concrete, temple)",
	Define:  mrwlDefine,
}

type mrwlOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Damage float64
	Seed   int64
}

type mrwlReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Damage    float64    `json:"damage"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrwlResult struct {
	clikit.Result
	mrwlReport
}

func mrwlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		damage  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrwlDefaultStyle, "ruined wall `style`: castle, concrete, or temple")
	fs.Float64Var(&width, "width", mrwlDefaultWidth, "wall section `width` along X in meters (1.5..30.0)")
	fs.Float64Var(&depth, "depth", mrwlDefaultDepth, "wall `depth` (thickness) along Z in meters (0.25..4.0)")
	fs.Float64Var(&height, "height", mrwlDefaultHeight, "intact wall `height` along Y in meters (1.2..16.0)")
	fs.Float64Var(&damage, "damage", mrwlDefaultDamage, "breach and crumble intensity `factor` (0.0..1.0)")
	fs.Int64Var(&seed, "seed", mrwlDefaultSeed, "deterministic PRNG `seed` for fracture profile, rubble, and foliage variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ruinedwall takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ruinedwall needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "castle", "concrete", "temple":
		default:
			return clikit.Usagef("-style must be castle, concrete, or temple, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mrwlMinWidth || width > mrwlMaxWidth {
			return clikit.Usagef("-width must be finite and in [%v, %v], got %v", mrwlMinWidth, mrwlMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mrwlMinDepth || depth > mrwlMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%v, %v], got %v", mrwlMinDepth, mrwlMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mrwlMinHeight || height > mrwlMaxHeight {
			return clikit.Usagef("-height must be finite and in [%v, %v], got %v", mrwlMinHeight, mrwlMaxHeight, height)
		}
		if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0.0 || damage > 1.0 {
			return clikit.Usagef("-damage must be finite and in [0, 1], got %v", damage)
		}

		opts := mrwlOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Damage: damage,
			Seed:   seed,
		}

		rep, err := mrwlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrwlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshruinedwall"},
			mrwlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, damage=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Damage, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mrwlMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float64
	metallic  float64
}

type mrwlSlot struct {
	spec    mrwlMatSpec
	builder *mrwlBuilder
}

type mrwlBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func mrwlNewBuilder() *mrwlBuilder {
	return &mrwlBuilder{}
}

func (b *mrwlBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mrwlBuilder) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mrwlNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (b *mrwlBuilder) addTriFlat(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := mrwlSub(p1, p0)
	e2 := mrwlSub(p2, p0)
	n := mrwlCross(e1, e2)
	if mrwlLen(n) < 1e-8 {
		return
	}
	n = mrwlNormalize(n)
	i0 := b.addVert(p0, n, uv0.X, uv0.Y)
	i1 := b.addVert(p1, n, uv1.X, uv1.Y)
	i2 := b.addVert(p2, n, uv2.X, uv2.Y)
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mrwlBuilder) addQuadFlat(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := mrwlSub(p1, p0)
	e2 := mrwlSub(p2, p0)
	n := mrwlCross(e1, e2)
	if mrwlLen(n) < 1e-8 {
		n = mrwlCross(mrwlSub(p2, p0), mrwlSub(p3, p0))
		if mrwlLen(n) < 1e-8 {
			return
		}
	}
	n = mrwlNormalize(n)
	i0 := b.addVert(p0, n, uv0.X, uv0.Y)
	i1 := b.addVert(p1, n, uv1.X, uv1.Y)
	i2 := b.addVert(p2, n, uv2.X, uv2.Y)
	i3 := b.addVert(p3, n, uv3.X, uv3.Y)
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

// addBox appends an oriented box centered at (cx, cy, cz) with dimensions (sx, sy, sz)
// and Euler rotations (rx, ry, rz) in radians, with world-scaled planar UVs.
func (b *mrwlBuilder) addBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-5 || sy <= 1e-5 || sz <= 1e-5 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]math3d.Vec3{
		{X: float32(-hx), Y: float32(-hy), Z: float32(-hz)}, // 0: L B B
		{X: float32(hx), Y: float32(-hy), Z: float32(-hz)},  // 1: R B B
		{X: float32(hx), Y: float32(hy), Z: float32(-hz)},   // 2: R T B
		{X: float32(-hx), Y: float32(hy), Z: float32(-hz)},  // 3: L T B
		{X: float32(-hx), Y: float32(-hy), Z: float32(hz)},  // 4: L B F
		{X: float32(hx), Y: float32(-hy), Z: float32(hz)},   // 5: R B F
		{X: float32(hx), Y: float32(hy), Z: float32(hz)},    // 6: R T F
		{X: float32(-hx), Y: float32(hy), Z: float32(hz)},   // 7: L T F
	}
	for i := range corners {
		corners[i] = mrwlTransformPoint(corners[i], cx, cy, cz, rx, ry, rz)
	}
	b.emitHexFaces(corners, float32(sx), float32(sy), float32(sz))
}

// addChippedBlock appends a weathered masonry block whose corners are subtly displaced
// to convey hand-hewn or fractured stone edges while preserving valid outward face normals.
func (b *mrwlBuilder) addChippedBlock(cx, cy, cz, sx, sy, sz, rx, ry, rz, chip float64, rng *rand.Rand) {
	if sx <= 1e-5 || sy <= 1e-5 || sz <= 1e-5 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	base := [8][3]float64{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	var corners [8]math3d.Vec3
	for i, c := range base {
		jx := (rng.Float64()*2 - 1) * chip * math.Min(sx*0.18, 0.04)
		jy := (rng.Float64()*2 - 1) * chip * math.Min(sy*0.18, 0.03)
		jz := (rng.Float64()*2 - 1) * chip * math.Min(sz*0.18, 0.04)
		p := math3d.Vec3{
			X: float32(c[0] + jx),
			Y: float32(c[1] + jy),
			Z: float32(c[2] + jz),
		}
		corners[i] = mrwlTransformPoint(p, cx, cy, cz, rx, ry, rz)
	}
	b.emitHexFaces(corners, float32(sx), float32(sy), float32(sz))
}

func (b *mrwlBuilder) emitHexFaces(c [8]math3d.Vec3, usx, usy, usz float32) {
	// Front (+Z): 4,5,6,7
	b.addQuadFlat(c[4], c[5], c[6], c[7],
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: usx, Y: 0},
		math3d.Vec2{X: usx, Y: usy}, math3d.Vec2{X: 0, Y: usy})
	// Back (-Z): 1,0,3,2
	b.addQuadFlat(c[1], c[0], c[3], c[2],
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: usx, Y: 0},
		math3d.Vec2{X: usx, Y: usy}, math3d.Vec2{X: 0, Y: usy})
	// Right (+X): 5,1,2,6
	b.addQuadFlat(c[5], c[1], c[2], c[6],
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: usz, Y: 0},
		math3d.Vec2{X: usz, Y: usy}, math3d.Vec2{X: 0, Y: usy})
	// Left (-X): 0,4,7,3
	b.addQuadFlat(c[0], c[4], c[7], c[3],
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: usz, Y: 0},
		math3d.Vec2{X: usz, Y: usy}, math3d.Vec2{X: 0, Y: usy})
	// Top (+Y): 7,6,2,3
	b.addQuadFlat(c[7], c[6], c[2], c[3],
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: usx, Y: 0},
		math3d.Vec2{X: usx, Y: usz}, math3d.Vec2{X: 0, Y: usz})
	// Bottom (-Y): 0,1,5,4
	b.addQuadFlat(c[0], c[1], c[5], c[4],
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: usx, Y: 0},
		math3d.Vec2{X: usx, Y: usz}, math3d.Vec2{X: 0, Y: usz})
}

// addRubbleRock appends a faceted irregular boulder/rubble chunk resting on y = baseY.
func (b *mrwlBuilder) addRubbleRock(cx, baseY, cz, rx, ry, rz float64, rng *rand.Rand) {
	if rx <= 1e-4 || ry <= 1e-4 || rz <= 1e-4 {
		return
	}
	const rings = 3
	const segs = 7
	// Generate displaced latitude/longitude points; keep bottom flattened near y = baseY.
	grid := make([][]math3d.Vec3, rings+1)
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings) // 0=top, pi=bottom
		grid[r] = make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			theta := 2 * math.Pi * float64(s) / float64(segs)
			jitter := 0.72 + rng.Float64()*0.52
			if r == 0 || r == rings {
				jitter = 0.85 + rng.Float64()*0.25
			}
			sinP := math.Sin(phi)
			cosP := math.Cos(phi)
			vx := math.Cos(theta) * sinP * rx * jitter
			vz := math.Sin(theta) * sinP * rz * jitter
			vy := (cosP*0.5 + 0.5) * 2.0 * ry * jitter
			if r == rings {
				vy = 0
			}
			if vy < 0 {
				vy = 0
			}
			grid[r][s] = math3d.Vec3{
				X: float32(cx + vx),
				Y: float32(baseY + vy),
				Z: float32(cz + vz),
			}
		}
	}
	topPole := math3d.Vec3{
		X: float32(cx + (rng.Float64()*2-1)*rx*0.18),
		Y: float32(baseY + ry*(1.55+rng.Float64()*0.35)),
		Z: float32(cz + (rng.Float64()*2-1)*rz*0.18),
	}
	botPole := math3d.Vec3{
		X: float32(cx),
		Y: float32(baseY),
		Z: float32(cz),
	}
	uvScale := float32(math.Max(rx, rz) * 2.0)
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		u0 := float32(s) / float32(segs) * uvScale
		u1 := float32(s+1) / float32(segs) * uvScale
		// Top cap
		b.addTriFlat(topPole, grid[1][sn], grid[1][s],
			math3d.Vec2{X: (u0 + u1) * 0.5, Y: uvScale},
			math3d.Vec2{X: u1, Y: uvScale * 0.65},
			math3d.Vec2{X: u0, Y: uvScale * 0.65})
		// Middle band
		b.addQuadFlat(grid[1][s], grid[1][sn], grid[2][sn], grid[2][s],
			math3d.Vec2{X: u0, Y: uvScale * 0.65},
			math3d.Vec2{X: u1, Y: uvScale * 0.65},
			math3d.Vec2{X: u1, Y: uvScale * 0.25},
			math3d.Vec2{X: u0, Y: uvScale * 0.25})
		// Bottom cap
		b.addTriFlat(grid[2][s], grid[2][sn], botPole,
			math3d.Vec2{X: u0, Y: uvScale * 0.25},
			math3d.Vec2{X: u1, Y: uvScale * 0.25},
			math3d.Vec2{X: (u0 + u1) * 0.5, Y: 0})
	}
}

// addCylinder appends a tapered cylinder between p0 and p1 with optional flat end caps.
func (b *mrwlBuilder) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, capped bool) {
	axis := mrwlSub(p1, p0)
	length := mrwlLen(axis)
	if length < 1e-5 || segs < 3 {
		return
	}
	dir := mrwlNormalize(axis)
	uAxis, vAxis := mrwlOrthonormalBasis(dir)

	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	norms := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radial := mrwlAdd(mrwlScale(uAxis, ca), mrwlScale(vAxis, sa))
		norms[i] = mrwlNormalize(radial)
		ring0[i] = mrwlAdd(p0, mrwlScale(radial, float32(r0)))
		ring1[i] = mrwlAdd(p1, mrwlScale(radial, float32(r1)))
	}

	vLen := float32(length)
	circ := float32(2 * math.Pi * math.Max(r0, r1))
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		u0 := float32(i) / float32(segs) * circ
		u1 := float32(i+1) / float32(segs) * circ
		a0 := b.addVert(ring0[i], norms[i], u0, 0)
		a1 := b.addVert(ring0[in], norms[in], u1, 0)
		b1 := b.addVert(ring1[in], norms[in], u1, vLen)
		b0 := b.addVert(ring1[i], norms[i], u0, vLen)
		b.idx = append(b.idx, a0, a1, b1, a0, b1, b0)
	}

	if capped {
		negDir := mrwlScale(dir, -1)
		c0 := b.addVert(p0, negDir, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			in := (i + 1) % segs
			ang0 := 2 * math.Pi * float64(i) / float64(segs)
			ang1 := 2 * math.Pi * float64(in) / float64(segs)
			vA := b.addVert(ring0[in], negDir, float32(0.5+0.5*math.Cos(ang1)), float32(0.5+0.5*math.Sin(ang1)))
			vB := b.addVert(ring0[i], negDir, float32(0.5+0.5*math.Cos(ang0)), float32(0.5+0.5*math.Sin(ang0)))
			b.idx = append(b.idx, c0, vA, vB)
		}
		c1 := b.addVert(p1, dir, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			in := (i + 1) % segs
			ang0 := 2 * math.Pi * float64(i) / float64(segs)
			ang1 := 2 * math.Pi * float64(in) / float64(segs)
			vA := b.addVert(ring1[i], dir, float32(0.5+0.5*math.Cos(ang0)), float32(0.5+0.5*math.Sin(ang0)))
			vB := b.addVert(ring1[in], dir, float32(0.5+0.5*math.Cos(ang1)), float32(0.5+0.5*math.Sin(ang1)))
			b.idx = append(b.idx, c1, vA, vB)
		}
	}
}

// addFlutedColumnDrum appends a classical carved fluted sandstone drum between p0 and p1.
func (b *mrwlBuilder) addFlutedColumnDrum(p0, p1 math3d.Vec3, radius float64, flutes int) {
	axis := mrwlSub(p1, p0)
	length := mrwlLen(axis)
	if length < 1e-4 || flutes < 4 {
		return
	}
	dir := mrwlNormalize(axis)
	uAxis, vAxis := mrwlOrthonormalBasis(dir)
	segs := flutes * 2

	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		r := radius
		if i%2 == 1 {
			r = radius * 0.91
		}
		radial := mrwlAdd(mrwlScale(uAxis, float32(math.Cos(ang))), mrwlScale(vAxis, float32(math.Sin(ang))))
		ring0[i] = mrwlAdd(p0, mrwlScale(radial, float32(r)))
		ring1[i] = mrwlAdd(p1, mrwlScale(radial, float32(r)))
	}
	vLen := float32(length)
	circ := float32(2 * math.Pi * radius)
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		u0 := float32(i) / float32(segs) * circ
		u1 := float32(i+1) / float32(segs) * circ
		b.addQuadFlat(ring0[i], ring0[in], ring1[in], ring1[i],
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: vLen}, math3d.Vec2{X: u0, Y: vLen})
	}
	// End caps
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		b.addTriFlat(p0, ring0[in], ring0[i],
			math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		b.addTriFlat(p1, ring1[i], ring1[in],
			math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
	}
}

// addBentTube sweeps a tapered tube along a polyline (used for bent rebar rods and gnarled vines).
func (b *mrwlBuilder) addBentTube(pts []math3d.Vec3, rStart, rEnd float64, segs int) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	n := len(pts)
	rings := make([][]math3d.Vec3, n)
	norms := make([][]math3d.Vec3, n)
	vDist := make([]float32, n)

	var prevU math3d.Vec3
	for i := 0; i < n; i++ {
		var tangent math3d.Vec3
		switch i {
		case 0:
			tangent = mrwlSub(pts[1], pts[0])
		case n - 1:
			tangent = mrwlSub(pts[n-1], pts[n-2])
		default:
			t1 := mrwlNormalize(mrwlSub(pts[i], pts[i-1]))
			t2 := mrwlNormalize(mrwlSub(pts[i+1], pts[i]))
			tangent = mrwlAdd(t1, t2)
			if mrwlLen(tangent) < 1e-5 {
				tangent = t2
			}
		}
		dir := mrwlNormalize(tangent)
		var uAxis, vAxis math3d.Vec3
		if i == 0 {
			uAxis, vAxis = mrwlOrthonormalBasis(dir)
		} else {
			// Parallel transport to prevent twist artifacts.
			proj := mrwlSub(prevU, mrwlScale(dir, mrwlDot(prevU, dir)))
			if mrwlLen(proj) < 1e-5 {
				uAxis, vAxis = mrwlOrthonormalBasis(dir)
			} else {
				uAxis = mrwlNormalize(proj)
				vAxis = mrwlNormalize(mrwlCross(dir, uAxis))
			}
		}
		prevU = uAxis
		if i > 0 {
			vDist[i] = vDist[i-1] + float32(mrwlLen(mrwlSub(pts[i], pts[i-1])))
		}
		t := float64(i) / float64(n-1)
		rad := rStart*(1-t) + rEnd*t
		rings[i] = make([]math3d.Vec3, segs)
		norms[i] = make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			radial := mrwlAdd(mrwlScale(uAxis, float32(math.Cos(ang))), mrwlScale(vAxis, float32(math.Sin(ang))))
			norms[i][s] = mrwlNormalize(radial)
			rings[i][s] = mrwlAdd(pts[i], mrwlScale(radial, float32(rad)))
		}
	}

	circ := float32(2 * math.Pi * math.Max(rStart, rEnd))
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			u0 := float32(s) / float32(segs) * circ
			u1 := float32(s+1) / float32(segs) * circ
			a0 := b.addVert(rings[i][s], norms[i][s], u0, vDist[i])
			a1 := b.addVert(rings[i][sn], norms[i][sn], u1, vDist[i])
			b1 := b.addVert(rings[i+1][sn], norms[i+1][sn], u1, vDist[i+1])
			b0 := b.addVert(rings[i+1][s], norms[i+1][s], u0, vDist[i+1])
			b.idx = append(b.idx, a0, a1, b1, a0, b1, b0)
		}
	}
	// Cap start and end
	startDir := mrwlScale(mrwlNormalize(mrwlSub(pts[1], pts[0])), -1)
	cStart := b.addVert(pts[0], startDir, 0.5, 0.5)
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		vA := b.addVert(rings[0][sn], startDir, 1, 0.5)
		vB := b.addVert(rings[0][s], startDir, 0.5, 1)
		b.idx = append(b.idx, cStart, vA, vB)
	}
	endDir := mrwlNormalize(mrwlSub(pts[n-1], pts[n-2]))
	cEnd := b.addVert(pts[n-1], endDir, 0.5, 0.5)
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		vA := b.addVert(rings[n-1][s], endDir, 1, 0.5)
		vB := b.addVert(rings[n-1][sn], endDir, 0.5, 1)
		b.idx = append(b.idx, cEnd, vA, vB)
	}
}

// addMossCluster appends organic overlapping moss pads and ivy leaves near (cx, cy, cz).
func (b *mrwlBuilder) addMossCluster(cx, cy, cz, spreadX, spreadY, spreadZ float64, count int, rng *rand.Rand) {
	for i := 0; i < count; i++ {
		ox := (rng.Float64()*2 - 1) * spreadX * 0.5
		oy := (rng.Float64()*2 - 1) * spreadY * 0.5
		oz := (rng.Float64()*2 - 1) * spreadZ * 0.5
		sx := 0.12 + rng.Float64()*0.20
		sy := 0.06 + rng.Float64()*0.10
		sz := 0.08 + rng.Float64()*0.14
		rx := (rng.Float64()*2 - 1) * 0.35
		ry := (rng.Float64()*2 - 1) * 0.6
		rz := (rng.Float64()*2 - 1) * 0.35
		b.addChippedBlock(cx+ox, cy+oy, cz+oz, sx, sy, sz, rx, ry, rz, 0.65, rng)
	}
}

func mrwlPalette() map[string]mrwlMatSpec {
	return map[string]mrwlMatSpec{
		"stone": {
			name:      "weathered_ashlar_stone",
			color:     math3d.Vec4{X: 0.54, Y: 0.52, Z: 0.48, W: 1},
			roughness: 0.86,
			metallic:  0.02,
		},
		"rubble": {
			name:      "dark_rubble",
			color:     math3d.Vec4{X: 0.33, Y: 0.32, Z: 0.30, W: 1},
			roughness: 0.93,
			metallic:  0.02,
		},
		"brick": {
			name:      "red_brick",
			color:     math3d.Vec4{X: 0.56, Y: 0.24, Z: 0.17, W: 1},
			roughness: 0.84,
			metallic:  0.02,
		},
		"concrete": {
			name:      "shattered_concrete",
			color:     math3d.Vec4{X: 0.60, Y: 0.60, Z: 0.58, W: 1},
			roughness: 0.88,
			metallic:  0.02,
		},
		"plaster": {
			name:      "chipped_plaster",
			color:     math3d.Vec4{X: 0.76, Y: 0.73, Z: 0.67, W: 1},
			roughness: 0.90,
			metallic:  0.01,
		},
		"rebar": {
			name:      "rusted_rebar_steel",
			color:     math3d.Vec4{X: 0.36, Y: 0.19, Z: 0.11, W: 1},
			roughness: 0.68,
			metallic:  0.62,
		},
		"sandstone": {
			name:      "carved_sandstone",
			color:     math3d.Vec4{X: 0.68, Y: 0.57, Z: 0.41, W: 1},
			roughness: 0.85,
			metallic:  0.02,
		},
		"moss": {
			name:      "mossy_ivy_foliage",
			color:     math3d.Vec4{X: 0.22, Y: 0.36, Z: 0.16, W: 1},
			roughness: 0.82,
			metallic:  0.01,
		},
	}
}

func mrwlBuild(opts mrwlOptions) (*scenemodel.Built, mrwlReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))
	pal := mrwlPalette()

	slotOrder := []string{"stone", "sandstone", "concrete", "brick", "plaster", "rubble", "rebar", "moss"}
	builders := make(map[string]*mrwlBuilder, len(slotOrder))
	for _, k := range slotOrder {
		builders[k] = mrwlNewBuilder()
	}

	switch opts.Style {
	case "castle":
		mrwlBuildCastle(opts, builders, rng)
	case "concrete":
		mrwlBuildConcrete(opts, builders, rng)
	case "temple":
		mrwlBuildTemple(opts, builders, rng)
	default:
		return nil, mrwlReport{}, fmt.Errorf("gen mesh ruinedwall: unsupported style %q", opts.Style)
	}

	// Ground entire assembly so minY == 0.
	minY := math.Inf(1)
	for _, k := range slotOrder {
		b := builders[k]
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, k := range slotOrder {
			b := builders[k]
			for i := range b.pos {
				b.pos[i].Y += shift
			}
		}
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
	)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, k := range slotOrder {
		b := builders[k]
		if b.empty() {
			continue
		}
		spec := pal[k]
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: b.pos,
			Normals:   b.nrm,
			UVs:       b.uv,
			Indices:   b.idx,
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      spec.name,
				BaseColor: spec.color,
				Roughness: float32(spec.roughness),
				Metallic:  float32(spec.metallic),
			},
		})
		matNames = append(matNames, spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mrwlCleanZero(bMin[axis])
		bMax[axis] = mrwlCleanZero(bMax[axis])
	}

	nodeName := "ruined_wall_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mrwlReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mrwlReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Damage:    opts.Damage,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// mrwlBuildCastle constructs a crumbling medieval ashlar stone fortress wall section with
// stepped-down broken upper courses, a breached arched window opening, protruding weathered
// stone blocks, scattered rubble boulders along the base, and creeping moss/ivy patches.
func mrwlBuildCastle(opts mrwlOptions, b map[string]*mrwlBuilder, rng *rand.Rand) {
	stone := b["stone"]
	rubble := b["rubble"]
	moss := b["moss"]

	w, d, h, dmg := opts.Width, opts.Depth, opts.Height, opts.Damage
	halfW := w * 0.5

	// Breach center biased right-of-center so left flank carries the arched window.
	breachX := halfW * (0.20 + (rng.Float64()*2-1)*0.12)
	breachHalfW := w * (0.14 + 0.28*dmg)

	// Window opening on left flank.
	winX := -halfW * 0.42
	winHalfW := math.Min(w*0.13, 0.55)
	winSillY := h * 0.34
	winSpringY := h * 0.58
	winArchR := winHalfW

	// Foundation plinth along full width (broken slightly in severe damage).
	plinthH := math.Min(0.42, h*0.14)
	plinthBlocks := int(math.Max(4, math.Round(w/0.75)))
	pbW := w / float64(plinthBlocks)
	for i := 0; i < plinthBlocks; i++ {
		bx := -halfW + (float64(i)+0.5)*pbW
		bh := plinthH * (0.94 + rng.Float64()*0.10)
		bd := d * (1.16 + rng.Float64()*0.06)
		stone.addChippedBlock(bx, bh*0.5, 0, pbW*0.97, bh, bd, 0, (rng.Float64()*2-1)*0.02, 0, 0.35, rng)
	}

	// Left flank buttress pier.
	buttW := math.Min(d*0.95, w*0.12)
	buttH := h * (0.86 - dmg*0.24)
	buttX := -halfW + buttW*0.55
	buttSteps := 3
	for s := 0; s < buttSteps; s++ {
		frac := float64(s) / float64(buttSteps)
		segH := buttH / float64(buttSteps)
		segD := d * (1.42 - frac*0.18)
		stone.addChippedBlock(buttX, plinthH+segH*(float64(s)+0.5), d*0.12*(1-frac),
			buttW*(1.0-frac*0.08), segH*0.97, segD, 0, 0, 0, 0.4, rng)
	}

	// Height profile function for jagged stepped-down upper courses.
	profileTop := func(x float64) float64 {
		// Distance from breach center
		dx := math.Abs(x - breachX)
		// Base intact height tapers slightly with high damage
		baseTop := h * (1.0 - 0.08*dmg)
		if dmg <= 0.01 {
			return baseTop
		}
		if dx < breachHalfW {
			t := 1.0 - dx/breachHalfW // 1 at center, 0 at edge
			drop := h * (0.25 + 0.62*dmg) * (t*t*0.65 + t*0.35)
			return math.Max(plinthH+0.12, baseTop-drop)
		}
		// Secondary crumbling toward far right edge
		if x > breachX {
			edgeT := (x - breachX) / math.Max(0.5, halfW-breachX)
			return math.Max(plinthH+0.35, baseTop*(1.0-dmg*0.28*edgeT))
		}
		return baseTop
	}

	// Ashlar stone courses above plinth.
	courseH := math.Max(0.26, math.Min(0.42, (h-plinthH)/8.0))
	numCourses := int(math.Ceil((h - plinthH) / courseH))
	for c := 0; c < numCourses; c++ {
		y0 := plinthH + float64(c)*courseH
		yMid := y0 + courseH*0.5
		if y0 >= h {
			break
		}
		stagger := 0.0
		if c%2 == 1 {
			stagger = 0.34
		}
		x := -halfW - stagger
		for x < halfW {
			bw := 0.56 + rng.Float64()*0.36
			x0 := math.Max(-halfW, x)
			x1 := math.Min(halfW, x+bw)
			x += bw
			if x1-x0 < 0.16 {
				continue
			}
			cx := (x0 + x1) * 0.5
			curW := x1 - x0

			// Check jagged stepped-down top profile with per-block jitter.
			topLimit := profileTop(cx) + (rng.Float64()*2-1)*courseH*0.38*dmg
			if y0 >= topLimit {
				continue
			}

			// Carve breached arched window opening on left flank.
			inWinX := math.Abs(cx-winX) < winHalfW*0.92
			if inWinX && yMid > winSillY && yMid < winSpringY {
				continue
			}
			if yMid >= winSpringY && yMid < winSpringY+winArchR {
				dy := yMid - winSpringY
				dx := cx - winX
				if dx*dx+dy*dy < (winArchR*0.92)*(winArchR*0.92) {
					continue
				}
			}

			// Determine if this block sits near the fracture top edge.
			isTopEdge := (y0 + courseH*1.15) >= topLimit
			blockH := courseH * 0.94
			blockD := d * (0.94 + rng.Float64()*0.10)
			protrudeZ := 0.0
			rotX, rotY, rotZ := 0.0, 0.0, 0.0
			if isTopEdge && dmg > 0.1 {
				// Protruding weathered stone blocks along the broken top courses.
				protrudeZ = (rng.Float64()*2 - 1) * d * 0.16 * dmg
				rotX = (rng.Float64()*2 - 1) * 0.09 * dmg
				rotY = (rng.Float64()*2 - 1) * 0.08 * dmg
				rotZ = (rng.Float64()*2 - 1) * 0.11 * dmg
				if rng.Float64() < 0.35*dmg {
					// Exposed dark rubble core block instead of dressed ashlar.
					rubble.addChippedBlock(cx, yMid, protrudeZ*0.5, curW*0.86, blockH*0.82, blockD*0.82,
						rotX, rotY, rotZ, 0.75, rng)
					continue
				}
			}

			stone.addChippedBlock(cx, yMid, protrudeZ, curW*0.96, blockH, blockD,
				rotX, rotY, rotZ, 0.38+0.35*dmg, rng)

			// Add moss cushion on flat broken top edges.
			if isTopEdge && rng.Float64() < 0.42 {
				moss.addMossCluster(cx, yMid+blockH*0.52, protrudeZ, curW*0.75, 0.06, blockD*0.65, 3, rng)
			}
		}
	}

	// Stone sill and voussoir arch ring around the breached arched window.
	if profileTop(winX) > winSillY+0.25 {
		stone.addChippedBlock(winX, winSillY-0.06, 0, winHalfW*2.25, 0.14, d*1.16, 0, 0, 0, 0.35, rng)
		moss.addMossCluster(winX-winHalfW*0.35, winSillY+0.03, d*0.38, winHalfW*0.7, 0.05, 0.14, 3, rng)

		const voussoirs = 9
		for i := 0; i < voussoirs; i++ {
			t := (float64(i) + 0.5) / float64(voussoirs)
			ang := math.Pi * t
			// Omit 1-2 right-side voussoirs at high damage to make the arch visibly breached.
			if dmg > 0.5 && i >= voussoirs-2 && rng.Float64() < dmg {
				continue
			}
			vx := winX + math.Cos(ang)*(winArchR+0.09)
			vy := winSpringY + math.Sin(ang)*(winArchR+0.09)
			if vy > profileTop(vx)+0.18 {
				continue
			}
			stone.addChippedBlock(vx, vy, 0, 0.22, 0.18, d*1.08, 0, 0, ang-math.Pi*0.5, 0.35, rng)
		}
	}

	// Battlement merlons on surviving intact parapet (when low/moderate damage).
	if dmg < 0.65 {
		merlonW := 0.65
		merlonH := 0.55
		step := 1.25
		for mx := -halfW + 0.45; mx <= halfW-0.45; mx += step {
			if profileTop(mx) >= h*0.88 {
				stone.addChippedBlock(mx, h+merlonH*0.45, 0, merlonW, merlonH, d*0.92,
					0, 0, (rng.Float64()*2-1)*0.03*dmg, 0.35, rng)
			}
		}
	}

	// Scattered rubble boulders piled along the base (heaviest beneath the breach).
	rubbleCount := int(10 + math.Round(28*dmg))
	for i := 0; i < rubbleCount; i++ {
		var rxPos float64
		if rng.Float64() < 0.65 {
			// Concentrated near breach
			rxPos = breachX + (rng.Float64()*2-1)*(breachHalfW*1.15)
		} else {
			rxPos = (rng.Float64()*2 - 1) * halfW * 0.95
		}
		rxPos = math.Max(-halfW*1.05, math.Min(halfW*1.05, rxPos))
		side := 1.0
		if rng.Float64() < 0.5 {
			side = -1.0
		}
		rzPos := side * (d*0.52 + rng.Float64()*(0.45+0.75*dmg))
		rSize := 0.12 + rng.Float64()*(0.24+0.12*dmg)
		if rng.Float64() < 0.35 {
			// Fallen dressed ashlar block
			stone.addChippedBlock(rxPos, rSize*0.55, rzPos,
				rSize*1.7, rSize*1.0, rSize*1.15,
				(rng.Float64()*2-1)*0.35, rng.Float64()*math.Pi, (rng.Float64()*2-1)*0.25, 0.5, rng)
		} else {
			rubble.addRubbleRock(rxPos, 0, rzPos, rSize*1.15, rSize*0.75, rSize, rng)
		}
	}

	// Creeping ivy vines climbing the front face near the buttress and breach edge.
	ivyStems := 2 + int(math.Round(dmg*2))
	for s := 0; s < ivyStems; s++ {
		startX := -halfW*0.72 + float64(s)*w*0.24 + (rng.Float64()*2-1)*0.25
		topY := math.Min(profileTop(startX)*0.85, h*0.8)
		if topY < plinthH+0.4 {
			continue
		}
		var pts []math3d.Vec3
		const segs = 7
		for k := 0; k <= segs; k++ {
			t := float64(k) / float64(segs)
			px := startX + math.Sin(t*5.0+float64(s))*0.22
			py := plinthH*0.5 + t*(topY-plinthH*0.5)
			pz := d*0.53 + math.Sin(t*3.1)*0.03
			pts = append(pts, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			if k > 0 && k%2 == 0 {
				moss.addMossCluster(px, py, pz+0.03, 0.34, 0.28, 0.08, 4, rng)
			}
		}
		moss.addBentTube(pts, 0.032, 0.014, 6)
	}
}

// mrwlBuildConcrete constructs a war-torn urban reinforced-concrete and red-brick wall
// section with a blasted ragged gap, exposed bent rusted steel rebar rods jutting from
// the fracture, chipped plaster patches, and shattered concrete/brick rubble chunks.
func mrwlBuildConcrete(opts mrwlOptions, b map[string]*mrwlBuilder, rng *rand.Rand) {
	conc := b["concrete"]
	brick := b["brick"]
	plaster := b["plaster"]
	rebar := b["rebar"]
	rubble := b["rubble"]

	w, d, h, dmg := opts.Width, opts.Depth, opts.Height, opts.Damage
	halfW := w * 0.5

	// Concrete base curb / footing.
	curbH := math.Min(0.32, h*0.11)
	conc.addChippedBlock(0, curbH*0.5, 0, w, curbH, d*1.12, 0, 0, 0, 0.25, rng)

	// Left and right reinforced-concrete end columns.
	colW := math.Min(0.46, w*0.10)
	colLeftH := h * (1.0 - 0.14*dmg)
	colRightH := h * (1.0 - 0.34*dmg)
	conc.addChippedBlock(-halfW+colW*0.5, curbH+(colLeftH-curbH)*0.5, 0, colW, colLeftH-curbH, d*1.14, 0, 0, 0, 0.3, rng)
	conc.addChippedBlock(halfW-colW*0.5, curbH+(colRightH-curbH)*0.5, 0, colW, colRightH-curbH, d*1.14, 0, 0, 0, 0.4, rng)

	// Blast center and elliptical ragged breach radius.
	blastX := halfW * (0.06 + (rng.Float64()*2-1)*0.16)
	blastY := curbH + (h-curbH)*(0.56-0.14*dmg)
	blastRX := w * (0.12 + 0.30*dmg)
	blastRY := h * (0.16 + 0.38*dmg)

	inBlast := func(x, y float64) bool {
		if dmg <= 0.02 {
			return false
		}
		// Angular jaggedness around blast crater.
		ang := math.Atan2(y-blastY, x-blastX)
		jag := 1.0 + 0.22*math.Sin(ang*5.0+float64(opts.Seed)) + 0.14*math.Cos(ang*8.0)
		nx := (x - blastX) / (blastRX * jag)
		ny := (y - blastY) / (blastRY * jag)
		// Open out through the top once damage is moderate-to-high.
		if dmg > 0.35 && y > blastY && math.Abs(x-blastX) < blastRX*0.82*jag {
			return true
		}
		return nx*nx+ny*ny < 1.0
	}

	// Concrete lower dado + upper beam zone, with red-brick infill courses in the core.
	innerLeft := -halfW + colW
	innerRight := halfW - colW
	beamH := math.Min(0.36, h*0.12)
	brickTopY := h - beamH

	// Red-brick running-bond courses.
	brickH := math.Max(0.16, math.Min(0.24, (brickTopY-curbH)/12.0))
	brickRows := int(math.Ceil((brickTopY - curbH) / brickH))
	var fracturePts []math3d.Vec3

	for r := 0; r < brickRows; r++ {
		y0 := curbH + float64(r)*brickH
		yMid := y0 + brickH*0.5
		if y0 >= brickTopY {
			break
		}
		stagger := 0.0
		if r%2 == 1 {
			stagger = 0.20
		}
		x := innerLeft - stagger
		for x < innerRight {
			bw := 0.38 + rng.Float64()*0.10
			x0 := math.Max(innerLeft, x)
			x1 := math.Min(innerRight, x+bw)
			x += bw
			if x1-x0 < 0.10 {
				continue
			}
			cx := (x0 + x1) * 0.5
			curW := x1 - x0
			if inBlast(cx, yMid) {
				continue
			}

			// Detect if adjacent to the blast gap to record fracture edge for rebar & chipped brick.
			nearGap := dmg > 0.05 && (inBlast(cx+curW*1.1, yMid) || inBlast(cx-curW*1.1, yMid) || inBlast(cx, yMid+brickH*1.3))
			if nearGap && rng.Float64() < 0.28 {
				fracturePts = append(fracturePts, math3d.Vec3{X: float32(cx), Y: float32(yMid), Z: 0})
			}

			// Alternate structural concrete band mid-wall with red brick.
			if r == brickRows/2 {
				conc.addChippedBlock(cx, yMid, 0, curW*0.98, brickH*0.98, d*0.98, 0, 0, 0, 0.35, rng)
			} else {
				brick.addChippedBlock(cx, yMid, 0, curW*0.95, brickH*0.92, d*0.86,
					0, 0, (rng.Float64()*2-1)*0.03*dmg, 0.35, rng)
			}

			// Chipped plaster patches clinging to intact wall faces away from the raw fracture edge.
			if !nearGap && rng.Float64() < 0.32 {
				side := 1.0
				if rng.Float64() < 0.5 {
					side = -1.0
				}
				plaster.addChippedBlock(cx, yMid, side*(d*0.46), curW*0.92, brickH*0.88, 0.055,
					0, 0, 0, 0.45, rng)
			}
		}
	}

	// Upper reinforced-concrete coping / lintel beam (broken across the blast gap).
	beamSegs := int(math.Max(6, math.Round(w/0.55)))
	segW := w / float64(beamSegs)
	for i := 0; i < beamSegs; i++ {
		bx := -halfW + (float64(i)+0.5)*segW
		by := h - beamH*0.5
		if inBlast(bx, by) {
			continue
		}
		tiltZ := 0.0
		if inBlast(bx+segW, by) {
			tiltZ = -0.08 * dmg
			fracturePts = append(fracturePts, math3d.Vec3{X: float32(bx + segW*0.45), Y: float32(by), Z: 0})
		} else if inBlast(bx-segW, by) {
			tiltZ = 0.08 * dmg
			fracturePts = append(fracturePts, math3d.Vec3{X: float32(bx - segW*0.45), Y: float32(by), Z: 0})
		}
		conc.addChippedBlock(bx, by, 0, segW*0.97, beamH, d*1.08, 0, 0, tiltZ, 0.42, rng)
	}

	// Exposed bent rusted steel rebar rods jutting from fracture edges and shattered column tops.
	if dmg > 0.03 {
		// Rebar jutting vertically from top of right shattered column.
		colRebarCount := 3 + int(math.Round(dmg*2))
		for i := 0; i < colRebarCount; i++ {
			ox := halfW - colW*0.5 + (rng.Float64()*2-1)*colW*0.28
			oz := (rng.Float64()*2 - 1) * d * 0.26
			yBase := colRightH - 0.12
			rodLen := 0.35 + rng.Float64()*0.45*dmg
			bendX := (rng.Float64()*2 - 1) * 0.22
			bendZ := (rng.Float64()*2 - 1) * 0.22
			pts := []math3d.Vec3{
				{X: float32(ox), Y: float32(yBase), Z: float32(oz)},
				{X: float32(ox + bendX*0.3), Y: float32(yBase + rodLen*0.55), Z: float32(oz + bendZ*0.3)},
				{X: float32(ox + bendX), Y: float32(yBase + rodLen), Z: float32(oz + bendZ)},
			}
			rebar.addBentTube(pts, 0.018, 0.015, 6)
		}

		// Rebar jutting horizontally/diagonally into the blast breach from fracture points.
		maxRods := 6 + int(math.Round(dmg*10))
		if len(fracturePts) == 0 {
			fracturePts = append(fracturePts,
				math3d.Vec3{X: float32(blastX - blastRX*0.7), Y: float32(blastY), Z: 0},
				math3d.Vec3{X: float32(blastX + blastRX*0.7), Y: float32(blastY), Z: 0},
			)
		}
		for i := 0; i < maxRods; i++ {
			anchor := fracturePts[i%len(fracturePts)]
			dirX := 1.0
			if float64(anchor.X) > blastX {
				dirX = -1.0
			}
			rodLen := 0.32 + rng.Float64()*0.52*dmg
			az := (rng.Float64()*2 - 1) * d * 0.28
			bendY := (rng.Float64()*2 - 1) * 0.24
			bendZ := (rng.Float64()*2 - 1) * 0.20
			pts := []math3d.Vec3{
				{X: anchor.X, Y: anchor.Y, Z: float32(az)},
				{X: anchor.X + float32(dirX*rodLen*0.48), Y: anchor.Y + float32(bendY*0.35), Z: float32(az + bendZ*0.35)},
				{X: anchor.X + float32(dirX*rodLen), Y: anchor.Y + float32(bendY), Z: float32(az + bendZ)},
			}
			rebar.addBentTube(pts, 0.017, 0.014, 6)
		}
	}

	// Concrete rubble slabs, broken brick chunks, and dark debris piled along the base.
	debrisCount := int(12 + math.Round(30*dmg))
	for i := 0; i < debrisCount; i++ {
		dx := blastX + (rng.Float64()*2-1)*(blastRX*1.35)
		dx = math.Max(-halfW*1.05, math.Min(halfW*1.05, dx))
		side := 1.0
		if rng.Float64() < 0.5 {
			side = -1.0
		}
		dz := side * (d*0.56 + rng.Float64()*(0.45+0.85*dmg))
		roll := rng.Float64()
		switch {
		case roll < 0.32:
			// Shattered concrete slab chunk
			sx := 0.28 + rng.Float64()*0.42
			sy := 0.12 + rng.Float64()*0.18
			sz := 0.22 + rng.Float64()*0.32
			conc.addChippedBlock(dx, sy*0.55, dz, sx, sy, sz,
				(rng.Float64()*2-1)*0.32, rng.Float64()*math.Pi, (rng.Float64()*2-1)*0.28, 0.6, rng)
		case roll < 0.62:
			// Broken red brick chunk
			brick.addChippedBlock(dx, 0.08, dz, 0.24, 0.11, 0.14,
				(rng.Float64()*2-1)*0.4, rng.Float64()*math.Pi, (rng.Float64()*2-1)*0.3, 0.45, rng)
		default:
			// Dark mortar/rubble mound
			rs := 0.10 + rng.Float64()*0.22
			rubble.addRubbleRock(dx, 0, dz, rs*1.2, rs*0.7, rs, rng)
		}
	}
}

// mrwlBuildTemple constructs an ancient overgrown carved sandstone sanctuary wall ruin with
// broken frieze cornice, cracked relief pilasters, a fallen fluted column drum, scattered
// stone rubble, and gnarled moss/vine tendrils.
func mrwlBuildTemple(opts mrwlOptions, b map[string]*mrwlBuilder, rng *rand.Rand) {
	sand := b["sandstone"]
	rubble := b["rubble"]
	moss := b["moss"]

	w, d, h, dmg := opts.Width, opts.Depth, opts.Height, opts.Damage
	halfW := w * 0.5

	// Two-tier carved sandstone stylobate plinth.
	step1H := math.Min(0.24, h*0.08)
	step2H := math.Min(0.20, h*0.06)
	plinthTop := step1H + step2H
	sand.addChippedBlock(0, step1H*0.5, 0, w*1.02, step1H, d*1.32, 0, 0, 0, 0.25, rng)
	sand.addChippedBlock(0, step1H+step2H*0.5, 0, w*0.99, step2H, d*1.16, 0, 0, 0, 0.28, rng)

	// Ruin top profile: temple wall survives higher on left, steps down dramatically toward right.
	breachX := halfW * (0.32 + (rng.Float64()*2-1)*0.10)
	friezeH := math.Min(0.42, h*0.13)
	wallTopMax := h - friezeH

	profileTop := func(x float64) float64 {
		if dmg <= 0.01 {
			return wallTopMax
		}
		// Smooth diagonal collapse from left sanctuary flank down toward right breach.
		norm := (x + halfW) / w // 0 at left, 1 at right
		drop := 0.0
		if norm > 0.35-0.15*dmg {
			t := (norm - (0.35 - 0.15*dmg)) / math.Max(0.2, 1.0-(0.35-0.15*dmg))
			drop = wallTopMax * (0.25 + 0.62*dmg) * math.Pow(t, 1.35)
		}
		// Local notch near breachX
		dx := math.Abs(x - breachX)
		if dx < w*0.20 {
			nt := 1.0 - dx/(w*0.20)
			drop += wallTopMax * 0.22 * dmg * nt * nt
		}
		return math.Max(plinthTop+0.25, wallTopMax-drop)
	}

	// Dressed sandstone masonry courses.
	courseH := math.Max(0.30, math.Min(0.46, (wallTopMax-plinthTop)/7.0))
	numCourses := int(math.Ceil((wallTopMax - plinthTop) / courseH))
	for c := 0; c < numCourses; c++ {
		y0 := plinthTop + float64(c)*courseH
		yMid := y0 + courseH*0.5
		if y0 >= wallTopMax {
			break
		}
		stagger := 0.0
		if c%2 == 1 {
			stagger = 0.42
		}
		x := -halfW - stagger
		for x < halfW {
			bw := 0.72 + rng.Float64()*0.36
			x0 := math.Max(-halfW, x)
			x1 := math.Min(halfW, x+bw)
			x += bw
			if x1-x0 < 0.18 {
				continue
			}
			cx := (x0 + x1) * 0.5
			curW := x1 - x0
			lim := profileTop(cx) + (rng.Float64()*2-1)*courseH*0.32*dmg
			if y0 >= lim {
				continue
			}
			isTop := (y0 + courseH*1.1) >= lim
			rotZ := 0.0
			if isTop && dmg > 0.1 {
				rotZ = (rng.Float64()*2 - 1) * 0.07 * dmg
			}
			sand.addChippedBlock(cx, yMid, 0, curW*0.97, courseH*0.95, d*0.96,
				0, 0, rotZ, 0.30+0.25*dmg, rng)
			if isTop && rng.Float64() < 0.48 {
				moss.addMossCluster(cx, yMid+courseH*0.48, 0, curW*0.75, 0.07, d*0.75, 3, rng)
			}
		}
	}

	// Cracked relief pilasters spaced across the front & back faces.
	pilasterCount := int(math.Max(2, math.Round(w/1.9)))
	for p := 0; p < pilasterCount; p++ {
		t := 0.08 + 0.84*float64(p)/math.Max(1, float64(pilasterCount-1))
		px := -halfW + t*w
		pTop := math.Min(wallTopMax, profileTop(px)+0.15)
		pH := pTop - plinthTop
		if pH < 0.45 {
			continue
		}
		pilW := math.Min(0.40, w*0.075)
		pilD := d * 1.24

		// Molded base
		sand.addChippedBlock(px, plinthTop+0.11, 0, pilW*1.22, 0.22, pilD*1.08, 0, 0, 0, 0.25, rng)

		// Cracked stacked shaft segments with slight lateral offset/tilt on upper drums.
		segs := 4
		segH := (pH - 0.22) / float64(segs)
		for s := 0; s < segs; s++ {
			sy := plinthTop + 0.22 + (float64(s)+0.5)*segH
			crackShift := 0.0
			crackTilt := 0.0
			if s >= 2 && dmg > 0.2 {
				crackShift = (rng.Float64()*2 - 1) * 0.04 * dmg
				crackTilt = (rng.Float64()*2 - 1) * 0.05 * dmg
			}
			sand.addChippedBlock(px+crackShift, sy, 0, pilW, segH*0.94, pilD,
				0, 0, crackTilt, 0.35, rng)
		}

		// Carved capital if pilaster reaches near intact height.
		if pTop >= wallTopMax*0.85 {
			sand.addChippedBlock(px, pTop-0.08, 0, pilW*1.32, 0.18, pilD*1.12, 0, 0, 0, 0.28, rng)
		}
	}

	// Broken frieze cornice & dentil molding along the surviving upper wall.
	corniceSegs := int(math.Max(5, math.Round(w/0.68)))
	cSegW := w / float64(corniceSegs)
	for i := 0; i < corniceSegs; i++ {
		cx := -halfW + (float64(i)+0.5)*cSegW
		if profileTop(cx) < wallTopMax*0.86 {
			continue
		}
		// Frieze band
		sand.addChippedBlock(cx, wallTopMax+friezeH*0.28, 0, cSegW*0.97, friezeH*0.52, d*1.16, 0, 0, 0, 0.3, rng)
		// Overhanging cornice cap
		sand.addChippedBlock(cx, wallTopMax+friezeH*0.76, 0, cSegW*0.99, friezeH*0.44, d*1.38, 0, 0, 0, 0.34, rng)
		// Dentil blocks under front cornice overhang
		for k := -1; k <= 1; k += 2 {
			sand.addBox(cx+float64(k)*cSegW*0.24, wallTopMax+friezeH*0.46, d*0.60, 0.10, 0.09, 0.10, 0, 0, 0)
		}
		if rng.Float64() < 0.55 {
			moss.addMossCluster(cx, wallTopMax+friezeH+0.02, 0, cSegW*0.8, 0.06, d*1.1, 3, rng)
		}
	}

	// Fallen fluted column drum resting canted in front of the ruin.
	drumR := math.Min(0.36, math.Max(0.22, d*0.44))
	drumLen := math.Min(0.95, w*0.18)
	drumX := breachX - 0.15
	drumZ := d*0.72 + drumR + 0.18
	yaw := 0.35 + (rng.Float64()*2-1)*0.45
	dx := math.Cos(yaw) * drumLen * 0.5
	dz := math.Sin(yaw) * drumLen * 0.5
	p0 := math3d.Vec3{X: float32(drumX - dx), Y: float32(drumR * 0.94), Z: float32(drumZ - dz)}
	p1 := math3d.Vec3{X: float32(drumX + dx), Y: float32(drumR*0.94 + 0.08*dmg), Z: float32(drumZ + dz)}
	sand.addFlutedColumnDrum(p0, p1, drumR, 12)
	moss.addMossCluster(drumX, drumR*1.85, drumZ, drumLen*0.55, 0.07, drumR*0.8, 4, rng)

	// Second smaller broken column drum on the opposite side when damage is notable.
	if dmg >= 0.3 {
		d2R := drumR * 0.85
		d2Len := drumLen * 0.65
		d2X := -halfW*0.35 + (rng.Float64()*2-1)*0.3
		d2Z := -(d*0.72 + d2R + 0.15)
		q0 := math3d.Vec3{X: float32(d2X), Y: float32(d2R * 0.92), Z: float32(d2Z - d2Len*0.4)}
		q1 := math3d.Vec3{X: float32(d2X + d2Len*0.35), Y: float32(d2R*0.92 + 0.06), Z: float32(d2Z + d2Len*0.45)}
		sand.addFlutedColumnDrum(q0, q1, d2R, 10)
	}

	// Fallen carved cornice block & weathered sandstone rubble at base.
	rubbleCount := int(10 + math.Round(24*dmg))
	for i := 0; i < rubbleCount; i++ {
		rx := (rng.Float64()*2 - 1) * halfW * 1.02
		side := 1.0
		if rng.Float64() < 0.5 {
			side = -1.0
		}
		rz := side * (d*0.64 + rng.Float64()*(0.40+0.72*dmg))
		rs := 0.12 + rng.Float64()*0.22
		if rng.Float64() < 0.42 {
			sand.addChippedBlock(rx, rs*0.55, rz, rs*1.8, rs*0.95, rs*1.15,
				(rng.Float64()*2-1)*0.3, rng.Float64()*math.Pi, (rng.Float64()*2-1)*0.25, 0.48, rng)
		} else {
			rubble.addRubbleRock(rx, 0, rz, rs*1.15, rs*0.7, rs, rng)
		}
	}

	// Gnarled jungle vine tendrils snaking up the sanctuary wall and draping over the breach.
	vineCount := 3 + int(math.Round(dmg*2))
	for v := 0; v < vineCount; v++ {
		baseX := -halfW*0.75 + float64(v)*(w*0.32) + (rng.Float64()*2-1)*0.25
		baseX = math.Max(-halfW*0.9, math.Min(halfW*0.9, baseX))
		topY := math.Min(h*0.95, profileTop(baseX)+friezeH*0.6)
		side := 1.0
		if v%2 == 1 {
			side = -1.0
		}
		var pts []math3d.Vec3
		const steps = 9
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			vx := baseX + math.Sin(t*6.5+float64(v)*1.7)*0.32
			vy := 0.08 + t*(topY-0.08)
			vz := side * (d*0.58 + 0.05*math.Sin(t*4.0))
			if s == steps {
				// Drape over top edge
				vz = 0
			}
			pts = append(pts, math3d.Vec3{X: float32(vx), Y: float32(vy), Z: float32(vz)})
			if s > 1 && s%2 == 0 {
				moss.addMossCluster(vx, vy, vz+side*0.04, 0.30, 0.24, 0.10, 3, rng)
			}
		}
		moss.addBentTube(pts, 0.048, 0.018, 7)
	}
}

func mrwlWriteGLB(outPath string, opts mrwlOptions) (mrwlReport, error) {
	built, rep, err := mrwlBuild(opts)
	if err != nil {
		return mrwlReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrwlReport{}, fmt.Errorf("gen mesh ruinedwall: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrwlReport{}, err
	}
	if err := mrwlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrwlReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mrwlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshruinedwall-*.tmp")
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

func mrwlTransformPoint(p math3d.Vec3, tx, ty, tz, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	return math3d.Vec3{
		X: float32(x + tx),
		Y: float32(y + ty),
		Z: float32(z + tz),
	}
}

func mrwlOrthonormalBasis(dir math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(mrwlDot(dir, up))) > 0.92 {
		up = math3d.Vec3{X: 1}
	}
	u := mrwlNormalize(mrwlCross(up, dir))
	v := mrwlNormalize(mrwlCross(dir, u))
	return u, v
}

func mrwlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mrwlAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mrwlSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mrwlScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mrwlDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mrwlCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mrwlLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mrwlNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mrwlLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
