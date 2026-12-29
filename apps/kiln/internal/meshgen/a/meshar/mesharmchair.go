package meshar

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
	marmcxDefaultStyle   = "wingback"
	marmcxDefaultWidth   = 0.90
	marmcxDefaultDepth   = 0.92
	marmcxDefaultHeight  = 1.06
	marmcxDefaultOttoman = true
	marmcxDefaultSeed    = int64(1)
)

var MesharmchairCommand = &clikit.Command{
	Name:    "mesharmchair",
	Summary: "Generate procedural wingback club, mid-century molded-plywood lounge, and medieval castle velvet armchair GLBs with optional matching ottoman",
	Define:  marmcxDefine,
}

type marmcxOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Ottoman bool
	Seed    int64
}

type marmcxReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Ottoman   bool       `json:"ottoman"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type marmcxResult struct {
	clikit.Result
	marmcxReport
}

func marmcxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		ottoman bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", marmcxDefaultStyle, "armchair `style`: wingback, lounge, or castle")
	fs.Float64Var(&width, "width", marmcxDefaultWidth, "armchair overall `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", marmcxDefaultDepth, "armchair seat-to-back `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", marmcxDefaultHeight, "armchair backrest `height` in meters (> 0)")
	fs.BoolVar(&ottoman, "ottoman", marmcxDefaultOttoman, "include matching footstool ottoman positioned in front of the armchair")
	fs.Int64Var(&seed, "seed", marmcxDefaultSeed, "deterministic PRNG `seed` for subtle cushion loft and tuft variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh armchair takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh armchair needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "wingback", "lounge", "castle":
		default:
			return clikit.Usagef("-style must be wingback, lounge, or castle, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := marmcxOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Ottoman: ottoman,
			Seed:    seed,
		}

		rep, err := marmcxWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marmcxResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "mesharmchair"},
			marmcxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, ottoman=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Ottoman, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG & Style Palette
// ============================================================================

type marmcxRNG struct {
	state uint64
}

func marmcxNewRNG(seed int64) *marmcxRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &marmcxRNG{state: s}
}

func (r *marmcxRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *marmcxRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *marmcxRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type marmcxPalette struct {
	upholsteryName   string
	upholsteryColor  [3]float64
	upholsteryRough  float64
	upholsteryMetal  float64
	accentName       string
	accentColor      [3]float64
	accentRough      float64
	woodName         string
	woodColor        [3]float64
	woodRough        float64
	woodAccentName   string
	woodAccentColor  [3]float64
	woodAccentRough  float64
	metalName        string
	metalColor       [3]float64
	metalRough       float64
	metalMetallic    float64
	darkMetalName    string
	darkMetalColor   [3]float64
	darkMetalRough   float64
	darkMetalMetal   float64
	underliningColor [3]float64
}

func marmcxBuildPalette(style string) marmcxPalette {
	switch style {
	case "lounge":
		return marmcxPalette{
			upholsteryName:   "leather_black_aniline",
			upholsteryColor:  [3]float64{0.075, 0.075, 0.082}, // supple black aniline leather
			upholsteryRough:  0.34,
			upholsteryMetal:  0.02,
			accentName:       "leather_piping_charcoal",
			accentColor:      [3]float64{0.045, 0.045, 0.050}, // matte stitched welt & buttons
			accentRough:      0.46,
			woodName:         "walnut_molded_plywood",
			woodColor:        [3]float64{0.34, 0.19, 0.10}, // warm oiled bent-walnut veneer
			woodRough:        0.28,
			woodAccentName:   "walnut_ply_edge",
			woodAccentColor:  [3]float64{0.48, 0.30, 0.17}, // layered birch/walnut plywood edge
			woodAccentRough:  0.42,
			metalName:        "aluminum_polished_swivel",
			metalColor:       [3]float64{0.82, 0.84, 0.87}, // die-cast polished aluminum 5-star base
			metalRough:       0.18,
			metalMetallic:    0.94,
			darkMetalName:    "steel_matte_black",
			darkMetalColor:   [3]float64{0.09, 0.09, 0.10}, // matte black steel spine & glides
			darkMetalRough:   0.38,
			darkMetalMetal:   0.82,
			underliningColor: [3]float64{0.06, 0.06, 0.065},
		}
	case "castle":
		return marmcxPalette{
			upholsteryName:   "velvet_crimson",
			upholsteryColor:  [3]float64{0.44, 0.055, 0.075}, // rich royal crimson velvet
			upholsteryRough:  0.84,
			upholsteryMetal:  0.0,
			accentName:       "brocade_gold_cord",
			accentColor:      [3]float64{0.68, 0.50, 0.18}, // braided gold-ochre velvet trim & tassels
			accentRough:      0.66,
			woodName:         "oak_carved_medieval",
			woodColor:        [3]float64{0.21, 0.13, 0.075}, // heavy aged dark medieval oak
			woodRough:        0.54,
			woodAccentName:   "oak_relief_carving",
			woodAccentColor:  [3]float64{0.29, 0.18, 0.105}, // lighter burnished oak relief & lion finials
			woodAccentRough:  0.46,
			metalName:        "brass_hammered_studs",
			metalColor:       [3]float64{0.76, 0.58, 0.24}, // hammered antique brass studs & rings
			metalRough:       0.32,
			metalMetallic:    0.88,
			darkMetalName:    "iron_wrought_brackets",
			darkMetalColor:   [3]float64{0.14, 0.14, 0.15}, // forged wrought-iron corner straps
			darkMetalRough:   0.62,
			darkMetalMetal:   0.84,
			underliningColor: [3]float64{0.09, 0.07, 0.06},
		}
	default: // "wingback"
		return marmcxPalette{
			upholsteryName:   "leather_oxblood_chesterfield",
			upholsteryColor:  [3]float64{0.29, 0.095, 0.070}, // classic oxblood-brown Chesterfield leather
			upholsteryRough:  0.36,
			upholsteryMetal:  0.02,
			accentName:       "leather_cordovan_piping",
			accentColor:      [3]float64{0.19, 0.060, 0.045}, // deeper burnished cordovan tufts & piping
			accentRough:      0.32,
			woodName:         "mahogany_dark_frame",
			woodColor:        [3]float64{0.18, 0.075, 0.045}, // dark polished mahogany cabriole legs
			woodRough:        0.26,
			woodAccentName:   "mahogany_apron_highlight",
			woodAccentColor:  [3]float64{0.26, 0.115, 0.065}, // warm rubbed mahogany trim
			woodAccentRough:  0.30,
			metalName:        "brass_antique_nailheads",
			metalColor:       [3]float64{0.78, 0.60, 0.26}, // antique brass nailhead studs & ferrules
			metalRough:       0.26,
			metalMetallic:    0.90,
			darkMetalName:    "bronze_underframe",
			darkMetalColor:   [3]float64{0.20, 0.16, 0.11}, // dark bronze casters & brackets
			darkMetalRough:   0.44,
			darkMetalMetal:   0.85,
			underliningColor: [3]float64{0.07, 0.065, 0.06},
		}
	}
}

// ============================================================================
// Geometry Primitives
// ============================================================================

type marmcxSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *marmcxSubmesh) addVertex(pos, nrm math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, pos)
	s.normals = append(s.normals, marmcxNormalize(nrm))
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *marmcxSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *marmcxSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func marmcxNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-9 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func marmcxCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func marmcxSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func marmcxDot(a, b math3d.Vec3) float64 {
	return float64(a.X*b.X + a.Y*b.Y + a.Z*b.Z)
}

func marmcxVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func marmcxVec4(rgb [3]float64, a float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: float32(a)}
}

func marmcxRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		cx, sx := math.Cos(rx), math.Sin(rx)
		y, z = y*cx-z*sx, y*sx+z*cx
	}
	if ry != 0 {
		cy, sy := math.Cos(ry), math.Sin(ry)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	if rz != 0 {
		cz, sz := math.Cos(rz), math.Sin(rz)
		x, y = x*cz-y*sz, x*sz+y*cz
	}
	return x, y, z
}

// marmcxAddBox appends an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func marmcxAddBox(s *marmcxSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	dx, dy, dz := float32(x1-x0), float32(y1-y0), float32(z1-z0)
	addFace := func(p0, p1, p2, p3, n math3d.Vec3, uScale, vScale float32) {
		i0 := s.addVertex(p0, n, math3d.Vec2{X: 0, Y: 0})
		i1 := s.addVertex(p1, n, math3d.Vec2{X: uScale, Y: 0})
		i2 := s.addVertex(p2, n, math3d.Vec2{X: uScale, Y: vScale})
		i3 := s.addVertex(p3, n, math3d.Vec2{X: 0, Y: vScale})
		s.addQuad(i0, i1, i2, i3)
	}
	// +Z front
	addFace(marmcxVec3(x0, y0, z1), marmcxVec3(x1, y0, z1), marmcxVec3(x1, y1, z1), marmcxVec3(x0, y1, z1), math3d.Vec3{Z: 1}, dx, dy)
	// -Z back
	addFace(marmcxVec3(x1, y0, z0), marmcxVec3(x0, y0, z0), marmcxVec3(x0, y1, z0), marmcxVec3(x1, y1, z0), math3d.Vec3{Z: -1}, dx, dy)
	// +X right
	addFace(marmcxVec3(x1, y0, z1), marmcxVec3(x1, y0, z0), marmcxVec3(x1, y1, z0), marmcxVec3(x1, y1, z1), math3d.Vec3{X: 1}, dz, dy)
	// -X left
	addFace(marmcxVec3(x0, y0, z0), marmcxVec3(x0, y0, z1), marmcxVec3(x0, y1, z1), marmcxVec3(x0, y1, z0), math3d.Vec3{X: -1}, dz, dy)
	// +Y top
	addFace(marmcxVec3(x0, y1, z1), marmcxVec3(x1, y1, z1), marmcxVec3(x1, y1, z0), marmcxVec3(x0, y1, z0), math3d.Vec3{Y: 1}, dx, dz)
	// -Y bottom
	addFace(marmcxVec3(x0, y0, z0), marmcxVec3(x1, y0, z0), marmcxVec3(x1, y0, z1), marmcxVec3(x0, y0, z1), math3d.Vec3{Y: -1}, dx, dz)
}

// marmcxAddRotatedBox appends an oriented box centered at (cx,cy,cz) with extents (sx,sy,sz)
// rotated by Euler angles (rx, ry, rz) in radians.
func marmcxAddRotatedBox(s *marmcxSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-6 || sy < 1e-6 || sz < 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xformP := func(lx, ly, lz float64) math3d.Vec3 {
		px, py, pz := marmcxRotateXYZ(lx, ly, lz, rx, ry, rz)
		return marmcxVec3(cx+px, cy+py, cz+pz)
	}
	xformN := func(nx, ny, nz float64) math3d.Vec3 {
		rxn, ryn, rzn := marmcxRotateXYZ(nx, ny, nz, rx, ry, rz)
		return marmcxNormalize(marmcxVec3(rxn, ryn, rzn))
	}
	addFace := func(c0, c1, c2, c3 [3]float64, n [3]float64, uScale, vScale float32) {
		nrm := xformN(n[0], n[1], n[2])
		i0 := s.addVertex(xformP(c0[0], c0[1], c0[2]), nrm, math3d.Vec2{X: 0, Y: 0})
		i1 := s.addVertex(xformP(c1[0], c1[1], c1[2]), nrm, math3d.Vec2{X: uScale, Y: 0})
		i2 := s.addVertex(xformP(c2[0], c2[1], c2[2]), nrm, math3d.Vec2{X: uScale, Y: vScale})
		i3 := s.addVertex(xformP(c3[0], c3[1], c3[2]), nrm, math3d.Vec2{X: 0, Y: vScale})
		s.addQuad(i0, i1, i2, i3)
	}
	dx, dy, dz := float32(sx), float32(sy), float32(sz)
	// +Z
	addFace([3]float64{-hx, -hy, hz}, [3]float64{hx, -hy, hz}, [3]float64{hx, hy, hz}, [3]float64{-hx, hy, hz}, [3]float64{0, 0, 1}, dx, dy)
	// -Z
	addFace([3]float64{hx, -hy, -hz}, [3]float64{-hx, -hy, -hz}, [3]float64{-hx, hy, -hz}, [3]float64{hx, hy, -hz}, [3]float64{0, 0, -1}, dx, dy)
	// +X
	addFace([3]float64{hx, -hy, hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, hy, -hz}, [3]float64{hx, hy, hz}, [3]float64{1, 0, 0}, dz, dy)
	// -X
	addFace([3]float64{-hx, -hy, -hz}, [3]float64{-hx, -hy, hz}, [3]float64{-hx, hy, hz}, [3]float64{-hx, hy, -hz}, [3]float64{-1, 0, 0}, dz, dy)
	// +Y
	addFace([3]float64{-hx, hy, hz}, [3]float64{hx, hy, hz}, [3]float64{hx, hy, -hz}, [3]float64{-hx, hy, -hz}, [3]float64{0, 1, 0}, dx, dz)
	// -Y
	addFace([3]float64{-hx, -hy, -hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, -hy, hz}, [3]float64{-hx, -hy, hz}, [3]float64{0, -1, 0}, dx, dz)
}

// marmcxAddCylinderY appends a vertical tapered cylinder along Y from y0 to y1.
func marmcxAddCylinderY(s *marmcxSubmesh, cx, cz, y0, y1, rBottom, rTop float64, segs int, capBottom, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		rBottom, rTop = rTop, rBottom
	}
	h := y1 - y0
	if h <= 1e-6 {
		return
	}
	dr := rBottom - rTop
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nrm := marmcxNormalize(marmcxVec3(ca*h, dr, sa*h))
		ring0[i] = s.addVertex(marmcxVec3(cx+rBottom*ca, y0, cz+rBottom*sa), nrm, math3d.Vec2{X: float32(u), Y: 0})
		ring1[i] = s.addVertex(marmcxVec3(cx+rTop*ca, y1, cz+rTop*sa), nrm, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring1[i], ring1[i+1], ring0[i+1])
	}
	if capBottom && rBottom > 1e-6 {
		cb := s.addVertex(marmcxVec3(cx, y0, cz), math3d.Vec3{Y: -1}, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := s.addVertex(marmcxVec3(cx+rBottom*math.Cos(a0), y0, cz+rBottom*math.Sin(a0)), math3d.Vec3{Y: -1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))})
			p1 := s.addVertex(marmcxVec3(cx+rBottom*math.Cos(a1), y0, cz+rBottom*math.Sin(a1)), math3d.Vec3{Y: -1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))})
			s.addTri(cb, p0, p1)
		}
	}
	if capTop && rTop > 1e-6 {
		ct := s.addVertex(marmcxVec3(cx, y1, cz), math3d.Vec3{Y: 1}, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := s.addVertex(marmcxVec3(cx+rTop*math.Cos(a0), y1, cz+rTop*math.Sin(a0)), math3d.Vec3{Y: 1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))})
			p1 := s.addVertex(marmcxVec3(cx+rTop*math.Cos(a1), y1, cz+rTop*math.Sin(a1)), math3d.Vec3{Y: 1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))})
			s.addTri(ct, p1, p0)
		}
	}
}

// marmcxAddCylinderZ appends a horizontal cylinder along Z from z0 to z1.
func marmcxAddCylinderZ(s *marmcxSubmesh, cx, cy, z0, z1, r0, r1 float64, segs int, capEnds bool) {
	if segs < 6 {
		segs = 6
	}
	if z1 < z0 {
		z0, z1 = z1, z0
		r0, r1 = r1, r0
	}
	dz := z1 - z0
	if dz <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dr := r0 - r1
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nrm := marmcxNormalize(marmcxVec3(ca*dz, sa*dz, dr))
		ring0[i] = s.addVertex(marmcxVec3(cx+r0*ca, cy+r0*sa, z0), nrm, math3d.Vec2{X: float32(u), Y: 0})
		ring1[i] = s.addVertex(marmcxVec3(cx+r1*ca, cy+r1*sa, z1), nrm, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}
	if capEnds {
		if r0 > 1e-6 {
			c0 := s.addVertex(marmcxVec3(cx, cy, z0), math3d.Vec3{Z: -1}, math3d.Vec2{X: 0.5, Y: 0.5})
			for i := 0; i < segs; i++ {
				a0 := float64(i) / float64(segs) * 2 * math.Pi
				a1 := float64(i+1) / float64(segs) * 2 * math.Pi
				p0 := s.addVertex(marmcxVec3(cx+r0*math.Cos(a0), cy+r0*math.Sin(a0), z0), math3d.Vec3{Z: -1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))})
				p1 := s.addVertex(marmcxVec3(cx+r0*math.Cos(a1), cy+r0*math.Sin(a1), z0), math3d.Vec3{Z: -1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))})
				s.addTri(c0, p1, p0)
			}
		}
		if r1 > 1e-6 {
			c1 := s.addVertex(marmcxVec3(cx, cy, z1), math3d.Vec3{Z: 1}, math3d.Vec2{X: 0.5, Y: 0.5})
			for i := 0; i < segs; i++ {
				a0 := float64(i) / float64(segs) * 2 * math.Pi
				a1 := float64(i+1) / float64(segs) * 2 * math.Pi
				p0 := s.addVertex(marmcxVec3(cx+r1*math.Cos(a0), cy+r1*math.Sin(a0), z1), math3d.Vec3{Z: 1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))})
				p1 := s.addVertex(marmcxVec3(cx+r1*math.Cos(a1), cy+r1*math.Sin(a1), z1), math3d.Vec3{Z: 1}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))})
				s.addTri(c1, p0, p1)
			}
		}
	}
}

// marmcxAddCylinderX appends a horizontal cylinder along X from x0 to x1.
func marmcxAddCylinderX(s *marmcxSubmesh, cy, cz, x0, x1, radius float64, segs int, capEnds bool) {
	if segs < 6 {
		segs = 6
	}
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if radius <= 1e-6 || x1-x0 <= 1e-6 {
		return
	}
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nrm := marmcxVec3(0, ca, sa)
		ring0[i] = s.addVertex(marmcxVec3(x0, cy+radius*ca, cz+radius*sa), nrm, math3d.Vec2{X: float32(u), Y: 0})
		ring1[i] = s.addVertex(marmcxVec3(x1, cy+radius*ca, cz+radius*sa), nrm, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}
	if capEnds {
		c0 := s.addVertex(marmcxVec3(x0, cy, cz), math3d.Vec3{X: -1}, math3d.Vec2{X: 0.5, Y: 0.5})
		c1 := s.addVertex(marmcxVec3(x1, cy, cz), math3d.Vec3{X: 1}, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0a := s.addVertex(marmcxVec3(x0, cy+radius*math.Cos(a0), cz+radius*math.Sin(a0)), math3d.Vec3{X: -1}, math3d.Vec2{X: 0, Y: 0})
			p0b := s.addVertex(marmcxVec3(x0, cy+radius*math.Cos(a1), cz+radius*math.Sin(a1)), math3d.Vec3{X: -1}, math3d.Vec2{X: 1, Y: 0})
			s.addTri(c0, p0b, p0a)

			p1a := s.addVertex(marmcxVec3(x1, cy+radius*math.Cos(a0), cz+radius*math.Sin(a0)), math3d.Vec3{X: 1}, math3d.Vec2{X: 0, Y: 0})
			p1b := s.addVertex(marmcxVec3(x1, cy+radius*math.Cos(a1), cz+radius*math.Sin(a1)), math3d.Vec3{X: 1}, math3d.Vec2{X: 1, Y: 0})
			s.addTri(c1, p1a, p1b)
		}
	}
}

// marmcxAddEllipsoid appends a smooth UV ellipsoid centered at (cx,cy,cz).
func marmcxAddEllipsoid(s *marmcxSubmesh, cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if stacks < 6 {
		stacks = 6
	}
	if slices < 8 {
		slices = 8
	}
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sinPhi, cosPhi := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2 * math.Pi
			ux := sinPhi * math.Cos(theta)
			uy := cosPhi
			uz := sinPhi * math.Sin(theta)
			pos := marmcxVec3(cx+rx*ux, cy+ry*uy, cz+rz*uz)
			nrm := marmcxNormalize(marmcxVec3(ux/rx, uy/ry, uz/rz))
			row[sl] = s.addVertex(pos, nrm, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			a := grid[st][sl]
			b := grid[st+1][sl]
			c := grid[st+1][sl+1]
			d := grid[st][sl+1]
			if st != 0 {
				s.addTri(a, d, b)
			}
			if st != stacks-1 {
				s.addTri(d, c, b)
			}
		}
	}
}

func marmcxAddSphere(s *marmcxSubmesh, cx, cy, cz, r float64, stacks, slices int) {
	marmcxAddEllipsoid(s, cx, cy, cz, r, r, r, stacks, slices)
}

// marmcxAddTubePath sweeps a circular cross-section along a 3D polyline with varying radius.
func marmcxAddTubePath(s *marmcxSubmesh, pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 6 {
		return
	}
	tangents := make([]math3d.Vec3, n)
	for i := 0; i < n; i++ {
		var p0, p1 [3]float64
		switch {
		case i == 0:
			p0, p1 = pts[0], pts[1]
		case i == n-1:
			p0, p1 = pts[n-2], pts[n-1]
		default:
			p0, p1 = pts[i-1], pts[i+1]
		}
		tangents[i] = marmcxNormalize(marmcxVec3(p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]))
	}

	// Build initial frame perpendicular to tangents[0]
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(marmcxDot(tangents[0], up)) > 0.92 {
		up = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	nVec := marmcxNormalize(marmcxCross(up, tangents[0]))
	bVec := marmcxNormalize(marmcxCross(tangents[0], nVec))

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		if i > 0 {
			// Parallel transport normal vector to new tangent
			t := tangents[i]
			dot := marmcxDot(nVec, t)
			proj := math3d.Vec3{
				X: nVec.X - float32(dot)*t.X,
				Y: nVec.Y - float32(dot)*t.Y,
				Z: nVec.Z - float32(dot)*t.Z,
			}
			nVec = marmcxNormalize(proj)
			bVec = marmcxNormalize(marmcxCross(t, nVec))
		}
		r := radii[i]
		if r < 1e-5 {
			r = 1e-5
		}
		vCoord := float32(i) / float32(n-1)
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			dir := marmcxNormalize(math3d.Vec3{
				X: ca*nVec.X + sa*bVec.X,
				Y: ca*nVec.Y + sa*bVec.Y,
				Z: ca*nVec.Z + sa*bVec.Z,
			})
			pos := math3d.Vec3{
				X: float32(pts[i][0]) + float32(r)*dir.X,
				Y: float32(pts[i][1]) + float32(r)*dir.Y,
				Z: float32(pts[i][2]) + float32(r)*dir.Z,
			}
			ring[j] = s.addVertex(pos, dir, math3d.Vec2{X: float32(u), Y: vCoord})
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			s.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart && radii[0] > 1e-5 {
		n0 := math3d.Vec3{X: -tangents[0].X, Y: -tangents[0].Y, Z: -tangents[0].Z}
		c0 := s.addVertex(marmcxVec3(pts[0][0], pts[0][1], pts[0][2]), n0, math3d.Vec2{X: 0.5, Y: 0.5})
		for j := 0; j < segs; j++ {
			p0 := s.addVertex(s.positions[rings[0][j]], n0, math3d.Vec2{X: 0, Y: 0})
			p1 := s.addVertex(s.positions[rings[0][j+1]], n0, math3d.Vec2{X: 1, Y: 0})
			s.addTri(c0, p1, p0)
		}
	}
	if capEnd && radii[n-1] > 1e-5 {
		n1 := tangents[n-1]
		c1 := s.addVertex(marmcxVec3(pts[n-1][0], pts[n-1][1], pts[n-1][2]), n1, math3d.Vec2{X: 0.5, Y: 0.5})
		for j := 0; j < segs; j++ {
			p0 := s.addVertex(s.positions[rings[n-1][j]], n1, math3d.Vec2{X: 0, Y: 0})
			p1 := s.addVertex(s.positions[rings[n-1][j+1]], n1, math3d.Vec2{X: 1, Y: 0})
			s.addTri(c1, p0, p1)
		}
	}
}

// marmcxAddCushion builds a plush superellipsoid-like upholstered cushion centered at (cx,cy,cz)
// with overall dimensions (sx,sy,sz), tilted around X by rx radians, with subtle top crown bulge.
func marmcxAddCushion(s *marmcxSubmesh, cx, cy, cz, sx, sy, sz, rx, crown float64, stacks, slices int) {
	if stacks < 8 {
		stacks = 8
	}
	if slices < 12 {
		slices = 12
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-5 || hy < 1e-5 || hz < 1e-5 {
		return
	}

	// Superellipsoid exponent e < 1 gives crisp-yet-soft pillowed edges (squareness ~0.42).
	const expV = 0.48
	const expH = 0.42
	spow := func(v, e float64) float64 {
		if v < 0 {
			return -math.Pow(-v, e)
		}
		if v > 0 {
			return math.Pow(v, e)
		}
		return 0
	}

	rawPos := make([][]math3d.Vec3, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := (v - 0.5) * math.Pi // -Pi/2 bottom to +Pi/2 top
		cPhi := math.Cos(phi)
		sPhi := math.Sin(phi)
		row := make([]math3d.Vec3, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2 * math.Pi
			cTh := math.Cos(theta)
			sTh := math.Sin(theta)

			lx := hx * spow(cPhi, expV) * spow(cTh, expH)
			ly := hy * spow(sPhi, expV)
			lz := hz * spow(cPhi, expV) * spow(sTh, expH)

			// Extra plush crown loft on upper face
			if ly > 0 && crown > 0 {
				nxFrac := lx / hx
				nzFrac := lz / hz
				r2 := nxFrac*nxFrac + nzFrac*nzFrac
				if r2 < 1.0 {
					ly += crown * (1.0 - r2) * (ly / hy)
				}
			}

			px, py, pz := marmcxRotateXYZ(lx, ly, lz, rx, 0, 0)
			row[sl] = marmcxVec3(cx+px, cy+py, cz+pz)
		}
		rawPos[st] = row
	}

	// Compute smooth averaged vertex normals from adjacent grid neighbors
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float32(st) / float32(stacks)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float32(sl) / float32(slices)
			var nrm math3d.Vec3
			switch {
			case st == 0:
				nx, ny, nz := marmcxRotateXYZ(0, -1, 0, rx, 0, 0)
				nrm = marmcxNormalize(marmcxVec3(nx, ny, nz))
			case st == stacks:
				nx, ny, nz := marmcxRotateXYZ(0, 1, 0, rx, 0, 0)
				nrm = marmcxNormalize(marmcxVec3(nx, ny, nz))
			default:
				slPrev := (sl - 1 + slices) % slices
				slNext := (sl + 1) % slices
				du := marmcxSub(rawPos[st][slNext], rawPos[st][slPrev])
				dv := marmcxSub(rawPos[st+1][sl], rawPos[st-1][sl])
				nrm = marmcxNormalize(marmcxCross(dv, du))
			}
			row[sl] = s.addVertex(rawPos[st][sl], nrm, math3d.Vec2{X: u, Y: v})
		}
		grid[st] = row
	}

	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			a := grid[st][sl]
			b := grid[st][sl+1]
			c := grid[st+1][sl+1]
			d := grid[st+1][sl]
			if st != 0 {
				s.addTri(a, c, b)
			}
			if st != stacks-1 {
				s.addTri(a, d, c)
			}
		}
	}
}

// marmcxAddTuftedPanel builds a diamond-tufted upholstered cushion surface facing +Z
// (tilted backward around X by tiltX) with depressed button dimples and recessed buttons.
func marmcxAddTuftedPanel(s, buttonSub *marmcxSubmesh, cx, cy, cz, w, h, thick, tiltX float64, cols, rows int, buttonR float64) {
	if cols < 2 {
		cols = 2
	}
	if rows < 2 {
		rows = 2
	}
	gx := cols * 4
	gy := rows * 4

	// Compute button grid centers in normalized [-0.5, 0.5] panel space
	type marmcxBtn struct{ u, v float64 }
	var buttons []marmcxBtn
	for r := 0; r < rows; r++ {
		vf := -0.34 + 0.68*float64(r)/float64(rows-1)
		for c := 0; c < cols; c++ {
			uf := -0.34 + 0.68*float64(c)/float64(cols-1)
			buttons = append(buttons, marmcxBtn{u: uf, v: vf})
		}
	}

	// Build front lofted grid with diamond tufting depressions
	frontPts := make([][]math3d.Vec3, gy+1)
	for j := 0; j <= gy; j++ {
		vf := float64(j)/float64(gy) - 0.5
		row := make([]math3d.Vec3, gx+1)
		for i := 0; i <= gx; i++ {
			uf := float64(i)/float64(gx) - 0.5
			lx := uf * w
			ly := vf * h

			// Soft pillow edge falloff near perimeter
			edgeX := math.Cos(uf * math.Pi)
			edgeY := math.Cos(vf * math.Pi)
			pillow := math.Pow(math.Max(0, edgeX*edgeY), 0.35)
			lz := thick * (0.35 + 0.65*pillow)

			// Diamond tuft dimples at each button center
			dimple := 0.0
			for _, btn := range buttons {
				du := (uf - btn.u) * float64(cols)
				dv := (vf - btn.v) * float64(rows)
				d2 := du*du + dv*dv
				dimple += math.Exp(-d2 * 10.5)
			}
			if dimple > 1.0 {
				dimple = 1.0
			}
			lz -= thick * 0.42 * dimple

			px, py, pz := marmcxRotateXYZ(lx, ly, lz, tiltX, 0, 0)
			row[i] = marmcxVec3(cx+px, cy+py, cz+pz)
		}
		frontPts[j] = row
	}

	grid := make([][]uint32, gy+1)
	for j := 0; j <= gy; j++ {
		vCoord := float32(j) / float32(gy)
		row := make([]uint32, gx+1)
		for i := 0; i <= gx; i++ {
			uCoord := float32(i) / float32(gx)
			i0 := i - 1
			if i0 < 0 {
				i0 = 0
			}
			i1 := i + 1
			if i1 > gx {
				i1 = gx
			}
			j0 := j - 1
			if j0 < 0 {
				j0 = 0
			}
			j1 := j + 1
			if j1 > gy {
				j1 = gy
			}
			du := marmcxSub(frontPts[j][i1], frontPts[j][i0])
			dv := marmcxSub(frontPts[j1][i], frontPts[j0][i])
			nrm := marmcxNormalize(marmcxCross(du, dv))
			row[i] = s.addVertex(frontPts[j][i], nrm, math3d.Vec2{X: uCoord, Y: vCoord})
		}
		grid[j] = row
	}

	for j := 0; j < gy; j++ {
		for i := 0; i < gx; i++ {
			s.addQuad(grid[j][i], grid[j][i+1], grid[j+1][i+1], grid[j+1][i])
		}
	}

	// Solid backing box behind the tufted front surface so the panel is closed from all angles
	bx, by, bz := marmcxRotateXYZ(0, 0, -thick*0.18, tiltX, 0, 0)
	marmcxAddRotatedBox(s, cx+bx, cy+by, cz+bz, w, h, thick*0.72, tiltX, 0, 0)

	// Place recessed tufted buttons inside each dimple
	if buttonSub != nil && buttonR > 1e-5 {
		for _, btn := range buttons {
			lx := btn.u * w
			ly := btn.v * h
			lz := thick * 0.56
			px, py, pz := marmcxRotateXYZ(lx, ly, lz, tiltX, 0, 0)
			marmcxAddEllipsoid(buttonSub, cx+px, cy+py, cz+pz, buttonR, buttonR, buttonR*0.55, 6, 10)
		}
	}
}

// marmcxAddCurvedShell extrudes a 2D (y, z) spine curve across X in [-width/2, +width/2]
// with gentle horizontal cupping (cupZ) and solid thickness — used for molded plywood shells.
func marmcxAddCurvedShell(s, edgeSub *marmcxSubmesh, width float64, profile [][2]float64, thick, cupZ float64, segW int) {
	n := len(profile)
	if n < 2 || segW < 4 || width <= 1e-5 || thick <= 1e-5 {
		return
	}
	halfT := thick * 0.5

	// Compute 2D profile normals in YZ plane (pointing roughly +Z / +Y)
	pNorm := make([][2]float64, n)
	for k := 0; k < n; k++ {
		var dy, dz float64
		switch {
		case k == 0:
			dy = profile[1][0] - profile[0][0]
			dz = profile[1][1] - profile[0][1]
		case k == n-1:
			dy = profile[k][0] - profile[k-1][0]
			dz = profile[k][1] - profile[k-1][1]
		default:
			dy = profile[k+1][0] - profile[k-1][0]
			dz = profile[k+1][1] - profile[k-1][1]
		}
		l := math.Hypot(dy, dz)
		if l < 1e-9 {
			pNorm[k] = [2]float64{0, 1}
		} else {
			// Normal perpendicular to tangent (dy, dz) -> (-dz, dy)
			pNorm[k] = [2]float64{-dz / l, dy / l}
		}
	}

	outerGrid := make([][]uint32, n)
	innerGrid := make([][]uint32, n)
	outerPos := make([][]math3d.Vec3, n)
	innerPos := make([][]math3d.Vec3, n)

	for k := 0; k < n; k++ {
		vCoord := float32(k) / float32(n-1)
		oRow := make([]uint32, segW+1)
		iRow := make([]uint32, segW+1)
		oPos := make([]math3d.Vec3, segW+1)
		iPos := make([]math3d.Vec3, segW+1)
		ny, nz := pNorm[k][0], pNorm[k][1]
		for i := 0; i <= segW; i++ {
			u := float64(i) / float64(segW)
			uf := u*2.0 - 1.0 // -1 .. +1
			x := uf * width * 0.5
			cup := cupZ * uf * uf
			by := profile[k][0]
			bz := profile[k][1] + cup

			// Approximate outward/inward normal including subtle horizontal cup slope
			dCupDX := 2.0 * cupZ * uf / (width * 0.5)
			nOut := marmcxNormalize(marmcxVec3(-dCupDX*nz, ny, nz))
			nIn := math3d.Vec3{X: -nOut.X, Y: -nOut.Y, Z: -nOut.Z}

			op := marmcxVec3(x+float64(nOut.X)*halfT, by+float64(nOut.Y)*halfT, bz+float64(nOut.Z)*halfT)
			ip := marmcxVec3(x-float64(nOut.X)*halfT, by-float64(nOut.Y)*halfT, bz-float64(nOut.Z)*halfT)
			oPos[i] = op
			iPos[i] = ip
			oRow[i] = s.addVertex(op, nOut, math3d.Vec2{X: float32(u), Y: vCoord})
			iRow[i] = s.addVertex(ip, nIn, math3d.Vec2{X: float32(u), Y: vCoord})
		}
		outerGrid[k] = oRow
		innerGrid[k] = iRow
		outerPos[k] = oPos
		innerPos[k] = iPos
	}

	for k := 0; k < n-1; k++ {
		for i := 0; i < segW; i++ {
			s.addQuad(outerGrid[k][i], outerGrid[k][i+1], outerGrid[k+1][i+1], outerGrid[k+1][i])
			s.addQuad(innerGrid[k][i], innerGrid[k+1][i], innerGrid[k+1][i+1], innerGrid[k][i+1])
		}
	}

	// Stitch perimeter plywood veneer edges (using edgeSub if provided)
	es := edgeSub
	if es == nil {
		es = s
	}
	addEdgeQuad := func(p0, p1, p2, p3 math3d.Vec3) {
		nrm := marmcxNormalize(marmcxCross(marmcxSub(p1, p0), marmcxSub(p2, p0)))
		a := es.addVertex(p0, nrm, math3d.Vec2{X: 0, Y: 0})
		b := es.addVertex(p1, nrm, math3d.Vec2{X: 1, Y: 0})
		c := es.addVertex(p2, nrm, math3d.Vec2{X: 1, Y: 1})
		d := es.addVertex(p3, nrm, math3d.Vec2{X: 0, Y: 1})
		es.addQuad(a, b, c, d)
	}
	// Left and right edges
	for k := 0; k < n-1; k++ {
		addEdgeQuad(innerPos[k][0], outerPos[k][0], outerPos[k+1][0], innerPos[k+1][0])
		addEdgeQuad(outerPos[k][segW], innerPos[k][segW], innerPos[k+1][segW], outerPos[k+1][segW])
	}
	// Start and end caps
	for i := 0; i < segW; i++ {
		addEdgeQuad(innerPos[0][i], innerPos[0][i+1], outerPos[0][i+1], outerPos[0][i])
		addEdgeQuad(outerPos[n-1][i], outerPos[n-1][i+1], innerPos[n-1][i+1], innerPos[n-1][i])
	}
}

// ============================================================================
// Scene Builder
// ============================================================================

type marmcxBuilder struct {
	upholstery  *marmcxSubmesh
	accent      *marmcxSubmesh
	wood        *marmcxSubmesh
	woodAccent  *marmcxSubmesh
	metal       *marmcxSubmesh
	darkMetal   *marmcxSubmesh
	underlining *marmcxSubmesh
}

func marmcxNewBuilder() *marmcxBuilder {
	return &marmcxBuilder{
		upholstery:  &marmcxSubmesh{},
		accent:      &marmcxSubmesh{},
		wood:        &marmcxSubmesh{},
		woodAccent:  &marmcxSubmesh{},
		metal:       &marmcxSubmesh{},
		darkMetal:   &marmcxSubmesh{},
		underlining: &marmcxSubmesh{},
	}
}

func marmcxBuildScene(opts marmcxOptions) (*scenemodel.Built, marmcxReport, error) {
	rng := marmcxNewRNG(opts.Seed)
	pal := marmcxBuildPalette(opts.Style)
	b := marmcxNewBuilder()

	switch opts.Style {
	case "lounge":
		marmcxBuildLounge(b, opts, rng)
	case "castle":
		marmcxBuildCastle(b, opts, rng)
	default:
		marmcxBuildWingback(b, opts, rng)
	}

	type marmcxSpec struct {
		sub *marmcxSubmesh
		mat scenemodel.Material
	}
	entries := []marmcxSpec{
		{
			sub: b.upholstery,
			mat: scenemodel.Material{
				Name:        pal.upholsteryName,
				DoubleSided: pal.upholsteryName == "leather_black_aniline",
				BaseColor:   marmcxVec4(pal.upholsteryColor, 1),
				Roughness:   float32(pal.upholsteryRough),
				Metallic:    float32(pal.upholsteryMetal),
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name:      pal.accentName,
				BaseColor: marmcxVec4(pal.accentColor, 1),
				Roughness: float32(pal.accentRough),
				Metallic:  0.0,
			},
		},
		{
			sub: b.wood,
			mat: scenemodel.Material{
				Name:      pal.woodName,
				BaseColor: marmcxVec4(pal.woodColor, 1),
				Roughness: float32(pal.woodRough),
				Metallic:  0.0,
			},
		},
		{
			sub: b.woodAccent,
			mat: scenemodel.Material{
				Name:      pal.woodAccentName,
				BaseColor: marmcxVec4(pal.woodAccentColor, 1),
				Roughness: float32(pal.woodAccentRough),
				Metallic:  0.0,
			},
		},
		{
			sub: b.metal,
			mat: scenemodel.Material{
				Name:      pal.metalName,
				BaseColor: marmcxVec4(pal.metalColor, 1),
				Roughness: float32(pal.metalRough),
				Metallic:  float32(pal.metalMetallic),
			},
		},
		{
			sub: b.darkMetal,
			mat: scenemodel.Material{
				Name:      pal.darkMetalName,
				BaseColor: marmcxVec4(pal.darkMetalColor, 1),
				Roughness: float32(pal.darkMetalRough),
				Metallic:  float32(pal.darkMetalMetal),
			},
		},
		{
			sub: b.underlining,
			mat: scenemodel.Material{
				Name:      "fabric_underlining",
				BaseColor: marmcxVec4(pal.underliningColor, 1),
				Roughness: 0.92,
				Metallic:  0.0,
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
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	// Ground strictly at y = 0.
	minY := math.Inf(1)
	for _, p := range parts {
		for _, v := range p.Mesh.Positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for i := range parts {
			for j := range parts[i].Mesh.Positions {
				parts[i].Mesh.Positions[j].Y += shift
			}
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("armchair")
	if err := root.AddChild(node); err != nil {
		return nil, marmcxReport{}, fmt.Errorf("gen mesh armchair: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"armchair": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "armchair",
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

	rep := marmcxReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Ottoman:   opts.Ottoman,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: marmcxCleanVec3(bMin),
		BoundsMax: marmcxCleanVec3(bMax),
	}
	return built, rep, nil
}

// ============================================================================
// Style 1: Wingback — Classic Chesterfield Tufted-Leather Study Armchair
// ============================================================================

func marmcxBuildWingback(b *marmcxBuilder, opts marmcxOptions, rng *marmcxRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	loftJitter := rng.rangeFloat(-0.004, 0.006)
	legH := H * 0.21
	apronH := H * 0.12
	seatTopY := legH + apronH
	cushionH := H*0.14 + loftJitter
	armW := W * 0.175
	seatInnerW := W - 2.0*armW
	armTopY := seatTopY + cushionH*0.62 + H*0.12

	// 1. Four carved mahogany cabriole legs with antique brass ferrules & bronze casters
	marmcxAddCabrioleLeg := func(lx, lz, splayX, splayZ, h float64) {
		pts := [][3]float64{
			{lx + splayX*0.25, 0.014, lz + splayZ*0.25},
			{lx + splayX*0.10, h * 0.28, lz + splayZ*0.10},
			{lx + splayX*0.55, h * 0.65, lz + splayZ*0.55},
			{lx + splayX*0.35, h * 0.88, lz + splayZ*0.35},
			{lx, h, lz},
		}
		rBase := math.Min(W, D) * 0.028
		radii := []float64{rBase * 0.72, rBase * 0.62, rBase * 1.18, rBase * 1.10, rBase * 0.95}
		marmcxAddTubePath(b.wood, pts, radii, 10, true, true)
		// Pad foot + antique brass ferrule collar + bronze caster wheel
		footX, footZ := lx+splayX*0.25, lz+splayZ*0.25
		marmcxAddCylinderY(b.metal, footX, footZ, 0.012, 0.036, rBase*0.76, rBase*0.68, 10, true, true)
		marmcxAddCylinderY(b.darkMetal, footX, footZ, 0.0, 0.014, rBase*0.65, rBase*0.72, 10, true, true)
	}

	legX := halfW - armW*0.52
	legZFront := halfD - D*0.12
	legZBack := -halfD + D*0.14
	splay := math.Min(W, D) * 0.035
	marmcxAddCabrioleLeg(-legX, legZFront, -splay, splay, legH)
	marmcxAddCabrioleLeg(legX, legZFront, splay, splay, legH)
	marmcxAddCabrioleLeg(-legX, legZBack, -splay*0.8, -splay*1.2, legH)
	marmcxAddCabrioleLeg(legX, legZBack, splay*0.8, -splay*1.2, legH)

	// 2. Mahogany lower trim rail, dark cambric dust cover & leather upholstered seat deck
	deckX0, deckX1 := -halfW+armW*0.18, halfW-armW*0.18
	deckZ0, deckZ1 := -halfD+D*0.08, halfD-D*0.06
	marmcxAddBox(b.underlining, deckX0+0.02, legH-0.01, deckZ0+0.02, deckX1-0.02, legH+0.015, deckZ1-0.02)
	marmcxAddBox(b.woodAccent, deckX0, legH, deckZ0, deckX1, legH+0.026, deckZ1)
	marmcxAddBox(b.upholstery, deckX0-0.005, legH+0.024, deckZ0, deckX1+0.005, seatTopY, deckZ1)
	// Cordovan piping along bottom skirt edge
	marmcxAddCylinderX(b.accent, legH+0.028, deckZ1+0.004, deckX0, deckX1, 0.008, 8, true)

	// Brass nailhead stud row along the lower front rail
	studR := math.Min(W, H) * 0.0085
	frontStudCount := 15
	for i := 0; i < frontStudCount; i++ {
		t := float64(i) / float64(frontStudCount-1)
		sx := deckX0 + 0.03 + t*(deckX1-deckX0-0.06)
		marmcxAddSphere(b.metal, sx, legH+0.042, deckZ1+0.005, studR, 6, 8)
	}

	// 3. Deep plush oxblood-leather seat cushion with cordovan perimeter piping
	seatD := (deckZ1 - deckZ0) * 0.78
	seatCZ := deckZ1 - seatD*0.48
	seatCY := seatTopY + cushionH*0.46
	marmcxAddCushion(b.upholstery, 0, seatCY, seatCZ, seatInnerW*1.04, cushionH, seatD, -0.03, cushionH*0.16, 12, 20)
	// Perimeter piping around cushion top & front edge
	pipeR := 0.0085
	marmcxAddCylinderX(b.accent, seatTopY+cushionH*0.86, seatCZ+seatD*0.47, -seatInnerW*0.49, seatInnerW*0.49, pipeR, 8, true)
	marmcxAddCylinderX(b.accent, seatTopY+cushionH*0.12, seatCZ+seatD*0.48, -seatInnerW*0.49, seatInnerW*0.49, pipeR, 8, true)

	// 4. Rolled Chesterfield armrests with scrolled bolster caps & brass nailhead arcs
	armLen := D * 0.68
	armZ0 := deckZ0 + D*0.04
	armZ1 := armZ0 + armLen
	rollR := armW * 0.48
	for _, side := range []float64{-1, 1} {
		// Lower upholstered arm body
		ax0 := side * (seatInnerW * 0.5)
		ax1 := side * (halfW - armW*0.12)
		marmcxAddBox(b.upholstery, ax0, seatTopY-0.01, armZ0, ax1, armTopY-rollR*0.45, armZ1-0.02)
		// Outward-rolled cylindrical bolster crest along Z
		rollCX := side * (halfW - rollR*0.95)
		rollCY := armTopY - rollR*0.25
		marmcxAddCylinderZ(b.upholstery, rollCX, rollCY, armZ0, armZ1, rollR, rollR*1.04, 16, true)
		// Front scroll cordovan piping ring & brass nailhead stud arc
		marmcxAddCylinderZ(b.accent, rollCX, rollCY, armZ1-0.004, armZ1+0.006, rollR*0.92, rollR*0.92, 16, false)
		studArcCount := 11
		for i := 0; i < studArcCount; i++ {
			ang := -0.35*math.Pi + float64(i)/float64(studArcCount-1)*1.35*math.Pi
			if side < 0 {
				ang = math.Pi - ang
			}
			sx := rollCX + rollR*0.80*math.Cos(ang)
			sy := rollCY + rollR*0.80*math.Sin(ang)
			marmcxAddSphere(b.metal, sx, sy, armZ1+0.006, studR*0.92, 6, 8)
		}
		// Vertical brass stud line down the arm stump front
		for i := 0; i < 6; i++ {
			sy := legH + 0.06 + float64(i)/5.0*(armTopY-rollR-legH-0.08)
			marmcxAddSphere(b.metal, side*(halfW-armW*0.30), sy, armZ1-0.016, studR*0.9, 6, 8)
		}
	}

	// 5. Tall reclined diamond-tufted Chesterfield backrest with curved crest rail
	backTilt := -0.17 // reclined ~10 degrees backward
	backH := H - seatTopY - 0.04
	backW := seatInnerW * 1.12
	backCY := seatTopY + backH*0.50
	backCZ := deckZ0 + D*0.14
	backThick := D * 0.14
	marmcxAddTuftedPanel(b.upholstery, b.accent, 0, backCY, backCZ, backW, backH, backThick, backTilt, 3, 3, studR*1.65)
	// Rear mahogany-framed leather backing panel
	backRearX, backRearY, backRearZ := marmcxRotateXYZ(0, 0, -backThick*0.62, backTilt, 0, 0)
	marmcxAddRotatedBox(b.upholstery, backRearX, backCY+backRearY, backCZ+backRearZ, backW*0.98, backH*0.98, 0.035, backTilt, 0, 0)
	// Gently arched crest bolster crowning the top of the backrest so maxY lands cleanly near H
	_, crestY, crestZ := marmcxRotateXYZ(0, backH*0.50, 0.0, backTilt, 0, 0)
	crestR := math.Max(0.032, (H-(backCY+crestY))*0.92)
	if crestR > 0.065 {
		crestR = 0.065
	}
	marmcxAddCylinderX(b.upholstery, backCY+crestY, backCZ+crestZ, -backW*0.48, backW*0.48, crestR, 14, true)
	marmcxAddCylinderX(b.accent, backCY+crestY+crestR*0.72, backCZ+crestZ+crestR*0.45, -backW*0.48, backW*0.48, pipeR, 8, true)

	// 6. Iconic sweeping left & right wingback cheek wings with brass nailhead edge trim
	wingBotY := armTopY - 0.03
	wingTopY := H - crestR*0.55
	wingH := wingTopY - wingBotY
	wingDepth := D * 0.30
	wingThick := W * 0.075
	for _, side := range []float64{-1, 1} {
		// Swept cheek wing built from tapered angled panels + smooth rolled outer edge
		wx := side * (backW*0.49 + wingThick*0.28)
		wz := backCZ + wingDepth*0.44
		marmcxAddRotatedBox(b.upholstery, wx, wingBotY+wingH*0.50, wz, wingThick, wingH*0.92, wingDepth, backTilt*0.65, side*0.18, side*-0.08)

		// Curved outer wing scroll tube tracing from arm top up to crest corner
		wingPts := [][3]float64{
			{side * (halfW - rollR*0.85), armTopY, armZ0 + armLen*0.36},
			{side * (halfW - rollR*0.45), wingBotY + wingH*0.34, backCZ + wingDepth*0.98},
			{side * (halfW - rollR*0.38), wingBotY + wingH*0.72, backCZ + wingDepth*0.84},
			{side * (backW * 0.48), wingTopY, backCZ + crestZ + 0.02},
		}
		wingRadii := []float64{wingThick * 0.56, wingThick * 0.62, wingThick * 0.58, crestR * 0.85}
		marmcxAddTubePath(b.upholstery, wingPts, wingRadii, 12, true, true)

		// Brass nailhead studs tracing the front sweeping contour of each wing
		for i := 0; i < 8; i++ {
			t := float64(i) / 7.0
			sx := wingPts[0][0]*(1-t) + wingPts[2][0]*t + side*0.008
			sy := wingPts[0][1]*(1-t) + wingPts[2][1]*t
			sz := wingPts[0][2]*(1-t) + wingPts[2][2]*t + wingThick*0.52
			marmcxAddSphere(b.metal, sx, sy, sz, studR*0.88, 6, 8)
		}
	}

	// 7. Optional matching tufted Chesterfield ottoman positioned in front (+Z)
	if opts.Ottoman {
		ottW := W * 0.68
		ottD := D * 0.54
		ottH := seatTopY + cushionH*0.68
		ottLegH := legH * 0.88
		ottGap := D * 0.28
		ottCZ := halfD + ottGap + ottD*0.5

		// Four matching cabriole ottoman legs
		olx := ottW*0.5 - 0.07
		olz := ottD*0.5 - 0.07
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				marmcxAddCabrioleLeg(sx*olx, ottCZ+sz*olz, sx*splay*0.8, sz*splay*0.8, ottLegH)
			}
		}

		// Mahogany apron & dark cambric underside
		ottDeckTop := ottLegH + apronH*0.72
		marmcxAddBox(b.underlining, -ottW*0.46, ottLegH-0.008, ottCZ-ottD*0.46, ottW*0.46, ottLegH+0.012, ottCZ+ottD*0.46)
		marmcxAddBox(b.woodAccent, -ottW*0.48, ottLegH, ottCZ-ottD*0.48, ottW*0.48, ottLegH+0.024, ottCZ+ottD*0.48)
		marmcxAddBox(b.upholstery, -ottW*0.485, ottLegH+0.022, ottCZ-ottD*0.485, ottW*0.485, ottDeckTop, ottCZ+ottD*0.485)

		// Brass nailhead perimeter around ottoman skirt
		for i := 0; i < 11; i++ {
			t := float64(i) / 10.0
			sx := -ottW*0.45 + t*(ottW*0.90)
			marmcxAddSphere(b.metal, sx, ottLegH+0.04, ottCZ+ottD*0.49, studR*0.85, 6, 8)
			marmcxAddSphere(b.metal, sx, ottLegH+0.04, ottCZ-ottD*0.49, studR*0.85, 6, 8)
		}

		// Plush tufted leather top cushion with recessed buttons
		ottCushH := ottH - ottDeckTop
		if ottCushH < 0.08 {
			ottCushH = 0.08
		}
		marmcxAddCushion(b.upholstery, 0, ottDeckTop+ottCushH*0.50, ottCZ, ottW, ottCushH, ottD, 0, ottCushH*0.18, 10, 18)
		// 2x2 tufted buttons dimpled on top of ottoman
		for _, bx := range []float64{-ottW * 0.22, ottW * 0.22} {
			for _, bz := range []float64{-ottD * 0.20, ottD * 0.20} {
				marmcxAddEllipsoid(b.accent, bx, ottDeckTop+ottCushH*1.04, ottCZ+bz, studR*1.6, studR*0.75, studR*1.6, 6, 10)
			}
		}
	}
}

// ============================================================================
// Style 2: Lounge — Mid-Century Bent-Walnut Plywood Lounge Chair & Ottoman
// ============================================================================

func marmcxBuildLounge(b *marmcxBuilder, opts marmcxOptions, rng *marmcxRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	loftJitter := rng.rangeFloat(-0.003, 0.005)

	// 1. Iconic 5-star die-cast polished aluminum swivel base (grounded at y = 0)
	hubH := H * 0.26
	baseR := math.Min(W, D) * 0.43
	hubCZ := -D * 0.02
	// Central matte-black steel swivel column + polished aluminum collar
	marmcxAddCylinderY(b.darkMetal, 0, hubCZ, hubH*0.36, hubH, 0.028, 0.026, 14, true, true)
	marmcxAddCylinderY(b.metal, 0, hubCZ, hubH*0.32, hubH*0.52, 0.044, 0.036, 14, true, true)

	// 5 gently arched cast-aluminum swivel legs radiating at 72° intervals
	for i := 0; i < 5; i++ {
		ang := float64(i)*2.0*math.Pi/5.0 - math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := [][3]float64{
			{0.03 * ca, hubH * 0.44, hubCZ + 0.03*sa},
			{baseR * 0.45 * ca, hubH * 0.36, hubCZ + baseR*0.45*sa},
			{baseR * 0.88 * ca, 0.042, hubCZ + baseR*0.88*sa},
			{baseR * ca, 0.018, hubCZ + baseR*sa},
		}
		radii := []float64{0.022, 0.018, 0.014, 0.012}
		marmcxAddTubePath(b.metal, pts, radii, 10, true, true)
		// Matte-black floor glide disc grounded at y = 0
		marmcxAddCylinderY(b.darkMetal, baseR*ca, hubCZ+baseR*sa, 0.0, 0.018, 0.024, 0.016, 10, true, true)
	}

	// Under-seat swivel spider bracket & shock mounts
	marmcxAddRotatedBox(b.darkMetal, 0, hubH+0.025, hubCZ, W*0.36, 0.024, D*0.30, -0.24, 0, 0)
	marmcxAddBox(b.underlining, -W*0.14, hubH+0.01, hubCZ-D*0.10, W*0.14, hubH+0.022, hubCZ+D*0.10)

	// 2. Reclined 3-part bent-walnut molded plywood shells
	shellThick := 0.018
	cupZ := 0.042
	seatW := W * 0.90

	// 2a. Seat plywood shell (tilted backward ~14°)
	seatFrontY := hubH + H*0.12
	seatBackY := hubH + H*0.01
	seatFrontZ := D * 0.44
	seatBackZ := -D * 0.14
	seatProfile := [][2]float64{
		{seatBackY + 0.03, seatBackZ - 0.03},
		{seatBackY, seatBackZ + 0.06},
		{(seatBackY + seatFrontY) * 0.48, (seatBackZ + seatFrontZ) * 0.50},
		{seatFrontY, seatFrontZ - 0.04},
		{seatFrontY - 0.02, seatFrontZ},
	}
	marmcxAddCurvedShell(b.wood, b.woodAccent, seatW, seatProfile, shellThick, cupZ*0.65, 14)

	// 2b. Lower-back lumbar plywood shell
	lumbarBotY := seatBackY + H*0.04
	lumbarTopY := seatBackY + H*0.37
	lumbarBotZ := seatBackZ - D*0.02
	lumbarTopZ := -D * 0.34
	lumbarProfile := [][2]float64{
		{lumbarBotY, lumbarBotZ},
		{lumbarBotY + (lumbarTopY-lumbarBotY)*0.35, lumbarBotZ + (lumbarTopZ-lumbarBotZ)*0.40 - 0.02},
		{lumbarBotY + (lumbarTopY-lumbarBotY)*0.72, lumbarBotZ + (lumbarTopZ-lumbarBotZ)*0.76 - 0.015},
		{lumbarTopY, lumbarTopZ},
	}
	marmcxAddCurvedShell(b.wood, b.woodAccent, seatW*0.98, lumbarProfile, shellThick, cupZ*1.35, 14)

	// 2c. Upper headrest plywood shell reaching up to opts.Height
	headBotY := lumbarTopY + 0.025
	headTopY := H - 0.012
	headBotZ := lumbarTopZ - 0.01
	headTopZ := -D * 0.47
	headProfile := [][2]float64{
		{headBotY, headBotZ},
		{headBotY + (headTopY-headBotY)*0.45, headBotZ + (headTopZ-headBotZ)*0.48 - 0.015},
		{headTopY, headTopZ},
	}
	marmcxAddCurvedShell(b.wood, b.woodAccent, seatW*0.88, headProfile, shellThick, cupZ*1.15, 12)

	// 3. Twin matte-black die-cast rear aluminum spine brackets joining seat -> lumbar -> headrest
	for _, side := range []float64{-1, 1} {
		sx := side * seatW * 0.24
		spinePts := [][3]float64{
			{sx, seatBackY - 0.01, seatBackZ - 0.01},
			{sx, (lumbarBotY + lumbarTopY) * 0.5, (lumbarBotZ+lumbarTopZ)*0.5 - 0.045},
			{sx, (headBotY + headTopY) * 0.5, (headBotZ+headTopZ)*0.5 - 0.042},
		}
		marmcxAddTubePath(b.darkMetal, spinePts, []float64{0.018, 0.020, 0.016}, 8, true, true)
		// Polished aluminum shock-mount fastener caps
		marmcxAddCylinderZ(b.metal, sx, (lumbarBotY+lumbarTopY)*0.5, (lumbarBotZ+lumbarTopZ)*0.5-0.06, (lumbarBotZ+lumbarTopZ)*0.5-0.015, 0.018, 0.018, 10, true)
		marmcxAddCylinderZ(b.metal, sx, (headBotY+headTopY)*0.5, (headBotZ+headTopZ)*0.5-0.055, (headBotZ+headTopZ)*0.5-0.015, 0.016, 0.016, 10, true)
	}

	// 4. Plush black-leather tufted cushions nestled inside each bent-walnut shell
	seatTilt := -0.22
	seatCushH := H*0.135 + loftJitter
	marmcxAddCushion(b.upholstery, 0, (seatBackY+seatFrontY)*0.5+seatCushH*0.55, (seatBackZ+seatFrontZ)*0.5+0.02, seatW*0.86, seatCushH, (seatFrontZ-seatBackZ)*0.94, seatTilt, seatCushH*0.18, 12, 20)
	// Subtle 2-button leather tuft accents on seat cushion
	for _, bx := range []float64{-seatW * 0.16, seatW * 0.16} {
		marmcxAddEllipsoid(b.accent, bx, (seatBackY+seatFrontY)*0.5+seatCushH*1.05, (seatBackZ+seatFrontZ)*0.5+0.04, 0.013, 0.007, 0.013, 6, 10)
	}

	// Lumbar black-leather cushion
	lumbarH := math.Hypot(lumbarTopY-lumbarBotY, lumbarTopZ-lumbarBotZ)
	lumbarAngle := -math.Atan2(lumbarBotZ-lumbarTopZ, lumbarTopY-lumbarBotY)
	lumbarCY := (lumbarBotY + lumbarTopY) * 0.5
	lumbarCZ := (lumbarBotZ+lumbarTopZ)*0.5 + 0.065
	marmcxAddTuftedPanel(b.upholstery, b.accent, 0, lumbarCY, lumbarCZ, seatW*0.82, lumbarH*0.90, 0.095, lumbarAngle, 2, 2, 0.013)

	// Headrest black-leather cushion
	headH := math.Hypot(headTopY-headBotY, headTopZ-headBotZ)
	headAngle := -math.Atan2(headBotZ-headTopZ, headTopY-headBotY)
	headCY := (headBotY + headTopY) * 0.5
	headCZ := (headBotZ+headTopZ)*0.5 + 0.060
	marmcxAddTuftedPanel(b.upholstery, b.accent, 0, headCY, headCZ, seatW*0.76, headH*0.88, 0.088, headAngle, 2, 2, 0.012)

	// 5. Gently curved plush black-leather padded armrests on inner shell flanks
	armW := W * 0.135
	armH := H * 0.095
	armLen := D * 0.46
	for _, side := range []float64{-1, 1} {
		ax := side * (seatW*0.48 - armW*0.20)
		ay := (seatBackY+seatFrontY)*0.5 + H*0.19
		az := (seatBackZ+seatFrontZ)*0.5 - 0.02
		marmcxAddCushion(b.upholstery, ax, ay, az, armW, armH, armLen, seatTilt*0.7, armH*0.16, 10, 16)
		// Stitched leather piping strip along outer edge
		marmcxAddCylinderZ(b.accent, ax+side*armW*0.45, ay, az-armLen*0.42, az+armLen*0.42, 0.007, 0.007, 8, true)
	}

	// 6. Matching mid-century angled ottoman on 4-star aluminum base (when -ottoman=true)
	if opts.Ottoman {
		ottW := W * 0.72
		ottD := D * 0.56
		ottGap := D * 0.26
		ottCZ := D*0.44 + ottGap + ottD*0.5
		ottHubH := hubH * 0.96
		ottBaseR := math.Min(ottW, ottD) * 0.52

		// 4-star die-cast aluminum swivel base grounded at y = 0
		marmcxAddCylinderY(b.darkMetal, 0, ottCZ, ottHubH*0.36, ottHubH, 0.024, 0.022, 12, true, true)
		marmcxAddCylinderY(b.metal, 0, ottCZ, ottHubH*0.32, ottHubH*0.50, 0.038, 0.032, 12, true, true)
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts := [][3]float64{
				{0.025 * ca, ottHubH * 0.42, ottCZ + 0.025*sa},
				{ottBaseR * 0.55 * ca, ottHubH * 0.30, ottCZ + ottBaseR*0.55*sa},
				{ottBaseR * ca, 0.018, ottCZ + ottBaseR*sa},
			}
			marmcxAddTubePath(b.metal, pts, []float64{0.019, 0.015, 0.011}, 8, true, true)
			marmcxAddCylinderY(b.darkMetal, ottBaseR*ca, ottCZ+ottBaseR*sa, 0.0, 0.018, 0.022, 0.015, 10, true, true)
		}
		marmcxAddBox(b.darkMetal, -ottW*0.22, ottHubH, ottCZ-ottD*0.20, ottW*0.22, ottHubH+0.020, ottCZ+ottD*0.20)

		// Cupped bent-walnut ottoman plywood shell (gently tilted toward the chair)
		ottShellY := ottHubH + 0.025
		ottProfile := [][2]float64{
			{ottShellY + 0.025, ottCZ - ottD*0.50},
			{ottShellY + 0.008, ottCZ - ottD*0.22},
			{ottShellY + 0.002, ottCZ + ottD*0.22},
			{ottShellY + 0.020, ottCZ + ottD*0.50},
		}
		marmcxAddCurvedShell(b.wood, b.woodAccent, ottW, ottProfile, shellThick, cupZ*0.45, 12)

		// Plush black-leather ottoman cushion with 2x2 subtle buttons
		ottCushH := seatCushH * 0.92
		marmcxAddCushion(b.upholstery, 0, ottShellY+ottCushH*0.56, ottCZ, ottW*0.92, ottCushH, ottD*0.94, 0.03, ottCushH*0.18, 10, 18)
		for _, bx := range []float64{-ottW * 0.18, ottW * 0.18} {
			for _, bz := range []float64{-ottD * 0.16, ottD * 0.16} {
				marmcxAddEllipsoid(b.accent, bx, ottShellY+ottCushH*1.08, ottCZ+bz, 0.012, 0.006, 0.012, 6, 10)
			}
		}
	}
}

// ============================================================================
// Style 3: Castle — Carved Medieval Oak & Crimson-Velvet Great-Hall Armchair
// ============================================================================

func marmcxBuildCastle(b *marmcxBuilder, opts marmcxOptions, rng *marmcxRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	halfW := W * 0.5
	halfD := D * 0.5
	loftJitter := rng.rangeFloat(-0.004, 0.005)

	postW := math.Min(W, D) * 0.088
	seatDeckY := H * 0.34
	cushionH := H*0.105 + loftJitter
	armTopY := seatDeckY + cushionH + H*0.16
	legX := halfW - postW*0.65
	frontZ := halfD - postW*0.65
	backZ := -halfD + postW*0.70

	// 1. Heavy carved oak posts (front legs rising to arm supports; rear stiles rising to finials at H)
	addTurnedPost := func(px, pz, y0, y1 float64) {
		// Square plinth foot grounded at y = 0
		footH := seatDeckY * 0.18
		marmcxAddBox(b.wood, px-postW*0.56, y0, pz-postW*0.56, px+postW*0.56, y0+footH, pz+postW*0.56)
		// Main chamfered oak shaft
		marmcxAddBox(b.wood, px-postW*0.46, y0+footH, pz-postW*0.46, px+postW*0.46, y1, pz+postW*0.46)
		// Carved turned rings along the lower leg
		marmcxAddCylinderY(b.woodAccent, px, pz, y0+footH*1.3, y0+footH*1.9, postW*0.56, postW*0.56, 10, true, true)
		marmcxAddCylinderY(b.woodAccent, px, pz, seatDeckY-0.06, seatDeckY-0.02, postW*0.55, postW*0.52, 10, true, true)
	}

	// Front legs rise to arm underside; back stiles rise to 0.90*H (finials reach H)
	backStileTopY := H * 0.89
	for _, side := range []float64{-1, 1} {
		addTurnedPost(side*legX, frontZ, 0, armTopY-0.04)
		addTurnedPost(side*legX, backZ, 0, backStileTopY)

		// Carved Gothic acorn / spire finial crowning each rear back post so maxY hits H
		fx, fz := side*legX, backZ
		marmcxAddCylinderY(b.woodAccent, fx, fz, backStileTopY, backStileTopY+H*0.025, postW*0.56, postW*0.40, 10, true, true)
		marmcxAddEllipsoid(b.woodAccent, fx, backStileTopY+H*0.058, fz, postW*0.44, H*0.040, postW*0.44, 8, 12)
		marmcxAddCylinderY(b.woodAccent, fx, fz, backStileTopY+H*0.088, H, postW*0.24, postW*0.04, 8, true, true)
		// Brass collar ring at finial base
		marmcxAddCylinderY(b.metal, fx, fz, backStileTopY+0.002, backStileTopY+0.016, postW*0.52, postW*0.52, 10, true, true)
	}

	// 2. Heavy H-frame oak stretchers, seat apron & wrought-iron corner reinforcement brackets
	stretcherY := seatDeckY * 0.34
	stretcherH := postW * 0.65
	// Side stretchers
	for _, side := range []float64{-1, 1} {
		marmcxAddBox(b.wood, side*legX-postW*0.30, stretcherY, backZ, side*legX+postW*0.30, stretcherY+stretcherH, frontZ)
		// Seat side rails
		marmcxAddBox(b.wood, side*legX-postW*0.38, seatDeckY-0.09, backZ, side*legX+postW*0.38, seatDeckY, frontZ)
	}
	// Front, center & rear cross stretchers
	marmcxAddBox(b.wood, -legX, stretcherY, frontZ-postW*0.28, legX, stretcherY+stretcherH, frontZ+postW*0.28)
	marmcxAddBox(b.wood, -legX, stretcherY, (frontZ+backZ)*0.5-postW*0.26, legX, stretcherY+stretcherH*0.9, (frontZ+backZ)*0.5+postW*0.26)
	marmcxAddBox(b.wood, -legX, stretcherY, backZ-postW*0.28, legX, stretcherY+stretcherH, backZ+postW*0.28)

	// Carved front & rear seat apron rails + dark cambric under-deck
	marmcxAddBox(b.wood, -legX, seatDeckY-0.10, frontZ-postW*0.40, legX, seatDeckY, frontZ+postW*0.40)
	marmcxAddBox(b.wood, -legX, seatDeckY-0.09, backZ-postW*0.38, legX, seatDeckY, backZ+postW*0.38)
	marmcxAddBox(b.woodAccent, -legX+postW*0.5, seatDeckY-0.08, frontZ+postW*0.38, legX-postW*0.5, seatDeckY-0.02, frontZ+postW*0.48)
	marmcxAddBox(b.underlining, -legX+postW*0.3, seatDeckY-0.05, backZ+postW*0.3, legX-postW*0.3, seatDeckY-0.01, frontZ-postW*0.3)

	// Wrought-iron corner brackets on all 4 seat joints
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{frontZ, backZ} {
			marmcxAddBox(b.darkMetal, sx*legX-postW*0.54, seatDeckY-0.085, sz-postW*0.52, sx*legX+postW*0.54, seatDeckY-0.015, sz+postW*0.52)
		}
	}

	// 3. Thick crimson-velvet seat cushion with braided gold cord piping & corner tassels
	seatInnerW := 2.0*legX - postW*0.80
	seatD := (frontZ - backZ) - postW*0.60
	seatCZ := (frontZ + backZ) * 0.5
	marmcxAddCushion(b.upholstery, 0, seatDeckY+cushionH*0.48, seatCZ, seatInnerW, cushionH, seatD, 0, cushionH*0.18, 12, 20)
	// Braided gold piping cord around seat cushion perimeter
	marmcxAddCylinderX(b.accent, seatDeckY+cushionH*0.86, seatCZ+seatD*0.47, -seatInnerW*0.48, seatInnerW*0.48, 0.009, 8, true)
	marmcxAddCylinderX(b.accent, seatDeckY+cushionH*0.14, seatCZ+seatD*0.48, -seatInnerW*0.48, seatInnerW*0.48, 0.009, 8, true)
	// Hanging gold corner tassels at front corners
	for _, side := range []float64{-1, 1} {
		tx := side * (seatInnerW * 0.46)
		tz := seatCZ + seatD*0.48
		marmcxAddSphere(b.accent, tx, seatDeckY+0.015, tz, 0.015, 6, 8)
		marmcxAddCylinderY(b.accent, tx, tz, seatDeckY-0.045, seatDeckY+0.010, 0.016, 0.008, 8, true, true)
	}

	// 4. Sculpted lion-finial armrests with padded crimson-velvet arm pads & brass studs
	armRailW := postW * 1.15
	armRailH := 0.046
	studR := math.Min(W, H) * 0.009
	for _, side := range []float64{-1, 1} {
		ax := side * legX
		// Broad carved oak arm rail
		marmcxAddBox(b.wood, ax-armRailW*0.5, armTopY-armRailH, backZ, ax+armRailW*0.5, armTopY, frontZ+postW*0.75)
		// Carved oak under-arm Gothic balustrade rail & spindles
		for sIdx := 0; sIdx < 3; sIdx++ {
			sz := backZ + (frontZ-backZ)*(0.24+0.26*float64(sIdx))
			marmcxAddCylinderY(b.woodAccent, ax, sz, seatDeckY, armTopY-armRailH, postW*0.24, postW*0.20, 8, true, true)
		}
		// Padded crimson-velvet arm cushion with hammered brass perimeter studs
		padLen := (frontZ - backZ) * 0.68
		padCZ := backZ + (frontZ-backZ)*0.48
		marmcxAddCushion(b.upholstery, ax, armTopY+0.018, padCZ, armRailW*0.86, 0.036, padLen, 0, 0.008, 6, 12)
		for i := 0; i < 6; i++ {
			sz := padCZ - padLen*0.42 + float64(i)/5.0*(padLen*0.84)
			marmcxAddSphere(b.metal, ax+side*armRailW*0.44, armTopY+0.004, sz, studR*0.85, 6, 8)
		}

		// Sculpted carved-oak lion-head finial crowning the front tip of the armrest
		lionZ := frontZ + postW*0.85
		lionY := armTopY + 0.005
		// Sculpted flowing mane ruff
		marmcxAddEllipsoid(b.woodAccent, ax, lionY+0.004, lionZ-0.010, armRailW*0.62, 0.052, 0.044, 8, 12)
		// Cranium & brow ridge
		marmcxAddEllipsoid(b.woodAccent, ax, lionY+0.010, lionZ+0.022, armRailW*0.44, 0.040, 0.042, 8, 12)
		// Muzzle / snout projecting forward
		marmcxAddEllipsoid(b.woodAccent, ax, lionY-0.004, lionZ+0.054, armRailW*0.28, 0.024, 0.026, 6, 10)
		// Rounded ears on top of mane
		marmcxAddSphere(b.woodAccent, ax-armRailW*0.28, lionY+0.044, lionZ+0.012, 0.014, 6, 8)
		marmcxAddSphere(b.woodAccent, ax+armRailW*0.28, lionY+0.044, lionZ+0.012, 0.014, 6, 8)
		// Hammered brass eyes & mouth ring
		marmcxAddSphere(b.metal, ax-armRailW*0.18, lionY+0.020, lionZ+0.056, 0.006, 6, 8)
		marmcxAddSphere(b.metal, ax+armRailW*0.18, lionY+0.020, lionZ+0.056, 0.006, 6, 8)
		marmcxAddCylinderZ(b.metal, ax, lionY-0.026, lionZ+0.056, lionZ+0.068, 0.016, 0.016, 10, false)
	}

	// 5. Tall Gothic carved oak backrest with arched crest rail & brass-studded crimson velvet panel
	backBotY := seatDeckY + cushionH*0.55
	backTopY := backStileTopY - 0.02
	backW := 2.0*legX - postW*0.70
	// Solid carved oak backing panel + top & bottom cross rails
	marmcxAddBox(b.wood, -legX+postW*0.35, backBotY, backZ-postW*0.34, legX-postW*0.35, backTopY, backZ+postW*0.16)
	marmcxAddBox(b.woodAccent, -legX+postW*0.25, backTopY-0.08, backZ-postW*0.42, legX-postW*0.25, backTopY+0.03, backZ+postW*0.34)
	// Arched Gothic crest crown relief between the two rear spires
	marmcxAddEllipsoid(b.woodAccent, 0, backTopY+0.02, backZ, backW*0.42, H*0.075, postW*0.38, 8, 14)
	// Central carved heraldic diamond boss on the crest
	marmcxAddRotatedBox(b.metal, 0, backTopY+0.03, backZ+postW*0.32, 0.048, 0.048, 0.016, 0, 0, math.Pi*0.25)

	// Upholstered crimson-velvet tufted backrest panel framed inside the oak stiles
	panelW := backW * 0.86
	panelH := (backTopY - backBotY) * 0.82
	panelCY := backBotY + (backTopY-backBotY)*0.48
	marmcxAddTuftedPanel(b.upholstery, b.metal, 0, panelCY, backZ+postW*0.22, panelW, panelH, 0.062, -0.04, 3, 3, studR*1.15)

	// Perimeter hammered brass studs framing the velvet back panel
	for i := 0; i < 9; i++ {
		t := float64(i) / 8.0
		sx := -panelW*0.47 + t*panelW*0.94
		marmcxAddSphere(b.metal, sx, panelCY+panelH*0.47, backZ+postW*0.26, studR, 6, 8)
		marmcxAddSphere(b.metal, sx, panelCY-panelH*0.47, backZ+postW*0.26, studR, 6, 8)
	}
	for i := 1; i < 8; i++ {
		t := float64(i) / 8.0
		sy := panelCY - panelH*0.47 + t*panelH*0.94
		marmcxAddSphere(b.metal, -panelW*0.47, sy, backZ+postW*0.26, studR, 6, 8)
		marmcxAddSphere(b.metal, panelW*0.47, sy, backZ+postW*0.26, studR, 6, 8)
	}

	// 6. Optional matching carved-oak & crimson-velvet medieval footstool (-ottoman=true)
	if opts.Ottoman {
		ottW := W * 0.64
		ottD := D * 0.48
		ottDeckY := seatDeckY * 0.72
		ottGap := D * 0.26
		ottCZ := halfD + ottGap + ottD*0.5
		olx := ottW*0.5 - postW*0.55
		olz := ottD*0.5 - postW*0.55

		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				addTurnedPost(sx*olx, ottCZ+sz*olz, 0, ottDeckY)
				// Wrought-iron corner straps
				marmcxAddBox(b.darkMetal, sx*olx-postW*0.50, ottDeckY-0.06, ottCZ+sz*olz-postW*0.50, sx*olx+postW*0.50, ottDeckY-0.01, ottCZ+sz*olz+postW*0.50)
			}
		}
		// Oak apron & perimeter stretchers
		marmcxAddBox(b.wood, -olx, ottDeckY*0.36, ottCZ-olz-0.018, olx, ottDeckY*0.36+0.036, ottCZ-olz+0.018)
		marmcxAddBox(b.wood, -olx, ottDeckY*0.36, ottCZ+olz-0.018, olx, ottDeckY*0.36+0.036, ottCZ+olz+0.018)
		marmcxAddBox(b.wood, -olx-0.018, ottDeckY*0.36, ottCZ-olz, -olx+0.018, ottDeckY*0.36+0.036, ottCZ+olz)
		marmcxAddBox(b.wood, olx-0.018, ottDeckY*0.36, ottCZ-olz, olx+0.018, ottDeckY*0.36+0.036, ottCZ+olz)
		marmcxAddBox(b.wood, -ottW*0.48, ottDeckY-0.065, ottCZ-ottD*0.48, ottW*0.48, ottDeckY, ottCZ+ottD*0.48)
		marmcxAddBox(b.underlining, -ottW*0.42, ottDeckY-0.055, ottCZ-ottD*0.42, ottW*0.42, ottDeckY-0.02, ottCZ+ottD*0.42)

		// Crimson-velvet footstool cushion with braided gold cord & hammered brass studs
		ottCushH := cushionH * 0.88
		marmcxAddCushion(b.upholstery, 0, ottDeckY+ottCushH*0.50, ottCZ, ottW*0.96, ottCushH, ottD*0.96, 0, ottCushH*0.18, 10, 18)
		marmcxAddCylinderX(b.accent, ottDeckY+ottCushH*0.18, ottCZ+ottD*0.47, -ottW*0.45, ottW*0.45, 0.008, 8, true)
		marmcxAddCylinderX(b.accent, ottDeckY+ottCushH*0.18, ottCZ-ottD*0.47, -ottW*0.45, ottW*0.45, 0.008, 8, true)
		for i := 0; i < 9; i++ {
			t := float64(i) / 8.0
			sx := -ottW*0.43 + t*ottW*0.86
			marmcxAddSphere(b.metal, sx, ottDeckY-0.012, ottCZ+ottD*0.485, studR*0.85, 6, 8)
			marmcxAddSphere(b.metal, sx, ottDeckY-0.012, ottCZ-ottD*0.485, studR*0.85, 6, 8)
		}
	}
}

// ============================================================================
// GLB Export & Atomic Write
// ============================================================================

func marmcxCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func marmcxWriteGLB(outPath string, opts marmcxOptions) (marmcxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return marmcxReport{}, errors.New("gen mesh armchair: output path is required")
	}
	built, rep, err := marmcxBuildScene(opts)
	if err != nil {
		return marmcxReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return marmcxReport{}, fmt.Errorf("gen mesh armchair: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return marmcxReport{}, fmt.Errorf("gen mesh armchair: mkdir: %w", err)
	}
	if err := marmcxWriteFileAtomic(outPath, glbBytes); err != nil {
		return marmcxReport{}, fmt.Errorf("gen mesh armchair: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func marmcxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mesharmchair-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}
