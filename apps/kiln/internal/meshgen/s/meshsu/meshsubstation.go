package meshsu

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
	msbsDefaultPreset = "yard"
	msbsDefaultScale  = 1.0
	msbsDefaultFence  = false
	msbsDefaultWires  = true
	msbsDefaultGlow   = true
	msbsDefaultFinish = "industrial"
	msbsDefaultSeed   = int64(1)

	msbsEmissiveScale = float32(3.4)
)

var MeshsubstationCommand = &clikit.Command{
	Name:    "meshsubstation",
	Summary: "Generate procedural high-voltage electrical substation, transformer, switchgear, padmount, and Tesla relay GLBs",
	Define:  msbsDefine,
}

type msbsOptions struct {
	Preset string
	Scale  float64
	Fence  bool
	Wires  bool
	Glow   bool
	Finish string
	Seed   int64
}

type msbsReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Fence       bool       `json:"fence"`
	Wires       bool       `json:"wires"`
	Glow        bool       `json:"glow"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Bytes       int        `json:"bytes,omitempty"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msbsResult struct {
	clikit.Result
	msbsReport
}

func msbsPresets() []string {
	return []string{"yard", "transformer", "switchgear", "padmount", "tesla", "fenced"}
}

func msbsFinishes() []string {
	return []string{"industrial", "green", "galvanized", "rusted", "scifi"}
}

func msbsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		fence   bool
		wires   bool
		glow    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", msbsDefaultPreset,
		fmt.Sprintf("substation `style`: %s", strings.Join(msbsPresets(), ", ")))
	fs.Float64Var(&scale, "scale", msbsDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&fence, "fence", msbsDefaultFence, "include perimeter chain-link security fence")
	fs.BoolVar(&wires, "wires", msbsDefaultWires, "include overhead catenary busbar cables")
	fs.BoolVar(&glow, "lit", msbsDefaultGlow, "include glowing status and arc indicators")
	fs.StringVar(&finish, "finish", msbsDefaultFinish,
		fmt.Sprintf("surface `finish`: %s", strings.Join(msbsFinishes(), ", ")))
	fs.Int64Var(&seed, "seed", msbsDefaultSeed, "deterministic PRNG `seed` for structural and wire variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh substation takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh substation needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !msbsValidPreset(preset) {
			return clikit.Usagef("-style must be %s, got %q", strings.Join(msbsPresets(), ", "), preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !msbsValidFinish(finish) {
			return clikit.Usagef("-finish must be %s, got %q", strings.Join(msbsFinishes(), ", "), finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := msbsOptions{
			Preset: preset,
			Scale:  scale,
			Fence:  fence,
			Wires:  wires,
			Glow:   glow,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := msbsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msbsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsubstation"},
			msbsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, fence=%t, wires=%t, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Fence, rep.Wires, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msbsValidPreset(p string) bool {
	switch p {
	case "yard", "transformer", "switchgear", "padmount", "tesla", "fenced":
		return true
	default:
		return false
	}
}

func msbsValidFinish(f string) bool {
	switch f {
	case "industrial", "green", "galvanized", "rusted", "scifi":
		return true
	default:
		return false
	}
}

// --- Deterministic PRNG ---

type msbsRNG struct {
	state uint64
}

func msbsNewRNG(seed int64) *msbsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &msbsRNG{state: s}
}

func (r *msbsRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *msbsRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *msbsRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Submesh & geometry helpers ---

type msbsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msbsMats struct {
	tank     *msbsSubmesh
	ceramic  *msbsSubmesh
	gantry   *msbsSubmesh
	concrete *msbsSubmesh
	cable    *msbsSubmesh
	hazard   *msbsSubmesh
	copper   *msbsSubmesh
	glow     *msbsSubmesh
}

func msbsNewMats() *msbsMats {
	return &msbsMats{
		tank:     &msbsSubmesh{},
		ceramic:  &msbsSubmesh{},
		gantry:   &msbsSubmesh{},
		concrete: &msbsSubmesh{},
		cable:    &msbsSubmesh{},
		hazard:   &msbsSubmesh{},
		copper:   &msbsSubmesh{},
		glow:     &msbsSubmesh{},
	}
}

func (m *msbsMats) all() []*msbsSubmesh {
	return []*msbsSubmesh{m.tank, m.ceramic, m.gantry, m.concrete, m.cable, m.hazard, m.copper, m.glow}
}

func msbsV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func msbsV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func msbsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msbsCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func (s *msbsSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n, n, n, n)
	s.uvs = append(s.uvs, uv0, uv1, uv2, uv3)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

// addBox appends an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (s *msbsSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-7 || dy < 1e-7 || dz < 1e-7 {
		return
	}
	u00, u10, u11, u01 := msbsV2(0, 0), msbsV2(1, 0), msbsV2(1, 1), msbsV2(0, 1)

	// +Z front
	s.addQuad(msbsV3(x0, y0, z1), msbsV3(x1, y0, z1), msbsV3(x1, y1, z1), msbsV3(x0, y1, z1), msbsV3(0, 0, 1), u00, u10, u11, u01)
	// -Z back
	s.addQuad(msbsV3(x1, y0, z0), msbsV3(x0, y0, z0), msbsV3(x0, y1, z0), msbsV3(x1, y1, z0), msbsV3(0, 0, -1), u00, u10, u11, u01)
	// +X right
	s.addQuad(msbsV3(x1, y0, z1), msbsV3(x1, y0, z0), msbsV3(x1, y1, z0), msbsV3(x1, y1, z1), msbsV3(1, 0, 0), u00, u10, u11, u01)
	// -X left
	s.addQuad(msbsV3(x0, y0, z0), msbsV3(x0, y0, z1), msbsV3(x0, y1, z1), msbsV3(x0, y1, z0), msbsV3(-1, 0, 0), u00, u10, u11, u01)
	// +Y top
	s.addQuad(msbsV3(x0, y1, z1), msbsV3(x1, y1, z1), msbsV3(x1, y1, z0), msbsV3(x0, y1, z0), msbsV3(0, 1, 0), u00, u10, u11, u01)
	// -Y bottom
	s.addQuad(msbsV3(x0, y0, z0), msbsV3(x1, y0, z0), msbsV3(x1, y0, z1), msbsV3(x0, y0, z1), msbsV3(0, -1, 0), u00, u10, u11, u01)
}

func (s *msbsSubmesh) addBoxCenter(cx, cy, cz, sx, sy, sz float64) {
	s.addBox(cx-sx*0.5, cy-sy*0.5, cz-sz*0.5, cx+sx*0.5, cy+sy*0.5, cz+sz*0.5)
}

// addCylinderY appends a vertical frustum/cylinder centered at (cx, cz) from y0 to y1.
func (s *msbsSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		r0, r1 = r1, r0
	}
	h := y1 - y0
	if h < 1e-7 {
		return
	}

	dr := r0 - r1
	slopeLen := math.Sqrt(h*h + dr*dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, nz := ca*nr, sa*nr
		n := msbsV3(nx, ny, nz)
		s.positions = append(s.positions, msbsV3(cx+ca*r0, y0, cz+sa*r0))
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, msbsV2(u, 0))
		s.positions = append(s.positions, msbsV3(cx+ca*r1, y1, cz+sa*r1))
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, msbsV2(u, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i3, i2, i0, i1, i3)
	}

	// Top cap
	if r1 > 1e-6 {
		cIdx := uint32(len(s.positions))
		s.positions = append(s.positions, msbsV3(cx, y1, cz))
		s.normals = append(s.normals, msbsV3(0, 1, 0))
		s.uvs = append(s.uvs, msbsV2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, msbsV3(cx+ca*r1, y1, cz+sa*r1))
			s.normals = append(s.normals, msbsV3(0, 1, 0))
			s.uvs = append(s.uvs, msbsV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+uint32(i+2), cIdx+uint32(i+1))
		}
	}

	// Bottom cap
	if r0 > 1e-6 {
		cIdx := uint32(len(s.positions))
		s.positions = append(s.positions, msbsV3(cx, y0, cz))
		s.normals = append(s.normals, msbsV3(0, -1, 0))
		s.uvs = append(s.uvs, msbsV2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, msbsV3(cx+ca*r0, y0, cz+sa*r0))
			s.normals = append(s.normals, msbsV3(0, -1, 0))
			s.uvs = append(s.uvs, msbsV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+uint32(i+1), cIdx+uint32(i+2))
		}
	}
}

// addCylinderBetween appends a cylindrical strut or pipe connecting (ax,ay,az) to (bx,by,bz).
func (s *msbsSubmesh) addCylinderBetween(ax, ay, az, bx, by, bz, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length

	// Build orthonormal basis (rx,ry,rz), (fx,fy,fz) perpendicular to u.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	rx, ry, rz := msbsCross3(ux, uy, uz, refX, refY, refZ)
	rx, ry, rz = msbsNormalize3(rx, ry, rz)
	fx, fy, fz := msbsCross3(ux, uy, uz, rx, ry, rz)
	fx, fy, fz = msbsNormalize3(fx, fy, fz)

	dr := r0 - r1
	slopeLen := math.Sqrt(length*length + dr*dr)
	nu := dr / slopeLen
	nr := length / slopeLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radX := ca*rx + sa*fx
		radY := ca*ry + sa*fy
		radZ := ca*rz + sa*fz

		nx, ny, nz := msbsNormalize3(radX*nr+ux*nu, radY*nr+uy*nu, radZ*nr+uz*nu)
		n := msbsV3(nx, ny, nz)

		s.positions = append(s.positions, msbsV3(ax+radX*r0, ay+radY*r0, az+radZ*r0))
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, msbsV2(u, 0))

		s.positions = append(s.positions, msbsV3(bx+radX*r1, by+radY*r1, bz+radZ*r1))
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, msbsV2(u, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}

	// End caps
	if r1 > 1e-6 {
		cIdx := uint32(len(s.positions))
		un := msbsV3(ux, uy, uz)
		s.positions = append(s.positions, msbsV3(bx, by, bz))
		s.normals = append(s.normals, un)
		s.uvs = append(s.uvs, msbsV2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radX := ca*rx + sa*fx
			radY := ca*ry + sa*fy
			radZ := ca*rz + sa*fz
			s.positions = append(s.positions, msbsV3(bx+radX*r1, by+radY*r1, bz+radZ*r1))
			s.normals = append(s.normals, un)
			s.uvs = append(s.uvs, msbsV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+uint32(i+1), cIdx+uint32(i+2))
		}
	}
	if r0 > 1e-6 {
		cIdx := uint32(len(s.positions))
		un := msbsV3(-ux, -uy, -uz)
		s.positions = append(s.positions, msbsV3(ax, ay, az))
		s.normals = append(s.normals, un)
		s.uvs = append(s.uvs, msbsV2(0.5, 0.5))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radX := ca*rx + sa*fx
			radY := ca*ry + sa*fy
			radZ := ca*rz + sa*fz
			s.positions = append(s.positions, msbsV3(ax+radX*r0, ay+radY*r0, az+radZ*r0))
			s.normals = append(s.normals, un)
			s.uvs = append(s.uvs, msbsV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+uint32(i+2), cIdx+uint32(i+1))
		}
	}
}

// addTorusY appends a horizontal torus centered at (cx, cy, cz) around the Y axis.
func (s *msbsSubmesh) addTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	base := uint32(len(s.positions))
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
			px := cx + rr*ct
			py := cy + minorR*sp
			pz := cz + rr*st

			nx, ny, nz := msbsNormalize3(cp*ct, sp, cp*st)
			s.positions = append(s.positions, msbsV3(px, py, pz))
			s.normals = append(s.normals, msbsV3(nx, ny, nz))
			s.uvs = append(s.uvs, msbsV2(u, v))
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			s.indices = append(s.indices, a, c, b, a, d, c)
		}
	}
}

// addSphere appends a UV sphere centered at (cx, cy, cz).
func (s *msbsSubmesh) addSphere(cx, cy, cz, radius float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(s.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for g := 0; g <= segs; g++ {
			u := float64(g) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			s.positions = append(s.positions, msbsV3(cx+nx*radius, cy+ny*radius, cz+nz*radius))
			s.normals = append(s.normals, msbsV3(nx, ny, nz))
			s.uvs = append(s.uvs, msbsV2(u, v))
		}
	}
	for r := 0; r < rings; r++ {
		for g := 0; g < segs; g++ {
			a := base + uint32(r)*stride + uint32(g)
			b := a + stride
			c := b + 1
			d := a + 1
			s.indices = append(s.indices, a, c, b, a, d, c)
		}
	}
}

// addCatenary appends a sagging cable between two points.
func (s *msbsSubmesh) addCatenary(ax, ay, az, bx, by, bz, sag, radius float64, steps, segs int) {
	if steps < 4 {
		steps = 4
	}
	px, py, pz := ax, ay, az
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		nx := ax + (bx-ax)*t
		ny := ay + (by-ay)*t - 4.0*sag*t*(1.0-t)
		nz := az + (bz-az)*t
		s.addCylinderBetween(px, py, pz, nx, ny, nz, radius, radius, segs)
		px, py, pz = nx, ny, nz
	}
}

// --- Reusable substation assemblies ---

// msbsAddRibbedBushing builds a ribbed ceramic high-voltage insulator from A to B with petticoat sheds and metal end caps.
func msbsAddRibbedBushing(mats *msbsMats, ax, ay, az, bx, by, bz, baseR, shedR float64, sheds int) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	// Base flange collar
	mats.gantry.addCylinderBetween(ax, ay, az, ax+dx*0.10, ay+dy*0.10, az+dz*0.10, baseR*1.25, baseR*1.15, 10)
	// Ceramic core shaft
	mats.ceramic.addCylinderBetween(ax+dx*0.08, ay+dy*0.08, az+dz*0.08, ax+dx*0.88, ay+dy*0.88, az+dz*0.88, baseR*0.72, baseR*0.58, 10)
	// Stacked petticoat ceramic sheds
	if sheds < 3 {
		sheds = 3
	}
	for i := 0; i < sheds; i++ {
		t0 := 0.14 + float64(i)/float64(sheds)*0.70
		tMid := t0 + 0.028
		t1 := t0 + 0.052
		taper := 1.0 - 0.18*float64(i)/float64(sheds)
		rOut := shedR * taper
		rCore := baseR * 0.72 * taper
		mats.ceramic.addCylinderBetween(
			ax+dx*t0, ay+dy*t0, az+dz*t0,
			ax+dx*tMid, ay+dy*tMid, az+dz*tMid,
			rCore, rOut, 10,
		)
		mats.ceramic.addCylinderBetween(
			ax+dx*tMid, ay+dy*tMid, az+dz*tMid,
			ax+dx*t1, ay+dy*t1, az+dz*t1,
			rOut, rCore*0.95, 10,
		)
	}
	// Top metal terminal cap and clamp lug
	mats.gantry.addCylinderBetween(ax+dx*0.88, ay+dy*0.88, az+dz*0.88, bx, by, bz, baseR*0.62, baseR*0.42, 10)
	mats.copper.addSphere(bx, by, bz, baseR*0.52, 6, 8)
}

// msbsAddHazardSign adds a yellow/black high-voltage warning placard mounted on a post or surface.
func msbsAddHazardSign(mats *msbsMats, cx, y0, cz, width, height float64, facingZ float64, withPost bool) {
	thickness := 0.025
	signY := y0
	if withPost {
		postH := 1.25
		mats.gantry.addCylinderY(cx, y0, y0+postH, cz, 0.032, 0.032, 8)
		signY = y0 + postH - height*0.35
	}
	// Outer yellow warning plate
	mats.hazard.addBoxCenter(cx, signY+height*0.5, cz, width, height, thickness)
	// Dark inner border frame & lightning-bolt silhouette accent
	zOff := facingZ * (thickness*0.5 + 0.008)
	barT := 0.025
	mats.cable.addBoxCenter(cx, signY+height-barT*0.7, cz+zOff, width*0.88, barT, 0.012)
	mats.cable.addBoxCenter(cx, signY+barT*0.7, cz+zOff, width*0.88, barT, 0.012)
	// Stylized diagonal bolt bars in center
	mats.cable.addCylinderBetween(cx-width*0.10, signY+height*0.76, cz+zOff, cx+width*0.06, signY+height*0.52, cz+zOff, 0.018, 0.014, 6)
	mats.cable.addCylinderBetween(cx+width*0.06, signY+height*0.52, cz+zOff, cx-width*0.04, signY+height*0.50, cz+zOff, 0.014, 0.014, 6)
	mats.cable.addCylinderBetween(cx-width*0.04, signY+height*0.50, cz+zOff, cx+width*0.08, signY+height*0.24, cz+zOff, 0.014, 0.010, 6)
}

// msbsAddTransformerCore builds a heavy industrial 3-phase oil-cooled transformer at (cx, y0, cz).
// Returns the 3 HV bushing tip positions (for catenary wire attachment).
func msbsAddTransformerCore(mats *msbsMats, rng *msbsRNG, cx, y0, cz, scaleW, scaleH float64, glow bool) [3][3]float64 {
	// Steel mounting skid I-beams
	skidH := 0.18 * scaleH
	tankW := 3.2 * scaleW
	tankD := 1.85 * scaleW
	tankH := 2.35 * scaleH
	tankY0 := y0 + skidH
	tankY1 := tankY0 + tankH

	mats.gantry.addBoxCenter(cx, y0+skidH*0.5, cz-tankD*0.36, tankW*1.08, skidH, 0.22*scaleW)
	mats.gantry.addBoxCenter(cx, y0+skidH*0.5, cz+tankD*0.36, tankW*1.08, skidH, 0.22*scaleW)

	// Main steel transformer tank body + top flange lip
	mats.tank.addBoxCenter(cx, tankY0+tankH*0.5, cz, tankW, tankH, tankD)
	mats.tank.addBoxCenter(cx, tankY1+0.05*scaleH, cz, tankW*1.05, 0.10*scaleH, tankD*1.05)

	// Structural vertical stiffener ribs on tank sides
	for _, side := range []float64{-1, 1} {
		for i := -2; i <= 2; i++ {
			rx := cx + float64(i)*tankW*0.21
			mats.tank.addBoxCenter(rx, tankY0+tankH*0.5, cz+side*(tankD*0.5+0.03*scaleW), 0.07*scaleW, tankH*0.92, 0.06*scaleW)
		}
	}

	// Oil cooling radiator fin banks on both +Z and -Z faces
	bankCount := 3
	finsPerBank := 5
	for _, side := range []float64{-1, 1} {
		zBase := cz + side*(tankD*0.5)
		zPipe := zBase + side*(0.38*scaleW)
		for b := 0; b < bankCount; b++ {
			bx := cx + (float64(b)-1.0)*(tankW*0.30)
			// Upper and lower oil manifold pipes connecting tank to radiator bank
			mats.tank.addCylinderBetween(bx, tankY1-0.32*scaleH, zBase, bx, tankY1-0.32*scaleH, zPipe, 0.07*scaleW, 0.07*scaleW, 8)
			mats.tank.addCylinderBetween(bx, tankY0+0.32*scaleH, zBase, bx, tankY0+0.32*scaleH, zPipe, 0.07*scaleW, 0.07*scaleW, 8)
			// Header manifold bars
			mats.tank.addBoxCenter(bx, tankY1-0.32*scaleH, zPipe, 0.68*scaleW, 0.09*scaleH, 0.09*scaleW)
			mats.tank.addBoxCenter(bx, tankY0+0.32*scaleH, zPipe, 0.68*scaleW, 0.09*scaleH, 0.09*scaleW)
			// Individual vertical radiator cooling fins
			for f := 0; f < finsPerBank; f++ {
				fx := bx + (float64(f)-float64(finsPerBank-1)*0.5)*(0.13*scaleW)
				mats.tank.addBoxCenter(fx, tankY0+tankH*0.50, zPipe+side*(0.16*scaleW), 0.028*scaleW, tankH*0.74, 0.44*scaleW)
			}
		}
	}

	// Cylindrical oil conservator expansion tank mounted above the main tank
	consY := tankY1 + 0.78*scaleH
	consZ := cz - tankD*0.26
	consR := 0.34 * scaleW
	consHalfLen := tankW * 0.38
	mats.tank.addCylinderBetween(cx-consHalfLen, consY, consZ, cx+consHalfLen, consY, consZ, consR, consR, 14)
	// Support brackets
	for _, sx := range []float64{-consHalfLen * 0.65, consHalfLen * 0.65} {
		mats.gantry.addCylinderBetween(cx+sx, tankY1+0.06*scaleH, consZ-0.15*scaleW, cx+sx, consY-consR*0.65, consZ, 0.045*scaleW, 0.045*scaleW, 6)
		mats.gantry.addCylinderBetween(cx+sx, tankY1+0.06*scaleH, consZ+0.15*scaleW, cx+sx, consY-consR*0.65, consZ, 0.045*scaleW, 0.045*scaleW, 6)
	}
	// Buchholz relay pipe & breather pipe
	mats.gantry.addCylinderBetween(cx+0.25*scaleW, tankY1+0.08*scaleH, consZ+0.12*scaleW, cx+0.25*scaleW, consY-consR*0.8, consZ, 0.055*scaleW, 0.055*scaleW, 8)
	mats.cable.addCylinderBetween(cx-consHalfLen, consY, consZ, cx-consHalfLen-0.18*scaleW, tankY0+tankH*0.45, consZ, 0.025*scaleW, 0.025*scaleW, 6)
	// End sight gauge
	mats.ceramic.addCylinderBetween(cx+consHalfLen, consY, consZ, cx+consHalfLen+0.05*scaleW, consY, consZ, consR*0.45, consR*0.45, 10)

	// Control / marshalling cabinet on the +X end of the transformer
	cabX := cx + tankW*0.5 + 0.24*scaleW
	cabY := tankY0 + tankH*0.42
	mats.tank.addBoxCenter(cabX, cabY, cz, 0.44*scaleW, 1.15*scaleH, 0.82*scaleW)
	mats.gantry.addBoxCenter(cabX+0.23*scaleW, cabY, cz+0.28*scaleW, 0.04*scaleW, 0.18*scaleH, 0.04*scaleW) // handle
	// Hazard placard on cabinet face
	mats.hazard.addBoxCenter(cabX+0.23*scaleW, cabY+0.24*scaleH, cz-0.06*scaleW, 0.02*scaleW, 0.26*scaleH, 0.34*scaleW)
	if glow {
		// Glowing status indicator LEDs on control cabinet
		mats.glow.addSphere(cabX+0.24*scaleW, cabY+0.44*scaleH, cz-0.18*scaleW, 0.036*scaleW, 6, 8)
		mats.glow.addSphere(cabX+0.24*scaleW, cabY+0.44*scaleH, cz-0.06*scaleW, 0.036*scaleW, 6, 8)
	}

	// Triple primary high-voltage ribbed porcelain bushings (angled outward along +Z)
	var tips [3][3]float64
	tiltJitter := rng.rangeF(-0.04, 0.04)
	for i := 0; i < 3; i++ {
		bx := cx + (float64(i)-1.0)*(tankW*0.28)
		by0 := tankY1 + 0.08*scaleH
		bz0 := cz + tankD*0.18
		// Mounting turret cylinder
		mats.tank.addCylinderY(bx, by0, by0+0.26*scaleH, bz0, 0.16*scaleW, 0.13*scaleW, 10)
		// Angled porcelain HV bushing
		tipX := bx + (float64(i)-1.0)*0.18*scaleW
		tipY := by0 + 1.55*scaleH
		tipZ := bz0 + (0.28+tiltJitter)*scaleW
		msbsAddRibbedBushing(mats, bx, by0+0.24*scaleH, bz0, tipX, tipY, tipZ, 0.11*scaleW, 0.20*scaleW, 7)
		tips[i] = [3]float64{tipX, tipY, tipZ}
	}

	// Three smaller secondary bushings on the opposite (-X) side
	for i := 0; i < 3; i++ {
		sz := cz + (float64(i)-1.0)*(tankD*0.28)
		sx0 := cx - tankW*0.5
		sy0 := tankY1 - 0.35*scaleH
		msbsAddRibbedBushing(mats, sx0, sy0, sz, sx0-0.62*scaleW, sy0+0.36*scaleH, sz, 0.07*scaleW, 0.12*scaleW, 4)
	}

	return tips
}

// msbsAddGantryFrame builds a galvanized steel A-frame busbar gantry spanning along X at zPos.
// Returns the 3 suspended busbar insulator attachment points.
func msbsAddGantryFrame(mats *msbsMats, cx, y0, zPos, span, height float64, withSpire bool) [3][3]float64 {
	halfSpan := span * 0.5
	legSpread := 0.72
	beamY := y0 + height
	legR := 0.075
	braceR := 0.036

	// Left and right A-frame towers
	for _, side := range []float64{-1, 1} {
		tx := cx + side*halfSpan
		// Concrete footings
		mats.concrete.addBoxCenter(tx, y0+0.14, zPos-legSpread, 0.48, 0.28, 0.48)
		mats.concrete.addBoxCenter(tx, y0+0.14, zPos+legSpread, 0.48, 0.28, 0.48)

		// Converging A-frame legs
		mats.gantry.addCylinderBetween(tx, y0+0.24, zPos-legSpread, tx, beamY+0.25, zPos-0.16, legR, legR*0.85, 8)
		mats.gantry.addCylinderBetween(tx, y0+0.24, zPos+legSpread, tx, beamY+0.25, zPos+0.16, legR, legR*0.85, 8)

		// Horizontal & diagonal X-bracing bays
		bays := 4
		for b := 0; b < bays; b++ {
			t0 := float64(b) / float64(bays)
			t1 := float64(b+1) / float64(bays)
			ya := y0 + 0.30 + t0*(height-0.30)
			yb := y0 + 0.30 + t1*(height-0.30)
			za := legSpread*(1.0-t0) + 0.16*t0
			zb := legSpread*(1.0-t1) + 0.16*t1
			mats.gantry.addCylinderBetween(tx, ya, zPos-za, tx, ya, zPos+za, braceR, braceR, 6)
			mats.gantry.addCylinderBetween(tx, ya, zPos-za, tx, yb, zPos+zb, braceR*0.85, braceR*0.85, 6)
			mats.gantry.addCylinderBetween(tx, ya, zPos+za, tx, yb, zPos-zb, braceR*0.85, braceR*0.85, 6)
		}

		// Top lightning arrestor spire
		if withSpire {
			mats.gantry.addCylinderY(tx, beamY+0.25, beamY+1.45, zPos, 0.048, 0.012, 8)
		}
	}

	// Horizontal lattice cross-beam (box truss)
	trussH := 0.46
	trussD := 0.34
	yBot := beamY - trussH*0.5
	yTop := beamY + trussH*0.5
	// 4 longitudinal chord bars
	for _, dy := range []float64{yBot, yTop} {
		for _, dz := range []float64{-trussD * 0.5, trussD * 0.5} {
			mats.gantry.addCylinderBetween(cx-halfSpan-0.15, dy, zPos+dz, cx+halfSpan+0.15, dy, zPos+dz, 0.046, 0.046, 6)
		}
	}
	// Truss web diagonals
	trussBays := 8
	for i := 0; i < trussBays; i++ {
		xa := (cx - halfSpan) + float64(i)/float64(trussBays)*span
		xb := (cx - halfSpan) + float64(i+1)/float64(trussBays)*span
		for _, dz := range []float64{-trussD * 0.5, trussD * 0.5} {
			mats.gantry.addCylinderBetween(xa, yBot, zPos+dz, xb, yTop, zPos+dz, 0.026, 0.026, 5)
			mats.gantry.addCylinderBetween(xa, yBot, zPos+dz, xa, yTop, zPos+dz, 0.026, 0.026, 5)
		}
	}

	// Three hanging porcelain suspension insulator strings along the cross-beam
	var attach [3][3]float64
	for i := 0; i < 3; i++ {
		ix := cx + (float64(i)-1.0)*(span*0.28)
		msbsAddRibbedBushing(mats, ix, yBot, zPos, ix, yBot-0.92, zPos, 0.075, 0.145, 5)
		attach[i] = [3]float64{ix, yBot - 0.92, zPos}
	}
	return attach
}

// msbsAddSecurityFence builds a rectangular galvanized chain-link security fence with barbed top and yellow hazard gate.
func msbsAddSecurityFence(mats *msbsMats, cx, y0, cz, width, depth, height float64, glow bool) {
	x0, x1 := cx-width*0.5, cx+width*0.5
	z0, z1 := cz-depth*0.5, cz+depth*0.5
	gateHalfW := math.Min(1.25, width*0.22)

	postR := 0.042
	railR := 0.028
	wireR := 0.012

	// Helper to build one straight fence segment from (ax,az) to (bx,bz) with posts, rails, diagonal mesh, and barbed top.
	addRun := func(ax, az, bx, bz, outX, outZ float64) {
		dx, dz := bx-ax, bz-az
		runLen := math.Hypot(dx, dz)
		if runLen < 0.25 {
			return
		}
		panels := int(math.Max(1, math.Round(runLen/2.2)))
		// Top, mid, and bottom horizontal rails
		mats.gantry.addCylinderBetween(ax, y0+height, az, bx, y0+height, bz, railR, railR, 6)
		mats.gantry.addCylinderBetween(ax, y0+height*0.5, az, bx, y0+height*0.5, bz, railR*0.75, railR*0.75, 6)
		mats.gantry.addCylinderBetween(ax, y0+0.12, az, bx, y0+0.12, bz, railR*0.85, railR*0.85, 6)

		// Barbed-wire outrigger top strands
		barbY := y0 + height + 0.34
		barbOff := 0.26
		for s := 1; s <= 3; s++ {
			f := float64(s) / 3.0
			sy := y0 + height + f*0.34
			so := f * barbOff
			mats.cable.addCylinderBetween(ax+outX*so, sy, az+outZ*so, bx+outX*so, sy, bz+outZ*so, 0.010, 0.010, 5)
		}

		for i := 0; i <= panels; i++ {
			t := float64(i) / float64(panels)
			px := ax + dx*t
			pz := az + dz*t
			mats.gantry.addCylinderY(px, y0, y0+height+0.04, pz, postR, postR, 8)
			// Angled barbed-wire extension arm
			mats.gantry.addCylinderBetween(px, y0+height, pz, px+outX*barbOff, barbY, pz+outZ*barbOff, 0.024, 0.020, 6)

			// Diagonal chain-link diamond lattice inside each panel
			if i < panels {
				tNext := float64(i+1) / float64(panels)
				nx := ax + dx*tNext
				nz := az + dz*tNext
				sub := 3
				for k := 0; k < sub; k++ {
					ka := float64(k) / float64(sub)
					kb := float64(k+1) / float64(sub)
					xA := px + (nx-px)*ka
					zA := pz + (nz-pz)*ka
					xB := px + (nx-px)*kb
					zB := pz + (nz-pz)*kb
					mats.gantry.addCylinderBetween(xA, y0+0.14, zA, xB, y0+height-0.04, zB, wireR, wireR, 4)
					mats.gantry.addCylinderBetween(xB, y0+0.14, zB, xA, y0+height-0.04, zA, wireR, wireR, 4)
				}
			}
		}
	}

	// Back (-Z), Left (-X), Right (+X) runs
	addRun(x0, z0, x1, z0, 0, -1)
	addRun(x0, z0, x0, z1, -1, 0)
	addRun(x1, z0, x1, z1, 1, 0)
	// Front (+Z) split left and right of the yellow hazard gate
	addRun(x0, z1, cx-gateHalfW, z1, 0, 1)
	addRun(cx+gateHalfW, z1, x1, z1, 0, 1)

	// Gate posts & yellow hazard gate frame
	for _, gx := range []float64{cx - gateHalfW, cx + gateHalfW} {
		mats.hazard.addCylinderY(gx, y0, y0+height+0.12, z1, postR*1.35, postR*1.35, 8)
	}
	// Double-leaf hazard gate slightly ajar on one leaf for visual interest
	leafW := gateHalfW - 0.08
	// Left closed leaf
	mats.hazard.addBoxCenter(cx-gateHalfW*0.5, y0+height-0.08, z1, leafW, 0.08, 0.06)
	mats.hazard.addBoxCenter(cx-gateHalfW*0.5, y0+0.18, z1, leafW, 0.08, 0.06)
	mats.hazard.addBoxCenter(cx-gateHalfW+0.08, y0+height*0.5, z1, 0.07, height-0.20, 0.06)
	mats.hazard.addBoxCenter(cx-0.06, y0+height*0.5, z1, 0.07, height-0.20, 0.06)
	mats.gantry.addCylinderBetween(cx-gateHalfW+0.10, y0+0.20, z1, cx-0.08, y0+height-0.10, z1, 0.016, 0.016, 4)
	mats.gantry.addCylinderBetween(cx-0.08, y0+0.20, z1, cx-gateHalfW+0.10, y0+height-0.10, z1, 0.016, 0.016, 4)

	// Right closed leaf
	mats.hazard.addBoxCenter(cx+gateHalfW*0.5, y0+height-0.08, z1, leafW, 0.08, 0.06)
	mats.hazard.addBoxCenter(cx+gateHalfW*0.5, y0+0.18, z1, leafW, 0.08, 0.06)
	mats.hazard.addBoxCenter(cx+gateHalfW-0.08, y0+height*0.5, z1, 0.07, height-0.20, 0.06)
	mats.hazard.addBoxCenter(cx+0.06, y0+height*0.5, z1, 0.07, height-0.20, 0.06)
	mats.gantry.addCylinderBetween(cx+0.08, y0+0.20, z1, cx+gateHalfW-0.10, y0+height-0.10, z1, 0.016, 0.016, 4)
	mats.gantry.addCylinderBetween(cx+gateHalfW-0.10, y0+0.20, z1, cx+0.08, y0+height-0.10, z1, 0.016, 0.016, 4)

	// High-voltage warning sign mounted on the gate
	msbsAddHazardSign(mats, cx-gateHalfW*0.5, y0+height*0.52, z1+0.04, 0.62, 0.42, 1.0, false)

	// Optional glowing security warning beacon on right gate post
	if glow {
		mats.glow.addSphere(cx+gateHalfW, y0+height+0.22, z1, 0.085, 8, 10)
	}
}

// --- Preset builders ---

func msbsBuildYard(opts msbsOptions, rng *msbsRNG, mats *msbsMats) {
	slabW, slabD, slabH := 9.2, 7.6, 0.26
	// Main concrete foundation pad + beveled gravel/curb apron
	mats.concrete.addBoxCenter(0, slabH*0.5, 0, slabW, slabH, slabD)
	mats.concrete.addBoxCenter(0, slabH+0.04, -0.7, 4.4, 0.08, 3.2) // oil containment curb under transformer

	// Main oil-cooled 3-phase transformer bank
	txTips := msbsAddTransformerCore(mats, rng, -0.35, slabH+0.08, -0.7, 1.0, 1.0, opts.Glow)

	// Tall galvanized steel A-frame busbar gantry along +Z side of yard
	gantryZ := 2.35
	gantryTips := msbsAddGantryFrame(mats, 0, slabH, gantryZ, 6.2, 5.2, true)

	// Secondary ceramic post insulators between transformer and gantry
	for i := 0; i < 3; i++ {
		px := (float64(i) - 1.0) * 1.45
		mats.gantry.addCylinderY(px, slabH, slabH+1.25, 0.95, 0.065, 0.055, 8)
		msbsAddRibbedBushing(mats, px, slabH+1.25, 0.95, px, slabH+2.25, 0.95, 0.075, 0.135, 5)
		if opts.Wires {
			// Jumper from transformer bushing tip to post insulator
			mats.cable.addCatenary(txTips[i][0], txTips[i][1], txTips[i][2], px, slabH+2.25, 0.95, 0.18, 0.022, 8, 6)
			// Catenary conductor from post insulator up to gantry suspension insulator
			mats.cable.addCatenary(px, slabH+2.25, 0.95, gantryTips[i][0], gantryTips[i][1], gantryTips[i][2], 0.30, 0.024, 10, 6)
		}
	}

	// Horizontal busbar overhead tie wires across gantry
	if opts.Wires {
		sag := rng.rangeF(0.22, 0.34)
		mats.cable.addCatenary(gantryTips[0][0], gantryTips[0][1], gantryTips[0][2], gantryTips[1][0], gantryTips[1][1], gantryTips[1][2], sag, 0.022, 8, 6)
		mats.cable.addCatenary(gantryTips[1][0], gantryTips[1][1], gantryTips[1][2], gantryTips[2][0], gantryTips[2][1], gantryTips[2][2], sag, 0.022, 8, 6)
	}

	// Auxiliary ground relay junction box
	mats.tank.addBoxCenter(3.15, slabH+0.72, -1.65, 0.85, 1.44, 0.65)
	mats.gantry.addBoxCenter(3.15, slabH+1.48, -1.65, 0.92, 0.08, 0.72)
	if opts.Glow {
		mats.glow.addSphere(3.15, slabH+1.18, -1.31, 0.045, 6, 8)
	}

	// Perimeter high-voltage warning signs
	msbsAddHazardSign(mats, -3.6, slabH, 2.95, 0.62, 0.44, 1.0, true)
	msbsAddHazardSign(mats, 3.6, slabH, 2.95, 0.62, 0.44, 1.0, true)

	if opts.Fence {
		msbsAddSecurityFence(mats, 0, 0, 0, slabW+1.2, slabD+1.2, 2.45, opts.Glow)
	}
}

func msbsBuildTransformer(opts msbsOptions, rng *msbsRNG, mats *msbsMats) {
	padW, padD, padH := 5.2, 3.8, 0.24
	mats.concrete.addBoxCenter(0, padH*0.5, 0, padW, padH, padD)

	tips := msbsAddTransformerCore(mats, rng, 0, padH, 0, 1.08, 1.08, opts.Glow)

	// Optional overhead collector lead wires bridging the 3 HV bushings
	if opts.Wires {
		mats.cable.addCatenary(tips[0][0], tips[0][1], tips[0][2], tips[1][0], tips[1][1], tips[1][2], 0.16, 0.022, 8, 6)
		mats.cable.addCatenary(tips[1][0], tips[1][1], tips[1][2], tips[2][0], tips[2][1], tips[2][2], 0.16, 0.022, 8, 6)
	}

	msbsAddHazardSign(mats, -2.0, padH, 1.45, 0.56, 0.40, 1.0, true)

	if opts.Fence {
		msbsAddSecurityFence(mats, 0, 0, 0, padW+1.4, padD+1.4, 2.35, opts.Glow)
	}
}

func msbsBuildSwitchgear(opts msbsOptions, rng *msbsRNG, mats *msbsMats) {
	slabW, slabD, slabH := 8.4, 6.2, 0.24
	mats.concrete.addBoxCenter(0, slabH*0.5, 0, slabW, slabH, slabD)

	// Steel lattice busbar gantry at rear (-Z)
	gantryTips := msbsAddGantryFrame(mats, 0, slabH, -1.6, 6.4, 4.9, true)

	// Three-phase circuit breaker canisters + dual stacked ceramic insulator columns per phase
	for i := 0; i < 3; i++ {
		px := (float64(i) - 1.0) * 1.85
		// Steel support table frame
		frameH := 1.15
		mats.gantry.addBoxCenter(px, slabH+frameH, 0.65, 0.95, 0.10, 1.85)
		for _, dx := range []float64{-0.38, 0.38} {
			for _, dz := range []float64{-0.75, 0.75} {
				mats.gantry.addCylinderY(px+dx, slabH, slabH+frameH, 0.65+dz, 0.048, 0.048, 8)
			}
		}

		// Horizontal SF6 / oil circuit breaker pressure canister
		canY := slabH + frameH + 0.36
		mats.tank.addCylinderBetween(px, canY, -0.05, px, canY, 1.35, 0.28, 0.28, 12)
		mats.gantry.addSphere(px, canY, -0.05, 0.28, 6, 10)
		mats.gantry.addSphere(px, canY, 1.35, 0.28, 6, 10)

		// Dual tall stacked ceramic insulator columns rising from each breaker
		colTopY := canY + 1.55
		msbsAddRibbedBushing(mats, px, canY+0.22, 0.18, px, colTopY, 0.18, 0.095, 0.17, 7)
		msbsAddRibbedBushing(mats, px, canY+0.22, 1.12, px, colTopY, 1.12, 0.095, 0.17, 7)

		// Copper disconnect-switch knife blade spanning between the two insulator tops
		lift := rng.rangeF(0.0, 0.18)
		mats.copper.addCylinderBetween(px, colTopY, 0.18, px, colTopY+lift, 1.12, 0.032, 0.028, 6)

		if opts.Wires {
			// Overhead catenary drop from gantry suspension insulator to rear breaker column
			mats.cable.addCatenary(gantryTips[i][0], gantryTips[i][1], gantryTips[i][2], px, colTopY, 0.18, 0.26, 0.024, 10, 6)
		}
	}

	// Side switchgear control kiosk
	mats.tank.addBoxCenter(3.25, slabH+0.88, 1.45, 0.92, 1.76, 0.72)
	mats.gantry.addBoxCenter(3.25, slabH+1.80, 1.45, 0.98, 0.08, 0.78)
	msbsAddHazardSign(mats, 3.25, slabH+0.82, 1.83, 0.48, 0.34, 1.0, false)
	if opts.Glow {
		mats.glow.addSphere(3.08, slabH+1.46, 1.83, 0.042, 6, 8)
		mats.glow.addSphere(3.25, slabH+1.46, 1.83, 0.042, 6, 8)
		mats.glow.addSphere(3.42, slabH+1.46, 1.83, 0.042, 6, 8)
	}

	if opts.Fence {
		msbsAddSecurityFence(mats, 0, 0, 0, slabW+1.2, slabD+1.2, 2.40, opts.Glow)
	}
}

func msbsBuildPadmount(opts msbsOptions, rng *msbsRNG, mats *msbsMats) {
	// Concrete foundation pad
	padW, padD, padH := 2.45, 2.15, 0.18
	mats.concrete.addBoxCenter(0, padH*0.5, 0, padW, padH, padD)

	// Main compact steel transformer cabinet
	boxW, boxD, boxH := 1.82, 1.48, 1.46
	y0 := padH
	mats.tank.addBoxCenter(0, y0+boxH*0.5, 0, boxW, boxH, boxD)

	// Slightly overhanging rain-shedding top hood with sloped crown
	mats.tank.addBoxCenter(0, y0+boxH+0.05, 0, boxW+0.08, 0.10, boxD+0.08)
	mats.tank.addBoxCenter(0, y0+boxH+0.11, 0, boxW-0.14, 0.05, boxD-0.14)

	// Front double access door seams, hinges, and padlock handle
	doorZ := boxD*0.5 + 0.015
	mats.cable.addBoxCenter(0, y0+boxH*0.5, doorZ, 0.025, boxH*0.90, 0.02)
	for _, side := range []float64{-1, 1} {
		// Hinges
		mats.gantry.addCylinderY(side*(boxW*0.48), y0+0.24, y0+0.38, doorZ, 0.024, 0.024, 6)
		mats.gantry.addCylinderY(side*(boxW*0.48), y0+boxH-0.38, y0+boxH-0.24, doorZ, 0.024, 0.024, 6)
		// Corner lifting lugs
		mats.gantry.addBoxCenter(side*(boxW*0.44), y0+boxH*0.82, -boxD*0.5-0.04, 0.06, 0.14, 0.08)
	}
	// Recessed padlock handle on right door
	mats.gantry.addBoxCenter(0.14, y0+boxH*0.52, doorZ+0.02, 0.07, 0.18, 0.04)

	// Rear cooling radiator fins
	finCount := 9
	for i := 0; i < finCount; i++ {
		fx := (float64(i) - float64(finCount-1)*0.5) * 0.17
		mats.tank.addBoxCenter(fx, y0+boxH*0.50, -boxD*0.5-0.12, 0.026, boxH*0.76, 0.24)
	}
	// Side louver vent slats
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 5; k++ {
			vy := y0 + 0.34 + float64(k)*0.14
			mats.cable.addBoxCenter(side*(boxW*0.5+0.012), vy, 0.10, 0.024, 0.05, 0.62)
		}
	}

	// High-voltage hazard decal plate on front left door
	msbsAddHazardSign(mats, -0.44, y0+boxH*0.56, doorZ+0.012, 0.52, 0.38, 1.0, false)

	// Optional glowing status indicator lamp on upper right front door
	if opts.Glow {
		mats.glow.addSphere(0.48, y0+boxH*0.80, doorZ+0.02, 0.042, 6, 8)
	}

	// Optional utility riser conduit & overhead drop wires
	if opts.Wires {
		conduitX := boxW*0.5 + 0.16
		mats.gantry.addCylinderY(conduitX, padH, padH+2.35, -0.35, 0.045, 0.045, 8)
		mats.ceramic.addCylinderY(conduitX, padH+2.35, padH+2.65, -0.35, 0.075, 0.055, 8)
		sag := rng.rangeF(0.10, 0.18)
		mats.cable.addCatenary(conduitX, padH+2.62, -0.35, 0.35, y0+boxH+0.12, -0.35, sag, 0.020, 8, 6)
	}

	if opts.Fence {
		msbsAddSecurityFence(mats, 0, 0, 0, padW+1.6, padD+1.6, 2.05, opts.Glow)
	}
}

func msbsBuildTesla(opts msbsOptions, rng *msbsRNG, mats *msbsMats) {
	// Stepped octagonal concrete plinth
	mats.concrete.addCylinderY(0, 0, 0.24, 0, 3.45, 3.30, 8)
	mats.concrete.addCylinderY(0, 0.24, 0.46, 0, 2.75, 2.60, 8)

	baseY := 0.46

	// Heavy industrial capacitor bank housing & control base
	mats.tank.addCylinderY(0, baseY, baseY+0.92, 0, 1.55, 1.42, 12)
	// Four radial ceramic standoff feet & busbars
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cx, cz := math.Cos(ang)*1.85, math.Sin(ang)*1.85
		mats.gantry.addCylinderY(cx, baseY, baseY+0.55, cz, 0.16, 0.14, 8)
		msbsAddRibbedBushing(mats, cx, baseY+0.55, cz, cx, baseY+1.55, cz, 0.10, 0.18, 5)
	}

	// Primary helical flat/conical copper coil rings around the central tower
	for r := 0; r < 6; r++ {
		ry := baseY + 1.05 + float64(r)*0.16
		rad := 1.48 - float64(r)*0.07
		mats.copper.addTorusY(0, ry, 0, rad, 0.036, 24, 8)
	}

	// Tall central secondary resonance coil tower
	coilY0 := baseY + 0.92
	coilY1 := coilY0 + 3.65
	mats.ceramic.addCylinderY(0, coilY0, coilY1, 0, 0.56, 0.48, 16)
	// Dense copper winding bands along the secondary coil
	for w := 0; w < 14; w++ {
		wy := coilY0 + 0.18 + float64(w)*0.24
		wr := 0.56 - 0.08*float64(w)/14.0
		mats.copper.addTorusY(0, wy, 0, wr, 0.028, 20, 6)
	}

	// Massive copper toroid discharge crown atop the central spire
	crownY := coilY1 + 0.42
	mats.gantry.addCylinderY(0, coilY1, crownY, 0, 0.36, 0.28, 12)
	mats.copper.addTorusY(0, crownY, 0, 1.22, 0.34, 28, 14)
	mats.gantry.addSphere(0, crownY+0.26, 0, 0.32, 8, 12)

	// Secondary flanking Tesla coil spire (+X and -X)
	var flankTips [2][3]float64
	for idx, side := range []float64{-1, 1} {
		fx := side * 2.25
		mats.tank.addCylinderY(fx, baseY, baseY+0.52, 0, 0.58, 0.50, 10)
		mats.ceramic.addCylinderY(fx, baseY+0.52, baseY+2.65, 0, 0.28, 0.24, 12)
		for w := 0; w < 8; w++ {
			wy := baseY + 0.68 + float64(w)*0.24
			mats.copper.addTorusY(fx, wy, 0, 0.28, 0.022, 16, 6)
		}
		fy := baseY + 2.88
		mats.copper.addTorusY(fx, fy, 0, 0.56, 0.17, 20, 10)
		flankTips[idx] = [3]float64{fx, fy, 0}
	}

	// Front control console with hazard sign
	mats.tank.addBoxCenter(0, baseY+0.55, 2.25, 0.96, 1.10, 0.56)
	msbsAddHazardSign(mats, 0, baseY+0.42, 2.55, 0.52, 0.36, 1.0, false)

	// Glowing plasma arc nodes and crackling jagged arc filaments
	if opts.Glow {
		// Glowing discharge spheres at crown & flanking toroids
		mats.glow.addSphere(0, crownY+0.54, 0, 0.18, 8, 12)
		mats.glow.addSphere(flankTips[0][0], flankTips[0][1]+0.24, 0, 0.13, 8, 10)
		mats.glow.addSphere(flankTips[1][0], flankTips[1][1]+0.24, 0, 0.13, 8, 10)
		// Console status glow
		mats.glow.addSphere(-0.24, baseY+0.96, 2.55, 0.045, 6, 8)
		mats.glow.addSphere(0.24, baseY+0.96, 2.55, 0.045, 6, 8)

		// Jagged lightning arc filaments from main crown to each flanking toroid
		if opts.Wires {
			for idx := 0; idx < 2; idx++ {
				ax, ay, az := flankTips[idx][0], flankTips[idx][1]+0.24, 0.0
				bx, by, bz := 0.0, crownY+0.10, 0.0
				steps := 7
				px, py, pz := ax, ay, az
				for s := 1; s <= steps; s++ {
					t := float64(s) / float64(steps)
					jx, jy, jz := 0.0, 0.0, 0.0
					if s < steps {
						jx = rng.rangeF(-0.14, 0.14)
						jy = rng.rangeF(-0.14, 0.18)
						jz = rng.rangeF(-0.16, 0.16)
					}
					nx := ax + (bx-ax)*t + jx
					ny := ay + (by-ay)*t + jy
					nz := az + (bz-az)*t + jz
					mats.glow.addCylinderBetween(px, py, pz, nx, ny, nz, 0.026, 0.022, 6)
					px, py, pz = nx, ny, nz
				}
			}
		}
	} else if opts.Wires {
		// Unlit heavy braided copper bus jumpers when glow is disabled
		for idx := 0; idx < 2; idx++ {
			mats.cable.addCatenary(flankTips[idx][0], flankTips[idx][1], 0, 0, crownY-0.18, 0, 0.28, 0.024, 8, 6)
		}
	}

	if opts.Fence {
		msbsAddSecurityFence(mats, 0, 0, 0, 8.0, 7.2, 2.45, opts.Glow)
	}
}

func msbsBuildFenced(opts msbsOptions, rng *msbsRNG, mats *msbsMats) {
	// Fenced preset always builds a complete substation bay enclosed by the security fence.
	fencedOpts := opts
	fencedOpts.Fence = true
	msbsBuildYard(fencedOpts, rng, mats)
}

// --- Material palette & GLB export ---

type msbsPalette struct {
	tankColor     [3]float64
	tankRough     float32
	tankMetal     float32
	ceramicColor  [3]float64
	ceramicRough  float32
	gantryColor   [3]float64
	gantryRough   float32
	gantryMetal   float32
	concreteColor [3]float64
	concreteRough float32
	cableColor    [3]float64
	hazardColor   [3]float64
	copperColor   [3]float64
	glowColor     [3]float64
}

func msbsHexToLinear(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	var out [3]float64
	for i := 0; i < 3; i++ {
		hi := msbsHexNibble(s[i*2])
		lo := msbsHexNibble(s[i*2+1])
		v := float64(hi*16+lo) / 255.0
		if v <= 0.04045 {
			out[i] = v / 12.92
		} else {
			out[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return out
}

func msbsHexNibble(b byte) int {
	switch {
	case b >= '0' && b <= '9':
		return int(b - '0')
	case b >= 'a' && b <= 'f':
		return int(b-'a') + 10
	case b >= 'A' && b <= 'F':
		return int(b-'A') + 10
	default:
		return 0
	}
}

func msbsPaletteFor(preset, finish string) msbsPalette {
	p := msbsPalette{
		tankColor:     msbsHexToLinear("#5c6870"),
		tankRough:     0.48,
		tankMetal:     0.62,
		ceramicColor:  msbsHexToLinear("#6c3d28"),
		ceramicRough:  0.18,
		gantryColor:   msbsHexToLinear("#9aa4ac"),
		gantryRough:   0.38,
		gantryMetal:   0.82,
		concreteColor: msbsHexToLinear("#9a9890"),
		concreteRough: 0.88,
		cableColor:    msbsHexToLinear("#1e2124"),
		hazardColor:   msbsHexToLinear("#ebb618"),
		copperColor:   msbsHexToLinear("#c4753d"),
		glowColor:     msbsHexToLinear("#38e868"),
	}

	// Padmount defaults to classic utility green under industrial finish.
	if preset == "padmount" && finish == "industrial" {
		p.tankColor = msbsHexToLinear("#325842")
		p.tankRough = 0.44
		p.tankMetal = 0.45
	}
	// Tesla defaults to electric cyan arc glow.
	if preset == "tesla" {
		p.glowColor = msbsHexToLinear("#38d6ff")
	}

	switch finish {
	case "green":
		p.tankColor = msbsHexToLinear("#2f5a40")
		p.tankRough = 0.46
		p.tankMetal = 0.48
		p.ceramicColor = msbsHexToLinear("#5f3522")
	case "galvanized":
		p.tankColor = msbsHexToLinear("#8f9aa3")
		p.tankRough = 0.34
		p.tankMetal = 0.84
		p.ceramicColor = msbsHexToLinear("#cfd6dc")
		p.gantryColor = msbsHexToLinear("#b2bcc4")
	case "rusted":
		p.tankColor = msbsHexToLinear("#6e4330")
		p.tankRough = 0.78
		p.tankMetal = 0.42
		p.ceramicColor = msbsHexToLinear("#7c5d46")
		p.ceramicRough = 0.36
		p.gantryColor = msbsHexToLinear("#72513e")
		p.gantryRough = 0.76
		p.gantryMetal = 0.50
		p.concreteColor = msbsHexToLinear("#78746c")
		p.hazardColor = msbsHexToLinear("#c48f1c")
		p.glowColor = msbsHexToLinear("#ff8822")
	case "scifi":
		p.tankColor = msbsHexToLinear("#2b3440")
		p.tankRough = 0.36
		p.tankMetal = 0.76
		p.ceramicColor = msbsHexToLinear("#b6d0e4")
		p.ceramicRough = 0.16
		p.gantryColor = msbsHexToLinear("#4c5a6a")
		p.gantryRough = 0.32
		p.gantryMetal = 0.88
		p.concreteColor = msbsHexToLinear("#444a52")
		p.hazardColor = msbsHexToLinear("#ff9a1f")
		p.copperColor = msbsHexToLinear("#d49448")
		p.glowColor = msbsHexToLinear("#24e0ff")
	}
	return p
}

func msbsBuild(opts msbsOptions) (*scenemodel.Built, msbsReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msbsDefaultPreset
	}
	if !msbsValidPreset(preset) {
		return nil, msbsReport{}, fmt.Errorf("gen mesh substation: unsupported style %q", opts.Preset)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = msbsDefaultFinish
	}
	if !msbsValidFinish(finish) {
		return nil, msbsReport{}, fmt.Errorf("gen mesh substation: unsupported finish %q", opts.Finish)
	}

	scale := opts.Scale
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, msbsReport{}, fmt.Errorf("gen mesh substation: scale must be finite and > 0, got %v", opts.Scale)
	}

	effectiveFence := opts.Fence || preset == "fenced"
	cfg := msbsOptions{
		Preset: preset,
		Scale:  scale,
		Fence:  effectiveFence,
		Wires:  opts.Wires,
		Glow:   opts.Glow,
		Finish: finish,
		Seed:   opts.Seed,
	}

	mats := msbsNewMats()
	rng := msbsNewRNG(cfg.Seed)

	switch cfg.Preset {
	case "yard":
		msbsBuildYard(cfg, rng, mats)
	case "transformer":
		msbsBuildTransformer(cfg, rng, mats)
	case "switchgear":
		msbsBuildSwitchgear(cfg, rng, mats)
	case "padmount":
		msbsBuildPadmount(cfg, rng, mats)
	case "tesla":
		msbsBuildTesla(cfg, rng, mats)
	case "fenced":
		msbsBuildFenced(cfg, rng, mats)
	}

	// Apply uniform scale and ground cleanly on Y = 0.
	minY := math.Inf(1)
	allSubs := mats.all()
	sf := float32(cfg.Scale)
	for _, sm := range allSubs {
		for i := range sm.positions {
			sm.positions[i].X *= sf
			sm.positions[i].Y *= sf
			sm.positions[i].Z *= sf
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := msbsPaletteFor(cfg.Preset, cfg.Finish)

	type msbsSlot struct {
		name      string
		sub       *msbsSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []msbsSlot{
		{
			name:      "substation_tank",
			sub:       mats.tank,
			color:     pal.tankColor,
			roughness: pal.tankRough,
			metallic:  pal.tankMetal,
		},
		{
			name:      "substation_ceramic",
			sub:       mats.ceramic,
			color:     pal.ceramicColor,
			roughness: pal.ceramicRough,
			metallic:  0.04,
		},
		{
			name:      "substation_gantry",
			sub:       mats.gantry,
			color:     pal.gantryColor,
			roughness: pal.gantryRough,
			metallic:  pal.gantryMetal,
		},
		{
			name:      "substation_concrete",
			sub:       mats.concrete,
			color:     pal.concreteColor,
			roughness: pal.concreteRough,
			metallic:  0.02,
		},
		{
			name:      "substation_cable",
			sub:       mats.cable,
			color:     pal.cableColor,
			roughness: 0.62,
			metallic:  0.12,
		},
		{
			name:      "substation_hazard",
			sub:       mats.hazard,
			color:     pal.hazardColor,
			roughness: 0.40,
			metallic:  0.18,
		},
		{
			name:      "substation_copper",
			sub:       mats.copper,
			color:     pal.copperColor,
			roughness: 0.24,
			metallic:  0.92,
		},
		{
			name:      "substation_glow",
			sub:       mats.glow,
			color:     pal.glowColor,
			roughness: 0.16,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: float32(pal.glowColor[0]) * msbsEmissiveScale,
				Y: float32(pal.glowColor[1]) * msbsEmissiveScale,
				Z: float32(pal.glowColor[2]) * msbsEmissiveScale,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("substation")
	if err := root.AddChild(node); err != nil {
		return nil, msbsReport{}, fmt.Errorf("gen mesh substation: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"substation": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "substation",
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

	rep := msbsReport{
		Preset:      cfg.Preset,
		Finish:      cfg.Finish,
		Scale:       cfg.Scale,
		Fence:       cfg.Fence,
		Wires:       cfg.Wires,
		Glow:        cfg.Glow,
		Seed:        cfg.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   msbsCleanVec3(bMin),
		BoundsMax:   msbsCleanVec3(bMax),
	}
	return built, rep, nil
}

func msbsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func msbsWriteGLB(outPath string, opts msbsOptions) (msbsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msbsReport{}, errors.New("gen mesh substation: output path is required")
	}

	built, rep, err := msbsBuild(opts)
	if err != nil {
		return msbsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msbsReport{}, fmt.Errorf("gen mesh substation: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return msbsReport{}, fmt.Errorf("gen mesh substation: mkdir: %w", err)
	}
	if err := msbsWriteFileAtomic(outPath, glbBytes); err != nil {
		return msbsReport{}, fmt.Errorf("gen mesh substation: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func msbsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsubstation-*.tmp")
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
