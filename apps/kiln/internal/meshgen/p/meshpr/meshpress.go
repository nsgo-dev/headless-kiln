package meshpr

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
	mhydDefaultPreset    = "hydraulic"
	mhydDefaultScale     = 1.0
	mhydDefaultStroke    = 0.25
	mhydDefaultWorkpiece = true
	mhydDefaultSeed      = int64(1)
)

var MeshpressCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshpress",
	Summary: "Generate procedural hydraulic, shop, printing, wine, stamping, and sci-fi press GLBs, and a sheet-metal press brake, a flywheel stamping press and an H-frame press",
	Define:  mhydPressDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"brake", "hydraulic"}, {"stamping-flywheel", "stamping"}, {"hframe", "hframe"}},
	Command: mprsbCommand,
})

type mhydOptions struct {
	Preset    string
	Scale     float64
	Stroke    float64
	Workpiece bool
	Color     string
	Seed      int64
}

type mhydReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Stroke    float64    `json:"stroke"`
	Workpiece bool       `json:"workpiece"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhydPressResult struct {
	clikit.Result
	mhydReport
}

func mhydPressDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		stroke    float64
		workpiece bool
		color     string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mhydDefaultPreset, "press `style`: hydraulic, shop, printing, wine, stamping, or scifi; kiln gen mesh printingpress is the full version of printing and kiln gen mesh winepress of wine")
	fs.Float64Var(&scale, "scale", mhydDefaultScale, "uniform `scale` factor (> 0)")
	fs.Float64Var(&stroke, "stroke", mhydDefaultStroke, "ram extension `fraction` (0..1)")
	fs.BoolVar(&workpiece, "workpiece", mhydDefaultWorkpiece, "include workpiece under the ram (billet, bearing, parchment, grapes, blank, or ingot)")
	fs.StringVar(&color, "color", "", "frame finish `color`: red, gray, yellow, wood, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mhydDefaultSeed, "deterministic PRNG `seed` for mechanical and material detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh press takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh press needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "hydraulic", "shop", "printing", "wine", "stamping", "scifi":
		default:
			return clikit.Usagef("-style must be hydraulic, shop, printing, wine, stamping, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(stroke) || math.IsInf(stroke, 0) || stroke < 0 || stroke > 1 {
			return clikit.Usagef("-stroke must be finite and in [0, 1], got %v", stroke)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "red", "gray", "yellow", "wood", "scifi":
		default:
			return clikit.Usagef("-color must be red, gray, yellow, wood, or scifi, got %q", color)
		}

		opts := mhydOptions{
			Preset:    preset,
			Scale:     scale,
			Stroke:    stroke,
			Workpiece: workpiece,
			Color:     color,
			Seed:      seed,
		}

		rep, err := mhydWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhydPressResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpress"},
			mhydReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, stroke=%.2f, workpiece=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Stroke, rep.Workpiece, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG and Color Helpers
// ============================================================================

type mhydRNG struct {
	state uint64
}

func mhydNewRNG(seed int64) *mhydRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mhydRNG{state: s}
}

func (r *mhydRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhydRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mhydRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mhydPresetDefaultColor(preset string) string {
	switch preset {
	case "shop":
		return "red"
	case "printing", "wine":
		return "wood"
	case "stamping":
		return "yellow"
	case "scifi":
		return "scifi"
	default:
		return "gray"
	}
}

func mhydFramePalette(colorName string) (base math3d.Vec4, roughness, metallic float32) {
	switch colorName {
	case "red":
		return math3d.Vec4{X: 0.46, Y: 0.04, Z: 0.04, W: 1.0}, 0.38, 0.35
	case "yellow":
		return math3d.Vec4{X: 0.62, Y: 0.38, Z: 0.03, W: 1.0}, 0.42, 0.30
	case "wood":
		return math3d.Vec4{X: 0.24, Y: 0.13, Z: 0.06, W: 1.0}, 0.78, 0.02
	case "scifi":
		return math3d.Vec4{X: 0.08, Y: 0.10, Z: 0.14, W: 1.0}, 0.32, 0.72
	default: // gray
		return math3d.Vec4{X: 0.14, Y: 0.17, Z: 0.20, W: 1.0}, 0.48, 0.55
	}
}

func mhydCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mhydCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhydCleanFloat(v[0]), mhydCleanFloat(v[1]), mhydCleanFloat(v[2])}
}

// ============================================================================
// Submesh & Geometry Primitives
// ============================================================================

type mhydSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhydSceneMeshes struct {
	frame     *mhydSubmesh // Painted steel / cast-iron frame or oak timber frame
	chrome    *mhydSubmesh // Polished chrome piston ram, guide rods, springs, pins, iron screw
	bolster   *mhydSubmesh // Dark machined steel bolster bed, dies, stone bed, catch basin
	gauge     *mhydSubmesh // Pressure dial gauge face, glass, glowing plasma core / emitters
	caution   *mhydSubmesh // Yellow/black caution trim, palm buttons, iron hoops, brass fittings
	workpiece *mhydSubmesh // Optional workpiece under ram
}

func (s *mhydSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mhydSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func mhydVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mhydNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mhydAddQuad(s *mhydSubmesh, p0, p1, p2, p3, n math3d.Vec3, uLen, vLen float32) {
	nn := mhydNormalize(n)
	i0 := s.addVertex(p0, nn, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(p1, nn, math3d.Vec2{X: uLen, Y: 0})
	i2 := s.addVertex(p2, nn, math3d.Vec2{X: uLen, Y: vLen})
	i3 := s.addVertex(p3, nn, math3d.Vec2{X: 0, Y: vLen})
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

// mhydAddBox adds an axis-aligned box with outward normals and metric UVs.
func mhydAddBox(s *mhydSubmesh, minX, minY, minZ, maxX, maxY, maxZ float64) {
	if maxX <= minX || maxY <= minY || maxZ <= minZ {
		return
	}
	dx := float32(maxX - minX)
	dy := float32(maxY - minY)
	dz := float32(maxZ - minZ)

	p000 := mhydVec3(minX, minY, minZ)
	p100 := mhydVec3(maxX, minY, minZ)
	p110 := mhydVec3(maxX, maxY, minZ)
	p010 := mhydVec3(minX, maxY, minZ)
	p001 := mhydVec3(minX, minY, maxZ)
	p101 := mhydVec3(maxX, minY, maxZ)
	p111 := mhydVec3(maxX, maxY, maxZ)
	p011 := mhydVec3(minX, maxY, maxZ)

	// +Z front
	mhydAddQuad(s, p001, p101, p111, p011, math3d.Vec3{Z: 1}, dx, dy)
	// -Z back
	mhydAddQuad(s, p100, p000, p010, p110, math3d.Vec3{Z: -1}, dx, dy)
	// +X right
	mhydAddQuad(s, p101, p100, p110, p111, math3d.Vec3{X: 1}, dz, dy)
	// -X left
	mhydAddQuad(s, p000, p001, p011, p010, math3d.Vec3{X: -1}, dz, dy)
	// +Y top
	mhydAddQuad(s, p011, p111, p110, p010, math3d.Vec3{Y: 1}, dx, dz)
	// -Y bottom
	mhydAddQuad(s, p000, p100, p101, p001, math3d.Vec3{Y: -1}, dx, dz)
}

// mhydAddOrientedBox adds a box centered at center with orthonormal local axes and half-extents.
func mhydAddOrientedBox(s *mhydSubmesh, center, ax, ay, az math3d.Vec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	ux := mhydNormalize(ax)
	uy := mhydNormalize(ay)
	uz := mhydNormalize(az)

	pt := func(sx, sy, sz float64) math3d.Vec3 {
		x := float64(center.X) + sx*hx*float64(ux.X) + sy*hy*float64(uy.X) + sz*hz*float64(uz.X)
		y := float64(center.Y) + sx*hx*float64(ux.Y) + sy*hy*float64(uy.Y) + sz*hz*float64(uz.Y)
		z := float64(center.Z) + sx*hx*float64(ux.Z) + sy*hy*float64(uy.Z) + sz*hz*float64(uz.Z)
		return mhydVec3(x, y, z)
	}
	neg := func(v math3d.Vec3) math3d.Vec3 { return math3d.Vec3{X: -v.X, Y: -v.Y, Z: -v.Z} }

	dx := float32(2 * hx)
	dy := float32(2 * hy)
	dz := float32(2 * hz)

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	mhydAddQuad(s, p001, p101, p111, p011, uz, dx, dy)
	mhydAddQuad(s, p100, p000, p010, p110, neg(uz), dx, dy)
	mhydAddQuad(s, p101, p100, p110, p111, ux, dz, dy)
	mhydAddQuad(s, p000, p001, p011, p010, neg(ux), dz, dy)
	mhydAddQuad(s, p011, p111, p110, p010, uy, dx, dz)
	mhydAddQuad(s, p000, p100, p101, p001, neg(uy), dx, dz)
}

// mhydAddBeamBetween adds a rectangular strut connecting p0 to p1 with thickness width x height.
func mhydAddBeamBetween(s *mhydSubmesh, p0, p1 math3d.Vec3, width, height float64) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax := mhydVec3(dx/length, dy/length, dz/length)
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(ax.Y)) > 0.95 {
		up = math3d.Vec3{X: 0, Y: 0, Z: 1}
	}
	// az = normalize(cross(ax, up))
	az := mhydNormalize(math3d.Vec3{
		X: ax.Y*up.Z - ax.Z*up.Y,
		Y: ax.Z*up.X - ax.X*up.Z,
		Z: ax.X*up.Y - ax.Y*up.X,
	})
	// ay = cross(az, ax)
	ay := mhydNormalize(math3d.Vec3{
		X: az.Y*ax.Z - az.Z*ax.Y,
		Y: az.Z*ax.X - az.X*ax.Z,
		Z: az.X*ax.Y - az.Y*ax.X,
	})
	center := mhydVec3(
		0.5*float64(p0.X+p1.X),
		0.5*float64(p0.Y+p1.Y),
		0.5*float64(p0.Z+p1.Z),
	)
	mhydAddOrientedBox(s, center, ax, ay, az, length*0.5, height*0.5, width*0.5)
}

// mhydAddCylinderY adds a vertical cylinder/frustum along the Y axis.
func mhydAddCylinderY(s *mhydSubmesh, cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0 || (rBot <= 0 && rTop <= 0) {
		return
	}
	dy := y1 - y0
	slope := (rBot - rTop) / dy
	sideLen := math.Sqrt(1 + slope*slope)
	ny := slope / sideLen
	nr := 1.0 / sideLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhydVec3(ca*nr, ny, sa*nr)
		s.addVertex(mhydVec3(cx+rBot*ca, y0, cz+rBot*sa), n, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(cx+rTop*ca, y1, cz+rTop*sa), n, math3d.Vec2{X: float32(u), Y: float32(dy)})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTri(i0, i1, i3)
		s.addTri(i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		nTop := math3d.Vec3{Y: 1}
		centerIdx := s.addVertex(mhydVec3(cx, y1, cz), nTop, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVertex(mhydVec3(cx+rTop*ca, y1, cz+rTop*sa), nTop, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capBot && rBot > 1e-6 {
		nBot := math3d.Vec3{Y: -1}
		centerIdx := s.addVertex(mhydVec3(cx, y0, cz), nBot, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVertex(mhydVec3(cx+rBot*ca, y0, cz+rBot*sa), nBot, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// mhydAddCylinderX adds a horizontal cylinder/frustum along the X axis.
func mhydAddCylinderX(s *mhydSubmesh, x0, x1, cy, cz, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 || x1 <= x0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dx := x1 - x0
	slope := (r0 - r1) / dx
	sideLen := math.Sqrt(1 + slope*slope)
	nx := slope / sideLen
	nr := 1.0 / sideLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhydVec3(nx, ca*nr, sa*nr)
		s.addVertex(mhydVec3(x0, cy+r0*ca, cz+r0*sa), n, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(x1, cy+r1*ca, cz+r1*sa), n, math3d.Vec2{X: float32(u), Y: float32(dx)})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTri(i0, i3, i1)
		s.addTri(i0, i2, i3)
	}

	if cap1 && r1 > 1e-6 {
		n1 := math3d.Vec3{X: 1}
		centerIdx := s.addVertex(mhydVec3(x1, cy, cz), n1, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVertex(mhydVec3(x1, cy+r1*ca, cz+r1*sa), n1, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}

	if cap0 && r0 > 1e-6 {
		n0 := math3d.Vec3{X: -1}
		centerIdx := s.addVertex(mhydVec3(x0, cy, cz), n0, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVertex(mhydVec3(x0, cy+r0*ca, cz+r0*sa), n0, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// mhydAddCylinderZ adds a horizontal cylinder/frustum along the Z axis.
func mhydAddCylinderZ(s *mhydSubmesh, cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 || z1 <= z0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dz := z1 - z0
	slope := (r0 - r1) / dz
	sideLen := math.Sqrt(1 + slope*slope)
	nz := slope / sideLen
	nr := 1.0 / sideLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhydVec3(ca*nr, sa*nr, nz)
		s.addVertex(mhydVec3(cx+r0*ca, cy+r0*sa, z0), n, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(cx+r1*ca, cy+r1*sa, z1), n, math3d.Vec2{X: float32(u), Y: float32(dz)})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTri(i0, i3, i1)
		s.addTri(i0, i2, i3)
	}

	if cap1 && r1 > 1e-6 {
		n1 := math3d.Vec3{Z: 1}
		centerIdx := s.addVertex(mhydVec3(cx, cy, z1), n1, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVertex(mhydVec3(cx+r1*ca, cy+r1*sa, z1), n1, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}

	if cap0 && r0 > 1e-6 {
		n0 := math3d.Vec3{Z: -1}
		centerIdx := s.addVertex(mhydVec3(cx, cy, z0), n0, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVertex(mhydVec3(cx+r0*ca, cy+r0*sa, z0), n0, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// mhydAddRingY adds a hollow vertical ring (barrel hoop, catch basin wall, collar).
func mhydAddRingY(s *mhydSubmesh, cx, y0, y1, cz, rIn, rOut float64, segs int) {
	if segs < 3 || y1 <= y0 || rOut <= rIn || rIn <= 0 {
		return
	}
	dy := float32(y1 - y0)

	// Outer wall
	outBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhydVec3(ca, 0, sa)
		s.addVertex(mhydVec3(cx+rOut*ca, y0, cz+rOut*sa), n, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(cx+rOut*ca, y1, cz+rOut*sa), n, math3d.Vec2{X: float32(u), Y: dy})
	}
	for i := 0; i < segs; i++ {
		i0 := outBase + uint32(i*2)
		s.addTri(i0, i0+1, i0+3)
		s.addTri(i0, i0+3, i0+2)
	}

	// Inner wall
	inBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhydVec3(-ca, 0, -sa)
		s.addVertex(mhydVec3(cx+rIn*ca, y0, cz+rIn*sa), n, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(cx+rIn*ca, y1, cz+rIn*sa), n, math3d.Vec2{X: float32(u), Y: dy})
	}
	for i := 0; i < segs; i++ {
		i0 := inBase + uint32(i*2)
		s.addTri(i0, i0+3, i0+1)
		s.addTri(i0, i0+2, i0+3)
	}

	// Top annulus
	topBase := uint32(len(s.positions))
	nTop := math3d.Vec3{Y: 1}
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.addVertex(mhydVec3(cx+rIn*ca, y1, cz+rIn*sa), nTop, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(cx+rOut*ca, y1, cz+rOut*sa), nTop, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := topBase + uint32(i*2)
		s.addTri(i0, i0+2, i0+3)
		s.addTri(i0, i0+3, i0+1)
	}

	// Bottom annulus
	botBase := uint32(len(s.positions))
	nBot := math3d.Vec3{Y: -1}
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.addVertex(mhydVec3(cx+rIn*ca, y0, cz+rIn*sa), nBot, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(cx+rOut*ca, y0, cz+rOut*sa), nBot, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := botBase + uint32(i*2)
		s.addTri(i0, i0+3, i0+2)
		s.addTri(i0, i0+1, i0+3)
	}
}

// mhydAddRingX adds a hollow horizontal ring around the X axis (flywheel rim, pulley).
func mhydAddRingX(s *mhydSubmesh, x0, x1, cy, cz, rIn, rOut float64, segs int) {
	if segs < 3 || x1 <= x0 || rOut <= rIn || rIn <= 0 {
		return
	}
	dx := float32(x1 - x0)

	// Outer rim
	outBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhydVec3(0, ca, sa)
		s.addVertex(mhydVec3(x0, cy+rOut*ca, cz+rOut*sa), n, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(x1, cy+rOut*ca, cz+rOut*sa), n, math3d.Vec2{X: float32(u), Y: dx})
	}
	for i := 0; i < segs; i++ {
		i0 := outBase + uint32(i*2)
		s.addTri(i0, i0+3, i0+1)
		s.addTri(i0, i0+2, i0+3)
	}

	// Inner rim
	inBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhydVec3(0, -ca, -sa)
		s.addVertex(mhydVec3(x0, cy+rIn*ca, cz+rIn*sa), n, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(x1, cy+rIn*ca, cz+rIn*sa), n, math3d.Vec2{X: float32(u), Y: dx})
	}
	for i := 0; i < segs; i++ {
		i0 := inBase + uint32(i*2)
		s.addTri(i0, i0+1, i0+3)
		s.addTri(i0, i0+3, i0+2)
	}

	// +X face
	f1Base := uint32(len(s.positions))
	n1 := math3d.Vec3{X: 1}
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.addVertex(mhydVec3(x1, cy+rIn*ca, cz+rIn*sa), n1, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(x1, cy+rOut*ca, cz+rOut*sa), n1, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := f1Base + uint32(i*2)
		s.addTri(i0, i0+3, i0+2)
		s.addTri(i0, i0+1, i0+3)
	}

	// -X face
	f0Base := uint32(len(s.positions))
	n0 := math3d.Vec3{X: -1}
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.addVertex(mhydVec3(x0, cy+rIn*ca, cz+rIn*sa), n0, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(mhydVec3(x0, cy+rOut*ca, cz+rOut*sa), n0, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := f0Base + uint32(i*2)
		s.addTri(i0, i0+2, i0+3)
		s.addTri(i0, i0+3, i0+1)
	}
}

// mhydAddCoilY adds a vertical helical spring or screw thread along Y.
func mhydAddCoilY(s *mhydSubmesh, cx, y0, y1, cz, majorR, wireR float64, turns, segsPerTurn, tubeSegs int) {
	if turns < 1 || segsPerTurn < 4 || tubeSegs < 3 || y1 <= y0 || majorR <= 0 || wireR <= 0 {
		return
	}
	totalSteps := turns * segsPerTurn
	dy := y1 - y0
	ringStride := uint32(tubeSegs + 1)
	base := uint32(len(s.positions))

	for step := 0; step <= totalSteps; step++ {
		t := float64(step) / float64(totalSteps)
		ang := t * float64(turns) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := cx + majorR*ca
		py := y0 + dy*t
		pz := cz + majorR*sa

		// Outward radial vector and upward binormal.
		rad := mhydVec3(ca, 0, sa)
		up := math3d.Vec3{Y: 1}
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mhydNormalize(mhydVec3(
				cp*float64(rad.X)+sp*float64(up.X),
				cp*float64(rad.Y)+sp*float64(up.Y),
				cp*float64(rad.Z)+sp*float64(up.Z),
			))
			pos := mhydVec3(
				px+wireR*float64(n.X),
				py+wireR*float64(n.Y),
				pz+wireR*float64(n.Z),
			)
			s.addVertex(pos, n, math3d.Vec2{X: float32(t * float64(turns)), Y: float32(v)})
		}
	}

	for step := 0; step < totalSteps; step++ {
		r0 := base + uint32(step)*ringStride
		r1 := r0 + ringStride
		for j := 0; j < tubeSegs; j++ {
			j0 := uint32(j)
			j1 := j0 + 1
			s.addTri(r0+j0, r1+j1, r1+j0)
			s.addTri(r0+j0, r0+j1, r1+j1)
		}
	}
}

// mhydAddIBeamY adds a vertical structural steel I-beam column centered at (cx, cz).
func mhydAddIBeamY(s *mhydSubmesh, cx, y0, y1, cz, widthX, depthZ, flangeT, webT float64) {
	halfW := widthX * 0.5
	halfD := depthZ * 0.5
	// Front flange (+Z)
	mhydAddBox(s, cx-halfW, y0, cz+halfD-flangeT, cx+halfW, y1, cz+halfD)
	// Rear flange (-Z)
	mhydAddBox(s, cx-halfW, y0, cz-halfD, cx+halfW, y1, cz-halfD+flangeT)
	// Central web
	mhydAddBox(s, cx-webT*0.5, y0, cz-halfD+flangeT, cx+webT*0.5, y1, cz+halfD-flangeT)
}

// mhydAddPressureGauge adds a circular pressure dial gauge facing +Z.
func mhydAddPressureGauge(ms *mhydSceneMeshes, cx, cy, cz, radius, depth, needleAngle float64) {
	// Chrome bezel housing
	mhydAddCylinderZ(ms.chrome, cx, cy, cz-depth, cz, radius, radius, 16, true, true)
	// Gauge dial face
	mhydAddCylinderZ(ms.gauge, cx, cy, cz, cz+0.008, radius*0.84, radius*0.84, 16, false, true)
	// Indicator needle
	nLen := radius * 0.65
	nx := cx + nLen*math.Cos(needleAngle)
	ny := cy + nLen*math.Sin(needleAngle)
	mhydAddBeamBetween(ms.caution, mhydVec3(cx, cy, cz+0.011), mhydVec3(nx, ny, cz+0.011), 0.008, 0.008)
	// Center pin
	mhydAddCylinderZ(ms.bolster, cx, cy, cz+0.008, cz+0.016, radius*0.10, radius*0.10, 8, false, true)
}

// ============================================================================
// Preset Builders
// ============================================================================

// mhydBuildHydraulic builds a massive factory H-frame hydraulic stamping/forging press.
func mhydBuildHydraulic(opts mhydOptions, rng *mhydRNG, ms *mhydSceneMeshes) {
	// Heavy floor base feet & anchor pads (grounded at y=0).
	for _, side := range []float64{-1, 1} {
		cx := side * 0.88
		mhydAddBox(ms.frame, cx-0.28, 0.0, -0.68, cx+0.28, 0.14, 0.68)
		mhydAddBox(ms.bolster, cx-0.32, 0.0, -0.72, cx+0.32, 0.04, 0.72)
		// Corner anchor bolts
		for _, bx := range []float64{-0.24, 0.24} {
			for _, bz := range []float64{-0.60, 0.60} {
				mhydAddCylinderY(ms.chrome, cx+bx, 0.04, 0.18, bz, 0.025, 0.025, 6, false, true)
			}
		}
		// Twin upright steel I-beam columns
		mhydAddIBeamY(ms.frame, cx, 0.14, 2.52, 0.0, 0.30, 0.52, 0.06, 0.07)
		// Lower side gusset braces
		mhydAddBox(ms.frame, cx-0.12, 0.14, -0.62, cx+0.12, 0.52, -0.26)
		mhydAddBox(ms.frame, cx-0.12, 0.14, 0.26, cx+0.12, 0.52, 0.62)
		// Caution hazard trim along lower foot front
		mhydAddBox(ms.caution, cx-0.28, 0.05, 0.68, cx+0.28, 0.13, 0.71)
	}

	// Lower cross-tie base girder
	mhydAddBox(ms.frame, -0.73, 0.12, -0.30, 0.73, 0.36, 0.30)

	// Adjustable steel bolster bed (y = 0.76..1.02)
	mhydAddBox(ms.frame, -0.82, 0.72, -0.34, 0.82, 0.94, 0.34)
	mhydAddBox(ms.bolster, -0.70, 0.94, -0.38, 0.70, 1.04, 0.38)
	// Bed support locking pins on columns
	for _, side := range []float64{-1, 1} {
		for _, py := range []float64{0.66, 1.18, 1.46} {
			mhydAddCylinderZ(ms.chrome, side*0.88, py, -0.32, 0.32, 0.032, 0.032, 10, true, true)
		}
	}
	// Twin removable arbor plates on bolster bed
	mhydAddBox(ms.bolster, -0.52, 1.04, -0.26, -0.10, 1.10, 0.26)
	mhydAddBox(ms.bolster, 0.10, 1.04, -0.26, 0.52, 1.10, 0.26)
	// Lower die block bridging arbor plates
	mhydAddBox(ms.bolster, -0.30, 1.10, -0.20, 0.30, 1.18, 0.20)

	// Massive top crown box girder (y = 2.48..2.92)
	mhydAddBox(ms.frame, -1.08, 2.48, -0.44, 1.08, 2.92, 0.44)
	// Crown stiffener ribs
	for _, rx := range []float64{-0.70, -0.35, 0.35, 0.70} {
		mhydAddBox(ms.frame, rx-0.03, 2.52, -0.48, rx+0.03, 2.88, 0.48)
	}
	// Caution stripe on front crown edge
	mhydAddBox(ms.caution, -1.06, 2.49, 0.44, 1.06, 2.58, 0.46)

	// Top-mounted main hydraulic cylinder housing (y = 2.92..3.64)
	mhydAddCylinderY(ms.frame, 0, 2.92, 3.60, 0, 0.28, 0.28, 20, false, true)
	mhydAddCylinderY(ms.bolster, 0, 2.92, 2.98, 0, 0.34, 0.34, 20, true, true)
	mhydAddCylinderY(ms.bolster, 0, 3.56, 3.64, 0, 0.33, 0.33, 20, true, true)
	// Four vertical tie rods around main cylinder
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		tx, tz := 0.30*math.Cos(ang), 0.30*math.Sin(ang)
		mhydAddCylinderY(ms.chrome, tx, 2.94, 3.66, tz, 0.022, 0.022, 8, false, true)
	}

	// Side hydraulic power manifold & pipe conduit on right column
	mhydAddBox(ms.bolster, 1.04, 1.75, -0.22, 1.24, 2.25, 0.22)
	mhydAddCylinderY(ms.chrome, 1.14, 2.25, 3.28, 0.0, 0.03, 0.03, 10, false, true)
	mhydAddCylinderX(ms.chrome, 0.26, 1.16, 3.28, 0.0, 0.03, 0.03, 10, true, true)

	// Pressure dial gauge on upper-right front
	needleAngle := 0.4 + opts.Stroke*2.2 + rng.rangeFloat(-0.08, 0.08)
	mhydAddPressureGauge(ms, 0.88, 2.18, 0.32, 0.11, 0.06, needleAngle)

	// Twin chrome vertical guide rods for moving platen
	for _, side := range []float64{-1, 1} {
		mhydAddCylinderY(ms.chrome, side*0.58, 1.04, 2.48, 0.0, 0.045, 0.045, 12, false, false)
	}

	// Moving hydraulic piston ram & upper platen (stroke 0..1)
	platenTopY := 2.12 - opts.Stroke*0.64
	platenBotY := platenTopY - 0.16
	dieBotY := platenBotY - 0.14

	// Main chrome piston rod
	mhydAddCylinderY(ms.chrome, 0, platenTopY, 2.50, 0, 0.13, 0.13, 18, false, false)
	// Upper slide platen
	mhydAddBox(ms.frame, -0.68, platenBotY, -0.32, 0.68, platenTopY, 0.32)
	// Guide bushings on platen
	for _, side := range []float64{-1, 1} {
		mhydAddCylinderY(ms.caution, side*0.58, platenBotY-0.03, platenTopY+0.03, 0.0, 0.072, 0.072, 12, true, true)
	}
	// Upper forging die
	mhydAddBox(ms.bolster, -0.28, dieBotY, -0.18, 0.28, platenBotY, 0.18)

	// Twin vertical safety light curtains flanking front opening
	for _, side := range []float64{-1, 1} {
		lx := side * 0.72
		mhydAddBox(ms.caution, lx-0.035, 0.96, 0.42, lx+0.035, 2.38, 0.48)
		mhydAddBox(ms.gauge, lx-0.015, 1.02, 0.48, lx+0.015, 2.32, 0.495)
	}

	// Optional workpiece: forged steel billet on lower die
	if opts.Workpiece {
		billetH := 0.14 - opts.Stroke*0.035
		yaw := rng.rangeFloat(-0.08, 0.08)
		ax := mhydVec3(math.Cos(yaw), 0, math.Sin(yaw))
		az := mhydVec3(-math.Sin(yaw), 0, math.Cos(yaw))
		mhydAddOrientedBox(ms.workpiece, mhydVec3(0, 1.18+billetH*0.5, 0), ax, math3d.Vec3{Y: 1}, az, 0.19, billetH*0.5, 0.12)
	}
}

// mhydBuildShop builds a classic red garage 20-ton H-frame hydraulic shop press.
func mhydBuildShop(opts mhydOptions, rng *mhydRNG, ms *mhydSceneMeshes) {
	// Twin floor feet + front/rear gussets (grounded at y=0)
	for _, side := range []float64{-1, 1} {
		cx := side * 0.38
		mhydAddBox(ms.frame, cx-0.045, 0.0, -0.34, cx+0.045, 0.065, 0.34)
		// Angled stabilizer gussets
		mhydAddBeamBetween(ms.frame, mhydVec3(cx, 0.05, -0.30), mhydVec3(cx, 0.28, -0.05), 0.04, 0.05)
		mhydAddBeamBetween(ms.frame, mhydVec3(cx, 0.05, 0.30), mhydVec3(cx, 0.28, 0.05), 0.04, 0.05)
		// Upright C-channel side posts (twin flanges + back web)
		mhydAddBox(ms.frame, cx-0.05, 0.065, -0.06, cx+0.05, 1.66, -0.035)
		mhydAddBox(ms.frame, cx-0.05, 0.065, 0.035, cx+0.05, 1.66, 0.06)
		mhydAddBox(ms.frame, cx+side*0.03, 0.065, -0.04, cx+side*0.05, 1.66, 0.04)
	}

	// Twin parallel top crown crossbeams
	mhydAddBox(ms.frame, -0.45, 1.54, -0.085, 0.45, 1.66, -0.045)
	mhydAddBox(ms.frame, -0.45, 1.54, 0.045, 0.45, 1.66, 0.085)
	// Crown end bolts
	for _, side := range []float64{-1, 1} {
		mhydAddCylinderZ(ms.chrome, side*0.38, 1.60, -0.105, 0.105, 0.014, 0.014, 8, true, true)
	}

	// Movable middle bolster bed resting on twin steel bed pins
	bedY := 0.78
	for _, side := range []float64{-1, 1} {
		// Protruding chrome steel bed pins
		mhydAddCylinderZ(ms.chrome, side*0.38, bedY-0.03, -0.11, 0.11, 0.016, 0.016, 10, true, true)
	}
	// Twin bolster rails
	mhydAddBox(ms.frame, -0.42, bedY, -0.095, 0.42, bedY+0.09, -0.04)
	mhydAddBox(ms.frame, -0.42, bedY, 0.04, 0.42, bedY+0.09, 0.095)
	// Twin notched dark-steel arbor press plates
	mhydAddBox(ms.bolster, -0.22, bedY+0.09, -0.11, -0.03, bedY+0.12, 0.11)
	mhydAddBox(ms.bolster, 0.03, bedY+0.09, -0.11, 0.22, bedY+0.12, 0.11)

	// Ram carrier crossplate & hydraulic bottle jack ram
	ramTravel := opts.Stroke * 0.24
	carrierY := 1.20 - ramTravel
	mhydAddBox(ms.frame, -0.33, carrierY, -0.075, 0.33, carrierY+0.05, 0.075)

	// Bottle-jack hydraulic cylinder sitting between carrier and top crown
	mhydAddCylinderY(ms.frame, 0, carrierY+0.05, 1.54, 0, 0.068, 0.068, 16, true, true)
	mhydAddCylinderY(ms.bolster, 0, 1.52, 1.68, 0, 0.055, 0.055, 14, false, true)

	// Twin helical chrome return springs connecting carrier to crown
	for _, side := range []float64{-1, 1} {
		sx := side * 0.19
		mhydAddCoilY(ms.chrome, sx, carrierY+0.05, 1.54, 0, 0.022, 0.0055, 9, 10, 6)
	}

	// Chrome pressing ram rod & nose cap extending down from carrier
	ramBotY := carrierY - 0.16
	mhydAddCylinderY(ms.chrome, 0, ramBotY, carrierY, 0, 0.032, 0.032, 14, true, false)
	mhydAddCylinderY(ms.bolster, 0, ramBotY-0.025, ramBotY, 0, 0.045, 0.042, 14, true, true)

	// Side-mounted hand pump jack & lever handle
	mhydAddCylinderY(ms.bolster, 0.47, 0.96, 1.24, 0.0, 0.045, 0.045, 12, true, true)
	mhydAddBox(ms.frame, 0.41, 1.00, -0.05, 0.45, 1.20, 0.05)
	// Hydraulic hose bridging pump to top cylinder
	mhydAddBeamBetween(ms.bolster, mhydVec3(0.47, 1.24, 0), mhydVec3(0.06, 1.48, 0), 0.018, 0.018)
	// Angled pump lever bar + grip
	pumpAngle := 0.45 + rng.rangeFloat(-0.12, 0.12)
	pStart := mhydVec3(0.47, 1.16, 0.03)
	pEnd := mhydVec3(0.47+0.44*math.Cos(pumpAngle), 1.16+0.44*math.Sin(pumpAngle), 0.03)
	mhydAddBeamBetween(ms.chrome, pStart, pEnd, 0.016, 0.016)
	pGripStart := mhydVec3(0.47+0.32*math.Cos(pumpAngle), 1.16+0.32*math.Sin(pumpAngle), 0.03)
	mhydAddBeamBetween(ms.caution, pGripStart, pEnd, 0.026, 0.026)

	// Pressure gauge mounted atop the crown
	mhydAddPressureGauge(ms, 0.16, 1.74, 0.02, 0.055, 0.035, 0.6+opts.Stroke*2.0)
	mhydAddCylinderY(ms.chrome, 0.16, 1.66, 1.69, 0.0, 0.012, 0.012, 8, false, false)

	// Optional workpiece: pressed steel bearing ring & axle pin
	if opts.Workpiece {
		mhydAddRingY(ms.workpiece, 0, bedY+0.12, bedY+0.18, 0, 0.042, 0.078, 18)
		mhydAddCylinderY(ms.chrome, 0, bedY+0.12, bedY+0.21, 0, 0.024, 0.024, 12, false, true)
	}
}

// mhydBuildPrinting builds a historical Gutenberg wooden screw printing press.
func mhydBuildPrinting(opts mhydOptions, rng *mhydRNG, ms *mhydSceneMeshes) {
	// Heavy oak sill feet resting on y=0
	for _, side := range []float64{-1, 1} {
		cx := side * 0.50
		mhydAddBox(ms.frame, cx-0.08, 0.0, -0.48, cx+0.08, 0.14, 0.52)
		// Massive oak cheek upright posts
		mhydAddBox(ms.frame, cx-0.075, 0.14, -0.14, cx+0.075, 2.20, 0.14)
		// Rear diagonal timber braces
		mhydAddBeamBetween(ms.frame, mhydVec3(cx, 0.14, -0.42), mhydVec3(cx, 0.92, -0.10), 0.08, 0.09)
	}
	// Bottom floor cross stretcher
	mhydAddBox(ms.frame, -0.44, 0.04, -0.10, 0.44, 0.13, 0.10)

	// Cap beam (top crown), head beam (threaded nut beam), and winter beam (bed support)
	mhydAddBox(ms.frame, -0.64, 2.04, -0.17, 0.64, 2.22, 0.17)
	mhydAddBox(ms.frame, -0.44, 1.68, -0.16, 0.44, 1.88, 0.16)
	mhydAddBox(ms.frame, -0.44, 0.68, -0.16, 0.44, 0.86, 0.16)

	// Wooden carriage rails extending forward + front rounce leg stand
	for _, side := range []float64{-1, 1} {
		rx := side * 0.24
		mhydAddBox(ms.frame, rx-0.04, 0.84, -0.34, rx+0.04, 0.92, 0.98)
		// Front support legs grounded at y=0
		mhydAddBox(ms.frame, rx-0.045, 0.0, 0.84, rx+0.045, 0.84, 0.94)
	}
	// Front leg cross-rail & rounce crank shaft
	mhydAddBox(ms.frame, -0.24, 0.24, 0.86, 0.24, 0.31, 0.92)
	mhydAddCylinderX(ms.chrome, -0.32, 0.40, 0.72, 0.62, 0.022, 0.022, 10, true, true)
	mhydAddBeamBetween(ms.caution, mhydVec3(0.40, 0.72, 0.62), mhydVec3(0.40, 0.56, 0.72), 0.024, 0.024)
	mhydAddCylinderX(ms.frame, 0.40, 0.50, 0.56, 0.72, 0.018, 0.018, 8, false, true)

	// Sliding press bed (coffin) with dark slate imposing stone
	bedZ := 0.08 - opts.Stroke*0.06
	mhydAddBox(ms.frame, -0.34, 0.92, bedZ-0.32, 0.34, 0.99, bedZ+0.34)
	mhydAddBox(ms.bolster, -0.29, 0.99, bedZ-0.27, 0.29, 1.03, bedZ+0.29)

	// Hinged tympan frame angled upward at the front of the coffin
	mhydAddBeamBetween(ms.frame, mhydVec3(-0.30, 0.99, bedZ+0.32), mhydVec3(-0.30, 1.48, bedZ+0.68), 0.03, 0.03)
	mhydAddBeamBetween(ms.frame, mhydVec3(0.30, 0.99, bedZ+0.32), mhydVec3(0.30, 1.48, bedZ+0.68), 0.03, 0.03)
	mhydAddBeamBetween(ms.frame, mhydVec3(-0.30, 1.48, bedZ+0.68), mhydVec3(0.30, 1.48, bedZ+0.68), 0.03, 0.03)

	// Central threaded wooden screw & hose guide box
	platenY := 1.24 - opts.Stroke*0.18
	mhydAddCylinderY(ms.frame, 0, platenY+0.12, 2.04, 0, 0.068, 0.068, 14, false, false)
	mhydAddCoilY(ms.caution, 0, 1.48, 2.00, 0, 0.070, 0.014, 7, 12, 6)

	// Wooden till (shelf) & square hose guide
	mhydAddBox(ms.frame, -0.43, 1.38, -0.12, 0.43, 1.44, 0.12)
	mhydAddBox(ms.frame, -0.09, platenY+0.08, -0.09, 0.09, 1.46, 0.09)

	// Heavy oak/iron-faced platen
	mhydAddBox(ms.frame, -0.28, platenY+0.02, -0.24, 0.28, platenY+0.09, 0.24)
	mhydAddBox(ms.bolster, -0.27, platenY, -0.23, 0.27, platenY+0.02, 0.23)

	// Pull lever bar (Devil's tail) pivoting with stroke
	leverAngle := -0.35 + opts.Stroke*0.95
	barY := platenY + 0.36
	barLen := 0.78
	barEnd := mhydVec3(barLen*math.Cos(leverAngle), barY, barLen*math.Sin(leverAngle))
	mhydAddBeamBetween(ms.chrome, mhydVec3(0, barY, 0), barEnd, 0.028, 0.028)
	// Turned wooden handle grip at end of pull bar
	gripStart := mhydVec3((barLen-0.22)*math.Cos(leverAngle), barY, (barLen-0.22)*math.Sin(leverAngle))
	mhydAddBeamBetween(ms.caution, gripStart, barEnd, 0.046, 0.046)

	// Brass/iron reinforcement straps on cheeks
	for _, side := range []float64{-1, 1} {
		mhydAddBox(ms.caution, side*0.50-0.082, 1.72, -0.15, side*0.50+0.082, 1.84, 0.15)
	}

	// Optional workpiece: stacked parchment sheets on the imposing stone
	if opts.Workpiece {
		sheets := 5
		for i := 0; i < sheets; i++ {
			sy := 1.03 + float64(i)*0.008
			yaw := rng.rangeFloat(-0.04, 0.04)
			ax := mhydVec3(math.Cos(yaw), 0, math.Sin(yaw))
			az := mhydVec3(-math.Sin(yaw), 0, math.Cos(yaw))
			mhydAddOrientedBox(ms.workpiece, mhydVec3(0, sy+0.003, bedZ), ax, math3d.Vec3{Y: 1}, az, 0.21, 0.003, 0.17)
		}
	}
}

// mhydBuildWine builds a rustic medieval/vineyard slatted oak basket wine/cider press.
func mhydBuildWine(opts mhydOptions, rng *mhydRNG, ms *mhydSceneMeshes) {
	// Sturdy 4-legged oak trestle base (grounded at y=0)
	for _, sx := range []float64{-0.40, 0.40} {
		for _, sz := range []float64{-0.40, 0.40} {
			mhydAddBox(ms.frame, sx-0.06, 0.0, sz-0.06, sx+0.06, 0.54, sz+0.06)
		}
	}
	// Cross stretchers
	mhydAddBox(ms.frame, -0.40, 0.16, -0.42, 0.40, 0.24, -0.36)
	mhydAddBox(ms.frame, -0.40, 0.16, 0.36, 0.40, 0.24, 0.42)
	mhydAddBox(ms.frame, -0.42, 0.16, -0.40, -0.36, 0.24, 0.40)
	mhydAddBox(ms.frame, 0.36, 0.16, -0.40, 0.42, 0.24, 0.40)

	// Circular juice catch basin + raised rim + front pouring spout
	mhydAddCylinderY(ms.bolster, 0, 0.50, 0.58, 0, 0.56, 0.56, 24, true, true)
	mhydAddRingY(ms.bolster, 0, 0.58, 0.67, 0, 0.49, 0.56, 24)
	// Front pouring spout trough (+Z)
	mhydAddBox(ms.bolster, -0.07, 0.55, 0.52, 0.07, 0.58, 0.78)
	mhydAddBox(ms.bolster, -0.08, 0.55, 0.52, -0.055, 0.63, 0.76)
	mhydAddBox(ms.bolster, 0.055, 0.55, 0.52, 0.08, 0.63, 0.76)

	// Cylindrical slatted oak stave basket (16 individual vertical staves)
	staveCount := 16
	basketR := 0.39
	for i := 0; i < staveCount; i++ {
		ang := float64(i) / float64(staveCount) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		jitter := rng.rangeFloat(-0.004, 0.004)
		cx := (basketR + jitter) * ca
		cz := (basketR + jitter) * sa
		ax := mhydVec3(-sa, 0, ca)
		az := mhydVec3(ca, 0, sa)
		mhydAddOrientedBox(ms.frame, mhydVec3(cx, 0.96, cz), ax, math3d.Vec3{Y: 1}, az, 0.062, 0.37, 0.018)
	}

	// Twin dark iron/caution barrel hoops binding the slatted basket
	for _, hy := range []float64{0.72, 1.18} {
		mhydAddRingY(ms.caution, 0, hy, hy+0.045, 0, basketR+0.015, basketR+0.036, 24)
		// Hoop tension clasp lugs
		mhydAddBox(ms.bolster, basketR+0.03, hy-0.005, -0.035, basketR+0.08, hy+0.05, 0.035)
		mhydAddBox(ms.bolster, -basketR-0.08, hy-0.005, -0.035, -basketR-0.03, hy+0.05, 0.035)
	}

	// Central vertical cast-iron threaded screw rod rising from center
	mhydAddCylinderY(ms.chrome, 0, 0.58, 1.92, 0, 0.036, 0.036, 14, false, true)
	mhydAddCoilY(ms.chrome, 0, 1.05, 1.88, 0, 0.038, 0.009, 14, 10, 5)

	// Descending wooden follower disc, spacer blocks & cast-iron ratchet press head
	discY := 1.24 - opts.Stroke*0.30
	mhydAddCylinderY(ms.frame, 0, discY, discY+0.055, 0, basketR-0.025, basketR-0.025, 20, true, true)
	// Cross spacer timber blocks
	mhydAddBox(ms.frame, -0.26, discY+0.055, -0.05, 0.26, discY+0.13, 0.05)
	// Cast-iron ratchet hub collar
	ratchetY := discY + 0.13
	mhydAddCylinderY(ms.bolster, 0, ratchetY, ratchetY+0.13, 0, 0.11, 0.09, 14, true, true)
	mhydAddRingY(ms.caution, 0, ratchetY+0.02, ratchetY+0.08, 0, 0.10, 0.13, 12)

	// Horizontal iron crank lever bar extending from ratchet head
	leverAngle := opts.Stroke*2.4 + rng.rangeFloat(-0.15, 0.15)
	lStart := mhydVec3(0, ratchetY+0.07, 0)
	lEnd := mhydVec3(0.68*math.Cos(leverAngle), ratchetY+0.07, 0.68*math.Sin(leverAngle))
	mhydAddBeamBetween(ms.chrome, lStart, lEnd, 0.024, 0.024)
	// Wooden lever grip
	gStart := mhydVec3(0.48*math.Cos(leverAngle), ratchetY+0.07, 0.48*math.Sin(leverAngle))
	mhydAddBeamBetween(ms.frame, gStart, lEnd, 0.038, 0.038)

	// Optional workpiece: crushed grape mash inside basket + wooden juice bucket under spout
	if opts.Workpiece {
		mhydAddCylinderY(ms.workpiece, 0, 0.58, discY, 0, basketR-0.028, basketR-0.028, 18, false, true)
		// Juice bucket resting at y=0 under the front spout
		mhydAddCylinderY(ms.frame, 0, 0.0, 0.34, 0.74, 0.14, 0.18, 16, true, false)
		mhydAddRingY(ms.caution, 0, 0.08, 0.105, 0.74, 0.145, 0.158, 16)
		mhydAddRingY(ms.caution, 0, 0.24, 0.265, 0.74, 0.168, 0.182, 16)
		// Wine/juice level inside bucket
		mhydAddCylinderY(ms.workpiece, 0, 0.26, 0.28, 0.74, 0.155, 0.155, 16, false, true)
	}
}

// mhydBuildStamping builds a heavy enclosed C-frame industrial metal punch/stamping press.
func mhydBuildStamping(opts mhydOptions, rng *mhydRNG, ms *mhydSceneMeshes) {
	// Heavy cast-iron C-frame base pedestal (grounded at y=0)
	mhydAddBox(ms.frame, -0.62, 0.0, -0.78, 0.62, 0.74, 0.64)
	// Anchor flange skirt at y=0
	mhydAddBox(ms.bolster, -0.68, 0.0, -0.84, 0.68, 0.06, 0.70)
	// Caution hazard bumper along front base
	mhydAddBox(ms.caution, -0.62, 0.06, 0.64, 0.62, 0.16, 0.67)

	// Thick rear spine column of C-frame
	mhydAddBox(ms.frame, -0.54, 0.74, -0.78, 0.54, 2.52, -0.14)
	// Cast side stiffening ribs on spine
	for _, side := range []float64{-1, 1} {
		mhydAddBox(ms.frame, side*0.54-0.04, 0.74, -0.68, side*0.54+0.04, 2.42, -0.22)
	}

	// Overhanging upper C-frame crown throat (y = 1.68..2.52)
	mhydAddBox(ms.frame, -0.54, 1.68, -0.14, 0.54, 2.52, 0.62)
	// Caution hazard stripe on front overhang lip
	mhydAddBox(ms.caution, -0.54, 1.68, 0.62, 0.54, 1.77, 0.645)

	// Thick machined steel die bolster table & lower die
	mhydAddBox(ms.bolster, -0.56, 0.74, -0.14, 0.56, 0.92, 0.62)
	mhydAddBox(ms.bolster, -0.34, 0.92, 0.02, 0.34, 1.02, 0.44)

	// Twin vertical gib guide rails flanking the ram
	for _, side := range []float64{-1, 1} {
		mhydAddBox(ms.chrome, side*0.26-0.035, 1.38, 0.10, side*0.26+0.035, 1.88, 0.36)
	}

	// Descending vertical punch ram & upper die (driven by stroke)
	ramBotY := 1.44 - opts.Stroke*0.36
	mhydAddBox(ms.chrome, -0.22, ramBotY, 0.10, 0.22, 1.78, 0.36)
	mhydAddBox(ms.bolster, -0.26, ramBotY-0.08, 0.06, 0.26, ramBotY, 0.40)

	// Large spoked cast-iron flywheel on right side (+X)
	fwX0, fwX1 := 0.58, 0.74
	fwY, fwZ := 2.08, -0.36
	mhydAddCylinderX(ms.chrome, 0.48, 0.78, fwY, fwZ, 0.065, 0.065, 14, true, true)
	mhydAddRingX(ms.bolster, fwX0, fwX1, fwY, fwZ, 0.32, 0.44, 24)
	mhydAddCylinderX(ms.bolster, fwX0+0.02, fwX1-0.02, fwY, fwZ, 0.11, 0.11, 14, true, true)
	// 5 flywheel spokes
	spokeOffset := opts.Stroke*1.8 + rng.rangeFloat(-0.2, 0.2)
	for i := 0; i < 5; i++ {
		ang := spokeOffset + float64(i)*2*math.Pi/5.0
		p0 := mhydVec3(0.66, fwY+0.09*math.Cos(ang), fwZ+0.09*math.Sin(ang))
		p1 := mhydVec3(0.66, fwY+0.34*math.Cos(ang), fwZ+0.34*math.Sin(ang))
		mhydAddBeamBetween(ms.bolster, p0, p1, 0.05, 0.05)
	}

	// Pressure / tonnage gauge on front crown
	mhydAddPressureGauge(ms, -0.28, 2.18, 0.63, 0.09, 0.04, 0.5+opts.Stroke*2.1)

	// Free-standing dual palm-button safety pedestal in front (z = +1.05, grounded at y=0)
	mhydAddBox(ms.bolster, -0.24, 0.0, 0.90, 0.24, 0.05, 1.20)
	mhydAddCylinderY(ms.frame, 0, 0.05, 0.92, 1.05, 0.055, 0.055, 12, false, true)
	// Control bar housing
	mhydAddBox(ms.frame, -0.34, 0.90, 0.96, 0.34, 1.04, 1.14)
	// Twin yellow safety palm buttons + central red E-stop
	for _, bx := range []float64{-0.22, 0.22} {
		mhydAddRingY(ms.bolster, bx, 1.04, 1.09, 1.05, 0.045, 0.062, 12)
		mhydAddCylinderY(ms.caution, bx, 1.04, 1.08, 1.05, 0.042, 0.042, 12, false, true)
	}
	mhydAddCylinderY(ms.gauge, 0, 1.04, 1.10, 1.05, 0.032, 0.036, 12, false, true)
	// Floor conduit linking pedestal to press base
	mhydAddBox(ms.bolster, -0.04, 0.0, 0.64, 0.04, 0.035, 0.92)

	// Optional workpiece: stamped sheet metal blank on lower die
	if opts.Workpiece {
		mhydAddBox(ms.workpiece, -0.32, 1.02, 0.04, 0.32, 1.042, 0.42)
	}
}

// mhydBuildScifi builds a futuristic glowing plasma-forging compression press.
func mhydBuildScifi(opts mhydOptions, rng *mhydRNG, ms *mhydSceneMeshes) {
	// Heavy armored octagonal base plinth (grounded at y=0)
	mhydAddCylinderY(ms.frame, 0, 0.0, 0.28, 0, 1.08, 0.98, 8, true, true)
	mhydAddCylinderY(ms.bolster, 0, 0.28, 0.36, 0, 0.90, 0.86, 8, true, true)
	// Glowing plasma conduit ring around base perimeter
	mhydAddRingY(ms.gauge, 0, 0.14, 0.19, 0, 0.99, 1.05, 8)

	// Twin canted armored gantry pylons with cooling fins
	for _, side := range []float64{-1, 1} {
		// Lower pylon strut leaning slightly outward
		mhydAddBeamBetween(ms.frame, mhydVec3(side*0.76, 0.28, 0), mhydVec3(side*0.88, 1.48, 0), 0.42, 0.26)
		// Upper pylon strut leaning back inward to crown
		mhydAddBeamBetween(ms.frame, mhydVec3(side*0.88, 1.48, 0), mhydVec3(side*0.66, 2.66, 0), 0.38, 0.24)
		// Cooling heat-sink fins along outer pylon edge
		for f := 0; f < 5; f++ {
			fy := 0.85 + float64(f)*0.24
			mhydAddBox(ms.bolster, side*0.92-0.06, fy, -0.18, side*0.92+0.06, fy+0.05, 0.18)
		}
		// Reinforced blast shield side framing & glowing safety strips
		mhydAddBox(ms.caution, side*0.62-0.04, 0.40, 0.38, side*0.62+0.04, 2.28, 0.46)
		mhydAddBox(ms.gauge, side*0.62-0.015, 0.50, 0.46, side*0.62+0.015, 2.18, 0.48)
		// Angled armor blast shield wing panels
		mhydAddBox(ms.bolster, side*0.54-0.03, 0.56, 0.28, side*0.54+0.03, 2.08, 0.42)
	}

	// Overhead containment crown & twin dorsal plasma capacitor pods
	mhydAddBox(ms.frame, -0.86, 2.42, -0.44, 0.86, 2.86, 0.44)
	mhydAddBox(ms.bolster, -0.68, 2.86, -0.32, 0.68, 3.00, 0.32)
	for _, side := range []float64{-1, 1} {
		mhydAddCylinderY(ms.chrome, side*0.44, 2.98, 3.30, 0, 0.14, 0.12, 16, true, true)
		mhydAddRingY(ms.gauge, side*0.44, 3.06, 3.22, 0, 0.135, 0.155, 16)
	}

	// Electromagnetic forging anvil pedestal
	mhydAddCylinderY(ms.bolster, 0, 0.36, 0.82, 0, 0.46, 0.40, 12, false, true)
	mhydAddRingY(ms.gauge, 0, 0.76, 0.83, 0, 0.36, 0.42, 16)
	mhydAddCylinderY(ms.chrome, 0, 0.82, 0.90, 0, 0.30, 0.28, 12, false, true)

	// Telescoping plasma-core compression ram (stroke 0..1)
	ramBotY := 1.88 - opts.Stroke*0.72
	// Outer titanium actuator sleeve
	mhydAddCylinderY(ms.chrome, 0, ramBotY+0.26, 2.46, 0, 0.22, 0.24, 16, true, false)
	// Glowing plasma core cylinder
	mhydAddCylinderY(ms.gauge, 0, ramBotY+0.06, ramBotY+0.32, 0, 0.15, 0.15, 16, true, true)
	// Lower compression focus ring & emitter head
	mhydAddRingY(ms.bolster, 0, ramBotY, ramBotY+0.10, 0, 0.14, 0.26, 12)
	mhydAddRingY(ms.caution, 0, ramBotY+0.10, ramBotY+0.15, 0, 0.18, 0.25, 12)

	// Side diagnostic holographic console on right front
	mhydAddBox(ms.frame, 0.78, 0.0, 0.46, 1.04, 1.06, 0.74)
	mhydAddBox(ms.gauge, 0.81, 0.82, 0.74, 1.01, 1.02, 0.765)

	// Optional workpiece: glowing superheated alloy ingot on anvil
	if opts.Workpiece {
		yaw := rng.rangeFloat(-0.2, 0.2)
		ax := mhydVec3(math.Cos(yaw), 0, math.Sin(yaw))
		az := mhydVec3(-math.Sin(yaw), 0, math.Cos(yaw))
		ingotH := 0.14 - opts.Stroke*0.03
		mhydAddOrientedBox(ms.workpiece, mhydVec3(0, 0.90+ingotH*0.5, 0), ax, math3d.Vec3{Y: 1}, az, 0.18, ingotH*0.5, 0.13)
	}
}

// ============================================================================
// Scene Assembly & GLB Export
// ============================================================================

func mhydBuild(opts mhydOptions) (*scenemodel.Built, mhydReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhydDefaultPreset
	}
	switch preset {
	case "hydraulic", "shop", "printing", "wine", "stamping", "scifi":
	default:
		return nil, mhydReport{}, fmt.Errorf("gen mesh press: invalid style %q", opts.Preset)
	}

	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mhydReport{}, fmt.Errorf("gen mesh press: invalid scale %v", opts.Scale)
	}
	if math.IsNaN(opts.Stroke) || math.IsInf(opts.Stroke, 0) || opts.Stroke < 0 || opts.Stroke > 1 {
		return nil, mhydReport{}, fmt.Errorf("gen mesh press: invalid stroke %v", opts.Stroke)
	}

	colorName := strings.ToLower(strings.TrimSpace(opts.Color))
	if colorName == "" {
		colorName = mhydPresetDefaultColor(preset)
	}
	switch colorName {
	case "red", "gray", "yellow", "wood", "scifi":
	default:
		return nil, mhydReport{}, fmt.Errorf("gen mesh press: invalid color %q", opts.Color)
	}

	normOpts := mhydOptions{
		Preset:    preset,
		Scale:     opts.Scale,
		Stroke:    opts.Stroke,
		Workpiece: opts.Workpiece,
		Color:     colorName,
		Seed:      opts.Seed,
	}

	ms := &mhydSceneMeshes{
		frame:     &mhydSubmesh{},
		chrome:    &mhydSubmesh{},
		bolster:   &mhydSubmesh{},
		gauge:     &mhydSubmesh{},
		caution:   &mhydSubmesh{},
		workpiece: &mhydSubmesh{},
	}
	rng := mhydNewRNG(normOpts.Seed)

	switch preset {
	case "hydraulic":
		mhydBuildHydraulic(normOpts, rng, ms)
	case "shop":
		mhydBuildShop(normOpts, rng, ms)
	case "printing":
		mhydBuildPrinting(normOpts, rng, ms)
	case "wine":
		mhydBuildWine(normOpts, rng, ms)
	case "stamping":
		mhydBuildStamping(normOpts, rng, ms)
	case "scifi":
		mhydBuildScifi(normOpts, rng, ms)
	}

	allSubs := []*mhydSubmesh{ms.frame, ms.chrome, ms.bolster, ms.gauge, ms.caution, ms.workpiece}

	// Ground cleanly to y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	s := float32(normOpts.Scale)
	yShift := float32(minY)
	for _, sub := range allSubs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: p.X * s,
				Y: (p.Y - yShift) * s,
				Z: p.Z * s,
			}
		}
	}

	frameColor, frameRough, frameMetal := mhydFramePalette(colorName)

	// Material definitions tailored per preset.
	chromeMat := scenemodel.Material{
		Name:      "press_chrome_ram",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.84, W: 1.0},
		Roughness: 0.16,
		Metallic:  0.94,
	}
	bolsterMat := scenemodel.Material{
		Name:      "press_machined_steel",
		BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
		Roughness: 0.36,
		Metallic:  0.84,
	}
	gaugeMat := scenemodel.Material{
		Name:      "press_gauge_dial",
		BaseColor: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.88, W: 1.0},
		Roughness: 0.18,
		Metallic:  0.08,
	}
	cautionMat := scenemodel.Material{
		Name:      "press_caution_trim",
		BaseColor: math3d.Vec4{X: 0.82, Y: 0.56, Z: 0.04, W: 1.0},
		Roughness: 0.42,
		Metallic:  0.18,
	}
	workpieceMat := scenemodel.Material{
		Name:      "press_workpiece",
		BaseColor: math3d.Vec4{X: 0.36, Y: 0.38, Z: 0.42, W: 1.0},
		Roughness: 0.32,
		Metallic:  0.82,
	}

	switch preset {
	case "printing":
		chromeMat = scenemodel.Material{
			Name:      "press_forged_iron",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.18, Z: 0.20, W: 1.0},
			Roughness: 0.54,
			Metallic:  0.78,
		}
		bolsterMat = scenemodel.Material{
			Name:      "press_imposing_stone",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
			Roughness: 0.68,
			Metallic:  0.04,
		}
		cautionMat = scenemodel.Material{
			Name:      "press_brass_fittings",
			BaseColor: math3d.Vec4{X: 0.58, Y: 0.40, Z: 0.12, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.82,
		}
		workpieceMat = scenemodel.Material{
			Name:      "press_parchment",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.74, Z: 0.58, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.0,
		}
	case "wine":
		chromeMat = scenemodel.Material{
			Name:      "press_cast_iron_screw",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.18, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.80,
		}
		bolsterMat = scenemodel.Material{
			Name:      "press_catch_basin",
			BaseColor: math3d.Vec4{X: 0.19, Y: 0.14, Z: 0.10, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.12,
		}
		cautionMat = scenemodel.Material{
			Name:      "press_iron_hoops",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.11, Z: 0.12, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.75,
		}
		workpieceMat = scenemodel.Material{
			Name:      "press_grape_mash",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.04, Z: 0.10, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.02,
		}
	case "scifi":
		gaugeMat = scenemodel.Material{
			Name:      "press_plasma_core",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.76, Z: 0.96, W: 1.0},
			Roughness: 0.14,
			Metallic:  0.10,
			Emissive:  math3d.Vec3{X: 0.20, Y: 1.90, Z: 2.40},
		}
		workpieceMat = scenemodel.Material{
			Name:      "press_plasma_ingot",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.42, Z: 0.08, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.40,
			Emissive:  math3d.Vec3{X: 2.10, Y: 0.78, Z: 0.12},
		}
	}

	type matEntry struct {
		sub *mhydSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: ms.frame,
			mat: scenemodel.Material{
				Name:        "press_frame",
				DoubleSided: true,
				BaseColor:   frameColor,
				Roughness:   frameRough,
				Metallic:    frameMetal,
			},
		},
		{sub: ms.chrome, mat: chromeMat},
		{sub: ms.bolster, mat: bolsterMat},
		{sub: ms.gauge, mat: gaugeMat},
		{sub: ms.caution, mat: cautionMat},
		{sub: ms.workpiece, mat: workpieceMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("press")
	if err := root.AddChild(node); err != nil {
		return nil, mhydReport{}, fmt.Errorf("gen mesh press: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"press": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "press",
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

	rep := mhydReport{
		Preset:    normOpts.Preset,
		Color:     normOpts.Color,
		Scale:     normOpts.Scale,
		Stroke:    normOpts.Stroke,
		Workpiece: normOpts.Workpiece,
		Seed:      normOpts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mhydCleanVec3(bMin),
		BoundsMax: mhydCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhydWriteGLB(outPath string, opts mhydOptions) (mhydReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhydReport{}, errors.New("gen mesh press: output path is required")
	}

	built, rep, err := mhydBuild(opts)
	if err != nil {
		return mhydReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhydReport{}, fmt.Errorf("gen mesh press: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mhydReport{}, fmt.Errorf("gen mesh press: mkdir: %w", err)
	}
	if err := mhydWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhydReport{}, fmt.Errorf("gen mesh press: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mhydWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpress-*.tmp")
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
