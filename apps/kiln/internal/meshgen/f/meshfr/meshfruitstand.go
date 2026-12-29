package meshfr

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

var MeshfruitstandCommand = &clikit.Command{
	Name:    "meshfruitstand",
	Summary: "Generate procedural street-market fruit stand and produce cart GLBs (market, bazaar, nightmarket)",
	Define:  mfrsDefine,
}

const (
	mfrsDefaultStyle = "market"
	mfrsDefaultSeed  = int64(1)

	mfrsMinWidth  = 0.8
	mfrsMaxWidth  = 12.0
	mfrsMinDepth  = 0.5
	mfrsMaxDepth  = 8.0
	mfrsMinHeight = 1.2
	mfrsMaxHeight = 8.0
)

type mfrsOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Canopy  bool
	Produce bool
	Props   bool
	Lit     bool
	Seed    int64
}

type mfrsReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Canopy     bool       `json:"canopy"`
	Produce    bool       `json:"produce"`
	Props      bool       `json:"props"`
	Lit        bool       `json:"lit"`
	Seed       int64      `json:"seed"`
	FruitCount int        `json:"fruitCount"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mfrsResult struct {
	clikit.Result
	mfrsReport
}

func mfrsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		canopy  bool
		produce bool
		props   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfrsDefaultStyle, "fruit stand `style`: market, bazaar, or nightmarket")
	fs.Float64Var(&width, "width", 0, "overall stall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall stall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall canopy `height` in meters (0 uses style default)")
	fs.BoolVar(&canopy, "canopy", true, "include overhead striped canvas, woven awning, or tarpaulin canopy")
	fs.BoolVar(&produce, "produce", true, "populate bins, baskets, and crates with procedural fruit piles")
	fs.BoolVar(&props, "props", true, "include hanging brass scale, chalkboard sign, spice sacks, or vinyl banner")
	fs.BoolVar(&lit, "lit", true, "illuminate bare string bulbs under the canopy")
	fs.Int64Var(&seed, "seed", mfrsDefaultSeed, "deterministic PRNG `seed` for produce piles and crate placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fruitstand takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fruitstand needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mfrsValidStyle(style) {
			return clikit.Usagef("-style must be market, bazaar, or nightmarket, got %q", style)
		}

		if err := mfrsValidateDim("width", width, mfrsMinWidth, mfrsMaxWidth); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mfrsValidateDim("depth", depth, mfrsMinDepth, mfrsMaxDepth); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mfrsValidateDim("height", height, mfrsMinHeight, mfrsMaxHeight); err != nil {
			return clikit.Usagef("%v", err)
		}

		opts := mfrsOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Canopy:  canopy,
			Produce: produce,
			Props:   props,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mfrsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfruitstand"},
			mfrsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, fruits=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.FruitCount, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mfrsValidStyle(style string) bool {
	switch style {
	case "market", "bazaar", "nightmarket":
		return true
	default:
		return false
	}
}

func mfrsValidateDim(name string, val, lo, hi float64) error {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return fmt.Errorf("-%s must be finite, got %v", name, val)
	}
	if val == 0 {
		return nil
	}
	if val < lo || val > hi {
		return fmt.Errorf("-%s must be 0 or in [%v, %v], got %v", name, lo, hi, val)
	}
	return nil
}

func mfrsResolveDims(opts mfrsOptions) (w, d, h float64) {
	switch opts.Style {
	case "bazaar":
		w, d, h = 2.20, 1.20, 2.25
	case "nightmarket":
		w, d, h = 2.80, 1.45, 2.55
	default: // market
		w, d, h = 2.60, 1.35, 2.45
	}
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}
	return w, d, h
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mfrsRNG struct {
	state uint64
}

func mfrsNewRNG(seed int64) *mfrsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfrsRNG{state: s}
}

func (r *mfrsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfrsRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mfrsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mfrsMatSpec struct {
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mfrsPalette struct {
	wood       mfrsMatSpec
	frameMetal mfrsMatSpec
	canopyA    mfrsMatSpec
	canopyB    mfrsMatSpec
	crate      mfrsMatSpec
	fruitRed   mfrsMatSpec
	fruitOrg   mfrsMatSpec
	fruitGrn   mfrsMatSpec
	fruitYel   mfrsMatSpec
	brass      mfrsMatSpec
	slate      mfrsMatSpec
	bulb       mfrsMatSpec
}

func mfrsPaletteForStyle(style string, lit bool) mfrsPalette {
	bulb := mfrsMatSpec{color: [3]float32{0.88, 0.88, 0.84}, roughness: 0.22, metallic: 0.0}
	if lit {
		bulb = mfrsMatSpec{
			color:     [3]float32{1.00, 0.95, 0.82},
			emissive:  [3]float32{1.85, 1.42, 0.78},
			roughness: 0.16,
			metallic:  0.0,
		}
	}

	switch style {
	case "bazaar":
		return mfrsPalette{
			wood:       mfrsMatSpec{color: [3]float32{0.48, 0.30, 0.17}, roughness: 0.72, metallic: 0.0},
			frameMetal: mfrsMatSpec{color: [3]float32{0.20, 0.19, 0.18}, roughness: 0.48, metallic: 0.84},
			canopyA:    mfrsMatSpec{color: [3]float32{0.72, 0.27, 0.16}, roughness: 0.86, metallic: 0.0},
			canopyB:    mfrsMatSpec{color: [3]float32{0.89, 0.82, 0.67}, roughness: 0.85, metallic: 0.0},
			crate:      mfrsMatSpec{color: [3]float32{0.66, 0.52, 0.34}, roughness: 0.82, metallic: 0.0},
			fruitRed:   mfrsMatSpec{color: [3]float32{0.66, 0.10, 0.14}, roughness: 0.28, metallic: 0.0}, // pomegranates
			fruitOrg:   mfrsMatSpec{color: [3]float32{0.92, 0.56, 0.14}, roughness: 0.34, metallic: 0.0}, // citrus / apricots
			fruitGrn:   mfrsMatSpec{color: [3]float32{0.42, 0.60, 0.24}, roughness: 0.42, metallic: 0.0}, // melons
			fruitYel:   mfrsMatSpec{color: [3]float32{0.34, 0.16, 0.32}, roughness: 0.36, metallic: 0.0}, // ripe purple figs
			brass:      mfrsMatSpec{color: [3]float32{0.82, 0.64, 0.26}, roughness: 0.26, metallic: 0.90},
			slate:      mfrsMatSpec{color: [3]float32{0.24, 0.18, 0.13}, roughness: 0.84, metallic: 0.0},
			bulb:       bulb,
		}
	case "nightmarket":
		if lit {
			bulb.emissive = [3]float32{2.10, 1.58, 0.82}
		}
		return mfrsPalette{
			wood:       mfrsMatSpec{color: [3]float32{0.58, 0.44, 0.28}, roughness: 0.74, metallic: 0.0},
			frameMetal: mfrsMatSpec{color: [3]float32{0.64, 0.67, 0.70}, roughness: 0.36, metallic: 0.86},
			canopyA:    mfrsMatSpec{color: [3]float32{0.12, 0.34, 0.72}, roughness: 0.56, metallic: 0.04}, // blue tarpaulin
			canopyB:    mfrsMatSpec{color: [3]float32{0.94, 0.88, 0.74}, roughness: 0.52, metallic: 0.02}, // cream vinyl banner / stripe
			crate:      mfrsMatSpec{color: [3]float32{0.11, 0.48, 0.56}, roughness: 0.42, metallic: 0.04}, // stacked plastic crates
			fruitRed:   mfrsMatSpec{color: [3]float32{0.84, 0.14, 0.32}, roughness: 0.26, metallic: 0.0},  // dragonfruit / wax apples
			fruitOrg:   mfrsMatSpec{color: [3]float32{0.96, 0.60, 0.10}, roughness: 0.25, metallic: 0.0},  // ripe mangoes
			fruitGrn:   mfrsMatSpec{color: [3]float32{0.16, 0.42, 0.18}, roughness: 0.30, metallic: 0.0},  // watermelons
			fruitYel:   mfrsMatSpec{color: [3]float32{0.94, 0.82, 0.16}, roughness: 0.30, metallic: 0.0},  // golden pomelos
			brass:      mfrsMatSpec{color: [3]float32{0.84, 0.22, 0.16}, roughness: 0.35, metallic: 0.35}, // crimson banner accent & scale
			slate:      mfrsMatSpec{color: [3]float32{0.12, 0.13, 0.15}, roughness: 0.86, metallic: 0.0},
			bulb:       bulb,
		}
	default: // market
		return mfrsPalette{
			wood:       mfrsMatSpec{color: [3]float32{0.58, 0.41, 0.24}, roughness: 0.74, metallic: 0.0}, // aged pine timber
			frameMetal: mfrsMatSpec{color: [3]float32{0.22, 0.23, 0.25}, roughness: 0.45, metallic: 0.82},
			canopyA:    mfrsMatSpec{color: [3]float32{0.78, 0.16, 0.15}, roughness: 0.84, metallic: 0.0},  // red canvas stripe
			canopyB:    mfrsMatSpec{color: [3]float32{0.94, 0.91, 0.85}, roughness: 0.84, metallic: 0.0},  // cream-white stripe
			crate:      mfrsMatSpec{color: [3]float32{0.66, 0.50, 0.30}, roughness: 0.78, metallic: 0.0},  // pine slats
			fruitRed:   mfrsMatSpec{color: [3]float32{0.80, 0.12, 0.11}, roughness: 0.22, metallic: 0.0},  // glossy red apples
			fruitOrg:   mfrsMatSpec{color: [3]float32{0.95, 0.46, 0.08}, roughness: 0.32, metallic: 0.0},  // bright oranges
			fruitGrn:   mfrsMatSpec{color: [3]float32{0.44, 0.68, 0.18}, roughness: 0.26, metallic: 0.0},  // green pears
			fruitYel:   mfrsMatSpec{color: [3]float32{0.96, 0.84, 0.14}, roughness: 0.28, metallic: 0.0},  // yellow lemons
			brass:      mfrsMatSpec{color: [3]float32{0.83, 0.66, 0.27}, roughness: 0.25, metallic: 0.92}, // burnished brass scale
			slate:      mfrsMatSpec{color: [3]float32{0.14, 0.16, 0.17}, roughness: 0.88, metallic: 0.0},  // chalkboard slate
			bulb:       bulb,
		}
	}
}

// -----------------------------------------------------------------------------
// Mesh Accumulator & Primitives
// -----------------------------------------------------------------------------

type mfrsMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mfrsParts struct {
	wood       *mfrsMesh
	frameMetal *mfrsMesh
	canopyA    *mfrsMesh
	canopyB    *mfrsMesh
	crate      *mfrsMesh
	fruitRed   *mfrsMesh
	fruitOrg   *mfrsMesh
	fruitGrn   *mfrsMesh
	fruitYel   *mfrsMesh
	brass      *mfrsMesh
	slate      *mfrsMesh
	bulb       *mfrsMesh
	fruitCount int
}

func mfrsNewParts() *mfrsParts {
	return &mfrsParts{
		wood:       &mfrsMesh{},
		frameMetal: &mfrsMesh{},
		canopyA:    &mfrsMesh{},
		canopyB:    &mfrsMesh{},
		crate:      &mfrsMesh{},
		fruitRed:   &mfrsMesh{},
		fruitOrg:   &mfrsMesh{},
		fruitGrn:   &mfrsMesh{},
		fruitYel:   &mfrsMesh{},
		brass:      &mfrsMesh{},
		slate:      &mfrsMesh{},
		bulb:       &mfrsMesh{},
	}
}

func mfrsV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mfrsAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mfrsSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mfrsScale3(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mfrsCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mfrsNorm3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (m *mfrsMesh) addQuad(p0, p1, p2, p3 math3d.Vec3, n math3d.Vec3, uScale, vScale float64) {
	base := uint32(len(m.positions))
	n = mfrsNorm3(n)
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mfrsMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mfrsV3(cx, cy, cz),
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		sx, sy, sz,
	)
}

func (m *mfrsMesh) addOrientedBox(center, right, up, fwd math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	rx := mfrsNorm3(right)
	uy := mfrsNorm3(up)
	fz := mfrsNorm3(fwd)

	hx := mfrsScale3(rx, sx*0.5)
	hy := mfrsScale3(uy, sy*0.5)
	hz := mfrsScale3(fz, sz*0.5)

	pt := func(ax, ay, az float64) math3d.Vec3 {
		p := center
		p = mfrsAdd3(p, mfrsScale3(hx, ax))
		p = mfrsAdd3(p, mfrsScale3(hy, ay))
		p = mfrsAdd3(p, mfrsScale3(hz, az))
		return p
	}

	// +Z face
	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), fz, sx, sy)
	// -Z face
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mfrsScale3(fz, -1), sx, sy)
	// +X face
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), rx, sz, sy)
	// -X face
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mfrsScale3(rx, -1), sz, sy)
	// +Y face
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy, sx, sz)
	// -Y face
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mfrsScale3(uy, -1), sx, sz)
}

func (m *mfrsMesh) addBeam(p0, p1 math3d.Vec3, thickness, width float64) {
	dir := mfrsSub3(p1, p0)
	length := math.Sqrt(float64(dir.X*dir.X + dir.Y*dir.Y + dir.Z*dir.Z))
	if length < 1e-6 {
		return
	}
	fwd := mfrsNorm3(dir)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(fwd.Y)) > 0.95 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := mfrsNorm3(mfrsCross3(ref, fwd))
	up := mfrsNorm3(mfrsCross3(fwd, right))
	center := mfrsScale3(mfrsAdd3(p0, p1), 0.5)
	m.addOrientedBox(center, right, up, fwd, width, thickness, length)
}

func (m *mfrsMesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 5 {
		segs = 5
	}
	axis := mfrsSub3(p1, p0)
	length := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if length < 1e-6 {
		return
	}
	up := mfrsNorm3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(up.Y)) > 0.95 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := mfrsNorm3(mfrsCross3(ref, up))
	fwd := mfrsNorm3(mfrsCross3(up, right))

	slope := (r0 - r1) / length
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mfrsAdd3(mfrsScale3(right, ca), mfrsScale3(fwd, sa))
		n := mfrsNorm3(mfrsAdd3(radial, mfrsScale3(up, slope)))

		v0 := mfrsAdd3(p0, mfrsScale3(radial, r0))
		v1 := mfrsAdd3(p1, mfrsScale3(radial, r1))
		m.positions = append(m.positions, v0, v1)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		nDown := mfrsScale3(up, -1)
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p0)
		m.normals = append(m.normals, nDown)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mfrsAdd3(mfrsScale3(right, ca), mfrsScale3(fwd, sa))
			m.positions = append(m.positions, mfrsAdd3(p0, mfrsScale3(radial, r0)))
			m.normals = append(m.normals, nDown)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p1)
		m.normals = append(m.normals, up)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mfrsAdd3(mfrsScale3(right, ca), mfrsScale3(fwd, sa))
			m.positions = append(m.positions, mfrsAdd3(p1, mfrsScale3(radial, r1)))
			m.normals = append(m.normals, up)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (m *mfrsMesh) addTorus(center, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	up := mfrsNorm3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(up.Y)) > 0.95 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := mfrsNorm3(mfrsCross3(ref, up))
	fwd := mfrsNorm3(mfrsCross3(up, right))

	base := uint32(len(m.positions))
	stride := minorSegs + 1
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mfrsAdd3(mfrsScale3(right, ct), mfrsScale3(fwd, st))
		ringCenter := mfrsAdd3(center, mfrsScale3(radial, majorR))
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mfrsNorm3(mfrsAdd3(mfrsScale3(radial, cp), mfrsScale3(up, sp)))
			pos := mfrsAdd3(ringCenter, mfrsScale3(n, minorR))
			m.positions = append(m.positions, pos)
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u * 4.0), Y: float32(v)})
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i*stride+j)
			b := base + uint32((i+1)*stride+j)
			c := base + uint32((i+1)*stride+j+1)
			d := base + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

// addLatheFruit generates a smooth surface of revolution for fruits, spice sacks, and bulbs.
// profileFn maps t in [0, 1] (bottom to top) to radial multiplier in [0, 1].
func (m *mfrsMesh) addLatheFruit(center math3d.Vec3, rx, ry, rz float64, latSegs, lonSegs int, yaw, pitch float64, profileFn func(t float64) float64) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)

	rot := func(x, y, z float64) math3d.Vec3 {
		// Pitch around X, then yaw around Y.
		y1 := y*cp - z*sp
		z1 := y*sp + z*cp
		x2 := x*cy + z1*sy
		z2 := -x*sy + z1*cy
		return mfrsV3(x2, y1, z2)
	}

	base := uint32(len(m.positions))
	stride := lonSegs + 1
	for i := 0; i <= latSegs; i++ {
		t := float64(i) / float64(latSegs)
		yLocal := (t*2.0 - 1.0) * ry
		rad := profileFn(t)
		if rad < 1e-4 {
			rad = 1e-4
		}
		// Finite-difference derivative for outward normal.
		dt := 0.01
		t0 := math.Max(0, t-dt)
		t1 := math.Min(1, t+dt)
		drdt := (profileFn(t1) - profileFn(t0)) / (t1 - t0)
		dydt := 2.0 * ry

		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			phi := u * 2.0 * math.Pi
			cphi, sphi := math.Cos(phi), math.Sin(phi)

			px := rx * rad * cphi
			pz := rz * rad * sphi
			pos := mfrsAdd3(center, rot(px, yLocal, pz))

			// Tangent along meridian and parallel.
			nx := (dydt * cphi) / math.Max(rx, 1e-4)
			nz := (dydt * sphi) / math.Max(rz, 1e-4)
			ny := -drdt
			if i == 0 {
				nx, ny, nz = 0, -1, 0
			} else if i == latSegs {
				nx, ny, nz = 0, 1, 0
			}
			n := mfrsNorm3(rot(nx, ny, nz))

			m.positions = append(m.positions, pos)
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(t)})
		}
	}

	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := base + uint32(i*stride+j)
			b := base + uint32((i+1)*stride+j)
			c := base + uint32((i+1)*stride+j+1)
			d := base + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

func mfrsSphereProfile(t float64) float64 {
	s := math.Sin(t * math.Pi)
	if s < 0 {
		return 0
	}
	return s
}

func mfrsPearProfile(t float64) float64 {
	s := math.Sin(t * math.Pi)
	if s <= 0 {
		return 0
	}
	// Fuller at bottom (t ~ 0.30), slender neck toward top (t ~ 0.78).
	taper := 1.15 - 0.58*t
	if taper < 0.25 {
		taper = 0.25
	}
	return s * taper
}

func mfrsLemonProfile(t float64) float64 {
	s := math.Sin(t * math.Pi)
	if s <= 0 {
		return 0
	}
	return math.Pow(s, 0.78)
}

func mfrsSackProfile(t float64) float64 {
	if t <= 0 || t >= 1 {
		return 0
	}
	if t < 0.74 {
		// Bulging lower sack body.
		return math.Sin((t/0.74)*math.Pi*0.82+0.18) * 1.0
	}
	// Cinched neck and flared top cuff.
	u := (t - 0.74) / 0.26
	return 0.32 + 0.26*math.Sin(u*math.Pi*0.85)
}

// -----------------------------------------------------------------------------
// Shared Sub-Assemblies
// -----------------------------------------------------------------------------

func mfrsAddSlattedCrate(dst *mfrsMesh, cx, baseY, cz, cw, ch, cd, yaw float64) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	rx := math3d.Vec3{X: float32(cy), Y: 0, Z: float32(-sy)}
	uy := math3d.Vec3{X: 0, Y: 1, Z: 0}
	fz := math3d.Vec3{X: float32(sy), Y: 0, Z: float32(cy)}

	local := func(lx, ly, lz float64) math3d.Vec3 {
		p := mfrsV3(cx, baseY+ly, cz)
		p = mfrsAdd3(p, mfrsScale3(rx, lx))
		p = mfrsAdd3(p, mfrsScale3(fz, lz))
		return p
	}

	// Bottom floor plank.
	dst.addOrientedBox(local(0, 0.015, 0), rx, uy, fz, cw-0.02, 0.025, cd-0.02)

	// 4 vertical corner posts inside crate.
	postW := 0.032
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			dst.addOrientedBox(
				local(sx*(cw*0.5-postW*0.6), ch*0.5, sz*(cd*0.5-postW*0.6)),
				rx, uy, fz, postW, ch, postW,
			)
		}
	}

	// 3 horizontal slats on front, back, left, right.
	slatH := ch * 0.22
	slatT := 0.016
	for i := 0; i < 3; i++ {
		y := slatH*0.75 + float64(i)*(ch-slatH*1.3)/2.0
		dst.addOrientedBox(local(0, y, cd*0.5-slatT*0.5), rx, uy, fz, cw, slatH, slatT)
		dst.addOrientedBox(local(0, y, -cd*0.5+slatT*0.5), rx, uy, fz, cw, slatH, slatT)
		dst.addOrientedBox(local(-cw*0.5+slatT*0.5, y, 0), rx, uy, fz, slatT, slatH, cd-slatT*2)
		dst.addOrientedBox(local(cw*0.5-slatT*0.5, y, 0), rx, uy, fz, slatT, slatH, cd-slatT*2)
	}
}

func mfrsAddPlasticCrate(dst *mfrsMesh, cx, baseY, cz, cw, ch, cd, yaw float64) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	rx := math3d.Vec3{X: float32(cy), Y: 0, Z: float32(-sy)}
	uy := math3d.Vec3{X: 0, Y: 1, Z: 0}
	fz := math3d.Vec3{X: float32(sy), Y: 0, Z: float32(cy)}

	local := func(lx, ly, lz float64) math3d.Vec3 {
		p := mfrsV3(cx, baseY+ly, cz)
		p = mfrsAdd3(p, mfrsScale3(rx, lx))
		p = mfrsAdd3(p, mfrsScale3(fz, lz))
		return p
	}

	wall := 0.022
	// Solid base + top reinforced rim + corner ribs + mid rail.
	dst.addOrientedBox(local(0, 0.016, 0), rx, uy, fz, cw, 0.032, cd)
	// Top rim.
	rimH := 0.042
	dst.addOrientedBox(local(0, ch-rimH*0.5, cd*0.5-wall*0.5), rx, uy, fz, cw, rimH, wall*1.35)
	dst.addOrientedBox(local(0, ch-rimH*0.5, -cd*0.5+wall*0.5), rx, uy, fz, cw, rimH, wall*1.35)
	dst.addOrientedBox(local(-cw*0.5+wall*0.5, ch-rimH*0.5, 0), rx, uy, fz, wall*1.35, rimH, cd-wall*2)
	dst.addOrientedBox(local(cw*0.5-wall*0.5, ch-rimH*0.5, 0), rx, uy, fz, wall*1.35, rimH, cd-wall*2)
	// Lower wall band.
	lowH := ch * 0.34
	dst.addOrientedBox(local(0, lowH*0.5+0.02, cd*0.5-wall*0.5), rx, uy, fz, cw, lowH, wall)
	dst.addOrientedBox(local(0, lowH*0.5+0.02, -cd*0.5+wall*0.5), rx, uy, fz, cw, lowH, wall)
	dst.addOrientedBox(local(-cw*0.5+wall*0.5, lowH*0.5+0.02, 0), rx, uy, fz, wall, lowH, cd-wall*2)
	dst.addOrientedBox(local(cw*0.5-wall*0.5, lowH*0.5+0.02, 0), rx, uy, fz, wall, lowH, cd-wall*2)
	// Vertical ribs.
	for _, sx := range []float64{-1, 0, 1} {
		dst.addOrientedBox(local(sx*(cw*0.44), ch*0.5, cd*0.5-wall*0.5), rx, uy, fz, 0.028, ch, wall*1.1)
		dst.addOrientedBox(local(sx*(cw*0.44), ch*0.5, -cd*0.5+wall*0.5), rx, uy, fz, 0.028, ch, wall*1.1)
	}
	for _, sz := range []float64{-1, 1} {
		dst.addOrientedBox(local(-cw*0.5+wall*0.5, ch*0.5, sz*(cd*0.42)), rx, uy, fz, wall*1.1, ch, 0.028)
		dst.addOrientedBox(local(cw*0.5-wall*0.5, ch*0.5, sz*(cd*0.42)), rx, uy, fz, wall*1.1, ch, 0.028)
	}
}

// mfrsAddFruitPile populates a sloped rectangular bin with a multi-layer mound of fruit.
func mfrsAddFruitPile(p *mfrsParts, dst *mfrsMesh, rng *mfrsRNG, center, right, up, fwd math3d.Vec3, binW, binD, rx, ry, rz float64, profile func(float64) float64, addStems bool) {
	cols := int(math.Max(2, math.Floor(binW/(rx*2.05))))
	rows := int(math.Max(2, math.Floor(binD/(rz*2.05))))
	if cols > 6 {
		cols = 6
	}
	if rows > 5 {
		rows = 5
	}

	placeLayer := func(layer int, lCols, lRows int, yBase float64) {
		for r := 0; r < lRows; r++ {
			for c := 0; c < lCols; c++ {
				u := 0.0
				if lCols > 1 {
					u = float64(c)/float64(lCols-1) - 0.5
				}
				v := 0.0
				if lRows > 1 {
					v = float64(r)/float64(lRows-1) - 0.5
				}
				spanW := math.Max(0, binW-rx*2.2-float64(layer)*rx*1.4)
				spanD := math.Max(0, binD-rz*2.2-float64(layer)*rz*1.4)
				jx := rng.rangeF(-rx*0.18, rx*0.18)
				jz := rng.rangeF(-rz*0.18, rz*0.18)
				jy := rng.rangeF(-ry*0.08, ry*0.10)

				pos := center
				pos = mfrsAdd3(pos, mfrsScale3(right, u*spanW+jx))
				pos = mfrsAdd3(pos, mfrsScale3(fwd, v*spanD+jz))
				pos = mfrsAdd3(pos, mfrsScale3(up, yBase+ry+jy))

				sc := rng.rangeF(0.92, 1.08)
				yaw := rng.rangeF(0, math.Pi*2.0)
				pitch := rng.rangeF(-0.32, 0.32)
				dst.addLatheFruit(pos, rx*sc, ry*sc, rz*sc, 6, 8, yaw, pitch, profile)
				p.fruitCount++

				if addStems && layer > 0 {
					stemBase := mfrsAdd3(pos, mfrsScale3(up, ry*sc*0.85))
					stemTop := mfrsAdd3(stemBase, mfrsScale3(up, ry*0.35))
					p.wood.addCylinder(stemBase, stemTop, 0.005, 0.003, 5, false, true)
				}
			}
		}
	}

	// Bottom layer + mounded second layer + peak fruits.
	placeLayer(0, cols, rows, 0.0)
	if cols >= 2 && rows >= 2 {
		placeLayer(1, cols-1, rows-1, ry*1.32)
	}
	if cols >= 3 && rows >= 3 {
		placeLayer(2, cols-2, rows-2, ry*2.48)
	}
}

func mfrsAddStringBulbs(p *mfrsParts, p0, p1 math3d.Vec3, sag float64, count int) {
	if count < 2 {
		count = 2
	}
	// Draped catenary wire.
	wireSegs := count * 2
	prev := p0
	for i := 1; i <= wireSegs; i++ {
		t := float64(i) / float64(wireSegs)
		cur := mfrsAdd3(mfrsScale3(p0, 1-t), mfrsScale3(p1, t))
		cur.Y -= float32(4.0 * sag * t * (1.0 - t))
		p.frameMetal.addCylinder(prev, cur, 0.006, 0.006, 6, false, false)
		prev = cur
	}
	// Sockets and bare bulbs.
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		pt := mfrsAdd3(mfrsScale3(p0, 1-t), mfrsScale3(p1, t))
		pt.Y -= float32(4.0 * sag * t * (1.0 - t))
		sockBot := mfrsAdd3(pt, mfrsV3(0, -0.045, 0))
		p.frameMetal.addCylinder(pt, sockBot, 0.015, 0.017, 7, true, true)
		bulbCenter := mfrsAdd3(sockBot, mfrsV3(0, -0.042, 0))
		p.bulb.addLatheFruit(bulbCenter, 0.032, 0.044, 0.032, 6, 8, 0, 0, mfrsPearProfile)
	}
}

func mfrsAddHangingBrassScale(p *mfrsParts, anchor math3d.Vec3, withFruit bool) {
	// Top suspension hook & rod.
	dialTop := mfrsAdd3(anchor, mfrsV3(0, -0.14, 0))
	p.frameMetal.addCylinder(anchor, dialTop, 0.007, 0.007, 6, true, true)

	// Cylindrical brass dial body facing +Z.
	dialCenter := mfrsAdd3(dialTop, mfrsV3(0, -0.095, 0))
	p.brass.addCylinder(
		mfrsAdd3(dialCenter, mfrsV3(0, 0, -0.032)),
		mfrsAdd3(dialCenter, mfrsV3(0, 0, 0.032)),
		0.095, 0.095, 14, true, true,
	)
	// Cream dial face + pointer needle.
	p.canopyB.addCylinder(
		mfrsAdd3(dialCenter, mfrsV3(0, 0, 0.030)),
		mfrsAdd3(dialCenter, mfrsV3(0, 0, 0.036)),
		0.078, 0.078, 14, false, true,
	)
	p.frameMetal.addBeam(
		mfrsAdd3(dialCenter, mfrsV3(0, 0, 0.040)),
		mfrsAdd3(dialCenter, mfrsV3(0.045, 0.042, 0.040)),
		0.008, 0.008,
	)

	// Lower rod + 3 chains down to weighing pan.
	ringPos := mfrsAdd3(dialCenter, mfrsV3(0, -0.15, 0))
	p.brass.addCylinder(mfrsAdd3(dialCenter, mfrsV3(0, -0.092, 0)), ringPos, 0.009, 0.009, 6, true, true)

	panY := float64(ringPos.Y) - 0.28
	panR := 0.145
	panCenter := mfrsV3(float64(ringPos.X), panY, float64(ringPos.Z))
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		rimPt := mfrsV3(float64(panCenter.X)+math.Cos(ang)*panR*0.92, panY+0.015, float64(panCenter.Z)+math.Sin(ang)*panR*0.92)
		p.frameMetal.addCylinder(ringPos, rimPt, 0.005, 0.005, 5, false, false)
	}
	// Dished brass pan + rim torus.
	p.brass.addCylinder(mfrsAdd3(panCenter, mfrsV3(0, -0.032, 0)), panCenter, panR*0.58, panR, 14, true, true)
	p.brass.addTorus(mfrsAdd3(panCenter, mfrsV3(0, 0.006, 0)), mfrsV3(0, 1, 0), panR, 0.010, 14, 6)

	if withFruit {
		p.fruitRed.addLatheFruit(mfrsAdd3(panCenter, mfrsV3(-0.04, 0.042, 0.015)), 0.042, 0.040, 0.042, 6, 8, 0.2, 0.1, mfrsSphereProfile)
		p.fruitRed.addLatheFruit(mfrsAdd3(panCenter, mfrsV3(0.042, 0.042, -0.015)), 0.040, 0.038, 0.040, 6, 8, 1.1, -0.1, mfrsSphereProfile)
		p.fruitCount += 2
	}
}

// -----------------------------------------------------------------------------
// Style 1: Farmers-Market Slanted Wooden Produce Stall
// -----------------------------------------------------------------------------

func mfrsBuildMarket(opts mfrsOptions, w, d, h float64, rng *mfrsRNG, p *mfrsParts) {
	postS := 0.082
	frontZ := d * 0.5
	rearZ := -d * 0.5
	frontTopY := h * 0.85
	rearTopY := h * 0.96
	counterY := math.Min(0.84, h*0.35)

	// 4 vertical timber corner posts grounded at y=0.
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - postS*0.5)
		p.wood.addBox(px, frontTopY*0.5, frontZ-postS*0.5, postS, frontTopY, postS)
		p.wood.addBox(px, rearTopY*0.5, rearZ+postS*0.5, postS, rearTopY, postS)
		// Base foot blocks.
		p.wood.addBox(px, 0.03, frontZ-postS*0.5, postS*1.35, 0.06, postS*1.35)
		p.wood.addBox(px, 0.03, rearZ+postS*0.5, postS*1.35, 0.06, postS*1.35)

		// Side apron rails and diagonal knee braces.
		p.wood.addBox(px, 0.14, 0, postS*0.75, 0.065, d-postS*1.5)
		p.wood.addBox(px, counterY-0.05, 0, postS*0.80, 0.085, d-postS*1.5)
		p.wood.addBeam(
			mfrsV3(px, frontTopY-0.05, frontZ-postS*0.5),
			mfrsV3(px, rearTopY-0.05, rearZ+postS*0.5),
			0.065, 0.065,
		)
		// Front top knee braces.
		p.wood.addBeam(
			mfrsV3(px, frontTopY-0.36, frontZ-postS*0.5),
			mfrsV3(px-sx*0.32, frontTopY-0.05, frontZ-postS*0.5),
			0.052, 0.052,
		)
	}

	// Horizontal front/rear tie beams & lower apron slats.
	p.wood.addBox(0, 0.14, rearZ+postS*0.5, w-postS, 0.065, 0.055)
	p.wood.addBox(0, counterY-0.05, frontZ-postS*0.5, w-postS, 0.09, 0.065)
	p.wood.addBox(0, counterY-0.05, rearZ+postS*0.5, w-postS, 0.09, 0.065)
	p.wood.addBox(0, frontTopY-0.04, frontZ-postS*0.5, w+0.12, 0.085, 0.075)
	p.wood.addBox(0, rearTopY-0.04, rearZ+postS*0.5, w+0.12, 0.085, 0.075)

	// Decorative front timber skirt planks beneath the slanted display.
	for i := 0; i < 2; i++ {
		sy := counterY - 0.16 - float64(i)*0.11
		p.wood.addBox(0, sy, frontZ-0.03, w-postS*1.6, 0.08, 0.025)
	}

	// Angled tiered wooden produce display deck (tilted toward customer +Z).
	tilt := 0.28 // ~16 deg
	ct, st := math.Cos(tilt), math.Sin(tilt)
	deckRight := math3d.Vec3{X: 1, Y: 0, Z: 0}
	deckUp := math3d.Vec3{X: 0, Y: float32(ct), Z: float32(st)}
	deckFwd := math3d.Vec3{X: 0, Y: float32(-st), Z: float32(ct)}

	deckW := w - postS*1.4
	deckD := d * 0.94
	deckCenter := mfrsV3(0, counterY+0.14, 0.02)

	// Main slanted backing board.
	p.wood.addOrientedBox(deckCenter, deckRight, deckUp, deckFwd, deckW, 0.036, deckD)

	// Front lip, rear lip, and 5 bin divider walls creating 4 produce bins.
	lipH := 0.12
	p.wood.addOrientedBox(
		mfrsAdd3(mfrsAdd3(deckCenter, mfrsScale3(deckFwd, deckD*0.5-0.015)), mfrsScale3(deckUp, lipH*0.5)),
		deckRight, deckUp, deckFwd, deckW, lipH, 0.030,
	)
	p.wood.addOrientedBox(
		mfrsAdd3(mfrsAdd3(deckCenter, mfrsScale3(deckFwd, -deckD*0.5+0.015)), mfrsScale3(deckUp, lipH*0.65)),
		deckRight, deckUp, deckFwd, deckW, lipH*1.25, 0.030,
	)
	// Mid-tier step divider.
	p.wood.addOrientedBox(
		mfrsAdd3(deckCenter, mfrsScale3(deckUp, lipH*0.42)),
		deckRight, deckUp, deckFwd, deckW-0.04, lipH*0.85, 0.024,
	)

	numBins := 4
	binW := (deckW - 0.03*float64(numBins+1)) / float64(numBins)
	for i := 0; i <= numBins; i++ {
		bx := -deckW*0.5 + 0.015 + float64(i)*(binW+0.03)
		p.wood.addOrientedBox(
			mfrsAdd3(mfrsAdd3(deckCenter, mfrsScale3(deckRight, bx)), mfrsScale3(deckUp, lipH*0.52)),
			deckRight, deckUp, deckFwd, 0.028, lipH*1.05, deckD,
		)
	}

	// Populate the 4 bins with red apples, oranges, green pears, yellow lemons.
	if opts.Produce {
		type mfrsBinSpec struct {
			mesh    *mfrsMesh
			rx, ry  float64
			rz      float64
			profile func(float64) float64
			stems   bool
		}
		specs := []mfrsBinSpec{
			{mesh: p.fruitRed, rx: 0.044, ry: 0.042, rz: 0.044, profile: mfrsSphereProfile, stems: true},
			{mesh: p.fruitOrg, rx: 0.046, ry: 0.045, rz: 0.046, profile: mfrsSphereProfile, stems: false},
			{mesh: p.fruitGrn, rx: 0.040, ry: 0.056, rz: 0.040, profile: mfrsPearProfile, stems: true},
			{mesh: p.fruitYel, rx: 0.034, ry: 0.048, rz: 0.034, profile: mfrsLemonProfile, stems: false},
		}
		halfBinD := deckD * 0.44
		for i, sp := range specs {
			bx := -deckW*0.5 + 0.03 + (float64(i)+0.5)*binW + float64(i)*0.03
			for _, tier := range []float64{-0.25, 0.25} {
				binCenter := mfrsAdd3(deckCenter, mfrsScale3(deckRight, bx))
				binCenter = mfrsAdd3(binCenter, mfrsScale3(deckFwd, tier*deckD))
				binCenter = mfrsAdd3(binCenter, mfrsScale3(deckUp, 0.022))
				mfrsAddFruitPile(p, sp.mesh, rng, binCenter, deckRight, deckUp, deckFwd, binW*0.92, halfBinD, sp.rx, sp.ry, sp.rz, sp.profile, sp.stems)
			}
		}
	}

	// Stacked slatted wooden crates underneath the counter.
	crateW := math.Min(0.56, w*0.24)
	crateH := math.Min(0.28, (counterY-0.12)*0.45)
	crateD := math.Min(0.42, d*0.36)
	mfrsAddSlattedCrate(p.crate, -w*0.26, 0, 0.04, crateW, crateH, crateD, rng.rangeF(-0.08, 0.08))
	mfrsAddSlattedCrate(p.crate, -w*0.25, crateH, 0.02, crateW*0.96, crateH, crateD*0.95, rng.rangeF(-0.14, 0.14))
	mfrsAddSlattedCrate(p.crate, 0.02, 0, 0.08, crateW, crateH, crateD, rng.rangeF(-0.07, 0.07))
	mfrsAddSlattedCrate(p.crate, w*0.27, 0, 0.05, crateW, crateH, crateD, rng.rangeF(-0.10, 0.10))
	if opts.Produce {
		// Extra apples/oranges peeking out of the front-center ground crate.
		cCenter := mfrsV3(0.02, crateH*0.55, 0.08)
		mfrsAddFruitPile(p, p.fruitOrg, rng, cCenter, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}, crateW*0.78, crateD*0.74, 0.044, 0.044, 0.044, mfrsSphereProfile, false)
	}

	// Red-and-white striped canvas canopy with scalloped front valance.
	if opts.Canopy {
		overhangX := 0.20
		overhangF := 0.34
		overhangR := 0.18
		roofW := w + overhangX*2.0

		pFront := mfrsV3(0, frontTopY-0.02, frontZ+overhangF)
		pRear := mfrsV3(0, rearTopY+0.05, rearZ-overhangR)
		roofSpan := mfrsSub3(pFront, pRear)
		roofLen := math.Sqrt(float64(roofSpan.X*roofSpan.X + roofSpan.Y*roofSpan.Y + roofSpan.Z*roofSpan.Z))
		rFwd := mfrsNorm3(roofSpan)
		rRight := math3d.Vec3{X: 1, Y: 0, Z: 0}
		rUp := mfrsNorm3(mfrsCross3(rFwd, rRight))
		roofCenter := mfrsScale3(mfrsAdd3(pFront, pRear), 0.5)

		// Timber rafters beneath canvas.
		for i := 0; i < 4; i++ {
			rx := -w*0.46 + float64(i)*(w*0.92)/3.0
			p.wood.addBeam(
				mfrsV3(rx, rearTopY+0.02, rearZ-overhangR*0.7),
				mfrsV3(rx, frontTopY-0.05, frontZ+overhangF*0.85),
				0.042, 0.042,
			)
		}

		stripes := 10
		stripeW := roofW / float64(stripes)
		valanceH := 0.19
		for i := 0; i < stripes; i++ {
			sx := -roofW*0.5 + (float64(i)+0.5)*stripeW
			dst := p.canopyA
			if i%2 == 1 {
				dst = p.canopyB
			}
			// Roof stripe panel.
			dst.addOrientedBox(
				mfrsAdd3(roofCenter, mfrsScale3(rRight, sx)),
				rRight, rUp, rFwd, stripeW+0.004, 0.024, roofLen,
			)
			// Scalloped front valance tab (upper rect + tapered bottom tab).
			vx := sx
			vy := float64(pFront.Y) - valanceH*0.42
			vz := float64(pFront.Z) - 0.01
			dst.addBox(vx, vy, vz, stripeW*0.98, valanceH*0.76, 0.018)
			dst.addBox(vx, vy-valanceH*0.44, vz, stripeW*0.66, valanceH*0.24, 0.018)
		}

		// Optional warm cafe string bulbs along the front beam.
		mfrsAddStringBulbs(
			p,
			mfrsV3(-w*0.46, frontTopY-0.08, frontZ-0.02),
			mfrsV3(w*0.46, frontTopY-0.08, frontZ-0.02),
			0.11, 6,
		)
	}

	// Hanging brass spring balance scale & chalkboard price sign.
	if opts.Props {
		mfrsAddHangingBrassScale(p, mfrsV3(w*0.30, frontTopY-0.08, frontZ+0.08), opts.Produce)

		// Chalkboard price sign mounted on front-left post + standing A-frame board.
		signW := math.Min(0.56, w*0.24)
		signH := 0.34
		signX := -w * 0.32
		signY := frontTopY - 0.32
		signZ := frontZ + 0.04
		p.wood.addBox(signX, signY, signZ, signW+0.06, signH+0.06, 0.032)
		p.slate.addBox(signX, signY, signZ+0.012, signW, signH, 0.016)
		// Stylized chalk header & price lines.
		p.canopyB.addBox(signX, signY+signH*0.26, signZ+0.022, signW*0.72, 0.026, 0.006)
		p.canopyB.addBox(signX-signW*0.10, signY+0.01, signZ+0.022, signW*0.54, 0.016, 0.006)
		p.canopyB.addBox(signX-signW*0.06, signY-signH*0.20, signZ+0.022, signW*0.62, 0.016, 0.006)
		// Mounting chains to upper beam.
		p.frameMetal.addCylinder(mfrsV3(signX-signW*0.36, signY+signH*0.5+0.02, signZ), mfrsV3(signX-signW*0.36, frontTopY-0.05, signZ), 0.006, 0.006, 5, false, false)
		p.frameMetal.addCylinder(mfrsV3(signX+signW*0.36, signY+signH*0.5+0.02, signZ), mfrsV3(signX+signW*0.36, frontTopY-0.05, signZ), 0.006, 0.006, 5, false, false)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Mediterranean / Middle-Eastern Bazaar Citrus Pushcart
// -----------------------------------------------------------------------------

func mfrsBuildBazaar(opts mfrsOptions, w, d, h float64, rng *mfrsRNG, p *mfrsParts) {
	wheelR := math.Min(0.42, h*0.20)
	bedY := wheelR + 0.14
	cartW := w * 0.80
	cartD := d * 0.90
	postTopY := h * 0.84

	// Two large spoked wooden carriage wheels on the left end (-X).
	axleX := -cartW * 0.30
	p.frameMetal.addCylinder(
		mfrsV3(axleX, wheelR, -cartD*0.56),
		mfrsV3(axleX, wheelR, cartD*0.56),
		0.026, 0.026, 10, true, true,
	)
	for _, sz := range []float64{-1, 1} {
		wz := sz * (cartD*0.5 + 0.055)
		wc := mfrsV3(axleX, wheelR, wz)
		// Wooden felloe rim + outer iron tire.
		p.wood.addTorus(wc, mfrsV3(0, 0, 1), wheelR-0.025, 0.028, 18, 8)
		p.frameMetal.addTorus(wc, mfrsV3(0, 0, 1), wheelR-0.004, 0.012, 18, 6)
		// Central turned hub.
		p.wood.addCylinder(mfrsV3(axleX, wheelR, wz-0.055), mfrsV3(axleX, wheelR, wz+0.055), 0.068, 0.068, 12, true, true)
		p.brass.addCylinder(mfrsV3(axleX, wheelR, wz+0.055), mfrsV3(axleX, wheelR, wz+0.072), 0.036, 0.024, 10, false, true)
		// 10 wooden spokes.
		for s := 0; s < 10; s++ {
			ang := float64(s) * 2.0 * math.Pi / 10.0
			tip := mfrsV3(axleX+math.Cos(ang)*(wheelR-0.03), wheelR+math.Sin(ang)*(wheelR-0.03), wz)
			p.wood.addCylinder(wc, tip, 0.016, 0.013, 6, false, false)
		}
	}

	// Front stabilizing legs on the right end (+X) grounded at y=0.
	legX := cartW * 0.36
	for _, sz := range []float64{-1, 1} {
		lz := sz * (cartD * 0.42)
		p.wood.addBox(legX, bedY*0.5, lz, 0.068, bedY, 0.068)
		p.frameMetal.addBox(legX, 0.025, lz, 0.082, 0.05, 0.082)
	}
	p.wood.addBox(legX, 0.22, 0, 0.055, 0.06, cartD*0.82)

	// Pushcart wooden flatbed & side rails.
	p.wood.addBox(0, bedY, 0, cartW, 0.065, cartD)
	sideH := 0.20
	p.wood.addBox(0, bedY+sideH*0.5, cartD*0.5-0.022, cartW, sideH, 0.044)
	p.wood.addBox(0, bedY+sideH*0.5, -cartD*0.5+0.022, cartW, sideH, 0.044)
	p.wood.addBox(-cartW*0.5+0.022, bedY+sideH*0.5, 0, 0.044, sideH, cartD-0.08)
	p.wood.addBox(cartW*0.5-0.022, bedY+sideH*0.5, 0, 0.044, sideH, cartD-0.08)

	// Brass corner reinforcement brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.brass.addBox(sx*(cartW*0.5+0.002), bedY+sideH*0.5, sz*(cartD*0.5+0.002), 0.065, sideH+0.02, 0.065)
		}
	}

	// Extending wooden push-handles on the +X side.
	handleLen := w * 0.24
	for _, sz := range []float64{-1, 1} {
		hz := sz * (cartD * 0.36)
		p.wood.addCylinder(
			mfrsV3(cartW*0.48, bedY+0.04, hz),
			mfrsV3(cartW*0.48+handleLen, bedY+0.12, hz),
			0.028, 0.024, 8, true, true,
		)
	}
	p.wood.addCylinder(
		mfrsV3(cartW*0.48+handleLen*0.72, bedY+0.095, -cartD*0.36),
		mfrsV3(cartW*0.48+handleLen*0.72, bedY+0.095, cartD*0.36),
		0.020, 0.020, 8, false, false,
	)

	// 4 vertical corner canopy posts rising from the cart bed.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (cartW*0.5 - 0.045)
			pz := sz * (cartD*0.5 - 0.045)
			p.wood.addCylinder(mfrsV3(px, bedY+0.03, pz), mfrsV3(px, postTopY, pz), 0.034, 0.030, 8, true, true)
			p.brass.addCylinder(mfrsV3(px, postTopY, pz), mfrsV3(px, postTopY+0.05, pz), 0.036, 0.012, 8, true, true)
		}
	}
	// Top perimeter crossbars.
	p.wood.addCylinder(mfrsV3(-cartW*0.46, postTopY-0.02, cartD*0.46), mfrsV3(cartW*0.46, postTopY-0.02, cartD*0.46), 0.024, 0.024, 8, false, false)
	p.wood.addCylinder(mfrsV3(-cartW*0.46, postTopY-0.02, -cartD*0.46), mfrsV3(cartW*0.46, postTopY-0.02, -cartD*0.46), 0.024, 0.024, 8, false, false)

	// Woven produce baskets & tilted display trays on the cart bed.
	basketR := math.Min(cartW*0.18, cartD*0.32)
	basketH := 0.22
	basketY := bedY + 0.035
	basketXs := []float64{-cartW * 0.30, -cartW * 0.10, cartW * 0.10, cartW * 0.30}
	for i, bx := range basketXs {
		bz := rng.rangeF(-0.04, 0.04)
		if i%2 == 1 {
			bz += cartD * 0.14
		} else {
			bz -= cartD * 0.10
		}
		bc := mfrsV3(bx, basketY, bz)
		p.crate.addCylinder(bc, mfrsAdd3(bc, mfrsV3(0, basketH, 0)), basketR*0.80, basketR, 12, true, true)
		p.crate.addTorus(mfrsAdd3(bc, mfrsV3(0, basketH, 0)), mfrsV3(0, 1, 0), basketR, 0.016, 12, 6)

		if opts.Produce {
			var fMesh *mfrsMesh
			var rx, ry, rz float64
			prof := mfrsSphereProfile
			switch i {
			case 0: // ruby pomegranates
				fMesh, rx, ry, rz = p.fruitRed, 0.048, 0.046, 0.048
			case 1: // golden citrus / apricots
				fMesh, rx, ry, rz = p.fruitOrg, 0.042, 0.042, 0.042
			case 2: // ribbed honeydew melons
				fMesh, rx, ry, rz = p.fruitGrn, 0.088, 0.078, 0.088
			default: // ripe purple figs
				fMesh, rx, ry, rz, prof = p.fruitYel, 0.034, 0.046, 0.034, mfrsPearProfile
			}
			pileCenter := mfrsAdd3(bc, mfrsV3(0, basketH*0.72, 0))
			mfrsAddFruitPile(p, fMesh, rng, pileCenter, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}, basketR*1.45, basketR*1.45, rx, ry, rz, prof, i == 0)
		}
	}

	// Peaked woven-awning canopy with terracotta & sand stripes and tassels.
	if opts.Canopy {
		ridgeY := h
		overX := 0.22
		overZ := 0.26
		awW := cartW + overX*2.0
		halfSpanZ := cartD*0.5 + overZ

		// Ridge pole.
		p.wood.addCylinder(mfrsV3(-awW*0.48, ridgeY, 0), mfrsV3(awW*0.48, ridgeY, 0), 0.026, 0.026, 8, true, true)

		stripes := 8
		stripeW := awW / float64(stripes)
		for _, side := range []float64{-1, 1} {
			pRidge := mfrsV3(0, ridgeY, 0)
			pEave := mfrsV3(0, postTopY-0.02, side*halfSpanZ)
			span := mfrsSub3(pEave, pRidge)
			spanLen := math.Sqrt(float64(span.X*span.X + span.Y*span.Y + span.Z*span.Z))
			fwd := mfrsNorm3(span)
			right := math3d.Vec3{X: 1, Y: 0, Z: 0}
			up := mfrsNorm3(mfrsCross3(fwd, right))
			if side < 0 {
				up = mfrsScale3(up, -1)
			}
			mid := mfrsScale3(mfrsAdd3(pRidge, pEave), 0.5)

			for i := 0; i < stripes; i++ {
				sx := -awW*0.5 + (float64(i)+0.5)*stripeW
				dst := p.canopyA
				if i%2 == 1 {
					dst = p.canopyB
				}
				dst.addOrientedBox(mfrsAdd3(mid, mfrsScale3(right, sx)), right, up, fwd, stripeW+0.004, 0.022, spanLen)
				// Hanging woven fringe flap & brass tassel bead.
				dst.addBox(sx, postTopY-0.09, side*halfSpanZ, stripeW*0.95, 0.14, 0.016)
				p.brass.addLatheFruit(mfrsV3(sx, postTopY-0.18, side*halfSpanZ), 0.016, 0.024, 0.016, 5, 6, 0, 0, mfrsPearProfile)
			}
		}

		// Warm bazaar lantern bulbs suspended along the ridge pole.
		mfrsAddStringBulbs(
			p,
			mfrsV3(-cartW*0.42, ridgeY-0.05, 0),
			mfrsV3(cartW*0.42, ridgeY-0.05, 0),
			0.08, 4,
		)
	}

	// Hanging spice sacks & carved bazaar plaque.
	if opts.Props {
		// 3 hanging spice sacks from front overhead crossbar.
		for i := 0; i < 3; i++ {
			sx := -cartW*0.26 + float64(i)*cartW*0.26
			sz := cartD * 0.44
			topPt := mfrsV3(sx, postTopY-0.02, sz)
			cinchPt := mfrsV3(sx, postTopY-0.26-float64(i%2)*0.06, sz)
			p.frameMetal.addCylinder(topPt, cinchPt, 0.006, 0.006, 5, false, false)
			p.brass.addTorus(cinchPt, mfrsV3(0, 1, 0), 0.032, 0.008, 8, 5)
			sackCenter := mfrsAdd3(cinchPt, mfrsV3(0, -0.10, 0))
			sackMesh := p.canopyB
			if i == 1 {
				sackMesh = p.crate
			}
			sackMesh.addLatheFruit(sackCenter, 0.085, 0.135, 0.085, 7, 9, rng.rangeF(0, math.Pi), 0, mfrsSackProfile)
		}

		// Carved wooden bazaar sign mounted on front-right edge.
		p.slate.addBox(cartW*0.28, bedY+sideH*0.5, cartD*0.5+0.026, 0.42, 0.18, 0.022)
		p.brass.addBox(cartW*0.28, bedY+sideH*0.5, cartD*0.5+0.038, 0.34, 0.024, 0.008)
	}
}

// -----------------------------------------------------------------------------
// Style 3: East-Asian Night-Market Steel-and-Tarpaulin Fruit Booth
// -----------------------------------------------------------------------------

func mfrsBuildNightMarket(opts mfrsOptions, w, d, h float64, rng *mfrsRNG, p *mfrsParts) {
	poleR := 0.024
	frontZ := d * 0.5
	rearZ := -d * 0.5
	frontTopY := h * 0.88
	rearTopY := h * 0.98
	tableY := math.Min(0.80, h*0.33)

	// Tubular galvanized steel frame grounded on circular baseplates at y=0.
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - 0.06)
		p.frameMetal.addCylinder(mfrsV3(px, 0, frontZ-0.06), mfrsV3(px, frontTopY, frontZ-0.06), poleR, poleR, 10, true, true)
		p.frameMetal.addCylinder(mfrsV3(px, 0, rearZ+0.06), mfrsV3(px, rearTopY, rearZ+0.06), poleR, poleR, 10, true, true)
		p.frameMetal.addCylinder(mfrsV3(px, 0, frontZ-0.06), mfrsV3(px, 0.018, frontZ-0.06), 0.065, 0.065, 10, true, true)
		p.frameMetal.addCylinder(mfrsV3(px, 0, rearZ+0.06), mfrsV3(px, 0.018, rearZ+0.06), 0.065, 0.065, 10, true, true)

		// Side horizontal & diagonal steel struts.
		p.frameMetal.addCylinder(mfrsV3(px, tableY-0.04, frontZ-0.06), mfrsV3(px, tableY-0.04, rearZ+0.06), 0.018, 0.018, 8, false, false)
		p.frameMetal.addCylinder(mfrsV3(px, 0.20, frontZ-0.06), mfrsV3(px, 0.20, rearZ+0.06), 0.016, 0.016, 8, false, false)
		p.frameMetal.addCylinder(mfrsV3(px, frontTopY-0.03, frontZ-0.06), mfrsV3(px, rearTopY-0.03, rearZ+0.06), 0.020, 0.020, 8, false, false)
		p.frameMetal.addCylinder(mfrsV3(px, frontTopY-0.42, frontZ-0.06), mfrsV3(px-sx*0.36, frontTopY-0.03, frontZ-0.06), 0.014, 0.014, 6, false, false)
	}

	// Front & rear steel crossbars.
	p.frameMetal.addCylinder(mfrsV3(-w*0.5+0.06, tableY-0.04, frontZ-0.06), mfrsV3(w*0.5-0.06, tableY-0.04, frontZ-0.06), 0.018, 0.018, 8, false, false)
	p.frameMetal.addCylinder(mfrsV3(-w*0.5+0.06, tableY-0.04, rearZ+0.06), mfrsV3(w*0.5-0.06, tableY-0.04, rearZ+0.06), 0.018, 0.018, 8, false, false)
	p.frameMetal.addCylinder(mfrsV3(-w*0.5-0.08, frontTopY-0.02, frontZ-0.06), mfrsV3(w*0.5+0.08, frontTopY-0.02, frontZ-0.06), 0.022, 0.022, 8, true, true)
	p.frameMetal.addCylinder(mfrsV3(-w*0.5-0.08, rearTopY-0.02, rearZ+0.06), mfrsV3(w*0.5+0.08, rearTopY-0.02, rearZ+0.06), 0.022, 0.022, 8, true, true)

	// Folding slatted wood/pallet tabletop.
	p.wood.addBox(0, tableY, 0, w-0.14, 0.038, d-0.16)

	// Stacked plastic produce crates underneath (ground level).
	crateW := math.Min(0.56, w*0.23)
	crateH := math.Min(0.28, (tableY-0.10)*0.46)
	crateD := math.Min(0.42, d*0.36)
	for i := 0; i < 3; i++ {
		cx := -w*0.30 + float64(i)*w*0.30
		mfrsAddPlasticCrate(p.crate, cx, 0, 0.04, crateW, crateH, crateD, rng.rangeF(-0.06, 0.06))
		if i != 1 {
			mfrsAddPlasticCrate(p.crate, cx+rng.rangeF(-0.02, 0.02), crateH, 0.02, crateW, crateH, crateD, rng.rangeF(-0.10, 0.10))
		}
	}

	// Tabletop plastic display crates overflowing with watermelons, mangoes, dragonfruit, pomelos.
	topCrateW := math.Min(0.58, (w-0.30)/4.0)
	topCrateH := 0.20
	topCrateD := math.Min(0.48, d*0.42)
	for i := 0; i < 4; i++ {
		cx := -w*0.35 + float64(i)*(w*0.70/3.0)
		// Back row crate + slightly angled front row crate.
		mfrsAddPlasticCrate(p.crate, cx, tableY+0.02, -d*0.22, topCrateW, topCrateH, topCrateD, rng.rangeF(-0.04, 0.04))
		mfrsAddPlasticCrate(p.crate, cx, tableY+0.02, d*0.20, topCrateW, topCrateH*0.82, topCrateD, rng.rangeF(-0.07, 0.07))

		if opts.Produce {
			var fMesh *mfrsMesh
			var rx, ry, rz float64
			prof := mfrsSphereProfile
			switch i {
			case 0: // large dark-green watermelons
				fMesh, rx, ry, rz = p.fruitGrn, 0.115, 0.092, 0.095
			case 1: // ripe golden-orange mangoes
				fMesh, rx, ry, rz, prof = p.fruitOrg, 0.052, 0.068, 0.044, mfrsLemonProfile
			case 2: // crimson dragonfruit / wax apples
				fMesh, rx, ry, rz, prof = p.fruitRed, 0.050, 0.064, 0.050, mfrsPearProfile
			default: // golden pomelos
				fMesh, rx, ry, rz = p.fruitYel, 0.064, 0.062, 0.064
			}
			for _, tz := range []float64{-d * 0.22, d * 0.20} {
				baseY := tableY + 0.02 + topCrateH*0.58
				mfrsAddFruitPile(p, fMesh, rng, mfrsV3(cx, baseY, tz), math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}, topCrateW*0.86, topCrateD*0.84, rx, ry, rz, prof, false)
			}
		}
	}

	// Tensioned street-market tarpaulin canopy + festooned bare string bulbs.
	if opts.Canopy {
		overX := 0.22
		overF := 0.36
		overR := 0.22
		tarpW := w + overX*2.0
		pFront := mfrsV3(0, frontTopY+0.02, frontZ+overF)
		pRear := mfrsV3(0, rearTopY+0.05, rearZ-overR)
		span := mfrsSub3(pFront, pRear)
		spanLen := math.Sqrt(float64(span.X*span.X + span.Y*span.Y + span.Z*span.Z))
		rFwd := mfrsNorm3(span)
		rRight := math3d.Vec3{X: 1, Y: 0, Z: 0}
		rUp := mfrsNorm3(mfrsCross3(rFwd, rRight))
		mid := mfrsScale3(mfrsAdd3(pFront, pRear), 0.5)

		// Blue tarpaulin body with cream trim bands along left/right edges.
		p.canopyA.addOrientedBox(mid, rRight, rUp, rFwd, tarpW*0.84, 0.020, spanLen)
		p.canopyB.addOrientedBox(mfrsAdd3(mid, mfrsScale3(rRight, -tarpW*0.46)), rRight, rUp, rFwd, tarpW*0.08, 0.022, spanLen)
		p.canopyB.addOrientedBox(mfrsAdd3(mid, mfrsScale3(rRight, tarpW*0.46)), rRight, rUp, rFwd, tarpW*0.08, 0.022, spanLen)
		// Front & rear rain-drip flaps.
		p.canopyA.addBox(0, float64(pFront.Y)-0.085, float64(pFront.Z), tarpW, 0.16, 0.016)
		p.canopyA.addBox(0, float64(pRear.Y)-0.075, float64(pRear.Z), tarpW, 0.14, 0.016)

		// Glowing bare string bulbs festooned across the front and sides.
		mfrsAddStringBulbs(
			p,
			mfrsV3(-w*0.48, frontTopY-0.04, frontZ+0.12),
			mfrsV3(w*0.48, frontTopY-0.04, frontZ+0.12),
			0.14, 7,
		)
		mfrsAddStringBulbs(
			p,
			mfrsV3(-w*0.48, frontTopY-0.04, frontZ+0.04),
			mfrsV3(-w*0.48, rearTopY-0.06, rearZ+0.06),
			0.09, 3,
		)
	}

	// Hanging vertical vinyl banner + price signboard.
	if opts.Props {
		// Side steel boom arm holding a tall vertical vinyl banner on the right (+X).
		boomY := frontTopY - 0.12
		boomX0 := w*0.5 - 0.06
		boomX1 := boomX0 + 0.50
		p.frameMetal.addCylinder(mfrsV3(boomX0, boomY, frontZ-0.06), mfrsV3(boomX1, boomY, frontZ-0.06), 0.014, 0.014, 8, true, true)

		banW := 0.40
		banH := math.Min(1.15, h*0.46)
		banX := (boomX0 + boomX1) * 0.5
		banY := boomY - banH*0.5 - 0.03
		banZ := frontZ - 0.06
		// Cream vinyl body + crimson top/bottom border & bold vertical glyph blocks.
		p.canopyB.addBox(banX, banY, banZ, banW, banH, 0.018)
		p.brass.addBox(banX, banY+banH*0.45, banZ, banW+0.012, 0.09, 0.024)
		p.brass.addBox(banX, banY-banH*0.45, banZ, banW+0.012, 0.09, 0.024)
		for g := 0; g < 3; g++ {
			gy := banY + banH*0.22 - float64(g)*banH*0.22
			p.brass.addBox(banX, gy, banZ, banW*0.56, banH*0.11, 0.022)
		}
		// Bottom weighting bar.
		p.frameMetal.addCylinder(mfrsV3(banX-banW*0.52, banY-banH*0.51, banZ), mfrsV3(banX+banW*0.52, banY-banH*0.51, banZ), 0.012, 0.012, 8, true, true)

		// Front price board suspended under front-left eave.
		boardW := math.Min(0.62, w*0.24)
		boardH := 0.24
		bx := -w * 0.24
		by := frontTopY - 0.24
		bz := frontZ - 0.06
		p.slate.addBox(bx, by, bz, boardW, boardH, 0.022)
		p.canopyB.addBox(bx, by+0.04, bz+0.014, boardW*0.76, 0.032, 0.006)
		p.brass.addBox(bx, by-0.04, bz+0.014, boardW*0.52, 0.028, 0.006)
		p.frameMetal.addCylinder(mfrsV3(bx-boardW*0.35, by+boardH*0.5, bz), mfrsV3(bx-boardW*0.35, frontTopY-0.02, bz), 0.006, 0.006, 5, false, false)
		p.frameMetal.addCylinder(mfrsV3(bx+boardW*0.35, by+boardH*0.5, bz), mfrsV3(bx+boardW*0.35, frontTopY-0.02, bz), 0.006, 0.006, 5, false, false)
	}
}

// -----------------------------------------------------------------------------
// Build & GLB Export
// -----------------------------------------------------------------------------

func mfrsBuild(opts mfrsOptions) (*scenemodel.Built, mfrsReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mfrsDefaultStyle
	}
	if !mfrsValidStyle(style) {
		return nil, mfrsReport{}, fmt.Errorf("gen mesh fruitstand: unsupported style %q", opts.Style)
	}
	opts.Style = style

	if err := mfrsValidateDim("width", opts.Width, mfrsMinWidth, mfrsMaxWidth); err != nil {
		return nil, mfrsReport{}, fmt.Errorf("gen mesh fruitstand: %w", err)
	}
	if err := mfrsValidateDim("depth", opts.Depth, mfrsMinDepth, mfrsMaxDepth); err != nil {
		return nil, mfrsReport{}, fmt.Errorf("gen mesh fruitstand: %w", err)
	}
	if err := mfrsValidateDim("height", opts.Height, mfrsMinHeight, mfrsMaxHeight); err != nil {
		return nil, mfrsReport{}, fmt.Errorf("gen mesh fruitstand: %w", err)
	}

	w, d, h := mfrsResolveDims(opts)
	pal := mfrsPaletteForStyle(opts.Style, opts.Lit)
	rng := mfrsNewRNG(opts.Seed)
	p := mfrsNewParts()

	switch opts.Style {
	case "bazaar":
		mfrsBuildBazaar(opts, w, d, h, rng, p)
	case "nightmarket":
		mfrsBuildNightMarket(opts, w, d, h, rng, p)
	default:
		mfrsBuildMarket(opts, w, d, h, rng, p)
	}

	type mfrsEntry struct {
		sub  *mfrsMesh
		name string
		spec mfrsMatSpec
	}
	entries := []mfrsEntry{
		{sub: p.wood, name: "fruitstand_wood", spec: pal.wood},
		{sub: p.frameMetal, name: "fruitstand_frame_metal", spec: pal.frameMetal},
		{sub: p.canopyA, name: "fruitstand_canopy_primary", spec: pal.canopyA},
		{sub: p.canopyB, name: "fruitstand_canopy_secondary", spec: pal.canopyB},
		{sub: p.crate, name: "fruitstand_crate", spec: pal.crate},
		{sub: p.fruitRed, name: "fruitstand_fruit_red", spec: pal.fruitRed},
		{sub: p.fruitOrg, name: "fruitstand_fruit_orange", spec: pal.fruitOrg},
		{sub: p.fruitGrn, name: "fruitstand_fruit_green", spec: pal.fruitGrn},
		{sub: p.fruitYel, name: "fruitstand_fruit_yellow", spec: pal.fruitYel},
		{sub: p.brass, name: "fruitstand_brass", spec: pal.brass},
		{sub: p.slate, name: "fruitstand_slate", spec: pal.slate},
		{sub: p.bulb, name: "fruitstand_bulb", spec: pal.bulb},
	}

	// Ground cleanly at y = 0.
	minY := math.Inf(1)
	for _, e := range entries {
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	yOff := float32(minY)
	for _, e := range entries {
		for i := range e.sub.positions {
			e.sub.positions[i].Y -= yOff
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1,
			},
			Emissive: math3d.Vec3{
				X: e.spec.emissive[0],
				Y: e.spec.emissive[1],
				Z: e.spec.emissive[2],
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fruitstand")
	if err := root.AddChild(node); err != nil {
		return nil, mfrsReport{}, fmt.Errorf("gen mesh fruitstand: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fruitstand": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fruitstand",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mfrsReport{
		Style:      opts.Style,
		Width:      mfrsRound(w),
		Depth:      mfrsRound(d),
		Height:     mfrsRound(h),
		Canopy:     opts.Canopy,
		Produce:    opts.Produce,
		Props:      opts.Props,
		Lit:        opts.Lit,
		Seed:       opts.Seed,
		FruitCount: p.fruitCount,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mfrsCleanVec3(bMin),
		BoundsMax:  mfrsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfrsRound(v float64) float64 {
	return math.Round(v*1e4) / 1e4
}

func mfrsCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mfrsWriteGLB(outPath string, opts mfrsOptions) (mfrsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfrsReport{}, errors.New("gen mesh fruitstand: output path is required")
	}

	built, rep, err := mfrsBuild(opts)
	if err != nil {
		return mfrsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfrsReport{}, fmt.Errorf("gen mesh fruitstand: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfrsReport{}, fmt.Errorf("gen mesh fruitstand: mkdir: %w", err)
	}
	if err := mfrsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfrsReport{}, fmt.Errorf("gen mesh fruitstand: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mfrsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfruitstand-*.tmp")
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
