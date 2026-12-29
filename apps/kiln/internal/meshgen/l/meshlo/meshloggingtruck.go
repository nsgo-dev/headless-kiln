package meshlo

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
	mlgtkDefaultStyle  = "semi"
	mlgtkDefaultWidth  = 2.6
	mlgtkDefaultDepth  = 11.5
	mlgtkDefaultHeight = 3.8
	mlgtkDefaultLogs   = 10
	mlgtkDefaultLit    = true
	mlgtkDefaultSeed   = int64(1)

	mlgtkMinWidth  = 1.8
	mlgtkMaxWidth  = 5.0
	mlgtkMinDepth  = 5.0
	mlgtkMaxDepth  = 22.0
	mlgtkMinHeight = 2.4
	mlgtkMaxHeight = 7.5
	mlgtkMinLogs   = 0
	mlgtkMaxLogs   = 18
)

var MeshloggingtruckCommand = &clikit.Command{
	Name:    "meshloggingtruck",
	Summary: "Generate procedural Pacific-Northwest heavy timber semi-truck, grapple loader, and articulated log-forwarder GLBs",
	Define:  mlgtkDefine,
}

type mlgtkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Logs   int
	Lit    bool
	Seed   int64
}

type mlgtkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Logs      int        `json:"logs"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mlgtkResult struct {
	clikit.Result
	mlgtkReport
}

func mlgtkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		logs    int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlgtkDefaultStyle, "logging truck `style`: semi, grapple, or forwarder")
	fs.Float64Var(&width, "width", mlgtkDefaultWidth, "overall truck width along X in `meters` in [1.8, 5.0]")
	fs.Float64Var(&depth, "depth", mlgtkDefaultDepth, "overall vehicle length along Z in `meters` in [5.0, 22.0]")
	fs.Float64Var(&height, "height", mlgtkDefaultHeight, "overall crown height above Y=0 in `meters` in [2.4, 7.5]")
	fs.IntVar(&logs, "logs", mlgtkDefaultLogs, "number of stacked timber `logs` (0..18)")
	fs.BoolVar(&lit, "lit", mlgtkDefaultLit, "illuminate headlights, taillights, and roof amber clearance beacons")
	fs.Int64Var(&seed, "seed", mlgtkDefaultSeed, "deterministic PRNG `seed` for log taper, bark ridges, and length stagger")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh loggingtruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh loggingtruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mlgtkValidStyle(style) {
			return clikit.Usagef("-style must be semi, grapple, or forwarder, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mlgtkMinWidth || width > mlgtkMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mlgtkMinWidth, mlgtkMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mlgtkMinDepth || depth > mlgtkMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mlgtkMinDepth, mlgtkMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mlgtkMinHeight || height > mlgtkMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mlgtkMinHeight, mlgtkMaxHeight, height)
		}
		if logs < mlgtkMinLogs || logs > mlgtkMaxLogs {
			return clikit.Usagef("-logs must be in [%d, %d], got %d", mlgtkMinLogs, mlgtkMaxLogs, logs)
		}

		opts := mlgtkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Logs:   logs,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mlgtkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlgtkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshloggingtruck"},
			mlgtkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, logs=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Logs, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlgtkValidStyle(style string) bool {
	switch style {
	case "semi", "grapple", "forwarder":
		return true
	default:
		return false
	}
}

// mlgtkRNG is a deterministic SplitMix64 PRNG for repeatable timber variation.
type mlgtkRNG struct {
	state uint64
}

func mlgtkNewRNG(seed int64) *mlgtkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mlgtkRNG{state: s}
}

func (r *mlgtkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlgtkRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mlgtkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mlgtkVec3 struct {
	x, y, z float64
}

func mlgtkV(x, y, z float64) mlgtkVec3 {
	return mlgtkVec3{x: x, y: y, z: z}
}

func (v mlgtkVec3) add(o mlgtkVec3) mlgtkVec3 {
	return mlgtkVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mlgtkVec3) sub(o mlgtkVec3) mlgtkVec3 {
	return mlgtkVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mlgtkVec3) scale(s float64) mlgtkVec3 {
	return mlgtkVec3{v.x * s, v.y * s, v.z * s}
}

func (v mlgtkVec3) cross(o mlgtkVec3) mlgtkVec3 {
	return mlgtkVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mlgtkVec3) dot(o mlgtkVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mlgtkVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mlgtkVec3) norm() mlgtkVec3 {
	l := v.length()
	if l < 1e-12 {
		return mlgtkVec3{0, 1, 0}
	}
	return mlgtkVec3{v.x / l, v.y / l, v.z / l}
}

type mlgtkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mlgtkSubmesh) addTri(a, b, c mlgtkVec3, ua, ub, uc [2]float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.length() < 1e-10 {
		return
	}
	n = n.norm()
	fn := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	s.normals = append(s.normals, fn, fn, fn)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(ua[0]), Y: float32(ua[1])},
		math3d.Vec2{X: float32(ub[0]), Y: float32(ub[1])},
		math3d.Vec2{X: float32(uc[0]), Y: float32(uc[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mlgtkSubmesh) addQuad(a, b, c, d mlgtkVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.length() < 1e-10 {
		n = c.sub(a).cross(d.sub(a))
		if n.length() < 1e-10 {
			return
		}
	}
	n = n.norm()
	fn := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
		math3d.Vec3{X: float32(d.x), Y: float32(d.y), Z: float32(d.z)},
	)
	s.normals = append(s.normals, fn, fn, fn, fn)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(u0), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v1)},
		math3d.Vec2{X: float32(u0), Y: float32(v1)},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

// addHexahedron adds a closed 6-face hexahedron with outward-facing normals.
func (s *mlgtkSubmesh) addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3 mlgtkVec3) {
	s.addQuad(t0, t1, t2, t3, 0, 0, 1, 1)
	s.addQuad(b3, b2, b1, b0, 0, 0, 1, 1)
	s.addQuad(b0, b1, t1, t0, 0, 0, 1, 1)
	s.addQuad(b1, b2, t2, t1, 0, 0, 1, 1)
	s.addQuad(b2, b3, t3, t2, 0, 0, 1, 1)
	s.addQuad(b3, b0, t0, t3, 0, 0, 1, 1)
}

func (s *mlgtkSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	b0 := mlgtkV(cx-hx, cy-hy, cz+hz)
	b1 := mlgtkV(cx+hx, cy-hy, cz+hz)
	b2 := mlgtkV(cx+hx, cy-hy, cz-hz)
	b3 := mlgtkV(cx-hx, cy-hy, cz-hz)
	t0 := mlgtkV(cx-hx, cy+hy, cz+hz)
	t1 := mlgtkV(cx+hx, cy+hy, cz+hz)
	t2 := mlgtkV(cx+hx, cy+hy, cz-hz)
	t3 := mlgtkV(cx-hx, cy+hy, cz-hz)
	s.addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3)
}

// addTaperedBox adds a box whose top face has different Z front/back extents (useful for sloped hoods & cabs).
func (s *mlgtkSubmesh) addTaperedBox(cx, yBot, yTop, wBot, wTop, zBackBot, zFrontBot, zBackTop, zFrontTop float64) {
	hwb, hwt := wBot*0.5, wTop*0.5
	b0 := mlgtkV(cx-hwb, yBot, zFrontBot)
	b1 := mlgtkV(cx+hwb, yBot, zFrontBot)
	b2 := mlgtkV(cx+hwb, yBot, zBackBot)
	b3 := mlgtkV(cx-hwb, yBot, zBackBot)
	t0 := mlgtkV(cx-hwt, yTop, zFrontTop)
	t1 := mlgtkV(cx+hwt, yTop, zFrontTop)
	t2 := mlgtkV(cx+hwt, yTop, zBackTop)
	t3 := mlgtkV(cx-hwt, yTop, zBackTop)
	s.addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3)
}

func (s *mlgtkSubmesh) addOrientedBox(center, axisX, axisY, axisZ mlgtkVec3, sx, sy, sz float64) {
	ux := axisX.norm().scale(sx * 0.5)
	uy := axisY.norm().scale(sy * 0.5)
	uz := axisZ.norm().scale(sz * 0.5)

	b0 := center.sub(ux).sub(uy).add(uz)
	b1 := center.add(ux).sub(uy).add(uz)
	b2 := center.add(ux).sub(uy).sub(uz)
	b3 := center.sub(ux).sub(uy).sub(uz)

	t0 := center.sub(ux).add(uy).add(uz)
	t1 := center.add(ux).add(uy).add(uz)
	t2 := center.add(ux).add(uy).sub(uz)
	t3 := center.sub(ux).add(uy).sub(uz)

	s.addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3)
}

func mlgtkBasis(axis mlgtkVec3) (mlgtkVec3, mlgtkVec3) {
	n := axis.norm()
	ref := mlgtkV(0, 1, 0)
	if math.Abs(n.dot(ref)) > 0.92 {
		ref = mlgtkV(1, 0, 0)
	}
	u := ref.cross(n).norm()
	v := n.cross(u).norm()
	return u, v
}

// addBeam adds a rectangular strut connecting p0 to p1 with cross-section (thickU x thickV).
func (s *mlgtkSubmesh) addBeam(p0, p1 mlgtkVec3, thickU, thickV float64) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-7 {
		return
	}
	u, v := mlgtkBasis(axis)
	mid := p0.add(p1).scale(0.5)
	s.addOrientedBox(mid, u, v, axis.norm(), thickU, thickV, length)
}

// addCylinder adds a tapered cylinder or frustum between p0 (radius r0) and p1 (radius r1).
func (s *mlgtkSubmesh) addCylinder(p0, p1 mlgtkVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	if axis.length() < 1e-8 || segs < 3 {
		return
	}
	u, v := mlgtkBasis(axis)
	ring0 := make([]mlgtkVec3, segs)
	ring1 := make([]mlgtkVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := u.scale(ca).add(v.scale(sa))
		ring0[i] = p0.add(dir.scale(r0))
		ring1[i] = p1.add(dir.scale(r1))
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		if r0 > 1e-6 && r1 > 1e-6 {
			s.addQuad(ring0[i], ring0[j], ring1[j], ring1[i], u0, 0, u1, 1)
		} else if r1 <= 1e-6 && r0 > 1e-6 {
			s.addTri(ring0[i], ring0[j], p1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{(u0 + u1) * 0.5, 1})
		} else if r0 <= 1e-6 && r1 > 1e-6 {
			s.addTri(p0, ring1[j], ring1[i], [2]float64{(u0 + u1) * 0.5, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		}
		if cap0 && r0 > 1e-6 {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(j) / float64(segs)
			s.addTri(p0, ring0[j], ring0[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			)
		}
		if cap1 && r1 > 1e-6 {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(j) / float64(segs)
			s.addTri(p1, ring1[i], ring1[j],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			)
		}
	}
}

type mlgtkBuilder struct {
	paint   *mlgtkSubmesh
	accent  *mlgtkSubmesh
	steel   *mlgtkSubmesh
	chrome  *mlgtkSubmesh
	tire    *mlgtkSubmesh
	glass   *mlgtkSubmesh
	bark    *mlgtkSubmesh
	sapwood *mlgtkSubmesh
	head    *mlgtkSubmesh
	amber   *mlgtkSubmesh
	tail    *mlgtkSubmesh
	rng     *mlgtkRNG
}

func mlgtkNewBuilder(seed int64) *mlgtkBuilder {
	return &mlgtkBuilder{
		paint:   &mlgtkSubmesh{},
		accent:  &mlgtkSubmesh{},
		steel:   &mlgtkSubmesh{},
		chrome:  &mlgtkSubmesh{},
		tire:    &mlgtkSubmesh{},
		glass:   &mlgtkSubmesh{},
		bark:    &mlgtkSubmesh{},
		sapwood: &mlgtkSubmesh{},
		head:    &mlgtkSubmesh{},
		amber:   &mlgtkSubmesh{},
		tail:    &mlgtkSubmesh{},
		rng:     mlgtkNewRNG(seed),
	}
}

// addWheel builds a grounded off-road truck tire with deep tread lugs and chrome/steel hub.
// The lowest point of the tire rests strictly at y = cy - radius (which is y = 0 when cy == radius).
func (b *mlgtkBuilder) addWheel(cx, cy, cz, radius, width float64, outwardSign float64, lugs int) {
	halfW := width * 0.5
	carcassR := radius * 0.945
	rimR := radius * 0.50
	hubR := radius * 0.22

	// Main rubber tire barrel (axis along X)
	p0 := mlgtkV(cx-halfW*0.86, cy, cz)
	p1 := mlgtkV(cx+halfW*0.86, cy, cz)
	b.tire.addCylinder(p0, p1, carcassR, carcassR, 18, false, false)

	// Beveled rubber shoulders to sidewalls
	b.tire.addCylinder(mlgtkV(cx-halfW, cy, cz), p0, carcassR*0.84, carcassR, 18, true, false)
	b.tire.addCylinder(p1, mlgtkV(cx+halfW, cy, cz), carcassR, carcassR*0.84, 18, false, true)

	// Off-road radial tread blocks whose outer face sits at exact radius (bottom touches y=0)
	if lugs < 10 {
		lugs = 10
	}
	lugThick := radius - carcassR
	lugArc := (2 * math.Pi * radius / float64(lugs)) * 0.44
	lugMidR := carcassR + lugThick*0.5
	for i := 0; i < lugs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(lugs)
		ny := math.Sin(ang)
		nz := math.Cos(ang)
		radDir := mlgtkV(0, ny, nz)
		tanDir := mlgtkV(0, nz, -ny)
		center := mlgtkV(cx, cy+ny*lugMidR, cz+nz*lugMidR)
		b.tire.addOrientedBox(center, mlgtkV(1, 0, 0), radDir, tanDir, width*0.82, lugThick, lugArc)
	}

	// Wheel rim & deep-dish hub on the outward side
	outX := cx + outwardSign*halfW
	inX := cx - outwardSign*halfW
	b.chrome.addCylinder(
		mlgtkV(cx-halfW*0.88, cy, cz),
		mlgtkV(cx+halfW*0.88, cy, cz),
		rimR, rimR, 14, true, true,
	)
	b.steel.addCylinder(
		mlgtkV(outX-outwardSign*width*0.12, cy, cz),
		mlgtkV(outX+outwardSign*0.035, cy, cz),
		hubR, hubR*0.86, 10, true, true,
	)
	// Brake drum on inner side
	b.steel.addCylinder(
		mlgtkV(inX-outwardSign*0.02, cy, cz),
		mlgtkV(inX+outwardSign*width*0.18, cy, cz),
		rimR*0.72, rimR*0.72, 10, true, true,
	)
}

// addAxle builds a left/right wheel pair (single or dual) connected by a heavy steel axle tube.
func (b *mlgtkBuilder) addAxle(z, trackHalfX, tireR, tireW float64, dual bool, lugs int) {
	cy := tireR
	innerLimit := trackHalfX - tireW*0.5
	if dual {
		gap := tireW * 0.14
		outerX := trackHalfX - tireW*0.5
		innerX := outerX - tireW - gap
		innerLimit = innerX - tireW*0.4
		for _, side := range []float64{-1, 1} {
			b.addWheel(side*outerX, cy, z, tireR, tireW, side, lugs)
			b.addWheel(side*innerX, cy, z, tireR, tireW, side, lugs)
		}
	} else {
		wx := trackHalfX - tireW*0.5
		for _, side := range []float64{-1, 1} {
			b.addWheel(side*wx, cy, z, tireR, tireW, side, lugs)
		}
	}
	// Heavy steel axle tube and differential pumpkin
	axleR := tireR * 0.14
	b.steel.addCylinder(mlgtkV(-innerLimit, cy, z), mlgtkV(innerLimit, cy, z), axleR, axleR, 10, true, true)
	b.steel.addBox(0, cy, z, axleR*3.4, axleR*2.8, axleR*3.0)
}

// addTimberLog builds one organic pine/Douglas-fir trunk with ridged bark and pale cut sapwood end-faces.
func (b *mlgtkBuilder) addTimberLog(cx, cy, zBack, zFront, rBack, rFront float64) {
	segs := 12
	p0 := mlgtkV(cx, cy, zBack)
	p1 := mlgtkV(cx, cy, zFront)
	if zFront-zBack < 0.1 {
		return
	}
	phase := b.rng.rangeF(0, 2*math.Pi)
	ring0 := make([]mlgtkVec3, segs)
	ring1 := make([]mlgtkVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		// Subtle bark furrow undulation for organic trunk profile
		ridge := 1.0 + 0.045*math.Sin(ang*3.0+phase) + 0.025*math.Cos(ang*5.0-phase*0.7)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = mlgtkV(cx+ca*rBack*ridge, cy+sa*rBack*ridge, zBack)
		ring1[i] = mlgtkV(cx+ca*rFront*ridge, cy+sa*rFront*ridge, zFront)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Bark outer barrel (axis is +Z, so radial x tangent = +Z -> tangent x +Z = +radial outward)
		// Note: ring0[j]-ring0[i] is tangent, ring1[i]-ring0[i] is +Z -> quad(ring0[i], ring0[j], ring1[j], ring1[i]) faces outward!
		b.bark.addQuad(ring0[i], ring0[j], ring1[j], ring1[i], u0, 0, u1, 2.0)

		// Cut sapwood end-caps
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(j) / float64(segs)
		b.sapwood.addTri(p0, ring0[j], ring0[i],
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
		)
		b.sapwood.addTri(p1, ring1[i], ring1[j],
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
		)
	}
}

// addLogStack stacks count logs in a realistic pyramid nestled inside the bunk stakes,
// returning the peak Y reached by the stack so binder chains can wrap snugly over it.
func (b *mlgtkBuilder) addLogStack(count int, bedY, innerWidth, zBack, zFront, maxStackHeight float64) float64 {
	if count <= 0 {
		return bedY
	}
	// Choose bottom row count based on total logs
	baseCols := 4
	if count <= 3 {
		baseCols = count
	} else if count <= 6 {
		baseCols = 3
	} else if count <= 10 {
		baseCols = 4
	} else if count <= 15 {
		baseCols = 5
	} else {
		baseCols = 6
	}

	logDia := innerWidth / float64(baseCols)
	// Clamp diameter so stack fits nicely under maxStackHeight
	maxDia := maxStackHeight / 3.4
	if logDia > maxDia {
		logDia = maxDia
	}
	r := logDia * 0.49
	rowStepY := logDia * 0.855

	placed := 0
	row := 0
	peakY := bedY
	for placed < count {
		cols := baseCols - row
		if cols < 1 {
			cols = 1
		}
		rem := count - placed
		if rem < cols {
			cols = rem
		}
		rowY := bedY + r + float64(row)*rowStepY
		spanX := float64(cols-1) * logDia
		startX := -spanX * 0.5
		for c := 0; c < cols && placed < count; c++ {
			jitterX := b.rng.rangeF(-r*0.04, r*0.04)
			jitterR := b.rng.rangeF(0.93, 1.03)
			taper := b.rng.rangeF(0.84, 0.96)
			staggerFront := b.rng.rangeF(-0.18, 0.14)
			staggerBack := b.rng.rangeF(-0.22, 0.18)

			rFront := r * jitterR
			rBack := rFront * taper
			if b.rng.float01() < 0.5 {
				rFront, rBack = rBack, rFront
			}
			cx := startX + float64(c)*logDia + jitterX
			b.addTimberLog(cx, rowY, zBack+staggerBack, zFront+staggerFront, rBack, rFront)
			if top := rowY + math.Max(rFront, rBack); top > peakY {
				peakY = top
			}
			placed++
		}
		row++
	}
	return peakY
}

// addBunkBolster adds a steel cross-bolster with left/right upright log stakes and angled gussets.
func (b *mlgtkBuilder) addBunkBolster(z, bunkY, halfSpanX, stakeTopY, stakeThick float64, curved bool) {
	// Horizontal steel bolster beam
	b.steel.addBox(0, bunkY-0.09, z, halfSpanX*2.04, 0.18, 0.24)
	for _, side := range []float64{-1, 1} {
		sx := side * halfSpanX
		if curved {
			// Curved Scandinavian forwarder U-stake
			midY := bunkY + (stakeTopY-bunkY)*0.22
			b.steel.addBeam(mlgtkV(sx*0.84, bunkY-0.06, z), mlgtkV(sx, midY, z), stakeThick, stakeThick*1.1)
			b.steel.addBeam(mlgtkV(sx, midY, z), mlgtkV(sx*0.97, stakeTopY, z), stakeThick, stakeThick*1.1)
			b.accent.addBox(sx*0.97, stakeTopY-0.07, z, stakeThick*1.12, 0.14, stakeThick*1.12)
		} else {
			// Classic Pacific-Northwest straight upright steel stake with gusset brace
			b.steel.addBeam(mlgtkV(sx, bunkY-0.06, z), mlgtkV(sx, stakeTopY, z), stakeThick, stakeThick*1.2)
			b.steel.addBeam(mlgtkV(sx*0.78, bunkY-0.06, z), mlgtkV(sx, bunkY+0.36, z), stakeThick*0.7, stakeThick*0.8)
			// Top stake cap
			b.accent.addBox(sx, stakeTopY+0.02, z, stakeThick*1.2, 0.06, stakeThick*1.3)
		}
	}
}

// addBinderChain drapes a tensioned steel tie-down strap/chain over the stacked logs at z.
func (b *mlgtkBuilder) addBinderChain(z, bedY, halfSpanX, peakY float64) {
	if peakY <= bedY+0.05 {
		return
	}
	archY := peakY + 0.04
	pL0 := mlgtkV(-halfSpanX, bedY, z)
	pL1 := mlgtkV(-halfSpanX*0.82, archY-0.12, z)
	pM := mlgtkV(0, archY, z)
	pR1 := mlgtkV(halfSpanX*0.82, archY-0.12, z)
	pR0 := mlgtkV(halfSpanX, bedY, z)
	b.steel.addBeam(pL0, pL1, 0.035, 0.045)
	b.steel.addBeam(pL1, pM, 0.035, 0.045)
	b.steel.addBeam(pM, pR1, 0.035, 0.045)
	b.steel.addBeam(pR1, pR0, 0.035, 0.045)
}

// addKnuckleCrane builds an articulated hydraulic timber-loading grapple crane.
func (b *mlgtkBuilder) addKnuckleCrane(baseZ, baseY, peakY, boomWidth float64, withSeat bool) {
	// Slewing pedestal base & column
	pedH := math.Max(0.75, (peakY-baseY)*0.42)
	b.steel.addBox(0, baseY+0.14, baseZ, 0.62, 0.28, 0.62)
	b.steel.addCylinder(mlgtkV(0, baseY+0.28, baseZ), mlgtkV(0, baseY+pedH, baseZ), 0.20, 0.17, 12, true, true)

	if withSeat {
		// Elevated operator seat & dual control joysticks mounted beside the crane column
		seatX := 0.36
		seatY := baseY + pedH*0.72
		b.steel.addBeam(mlgtkV(0.12, seatY-0.18, baseZ), mlgtkV(seatX, seatY-0.06, baseZ), 0.08, 0.08)
		b.steel.addBox(seatX, seatY, baseZ, 0.42, 0.08, 0.40)
		b.steel.addBox(seatX, seatY+0.24, baseZ+0.17, 0.40, 0.44, 0.07)
		// Control levers
		b.steel.addBox(seatX, seatY+0.16, baseZ-0.22, 0.34, 0.12, 0.14)
		b.chrome.addCylinder(mlgtkV(seatX-0.09, seatY+0.22, baseZ-0.22), mlgtkV(seatX-0.09, seatY+0.44, baseZ-0.26), 0.015, 0.015, 6, true, true)
		b.chrome.addCylinder(mlgtkV(seatX+0.09, seatY+0.22, baseZ-0.22), mlgtkV(seatX+0.09, seatY+0.44, baseZ-0.26), 0.015, 0.015, 6, true, true)
	}

	// Primary boom rising up and rearward to the knuckle apex
	pivot := mlgtkV(0, baseY+pedH, baseZ)
	knuckle := mlgtkV(0, peakY-0.10, baseZ-1.25)
	b.accent.addBeam(pivot, knuckle, boomWidth, boomWidth*1.25)
	b.steel.addCylinder(
		mlgtkV(-boomWidth*0.75, pivot.y, pivot.z),
		mlgtkV(boomWidth*0.75, pivot.y, pivot.z),
		0.09, 0.09, 10, true, true,
	)

	// Main lift hydraulic cylinder (steel barrel + chrome piston rod)
	cylBase := mlgtkV(0, baseY+pedH*0.35, baseZ-0.18)
	cylMid := pivot.add(knuckle.sub(pivot).scale(0.50)).add(mlgtkV(0, -0.14, 0))
	cylSplit := cylBase.add(cylMid.sub(cylBase).scale(0.56))
	b.steel.addCylinder(cylBase, cylSplit, 0.068, 0.068, 10, true, true)
	b.chrome.addCylinder(cylSplit, cylMid, 0.040, 0.040, 10, true, true)

	// Secondary jib / stick boom folding rearward over the timber load
	jibTip := mlgtkV(0, peakY-0.55, baseZ-2.55)
	b.accent.addBeam(knuckle, jibTip, boomWidth*0.82, boomWidth*1.0)
	b.steel.addCylinder(
		mlgtkV(-boomWidth*0.65, knuckle.y, knuckle.z),
		mlgtkV(boomWidth*0.65, knuckle.y, knuckle.z),
		0.085, 0.085, 10, true, true,
	)

	// Secondary boom hydraulic cylinder
	jibCylA := pivot.add(knuckle.sub(pivot).scale(0.65)).add(mlgtkV(0, 0.14, 0))
	jibCylB := knuckle.add(jibTip.sub(knuckle).scale(0.35)).add(mlgtkV(0, 0.12, 0))
	jibCylSplit := jibCylA.add(jibCylB.sub(jibCylA).scale(0.55))
	b.steel.addCylinder(jibCylA, jibCylSplit, 0.055, 0.055, 8, true, true)
	b.chrome.addCylinder(jibCylSplit, jibCylB, 0.032, 0.032, 8, true, true)

	// Hanging rotator & dual-jaw curved grapple claw
	rotTop := jibTip.add(mlgtkV(0, -0.06, 0))
	rotBot := jibTip.add(mlgtkV(0, -0.34, 0))
	b.steel.addCylinder(rotTop, rotBot, 0.09, 0.11, 10, true, true)
	for _, side := range []float64{-1, 1} {
		// Upper curved jaw arm + lower pincer tip
		j0 := rotBot.add(mlgtkV(side*0.08, -0.04, 0))
		j1 := rotBot.add(mlgtkV(side*0.36, -0.22, 0))
		j2 := rotBot.add(mlgtkV(side*0.38, -0.52, 0))
		j3 := rotBot.add(mlgtkV(side*0.14, -0.68, 0))
		b.steel.addBeam(j0, j1, 0.06, 0.18)
		b.steel.addBeam(j1, j2, 0.06, 0.18)
		b.steel.addBeam(j2, j3, 0.05, 0.16)
	}
}

// buildSemi builds Style 1: Pacific-Northwest Long-Nose 18-Wheeler Timber Truck & Pole Trailer.
func (b *mlgtkBuilder) buildSemi(opts mlgtkOptions) {
	W := opts.Width
	L := opts.Depth
	H := opts.Height
	halfL := L * 0.5
	halfW := W * 0.5

	tireR := math.Min(0.56, math.Max(0.42, H*0.142))
	tireW := math.Min(0.32, W*0.115)
	chassisY := tireR * 1.92
	frameH := 0.24
	railX := W * 0.22

	// Front & rear Z landmarks (vehicle faces +Z)
	zFrontBumper := halfL
	zSteerAxle := halfL - math.Min(1.15, L*0.10)
	zCabFront := zSteerAxle - math.Min(1.25, L*0.11)
	zCabBack := zCabFront - math.Min(1.75, L*0.16)
	zRack := zCabBack - 0.30
	zDriveFront := zRack - math.Max(1.05, L*0.10)
	zDriveRear := zDriveFront - tireR*2.32
	zTrailerRear := -halfL + tireR*1.25
	zTrailerFront := zTrailerRear + tireR*2.32

	// 18-wheeler axles: 1 front steer + 2 tractor dual drive + 2 pole-trailer dual
	b.addAxle(zSteerAxle, halfW, tireR, tireW*1.08, false, 14)
	b.addAxle(zDriveFront, halfW, tireR, tireW, true, 14)
	b.addAxle(zDriveRear, halfW, tireR, tireW, true, 14)
	b.addAxle(zTrailerFront, halfW, tireR, tireW, true, 14)
	b.addAxle(zTrailerRear, halfW, tireR, tireW, true, 14)

	// Tractor twin steel I-beam frame rails + crossmembers
	tractorBackZ := zDriveRear - tireR*1.15
	tractorLen := zFrontBumper - 0.14 - tractorBackZ
	tractorMidZ := (zFrontBumper - 0.14 + tractorBackZ) * 0.5
	for _, side := range []float64{-1, 1} {
		b.steel.addBox(side*railX, chassisY, tractorMidZ, 0.12, frameH, tractorLen)
	}
	// Heavy reach-pole drawbar linking tractor to rear pole trailer
	poleStart := tractorBackZ + 0.35
	poleEnd := zTrailerRear - tireR*0.6
	b.steel.addBox(0, chassisY-0.02, (poleStart+poleEnd)*0.5, 0.22, 0.18, poleStart-poleEnd)
	// Rear pole-trailer bogie sub-frame
	bogieLen := (zTrailerFront - zTrailerRear) + tireR*1.85
	bogieMidZ := (zTrailerFront + zTrailerRear) * 0.5
	for _, side := range []float64{-1, 1} {
		b.steel.addBox(side*railX, chassisY, bogieMidZ, 0.12, frameH, bogieLen)
	}

	// Front heavy steel forestry bumper & bull-bar brush guard
	bumperY := chassisY - 0.08
	b.steel.addBox(0, bumperY, zFrontBumper-0.08, W*0.96, 0.34, 0.18)
	b.chrome.addBox(0, bumperY+0.02, zFrontBumper+0.02, W*0.92, 0.22, 0.05)
	// Bull-bar uprights & horizontal bars protecting radiator
	hoodTopY := chassisY + math.Min(1.22, H*0.31)
	for _, bx := range []float64{-W * 0.36, -W * 0.16, W * 0.16, W * 0.36} {
		b.steel.addBeam(mlgtkV(bx, bumperY+0.12, zFrontBumper-0.02), mlgtkV(bx, hoodTopY-0.08, zFrontBumper-0.02), 0.055, 0.055)
	}
	b.steel.addBox(0, hoodTopY-0.12, zFrontBumper-0.02, W*0.76, 0.055, 0.055)
	b.steel.addBox(0, (bumperY+hoodTopY)*0.5, zFrontBumper-0.02, W*0.76, 0.055, 0.055)

	// Long-nose squared hood & sculpted front fenders
	hoodZ0 := zCabFront
	hoodZ1 := zFrontBumper - 0.16
	hoodW := W * 0.56
	b.paint.addTaperedBox(0, chassisY+0.10, hoodTopY, hoodW, hoodW*0.92, hoodZ0, hoodZ1, hoodZ0, hoodZ1-0.06)
	// Decorative side accent stripe along hood & cab
	b.accent.addBox(0, chassisY+0.55, (hoodZ0+hoodZ1)*0.5, hoodW+0.02, 0.12, hoodZ1-hoodZ0-0.08)

	// Sculpted front wheel fenders
	fenderY := tireR*2.0 + 0.14
	for _, side := range []float64{-1, 1} {
		fx := side * (halfW - tireW*0.58)
		b.paint.addBox(fx, fenderY, zSteerAxle, tireW*1.25, 0.12, tireR*2.25)
		b.paint.addBox(fx, fenderY-0.24, zSteerAxle+tireR*1.08, tireW*1.22, 0.52, 0.12)
		b.paint.addBox(fx, fenderY-0.24, zSteerAxle-tireR*1.08, tireW*1.22, 0.52, 0.12)
		// Headlight housing + glowing lamp on front fender
		hlY := fenderY - 0.16
		b.chrome.addBox(fx, hlY, zSteerAxle+tireR*1.16, 0.24, 0.16, 0.10)
		b.head.addBox(fx, hlY, zSteerAxle+tireR*1.21, 0.19, 0.12, 0.04)
		// Amber turn signal above fender
		b.amber.addBox(fx, fenderY+0.09, zSteerAxle+tireR*0.65, 0.10, 0.06, 0.12)
	}

	// Chrome radiator grille frame & vertical slats
	grilleH := hoodTopY - (chassisY + 0.16)
	grilleY := chassisY + 0.16 + grilleH*0.5
	b.chrome.addBox(0, grilleY, hoodZ1+0.01, hoodW*0.86, grilleH*0.92, 0.06)
	b.steel.addBox(0, grilleY, hoodZ1+0.025, hoodW*0.76, grilleH*0.82, 0.04)
	for i := -3; i <= 3; i++ {
		sx := float64(i) * (hoodW * 0.10)
		b.chrome.addBox(sx, grilleY, hoodZ1+0.045, 0.028, grilleH*0.80, 0.03)
	}

	// Classic upright tractor cab
	cabW := W * 0.84
	cabTopY := math.Min(H-0.42, chassisY+2.05)
	if cabTopY < hoodTopY+0.78 {
		cabTopY = hoodTopY + 0.78
	}
	cabMidZ := (zCabBack + zCabFront) * 0.5
	cabLen := zCabFront - zCabBack
	b.paint.addBox(0, (chassisY+0.12+cabTopY)*0.5, cabMidZ, cabW, cabTopY-(chassisY+0.12), cabLen)
	b.accent.addBox(0, chassisY+0.55, cabMidZ, cabW+0.02, 0.12, cabLen-0.06)

	// Windshield, visor & side windows
	winBotY := hoodTopY + 0.06
	winTopY := cabTopY - 0.16
	winH := winTopY - winBotY
	winMidY := (winBotY + winTopY) * 0.5
	b.glass.addBox(0, winMidY, zCabFront+0.015, cabW*0.84, winH, 0.04)
	// Center split windshield mullion
	b.paint.addBox(0, winMidY, zCabFront+0.03, 0.06, winH+0.02, 0.04)
	// Chrome sun visor over windshield
	b.chrome.addBox(0, cabTopY-0.06, zCabFront+0.14, cabW*0.92, 0.08, 0.26)
	// Side door windows & rear cab window
	for _, side := range []float64{-1, 1} {
		b.glass.addBox(side*(cabW*0.5+0.015), winMidY, cabMidZ+cabLen*0.05, 0.04, winH*0.92, cabLen*0.66)
		// Chrome cylindrical air-cleaner canister beside cowl
		b.chrome.addCylinder(
			mlgtkV(side*(cabW*0.5+0.15), hoodTopY-0.55, zCabFront+0.16),
			mlgtkV(side*(cabW*0.5+0.15), hoodTopY+0.10, zCabFront+0.16),
			0.14, 0.14, 12, true, true,
		)
		// West-Coast chrome side mirrors on tubular brackets
		mx := side * (cabW*0.5 + 0.22)
		b.chrome.addBox(mx, winMidY, zCabFront-0.12, 0.06, 0.36, 0.16)
		b.chrome.addBeam(mlgtkV(side*cabW*0.5, winMidY+0.16, zCabFront-0.12), mlgtkV(mx, winMidY+0.16, zCabFront-0.12), 0.025, 0.025)
		b.chrome.addBeam(mlgtkV(side*cabW*0.5, winMidY-0.16, zCabFront-0.12), mlgtkV(mx, winMidY-0.16, zCabFront-0.12), 0.025, 0.025)
	}
	b.glass.addBox(0, winMidY, zCabBack-0.015, cabW*0.58, winH*0.70, 0.04)

	// Roof air-horn trumpets & 5 amber clearance marker lamps
	for _, side := range []float64{-1, 1} {
		b.chrome.addCylinder(
			mlgtkV(side*cabW*0.28, cabTopY+0.07, zCabFront-0.65),
			mlgtkV(side*cabW*0.28, cabTopY+0.07, zCabFront-0.04),
			0.03, 0.07, 10, true, true,
		)
	}
	for i := -2; i <= 2; i++ {
		b.amber.addBox(float64(i)*cabW*0.18, cabTopY+0.045, zCabFront-0.10, 0.08, 0.06, 0.10)
	}

	// Twin cylindrical chrome saddle fuel tanks & boarding steps below cab doors
	tankY := chassisY - 0.06
	for _, side := range []float64{-1, 1} {
		tx := side * (cabW*0.44 + 0.04)
		b.chrome.addCylinder(
			mlgtkV(tx, tankY, zCabBack-0.12),
			mlgtkV(tx, tankY, zCabFront-0.08),
			0.25, 0.25, 14, true, true,
		)
		// Boarding step bars
		b.steel.addBox(side*(cabW*0.5+0.08), tankY-0.22, cabMidZ, 0.18, 0.04, cabLen*0.72)
	}

	// Twin tall vertical chrome exhaust stacks behind cab reaching up to opts.Height
	stackTopY := H
	for _, side := range []float64{-1, 1} {
		sx := side * (cabW*0.5 + 0.10)
		sz := zCabBack - 0.10
		b.chrome.addCylinder(mlgtkV(sx, chassisY, sz), mlgtkV(sx, stackTopY-0.14, sz), 0.07, 0.07, 12, true, true)
		// Perforated heat-shield jacket along mid stack
		b.steel.addCylinder(mlgtkV(sx, chassisY+0.35, sz), mlgtkV(sx, cabTopY-0.15, sz), 0.095, 0.095, 12, true, true)
		// Curved miter tip
		b.chrome.addCylinder(mlgtkV(sx, stackTopY-0.16, sz), mlgtkV(sx+side*0.08, stackTopY, sz-0.06), 0.068, 0.062, 10, true, true)
	}

	// Heavy steel headache rack (cab-guard) behind cab
	rackTopY := cabTopY + 0.18
	rackW := W * 0.90
	for _, side := range []float64{-1, 1} {
		b.steel.addBox(side*rackW*0.47, (chassisY+rackTopY)*0.5, zRack, 0.10, rackTopY-chassisY, 0.12)
	}
	b.steel.addBox(0, rackTopY, zRack, rackW, 0.10, 0.12)
	b.steel.addBox(0, chassisY+0.12, zRack, rackW, 0.14, 0.16)
	// Protective vertical grille bars across headache rack window area
	for i := -4; i <= 4; i++ {
		bx := float64(i) * (rackW * 0.10)
		b.steel.addBox(bx, (hoodTopY+rackTopY)*0.5, zRack, 0.04, rackTopY-hoodTopY, 0.05)
	}
	// Rear-facing work floodlights atop headache rack
	for _, side := range []float64{-1, 1} {
		b.steel.addBox(side*rackW*0.36, rackTopY+0.09, zRack, 0.16, 0.12, 0.10)
		b.head.addBox(side*rackW*0.36, rackTopY+0.09, zRack-0.055, 0.13, 0.09, 0.03)
	}

	// Twin pairs of heavy steel log bunks & upright stakes (tractor bunk + pole-trailer bunk)
	bunkY := chassisY + frameH*0.5 + 0.18
	stakeHalfX := halfW - 0.10
	stakeTopY := math.Min(H-0.18, bunkY+2.15)
	zFrontBunk := (zDriveFront + zDriveRear) * 0.5
	zRearBunk := (zTrailerFront + zTrailerRear) * 0.5
	b.addBunkBolster(zFrontBunk, bunkY, stakeHalfX, stakeTopY, 0.11, false)
	b.addBunkBolster(zRearBunk, bunkY, stakeHalfX, stakeTopY, 0.11, false)

	// Stacked Douglas-fir timber logs spanning front & rear bunks
	logZFront := zRack - 0.18
	logZBack := -halfL + 0.12
	innerBedW := stakeHalfX*2.0 - 0.18
	peakLogY := b.addLogStack(opts.Logs, bunkY, innerBedW, logZBack, logZFront, stakeTopY-bunkY)

	// Steel binder straps wrapping over the log load
	if opts.Logs > 0 {
		b.addBinderChain(zFrontBunk-0.35, bunkY, stakeHalfX, peakLogY)
		b.addBinderChain(zRearBunk+0.35, bunkY, stakeHalfX, peakLogY)
	}

	// Rear mudflaps & glowing red taillights on trailer bogie
	rearTailZ := zTrailerRear - tireR*1.05
	b.steel.addBox(0, chassisY, rearTailZ, W*0.92, 0.22, 0.12)
	for _, side := range []float64{-1, 1} {
		b.tire.addBox(side*(halfW-tireW), tireR*0.65, rearTailZ-0.02, tireW*1.9, tireR*0.95, 0.04)
		b.tail.addBox(side*(halfW-0.36), chassisY, rearTailZ-0.07, 0.24, 0.10, 0.04)
		b.amber.addBox(side*(halfW-0.16), chassisY, rearTailZ-0.07, 0.10, 0.10, 0.04)
	}
}

// buildGrapple builds Style 2: Self-Loading Knuckle-Boom Grapple Logging Truck.
func (b *mlgtkBuilder) buildGrapple(opts mlgtkOptions) {
	W := opts.Width
	L := opts.Depth
	H := opts.Height
	halfL := L * 0.5
	halfW := W * 0.5

	tireR := math.Min(0.56, math.Max(0.42, H*0.145))
	tireW := math.Min(0.32, W*0.118)
	chassisY := tireR * 1.92
	frameH := 0.26
	railX := W * 0.24

	zFront := halfL
	zSteer := halfL - math.Min(1.25, L*0.13)
	zCabFront := zSteer - 0.55
	zCabBack := zCabFront - math.Min(1.85, L*0.20)
	zCrane := zCabBack - 0.65
	zRear2 := -halfL + tireR*1.45
	zRear1 := zRear2 + tireR*2.38

	// 6x6 forestry chassis axles (front steer + rear tandem duals)
	b.addAxle(zSteer, halfW, tireR, tireW*1.1, false, 14)
	b.addAxle(zRear1, halfW, tireR, tireW, true, 14)
	b.addAxle(zRear2, halfW, tireR, tireW, true, 14)

	// Full-length heavy steel ladder frame
	frameLen := L - 0.30
	for _, side := range []float64{-1, 1} {
		b.steel.addBox(side*railX, chassisY, 0, 0.14, frameH, frameLen)
	}
	for i := 0; i < 6; i++ {
		cz := -halfL + 0.5 + float64(i)*(L-1.0)/5.0
		b.steel.addBox(0, chassisY, cz, railX*2.0, frameH*0.75, 0.14)
	}

	// Vocational short-nose cab (mustard-ochre industrial paint)
	hoodTopY := chassisY + math.Min(1.12, H*0.29)
	cabTopY := math.Min(H-0.55, chassisY+1.98)
	if cabTopY < hoodTopY+0.78 {
		cabTopY = hoodTopY + 0.78
	}
	cabW := W * 0.86
	hoodZ1 := zFront - 0.22
	b.paint.addTaperedBox(0, chassisY+0.12, hoodTopY, W*0.64, W*0.58, zCabFront, hoodZ1, zCabFront, hoodZ1-0.14)
	b.paint.addBox(0, (chassisY+0.12+cabTopY)*0.5, (zCabFront+zCabBack)*0.5, cabW, cabTopY-(chassisY+0.12), zCabFront-zCabBack)

	// Heavy front steel bumper & headlights
	b.steel.addBox(0, chassisY-0.06, zFront-0.08, W*0.96, 0.36, 0.20)
	b.chrome.addBox(0, (chassisY+0.16+hoodTopY)*0.5, hoodZ1+0.02, W*0.50, hoodTopY-chassisY-0.28, 0.05)
	for _, side := range []float64{-1, 1} {
		fx := side * (halfW - tireW*0.55)
		b.paint.addBox(fx, tireR*2.0+0.12, zSteer, tireW*1.2, 0.12, tireR*2.2)
		b.head.addBox(side*W*0.36, chassisY+0.18, hoodZ1+0.03, 0.22, 0.14, 0.04)
		b.amber.addBox(side*W*0.42, chassisY+0.34, hoodZ1+0.02, 0.10, 0.08, 0.04)
		// Side windows & mirrors
		b.glass.addBox(side*(cabW*0.5+0.015), (hoodTopY+cabTopY)*0.5, (zCabFront+zCabBack)*0.5, 0.04, (cabTopY-hoodTopY)*0.72, (zCabFront-zCabBack)*0.68)
		b.chrome.addBox(side*(cabW*0.5+0.20), (hoodTopY+cabTopY)*0.5, zCabFront-0.18, 0.05, 0.32, 0.14)
	}
	b.glass.addBox(0, (hoodTopY+cabTopY)*0.5, zCabFront+0.015, cabW*0.84, (cabTopY-hoodTopY)*0.76, 0.04)
	// Roof amber rotary safety beacon & marker lights
	b.steel.addCylinder(mlgtkV(0, cabTopY, (zCabFront+zCabBack)*0.5), mlgtkV(0, cabTopY+0.08, (zCabFront+zCabBack)*0.5), 0.10, 0.10, 10, true, true)
	b.amber.addCylinder(mlgtkV(0, cabTopY+0.08, (zCabFront+zCabBack)*0.5), mlgtkV(0, cabTopY+0.24, (zCabFront+zCabBack)*0.5), 0.09, 0.08, 10, true, true)
	// Single chrome vertical exhaust stack & fuel tank
	b.chrome.addCylinder(mlgtkV(cabW*0.5+0.10, chassisY, zCabBack-0.08), mlgtkV(cabW*0.5+0.10, cabTopY+0.42, zCabBack-0.08), 0.065, 0.065, 10, true, true)
	b.chrome.addCylinder(mlgtkV(-cabW*0.44, chassisY-0.08, zCabBack-0.25), mlgtkV(-cabW*0.44, chassisY-0.08, zCabFront-0.10), 0.24, 0.24, 12, true, true)

	// Outrigger stabilizer beam & folded hydraulic stabilizer legs at crane pedestal
	b.steel.addBox(0, chassisY+0.02, zCrane, W*0.98, 0.24, 0.30)
	for _, side := range []float64{-1, 1} {
		ox := side * (halfW - 0.08)
		b.accent.addBox(ox, chassisY-0.14, zCrane, 0.16, 0.56, 0.18)
		b.steel.addBox(ox, chassisY-0.44, zCrane, 0.28, 0.08, 0.26)
	}

	// Self-loading knuckle-boom grapple crane behind cab reaching H
	b.addKnuckleCrane(zCrane, chassisY+frameH*0.5, H, 0.22, true)

	// Log bunk bed behind crane (3 pairs of heavy steel bunk stakes + headboard)
	bunkY := chassisY + frameH*0.5 + 0.16
	bedZFront := zCrane - 0.52
	bedZBack := -halfL + 0.22
	stakeHalfX := halfW - 0.10
	stakeTopY := math.Min(H-0.45, bunkY+1.90)

	// Steel headboard gate behind crane
	b.steel.addBox(0, (bunkY+stakeTopY)*0.5, bedZFront, stakeHalfX*1.92, stakeTopY-bunkY, 0.10)
	// 3 evenly spaced bunk bolsters along the log bed
	for i := 0; i < 3; i++ {
		bz := bedZBack + 0.45 + float64(i)*(bedZFront-bedZBack-0.90)/2.0
		b.addBunkBolster(bz, bunkY, stakeHalfX, stakeTopY, 0.10, false)
	}

	// Stacked cut timber logs in the bed
	peakLogY := b.addLogStack(opts.Logs, bunkY, stakeHalfX*2.0-0.18, bedZBack-0.15, bedZFront-0.10, stakeTopY-bunkY)
	if opts.Logs > 0 {
		b.addBinderChain((bedZFront+bedZBack)*0.5, bunkY, stakeHalfX, peakLogY)
	}

	// Rear bumper & glowing taillights
	b.steel.addBox(0, chassisY-0.02, -halfL+0.12, W*0.92, 0.24, 0.16)
	for _, side := range []float64{-1, 1} {
		b.tail.addBox(side*(halfW-0.34), chassisY-0.02, -halfL+0.03, 0.24, 0.10, 0.04)
		b.amber.addBox(side*(halfW-0.14), chassisY-0.02, -halfL+0.03, 0.10, 0.10, 0.04)
	}
}

// buildForwarder builds Style 3: 8x8 Articulated Scandinavian Forestry Log Forwarder.
func (b *mlgtkBuilder) buildForwarder(opts mlgtkOptions) {
	W := opts.Width
	L := opts.Depth
	H := opts.Height
	halfL := L * 0.5
	halfW := W * 0.5

	// Oversized wide flotation off-road forestry tires (8x8 bogie pairs)
	tireR := math.Min(0.68, math.Max(0.48, H*0.168))
	tireW := math.Min(0.56, W*0.215)
	chassisY := tireR * 1.88
	frameH := 0.28

	// Articulation center joint slightly forward of midpoint
	zArtic := L * 0.06
	zFrontBogie2 := zArtic + tireR*1.65
	zFrontBogie1 := zFrontBogie2 + tireR*2.28
	zRearBogie1 := -halfL + tireR*3.45
	zRearBogie2 := -halfL + tireR*1.20

	// 4 bogie axles (8 huge flotation tires)
	b.addAxle(zFrontBogie1, halfW, tireR, tireW, false, 16)
	b.addAxle(zFrontBogie2, halfW, tireR, tireW, false, 16)
	b.addAxle(zRearBogie1, halfW, tireR, tireW, false, 16)
	b.addAxle(zRearBogie2, halfW, tireR, tireW, false, 16)

	// Bogie rocker beams connecting tandem wheel pairs on each side
	for _, side := range []float64{-1, 1} {
		bx := side * (halfW - tireW*1.08)
		b.steel.addBox(bx, tireR, (zFrontBogie1+zFrontBogie2)*0.5, 0.18, 0.24, zFrontBogie1-zFrontBogie2+0.32)
		b.steel.addBox(bx, tireR, (zRearBogie1+zRearBogie2)*0.5, 0.18, 0.24, zRearBogie1-zRearBogie2+0.32)
	}

	// Front & rear armored steel chassis tubs
	frontLen := halfL - 0.18 - zArtic
	b.steel.addBox(0, chassisY, zArtic+frontLen*0.5, W*0.46, frameH, frontLen)
	rearLen := zArtic - (-halfL + 0.20)
	b.steel.addBox(0, chassisY, zArtic-rearLen*0.5, W*0.44, frameH, rearLen)

	// Central heavy steel articulation hinge & twin hydraulic steering cylinders
	b.steel.addCylinder(mlgtkV(0, chassisY-0.22, zArtic), mlgtkV(0, chassisY+0.26, zArtic), 0.18, 0.18, 12, true, true)
	for _, side := range []float64{-1, 1} {
		p0 := mlgtkV(side*W*0.24, chassisY, zArtic+0.48)
		p1 := mlgtkV(side*W*0.24, chassisY, zArtic-0.48)
		mid := mlgtkV(side*W*0.24, chassisY, zArtic)
		b.steel.addCylinder(p0, mid, 0.06, 0.06, 8, true, true)
		b.chrome.addCylinder(mid, p1, 0.036, 0.036, 8, true, true)
	}

	// Angled front belly skid-plate / dozer push-blade
	b.steel.addTaperedBox(0, chassisY-0.36, chassisY+0.22, W*0.76, W*0.64, halfL-0.32, halfL, halfL-0.42, halfL-0.08)

	// Sloped front engine hood (hunter-green paint) + mesh grille
	zCabFront := zFrontBogie1 - tireR*0.10
	zCabBack := zArtic + 0.15
	hoodTopY := chassisY + math.Min(1.05, H*0.27)
	b.paint.addTaperedBox(0, chassisY+0.14, hoodTopY, W*0.54, W*0.44, zCabFront, halfL-0.14, zCabFront, halfL-0.38)
	b.steel.addBox(0, (chassisY+0.20+hoodTopY)*0.5, halfL-0.24, W*0.36, (hoodTopY-chassisY-0.24)*0.82, 0.06)
	// Front work headlights
	for _, side := range []float64{-1, 1} {
		b.head.addBox(side*W*0.20, hoodTopY-0.12, halfL-0.28, 0.18, 0.10, 0.05)
	}

	// Panoramic Scandinavian operator cab with sloped roof & 360-degree tinted glass
	cabW := W * 0.72
	cabTopY := math.Min(H-0.48, chassisY+2.08)
	if cabTopY < hoodTopY+0.85 {
		cabTopY = hoodTopY + 0.85
	}
	cabMidZ := (zCabFront + zCabBack) * 0.5
	cabLen := zCabFront - zCabBack
	// Lower armored cab waist
	waistY := hoodTopY + 0.08
	b.paint.addBox(0, (chassisY+0.14+waistY)*0.5, cabMidZ, cabW, waistY-(chassisY+0.14), cabLen)
	// Upper glazed greenhouse with slightly sloped front/rear
	b.glass.addTaperedBox(0, waistY, cabTopY-0.14, cabW*0.96, cabW*0.84, zCabBack, zCabFront, zCabBack+0.18, zCabFront-0.24)
	// Corner ROPS pillars & armored cab roof cap
	b.paint.addBox(0, cabTopY-0.07, cabMidZ-0.03, cabW*0.88, 0.14, cabLen-0.36)
	for _, sx := range []float64{-1, 1} {
		b.steel.addBeam(mlgtkV(sx*cabW*0.47, waistY, zCabFront-0.02), mlgtkV(sx*cabW*0.41, cabTopY-0.12, zCabFront-0.24), 0.07, 0.07)
		b.steel.addBeam(mlgtkV(sx*cabW*0.47, waistY, zCabBack+0.02), mlgtkV(sx*cabW*0.41, cabTopY-0.12, zCabBack+0.18), 0.07, 0.07)
		// Roof safety guard rail
		b.steel.addBox(sx*cabW*0.44, cabTopY+0.05, cabMidZ-0.03, 0.05, 0.08, cabLen-0.34)
	}
	// Roof amber beacon & front/rear LED work light bars
	b.amber.addCylinder(mlgtkV(0, cabTopY, cabMidZ), mlgtkV(0, cabTopY+0.16, cabMidZ), 0.08, 0.07, 10, true, true)
	b.head.addBox(0, cabTopY+0.02, zCabFront-0.22, cabW*0.52, 0.07, 0.06)
	b.head.addBox(0, cabTopY+0.02, zCabBack+0.18, cabW*0.52, 0.07, 0.06)
	// Chrome vertical exhaust stack beside front hood
	b.chrome.addCylinder(mlgtkV(W*0.30, chassisY+0.20, zCabFront+0.18), mlgtkV(W*0.30, cabTopY-0.12, zCabFront+0.18), 0.06, 0.06, 10, true, true)

	// Rear-chassis forestry loader crane right behind articulation joint
	zCrane := zArtic - 0.58
	b.addKnuckleCrane(zCrane, chassisY+frameH*0.5, H, 0.19, false)

	// Slatted steel protective headboard gate & 4 pairs of curved U-shaped bunk stakes
	bunkY := chassisY + frameH*0.5 + 0.14
	bedZFront := zCrane - 0.45
	bedZBack := -halfL + 0.26
	stakeHalfX := halfW - 0.10
	stakeTopY := math.Min(H-0.42, bunkY+1.82)

	// Slatted headboard cage
	b.steel.addBox(-stakeHalfX*0.92, (bunkY+stakeTopY)*0.5, bedZFront, 0.10, stakeTopY-bunkY, 0.10)
	b.steel.addBox(stakeHalfX*0.92, (bunkY+stakeTopY)*0.5, bedZFront, 0.10, stakeTopY-bunkY, 0.10)
	for r := 0; r < 5; r++ {
		ry := bunkY + 0.16 + float64(r)*(stakeTopY-bunkY-0.22)/4.0
		b.steel.addBox(0, ry, bedZFront, stakeHalfX*1.88, 0.07, 0.07)
	}

	// 4 pairs of curved U-shaped bunk stakes along the rear load space
	for i := 0; i < 4; i++ {
		bz := bedZBack + 0.30 + float64(i)*(bedZFront-bedZBack-0.65)/3.0
		b.addBunkBolster(bz, bunkY, stakeHalfX, stakeTopY, 0.095, true)
	}

	// Stacked cut timber bolts
	peakLogY := b.addLogStack(opts.Logs, bunkY, stakeHalfX*2.0-0.20, bedZBack-0.18, bedZFront-0.10, stakeTopY-bunkY)
	if opts.Logs > 0 {
		b.addBinderChain((bedZFront+bedZBack)*0.5, bunkY, stakeHalfX, peakLogY)
	}

	// Rear armored tailplate & recessed red taillights
	b.steel.addBox(0, chassisY, -halfL+0.14, W*0.78, 0.24, 0.14)
	for _, side := range []float64{-1, 1} {
		b.tail.addBox(side*W*0.28, chassisY, -halfL+0.06, 0.22, 0.09, 0.04)
		b.amber.addBox(side*W*0.14, chassisY, -halfL+0.06, 0.10, 0.09, 0.04)
	}
}

func mlgtkBuild(opts mlgtkOptions) (*scenemodel.Built, mlgtkReport, error) {
	b := mlgtkNewBuilder(opts.Seed)

	switch opts.Style {
	case "semi":
		b.buildSemi(opts)
	case "grapple":
		b.buildGrapple(opts)
	case "forwarder":
		b.buildForwarder(opts)
	default:
		return nil, mlgtkReport{}, fmt.Errorf("gen mesh loggingtruck: unsupported style %q", opts.Style)
	}

	// Style-specific cab paint & accent colors
	var paintColor, accentColor math3d.Vec4
	switch opts.Style {
	case "semi":
		paintColor = math3d.Vec4{X: 0.61, Y: 0.13, Z: 0.10, W: 1}  // Pacific-Northwest forest red
		accentColor = math3d.Vec4{X: 0.85, Y: 0.80, Z: 0.70, W: 1} // Classic cream stripe & stake caps
	case "grapple":
		paintColor = math3d.Vec4{X: 0.78, Y: 0.54, Z: 0.10, W: 1}  // Industrial forestry mustard
		accentColor = math3d.Vec4{X: 0.85, Y: 0.34, Z: 0.08, W: 1} // Safety-orange hydraulic boom
	case "forwarder":
		paintColor = math3d.Vec4{X: 0.13, Y: 0.30, Z: 0.19, W: 1}  // Scandinavian hunter green
		accentColor = math3d.Vec4{X: 0.88, Y: 0.42, Z: 0.08, W: 1} // High-visibility orange loader boom
	}

	headColor := math3d.Vec4{X: 0.85, Y: 0.86, Z: 0.82, W: 1}
	headEmissive := math3d.Vec3{}
	amberColor := math3d.Vec4{X: 0.65, Y: 0.36, Z: 0.05, W: 1}
	amberEmissive := math3d.Vec3{}
	tailColor := math3d.Vec4{X: 0.52, Y: 0.06, Z: 0.05, W: 1}
	tailEmissive := math3d.Vec3{}
	if opts.Lit {
		headColor = math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.84, W: 1}
		headEmissive = math3d.Vec3{X: 2.2, Y: 2.0, Z: 1.5}
		amberColor = math3d.Vec4{X: 1.0, Y: 0.64, Z: 0.08, W: 1}
		amberEmissive = math3d.Vec3{X: 1.9, Y: 1.05, Z: 0.10}
		tailColor = math3d.Vec4{X: 0.96, Y: 0.12, Z: 0.08, W: 1}
		tailEmissive = math3d.Vec3{X: 1.8, Y: 0.14, Z: 0.08}
	}

	type mlgtkSlot struct {
		sub *mlgtkSubmesh
		mat scenemodel.Material
	}
	slots := []mlgtkSlot{
		{
			sub: b.paint,
			mat: scenemodel.Material{
				Name:      "truck_paint",
				BaseColor: paintColor,
				Roughness: 0.38,
				Metallic:  0.20,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name:      "truck_accent",
				BaseColor: accentColor,
				Roughness: 0.42,
				Metallic:  0.16,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.steel,
			mat: scenemodel.Material{
				Name:      "truck_steel",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.18, W: 1},
				Roughness: 0.56,
				Metallic:  0.78,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.chrome,
			mat: scenemodel.Material{
				Name:      "truck_chrome",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.85, Z: 0.88, W: 1},
				Roughness: 0.16,
				Metallic:  0.94,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.tire,
			mat: scenemodel.Material{
				Name:      "truck_tire",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1},
				Roughness: 0.88,
				Metallic:  0.02,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:      "truck_glass",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.14, Z: 0.19, W: 1},
				Roughness: 0.08,
				Metallic:  0.15,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.bark,
			mat: scenemodel.Material{
				Name:      "log_bark",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.16, Z: 0.10, W: 1},
				Roughness: 0.92,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.sapwood,
			mat: scenemodel.Material{
				Name:      "log_sapwood",
				BaseColor: math3d.Vec4{X: 0.83, Y: 0.70, Z: 0.51, W: 1},
				Roughness: 0.78,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.head,
			mat: scenemodel.Material{
				Name:      "light_head",
				BaseColor: headColor,
				Emissive:  headEmissive,
				Roughness: 0.22,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.amber,
			mat: scenemodel.Material{
				Name:      "light_amber",
				BaseColor: amberColor,
				Emissive:  amberEmissive,
				Roughness: 0.24,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.tail,
			mat: scenemodel.Material{
				Name:      "light_tail",
				BaseColor: tailColor,
				Emissive:  tailEmissive,
				Roughness: 0.24,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("logging_truck")
	if err := root.AddChild(node); err != nil {
		return nil, mlgtkReport{}, fmt.Errorf("gen mesh loggingtruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"logging_truck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "logging_truck",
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

	rep := mlgtkReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Logs:      opts.Logs,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlgtkCleanVec3(bMin),
		BoundsMax: mlgtkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlgtkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mlgtkWriteGLB(outPath string, opts mlgtkOptions) (mlgtkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlgtkReport{}, errors.New("gen mesh loggingtruck: output path is required")
	}

	built, rep, err := mlgtkBuild(opts)
	if err != nil {
		return mlgtkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlgtkReport{}, fmt.Errorf("gen mesh loggingtruck: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlgtkReport{}, fmt.Errorf("gen mesh loggingtruck: mkdir: %w", err)
	}
	if err := mlgtkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlgtkReport{}, fmt.Errorf("gen mesh loggingtruck: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mlgtkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshloggingtruck-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
