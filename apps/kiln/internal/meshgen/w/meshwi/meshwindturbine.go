package meshwi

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
	mwtbDefaultPreset = "modern"
	mwtbDefaultScale  = 1.0
	mwtbDefaultBlades = 3
	mwtbDefaultAngle  = 0.0
	mwtbDefaultBeacon = true
	mwtbDefaultSeed   = int64(1)

	mwtbMinBlades = 2
	mwtbMaxBlades = 6
)

var MeshwindturbineCommand = &clikit.Command{
	Name:    "meshwindturbine",
	Summary: "Generate procedural wind turbine, offshore monopile, vertical Darrieus, prairie farm windmill, micro off-grid, and sci-fi ducted energy spire GLBs",
	Define:  mwtbDefine,
}

type mwtbOptions struct {
	Preset string
	Scale  float64
	Blades int
	Angle  float64
	Beacon bool
	Finish string
	Seed   int64
}

type mwtbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Blades    int        `json:"blades"`
	Angle     float64    `json:"angle"`
	Beacon    bool       `json:"beacon"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwtbResult struct {
	clikit.Result
	mwtbReport
}

func mwtbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		blades  int
		angle   float64
		beacon  bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwtbDefaultPreset, "wind turbine `style`: modern, offshore, vertical, prairie, micro, or scifi")
	fs.Float64Var(&scale, "scale", mwtbDefaultScale, "uniform overall `scale` multiplier (> 0)")
	fs.IntVar(&blades, "blades", mwtbDefaultBlades, "number of rotor `blades` (2..6)")
	fs.Float64Var(&angle, "angle", mwtbDefaultAngle, "rotor spin `angle` in degrees (0..360)")
	fs.BoolVar(&beacon, "beacon", mwtbDefaultBeacon, "include emissive red aviation warning light on nacelle")
	fs.StringVar(&finish, "finish", "", "surface `finish`: white, offshore, weathered, galvanized, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwtbDefaultSeed, "deterministic PRNG `seed` for structural and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh windturbine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh windturbine needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "modern", "offshore", "vertical", "prairie", "micro", "scifi":
		default:
			return clikit.Usagef("-style must be modern, offshore, vertical, prairie, micro, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if blades < mwtbMinBlades || blades > mwtbMaxBlades {
			return clikit.Usagef("-blades must be in [%d, %d], got %d", mwtbMinBlades, mwtbMaxBlades, blades)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < 0 || angle > 360 {
			return clikit.Usagef("-angle must be finite and in [0, 360], got %v", angle)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "white", "offshore", "weathered", "galvanized", "scifi":
			default:
				return clikit.Usagef("-finish must be white, offshore, weathered, galvanized, or scifi, got %q", finish)
			}
		}

		opts := mwtbOptions{
			Preset: preset,
			Scale:  scale,
			Blades: blades,
			Angle:  angle,
			Beacon: beacon,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mwtbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwtbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwindturbine"},
			mwtbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, blades=%d, angle=%.1f, beacon=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Blades, rep.Angle, rep.Beacon, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwtbDefaultFinishForPreset(preset string) string {
	switch preset {
	case "offshore":
		return "offshore"
	case "prairie":
		return "galvanized"
	case "scifi":
		return "scifi"
	default:
		return "white"
	}
}

func mwtbNormalizeOptions(opts mwtbOptions) (mwtbOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwtbDefaultPreset
	}
	switch preset {
	case "modern", "offshore", "vertical", "prairie", "micro", "scifi":
	default:
		return mwtbOptions{}, fmt.Errorf("gen mesh windturbine: unsupported style %q", opts.Preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mwtbDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return mwtbOptions{}, fmt.Errorf("gen mesh windturbine: scale must be finite and > 0, got %v", opts.Scale)
	}

	blades := opts.Blades
	if blades == 0 {
		blades = mwtbDefaultBlades
	}
	if blades < mwtbMinBlades || blades > mwtbMaxBlades {
		return mwtbOptions{}, fmt.Errorf("gen mesh windturbine: blades must be in [%d, %d], got %d", mwtbMinBlades, mwtbMaxBlades, opts.Blades)
	}

	if math.IsNaN(opts.Angle) || math.IsInf(opts.Angle, 0) || opts.Angle < 0 || opts.Angle > 360 {
		return mwtbOptions{}, fmt.Errorf("gen mesh windturbine: angle must be in [0, 360], got %v", opts.Angle)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mwtbDefaultFinishForPreset(preset)
	}
	switch finish {
	case "white", "offshore", "weathered", "galvanized", "scifi":
	default:
		return mwtbOptions{}, fmt.Errorf("gen mesh windturbine: unsupported finish %q", opts.Finish)
	}

	return mwtbOptions{
		Preset: preset,
		Scale:  scale,
		Blades: blades,
		Angle:  opts.Angle,
		Beacon: opts.Beacon,
		Finish: finish,
		Seed:   opts.Seed,
	}, nil
}

// ---------------------------------------------------------------------------
// Deterministic RNG (splitmix64)
// ---------------------------------------------------------------------------

type mwtbRNG struct {
	state uint64
}

func mwtbNewRNG(seed int64) *mwtbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mwtbRNG{state: s}
}

func (r *mwtbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwtbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mwtbRNG) rangeF(minV, maxV float64) float64 {
	return minV + (maxV-minV)*r.float64()
}

// ---------------------------------------------------------------------------
// Submesh & Procedural Geometry Primitives
// ---------------------------------------------------------------------------

type mwtbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwtbMeshGroups struct {
	tower      *mwtbSubmesh
	blade      *mwtbSubmesh
	tip        *mwtbSubmesh
	foundation *mwtbSubmesh
	hardware   *mwtbSubmesh
	beacon     *mwtbSubmesh
}

func mwtbVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mwtbAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mwtbSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mwtbScale3(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mwtbCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mwtbNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (m *mwtbSubmesh) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, mwtbNormalize3(n))
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwtbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mwtbSubmesh) addFlatQuad(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float64) {
	n := mwtbNormalize3(mwtbCross3(mwtbSub3(p1, p0), mwtbSub3(p2, p0)))
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mwtbSubmesh) addBox(center, size math3d.Vec3) {
	m.addOrientedBox(
		center,
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec3{X: size.X * 0.5, Y: size.Y * 0.5, Z: size.Z * 0.5},
	)
}

func (m *mwtbSubmesh) addOrientedBox(center, right, up, forward, half math3d.Vec3) {
	rx := mwtbScale3(mwtbNormalize3(right), half.X)
	uy := mwtbScale3(mwtbNormalize3(up), half.Y)
	fz := mwtbScale3(mwtbNormalize3(forward), half.Z)

	pt := func(sx, sy, sz float32) math3d.Vec3 {
		return mwtbAdd3(center, mwtbAdd3(mwtbScale3(rx, sx), mwtbAdd3(mwtbScale3(uy, sy), mwtbScale3(fz, sz))))
	}

	// +Z face
	m.addFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, 1, 1)
	// -Z face
	m.addFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, 1, 1)
	// +X face
	m.addFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, 1, 1)
	// -X face
	m.addFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, 1, 1)
	// +Y face
	m.addFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, 1, 1)
	// -Y face
	m.addFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, 1, 1)
}

// addFrustum builds a vertical tapered cylinder around (cx, cz) from y0 to y1.
func (m *mwtbSubmesh) addFrustum(cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 || y1 <= y0 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	nLen := math.Hypot(dy, dr)
	ny := dr / nLen
	nr := dy / nLen

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		cosT, sinT := math.Cos(theta), math.Sin(theta)
		n := mwtbVec3(cosT*nr, ny, sinT*nr)

		m.addVertex(mwtbVec3(cx+r0*cosT, y0, cz+r0*sinT), n, u, 0)
		m.addVertex(mwtbVec3(cx+r1*cosT, y1, cz+r1*sinT), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := base + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		// Outward winding around +Y axis when theta increases from +X toward +Z:
		// (b0, t0, t1) and (b0, t1, b1) face outward.
		m.addTri(b0, t0, t1)
		m.addTri(b0, t1, b1)
	}

	if capBottom && r0 > 1e-6 {
		nDown := math3d.Vec3{X: 0, Y: -1, Z: 0}
		cIdx := m.addVertex(mwtbVec3(cx, y0, cz), nDown, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			cosT, sinT := math.Cos(theta), math.Sin(theta)
			m.addVertex(mwtbVec3(cx+r0*cosT, y0, cz+r0*sinT), nDown, 0.5+0.5*cosT, 0.5+0.5*sinT)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}

	if capTop && r1 > 1e-6 {
		nUp := math3d.Vec3{X: 0, Y: 1, Z: 0}
		cIdx := m.addVertex(mwtbVec3(cx, y1, cz), nUp, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			cosT, sinT := math.Cos(theta), math.Sin(theta)
			m.addVertex(mwtbVec3(cx+r1*cosT, y1, cz+r1*sinT), nUp, 0.5+0.5*cosT, 0.5+0.5*sinT)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
}

// addTube creates a tapered cylinder between two arbitrary 3D points p0 and p1.
func (m *mwtbSubmesh) addTube(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		return
	}
	axis := mwtbSub3(p1, p0)
	length := math.Sqrt(float64(axis.X)*float64(axis.X) + float64(axis.Y)*float64(axis.Y) + float64(axis.Z)*float64(axis.Z))
	if length < 1e-6 {
		return
	}
	dir := mwtbNormalize3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := mwtbNormalize3(mwtbCross3(ref, dir))
	vAxis := mwtbNormalize3(mwtbCross3(dir, uAxis))

	dr := r0 - r1
	nLen := math.Hypot(length, dr)
	nAxial := float32(dr / nLen)
	nRadial := float32(length / nLen)

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		cosT, sinT := float32(math.Cos(theta)), float32(math.Sin(theta))
		radial := mwtbAdd3(mwtbScale3(uAxis, cosT), mwtbScale3(vAxis, sinT))
		n := mwtbAdd3(mwtbScale3(radial, nRadial), mwtbScale3(dir, nAxial))

		m.addVertex(mwtbAdd3(p0, mwtbScale3(radial, float32(r0))), n, u, 0)
		m.addVertex(mwtbAdd3(p1, mwtbScale3(radial, float32(r1))), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := base + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.addTri(b0, b1, t1)
		m.addTri(b0, t1, t0)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mwtbScale3(dir, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			cosT, sinT := float32(math.Cos(theta)), float32(math.Sin(theta))
			radial := mwtbAdd3(mwtbScale3(uAxis, cosT), mwtbScale3(vAxis, sinT))
			m.addVertex(mwtbAdd3(p0, mwtbScale3(radial, float32(r0))), n0, 0.5+0.5*float64(cosT), 0.5+0.5*float64(sinT))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1, dir, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			cosT, sinT := float32(math.Cos(theta)), float32(math.Sin(theta))
			radial := mwtbAdd3(mwtbScale3(uAxis, cosT), mwtbScale3(vAxis, sinT))
			m.addVertex(mwtbAdd3(p1, mwtbScale3(radial, float32(r1))), dir, 0.5+0.5*float64(cosT), 0.5+0.5*float64(sinT))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (m *mwtbSubmesh) addSphere(center math3d.Vec3, radius float64, segs, rings int) {
	if segs < 4 || rings < 3 || radius <= 0 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			cosT, sinT := math.Cos(theta), math.Sin(theta)
			nx := sinP * cosT
			ny := cosP
			nz := sinP * sinT
			p := mwtbVec3(float64(center.X)+radius*nx, float64(center.Y)+radius*ny, float64(center.Z)+radius*nz)
			m.addVertex(p, mwtbVec3(nx, ny, nz), u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			if r > 0 {
				m.addTri(a, d, b)
			}
			if r < rings-1 {
				m.addTri(d, c, b)
			}
		}
	}
}

func (m *mwtbSubmesh) addTorus(center, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	dir := mwtbNormalize3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := mwtbNormalize3(mwtbCross3(ref, dir))
	vAxis := mwtbNormalize3(mwtbCross3(dir, uAxis))

	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		cosT, sinT := float32(math.Cos(theta)), float32(math.Sin(theta))
		radial := mwtbAdd3(mwtbScale3(uAxis, cosT), mwtbScale3(vAxis, sinT))
		ringCenter := mwtbAdd3(center, mwtbScale3(radial, float32(majorR)))

		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cosP, sinP := float32(math.Cos(phi)), float32(math.Sin(phi))
			n := mwtbAdd3(mwtbScale3(radial, cosP), mwtbScale3(dir, sinP))
			p := mwtbAdd3(ringCenter, mwtbScale3(n, float32(minorR)))
			m.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// addAirfoilBlade sweeps a sculpted, twisted aerodynamic airfoil blade outward
// from hubPos along azimuthRad in the XY plane (around +Z rotor axis).
// The outer tipRatio fraction is emitted into tipMesh for aviation red warning stripes.
func mwtbAddAirfoilBlade(
	hubPos math3d.Vec3,
	azimuthRad float64,
	length, rootChord, tipChord, thicknessRatio float64,
	pitchRootDeg, pitchTipDeg, tipRatio float64,
	spanSegs int,
	mainMesh, tipMesh *mwtbSubmesh,
) {
	if spanSegs < 4 || length <= 0 {
		return
	}
	profilePts := 12
	cosA, sinA := math.Cos(azimuthRad), math.Sin(azimuthRad)
	// Span direction in XY plane, chord direction perpendicular in XY plane, axial along +Z.
	spanDir := mwtbVec3(cosA, sinA, 0)
	tangDir := mwtbVec3(-sinA, cosA, 0)
	axialDir := math3d.Vec3{X: 0, Y: 0, Z: 1}

	// Build normalized airfoil cross-section ring (blended from circular root to NACA-like cambered airfoil).
	sampleSection := func(t float64) []math3d.Vec3 {
		// Smoothly transition from root shank to max chord at t=0.22, then taper to tip.
		var chord float64
		if t < 0.14 {
			blend := t / 0.14
			chord = rootChord*0.42 + (rootChord-rootChord*0.42)*blend
		} else {
			u := (t - 0.14) / 0.86
			chord = rootChord*(1.0-u) + tipChord*u
		}
		// Thickness tapers along span; root shank is rounder.
		roundness := math.Max(0, 1.0-t/0.16)
		thick := chord * (thicknessRatio*(1.0-0.55*t) + 0.35*roundness)
		pitchRad := (pitchRootDeg*(1.0-t) + pitchTipDeg*t) * math.Pi / 180.0
		cosP, sinP := math.Cos(pitchRad), math.Sin(pitchRad)
		// Slight pre-bend forward (+Z) so blades clear the tower.
		preBend := 0.025 * length * t * t

		ring := make([]math3d.Vec3, profilePts)
		for k := 0; k < profilePts; k++ {
			ang := float64(k) / float64(profilePts) * 2.0 * math.Pi
			// Parameterize airfoil around perimeter: x in [-0.30, +0.70] chord, y thickness + camber.
			cx := 0.5 * (1.0 - math.Cos(ang)) // 0 at leading edge, 1 at trailing edge
			sinAng := math.Sin(ang)
			// Airfoil envelope (teardrop) blended with circle near root.
			airfoilY := 0.5 * thick * sinAng * math.Pow(1.0-0.55*cx, 0.55)
			camber := 0.06 * chord * (1.0 - roundness) * 4.0 * cx * (1.0 - cx)
			circleY := 0.5 * thick * sinAng
			localY := airfoilY*(1.0-roundness) + circleY*roundness + camber
			localX := (cx - 0.30) * chord

			// Rotate section by aerodynamic pitch around span axis.
			rotT := localX*cosP - localY*sinP
			rotZ := localX*sinP + localY*cosP + preBend

			pos := mwtbAdd3(hubPos, mwtbScale3(spanDir, float32(t*length)))
			pos = mwtbAdd3(pos, mwtbScale3(tangDir, float32(rotT)))
			pos = mwtbAdd3(pos, mwtbScale3(axialDir, float32(rotZ)))
			ring[k] = pos
		}
		return ring
	}

	tipStart := int(math.Round(float64(spanSegs) * (1.0 - tipRatio)))
	if tipStart < 1 {
		tipStart = 1
	}
	if tipStart >= spanSegs {
		tipStart = spanSegs - 1
	}

	rings := make([][]math3d.Vec3, spanSegs+1)
	for i := 0; i <= spanSegs; i++ {
		rings[i] = sampleSection(float64(i) / float64(spanSegs))
	}

	emitRange := func(dst *mwtbSubmesh, iStart, iEnd int, capEnd bool) {
		for i := iStart; i < iEnd; i++ {
			v0 := float64(i) / float64(spanSegs)
			v1 := float64(i+1) / float64(spanSegs)
			r0 := rings[i]
			r1 := rings[i+1]
			for k := 0; k < profilePts; k++ {
				kn := (k + 1) % profilePts
				u0 := float64(k) / float64(profilePts)
				u1 := float64(k+1) / float64(profilePts)
				dst.addFlatQuad(r0[kn], r0[k], r1[k], r1[kn], u1, v0, u0, v1)
			}
		}
		if capEnd {
			last := rings[iEnd]
			var c math3d.Vec3
			for _, p := range last {
				c = mwtbAdd3(c, p)
			}
			c = mwtbScale3(c, float32(1.0/float64(len(last))))
			cIdx := dst.addVertex(c, spanDir, 0.5, 1.0)
			for k := 0; k < profilePts; k++ {
				kn := (k + 1) % profilePts
				i0 := dst.addVertex(last[k], spanDir, float64(k)/float64(profilePts), 1.0)
				i1 := dst.addVertex(last[kn], spanDir, float64(kn)/float64(profilePts), 1.0)
				dst.addTri(cIdx, i1, i0)
			}
		}
	}

	emitRange(mainMesh, 0, tipStart, false)
	emitRange(tipMesh, tipStart, spanSegs, true)
}

// mwtbAddHelicalBlade sweeps a curved Darrieus helical airfoil blade around the Y axis.
func mwtbAddHelicalBlade(
	baseY, height, radius, chord, thickness, twistRad, startAngleRad float64,
	segs int,
	mainMesh, tipMesh *mwtbSubmesh,
) {
	if segs < 6 {
		return
	}
	profilePts := 10
	rings := make([][]math3d.Vec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		y := baseY + t*height
		// Slight eggbeater bow outward at mid-height.
		bow := 0.85 + 0.15*math.Sin(t*math.Pi)
		r := radius * bow
		theta := startAngleRad + t*twistRad
		cosT, sinT := math.Cos(theta), math.Sin(theta)
		radDir := mwtbVec3(cosT, 0, sinT)
		tanDir := mwtbVec3(-sinT, 0, cosT)
		center := mwtbVec3(r*cosT, y, r*sinT)

		ring := make([]math3d.Vec3, profilePts)
		for k := 0; k < profilePts; k++ {
			ang := float64(k) / float64(profilePts) * 2.0 * math.Pi
			localT := 0.5 * chord * math.Cos(ang)
			localR := 0.5 * thickness * math.Sin(ang)
			p := mwtbAdd3(center, mwtbAdd3(mwtbScale3(tanDir, float32(localT)), mwtbScale3(radDir, float32(localR))))
			ring[k] = p
		}
		rings[i] = ring
	}

	for i := 0; i < segs; i++ {
		dst := mainMesh
		if i == 0 || i == segs-1 {
			dst = tipMesh
		}
		v0 := float64(i) / float64(segs)
		v1 := float64(i+1) / float64(segs)
		for k := 0; k < profilePts; k++ {
			kn := (k + 1) % profilePts
			u0 := float64(k) / float64(profilePts)
			u1 := float64(k+1) / float64(profilePts)
			dst.addFlatQuad(rings[i][k], rings[i][kn], rings[i+1][kn], rings[i+1][k], u0, v0, u1, v1)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// mwtbBuildModern builds a tall utility 3-blade (or N-blade) tapered tubular steel wind turbine.
func mwtbBuildModern(opts mwtbOptions, rng *mwtbRNG, g *mwtbMeshGroups) {
	towerH := 18.0
	baseR := 0.95
	topR := 0.42

	// Bolted octagonal/cylindrical concrete foundation plinth grounded at y=0.
	g.foundation.addFrustum(0, 0, 0.0, 0.45, 1.85, 1.75, 12, true, true)
	g.foundation.addFrustum(0, 0, 0.45, 0.72, 1.40, 1.25, 16, false, true)
	// Anchor flange ring + foundation bolts.
	g.hardware.addFrustum(0, 0, 0.72, 0.84, 1.12, 1.12, 20, false, true)
	boltCount := 16
	boltPhase := rng.rangeF(0, math.Pi/float64(boltCount))
	for i := 0; i < boltCount; i++ {
		a := boltPhase + float64(i)/float64(boltCount)*2.0*math.Pi
		bx, bz := 1.04*math.Cos(a), 1.04*math.Sin(a)
		g.hardware.addFrustum(bx, bz, 0.84, 0.94, 0.04, 0.04, 6, false, true)
	}

	// Tapered tubular steel tower with 3 subtle bolted section seams.
	g.tower.addFrustum(0, 0, 0.72, towerH, baseR, topR, 24, false, true)
	for _, frac := range []float64{0.34, 0.67} {
		sy := 0.72 + (towerH-0.72)*frac
		sr := baseR + (topR-baseR)*frac + 0.025
		g.hardware.addFrustum(0, 0, sy-0.03, sy+0.03, sr, sr, 24, true, true)
	}

	// Steel access door and entry steps on +Z side of tower base.
	doorZ := baseR - 0.05
	g.hardware.addBox(mwtbVec3(0, 1.75, doorZ+0.04), mwtbVec3(0.68, 1.65, 0.14))
	g.hardware.addBox(mwtbVec3(0, 1.75, doorZ+0.11), mwtbVec3(0.56, 1.50, 0.04))
	g.hardware.addBox(mwtbVec3(0, 0.86, doorZ+0.28), mwtbVec3(0.84, 0.12, 0.44))
	g.hardware.addBox(mwtbVec3(0, 0.60, doorZ+0.52), mwtbVec3(0.84, 0.10, 0.34))

	// Yaw collar at top of tower.
	g.hardware.addFrustum(0, 0, towerH-0.18, towerH+0.12, topR+0.08, topR+0.08, 20, true, true)

	// Sleek fiberglass nacelle housing.
	hubY := towerH + 0.62
	nacelleCenter := mwtbVec3(0, hubY, -0.35)
	g.tower.addBox(nacelleCenter, mwtbVec3(1.18, 1.08, 2.75))
	// Rounded rear generator fairing and top cowling bevel.
	g.tower.addBox(mwtbVec3(0, hubY+0.56, -0.45), mwtbVec3(0.96, 0.16, 2.35))
	g.tower.addBox(mwtbVec3(0, hubY-0.05, -1.82), mwtbVec3(1.04, 0.90, 0.35))
	// Rear radiator louver grille.
	g.hardware.addBox(mwtbVec3(0, hubY+0.02, -2.01), mwtbVec3(0.76, 0.62, 0.06))

	// Anemometer and wind vane mast at rear of nacelle.
	g.hardware.addTube(mwtbVec3(0.28, hubY+0.64, -1.45), mwtbVec3(0.28, hubY+1.35, -1.45), 0.025, 0.02, 8, false, true)
	g.hardware.addTube(mwtbVec3(0.08, hubY+1.25, -1.45), mwtbVec3(0.48, hubY+1.25, -1.45), 0.015, 0.015, 6, true, true)
	g.hardware.addSphere(mwtbVec3(0.08, hubY+1.25, -1.45), 0.05, 8, 6)
	g.hardware.addSphere(mwtbVec3(0.48, hubY+1.25, -1.45), 0.05, 8, 6)

	// Aviation red warning beacon on top of nacelle.
	if opts.Beacon {
		g.hardware.addFrustum(-0.24, -1.35, hubY+0.64, hubY+1.05, 0.04, 0.035, 8, false, true)
		g.beacon.addSphere(mwtbVec3(-0.24, hubY+1.14, -1.35), 0.11, 12, 8)
	}

	// Rotor shaft & conical spinner hub facing +Z.
	hubPos := mwtbVec3(0, hubY, 1.25)
	g.hardware.addTube(mwtbVec3(0, hubY, 0.95), hubPos, 0.24, 0.24, 16, false, false)
	g.blade.addTube(mwtbVec3(0, hubY, 1.05), mwtbVec3(0, hubY, 1.65), 0.56, 0.34, 18, true, false)
	g.blade.addTube(mwtbVec3(0, hubY, 1.65), mwtbVec3(0, hubY, 2.08), 0.34, 0.05, 18, false, true)

	// Sculpted twisted airfoil rotor blades with red aviation warning tips.
	bladeLen := 7.6
	angleRad := opts.Angle * math.Pi / 180.0
	for i := 0; i < opts.Blades; i++ {
		az := angleRad + float64(i)/float64(opts.Blades)*2.0*math.Pi
		mwtbAddAirfoilBlade(hubPos, az, bladeLen, 0.68, 0.14, 0.26, 18.0, 4.0, 0.16, 14, g.blade, g.tip)
	}
}

// mwtbBuildOffshore builds a massive marine offshore monopile turbine with safety-yellow transition piece,
// boat-landing ladder cage, and service platform.
func mwtbBuildOffshore(opts mwtbOptions, rng *mwtbRNG, g *mwtbMeshGroups) {
	// Massive marine monopile & safety-yellow transition piece grounded at y=0.
	g.foundation.addFrustum(0, 0, 0.0, 4.8, 1.55, 1.48, 24, true, true)
	// Splash-zone reinforcement collar.
	g.hardware.addFrustum(0, 0, 0.0, 0.55, 1.68, 1.62, 24, true, true)
	// Circular service platform deck at top of transition piece.
	platY := 4.80
	platR := 2.45
	g.foundation.addFrustum(0, 0, platY-0.22, platY, platR, platR, 24, true, true)

	// Service platform handrail posts and dual horizontal guardrails.
	railH := 0.95
	postCount := 16
	for i := 0; i < postCount; i++ {
		a := float64(i) / float64(postCount) * 2.0 * math.Pi
		// Leave opening at +X for boat landing ladder.
		if math.Abs(math.Sin(a)) < 0.22 && math.Cos(a) > 0 {
			continue
		}
		px, pz := (platR-0.08)*math.Cos(a), (platR-0.08)*math.Sin(a)
		g.hardware.addFrustum(px, pz, platY, platY+railH, 0.035, 0.035, 6, false, true)
	}
	g.hardware.addTorus(mwtbVec3(0, platY+railH, 0), math3d.Vec3{X: 0, Y: 1, Z: 0}, platR-0.08, 0.032, 28, 6)
	g.hardware.addTorus(mwtbVec3(0, platY+railH*0.52, 0), math3d.Vec3{X: 0, Y: 1, Z: 0}, platR-0.08, 0.025, 28, 6)

	// Boat-landing fender tubes and caged access ladder on +X side.
	for _, zOff := range []float64{-0.52, 0.52} {
		g.foundation.addTube(mwtbVec3(1.95, 0.0, zOff), mwtbVec3(2.32, platY, zOff), 0.13, 0.13, 10, true, true)
		// Standoff struts into monopile.
		for _, sy := range []float64{1.2, 2.8, 4.2} {
			g.hardware.addTube(mwtbVec3(1.45, sy, zOff), mwtbVec3(2.15, sy, zOff), 0.07, 0.07, 8, false, false)
		}
	}
	// Ladder side rails and rungs.
	for _, zOff := range []float64{-0.22, 0.22} {
		g.hardware.addTube(mwtbVec3(2.05, 0.1, zOff), mwtbVec3(2.38, platY+0.6, zOff), 0.028, 0.028, 6, true, true)
	}
	for r := 0; r < 14; r++ {
		t := float64(r+1) / 15.0
		ry := 0.2 + t*(platY-0.1)
		rx := 2.05 + t*0.33
		g.hardware.addTube(mwtbVec3(rx, ry, -0.22), mwtbVec3(rx, ry, 0.22), 0.018, 0.018, 6, false, false)
	}
	// Safety cage hoops along upper half of ladder.
	for _, cy := range []float64{2.2, 3.0, 3.8, 4.6} {
		t := (cy - 0.1) / (platY + 0.5)
		cx := 2.05 + t*0.33 + 0.24
		g.hardware.addTorus(mwtbVec3(cx, cy, 0), math3d.Vec3{X: 0, Y: 1, Z: 0}, 0.34, 0.022, 14, 6)
	}

	// Tall offshore tubular steel tower above platform.
	towerTop := 23.5
	baseR := 1.25
	topR := 0.56
	g.tower.addFrustum(0, 0, platY, towerTop, baseR, topR, 24, false, true)
	// Access door on platform deck.
	g.hardware.addBox(mwtbVec3(0, platY+0.92, baseR-0.02), mwtbVec3(0.76, 1.75, 0.16))

	// Offshore heavy nacelle + helipad-style service hoist deck on top.
	hubY := towerTop + 0.80
	g.tower.addBox(mwtbVec3(0, hubY, -0.45), mwtbVec3(1.65, 1.48, 3.65))
	g.tower.addBox(mwtbVec3(0, hubY+0.78, -0.55), mwtbVec3(1.36, 0.18, 3.10))
	g.hardware.addBox(mwtbVec3(0, hubY+0.05, -2.30), mwtbVec3(1.15, 0.90, 0.08))
	// Rear service crane davit arm.
	davitX := 0.55 + rng.rangeF(-0.04, 0.04)
	g.foundation.addTube(mwtbVec3(davitX, hubY+0.84, -1.75), mwtbVec3(davitX, hubY+1.75, -1.75), 0.06, 0.05, 8, false, true)
	g.foundation.addTube(mwtbVec3(davitX, hubY+1.70, -1.75), mwtbVec3(davitX+0.85, hubY+1.95, -2.15), 0.045, 0.035, 8, false, true)

	if opts.Beacon {
		g.hardware.addFrustum(-0.42, -1.85, hubY+0.86, hubY+1.45, 0.045, 0.04, 8, false, true)
		g.beacon.addSphere(mwtbVec3(-0.42, hubY+1.58, -1.85), 0.14, 12, 8)
	}

	// Massive rotor hub & offshore blades.
	hubPos := mwtbVec3(0, hubY, 1.65)
	g.hardware.addTube(mwtbVec3(0, hubY, 1.32), hubPos, 0.34, 0.34, 18, false, false)
	g.blade.addTube(mwtbVec3(0, hubY, 1.42), mwtbVec3(0, hubY, 2.20), 0.78, 0.44, 20, true, false)
	g.blade.addTube(mwtbVec3(0, hubY, 2.20), mwtbVec3(0, hubY, 2.75), 0.44, 0.06, 20, false, true)

	bladeLen := 10.2
	angleRad := opts.Angle * math.Pi / 180.0
	for i := 0; i < opts.Blades; i++ {
		az := angleRad + float64(i)/float64(opts.Blades)*2.0*math.Pi
		mwtbAddAirfoilBlade(hubPos, az, bladeLen, 0.92, 0.18, 0.25, 19.0, 3.5, 0.18, 16, g.blade, g.tip)
	}
}

// mwtbBuildVertical builds an urban rooftop helical Darrieus vertical-axis wind turbine.
func mwtbBuildVertical(opts mwtbOptions, rng *mwtbRNG, g *mwtbMeshGroups) {
	// Concrete/steel rooftop mounting plinth grounded at y=0.
	g.foundation.addBox(mwtbVec3(0, 0.18, 0), mwtbVec3(1.65, 0.36, 1.65))
	g.hardware.addFrustum(0, 0, 0.36, 0.50, 0.56, 0.52, 16, false, true)

	// Base direct-drive generator drum housing.
	g.tower.addFrustum(0, 0, 0.50, 1.35, 0.44, 0.36, 20, false, true)
	g.hardware.addFrustum(0, 0, 1.35, 1.48, 0.38, 0.22, 16, false, true)

	// Central vertical steel mast.
	mastTop := 6.85
	g.tower.addFrustum(0, 0, 1.48, mastTop, 0.15, 0.11, 16, false, true)

	// Helical Darrieus S-blades rotating around Y axis.
	rotorBaseY := 2.05
	rotorH := 4.45
	rotorR := 1.42
	twistRad := (115.0 + rng.rangeF(-4.0, 4.0)) * math.Pi / 180.0
	angleRad := opts.Angle * math.Pi / 180.0

	for i := 0; i < opts.Blades; i++ {
		startA := angleRad + float64(i)/float64(opts.Blades)*2.0*math.Pi
		mwtbAddHelicalBlade(rotorBaseY, rotorH, rotorR, 0.34, 0.085, twistRad, startA, 18, g.blade, g.tip)

		// Lower, middle, and upper aerodynamic radial support arms connecting mast to helical blade.
		for _, frac := range []float64{0.10, 0.50, 0.90} {
			ay := rotorBaseY + frac*rotorH
			bow := 0.85 + 0.15*math.Sin(frac*math.Pi)
			aTheta := startA + frac*twistRad
			endP := mwtbVec3(rotorR*bow*math.Cos(aTheta), ay, rotorR*bow*math.Sin(aTheta))
			g.hardware.addTube(mwtbVec3(0, ay, 0), endP, 0.045, 0.032, 8, false, true)
		}
	}

	// Top aerodynamic cap and optional aviation beacon.
	g.tower.addFrustum(0, 0, mastTop, mastTop+0.25, 0.16, 0.08, 14, true, true)
	if opts.Beacon {
		g.beacon.addSphere(mwtbVec3(0, mastTop+0.34, 0), 0.10, 12, 8)
	}
}

// mwtbBuildPrairie builds a classic American galvanized steel lattice farm windmill pump
// with a multi-vane fan rotor (12 vanes at default blades=3) and tail vane rudder.
func mwtbBuildPrairie(opts mwtbOptions, rng *mwtbRNG, g *mwtbMeshGroups) {
	towerH := 8.8
	baseHalf := 1.35
	topHalf := 0.24

	// Four concrete corner pier footings grounded at y=0.
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		g.foundation.addBox(mwtbVec3(c[0]*baseHalf, 0.18, c[1]*baseHalf), mwtbVec3(0.42, 0.36, 0.42))
	}

	// Four tapered galvanized steel corner legs.
	legPos := func(cornerIdx int, frac float64) math3d.Vec3 {
		c := corners[cornerIdx]
		half := baseHalf*(1.0-frac) + topHalf*frac
		return mwtbVec3(c[0]*half, 0.34+frac*(towerH-0.34), c[1]*half)
	}
	for i := 0; i < 4; i++ {
		g.tower.addTube(legPos(i, 0), legPos(i, 1), 0.055, 0.04, 8, true, true)
	}

	// Horizontal girts and diagonal X-bracing across 5 lattice bays.
	bays := 5
	for b := 0; b < bays; b++ {
		f0 := float64(b) / float64(bays)
		f1 := float64(b+1) / float64(bays)
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			p00 := legPos(side, f0)
			p10 := legPos(next, f0)
			p01 := legPos(side, f1)
			p11 := legPos(next, f1)
			// Upper horizontal girt.
			g.hardware.addTube(p01, p11, 0.032, 0.032, 6, false, false)
			// X-braces.
			g.hardware.addTube(p00, p11, 0.020, 0.020, 6, false, false)
			g.hardware.addTube(p10, p01, 0.020, 0.020, 6, false, false)
		}
	}

	// Central vertical water pump rod and ground wellhead pump casing.
	g.hardware.addFrustum(0, 0, 0.0, 0.85, 0.14, 0.12, 10, true, true)
	g.hardware.addTube(mwtbVec3(0, 0.85, 0), mwtbVec3(0, towerH+0.45, 0), 0.035, 0.035, 8, false, false)
	// Pump spout pipe.
	g.hardware.addTube(mwtbVec3(0, 0.65, 0.10), mwtbVec3(0, 0.58, 0.55), 0.045, 0.04, 8, false, true)

	// Maintenance platform near top of lattice.
	platY := towerH - 0.65
	g.foundation.addBox(mwtbVec3(0, platY, 0), mwtbVec3(0.95, 0.08, 0.95))

	// Access ladder up +X face.
	for _, zOff := range []float64{-0.18, 0.18} {
		g.hardware.addTube(mwtbVec3(baseHalf+0.04, 0.1, zOff), mwtbVec3(topHalf+0.12, platY+0.3, zOff), 0.022, 0.022, 6, true, true)
	}
	for r := 0; r < 18; r++ {
		t := float64(r+1) / 19.0
		rx := (baseHalf+0.04)*(1.0-t) + (topHalf+0.12)*t
		ry := 0.1 + t*(platY+0.2)
		g.hardware.addTube(mwtbVec3(rx, ry, -0.18), mwtbVec3(rx, ry, 0.18), 0.014, 0.014, 6, false, false)
	}

	// Gearbox head at top of tower.
	hubY := towerH + 0.42
	g.tower.addBox(mwtbVec3(0, hubY, 0.05), mwtbVec3(0.42, 0.48, 0.72))

	// Tail vane boom and rudder fin extending toward -Z.
	tailYaw := rng.rangeF(-0.04, 0.04)
	g.hardware.addTube(mwtbVec3(0, hubY, -0.30), mwtbVec3(tailYaw, hubY+0.06, -2.45), 0.035, 0.025, 8, false, true)
	g.tip.addOrientedBox(
		mwtbVec3(tailYaw, hubY+0.12, -2.25),
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec3{X: 0.025, Y: 0.52, Z: 0.72},
	)

	if opts.Beacon {
		g.beacon.addSphere(mwtbVec3(0, hubY+0.34, -0.05), 0.075, 10, 8)
	}

	// Multi-vane farm windmill wheel (12 vanes when blades=3, scaling with blades*4).
	vaneCount := opts.Blades * 4
	wheelR := 1.95
	innerR := 0.58
	hubPos := mwtbVec3(0, hubY, 0.62)
	g.hardware.addTube(mwtbVec3(0, hubY, 0.35), hubPos, 0.09, 0.09, 12, false, true)
	g.hardware.addTorus(hubPos, math3d.Vec3{X: 0, Y: 0, Z: 1}, wheelR*0.92, 0.026, 28, 6)
	g.hardware.addTorus(hubPos, math3d.Vec3{X: 0, Y: 0, Z: 1}, innerR, 0.022, 20, 6)

	angleRad := opts.Angle * math.Pi / 180.0
	for i := 0; i < 6; i++ {
		sa := angleRad + float64(i)/6.0*2.0*math.Pi
		endP := mwtbVec3(wheelR*0.92*math.Cos(sa), hubY+wheelR*0.92*math.Sin(sa), 0.62)
		g.hardware.addTube(hubPos, endP, 0.022, 0.018, 6, false, false)
	}

	vanePitch := 28.0 * math.Pi / 180.0
	cosP, sinP := math.Cos(vanePitch), math.Sin(vanePitch)
	for i := 0; i < vaneCount; i++ {
		va := angleRad + float64(i)/float64(vaneCount)*2.0*math.Pi
		cosA, sinA := math.Cos(va), math.Sin(va)
		radDir := mwtbVec3(cosA, sinA, 0)
		tanDir := mwtbVec3(-sinA, cosA, 0)
		axialDir := math3d.Vec3{X: 0, Y: 0, Z: 1}
		bladeWidthDir := mwtbAdd3(mwtbScale3(tanDir, float32(cosP)), mwtbScale3(axialDir, float32(sinP)))
		bladeNormDir := mwtbAdd3(mwtbScale3(tanDir, float32(-sinP)), mwtbScale3(axialDir, float32(cosP)))

		midR := (innerR + wheelR) * 0.5
		center := mwtbAdd3(hubPos, mwtbScale3(radDir, float32(midR)))
		vaneW := (2.0 * math.Pi * midR / float64(vaneCount)) * 0.42
		vaneL := (wheelR - innerR) * 0.5

		// Alternating painted tip ring on outer portion.
		g.blade.addOrientedBox(center, bladeWidthDir, radDir, bladeNormDir, mwtbVec3(vaneW, vaneL*0.82, 0.014))
		tipCenter := mwtbAdd3(hubPos, mwtbScale3(radDir, float32(wheelR-0.12)))
		g.tip.addOrientedBox(tipCenter, bladeWidthDir, radDir, bladeNormDir, mwtbVec3(vaneW*1.08, 0.12, 0.016))
	}
}

// mwtbBuildMicro builds a compact off-grid rooftop/outpost 3-blade micro wind turbine
// on a guyed steel pole with battery/charge-controller box.
func mwtbBuildMicro(opts mwtbOptions, rng *mwtbRNG, g *mwtbMeshGroups) {
	poleH := 6.4
	// Compact concrete/steel mounting pad grounded at y=0.
	g.foundation.addBox(mwtbVec3(0, 0.10, 0), mwtbVec3(0.85, 0.20, 0.85))
	g.hardware.addFrustum(0, 0, 0.20, 0.30, 0.22, 0.18, 12, false, true)

	// Slender tubular mast pole.
	g.tower.addFrustum(0, 0, 0.28, poleH, 0.10, 0.065, 14, false, true)

	// Three guy wires anchored to ground stakes around the pole.
	guyAttachY := poleH * 0.66
	guyRadius := 2.15
	guyPhase := rng.rangeF(0, 2.0*math.Pi/3.0)
	g.hardware.addFrustum(0, 0, guyAttachY-0.06, guyAttachY+0.06, 0.12, 0.12, 12, true, true)
	for i := 0; i < 3; i++ {
		a := guyPhase + float64(i)/3.0*2.0*math.Pi
		ax, az := guyRadius*math.Cos(a), guyRadius*math.Sin(a)
		// Anchor concrete block & eyebolt stake.
		g.foundation.addBox(mwtbVec3(ax, 0.08, az), mwtbVec3(0.28, 0.16, 0.28))
		g.hardware.addTube(mwtbVec3(ax, 0.14, az), mwtbVec3(0.09*math.Cos(a), guyAttachY, 0.09*math.Sin(a)), 0.012, 0.012, 6, false, false)
	}

	// Off-grid weatherproof battery & charge-controller box mounted at base of pole.
	g.hardware.addBox(mwtbVec3(0.38, 0.56, 0.0), mwtbVec3(0.46, 0.68, 0.36))
	g.tip.addBox(mwtbVec3(0.62, 0.72, 0.0), mwtbVec3(0.02, 0.12, 0.22))
	// Conduit pipe from pole into battery box.
	g.hardware.addTube(mwtbVec3(0.08, 0.65, 0), mwtbVec3(0.18, 0.65, 0), 0.024, 0.024, 6, false, false)

	// Compact bullet-shaped generator nacelle and passive yaw tail fin.
	hubY := poleH + 0.16
	g.tower.addTube(mwtbVec3(0, hubY, -0.52), mwtbVec3(0, hubY, 0.36), 0.15, 0.17, 14, true, true)
	g.hardware.addTube(mwtbVec3(0, hubY, -0.52), mwtbVec3(0, hubY+0.04, -1.22), 0.026, 0.022, 8, false, true)
	g.tip.addBox(mwtbVec3(0, hubY+0.08, -1.10), mwtbVec3(0.03, 0.42, 0.48))

	if opts.Beacon {
		g.beacon.addSphere(mwtbVec3(0, hubY+0.22, -0.18), 0.055, 10, 8)
	}

	// Nose cone & micro airfoil blades.
	hubPos := mwtbVec3(0, hubY, 0.46)
	g.blade.addTube(mwtbVec3(0, hubY, 0.34), mwtbVec3(0, hubY, 0.72), 0.18, 0.03, 14, true, true)

	bladeLen := 1.85
	angleRad := opts.Angle * math.Pi / 180.0
	for i := 0; i < opts.Blades; i++ {
		az := angleRad + float64(i)/float64(opts.Blades)*2.0*math.Pi
		mwtbAddAirfoilBlade(hubPos, az, bladeLen, 0.20, 0.055, 0.24, 16.0, 5.0, 0.18, 10, g.blade, g.tip)
	}
}

// mwtbBuildScifi builds a futuristic ducted-shroud levitating ring-turbine energy spire
// with glowing cyan induction coils.
func mwtbBuildScifi(opts mwtbOptions, rng *mwtbRNG, g *mwtbMeshGroups) {
	// Hexagonal armored foundation plinth grounded at y=0.
	g.foundation.addFrustum(0, 0, 0.0, 0.55, 2.50, 2.20, 6, true, true)
	g.hardware.addFrustum(0, 0, 0.55, 0.90, 1.85, 1.55, 6, false, true)

	// Sculpted twin-fin armored pylon spire.
	shroudCenterY := 11.2
	shroudR := 3.65
	pylonTopY := shroudCenterY - shroudR + 0.35
	g.tower.addFrustum(0, 0, 0.90, pylonTopY, 1.15, 0.62, 8, false, true)

	// Side armored buttress fins along the pylon.
	for _, sx := range []float64{-1, 1} {
		g.hardware.addOrientedBox(
			mwtbVec3(sx*0.95, 3.8, 0),
			mwtbVec3(sx*0.12, 1.0, 0),
			mwtbVec3(-sx*1.0, 0.12, 0),
			math3d.Vec3{X: 0, Y: 0, Z: 1},
			mwtbVec3(3.1, 0.22, 0.42),
		)
	}

	// Vertical glowing energy conduits running up the pylon.
	for _, sx := range []float64{-0.52, 0.52} {
		g.beacon.addTube(mwtbVec3(sx, 1.1, 0.68), mwtbVec3(sx*0.72, pylonTopY-0.2, 0.48), 0.055, 0.045, 8, true, true)
	}

	// Aerodynamic ducted shroud ring centered at (0, shroudCenterY, 0) facing +Z.
	shroudCenter := mwtbVec3(0, shroudCenterY, 0)
	zAxis := math3d.Vec3{X: 0, Y: 0, Z: 1}
	g.tower.addTorus(shroudCenter, zAxis, shroudR, 0.42, 36, 12)
	// Front intake lip & rear diffuser trim rings.
	g.hardware.addTorus(mwtbVec3(0, shroudCenterY, 0.36), zAxis, shroudR+0.12, 0.14, 36, 8)
	g.hardware.addTorus(mwtbVec3(0, shroudCenterY, -0.36), zAxis, shroudR+0.18, 0.16, 36, 8)

	// Glowing cyan magnetic induction coils lining the inner shroud circumference.
	g.beacon.addTorus(mwtbVec3(0, shroudCenterY, 0.16), zAxis, shroudR-0.38, 0.075, 36, 8)
	g.beacon.addTorus(mwtbVec3(0, shroudCenterY, -0.16), zAxis, shroudR-0.38, 0.075, 36, 8)

	// Radial magnetic stator pylons holding the levitating induction hub.
	statorCount := 4
	statorPhase := math.Pi/4.0 + rng.rangeF(-0.02, 0.02)
	for i := 0; i < statorCount; i++ {
		a := statorPhase + float64(i)/float64(statorCount)*2.0*math.Pi
		cosA, sinA := math.Cos(a), math.Sin(a)
		pInner := mwtbVec3(0.68*cosA, shroudCenterY+0.68*sinA, -0.35)
		pOuter := mwtbVec3((shroudR-0.28)*cosA, shroudCenterY+(shroudR-0.28)*sinA, -0.20)
		g.hardware.addTube(pInner, pOuter, 0.09, 0.11, 8, false, false)
	}

	// Levitating central induction core & glowing energy ring.
	g.tower.addTube(mwtbVec3(0, shroudCenterY, -0.75), mwtbVec3(0, shroudCenterY, 0.85), 0.48, 0.34, 18, true, false)
	g.blade.addTube(mwtbVec3(0, shroudCenterY, 0.85), mwtbVec3(0, shroudCenterY, 1.35), 0.34, 0.05, 18, false, true)
	g.beacon.addTorus(mwtbVec3(0, shroudCenterY, 0.0), zAxis, 0.54, 0.065, 24, 8)

	// Ducted rotor blades sweeping cleanly inside the shroud radius.
	bladeLen := shroudR - 0.58
	angleRad := opts.Angle * math.Pi / 180.0
	for i := 0; i < opts.Blades; i++ {
		az := angleRad + float64(i)/float64(opts.Blades)*2.0*math.Pi
		mwtbAddAirfoilBlade(mwtbVec3(0, shroudCenterY, 0.15), az, bladeLen, 0.54, 0.24, 0.20, 24.0, 10.0, 0.16, 12, g.blade, g.tip)
	}

	// Crown antenna fin and optional aviation warning beacon at top of shroud.
	crownBaseY := shroudCenterY + shroudR + 0.38
	g.hardware.addFrustum(0, 0, crownBaseY, crownBaseY+0.85, 0.10, 0.04, 8, false, true)
	if opts.Beacon {
		g.beacon.addSphere(mwtbVec3(0, crownBaseY+0.96, 0), 0.14, 12, 8)
	}
}

// ---------------------------------------------------------------------------
// Materials & Finish Palettes
// ---------------------------------------------------------------------------

type mwtbPalette struct {
	towerColor      [3]float32
	towerRough      float32
	towerMetal      float32
	bladeColor      [3]float32
	bladeRough      float32
	bladeMetal      float32
	tipColor        [3]float32
	tipRough        float32
	tipMetal        float32
	foundationColor [3]float32
	foundationRough float32
	foundationMetal float32
	hardwareColor   [3]float32
	hardwareRough   float32
	hardwareMetal   float32
	beaconColor     [3]float32
	beaconEmissive  [3]float32
}

func mwtbPaletteForFinish(finish string) mwtbPalette {
	switch finish {
	case "offshore":
		return mwtbPalette{
			towerColor:      [3]float32{0.82, 0.85, 0.88},
			towerRough:      0.34,
			towerMetal:      0.22,
			bladeColor:      [3]float32{0.86, 0.88, 0.90},
			bladeRough:      0.28,
			bladeMetal:      0.04,
			tipColor:        [3]float32{0.78, 0.08, 0.06},
			tipRough:        0.34,
			tipMetal:        0.04,
			foundationColor: [3]float32{0.92, 0.66, 0.04}, // Safety-yellow marine transition piece
			foundationRough: 0.40,
			foundationMetal: 0.25,
			hardwareColor:   [3]float32{0.20, 0.23, 0.26},
			hardwareRough:   0.46,
			hardwareMetal:   0.78,
			beaconColor:     [3]float32{0.95, 0.08, 0.05},
			beaconEmissive:  [3]float32{2.60, 0.18, 0.10},
		}
	case "weathered":
		return mwtbPalette{
			towerColor:      [3]float32{0.62, 0.60, 0.56},
			towerRough:      0.66,
			towerMetal:      0.30,
			bladeColor:      [3]float32{0.68, 0.66, 0.61},
			bladeRough:      0.56,
			bladeMetal:      0.08,
			tipColor:        [3]float32{0.58, 0.16, 0.11},
			tipRough:        0.62,
			tipMetal:        0.08,
			foundationColor: [3]float32{0.40, 0.39, 0.36},
			foundationRough: 0.88,
			foundationMetal: 0.02,
			hardwareColor:   [3]float32{0.34, 0.22, 0.16}, // Rusted dark steel
			hardwareRough:   0.72,
			hardwareMetal:   0.62,
			beaconColor:     [3]float32{0.90, 0.12, 0.06},
			beaconEmissive:  [3]float32{2.20, 0.24, 0.10},
		}
	case "galvanized":
		return mwtbPalette{
			towerColor:      [3]float32{0.56, 0.60, 0.63},
			towerRough:      0.44,
			towerMetal:      0.78,
			bladeColor:      [3]float32{0.64, 0.67, 0.70},
			bladeRough:      0.38,
			bladeMetal:      0.82,
			tipColor:        [3]float32{0.68, 0.14, 0.09}, // Barn red tail & vane tips
			tipRough:        0.52,
			tipMetal:        0.18,
			foundationColor: [3]float32{0.46, 0.45, 0.42},
			foundationRough: 0.86,
			foundationMetal: 0.02,
			hardwareColor:   [3]float32{0.28, 0.31, 0.34},
			hardwareRough:   0.52,
			hardwareMetal:   0.82,
			beaconColor:     [3]float32{0.95, 0.10, 0.06},
			beaconEmissive:  [3]float32{2.40, 0.20, 0.10},
		}
	case "scifi":
		return mwtbPalette{
			towerColor:      [3]float32{0.18, 0.22, 0.28},
			towerRough:      0.28,
			towerMetal:      0.68,
			bladeColor:      [3]float32{0.78, 0.84, 0.90},
			bladeRough:      0.22,
			bladeMetal:      0.42,
			tipColor:        [3]float32{0.06, 0.72, 0.88}, // Cyan accent tips
			tipRough:        0.24,
			tipMetal:        0.30,
			foundationColor: [3]float32{0.12, 0.14, 0.18},
			foundationRough: 0.48,
			foundationMetal: 0.58,
			hardwareColor:   [3]float32{0.10, 0.12, 0.15},
			hardwareRough:   0.38,
			hardwareMetal:   0.85,
			beaconColor:     [3]float32{0.12, 0.90, 1.00}, // Glowing cyan induction coils
			beaconEmissive:  [3]float32{0.25, 2.40, 3.00},
		}
	default: // "white"
		return mwtbPalette{
			towerColor:      [3]float32{0.86, 0.88, 0.90},
			towerRough:      0.32,
			towerMetal:      0.18,
			bladeColor:      [3]float32{0.92, 0.93, 0.94},
			bladeRough:      0.26,
			bladeMetal:      0.04,
			tipColor:        [3]float32{0.82, 0.08, 0.06},
			tipRough:        0.34,
			tipMetal:        0.04,
			foundationColor: [3]float32{0.48, 0.49, 0.48},
			foundationRough: 0.86,
			foundationMetal: 0.02,
			hardwareColor:   [3]float32{0.22, 0.25, 0.28},
			hardwareRough:   0.46,
			hardwareMetal:   0.76,
			beaconColor:     [3]float32{0.96, 0.08, 0.05},
			beaconEmissive:  [3]float32{2.60, 0.18, 0.10},
		}
	}
}

// ---------------------------------------------------------------------------
// Scene Assembly & GLB Export
// ---------------------------------------------------------------------------

func mwtbBuildModel(rawOpts mwtbOptions) (*scenemodel.Built, mwtbReport, error) {
	opts, err := mwtbNormalizeOptions(rawOpts)
	if err != nil {
		return nil, mwtbReport{}, err
	}

	g := &mwtbMeshGroups{
		tower:      &mwtbSubmesh{},
		blade:      &mwtbSubmesh{},
		tip:        &mwtbSubmesh{},
		foundation: &mwtbSubmesh{},
		hardware:   &mwtbSubmesh{},
		beacon:     &mwtbSubmesh{},
	}
	rng := mwtbNewRNG(opts.Seed)

	switch opts.Preset {
	case "modern":
		mwtbBuildModern(opts, rng, g)
	case "offshore":
		mwtbBuildOffshore(opts, rng, g)
	case "vertical":
		mwtbBuildVertical(opts, rng, g)
	case "prairie":
		mwtbBuildPrairie(opts, rng, g)
	case "micro":
		mwtbBuildMicro(opts, rng, g)
	case "scifi":
		mwtbBuildScifi(opts, rng, g)
	}

	allMeshes := []*mwtbSubmesh{g.tower, g.blade, g.tip, g.foundation, g.hardware, g.beacon}

	// Ground cleanly at y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, m := range allMeshes {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	scaleF := float32(opts.Scale)
	yShift := float32(-minY)
	for _, m := range allMeshes {
		for i := range m.positions {
			v := m.positions[i]
			m.positions[i] = math3d.Vec3{
				X: v.X * scaleF,
				Y: (v.Y + yShift) * scaleF,
				Z: v.Z * scaleF,
			}
		}
	}

	pal := mwtbPaletteForFinish(opts.Finish)
	type mwtbPartSpec struct {
		mesh *mwtbSubmesh
		mat  scenemodel.Material
	}
	specs := []mwtbPartSpec{
		{
			mesh: g.tower,
			mat: scenemodel.Material{
				Name:      "windturbine_tower",
				BaseColor: math3d.Vec4{X: pal.towerColor[0], Y: pal.towerColor[1], Z: pal.towerColor[2], W: 1},
				Roughness: pal.towerRough,
				Metallic:  pal.towerMetal,
			},
		},
		{
			mesh: g.blade,
			mat: scenemodel.Material{
				Name:      "windturbine_blade",
				BaseColor: math3d.Vec4{X: pal.bladeColor[0], Y: pal.bladeColor[1], Z: pal.bladeColor[2], W: 1},
				Roughness: pal.bladeRough,
				Metallic:  pal.bladeMetal,
			},
		},
		{
			mesh: g.tip,
			mat: scenemodel.Material{
				Name:        "windturbine_tip",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: pal.tipColor[0], Y: pal.tipColor[1], Z: pal.tipColor[2], W: 1},
				Roughness:   pal.tipRough,
				Metallic:    pal.tipMetal,
			},
		},
		{
			mesh: g.foundation,
			mat: scenemodel.Material{
				Name:      "windturbine_foundation",
				BaseColor: math3d.Vec4{X: pal.foundationColor[0], Y: pal.foundationColor[1], Z: pal.foundationColor[2], W: 1},
				Roughness: pal.foundationRough,
				Metallic:  pal.foundationMetal,
			},
		},
		{
			mesh: g.hardware,
			mat: scenemodel.Material{
				Name:      "windturbine_hardware",
				BaseColor: math3d.Vec4{X: pal.hardwareColor[0], Y: pal.hardwareColor[1], Z: pal.hardwareColor[2], W: 1},
				Roughness: pal.hardwareRough,
				Metallic:  pal.hardwareMetal,
			},
		},
		{
			mesh: g.beacon,
			mat: scenemodel.Material{
				Name:      "windturbine_beacon",
				BaseColor: math3d.Vec4{X: pal.beaconColor[0], Y: pal.beaconColor[1], Z: pal.beaconColor[2], W: 1},
				Roughness: 0.16,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: pal.beaconEmissive[0], Y: pal.beaconEmissive[1], Z: pal.beaconEmissive[2]},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 || len(sp.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sp.mesh.positions, sp.mesh.normals, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("windturbine")
	if err := root.AddChild(node); err != nil {
		return nil, mwtbReport{}, fmt.Errorf("gen mesh windturbine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"windturbine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "windturbine",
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

	rep := mwtbReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Blades:    opts.Blades,
		Angle:     opts.Angle,
		Beacon:    opts.Beacon,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwtbCleanVec3(bMin),
		BoundsMax: mwtbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwtbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mwtbWriteGLB(outPath string, opts mwtbOptions) (mwtbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwtbReport{}, errors.New("gen mesh windturbine: output path is required")
	}

	built, rep, err := mwtbBuildModel(opts)
	if err != nil {
		return mwtbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwtbReport{}, fmt.Errorf("gen mesh windturbine: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwtbReport{}, fmt.Errorf("gen mesh windturbine: mkdir: %w", err)
	}
	if err := mwtbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwtbReport{}, fmt.Errorf("gen mesh windturbine: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwtbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwindturbine-*.tmp")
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
