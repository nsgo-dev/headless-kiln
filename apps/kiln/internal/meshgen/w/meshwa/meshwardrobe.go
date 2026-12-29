package meshwa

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
	mwdrbStyleArmoire   = "armoire"
	mwdrbStyleVictorian = "victorian"
	mwdrbStyleLocker    = "locker"

	mwdrbDefaultStyle = mwdrbStyleArmoire
	mwdrbDefaultOpen  = 0.25
	mwdrbDefaultSeed  = int64(1)

	mwdrbMinWidth  = 0.4
	mwdrbMaxWidth  = 6.0
	mwdrbMinDepth  = 0.3
	mwdrbMaxDepth  = 4.0
	mwdrbMinHeight = 0.8
	mwdrbMaxHeight = 6.0

	mwdrbCylSegs    = 14
	mwdrbMaxOpenRad = 115.0 * math.Pi / 180.0
)

var MeshwardrobeCommand = &clikit.Command{
	Name:    "meshwardrobe",
	Summary: "Generate procedural antique armoire, Victorian mirrored wardrobe, and tactical gear locker GLBs (armoire, victorian, locker)",
	Define:  mwdrbDefine,
}

type mwdrbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Seed   int64
}

type mwdrbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwdrbResult struct {
	clikit.Result
	mwdrbReport
}

func mwdrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwdrbDefaultStyle, "wardrobe `style`: armoire, victorian, or locker; kiln gen mesh locker is the full version of locker")
	fs.Float64Var(&width, "width", 0, "target overall `width` in meters (0 uses style default; otherwise 0.4..6.0)")
	fs.Float64Var(&depth, "depth", 0, "target overall `depth` in meters (0 uses style default; otherwise 0.3..4.0)")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 uses style default; otherwise 0.8..6.0)")
	fs.Float64Var(&openAmt, "open", mwdrbDefaultOpen, "hinged double-door opening `fraction` (0.0 closed .. 1.0 wide open)")
	fs.Int64Var(&seed, "seed", mwdrbDefaultSeed, "deterministic PRNG `seed` for interior garment and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh wardrobe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh wardrobe needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mwdrbValidStyle(style) {
			return clikit.Usagef("-style must be armoire, victorian, or locker, got %q", style)
		}

		if err := mwdrbValidateDim("width", width, mwdrbMinWidth, mwdrbMaxWidth); err != nil {
			return err
		}
		if err := mwdrbValidateDim("depth", depth, mwdrbMinDepth, mwdrbMaxDepth); err != nil {
			return err
		}
		if err := mwdrbValidateDim("height", height, mwdrbMinHeight, mwdrbMaxHeight); err != nil {
			return err
		}

		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < 0.0 || openAmt > 1.0 {
			return clikit.Usagef("-open must be in [0.0, 1.0], got %v", openAmt)
		}

		opts := mwdrbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Seed:   seed,
		}

		rep, err := mwdrbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwdrbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshwardrobe"},
			mwdrbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwdrbValidStyle(s string) bool {
	switch s {
	case mwdrbStyleArmoire, mwdrbStyleVictorian, mwdrbStyleLocker:
		return true
	default:
		return false
	}
}

func mwdrbValidateDim(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v != 0 && (v < lo || v > hi) {
		return clikit.Usagef("-%s must be 0 or in [%.1f, %.1f], got %v", name, lo, hi, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mwdrbRNG struct {
	state uint64
}

func mwdrbNewRNG(seed int64) *mwdrbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwdrbRNG{state: s}
}

func (r *mwdrbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwdrbRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mwdrbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// PBR Material Palette
// -----------------------------------------------------------------------------

type mwdrbMatSpec struct {
	color     [3]float32
	alpha     float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mwdrbPalette struct {
	body             mwdrbMatSpec
	trim             mwdrbMatSpec
	interior         mwdrbMatSpec
	metalDark        mwdrbMatSpec
	metalBright      mwdrbMatSpec
	mirrorGlass      mwdrbMatSpec
	garmentPrimary   mwdrbMatSpec
	garmentSecondary mwdrbMatSpec
	accent           mwdrbMatSpec
}

func mwdrbMakePalette(style string) mwdrbPalette {
	switch style {
	case mwdrbStyleVictorian:
		return mwdrbPalette{
			body: mwdrbMatSpec{
				color: [3]float32{0.31, 0.11, 0.08}, alpha: 1.0, roughness: 0.28, metallic: 0.0,
			},
			trim: mwdrbMatSpec{
				color: [3]float32{0.21, 0.07, 0.05}, alpha: 1.0, roughness: 0.24, metallic: 0.0,
			},
			interior: mwdrbMatSpec{
				color: [3]float32{0.44, 0.26, 0.16}, alpha: 1.0, roughness: 0.52, metallic: 0.0,
			},
			metalDark: mwdrbMatSpec{
				color: [3]float32{0.24, 0.19, 0.14}, alpha: 1.0, roughness: 0.36, metallic: 0.85,
			},
			metalBright: mwdrbMatSpec{
				color: [3]float32{0.83, 0.66, 0.28}, alpha: 1.0, roughness: 0.20, metallic: 0.94,
			},
			mirrorGlass: mwdrbMatSpec{
				color: [3]float32{0.84, 0.88, 0.90}, alpha: 1.0, roughness: 0.04, metallic: 0.94,
			},
			garmentPrimary: mwdrbMatSpec{
				color: [3]float32{0.28, 0.09, 0.14}, alpha: 1.0, roughness: 0.82, metallic: 0.0,
			},
			garmentSecondary: mwdrbMatSpec{
				color: [3]float32{0.14, 0.17, 0.25}, alpha: 1.0, roughness: 0.85, metallic: 0.0,
			},
			accent: mwdrbMatSpec{
				color: [3]float32{0.85, 0.79, 0.68}, alpha: 1.0, roughness: 0.78, metallic: 0.0,
			},
		}
	case mwdrbStyleLocker:
		return mwdrbPalette{
			body: mwdrbMatSpec{
				color: [3]float32{0.21, 0.24, 0.27}, alpha: 1.0, roughness: 0.44, metallic: 0.78,
			},
			trim: mwdrbMatSpec{
				color: [3]float32{0.13, 0.15, 0.17}, alpha: 1.0, roughness: 0.50, metallic: 0.82,
			},
			interior: mwdrbMatSpec{
				color: [3]float32{0.16, 0.18, 0.20}, alpha: 1.0, roughness: 0.58, metallic: 0.64,
			},
			metalDark: mwdrbMatSpec{
				color: [3]float32{0.11, 0.12, 0.13}, alpha: 1.0, roughness: 0.38, metallic: 0.88,
			},
			metalBright: mwdrbMatSpec{
				color: [3]float32{0.74, 0.77, 0.80}, alpha: 1.0, roughness: 0.22, metallic: 0.95,
			},
			mirrorGlass: mwdrbMatSpec{
				color: [3]float32{0.82, 0.86, 0.88}, alpha: 1.0, roughness: 0.06, metallic: 0.90,
			},
			garmentPrimary: mwdrbMatSpec{
				color: [3]float32{0.22, 0.27, 0.18}, alpha: 1.0, roughness: 0.88, metallic: 0.0,
			},
			garmentSecondary: mwdrbMatSpec{
				color: [3]float32{0.20, 0.21, 0.23}, alpha: 1.0, roughness: 0.86, metallic: 0.0,
			},
			accent: mwdrbMatSpec{
				color: [3]float32{0.78, 0.56, 0.16}, alpha: 1.0, roughness: 0.42, metallic: 0.18,
			},
		}
	default: // armoire
		return mwdrbPalette{
			body: mwdrbMatSpec{
				color: [3]float32{0.44, 0.28, 0.16}, alpha: 1.0, roughness: 0.62, metallic: 0.0,
			},
			trim: mwdrbMatSpec{
				color: [3]float32{0.30, 0.18, 0.10}, alpha: 1.0, roughness: 0.56, metallic: 0.0,
			},
			interior: mwdrbMatSpec{
				color: [3]float32{0.54, 0.36, 0.22}, alpha: 1.0, roughness: 0.68, metallic: 0.0,
			},
			metalDark: mwdrbMatSpec{
				color: [3]float32{0.14, 0.14, 0.15}, alpha: 1.0, roughness: 0.52, metallic: 0.86,
			},
			metalBright: mwdrbMatSpec{
				color: [3]float32{0.72, 0.56, 0.24}, alpha: 1.0, roughness: 0.30, metallic: 0.90,
			},
			mirrorGlass: mwdrbMatSpec{
				color: [3]float32{0.82, 0.86, 0.88}, alpha: 1.0, roughness: 0.05, metallic: 0.92,
			},
			garmentPrimary: mwdrbMatSpec{
				color: [3]float32{0.34, 0.16, 0.13}, alpha: 1.0, roughness: 0.90, metallic: 0.0,
			},
			garmentSecondary: mwdrbMatSpec{
				color: [3]float32{0.18, 0.25, 0.20}, alpha: 1.0, roughness: 0.88, metallic: 0.0,
			},
			accent: mwdrbMatSpec{
				color: [3]float32{0.80, 0.74, 0.63}, alpha: 1.0, roughness: 0.84, metallic: 0.0,
			},
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder
// -----------------------------------------------------------------------------

type mwdrbMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwdrbParts struct {
	body             *mwdrbMesh
	trim             *mwdrbMesh
	interior         *mwdrbMesh
	metalDark        *mwdrbMesh
	metalBright      *mwdrbMesh
	mirrorGlass      *mwdrbMesh
	garmentPrimary   *mwdrbMesh
	garmentSecondary *mwdrbMesh
	accent           *mwdrbMesh
}

func mwdrbNewParts() *mwdrbParts {
	return &mwdrbParts{
		body:             &mwdrbMesh{},
		trim:             &mwdrbMesh{},
		interior:         &mwdrbMesh{},
		metalDark:        &mwdrbMesh{},
		metalBright:      &mwdrbMesh{},
		mirrorGlass:      &mwdrbMesh{},
		garmentPrimary:   &mwdrbMesh{},
		garmentSecondary: &mwdrbMesh{},
		accent:           &mwdrbMesh{},
	}
}

func (m *mwdrbMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	for i := 0; i < 4; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mwdrbMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [3][3]float64{p0, p1, p2}
	uvs := [3][2]float64{uv0, uv1, uv2}
	for i := 0; i < 3; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mwdrbMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	uv00 := [2]float64{0, 0}
	uv10 := [2]float64{1, 0}
	uv11 := [2]float64{1, 1}
	uv01 := [2]float64{0, 1}

	// +X
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, uv00, uv10, uv11, uv01)
	// -X
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// +Y
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// -Y
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, uv00, uv10, uv11, uv01)
	// +Z
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, uv00, uv10, uv11, uv01)
	// -Z
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, uv00, uv10, uv11, uv01)
}

func mwdrbRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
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
	return [3]float64{x, y, z}
}

func (m *mwdrbMesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		r := mwdrbRotEuler([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}
	uv00 := [2]float64{0, 0}
	uv10 := [2]float64{1, 0}
	uv11 := [2]float64{1, 1}
	uv01 := [2]float64{0, 1}

	// +X
	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), uv00, uv10, uv11, uv01)
	// -X
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), uv00, uv10, uv11, uv01)
	// +Y
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), uv00, uv10, uv11, uv01)
	// -Y
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), uv00, uv10, uv11, uv01)
	// +Z
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), uv00, uv10, uv11, uv01)
	// -Z
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), uv00, uv10, uv11, uv01)
}

func (m *mwdrbMesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-8 || (r0 <= 0 && r1 <= 0) {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	ref := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux := ref[1]*az - ref[2]*ay
	uy := ref[2]*ax - ref[0]*az
	uz := ref[0]*ay - ref[1]*ax
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen

	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ringPt := func(center [3]float64, rad, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			center[0] + rad*(c*ux+s*vx),
			center[1] + rad*(c*uy+s*vy),
			center[2] + rad*(c*uz+s*vz),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		b0 := ringPt(p0, r0, a0)
		b1 := ringPt(p0, r0, a1)
		t1 := ringPt(p1, r1, a1)
		t0 := ringPt(p1, r1, a0)

		if r0 > 1e-8 && r1 > 1e-8 {
			m.addQuad(b0, b1, t1, t0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		} else if r0 > 1e-8 {
			m.addTri(b0, b1, p1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{0.5 * (u0 + u1), 1})
		} else if r1 > 1e-8 {
			m.addTri(p0, t1, t0, [2]float64{0.5 * (u0 + u1), 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		}

		if cap0 && r0 > 1e-8 {
			m.addTri(p0, b1, b0, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
		if cap1 && r1 > 1e-8 {
			m.addTri(p1, t0, t1, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
}

func (m *mwdrbMesh) addCylinderY(cx, y0, y1, cz, rBottom, rTop float64, segs int, capBottom, capTop bool) {
	m.addCylinderAxis([3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, rBottom, rTop, segs, capBottom, capTop)
}

func (m *mwdrbMesh) addLatheY(cx, yBase, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for i := 0; i < len(profile)-1; i++ {
		r0, y0 := profile[i][0], yBase+profile[i][1]
		r1, y1 := profile[i+1][0], yBase+profile[i+1][1]
		v0 := float64(i) / float64(len(profile)-1)
		v1 := float64(i+1) / float64(len(profile)-1)
		for s := 0; s < segs; s++ {
			a0 := 2 * math.Pi * float64(s) / float64(segs)
			a1 := 2 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00 := [3]float64{cx + r0*math.Cos(a0), y0, cz - r0*math.Sin(a0)}
			p01 := [3]float64{cx + r0*math.Cos(a1), y0, cz - r0*math.Sin(a1)}
			p11 := [3]float64{cx + r1*math.Cos(a1), y1, cz - r1*math.Sin(a1)}
			p10 := [3]float64{cx + r1*math.Cos(a0), y1, cz - r1*math.Sin(a0)}

			if r0 <= 1e-8 && r1 > 1e-8 {
				m.addTri(p00, p11, p10, [2]float64{0.5 * (u0 + u1), v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if r1 <= 1e-8 && r0 > 1e-8 {
				m.addTri(p00, p01, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{0.5 * (u0 + u1), v1})
			} else if r0 > 1e-8 && r1 > 1e-8 {
				m.addQuad(p00, p01, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (m *mwdrbMesh) addDomeY(cx, yBase, cz, rx, ry, rz float64, segsU, segsV int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || segsU < 3 || segsV < 2 {
		return
	}
	pt := func(theta, phi float64) [3]float64 {
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		return [3]float64{
			cx + rx*ct*cp,
			yBase + ry*st,
			cz - rz*ct*sp,
		}
	}
	for iv := 0; iv < segsV; iv++ {
		t0 := (math.Pi * 0.5) * float64(iv) / float64(segsV)
		t1 := (math.Pi * 0.5) * float64(iv+1) / float64(segsV)
		v0 := float64(iv) / float64(segsV)
		v1 := float64(iv+1) / float64(segsV)
		for iu := 0; iu < segsU; iu++ {
			p0 := 2 * math.Pi * float64(iu) / float64(segsU)
			p1 := 2 * math.Pi * float64(iu+1) / float64(segsU)
			u0 := float64(iu) / float64(segsU)
			u1 := float64(iu+1) / float64(segsU)

			a := pt(t0, p0)
			b := pt(t0, p1)
			c := pt(t1, p1)
			d := pt(t1, p0)
			if iv == segsV-1 {
				m.addTri(a, b, c, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{0.5 * (u0 + u1), v1})
			} else {
				m.addQuad(a, b, c, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
	// Close bottom disc of dome.
	center := [3]float64{cx, yBase, cz}
	for iu := 0; iu < segsU; iu++ {
		p0 := 2 * math.Pi * float64(iu) / float64(segsU)
		p1 := 2 * math.Pi * float64(iu+1) / float64(segsU)
		a := pt(0, p0)
		b := pt(0, p1)
		m.addTri(center, b, a, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(p1), 0.5 + 0.5*math.Sin(p1)}, [2]float64{0.5 + 0.5*math.Cos(p0), 0.5 + 0.5*math.Sin(p0)})
	}
}

// -----------------------------------------------------------------------------
// Hinged Door Rigid Frame Helper
// -----------------------------------------------------------------------------

type mwdrbDoorFrame struct {
	px, pz float64
	cosY   float64
	sinY   float64
}

func mwdrbNewDoorFrame(px, pz, ry float64) mwdrbDoorFrame {
	return mwdrbDoorFrame{
		px:   px,
		pz:   pz,
		cosY: math.Cos(ry),
		sinY: math.Sin(ry),
	}
}

func (f mwdrbDoorFrame) pt(lx, ly, lz float64) [3]float64 {
	return [3]float64{
		f.px + lx*f.cosY + lz*f.sinY,
		ly,
		f.pz - lx*f.sinY + lz*f.cosY,
	}
}

func (f mwdrbDoorFrame) addBox(m *mwdrbMesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(dx, dy, dz float64) [3]float64 {
		return f.pt(cx+dx, cy+dy, cz+dz)
	}
	uv00 := [2]float64{0, 0}
	uv10 := [2]float64{1, 0}
	uv11 := [2]float64{1, 1}
	uv01 := [2]float64{0, 1}

	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), uv00, uv10, uv11, uv01)
}

func (f mwdrbDoorFrame) addTiltedBoxX(m *mwdrbMesh, cx, cy, cz, sx, sy, sz, rx float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(rx), math.Sin(rx)
	xf := func(dx, dy, dz float64) [3]float64 {
		ry := dy*c - dz*s
		rz := dy*s + dz*c
		return f.pt(cx+dx, cy+ry, cz+rz)
	}
	uv00 := [2]float64{0, 0}
	uv10 := [2]float64{1, 0}
	uv11 := [2]float64{1, 1}
	uv01 := [2]float64{0, 1}

	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), uv00, uv10, uv11, uv01)
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), uv00, uv10, uv11, uv01)
}

func (f mwdrbDoorFrame) addCylinderAxis(m *mwdrbMesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	w0 := f.pt(p0[0], p0[1], p0[2])
	w1 := f.pt(p1[0], p1[1], p1[2])
	m.addCylinderAxis(w0, w1, r0, r1, segs, cap0, cap1)
}

func (f mwdrbDoorFrame) addArchReliefZ(m *mwdrbMesh, cx, ySpring, cz, innerR, outerR, depth float64, segs int) {
	if segs < 4 || outerR <= innerR || depth <= 0 {
		return
	}
	z0 := cz - depth*0.5
	z1 := cz + depth*0.5
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		in0 := [2]float64{cx + innerR*math.Cos(a0), ySpring + innerR*math.Sin(a0)}
		in1 := [2]float64{cx + innerR*math.Cos(a1), ySpring + innerR*math.Sin(a1)}
		out0 := [2]float64{cx + outerR*math.Cos(a0), ySpring + outerR*math.Sin(a0)}
		out1 := [2]float64{cx + outerR*math.Cos(a1), ySpring + outerR*math.Sin(a1)}

		fIn0, fIn1 := f.pt(in0[0], in0[1], z1), f.pt(in1[0], in1[1], z1)
		fOut0, fOut1 := f.pt(out0[0], out0[1], z1), f.pt(out1[0], out1[1], z1)
		bIn0, bIn1 := f.pt(in0[0], in0[1], z0), f.pt(in1[0], in1[1], z0)
		bOut0, bOut1 := f.pt(out0[0], out0[1], z0), f.pt(out1[0], out1[1], z0)

		// Front (+Z) face
		m.addQuad(fIn0, fOut0, fOut1, fIn1, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Back (-Z) face
		m.addQuad(bOut0, bIn0, bIn1, bOut1, [2]float64{u0, 1}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
		// Outer rim
		m.addQuad(fOut0, bOut0, bOut1, fOut1, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Inner soffit
		m.addQuad(bIn0, fIn0, fIn1, bIn1, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
}

// -----------------------------------------------------------------------------
// Shared Cabinet Interior & Garment Builders
// -----------------------------------------------------------------------------

type mwdrbCarcassDims struct {
	w          float64 // main cabinet body width
	d          float64 // main cabinet body depth
	yBase      float64 // bottom of cabinet carcass above feet/plinth
	yDrawerTop float64 // top of lower drawer section / floor of main hanging chamber
	yShelf     float64 // height of upper interior shelf
	yTop       float64 // top of main cabinet carcass below crown cornice
	wallT      float64 // side/top/floor panel thickness
	backT      float64 // back panel thickness
}

func mwdrbAddHollowCarcass(parts *mwdrbParts, dim mwdrbCarcassDims) {
	halfW := dim.w * 0.5
	halfD := dim.d * 0.5
	bodyH := dim.yTop - dim.yBase
	bodyCY := 0.5 * (dim.yBase + dim.yTop)
	innerW := dim.w - 2*dim.wallT
	innerD := dim.d - dim.backT

	// Left & right side walls
	parts.body.addBox(-halfW+dim.wallT*0.5, bodyCY, 0, dim.wallT, bodyH, dim.d)
	parts.body.addBox(halfW-dim.wallT*0.5, bodyCY, 0, dim.wallT, bodyH, dim.d)

	// Exterior back wall + interior back lining
	parts.body.addBox(0, bodyCY, -halfD+dim.backT*0.5, innerW, bodyH, dim.backT)
	parts.interior.addBox(0, 0.5*(dim.yDrawerTop+dim.yTop), -halfD+dim.backT+0.004, innerW-0.008, dim.yTop-dim.yDrawerTop-2*dim.wallT, 0.008)

	// Interior side wall linings
	chamberH := dim.yTop - dim.yDrawerTop - 2*dim.wallT
	chamberCY := 0.5 * (dim.yDrawerTop + dim.yTop)
	parts.interior.addBox(-halfW+dim.wallT+0.004, chamberCY, dim.backT*0.5, 0.008, chamberH, innerD-0.02)
	parts.interior.addBox(halfW-dim.wallT-0.004, chamberCY, dim.backT*0.5, 0.008, chamberH, innerD-0.02)

	// Bottom carcass slab, drawer-bay separator slab, and top roof slab
	parts.body.addBox(0, dim.yBase+dim.wallT*0.5, 0, innerW, dim.wallT, dim.d)
	parts.body.addBox(0, dim.yDrawerTop, 0, innerW, dim.wallT, dim.d)
	parts.body.addBox(0, dim.yTop-dim.wallT*0.5, 0, innerW, dim.wallT, dim.d)

	// Center vertical divider inside lower drawer bay
	drawerBayH := dim.yDrawerTop - dim.yBase - dim.wallT
	if drawerBayH > 0.05 {
		parts.body.addBox(0, 0.5*(dim.yBase+dim.yDrawerTop), 0, dim.wallT*0.8, drawerBayH, dim.d-0.02)
	}

	// Upper interior shelf slab
	shelfT := math.Max(0.020, dim.wallT*0.7)
	parts.interior.addBox(0, dim.yShelf, -halfD+dim.backT+innerD*0.48, innerW-0.016, shelfT, innerD*0.92)
	// Under-shelf support cleats on left & right
	parts.interior.addBox(-halfW+dim.wallT+0.016, dim.yShelf-shelfT*0.9, -halfD+dim.backT+innerD*0.48, 0.018, 0.018, innerD*0.86)
	parts.interior.addBox(halfW-dim.wallT-0.016, dim.yShelf-shelfT*0.9, -halfD+dim.backT+innerD*0.48, 0.018, 0.018, innerD*0.86)
}

func mwdrbAddHangingRod(parts *mwdrbParts, dim mwdrbCarcassDims, rodY float64) {
	innerHalfW := dim.w*0.5 - dim.wallT - 0.008
	rodZ := 0.02
	rodR := 0.014

	// Horizontal hanging rod
	parts.metalBright.addCylinderAxis(
		[3]float64{-innerHalfW, rodY, rodZ},
		[3]float64{innerHalfW, rodY, rodZ},
		rodR, rodR, mwdrbCylSegs, true, true,
	)

	// Wall mounting flanges & brackets
	for _, side := range []float64{-1, 1} {
		fx := side * (innerHalfW - 0.006)
		parts.metalBright.addCylinderAxis(
			[3]float64{fx - side*0.008, rodY, rodZ},
			[3]float64{fx + side*0.006, rodY, rodZ},
			0.028, 0.028, 10, true, true,
		)
	}
}

func mwdrbAddDrapedGarment(parts *mwdrbParts, garmentMesh *mwdrbMesh, cx, rodY, cz, width, length, depth, yaw float64) {
	// Metal coat hanger hook & angled shoulders
	parts.metalBright.addCylinderY(cx, rodY-0.055, rodY+0.020, cz, 0.004, 0.004, 8, true, true)
	parts.metalBright.addCylinderAxis(
		[3]float64{cx, rodY - 0.055, cz},
		[3]float64{cx, rodY - 0.095, cz - depth*0.38},
		0.005, 0.005, 8, true, true,
	)
	parts.metalBright.addCylinderAxis(
		[3]float64{cx, rodY - 0.055, cz},
		[3]float64{cx, rodY - 0.095, cz + depth*0.38},
		0.005, 0.005, 8, true, true,
	)

	// Sculpted garment body: upper shoulders, collar, tapered main drape, pleats, and sleeves
	yTop := rodY - 0.085
	yMid := yTop - length*0.42
	yBot := yTop - length

	// Shoulder yoke
	garmentMesh.addRotBox(cx, yTop-0.045, cz, width*0.86, 0.09, depth*0.92, 0, yaw, 0)
	// Raised collar
	garmentMesh.addRotBox(cx, yTop+0.010, cz, width*0.48, 0.055, depth*0.42, 0, yaw, 0)
	// Main hanging coat torso
	garmentMesh.addRotBox(cx, 0.5*(yTop+yBot)-0.02, cz, width*0.74, length*0.88, depth*0.82, 0, yaw, 0)

	// Vertical draped fabric folds for visual depth
	for _, dz := range []float64{-0.26, 0.0, 0.26} {
		garmentMesh.addRotBox(cx+width*0.32, yMid-length*0.16, cz+dz*depth, width*0.20, length*0.72, depth*0.16, 0, yaw, 0)
		garmentMesh.addRotBox(cx-width*0.32, yMid-length*0.16, cz+dz*depth, width*0.20, length*0.72, depth*0.16, 0, yaw, 0)
	}

	// Front & back hanging sleeves
	sleeveL := length * 0.62
	garmentMesh.addRotBox(cx, yTop-0.06-sleeveL*0.5, cz+depth*0.44, width*0.46, sleeveL, depth*0.24, 0.05, yaw, 0)
	garmentMesh.addRotBox(cx, yTop-0.06-sleeveL*0.5, cz-depth*0.44, width*0.46, sleeveL, depth*0.24, -0.05, yaw, 0)
}

func mwdrbAddTacticalVest(parts *mwdrbParts, cx, rodY, cz, depth float64) {
	// Heavy polymer/steel gear hanger
	parts.metalBright.addCylinderY(cx, rodY-0.05, rodY+0.02, cz, 0.005, 0.005, 8, true, true)
	parts.metalDark.addBox(cx, rodY-0.065, cz, 0.025, 0.022, depth*0.76)

	yShoulder := rodY - 0.095
	vestH := 0.56
	vestCY := yShoulder - vestH*0.5

	// Left & right plate carrier ballistic panels (facing +Z/-Z sides when hung sideways on rod)
	parts.garmentPrimary.addBox(cx-0.048, vestCY, cz, 0.042, vestH, depth*0.64)
	parts.garmentPrimary.addBox(cx+0.048, vestCY, cz, 0.042, vestH, depth*0.64)

	// Padded shoulder straps
	parts.garmentPrimary.addBox(cx, yShoulder-0.025, cz-depth*0.22, 0.135, 0.055, 0.075)
	parts.garmentPrimary.addBox(cx, yShoulder-0.025, cz+depth*0.22, 0.135, 0.055, 0.075)

	// Side cummerbund straps
	parts.garmentSecondary.addBox(cx, vestCY-0.12, cz+depth*0.33, 0.125, 0.14, 0.026)
	parts.garmentSecondary.addBox(cx, vestCY-0.12, cz-depth*0.33, 0.125, 0.14, 0.026)

	// 3 front magazine pouches mounted on carrier
	for _, dz := range []float64{-0.095, 0.0, 0.095} {
		parts.garmentSecondary.addBox(cx+0.082, vestCY-0.10, cz+dz, 0.036, 0.16, 0.068)
		parts.metalDark.addBox(cx+0.102, vestCY-0.04, cz+dz, 0.008, 0.025, 0.048)
	}
	// Chest morale patch / ID strip
	parts.accent.addBox(cx+0.072, vestCY+0.14, cz, 0.012, 0.055, 0.13)
}

func mwdrbAddFoldedLinenStack(parts *mwdrbParts, cx, yBase, cz, w, d float64, layers int, rng *mwdrbRNG) {
	y := yBase
	for i := 0; i < layers; i++ {
		h := 0.042 + rng.rangeF(-0.004, 0.006)
		lw := w * (1.0 - float64(i)*0.04)
		ld := d * (1.0 - float64(i)*0.03)
		yaw := rng.rangeF(-0.06, 0.06)
		target := parts.accent
		if i%2 == 1 {
			target = parts.garmentSecondary
		}
		target.addRotBox(cx+rng.rangeF(-0.008, 0.008), y+h*0.5, cz+rng.rangeF(-0.008, 0.008), lw, h, ld, 0, yaw, 0)
		y += h + 0.002
	}
}

func mwdrbAddTacticalHelmet(parts *mwdrbParts, cx, yBase, cz float64) {
	// Combat helmet shell dome
	parts.garmentPrimary.addDomeY(cx, yBase+0.035, cz, 0.118, 0.128, 0.138, 14, 7)
	// Flared lower rim / ear guard band
	parts.garmentPrimary.addCylinderY(cx, yBase, yBase+0.042, cz, 0.124, 0.118, 14, true, false)
	// Front NVG shroud mount plate
	parts.metalDark.addBox(cx, yBase+0.095, cz+0.124, 0.048, 0.054, 0.022)
	// Side accessory rails
	parts.metalDark.addBox(cx-0.118, yBase+0.058, cz+0.01, 0.016, 0.028, 0.11)
	parts.metalDark.addBox(cx+0.118, yBase+0.058, cz+0.01, 0.016, 0.028, 0.11)
	// Tactical strobe / ID marker on top
	parts.accent.addBox(cx, yBase+0.158, cz-0.02, 0.036, 0.018, 0.046)
}

func mwdrbAddLowerDrawers(parts *mwdrbParts, dim mwdrbCarcassDims, style string) {
	halfD := dim.d * 0.5
	innerW := dim.w - 2*dim.wallT
	bayH := dim.yDrawerTop - dim.yBase - dim.wallT
	if bayH < 0.08 {
		return
	}
	drawerCY := 0.5 * (dim.yBase + dim.wallT + dim.yDrawerTop - dim.wallT*0.5)
	faceZ := halfD - 0.004

	// Two side-by-side drawers
	gap := 0.018
	dw := (innerW - 3*gap) * 0.5
	dh := bayH - 0.026
	for _, side := range []float64{-1, 1} {
		dx := side * (dw*0.5 + gap*0.5)
		// Main drawer front face
		parts.body.addBox(dx, drawerCY, faceZ, dw, dh, 0.028)
		// Perimeter bevel/trim frame on drawer front
		frameT := 0.018
		parts.trim.addBox(dx, drawerCY+dh*0.5-frameT*0.5, faceZ+0.015, dw-0.012, frameT, 0.010)
		parts.trim.addBox(dx, drawerCY-dh*0.5+frameT*0.5, faceZ+0.015, dw-0.012, frameT, 0.010)
		parts.trim.addBox(dx-dw*0.5+frameT*0.5, drawerCY, faceZ+0.015, frameT, dh-0.012, 0.010)
		parts.trim.addBox(dx+dw*0.5-frameT*0.5, drawerCY, faceZ+0.015, frameT, dh-0.012, 0.010)

		switch style {
		case mwdrbStyleLocker:
			// Recessed steel bar pull & ID label frame
			parts.metalBright.addBox(dx, drawerCY+0.01, faceZ+0.028, dw*0.42, 0.016, 0.020)
			parts.metalDark.addBox(dx-dw*0.21+0.012, drawerCY+0.01, faceZ+0.020, 0.016, 0.020, 0.018)
			parts.metalDark.addBox(dx+dw*0.21-0.012, drawerCY+0.01, faceZ+0.020, 0.016, 0.020, 0.018)
			parts.accent.addBox(dx, drawerCY-dh*0.24, faceZ+0.018, dw*0.30, 0.032, 0.008)
		case mwdrbStyleVictorian:
			// Ornate Victorian brass backplate & scalloped drop pull
			parts.metalBright.addBox(dx, drawerCY, faceZ+0.018, dw*0.34, 0.036, 0.008)
			parts.metalBright.addCylinderAxis(
				[3]float64{dx - 0.055, drawerCY, faceZ + 0.020},
				[3]float64{dx - 0.055, drawerCY, faceZ + 0.042},
				0.008, 0.008, 10, true, true,
			)
			parts.metalBright.addCylinderAxis(
				[3]float64{dx + 0.055, drawerCY, faceZ + 0.020},
				[3]float64{dx + 0.055, drawerCY, faceZ + 0.042},
				0.008, 0.008, 10, true, true,
			)
			parts.metalBright.addCylinderAxis(
				[3]float64{dx - 0.055, drawerCY - 0.018, faceZ + 0.040},
				[3]float64{dx + 0.055, drawerCY - 0.018, faceZ + 0.040},
				0.007, 0.007, 10, true, true,
			)
		default: // armoire
			// Brass keyhole escutcheon + bail ring pull
			parts.metalBright.addBox(dx, drawerCY, faceZ+0.018, 0.046, 0.062, 0.008)
			parts.metalBright.addCylinderAxis(
				[3]float64{dx, drawerCY - 0.006, faceZ + 0.020},
				[3]float64{dx, drawerCY - 0.006, faceZ + 0.044},
				0.010, 0.012, 10, true, true,
			)
			parts.metalDark.addBox(dx, drawerCY+0.012, faceZ+0.023, 0.007, 0.018, 0.004)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 1: Antique Carved French Oak Armoire
// -----------------------------------------------------------------------------

func mwdrbBuildArmoire(parts *mwdrbParts, opts mwdrbOptions, rng *mwdrbRNG) {
	dim := mwdrbCarcassDims{
		w:          1.28,
		d:          0.62,
		yBase:      0.14,
		yDrawerTop: 0.44,
		yShelf:     1.68,
		yTop:       2.06,
		wallT:      0.042,
		backT:      0.026,
	}

	// Grounded curved bracket feet & stepped plinth base
	footH := 0.10
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (dim.w*0.5 - 0.055)
			fz := sz * (dim.d*0.5 - 0.055)
			parts.trim.addBox(fx, footH*0.5, fz, 0.11, footH, 0.11)
			parts.body.addBox(fx-sx*0.025, footH*0.65, fz-sz*0.025, 0.08, footH*0.70, 0.08)
		}
	}
	// Stepped oak plinth apron
	parts.trim.addBox(0, dim.yBase-0.020, 0, dim.w+0.055, 0.040, dim.d+0.055)
	parts.body.addBox(0, dim.yBase-0.052, 0, dim.w+0.022, 0.028, dim.d+0.022)
	// Scalloped front skirt apron
	parts.trim.addBox(0, 0.072, dim.d*0.5-0.022, dim.w-0.22, 0.032, 0.028)

	// Hollow cabinet carcass & lower drawers
	mwdrbAddHollowCarcass(parts, dim)
	mwdrbAddLowerDrawers(parts, dim, mwdrbStyleArmoire)

	// Stepped French crown cornice with central carved oak medallion
	parts.trim.addBox(0, dim.yTop+0.024, 0.010, dim.w+0.055, 0.048, dim.d+0.055)
	parts.body.addBox(0, dim.yTop+0.068, 0.018, dim.w+0.115, 0.042, dim.d+0.105)
	parts.trim.addBox(0, dim.yTop+0.106, 0.024, dim.w+0.165, 0.036, dim.d+0.145)
	// Central carved frieze rosette
	parts.trim.addCylinderAxis(
		[3]float64{0, dim.yTop + 0.048, dim.d*0.5 + 0.030},
		[3]float64{0, dim.yTop + 0.048, dim.d*0.5 + 0.056},
		0.058, 0.042, 12, true, true,
	)
	parts.body.addCylinderAxis(
		[3]float64{0, dim.yTop + 0.048, dim.d*0.5 + 0.055},
		[3]float64{0, dim.yTop + 0.048, dim.d*0.5 + 0.068},
		0.026, 0.014, 10, true, true,
	)

	// Interior hanging rod, draped woolen coats, and folded shelf linens
	rodY := dim.yShelf - 0.095
	mwdrbAddHangingRod(parts, dim, rodY)
	coatPositions := []float64{-0.36, -0.14, 0.12, 0.34}
	for i, cx := range coatPositions {
		mesh := parts.garmentPrimary
		if i%2 == 1 {
			mesh = parts.garmentSecondary
		}
		mwdrbAddDrapedGarment(
			parts,
			mesh,
			cx+rng.rangeF(-0.02, 0.02),
			rodY,
			0.02+rng.rangeF(-0.015, 0.015),
			0.11+rng.rangeF(-0.01, 0.015),
			0.82+rng.rangeF(-0.08, 0.08),
			0.36+rng.rangeF(-0.03, 0.03),
			rng.rangeF(-0.08, 0.08),
		)
	}
	mwdrbAddFoldedLinenStack(parts, -0.32, dim.yShelf+0.016, 0.02, 0.34, 0.34, 4, rng)
	mwdrbAddFoldedLinenStack(parts, 0.28, dim.yShelf+0.016, 0.01, 0.30, 0.32, 3, rng)

	// Twin hinged French oak doors with arched relief panels, forged iron strap hinges & brass keyhole escutcheons
	doorY0 := dim.yDrawerTop + dim.wallT*0.5 + 0.008
	doorY1 := dim.yTop - dim.wallT*0.5 - 0.008
	doorH := doorY1 - doorY0
	doorCY := 0.5 * (doorY0 + doorY1)
	doorGap := 0.010
	doorW := (dim.w - 2*dim.wallT - doorGap) * 0.5
	doorT := 0.036
	openRad := opts.Open * mwdrbMaxOpenRad
	zPivot := dim.d * 0.5

	for _, isRight := range []bool{false, true} {
		sign := -1.0
		ry := -openRad
		if isRight {
			sign = 1.0
			ry = openRad
		}
		pivotX := sign * (dim.w*0.5 - dim.wallT)
		df := mwdrbNewDoorFrame(pivotX, zPivot, ry)

		// Local X runs from 0 (hinge) toward center (-sign * doorW)
		lxMid := -sign * doorW * 0.5
		stileW := 0.082
		railH := 0.095

		// Recessed door center panel
		df.addBox(parts.body, lxMid, doorCY, doorT*0.42, doorW-stileW*1.6, doorH-railH*1.6, doorT*0.52)
		// Outer stiles & rails
		df.addBox(parts.body, -sign*stileW*0.5, doorCY, doorT*0.5, stileW, doorH, doorT)
		df.addBox(parts.body, -sign*(doorW-stileW*0.5), doorCY, doorT*0.5, stileW, doorH, doorT)
		df.addBox(parts.body, lxMid, doorY1-railH*0.5, doorT*0.5, doorW-2*stileW, railH, doorT)
		df.addBox(parts.body, lxMid, doorY0+railH*0.5, doorT*0.5, doorW-2*stileW, railH, doorT)
		// Middle horizontal mullion rail
		midRailY := doorY0 + doorH*0.36
		df.addBox(parts.body, lxMid, midRailY, doorT*0.5, doorW-2*stileW, 0.068, doorT)

		// Carved arched relief panel in upper half of door
		archInnerR := (doorW - 2*stileW) * 0.36
		archOuterR := archInnerR + 0.036
		ySpring := doorY1 - railH - archOuterR - 0.055
		df.addArchReliefZ(parts.trim, lxMid, ySpring, doorT*0.86, archInnerR, archOuterR, 0.022, 12)
		// Vertical molded jamb ribs below arch springline
		jambH := ySpring - (midRailY + 0.045)
		if jambH > 0.04 {
			df.addBox(parts.trim, lxMid-(archInnerR+0.018), midRailY+0.045+jambH*0.5, doorT*0.86, 0.036, jambH, 0.022)
			df.addBox(parts.trim, lxMid+(archInnerR+0.018), midRailY+0.045+jambH*0.5, doorT*0.86, 0.036, jambH, 0.022)
		}
		// Lower recessed panel molding frame
		lowPanelH := (midRailY - 0.045) - (doorY0 + railH + 0.02)
		if lowPanelH > 0.08 {
			lowCY := 0.5 * ((midRailY - 0.045) + (doorY0 + railH + 0.02))
			df.addBox(parts.trim, lxMid, lowCY, doorT*0.82, doorW-2*stileW-0.06, lowPanelH-0.04, 0.016)
		}

		// 3 forged wrought-iron strap hinges with barrel knuckles & spear tips
		for _, frac := range []float64{0.14, 0.50, 0.86} {
			hy := doorY0 + doorH*frac
			// Barrel hinge knuckle at pivot
			df.addCylinderAxis(parts.metalDark, [3]float64{0, hy - 0.045, doorT * 0.65}, [3]float64{0, hy + 0.045, doorT * 0.65}, 0.013, 0.013, 10, true, true)
			// Long forged iron strap extending across door face
			strapL := doorW * 0.44
			df.addBox(parts.metalDark, -sign*strapL*0.5, hy, doorT+0.005, strapL, 0.030, 0.010)
			// Spear-tip finial & rivets
			df.addBox(parts.metalDark, -sign*(strapL+0.018), hy, doorT+0.005, 0.036, 0.044, 0.010)
			for _, rFrac := range []float64{0.3, 0.7} {
				df.addBox(parts.metalDark, -sign*strapL*rFrac, hy, doorT+0.012, 0.012, 0.012, 0.008)
			}
		}

		// Brass keyhole escutcheon & ring-drop handle near meeting edge
		lxHandle := -sign * (doorW - 0.056)
		hyHandle := doorY0 + doorH*0.48
		df.addBox(parts.metalBright, lxHandle, hyHandle, doorT+0.005, 0.038, 0.135, 0.008)
		df.addBox(parts.metalDark, lxHandle, hyHandle-0.026, doorT+0.010, 0.007, 0.024, 0.004)
		df.addCylinderAxis(parts.metalBright, [3]float64{lxHandle, hyHandle + 0.028, doorT + 0.006}, [3]float64{lxHandle, hyHandle + 0.028, doorT + 0.036}, 0.011, 0.014, 10, true, true)
		df.addBox(parts.metalBright, lxHandle, hyHandle+0.002, doorT+0.032, 0.028, 0.034, 0.008)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Victorian Polished Mahogany Mirrored Wardrobe
// -----------------------------------------------------------------------------

func mwdrbBuildVictorian(parts *mwdrbParts, opts mwdrbOptions, rng *mwdrbRNG) {
	dim := mwdrbCarcassDims{
		w:          1.42,
		d:          0.64,
		yBase:      0.15,
		yDrawerTop: 0.48,
		yShelf:     1.78,
		yTop:       2.16,
		wallT:      0.044,
		backT:      0.026,
	}

	// Turned Victorian bun feet at four corners
	bunProfile := [][2]float64{
		{0.000, 0.000},
		{0.036, 0.000},
		{0.044, 0.018},
		{0.058, 0.048},
		{0.054, 0.078},
		{0.034, 0.098},
		{0.042, 0.112},
		{0.000, 0.112},
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			parts.trim.addLatheY(sx*(dim.w*0.5-0.075), 0, sz*(dim.d*0.5-0.075), bunProfile, 14)
		}
	}

	// Stepped mahogany plinth
	parts.trim.addBox(0, dim.yBase-0.018, 0, dim.w+0.068, 0.036, dim.d+0.068)
	parts.body.addBox(0, dim.yBase-0.046, 0, dim.w+0.032, 0.026, dim.d+0.032)

	// Hollow cabinet carcass & lower dressing drawers
	mwdrbAddHollowCarcass(parts, dim)
	mwdrbAddLowerDrawers(parts, dim, mwdrbStyleVictorian)

	// Fluted vertical side pilasters flanking the front
	pilH := dim.yTop - dim.yDrawerTop
	pilCY := 0.5 * (dim.yDrawerTop + dim.yTop)
	for _, side := range []float64{-1, 1} {
		px := side * (dim.w*0.5 - 0.016)
		parts.trim.addBox(px, pilCY, dim.d*0.5+0.008, 0.052, pilH, 0.028)
		// Capital & base blocks on pilasters
		parts.trim.addBox(px, dim.yTop-0.032, dim.d*0.5+0.014, 0.068, 0.055, 0.040)
		parts.trim.addBox(px, dim.yDrawerTop+0.028, dim.d*0.5+0.014, 0.068, 0.055, 0.040)
	}

	// Stepped Victorian crown cornice & scalloped pediment crest
	parts.trim.addBox(0, dim.yTop+0.024, 0.012, dim.w+0.070, 0.048, dim.d+0.065)
	parts.body.addBox(0, dim.yTop+0.066, 0.020, dim.w+0.130, 0.038, dim.d+0.115)
	parts.trim.addBox(0, dim.yTop+0.100, 0.026, dim.w+0.175, 0.032, dim.d+0.150)

	// Scalloped Victorian pediment crest along top front
	crestBaseY := dim.yTop + 0.116
	crestZ := dim.d*0.5 + 0.030
	crestSegs := 9
	crestSpan := dim.w * 0.78
	for i := 0; i < crestSegs; i++ {
		t := float64(i)/float64(crestSegs-1)*2.0 - 1.0 // -1 .. +1
		cx := t * crestSpan * 0.5
		h := 0.045 + 0.105*math.Cos(t*math.Pi*0.5)
		parts.trim.addBox(cx, crestBaseY+h*0.5, crestZ, crestSpan/float64(crestSegs)+0.012, h, 0.034)
	}
	// Central turned Victorian urn finial
	urnProfile := [][2]float64{
		{0.000, 0.000},
		{0.026, 0.000},
		{0.018, 0.022},
		{0.038, 0.062},
		{0.032, 0.095},
		{0.016, 0.118},
		{0.022, 0.134},
		{0.000, 0.155},
	}
	parts.metalBright.addLatheY(0, crestBaseY+0.145, crestZ, urnProfile, 12)
	// Flanking corner finials
	for _, side := range []float64{-1, 1} {
		parts.trim.addLatheY(side*(dim.w*0.5+0.02), crestBaseY, crestZ, [][2]float64{
			{0.000, 0.000}, {0.024, 0.000}, {0.028, 0.030}, {0.016, 0.065}, {0.000, 0.088},
		}, 10)
	}

	// Interior brass rod, draped formal coats, folded linens & Victorian hatbox
	rodY := dim.yShelf - 0.095
	mwdrbAddHangingRod(parts, dim, rodY)
	coatPositions := []float64{-0.42, -0.18, 0.08, 0.34}
	for i, cx := range coatPositions {
		mesh := parts.garmentPrimary
		if i%2 == 1 {
			mesh = parts.garmentSecondary
		}
		mwdrbAddDrapedGarment(
			parts,
			mesh,
			cx+rng.rangeF(-0.02, 0.02),
			rodY,
			0.02+rng.rangeF(-0.015, 0.015),
			0.115+rng.rangeF(-0.01, 0.015),
			0.92+rng.rangeF(-0.08, 0.08),
			0.38+rng.rangeF(-0.03, 0.03),
			rng.rangeF(-0.07, 0.07),
		)
	}
	mwdrbAddFoldedLinenStack(parts, -0.36, dim.yShelf+0.016, 0.02, 0.36, 0.36, 4, rng)
	// Circular Victorian hatbox on upper right shelf
	parts.accent.addCylinderY(0.32, dim.yShelf+0.016, dim.yShelf+0.21, 0.02, 0.165, 0.165, 16, true, true)
	parts.garmentPrimary.addCylinderY(0.32, dim.yShelf+0.195, dim.yShelf+0.235, 0.02, 0.174, 0.174, 16, true, true)

	// Twin hinged mahogany doors with full-length beveled mirror panels
	doorY0 := dim.yDrawerTop + dim.wallT*0.5 + 0.008
	doorY1 := dim.yTop - dim.wallT*0.5 - 0.008
	doorH := doorY1 - doorY0
	doorCY := 0.5 * (doorY0 + doorY1)
	doorGap := 0.010
	doorW := (dim.w - 2*dim.wallT - doorGap) * 0.5
	doorT := 0.038
	openRad := opts.Open * mwdrbMaxOpenRad
	zPivot := dim.d * 0.5

	for _, isRight := range []bool{false, true} {
		sign := -1.0
		ry := -openRad
		if isRight {
			sign = 1.0
			ry = openRad
		}
		pivotX := sign * (dim.w*0.5 - dim.wallT)
		df := mwdrbNewDoorFrame(pivotX, zPivot, ry)

		lxMid := -sign * doorW * 0.5
		stileW := 0.080
		railH := 0.092

		// Mahogany backing behind mirror
		df.addBox(parts.body, lxMid, doorCY, doorT*0.28, doorW-stileW*1.6, doorH-railH*1.6, doorT*0.44)
		// Outer mahogany stiles & rails
		df.addBox(parts.body, -sign*stileW*0.5, doorCY, doorT*0.5, stileW, doorH, doorT)
		df.addBox(parts.body, -sign*(doorW-stileW*0.5), doorCY, doorT*0.5, stileW, doorH, doorT)
		df.addBox(parts.body, lxMid, doorY1-railH*0.5, doorT*0.5, doorW-2*stileW, railH, doorT)
		df.addBox(parts.body, lxMid, doorY0+railH*0.5, doorT*0.5, doorW-2*stileW, railH, doorT)

		// Stepped inner beveled molding surrounding full-length mirror
		mW := doorW - 2*stileW
		mH := doorH - 2*railH
		bevelT := 0.022
		df.addBox(parts.trim, lxMid, doorY1-railH-bevelT*0.5, doorT*0.72, mW, bevelT, 0.022)
		df.addBox(parts.trim, lxMid, doorY0+railH+bevelT*0.5, doorT*0.72, mW, bevelT, 0.022)
		df.addBox(parts.trim, lxMid-mW*0.5+bevelT*0.5, doorCY, doorT*0.72, bevelT, mH-2*bevelT, 0.022)
		df.addBox(parts.trim, lxMid+mW*0.5-bevelT*0.5, doorCY, doorT*0.72, bevelT, mH-2*bevelT, 0.022)

		// Full-length beveled mirror glass panel
		df.addBox(parts.mirrorGlass, lxMid, doorCY, doorT*0.64, mW-2*bevelT+0.004, mH-2*bevelT+0.004, 0.012)

		// Polished brass barrel hinges
		for _, frac := range []float64{0.15, 0.50, 0.85} {
			hy := doorY0 + doorH*frac
			df.addCylinderAxis(parts.metalBright, [3]float64{0, hy - 0.042, doorT * 0.65}, [3]float64{0, hy + 0.042, doorT * 0.65}, 0.011, 0.011, 10, true, true)
		}

		// Polished brass keyhole escutcheon & turned knob
		lxHandle := -sign * (doorW - 0.046)
		hyHandle := doorY0 + doorH*0.46
		df.addBox(parts.metalBright, lxHandle, hyHandle, doorT+0.005, 0.030, 0.115, 0.008)
		df.addCylinderAxis(parts.metalBright, [3]float64{lxHandle, hyHandle + 0.024, doorT + 0.006}, [3]float64{lxHandle, hyHandle + 0.024, doorT + 0.036}, 0.009, 0.016, 12, true, true)
		df.addBox(parts.metalDark, lxHandle, hyHandle-0.026, doorT+0.010, 0.006, 0.022, 0.004)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Heavy Gunmetal Tactical Gear Locker Wardrobe
// -----------------------------------------------------------------------------

func mwdrbBuildLocker(parts *mwdrbParts, opts mwdrbOptions, rng *mwdrbRNG) {
	dim := mwdrbCarcassDims{
		w:          1.12,
		d:          0.58,
		yBase:      0.11,
		yDrawerTop: 0.42,
		yShelf:     1.60,
		yTop:       1.96,
		wallT:      0.032,
		backT:      0.024,
	}

	// Heavy welded steel leveling feet & reinforced kick-plate plinth
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (dim.w*0.5 - 0.06)
			fz := sz * (dim.d*0.5 - 0.06)
			parts.metalDark.addCylinderY(fx, 0, 0.035, fz, 0.036, 0.028, 10, true, true)
			parts.trim.addBox(fx, 0.068, fz, 0.09, 0.072, 0.09)
		}
	}
	parts.trim.addBox(0, 0.072, 0, dim.w-0.02, 0.076, dim.d-0.02)
	// Reinforced corner bumper guards along vertical body corners
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			parts.trim.addBox(sx*(dim.w*0.5+0.005), 0.5*(dim.yBase+dim.yTop), sz*(dim.d*0.5+0.005), 0.024, dim.yTop-dim.yBase, 0.024)
		}
	}

	// Hollow steel carcass & heavy-duty lower gear drawers
	mwdrbAddHollowCarcass(parts, dim)
	mwdrbAddLowerDrawers(parts, dim, mwdrbStyleLocker)

	// Stepped industrial utility crown cap with lifting lugs & ID placard
	parts.trim.addBox(0, dim.yTop+0.024, 0, dim.w+0.036, 0.048, dim.d+0.036)
	parts.body.addBox(0, dim.yTop+0.064, 0, dim.w-0.04, 0.036, dim.d-0.04)
	// Heavy welded lifting lugs on top corners
	for _, sx := range []float64{-1, 1} {
		parts.metalDark.addBox(sx*(dim.w*0.5-0.11), dim.yTop+0.092, 0, 0.048, 0.046, 0.070)
		parts.metalBright.addCylinderAxis(
			[3]float64{sx*(dim.w*0.5-0.11) - 0.030, dim.yTop + 0.098, 0},
			[3]float64{sx*(dim.w*0.5-0.11) + 0.030, dim.yTop + 0.098, 0},
			0.010, 0.010, 8, true, true,
		)
	}
	// Front unit designation / safety stencil plate
	parts.accent.addBox(0, dim.yTop+0.024, dim.d*0.5+0.022, 0.28, 0.032, 0.008)

	// Interior stainless steel rod, tactical plate-carrier vest, field jacket, and helmet shelf
	rodY := dim.yShelf - 0.085
	mwdrbAddHangingRod(parts, dim, rodY)
	mwdrbAddTacticalVest(parts, -0.22+rng.rangeF(-0.02, 0.02), rodY, 0.02, 0.36)
	mwdrbAddDrapedGarment(
		parts,
		parts.garmentSecondary,
		0.18+rng.rangeF(-0.02, 0.02),
		rodY,
		0.01+rng.rangeF(-0.015, 0.015),
		0.13,
		0.76+rng.rangeF(-0.05, 0.05),
		0.36,
		rng.rangeF(-0.06, 0.06),
	)
	// Internal helmet shelf contents: tactical helmet + rugged equipment case
	mwdrbAddTacticalHelmet(parts, -0.24+rng.rangeF(-0.02, 0.02), dim.yShelf+0.012, 0.02)
	parts.metalDark.addRotBox(0.22, dim.yShelf+0.072, 0.01, 0.32, 0.12, 0.26, 0, rng.rangeF(-0.06, 0.06), 0)
	parts.accent.addBox(0.22, dim.yShelf+0.134, 0.01, 0.14, 0.010, 0.08)

	// Twin hinged heavy gunmetal tactical doors with louvered vent slots & recessed padlock hasp
	doorY0 := dim.yDrawerTop + dim.wallT*0.5 + 0.008
	doorY1 := dim.yTop - dim.wallT*0.5 - 0.008
	doorH := doorY1 - doorY0
	doorCY := 0.5 * (doorY0 + doorY1)
	doorGap := 0.010
	doorW := (dim.w - 2*dim.wallT - doorGap) * 0.5
	doorT := 0.030
	openRad := opts.Open * mwdrbMaxOpenRad
	zPivot := dim.d * 0.5

	for _, isRight := range []bool{false, true} {
		sign := -1.0
		ry := -openRad
		if isRight {
			sign = 1.0
			ry = openRad
		}
		pivotX := sign * (dim.w*0.5 - dim.wallT)
		df := mwdrbNewDoorFrame(pivotX, zPivot, ry)

		lxMid := -sign * doorW * 0.5
		frameW := 0.052

		// Main heavy steel door sheet + perimeter stiffener flange
		df.addBox(parts.body, lxMid, doorCY, doorT*0.42, doorW-0.012, doorH-0.012, doorT*0.64)
		df.addBox(parts.trim, -sign*frameW*0.5, doorCY, doorT*0.55, frameW, doorH, doorT*0.92)
		df.addBox(parts.trim, -sign*(doorW-frameW*0.5), doorCY, doorT*0.55, frameW, doorH, doorT*0.92)
		df.addBox(parts.trim, lxMid, doorY1-frameW*0.5, doorT*0.55, doorW-2*frameW, frameW, doorT*0.92)
		df.addBox(parts.trim, lxMid, doorY0+frameW*0.5, doorT*0.55, doorW-2*frameW, frameW, doorT*0.92)

		// Louvered vent banks (top & bottom of each door)
		louverW := doorW - 2*frameW - 0.05
		for _, bankY := range []float64{doorY1 - 0.16, doorY0 + 0.16} {
			// Recessed dark vent backing
			df.addBox(parts.metalDark, lxMid, bankY, doorT*0.76, louverW+0.018, 0.145, 0.008)
			// 5 angled steel louver slats
			for s := -2; s <= 2; s++ {
				sy := bankY + float64(s)*0.025
				df.addTiltedBoxX(parts.trim, lxMid, sy, doorT*0.88, louverW, 0.018, 0.014, 0.45)
			}
		}

		// Heavy welded barrel hinges
		for _, frac := range []float64{0.14, 0.50, 0.86} {
			hy := doorY0 + doorH*frac
			df.addCylinderAxis(parts.metalDark, [3]float64{0, hy - 0.040, doorT * 0.65}, [3]float64{0, hy + 0.040, doorT * 0.65}, 0.012, 0.012, 10, true, true)
		}

		// Recessed pull handle & padlock hasp assembly near meeting edge
		lxLatch := -sign * (doorW - 0.048)
		hyLatch := doorY0 + doorH*0.50
		// Recessed handle pocket
		df.addBox(parts.metalDark, lxLatch, hyLatch, doorT*0.78, 0.048, 0.145, 0.014)
		// Brushed steel pull bar
		df.addBox(parts.metalBright, lxLatch, hyLatch+0.028, doorT+0.012, 0.016, 0.068, 0.018)
		// Padlock hasp plate & staple
		df.addBox(parts.metalBright, lxLatch-sign*0.022, hyLatch-0.036, doorT+0.008, 0.046, 0.026, 0.008)
		if isRight {
			// Hanging steel padlock body & shackle on right door hasp
			df.addBox(parts.metalDark, lxLatch-0.026, hyLatch-0.072, doorT+0.018, 0.036, 0.044, 0.018)
			df.addBox(parts.metalBright, lxLatch-0.026, hyLatch-0.044, doorT+0.018, 0.024, 0.022, 0.008)
		}
		// Name/stencil badge on upper door
		df.addBox(parts.accent, lxMid, doorY1-0.31, doorT*0.80, 0.12, 0.036, 0.006)
	}
}

// -----------------------------------------------------------------------------
// Build, Grounding, Normalization & GLB Export
// -----------------------------------------------------------------------------

type mwdrbSlot struct {
	name string
	sub  *mwdrbMesh
	spec mwdrbMatSpec
}

func mwdrbBuild(opts mwdrbOptions) (*scenemodel.Built, mwdrbReport, error) {
	if !mwdrbValidStyle(opts.Style) {
		return nil, mwdrbReport{}, fmt.Errorf("gen mesh wardrobe: invalid style %q", opts.Style)
	}

	rng := mwdrbNewRNG(opts.Seed)
	pal := mwdrbMakePalette(opts.Style)
	parts := mwdrbNewParts()

	switch opts.Style {
	case mwdrbStyleVictorian:
		mwdrbBuildVictorian(parts, opts, rng)
	case mwdrbStyleLocker:
		mwdrbBuildLocker(parts, opts, rng)
	default:
		mwdrbBuildArmoire(parts, opts, rng)
	}

	slots := []mwdrbSlot{
		{name: "cabinet_body", sub: parts.body, spec: pal.body},
		{name: "cabinet_trim", sub: parts.trim, spec: pal.trim},
		{name: "interior_lining", sub: parts.interior, spec: pal.interior},
		{name: "hardware_dark", sub: parts.metalDark, spec: pal.metalDark},
		{name: "hardware_bright", sub: parts.metalBright, spec: pal.metalBright},
		{name: "mirror_glass", sub: parts.mirrorGlass, spec: pal.mirrorGlass},
		{name: "garment_primary", sub: parts.garmentPrimary, spec: pal.garmentPrimary},
		{name: "garment_secondary", sub: parts.garmentSecondary, spec: pal.garmentSecondary},
		{name: "accent_detail", sub: parts.accent, spec: pal.accent},
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sl := range slots {
		for _, v := range sl.sub.positions {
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
	if math.IsInf(bMin[1], 1) {
		return nil, mwdrbReport{}, errors.New("gen mesh wardrobe: empty geometry")
	}

	natW := math.Max(bMax[0]-bMin[0], 1e-6)
	natH := math.Max(bMax[1]-bMin[1], 1e-6)
	natD := math.Max(bMax[2]-bMin[2], 1e-6)
	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	yOff := bMin[1]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 {
		sx = opts.Width / natW
	}
	if opts.Height > 0 {
		sy = opts.Height / natH
	}
	if opts.Depth > 0 {
		sz = opts.Depth / natD
	}
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6 || math.Abs(sx-1) > 1e-6

	for _, sl := range slots {
		for i := range sl.sub.positions {
			v := sl.sub.positions[i]
			sl.sub.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - yOff) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
			if nonUniform {
				n := sl.sub.normals[i]
				nx := float64(n.X) / sx
				ny := float64(n.Y) / sy
				nz := float64(n.Z) / sz
				nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nLen > 1e-12 {
					sl.sub.normals[i] = math3d.Vec3{
						X: float32(nx / nLen),
						Y: float32(ny / nLen),
						Z: float32(nz / nLen),
					}
				}
			}
		}
	}

	outParts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(outParts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: sl.spec.color[0],
				Y: sl.spec.color[1],
				Z: sl.spec.color[2],
				W: sl.spec.alpha,
			},
			Emissive: math3d.Vec3{
				X: sl.spec.emissive[0],
				Y: sl.spec.emissive[1],
				Z: sl.spec.emissive[2],
			},
			Roughness: sl.spec.roughness,
			Metallic:  sl.spec.metallic,
		}
		outParts = append(outParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	nodeName := "wardrobe_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mwdrbReport{}, fmt.Errorf("gen mesh wardrobe: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  outParts,
		}},
		Meshes:    len(outParts),
		Materials: len(outParts),
	}

	totalVerts := 0
	totalTris := 0
	fMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	fMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range outParts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < fMin[0] {
				fMin[0] = x
			}
			if y < fMin[1] {
				fMin[1] = y
			}
			if z < fMin[2] {
				fMin[2] = z
			}
			if x > fMax[0] {
				fMax[0] = x
			}
			if y > fMax[1] {
				fMax[1] = y
			}
			if z > fMax[2] {
				fMax[2] = z
			}
		}
	}

	rep := mwdrbReport{
		Style:     opts.Style,
		Width:     mwdrbRound5(fMax[0] - fMin[0]),
		Depth:     mwdrbRound5(fMax[2] - fMin[2]),
		Height:    mwdrbRound5(fMax[1] - fMin[1]),
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(outParts),
		Materials: matNames,
		BoundsMin: mwdrbCleanVec3(fMin),
		BoundsMax: mwdrbCleanVec3(fMax),
	}
	return built, rep, nil
}

func mwdrbRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mwdrbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwdrbRound5(v[0]), mwdrbRound5(v[1]), mwdrbRound5(v[2])}
}

func mwdrbWriteGLB(outPath string, opts mwdrbOptions) (mwdrbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwdrbReport{}, errors.New("gen mesh wardrobe: output path is required")
	}

	built, rep, err := mwdrbBuild(opts)
	if err != nil {
		return mwdrbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwdrbReport{}, fmt.Errorf("gen mesh wardrobe: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwdrbReport{}, fmt.Errorf("gen mesh wardrobe: mkdir: %w", err)
	}
	if err := mwdrbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwdrbReport{}, fmt.Errorf("gen mesh wardrobe: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwdrbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwardrobe-*.tmp")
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
