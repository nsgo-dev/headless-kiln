package meshha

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
	mhndtDefaultStyle    = "classic"
	mhndtDefaultWidth    = 0.52
	mhndtDefaultDepth    = 0.48
	mhndtDefaultHeight   = 1.28
	mhndtDefaultTilt     = 12.0
	mhndtDefaultCargo    = 0
	mhndtDefaultMaterial = ""
	mhndtDefaultSeed     = int64(1)

	mhndtMinWidth  = 0.35
	mhndtMaxWidth  = 0.90
	mhndtMinDepth  = 0.30
	mhndtMaxDepth  = 0.95
	mhndtMinHeight = 0.85
	mhndtMaxHeight = 2.00
	mhndtMinTilt   = 0.0
	mhndtMaxTilt   = 45.0
	mhndtMinCargo  = 0
	mhndtMaxCargo  = 4
)

var MeshhandtruckCommand = &clikit.Command{
	Name:    "meshhandtruck",
	Summary: "Generate procedural warehouse hand truck and sack dolly GLBs (classic, appliance, convertible)",
	Define:  mhndtDefine,
}

type mhndtOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Tilt     float64
	Cargo    int
	Seed     int64
}

type mhndtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tilt      float64    `json:"tilt"`
	Cargo     int        `json:"cargo"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhndtResult struct {
	clikit.Result
	mhndtReport
}

func mhndtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		tilt     float64
		cargo    int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhndtDefaultStyle, "hand truck `style`: classic, appliance, or convertible")
	fs.StringVar(&material, "material", mhndtDefaultMaterial, "frame `material` preset: steel-red, industrial-blue, safety-yellow, brushed-aluminum, or galvanized (empty uses style default)")
	fs.Float64Var(&width, "width", mhndtDefaultWidth, "overall truck width along X in `meters` in [0.35, 0.90]")
	fs.Float64Var(&depth, "depth", mhndtDefaultDepth, "overall truck depth along Z in `meters` in [0.30, 0.95]")
	fs.Float64Var(&height, "height", mhndtDefaultHeight, "overall frame height along Y in `meters` in [0.85, 2.00]")
	fs.Float64Var(&tilt, "tilt", mhndtDefaultTilt, "backward rolling tilt angle in `degrees` in [0, 45]")
	fs.IntVar(&cargo, "cargo", mhndtDefaultCargo, "number of stacked cardboard cargo `boxes` (0..4)")
	fs.Int64Var(&seed, "seed", mhndtDefaultSeed, "deterministic PRNG `seed` for cargo box sizing and placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh handtruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh handtruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhndtValidStyle(style) {
			return clikit.Usagef("-style must be classic, appliance, or convertible, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mhndtDefaultMaterialForStyle(style)
		}
		if !mhndtValidMaterial(material) {
			return clikit.Usagef("-material must be steel-red, industrial-blue, safety-yellow, brushed-aluminum, or galvanized, got %q", material)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mhndtMinWidth || width > mhndtMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.2f, %.2f], got %v", mhndtMinWidth, mhndtMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mhndtMinDepth || depth > mhndtMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.2f], got %v", mhndtMinDepth, mhndtMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mhndtMinHeight || height > mhndtMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", mhndtMinHeight, mhndtMaxHeight, height)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < mhndtMinTilt || tilt > mhndtMaxTilt {
			return clikit.Usagef("-tilt must be finite and in [%.0f, %.0f], got %v", mhndtMinTilt, mhndtMaxTilt, tilt)
		}
		if cargo < mhndtMinCargo || cargo > mhndtMaxCargo {
			return clikit.Usagef("-cargo must be in [%d, %d], got %d", mhndtMinCargo, mhndtMaxCargo, cargo)
		}

		opts := mhndtOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Tilt:     tilt,
			Cargo:    cargo,
			Seed:     seed,
		}

		rep, err := mhndtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhndtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhandtruck"},
			mhndtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, %.2fx%.2fx%.2fm, tilt=%.1fdeg, cargo=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Tilt, rep.Cargo, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhndtValidStyle(style string) bool {
	switch style {
	case "classic", "appliance", "convertible":
		return true
	default:
		return false
	}
}

func mhndtDefaultMaterialForStyle(style string) string {
	switch style {
	case "appliance":
		return "industrial-blue"
	case "convertible":
		return "brushed-aluminum"
	default:
		return "steel-red"
	}
}

func mhndtValidMaterial(mat string) bool {
	switch mat {
	case "steel-red", "industrial-blue", "safety-yellow", "brushed-aluminum", "galvanized":
		return true
	default:
		return false
	}
}

// mhndtRNG is a deterministic SplitMix64 PRNG for repeatable cargo variation.
type mhndtRNG struct {
	state uint64
}

func mhndtNewRNG(seed int64) *mhndtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mhndtRNG{state: s}
}

func (r *mhndtRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhndtRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mhndtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mhndtVec3 struct {
	x, y, z float64
}

func mhndtV(x, y, z float64) mhndtVec3 {
	return mhndtVec3{x: x, y: y, z: z}
}

func (v mhndtVec3) add(o mhndtVec3) mhndtVec3 {
	return mhndtVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mhndtVec3) sub(o mhndtVec3) mhndtVec3 {
	return mhndtVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mhndtVec3) scale(s float64) mhndtVec3 {
	return mhndtVec3{v.x * s, v.y * s, v.z * s}
}

func (v mhndtVec3) cross(o mhndtVec3) mhndtVec3 {
	return mhndtVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mhndtVec3) dot(o mhndtVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mhndtVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mhndtVec3) norm() mhndtVec3 {
	l := v.length()
	if l < 1e-12 {
		return mhndtVec3{0, 1, 0}
	}
	return mhndtVec3{v.x / l, v.y / l, v.z / l}
}

func mhndtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// mhndtTilt rotates point p backward around the X-axis passing through pivot by angle rad.
func mhndtTilt(p, pivot mhndtVec3, rad float64) mhndtVec3 {
	if math.Abs(rad) < 1e-12 {
		return p
	}
	c := math.Cos(rad)
	s := math.Sin(rad)
	dy := p.y - pivot.y
	dz := p.z - pivot.z
	return mhndtVec3{
		x: p.x,
		y: pivot.y + dy*c + dz*s,
		z: pivot.z - dy*s + dz*c,
	}
}

func mhndtTiltDir(d mhndtVec3, rad float64) mhndtVec3 {
	if math.Abs(rad) < 1e-12 {
		return d
	}
	c := math.Cos(rad)
	s := math.Sin(rad)
	return mhndtVec3{
		x: d.x,
		y: d.y*c + d.z*s,
		z: -d.y*s + d.z*c,
	}
}

type mhndtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mhndtSubmesh) addTri(a, b, c mhndtVec3, ua, ub, uc [2]float64) {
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

func (s *mhndtSubmesh) addQuad(a, b, c, d mhndtVec3, u0, v0, u1, v1 float64) {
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

func (s *mhndtSubmesh) addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3 mhndtVec3) {
	s.addQuad(t0, t1, t2, t3, 0, 0, 1, 1)
	s.addQuad(b3, b2, b1, b0, 0, 0, 1, 1)
	s.addQuad(b0, b1, t1, t0, 0, 0, 1, 1)
	s.addQuad(b1, b2, t2, t1, 0, 0, 1, 1)
	s.addQuad(b2, b3, t3, t2, 0, 0, 1, 1)
	s.addQuad(b3, b0, t0, t3, 0, 0, 1, 1)
}

func (s *mhndtSubmesh) addOrientedBox(center, axisX, axisY, axisZ mhndtVec3, sx, sy, sz float64) {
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

func (s *mhndtSubmesh) addCylinder(p0, p1 mhndtVec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-8 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	up := mhndtV(0, 1, 0)
	if math.Abs(dir.dot(up)) > 0.92 {
		up = mhndtV(1, 0, 0)
	}
	u := dir.cross(up).norm()
	v := dir.cross(u).norm()

	ring0 := make([]mhndtVec3, segs)
	ring1 := make([]mhndtVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		ring0[i] = p0.add(radial.scale(r0))
		ring1[i] = p1.add(radial.scale(r1))
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i], u0, 0, u1, 1)
	}
	if capStart && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			s.addTri(p0, ring0[ni], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if capEnd && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			s.addTri(p1, ring1[i], ring1[ni], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

// addTube sweeps a circular cross-section along pts using parallel transport frames.
func (s *mhndtSubmesh) addTube(pts []mhndtVec3, radius float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || radius <= 1e-6 || segs < 3 {
		return
	}
	n := len(pts)
	tangents := make([]mhndtVec3, n)
	for i := 0; i < n; i++ {
		switch i {
		case 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case n - 1:
			tangents[i] = pts[n-1].sub(pts[n-2]).norm()
		default:
			tPrev := pts[i].sub(pts[i-1]).norm()
			tNext := pts[i+1].sub(pts[i]).norm()
			sum := tPrev.add(tNext)
			if sum.length() < 1e-6 {
				tangents[i] = tNext
			} else {
				tangents[i] = sum.norm()
			}
		}
	}

	ref := mhndtV(0, 1, 0)
	if math.Abs(tangents[0].dot(ref)) > 0.9 {
		ref = mhndtV(1, 0, 0)
	}
	u := tangents[0].cross(ref).norm()
	v := tangents[0].cross(u).norm()

	rings := make([][]mhndtVec3, n)
	for i := 0; i < n; i++ {
		if i > 0 {
			// Parallel transport previous normal frame onto tangents[i].
			proj := u.sub(tangents[i].scale(u.dot(tangents[i])))
			if proj.length() > 1e-6 {
				u = proj.norm()
			} else {
				alt := mhndtV(1, 0, 0)
				if math.Abs(tangents[i].dot(alt)) > 0.9 {
					alt = mhndtV(0, 0, 1)
				}
				u = tangents[i].cross(alt).norm()
			}
			v = tangents[i].cross(u).norm()
		}
		ring := make([]mhndtVec3, segs)
		for j := 0; j < segs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[j] = pts[i].add(u.scale(ca * radius)).add(v.scale(sa * radius))
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			s.addQuad(rings[i][j], rings[i][nj], rings[i+1][nj], rings[i+1][j], u0, v0, u1, v1)
		}
	}

	if capStart {
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			s.addTri(pts[0], rings[0][nj], rings[0][j], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if capEnd {
		last := n - 1
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			s.addTri(pts[last], rings[last][j], rings[last][nj], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

// mhndtMaterialSpec defines a PBR material in the hand truck assembly.
type mhndtMaterialSpec struct {
	name      string
	color     math3d.Vec4
	metallic  float32
	roughness float32
}

type mhndtBuilder struct {
	order    []string
	submesh  map[string]*mhndtSubmesh
	matSpecs map[string]mhndtMaterialSpec
	pivot    mhndtVec3
	tiltRad  float64
}

func mhndtNewBuilder(opts mhndtOptions, pivot mhndtVec3) *mhndtBuilder {
	b := &mhndtBuilder{
		submesh:  make(map[string]*mhndtSubmesh),
		matSpecs: make(map[string]mhndtMaterialSpec),
		pivot:    pivot,
		tiltRad:  opts.Tilt * math.Pi / 180.0,
	}

	frameColor, frameMetal, frameRough := mhndtFramePresetColors(opts.Material)
	toeColor, toeMetal, toeRough := mhndtToePresetColors(opts.Material)
	guardColor, guardMetal, guardRough := mhndtGuardPresetColors(opts.Material)
	rimColor, rimMetal, rimRough := mhndtRimPresetColors(opts.Style, opts.Material)

	b.registerMat(mhndtMaterialSpec{
		name:      "frame_paint",
		color:     frameColor,
		metallic:  frameMetal,
		roughness: frameRough,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "steel_toe",
		color:     toeColor,
		metallic:  toeMetal,
		roughness: toeRough,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "guard_metal",
		color:     guardColor,
		metallic:  guardMetal,
		roughness: guardRough,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "steel_hardware",
		color:     math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.77, W: 1},
		metallic:  0.88,
		roughness: 0.26,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "wheel_rim",
		color:     rimColor,
		metallic:  rimMetal,
		roughness: rimRough,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "rubber_tire",
		color:     math3d.Vec4{X: 0.11, Y: 0.115, Z: 0.12, W: 1},
		metallic:  0.0,
		roughness: 0.88,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "rubber_grip",
		color:     math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.175, W: 1},
		metallic:  0.0,
		roughness: 0.78,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "strap_webbing",
		color:     math3d.Vec4{X: 0.85, Y: 0.42, Z: 0.08, W: 1},
		metallic:  0.0,
		roughness: 0.85,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "glide_belt",
		color:     math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.22, W: 1},
		metallic:  0.0,
		roughness: 0.82,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "caster_poly",
		color:     math3d.Vec4{X: 0.72, Y: 0.16, Z: 0.14, W: 1},
		metallic:  0.05,
		roughness: 0.42,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "cardboard_box",
		color:     math3d.Vec4{X: 0.69, Y: 0.53, Z: 0.35, W: 1},
		metallic:  0.0,
		roughness: 0.88,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "packing_tape",
		color:     math3d.Vec4{X: 0.77, Y: 0.65, Z: 0.46, W: 1},
		metallic:  0.0,
		roughness: 0.34,
	})
	b.registerMat(mhndtMaterialSpec{
		name:      "shipping_label",
		color:     math3d.Vec4{X: 0.92, Y: 0.90, Z: 0.86, W: 1},
		metallic:  0.0,
		roughness: 0.74,
	})

	return b
}

func mhndtFramePresetColors(preset string) (math3d.Vec4, float32, float32) {
	switch preset {
	case "industrial-blue":
		return math3d.Vec4{X: 0.12, Y: 0.29, Z: 0.49, W: 1}, 0.35, 0.38
	case "safety-yellow":
		return math3d.Vec4{X: 0.86, Y: 0.62, Z: 0.08, W: 1}, 0.25, 0.36
	case "brushed-aluminum":
		return math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.80, W: 1}, 0.86, 0.30
	case "galvanized":
		return math3d.Vec4{X: 0.61, Y: 0.64, Z: 0.67, W: 1}, 0.78, 0.42
	default: // steel-red
		return math3d.Vec4{X: 0.72, Y: 0.13, Z: 0.10, W: 1}, 0.35, 0.36
	}
}

func mhndtToePresetColors(preset string) (math3d.Vec4, float32, float32) {
	switch preset {
	case "brushed-aluminum":
		return math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.75, W: 1}, 0.84, 0.34
	case "galvanized":
		return math3d.Vec4{X: 0.52, Y: 0.55, Z: 0.58, W: 1}, 0.76, 0.44
	default:
		return math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.23, W: 1}, 0.65, 0.46
	}
}

func mhndtGuardPresetColors(preset string) (math3d.Vec4, float32, float32) {
	switch preset {
	case "brushed-aluminum":
		return math3d.Vec4{X: 0.64, Y: 0.67, Z: 0.71, W: 1}, 0.82, 0.35
	case "galvanized":
		return math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1}, 0.74, 0.45
	default:
		c, m, r := mhndtFramePresetColors(preset)
		return math3d.Vec4{X: c.X * 0.82, Y: c.Y * 0.82, Z: c.Z * 0.82, W: 1}, m, r + 0.04
	}
}

func mhndtRimPresetColors(style, preset string) (math3d.Vec4, float32, float32) {
	if style == "convertible" || preset == "brushed-aluminum" {
		return math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1}, 0.85, 0.28
	}
	if style == "appliance" {
		return math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.29, W: 1}, 0.62, 0.38
	}
	return math3d.Vec4{X: 0.76, Y: 0.16, Z: 0.12, W: 1}, 0.42, 0.34
}

func (b *mhndtBuilder) registerMat(spec mhndtMaterialSpec) {
	if _, ok := b.matSpecs[spec.name]; !ok {
		b.order = append(b.order, spec.name)
	}
	b.matSpecs[spec.name] = spec
}

func (b *mhndtBuilder) part(mat string) *mhndtSubmesh {
	s, ok := b.submesh[mat]
	if !ok {
		s = &mhndtSubmesh{}
		b.submesh[mat] = s
	}
	return s
}

func (b *mhndtBuilder) tp(p mhndtVec3) mhndtVec3 {
	return mhndtTilt(p, b.pivot, b.tiltRad)
}

func (b *mhndtBuilder) td(d mhndtVec3) mhndtVec3 {
	return mhndtTiltDir(d, b.tiltRad)
}

func (b *mhndtBuilder) addFrameBox(mat string, center mhndtVec3, sx, sy, sz float64) {
	b.part(mat).addOrientedBox(
		b.tp(center),
		mhndtV(1, 0, 0),
		b.td(mhndtV(0, 1, 0)),
		b.td(mhndtV(0, 0, 1)),
		sx, sy, sz,
	)
}

func (b *mhndtBuilder) addFrameOrientedBox(mat string, center, ax, ay, az mhndtVec3, sx, sy, sz float64) {
	b.part(mat).addOrientedBox(
		b.tp(center),
		b.td(ax),
		b.td(ay),
		b.td(az),
		sx, sy, sz,
	)
}

func (b *mhndtBuilder) addFrameCylinder(mat string, p0, p1 mhndtVec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	b.part(mat).addCylinder(b.tp(p0), b.tp(p1), r0, r1, segs, capStart, capEnd)
}

func (b *mhndtBuilder) addFrameTube(mat string, pts []mhndtVec3, radius float64, segs int, capStart, capEnd bool) {
	tilted := make([]mhndtVec3, len(pts))
	for i, p := range pts {
		tilted[i] = b.tp(p)
	}
	b.part(mat).addTube(tilted, radius, segs, capStart, capEnd)
}

func (b *mhndtBuilder) addFrameHexahedron(mat string, b0, b1, b2, b3, t0, t1, t2, t3 mhndtVec3) {
	b.part(mat).addHexahedron(
		b.tp(b0), b.tp(b1), b.tp(b2), b.tp(b3),
		b.tp(t0), b.tp(t1), b.tp(t2), b.tp(t3),
	)
}

// mhndtDims holds derived structural dimensions for consistent proportions across all styles.
type mhndtDims struct {
	width     float64
	depth     float64
	height    float64
	wheelR    float64
	tireW     float64
	wheelX    float64
	railHalfX float64
	railR     float64
	zAxle     float64
	frameZ    float64
	toeDepth  float64
	toeWidth  float64
	toeThick  float64
	frameBotY float64
	frameTopY float64
}

func mhndtComputeDims(opts mhndtOptions) mhndtDims {
	wheelR := mhndtClamp(opts.Height*0.098, 0.095, 0.148)
	if opts.Style == "appliance" {
		wheelR = mhndtClamp(opts.Height*0.092, 0.090, 0.140)
	}
	tireW := mhndtClamp(opts.Width*0.135, 0.055, 0.098)
	wheelX := opts.Width*0.5 - tireW*0.5
	railHalfX := math.Max(opts.Width*0.26, wheelX-tireW*0.5-0.036)
	railR := mhndtClamp(opts.Width*0.032, 0.013, 0.022)
	if opts.Style == "appliance" {
		railR *= 1.08
	}

	zAxle := -opts.Depth * 0.26
	frameZ := zAxle + wheelR*0.74
	toeDepth := math.Max(0.18, opts.Depth*0.56)
	toeWidth := math.Min(opts.Width*0.86, railHalfX*2.0+0.09)
	toeThick := 0.0085
	if opts.Style == "appliance" {
		toeThick = 0.011
	}

	return mhndtDims{
		width:     opts.Width,
		depth:     opts.Depth,
		height:    opts.Height,
		wheelR:    wheelR,
		tireW:     tireW,
		wheelX:    wheelX,
		railHalfX: railHalfX,
		railR:     railR,
		zAxle:     zAxle,
		frameZ:    frameZ,
		toeDepth:  toeDepth,
		toeWidth:  toeWidth,
		toeThick:  toeThick,
		frameBotY: toeThick + railR*0.65,
		frameTopY: opts.Height,
	}
}

func mhndtBuild(opts mhndtOptions) (*scenemodel.Built, mhndtReport, error) {
	if !mhndtValidStyle(opts.Style) {
		return nil, mhndtReport{}, fmt.Errorf("gen mesh handtruck: invalid style %q", opts.Style)
	}
	if opts.Material == "" {
		opts.Material = mhndtDefaultMaterialForStyle(opts.Style)
	}
	if !mhndtValidMaterial(opts.Material) {
		return nil, mhndtReport{}, fmt.Errorf("gen mesh handtruck: invalid material %q", opts.Material)
	}

	d := mhndtComputeDims(opts)
	pivot := mhndtV(0, d.wheelR, d.zAxle)
	b := mhndtNewBuilder(opts, pivot)
	rng := mhndtNewRNG(opts.Seed)

	// Shared chassis foundation: beveled toe plate, axle assembly, twin pneumatic wheels, wheel guards.
	mhndtBuildToePlate(b, d, opts.Style)
	mhndtBuildAxleAndWheels(b, d, opts.Style)
	mhndtBuildWheelGuards(b, d, opts.Style)

	// Style-specific frame, handles, cross-rungs, and special hardware.
	var cargoBoxes []mhndtCargoBox
	if opts.Cargo > 0 {
		cargoBoxes = mhndtPlanCargo(d, opts.Cargo, rng)
	}

	switch opts.Style {
	case "classic":
		mhndtBuildClassicFrame(b, d)
	case "appliance":
		mhndtBuildApplianceFrame(b, d, cargoBoxes)
	case "convertible":
		mhndtBuildConvertibleFrame(b, d)
	}

	// Optional stacked cardboard cargo boxes.
	if len(cargoBoxes) > 0 {
		mhndtBuildCargoBoxes(b, d, cargoBoxes)
	}

	return mhndtFinalize(b, opts)
}

func mhndtBuildToePlate(b *mhndtBuilder, d mhndtDims, style string) {
	hw := d.toeWidth * 0.5
	zBack := d.frameZ - d.railR*0.85
	zFront := d.frameZ + d.toeDepth
	bevelLen := math.Min(0.055, d.toeDepth*0.24)
	zBevelStart := zFront - bevelLen
	yBot := 0.002
	yTop := yBot + d.toeThick
	yTip := yBot + 0.0018

	// Main flat plate body.
	b.addFrameHexahedron("steel_toe",
		mhndtV(-hw, yBot, zBevelStart),
		mhndtV(hw, yBot, zBevelStart),
		mhndtV(hw, yBot, zBack),
		mhndtV(-hw, yBot, zBack),
		mhndtV(-hw, yTop, zBevelStart),
		mhndtV(hw, yTop, zBevelStart),
		mhndtV(hw, yTop, zBack),
		mhndtV(-hw, yTop, zBack),
	)

	// Beveled sloped leading edge with slight inward corner taper.
	hwTip := hw * 0.94
	b.addFrameHexahedron("steel_toe",
		mhndtV(-hwTip, yBot, zFront),
		mhndtV(hwTip, yBot, zFront),
		mhndtV(hw, yBot, zBevelStart),
		mhndtV(-hw, yBot, zBevelStart),
		mhndtV(-hwTip, yTip, zFront),
		mhndtV(hwTip, yTip, zFront),
		mhndtV(hw, yTop, zBevelStart),
		mhndtV(-hw, yTop, zBevelStart),
	)

	// Welded heel backstop lip behind the toe plate.
	lipH := 0.036
	b.addFrameBox("steel_toe", mhndtV(0, yTop+lipH*0.5, zBack+0.006), d.toeWidth*0.92, lipH, 0.012)

	// Side reinforcement gussets welding the toe plate to the lower rails.
	gussetH := 0.085
	gussetZ := math.Min(0.11, d.toeDepth*0.42)
	for _, sign := range []float64{-1, 1} {
		gx := sign * d.railHalfX
		gw := 0.007
		b.addFrameHexahedron("steel_toe",
			mhndtV(gx-gw*0.5, yTop, d.frameZ+gussetZ),
			mhndtV(gx+gw*0.5, yTop, d.frameZ+gussetZ),
			mhndtV(gx+gw*0.5, yTop, d.frameZ),
			mhndtV(gx-gw*0.5, yTop, d.frameZ),
			mhndtV(gx-gw*0.5, yTop+0.006, d.frameZ+gussetZ),
			mhndtV(gx+gw*0.5, yTop+0.006, d.frameZ+gussetZ),
			mhndtV(gx+gw*0.5, yTop+gussetH, d.frameZ),
			mhndtV(gx-gw*0.5, yTop+gussetH, d.frameZ),
		)
	}

	// Convertible aluminum nose plate adds longitudinal stiffening ribs & corner mounting bolts.
	if style == "convertible" {
		ribLen := d.toeDepth * 0.72
		ribZ := d.frameZ + ribLen*0.5 + 0.015
		for _, rx := range []float64{-hw * 0.58, 0, hw * 0.58} {
			b.addFrameBox("steel_toe", mhndtV(rx, yTop+0.0025, ribZ), 0.014, 0.005, ribLen)
		}
		for _, sign := range []float64{-1, 1} {
			b.addFrameCylinder("steel_hardware",
				mhndtV(sign*d.railHalfX, yTop+0.004, d.frameZ+0.025),
				mhndtV(sign*d.railHalfX, yTop+0.012, d.frameZ+0.025),
				0.006, 0.006, 6, true, true,
			)
		}
	}
}

func mhndtBuildAxleAndWheels(b *mhndtBuilder, d mhndtDims, style string) {
	axleR := mhndtClamp(d.wheelR*0.095, 0.009, 0.015)
	axleHalfLen := d.wheelX + d.tireW*0.5 + 0.020

	// Axle rod sits un-tilted at pivot Y=wheelR, Z=zAxle.
	b.part("steel_hardware").addCylinder(
		mhndtV(-axleHalfLen, d.wheelR, d.zAxle),
		mhndtV(axleHalfLen, d.wheelR, d.zAxle),
		axleR, axleR, 14, true, true,
	)

	// Axle mounting brackets tying the frame rails back to the axle.
	for _, sign := range []float64{-1, 1} {
		rx := sign * d.railHalfX
		// Upper & lower bracket arms from rail to axle boss.
		b.addFrameCylinder("frame_paint",
			mhndtV(rx, d.wheelR+0.075, d.frameZ-d.railR*0.5),
			mhndtV(rx, d.wheelR, d.zAxle),
			d.railR*0.52, d.railR*0.52, 10, true, true,
		)
		b.addFrameCylinder("frame_paint",
			mhndtV(rx, d.frameBotY+0.015, d.frameZ-d.railR*0.5),
			mhndtV(rx, d.wheelR, d.zAxle),
			d.railR*0.52, d.railR*0.52, 10, true, true,
		)
		// Axle collar boss.
		b.part("frame_paint").addCylinder(
			mhndtV(rx-0.014, d.wheelR, d.zAxle),
			mhndtV(rx+0.014, d.wheelR, d.zAxle),
			axleR*1.85, axleR*1.85, 14, true, true,
		)
		// Twin pneumatic wheels.
		mhndtAddPneumaticWheel(b, sign*d.wheelX, d.wheelR, d.zAxle, d.wheelR, d.tireW, sign, style)
	}
}

func mhndtAddPneumaticWheel(b *mhndtBuilder, cx, cy, cz, outerR, width, sideSign float64, style string) {
	tireSub := b.part("rubber_tire")
	rimSub := b.part("wheel_rim")
	hwSub := b.part("steel_hardware")

	rimR := outerR * 0.52
	midR := (outerR + rimR) * 0.5
	tubeR := (outerR - rimR) * 0.5
	halfW := width * 0.5

	// Profiled pneumatic tire torus (circumferential segments x cross-section segments).
	circSegs := 28
	profSegs := 12
	rings := make([][]mhndtVec3, circSegs)
	for i := 0; i < circSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(circSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		ring := make([]mhndtVec3, profSegs)
		for j := 0; j < profSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(profSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			// Slightly flatten the tread crown for a realistic pneumatic tire profile.
			radial := midR + tubeR*cp
			axial := halfW * 0.96 * sp
			ring[j] = mhndtV(cx+axial, cy+radial*st, cz+radial*ct)
		}
		rings[i] = ring
	}
	for i := 0; i < circSegs; i++ {
		ni := (i + 1) % circSegs
		u0 := float64(i) / float64(circSegs)
		u1 := float64(i+1) / float64(circSegs)
		for j := 0; j < profSegs; j++ {
			nj := (j + 1) % profSegs
			v0 := float64(j) / float64(profSegs)
			v1 := float64(j+1) / float64(profSegs)
			tireSub.addQuad(rings[ni][j], rings[i][j], rings[i][nj], rings[ni][nj], u1, v0, u0, v1)
		}
	}

	// Radial tread lugs around the tire crown.
	lugCount := 18
	lugH := outerR * 0.032
	lugLen := (2.0 * math.Pi * outerR / float64(lugCount)) * 0.42
	lugW := width * 0.72
	for i := 0; i < lugCount; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(lugCount)
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mhndtV(0, st, ct)
		tanDir := mhndtV(0, ct, -st)
		center := mhndtV(cx, cy+(outerR-lugH*0.25)*st, cz+(outerR-lugH*0.25)*ct)
		tireSub.addOrientedBox(center, mhndtV(1, 0, 0), radDir, tanDir, lugW, lugH, lugLen)
	}

	// Stamped steel / aluminum wheel rim dish and hub.
	rimHalfW := halfW * 0.62
	rimSub.addCylinder(
		mhndtV(cx-rimHalfW, cy, cz),
		mhndtV(cx+rimHalfW, cy, cz),
		rimR*1.04, rimR*1.04, 22, true, true,
	)
	// Outer recessed rim lip.
	rimSub.addCylinder(
		mhndtV(cx+sideSign*rimHalfW*0.75, cy, cz),
		mhndtV(cx+sideSign*rimHalfW*1.08, cy, cz),
		rimR*0.86, rimR*0.76, 18, true, true,
	)

	// Center bearing hub & 4 rim lug bolts.
	hubR := rimR * 0.34
	hwSub.addCylinder(
		mhndtV(cx-halfW*0.88, cy, cz),
		mhndtV(cx+halfW*0.88, cy, cz),
		hubR, hubR, 14, true, true,
	)
	boltCount := 4
	if style == "appliance" {
		boltCount = 5
	}
	boltOrbit := rimR * 0.56
	for i := 0; i < boltCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(boltCount)
		by := cy + boltOrbit*math.Sin(ang)
		bz := cz + boltOrbit*math.Cos(ang)
		hwSub.addCylinder(
			mhndtV(cx+sideSign*rimHalfW*0.95, by, bz),
			mhndtV(cx+sideSign*(rimHalfW*1.16), by, bz),
			rimR*0.08, rimR*0.08, 6, true, true,
		)
	}
	// Outer axle cap & cotter pin ring.
	hwSub.addCylinder(
		mhndtV(cx+sideSign*(halfW+0.002), cy, cz),
		mhndtV(cx+sideSign*(halfW+0.016), cy, cz),
		hubR*0.62, hubR*0.52, 12, true, true,
	)
}

func mhndtBuildWheelGuards(b *mhndtBuilder, d mhndtDims, style string) {
	guardR := d.wheelR + 0.016
	guardThick := 0.005
	guardW := d.tireW * 0.88
	if style == "classic" {
		guardW = d.tireW * 0.72
	}
	segs := 12
	// Arch covers the front-upper quadrant between the cargo/frame and tire.
	startAng := 0.15 * math.Pi
	endAng := 0.78 * math.Pi

	for _, sign := range []float64{-1, 1} {
		// Position guard hugging the inner side of the wheel next to the frame rail.
		gxInner := sign * (d.railHalfX + d.railR*0.6)
		gxOuter := sign * (d.wheelX + guardW*0.28)
		xMin, xMax := gxInner, gxOuter
		if xMin > xMax {
			xMin, xMax = xMax, xMin
		}

		for i := 0; i < segs; i++ {
			a0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
			a1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			yIn0, zIn0 := d.wheelR+guardR*s0, d.zAxle+guardR*c0
			yIn1, zIn1 := d.wheelR+guardR*s1, d.zAxle+guardR*c1
			yOut0, zOut0 := d.wheelR+(guardR+guardThick)*s0, d.zAxle+(guardR+guardThick)*c0
			yOut1, zOut1 := d.wheelR+(guardR+guardThick)*s1, d.zAxle+(guardR+guardThick)*c1

			b.addFrameHexahedron("guard_metal",
				mhndtV(xMin, yIn0, zIn0),
				mhndtV(xMax, yIn0, zIn0),
				mhndtV(xMax, yIn1, zIn1),
				mhndtV(xMin, yIn1, zIn1),
				mhndtV(xMin, yOut0, zOut0),
				mhndtV(xMax, yOut0, zOut0),
				mhndtV(xMax, yOut1, zOut1),
				mhndtV(xMin, yOut1, zOut1),
			)
		}

		// Mounting tab connecting guard to side rail.
		b.addFrameBox("guard_metal",
			mhndtV(sign*(d.railHalfX+0.015), d.wheelR+guardR*0.85, d.frameZ-0.015),
			0.032, 0.022, 0.035,
		)
	}
}

func mhndtBuildClassicFrame(b *mhndtBuilder, d mhndtDims) {
	// Twin curved tubular steel side rails curving backward at top into dual grip handles.
	handleBendY := d.frameTopY - 0.16
	handleBackZ := d.frameZ - 0.21
	for _, sign := range []float64{-1, 1} {
		rx := sign * d.railHalfX
		railPts := []mhndtVec3{
			mhndtV(rx, d.frameBotY, d.frameZ),
			mhndtV(rx, d.frameBotY+0.15, d.frameZ),
			mhndtV(rx, handleBendY*0.55, d.frameZ),
			mhndtV(rx, handleBendY, d.frameZ),
			mhndtV(rx, handleBendY+0.08, d.frameZ-0.025),
			mhndtV(rx, d.frameTopY-0.02, d.frameZ-0.085),
			mhndtV(rx, d.frameTopY, d.frameZ-0.145),
			mhndtV(rx, d.frameTopY-0.028, handleBackZ),
		}
		b.addFrameTube("frame_paint", railPts, d.railR, 14, true, true)

		// Ribbed rubber grip sleeve on the curved rear handle end.
		gripStart := mhndtV(rx, d.frameTopY-0.002, d.frameZ-0.125)
		gripEnd := mhndtV(rx, d.frameTopY-0.036, handleBackZ-0.035)
		b.addFrameCylinder("rubber_grip", gripStart, gripEnd, d.railR*1.28, d.railR*1.22, 14, true, true)
		// Subtle grip ridges along the handle sleeve.
		for r := 1; r <= 4; r++ {
			t := float64(r) / 5.0
			pA := gripStart.add(gripEnd.sub(gripStart).scale(t - 0.05))
			pB := gripStart.add(gripEnd.sub(gripStart).scale(t + 0.05))
			b.addFrameCylinder("rubber_grip", pA, pB, d.railR*1.36, d.railR*1.36, 14, true, true)
		}
	}

	// Upper arched crossbar connecting the two side rails below the handle bends.
	crossY := handleBendY + 0.02
	mhndtAddCurvedRung(b, d, crossY, -0.022, d.railR*0.85)

	// 4 curved horizontal cargo cross-rungs bowing gently backward to cradle cylinders/boxes.
	rungCount := 4
	yLow := d.frameBotY + 0.16
	yHigh := handleBendY - 0.12
	for i := 0; i < rungCount; i++ {
		t := float64(i) / float64(rungCount-1)
		ry := yLow + t*(yHigh-yLow)
		mhndtAddCurvedRung(b, d, ry, -0.026, d.railR*0.74)
	}

	// Central vertical spine strap connecting toe heel up to the top crossbar.
	b.addFrameBox("frame_paint",
		mhndtV(0, (d.frameBotY+crossY)*0.5, d.frameZ-0.024),
		0.032, crossY-d.frameBotY, 0.007,
	)
}

func mhndtAddCurvedRung(b *mhndtBuilder, d mhndtDims, y, bowZ, radius float64) {
	segs := 10
	pts := make([]mhndtVec3, segs+1)
	for i := 0; i <= segs; i++ {
		u := -1.0 + 2.0*float64(i)/float64(segs) // -1..+1
		x := u * d.railHalfX
		z := d.frameZ + bowZ*(1.0-u*u)
		pts[i] = mhndtV(x, y, z)
	}
	b.addFrameTube("frame_paint", pts, radius, 10, true, true)
}

func mhndtBuildApplianceFrame(b *mhndtBuilder, d mhndtDims, cargo []mhndtCargoBox) {
	// Heavy-duty tall side rails with continuous top push bar.
	topY := d.frameTopY
	for _, sign := range []float64{-1, 1} {
		rx := sign * d.railHalfX
		railPts := []mhndtVec3{
			mhndtV(rx, d.frameBotY, d.frameZ),
			mhndtV(rx, topY*0.5, d.frameZ),
			mhndtV(rx, topY-0.06, d.frameZ),
			mhndtV(rx, topY-0.01, d.frameZ-0.035),
		}
		b.addFrameTube("frame_paint", railPts, d.railR, 14, true, true)

		// Protective rubber bumper strip along the front (+Z) face of each side rail.
		bumperH := topY - d.frameBotY - 0.14
		b.addFrameBox("rubber_grip",
			mhndtV(rx, d.frameBotY+0.07+bumperH*0.5, d.frameZ+d.railR*1.05),
			d.railR*1.45, bumperH, 0.014,
		)

		// Side assist loop handles welded to the upper-outer rails for two-person stair carries.
		loopTopY := topY - 0.16
		loopBotY := topY - 0.38
		loopPts := []mhndtVec3{
			mhndtV(rx, loopBotY, d.frameZ),
			mhndtV(rx+sign*0.065, loopBotY+0.02, d.frameZ-0.03),
			mhndtV(rx+sign*0.075, (loopBotY+loopTopY)*0.5, d.frameZ-0.045),
			mhndtV(rx+sign*0.065, loopTopY-0.02, d.frameZ-0.03),
			mhndtV(rx, loopTopY, d.frameZ),
		}
		b.addFrameTube("frame_paint", loopPts, d.railR*0.68, 10, true, true)
		b.addFrameCylinder("rubber_grip",
			mhndtV(rx+sign*0.074, loopBotY+0.05, d.frameZ-0.044),
			mhndtV(rx+sign*0.074, loopTopY-0.05, d.frameZ-0.044),
			d.railR*0.92, d.railR*0.92, 10, true, true,
		)
	}

	// Horizontal top push bar with rubberized center grip.
	b.addFrameCylinder("frame_paint",
		mhndtV(-d.railHalfX, topY-0.01, d.frameZ-0.035),
		mhndtV(d.railHalfX, topY-0.01, d.frameZ-0.035),
		d.railR, d.railR, 14, true, true,
	)
	b.addFrameCylinder("rubber_grip",
		mhndtV(-d.railHalfX*0.72, topY-0.01, d.frameZ-0.035),
		mhndtV(d.railHalfX*0.72, topY-0.01, d.frameZ-0.035),
		d.railR*1.28, d.railR*1.28, 14, true, true,
	)

	// 5 heavy flat-bar cross-rungs.
	rungCount := 5
	yLow := d.frameBotY + 0.14
	yHigh := topY - 0.14
	for i := 0; i < rungCount; i++ {
		t := float64(i) / float64(rungCount-1)
		ry := yLow + t*(yHigh-yLow)
		b.addFrameBox("frame_paint", mhndtV(0, ry, d.frameZ-0.008), d.railHalfX*2.0, 0.034, 0.012)
	}

	// Rear crawler stair-glide tracks behind left and right rails.
	glideBotY := d.wheelR + 0.05
	glideTopY := math.Min(topY*0.58, glideBotY+0.44)
	glideBotZ := d.zAxle - 0.035
	glideTopZ := d.frameZ - 0.065
	glideVec := mhndtV(0, glideTopY-glideBotY, glideTopZ-glideBotZ)
	glideLen := glideVec.length()
	glideAxisY := glideVec.norm()
	glideAxisZ := mhndtV(1, 0, 0).cross(glideAxisY).norm()
	glideMidY := (glideBotY + glideTopY) * 0.5
	glideMidZ := (glideBotZ + glideTopZ) * 0.5

	for _, sign := range []float64{-1, 1} {
		gx := sign * (d.railHalfX * 0.78)
		// Steel stair-glide channel frame.
		b.addFrameOrientedBox("guard_metal",
			mhndtV(gx, glideMidY, glideMidZ),
			mhndtV(1, 0, 0), glideAxisY, glideAxisZ,
			0.032, glideLen, 0.038,
		)
		// Continuous rubber crawler glide belt along the rear face of the track.
		b.addFrameOrientedBox("glide_belt",
			mhndtV(gx, glideMidY, glideMidZ).sub(glideAxisZ.scale(0.018)),
			mhndtV(1, 0, 0), glideAxisY, glideAxisZ,
			0.026, glideLen*0.94, 0.016,
		)
		// Upper and lower track rollers.
		for _, endP := range []mhndtVec3{
			mhndtV(gx, glideBotY, glideBotZ),
			mhndtV(gx, glideTopY, glideTopZ),
		} {
			b.addFrameCylinder("steel_hardware",
				mhndtV(endP.x-0.022, endP.y, endP.z),
				mhndtV(endP.x+0.022, endP.y, endP.z),
				0.020, 0.020, 12, true, true,
			)
		}
		// Upper diagonal strut connecting glide top to the main frame rail.
		b.addFrameCylinder("frame_paint",
			mhndtV(sign*d.railHalfX, glideTopY+0.03, d.frameZ),
			mhndtV(gx, glideTopY, glideTopZ),
			d.railR*0.48, d.railR*0.48, 8, true, true,
		)
	}

	// Heavy-duty woven cinch straps + ratchet tensioner buckle.
	strapYs := []float64{d.frameBotY + (topY-d.frameBotY)*0.34, d.frameBotY + (topY-d.frameBotY)*0.62}
	for idx, sy := range strapYs {
		frontZ := d.frameZ + 0.025
		halfStrapX := d.railHalfX + 0.018
		// If cargo boxes exist at this height, wrap the strap snugly around the cargo.
		for _, box := range cargo {
			if sy >= box.yBot && sy <= box.yTop {
				if box.zFront+0.008 > frontZ {
					frontZ = box.zFront + 0.008
				}
				if box.halfW+0.012 > halfStrapX {
					halfStrapX = box.halfW + 0.012
				}
			}
		}
		backZ := d.frameZ - d.railR - 0.012
		strapThick := 0.006
		strapW := 0.036

		// Front and back strap runs.
		b.addFrameBox("strap_webbing", mhndtV(0, sy, frontZ), halfStrapX*2.0, strapW, strapThick)
		b.addFrameBox("strap_webbing", mhndtV(0, sy, backZ), halfStrapX*2.0, strapW, strapThick)
		// Left and right side strap runs.
		sideLen := frontZ - backZ
		sideMidZ := (frontZ + backZ) * 0.5
		for _, sign := range []float64{-1, 1} {
			b.addFrameBox("strap_webbing", mhndtV(sign*halfStrapX, sy, sideMidZ), strapThick, strapW, sideLen)
		}
		// Ratchet tensioner buckle on the right rail for the upper strap.
		if idx == 1 {
			b.addFrameBox("steel_hardware", mhndtV(halfStrapX+0.012, sy, sideMidZ), 0.024, 0.052, 0.068)
			b.addFrameCylinder("steel_hardware",
				mhndtV(halfStrapX+0.018, sy-0.028, sideMidZ),
				mhndtV(halfStrapX+0.018, sy+0.028, sideMidZ),
				0.007, 0.007, 8, true, true,
			)
		}
	}
}

func mhndtBuildConvertibleFrame(b *mhndtBuilder, d mhndtDims) {
	// Extruded brushed aluminum side rails with continuous arched overhead loop handle.
	archStartY := d.frameTopY - 0.16
	railPts := make([]mhndtVec3, 0, 20)
	// Left vertical rail going up.
	railPts = append(railPts,
		mhndtV(-d.railHalfX, d.frameBotY, d.frameZ),
		mhndtV(-d.railHalfX, archStartY*0.5, d.frameZ),
		mhndtV(-d.railHalfX, archStartY, d.frameZ),
	)
	// Smooth semicircular overhead loop handle curving slightly rearward.
	archSegs := 12
	for i := 1; i < archSegs; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		x := -d.railHalfX * math.Cos(ang)
		y := archStartY + (d.frameTopY-archStartY)*math.Sin(ang)
		z := d.frameZ - 0.085*math.Sin(ang)
		railPts = append(railPts, mhndtV(x, y, z))
	}
	// Right vertical rail going down.
	railPts = append(railPts,
		mhndtV(d.railHalfX, archStartY, d.frameZ),
		mhndtV(d.railHalfX, archStartY*0.5, d.frameZ),
		mhndtV(d.railHalfX, d.frameBotY, d.frameZ),
	)
	b.addFrameTube("frame_paint", railPts, d.railR, 14, true, true)

	// Center rubber grip sleeve on the overhead loop handle.
	gripPts := make([]mhndtVec3, 0, 7)
	for i := 3; i <= 9; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		x := -d.railHalfX * math.Cos(ang)
		y := archStartY + (d.frameTopY-archStartY)*math.Sin(ang)
		z := d.frameZ - 0.085*math.Sin(ang)
		gripPts = append(gripPts, mhndtV(x, y, z))
	}
	b.addFrameTube("rubber_grip", gripPts, d.railR*1.26, 14, true, true)

	// Extruded channel side flanges along the vertical rails.
	flangeH := archStartY - d.frameBotY - 0.04
	for _, sign := range []float64{-1, 1} {
		b.addFrameBox("frame_paint",
			mhndtV(sign*(d.railHalfX-d.railR*0.75), d.frameBotY+0.02+flangeH*0.5, d.frameZ-0.006),
			0.008, flangeH, 0.028,
		)
	}

	// 6 bolted flat-extruded aluminum horizontal cross-rungs.
	rungCount := 6
	yLow := d.frameBotY + 0.12
	yHigh := archStartY - 0.04
	for i := 0; i < rungCount; i++ {
		t := float64(i) / float64(rungCount-1)
		ry := yLow + t*(yHigh-yLow)
		b.addFrameBox("frame_paint", mhndtV(0, ry, d.frameZ-0.006), d.railHalfX*2.0, 0.032, 0.010)
		// Visible bolt heads at each rung joint.
		for _, sign := range []float64{-1, 1} {
			b.addFrameCylinder("steel_hardware",
				mhndtV(sign*(d.railHalfX-0.018), ry, d.frameZ-0.014),
				mhndtV(sign*(d.railHalfX-0.018), ry, d.frameZ+0.006),
				0.005, 0.005, 6, true, true,
			)
		}
	}

	// Folding 4-wheel platform sub-frame tucked behind the main frame with twin swivel casters.
	hingeY := d.frameBotY + (archStartY-d.frameBotY)*0.56
	casterY := d.wheelR + 0.11
	casterZ := d.zAxle - 0.065
	subHalfX := d.railHalfX * 0.84

	for _, sign := range []float64{-1, 1} {
		sx := sign * subHalfX
		// Folding rear aluminum side rail from hinge down to caster plate.
		b.addFrameCylinder("frame_paint",
			mhndtV(sx, hingeY, d.frameZ-0.035),
			mhndtV(sx, casterY, casterZ),
			d.railR*0.72, d.railR*0.72, 10, true, true,
		)
		// Hinge bracket & pivot pin on the main rail.
		b.addFrameBox("steel_hardware", mhndtV(sign*d.railHalfX, hingeY, d.frameZ-0.022), 0.022, 0.045, 0.042)
		b.addFrameCylinder("steel_hardware",
			mhndtV(sign*d.railHalfX-0.018, hingeY, d.frameZ-0.028),
			mhndtV(sign*d.railHalfX+0.018, hingeY, d.frameZ-0.028),
			0.006, 0.006, 8, true, true,
		)

		// Swivel caster mounting plate, fork yoke, and polyurethane caster wheel.
		b.addFrameBox("steel_hardware", mhndtV(sx, casterY, casterZ), 0.048, 0.010, 0.048)
		forkZ := casterZ - 0.026
		for _, fSign := range []float64{-1, 1} {
			b.addFrameBox("steel_hardware",
				mhndtV(sx+fSign*0.015, casterY-0.012, forkZ),
				0.005, 0.026, 0.046,
			)
		}
		casterR := mhndtClamp(d.wheelR*0.36, 0.034, 0.052)
		b.addFrameCylinder("caster_poly",
			mhndtV(sx-0.011, casterY-0.018, forkZ-0.018),
			mhndtV(sx+0.011, casterY-0.018, forkZ-0.018),
			casterR, casterR, 16, true, true,
		)
		b.addFrameCylinder("steel_hardware",
			mhndtV(sx-0.019, casterY-0.018, forkZ-0.018),
			mhndtV(sx+0.019, casterY-0.018, forkZ-0.018),
			casterR*0.24, casterR*0.24, 8, true, true,
		)
	}

	// Folding sub-frame crossbars and spring release latch bar near top.
	b.addFrameCylinder("frame_paint",
		mhndtV(-subHalfX, casterY+0.02, casterZ+0.01),
		mhndtV(subHalfX, casterY+0.02, casterZ+0.01),
		d.railR*0.64, d.railR*0.64, 10, true, true,
	)
	b.addFrameCylinder("steel_hardware",
		mhndtV(-subHalfX, hingeY-0.05, d.frameZ-0.045),
		mhndtV(subHalfX, hingeY-0.05, d.frameZ-0.045),
		0.007, 0.007, 10, true, true,
	)
}

type mhndtCargoBox struct {
	cx     float64
	yBot   float64
	yTop   float64
	halfW  float64
	zBack  float64
	zFront float64
	yaw    float64
}

func mhndtPlanCargo(d mhndtDims, count int, rng *mhndtRNG) []mhndtCargoBox {
	if count <= 0 {
		return nil
	}
	availH := (d.frameTopY - d.frameBotY) * 0.78
	baseBoxH := math.Min(0.28, availH/float64(count))
	yCur := d.toeThick + 0.003
	zBackBase := d.frameZ + d.railR*1.45

	boxes := make([]mhndtCargoBox, 0, count)
	for i := 0; i < count; i++ {
		// Higher boxes taper slightly narrower for a realistic warehouse stack.
		taper := 1.0 - float64(i)*0.07
		bw := mhndtClamp(d.toeWidth*taper*rng.rangeF(0.84, 0.96), 0.20, d.toeWidth*0.98)
		bd := mhndtClamp(d.toeDepth*taper*rng.rangeF(0.76, 0.92), 0.16, d.toeDepth*0.94)
		bh := baseBoxH * rng.rangeF(0.88, 1.06)
		if yCur+bh > d.frameTopY-0.08 {
			bh = math.Max(0.11, d.frameTopY-0.08-yCur)
		}
		cx := rng.rangeF(-0.016, 0.016)
		yaw := rng.rangeF(-0.055, 0.055)
		zBack := zBackBase + math.Abs(math.Sin(yaw))*bw*0.5 + 0.004

		boxes = append(boxes, mhndtCargoBox{
			cx:     cx,
			yBot:   yCur,
			yTop:   yCur + bh,
			halfW:  bw * 0.5,
			zBack:  zBack,
			zFront: zBack + bd,
			yaw:    yaw,
		})
		yCur += bh + 0.001
	}
	return boxes
}

func mhndtBuildCargoBoxes(b *mhndtBuilder, _ mhndtDims, boxes []mhndtCargoBox) {
	for _, box := range boxes {
		bw := box.halfW * 2.0
		bh := box.yTop - box.yBot
		bd := box.zFront - box.zBack
		cy := (box.yBot + box.yTop) * 0.5
		cz := (box.zBack + box.zFront) * 0.5

		ca, sa := math.Cos(box.yaw), math.Sin(box.yaw)
		ax := mhndtV(ca, 0, -sa)
		ay := mhndtV(0, 1, 0)
		az := mhndtV(sa, 0, ca)
		center := mhndtV(box.cx, cy, cz)

		// Main corrugated cardboard box.
		b.addFrameOrientedBox("cardboard_box", center, ax, ay, az, bw, bh, bd)

		// Top acrylic packing tape strip along X, plus folded-down side flaps.
		tapeW := math.Min(0.048, bd*0.24)
		tapeT := 0.0025
		b.addFrameOrientedBox("packing_tape",
			center.add(ay.scale(bh*0.5+tapeT*0.5)),
			ax, ay, az, bw+0.002, tapeT, tapeW,
		)
		flapH := math.Min(0.055, bh*0.32)
		for _, sign := range []float64{-1, 1} {
			b.addFrameOrientedBox("packing_tape",
				center.add(ax.scale(sign*(bw*0.5+tapeT*0.5))).add(ay.scale(bh*0.5-flapH*0.5)),
				ax, ay, az, tapeT, flapH, tapeW,
			)
		}

		// White shipping barcode label on the front (+Z) face.
		lblW := math.Min(0.11, bw*0.34)
		lblH := math.Min(0.075, bh*0.38)
		lblOffsetX := bw * 0.20
		lblOffsetY := bh * 0.14
		b.addFrameOrientedBox("shipping_label",
			center.add(ax.scale(lblOffsetX)).add(ay.scale(lblOffsetY)).add(az.scale(bd*0.5+0.0018)),
			ax, ay, az, lblW, lblH, 0.002,
		)
	}
}

func mhndtFinalize(b *mhndtBuilder, opts mhndtOptions) (*scenemodel.Built, mhndtReport, error) {
	// Ground the entire assembly so the lowest vertex sits cleanly at Y = 0.
	minY := math.Inf(1)
	for _, name := range b.order {
		sm := b.submesh[name]
		if sm == nil || len(sm.positions) == 0 {
			continue
		}
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, name := range b.order {
			sm := b.submesh[name]
			if sm == nil {
				continue
			}
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	var parts []scenemodel.Part
	var matNames []string
	for _, name := range b.order {
		sm := b.submesh[name]
		if sm == nil || len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		spec := b.matSpecs[name]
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
			Material: scenemodel.Material{
				Name:      spec.name,
				BaseColor: spec.color,
				Metallic:  spec.metallic,
				Roughness: spec.roughness,
				AlphaMode: render3d.AlphaOpaque,
			},
		})
		matNames = append(matNames, name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hand_truck")
	if err := root.AddChild(node); err != nil {
		return nil, mhndtReport{}, fmt.Errorf("gen mesh handtruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hand_truck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hand_truck",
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

	rep := mhndtReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Tilt:      opts.Tilt,
		Cargo:     opts.Cargo,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhndtCleanVec3(bMin),
		BoundsMax: mhndtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhndtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mhndtWriteGLB(outPath string, opts mhndtOptions) (mhndtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhndtReport{}, errors.New("gen mesh handtruck: output path is required")
	}

	built, rep, err := mhndtBuild(opts)
	if err != nil {
		return mhndtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhndtReport{}, fmt.Errorf("gen mesh handtruck: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhndtReport{}, fmt.Errorf("gen mesh handtruck: mkdir: %w", err)
	}
	if err := mhndtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhndtReport{}, fmt.Errorf("gen mesh handtruck: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mhndtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhandtruck-*.tmp")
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
