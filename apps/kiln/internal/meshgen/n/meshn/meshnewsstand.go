package meshn

import (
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

var MeshnewsstandCommand = &clikit.Command{
	Name:    "meshnewsstand",
	Summary: "Generate procedural urban sidewalk newsstand kiosk GLBs (nyc, parisian, tokyo) with magazine racks, newspapers, backlit signs, and coolers",
	Define:  mnwsDefine,
}

const (
	mnwsDefaultStyle = "nyc"
	mnwsDefaultLit   = true
	mnwsDefaultSeed  = int64(1)
)

type mnwsMatKind int

const (
	mnwsMatBody mnwsMatKind = iota
	mnwsMatTrim
	mnwsMatRoof
	mnwsMatCounter
	mnwsMatGlass
	mnwsMatSign
	mnwsMatPaper
	mnwsMatMagRed
	mnwsMatMagBlue
	mnwsMatMagYellow
	mnwsMatMagGreen
	mnwsMatDark
	mnwsMatCount
)

type mnwsOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	lit    bool
	seed   int64
}

type mnwsResult struct {
	clikit.Result
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mnwsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mnwsDefaultStyle, "newsstand `style`: nyc, parisian, or tokyo")
	fs.Float64Var(&width, "width", 0, "kiosk `width` in metres (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "kiosk `depth` in metres (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "kiosk `height` in metres (0 uses style default)")
	fs.BoolVar(&lit, "lit", mnwsDefaultLit, "illuminate backlit sign boxes, header marquees, and interior lamps")
	fs.Int64Var(&seed, "seed", mnwsDefaultSeed, "deterministic PRNG `seed` for magazine, newspaper, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh newsstand takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh newsstand needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "nyc", "parisian", "tokyo":
		default:
			return clikit.Usagef("-style must be nyc, parisian, or tokyo, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mnwsOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			lit:    lit,
			seed:   seed,
		}

		built, doc, err := mnwsBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh newsstand: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh newsstand: mkdir: %w", err)
		}
		if err := mnwsWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh newsstand: write %s: %w", outPath, err)
		}

		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshnewsstand"}
		doc.Output = outPath
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Lit, doc.Seed, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mnwsDefaultDims(style string) (float64, float64, float64) {
	switch style {
	case "parisian":
		return 2.70, 2.70, 4.10
	case "tokyo":
		return 2.60, 1.45, 2.45
	default: // nyc
		return 3.20, 1.60, 2.65
	}
}

type mnwsPalette struct {
	bodyColor    [3]float32
	bodyRough    float32
	bodyMetal    float32
	trimColor    [3]float32
	trimRough    float32
	trimMetal    float32
	roofColor    [3]float32
	roofRough    float32
	roofMetal    float32
	counterColor [3]float32
	counterRough float32
	counterMetal float32
	glassColor   [3]float32
	glassRough   float32
	glassMetal   float32
	signColor    [3]float32
	signEmissive [3]float32
	paperColor   [3]float32
	magRed       [3]float32
	magBlue      [3]float32
	magYellow    [3]float32
	magGreen     [3]float32
	darkColor    [3]float32
}

func mnwsResolvePalette(style string, lit bool) mnwsPalette {
	var p mnwsPalette
	switch style {
	case "parisian":
		p = mnwsPalette{
			bodyColor:    [3]float32{0.08, 0.21, 0.14}, // Haussmannian dark-green cast iron
			bodyRough:    0.46,
			bodyMetal:    0.58,
			trimColor:    [3]float32{0.68, 0.56, 0.30}, // aged brass & bronze moldings
			trimRough:    0.34,
			trimMetal:    0.82,
			roofColor:    [3]float32{0.12, 0.27, 0.20}, // patinated cast-iron / zinc cupola
			roofRough:    0.50,
			roofMetal:    0.52,
			counterColor: [3]float32{0.22, 0.21, 0.19}, // dark zinc / slate counter
			counterRough: 0.42,
			counterMetal: 0.38,
			glassColor:   [3]float32{0.68, 0.78, 0.80},
			glassRough:   0.08,
			glassMetal:   0.10,
			signColor:    [3]float32{0.98, 0.92, 0.78},
			signEmissive: [3]float32{1.85, 1.50, 0.95}, // warm Parisian poster & pendant glow
			paperColor:   [3]float32{0.89, 0.86, 0.79},
			magRed:       [3]float32{0.76, 0.16, 0.18},
			magBlue:      [3]float32{0.16, 0.34, 0.64},
			magYellow:    [3]float32{0.88, 0.68, 0.16},
			magGreen:     [3]float32{0.18, 0.54, 0.34},
			darkColor:    [3]float32{0.08, 0.09, 0.09},
		}
	case "tokyo":
		p = mnwsPalette{
			bodyColor:    [3]float32{0.20, 0.23, 0.27}, // sleek commuter station charcoal steel
			bodyRough:    0.32,
			bodyMetal:    0.64,
			trimColor:    [3]float32{0.80, 0.83, 0.87}, // anodized brushed aluminum
			trimRough:    0.22,
			trimMetal:    0.88,
			roofColor:    [3]float32{0.14, 0.18, 0.24}, // dark commuter fascia
			roofRough:    0.36,
			roofMetal:    0.55,
			counterColor: [3]float32{0.86, 0.87, 0.85}, // clean light station laminate counter
			counterRough: 0.30,
			counterMetal: 0.08,
			glassColor:   [3]float32{0.74, 0.86, 0.92},
			glassRough:   0.06,
			glassMetal:   0.08,
			signColor:    [3]float32{0.95, 0.98, 1.00},
			signEmissive: [3]float32{1.90, 2.05, 2.25}, // crisp cool-white commuter lightbox
			paperColor:   [3]float32{0.92, 0.91, 0.88},
			magRed:       [3]float32{0.88, 0.18, 0.24},
			magBlue:      [3]float32{0.14, 0.46, 0.82},
			magYellow:    [3]float32{0.94, 0.76, 0.14},
			magGreen:     [3]float32{0.16, 0.66, 0.42},
			darkColor:    [3]float32{0.10, 0.11, 0.13},
		}
	default: // nyc
		p = mnwsPalette{
			bodyColor:    [3]float32{0.11, 0.22, 0.17}, // NYC dark-green / slate painted steel
			bodyRough:    0.48,
			bodyMetal:    0.45,
			trimColor:    [3]float32{0.74, 0.77, 0.80}, // brushed aluminum framing
			trimRough:    0.26,
			trimMetal:    0.86,
			roofColor:    [3]float32{0.16, 0.18, 0.20}, // charcoal cantilevered steel canopy
			roofRough:    0.52,
			roofMetal:    0.50,
			counterColor: [3]float32{0.62, 0.64, 0.66}, // stainless serving counter
			counterRough: 0.32,
			counterMetal: 0.78,
			glassColor:   [3]float32{0.64, 0.76, 0.82},
			glassRough:   0.09,
			glassMetal:   0.10,
			signColor:    [3]float32{0.98, 0.95, 0.84},
			signEmissive: [3]float32{2.05, 1.85, 1.35}, // warm-white backlit NYC signbox & fluorescent lamp
			paperColor:   [3]float32{0.88, 0.86, 0.81},
			magRed:       [3]float32{0.84, 0.16, 0.16},
			magBlue:      [3]float32{0.14, 0.38, 0.74},
			magYellow:    [3]float32{0.92, 0.72, 0.15},
			magGreen:     [3]float32{0.16, 0.58, 0.30},
			darkColor:    [3]float32{0.09, 0.10, 0.11},
		}
	}
	if !lit {
		p.signColor = [3]float32{0.58, 0.58, 0.56}
		p.signEmissive = [3]float32{0, 0, 0}
	}
	return p
}

// mnwsRNG is a deterministic splitmix64 PRNG so outputs are reproducible across platforms.
type mnwsRNG struct {
	state uint64
}

func mnwsNewRNG(seed int64) *mnwsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mnwsRNG{state: s}
}

func (r *mnwsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mnwsRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mnwsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mnwsRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func (r *mnwsRNG) pickMagMat() mnwsMatKind {
	switch r.intn(4) {
	case 0:
		return mnwsMatMagRed
	case 1:
		return mnwsMatMagBlue
	case 2:
		return mnwsMatMagYellow
	default:
		return mnwsMatMagGreen
	}
}

type mnwsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mnwsBuilder struct {
	subs [mnwsMatCount]*mnwsSubmesh
}

func mnwsNewBuilder() *mnwsBuilder {
	b := &mnwsBuilder{}
	for i := range b.subs {
		b.subs[i] = &mnwsSubmesh{}
	}
	return b
}

func mnwsVecSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mnwsVecCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mnwsVecNorm(v math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
	if l < 1e-7 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := 1.0 / l
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (b *mnwsBuilder) addQuad(mat mnwsMatKind, p0, p1, p2, p3 math3d.Vec3, uScale, vScale float32) {
	sub := b.subs[mat]
	n := mnwsVecNorm(mnwsVecCross(mnwsVecSub(p1, p0), mnwsVecSub(p2, p0)))
	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions, p0, p1, p2, p3)
	sub.normals = append(sub.normals, n, n, n, n)
	sub.uvs = append(sub.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: uScale, Y: 0},
		math3d.Vec2{X: uScale, Y: vScale},
		math3d.Vec2{X: 0, Y: vScale},
	)
	sub.indices = append(sub.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mnwsBuilder) addTri(mat mnwsMatKind, p0, p1, p2 math3d.Vec3) {
	sub := b.subs[mat]
	n := mnwsVecNorm(mnwsVecCross(mnwsVecSub(p1, p0), mnwsVecSub(p2, p0)))
	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions, p0, p1, p2)
	sub.normals = append(sub.normals, n, n, n)
	sub.uvs = append(sub.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sub.indices = append(sub.indices, base, base+1, base+2)
}

// addBox appends an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1] with outward normals.
func (b *mnwsBuilder) addBox(mat mnwsMatKind, x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	fx0, fy0, fz0 := float32(x0), float32(y0), float32(z0)
	fx1, fy1, fz1 := float32(x1), float32(y1), float32(z1)
	dx, dy, dz := fx1-fx0, fy1-fy0, fz1-fz0

	// +Z front
	b.addQuad(mat,
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		dx, dy)
	// -Z back
	b.addQuad(mat,
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		dx, dy)
	// +X right
	b.addQuad(mat,
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		dz, dy)
	// -X left
	b.addQuad(mat,
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		dz, dy)
	// +Y top
	b.addQuad(mat,
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		dx, dz)
	// -Y bottom
	b.addQuad(mat,
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		dx, dz)
}

// addOrientedBox adds a box centered at (cx,cy,cz) with half-extents (hx,hy,hz), rotated by pitchX around X then yawY around Y.
func (b *mnwsBuilder) addOrientedBox(mat mnwsMatKind, cx, cy, cz, hx, hy, hz, pitchX, yawY float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	cxp, sxp := math.Cos(pitchX), math.Sin(pitchX)
	cyw, syw := math.Cos(yawY), math.Sin(yawY)

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		// Pitch around X
		y1 := ly*cxp - lz*sxp
		z1 := ly*sxp + lz*cxp
		x1 := lx
		// Yaw around Y
		x2 := x1*cyw + z1*syw
		z2 := -x1*syw + z1*cyw
		return math3d.Vec3{
			X: float32(cx + x2),
			Y: float32(cy + y1),
			Z: float32(cz + z2),
		}
	}

	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	dx, dy, dz := float32(2*hx), float32(2*hy), float32(2*hz)
	b.addQuad(mat, p001, p101, p111, p011, dx, dy) // +Z
	b.addQuad(mat, p100, p000, p010, p110, dx, dy) // -Z
	b.addQuad(mat, p101, p100, p110, p111, dz, dy) // +X
	b.addQuad(mat, p000, p001, p011, p010, dz, dy) // -X
	b.addQuad(mat, p011, p111, p110, p010, dx, dz) // +Y
	b.addQuad(mat, p000, p100, p101, p001, dx, dz) // -Y
}

// addFrustum adds a vertical cylinder or tapered frustum along Y from y0 to y1 with radii r0, r1 and segs sides.
func (b *mnwsBuilder) addFrustum(mat mnwsMatKind, cx, cz, y0, y1, r0, r1 float64, segs int, angleOffset float64, capBottom, capTop bool) {
	if y1 <= y0 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	sub := b.subs[mat]
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Sqrt(dy*dy + dr*dr)
	if slopeLen < 1e-9 {
		return
	}
	ny := float32(dr / slopeLen)
	nr := float32(dy / slopeLen)

	for i := 0; i < segs; i++ {
		a0 := angleOffset + 2*math.Pi*float64(i)/float64(segs)
		a1 := angleOffset + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := math3d.Vec3{X: float32(cx + r0*c0), Y: float32(y0), Z: float32(cz + r0*s0)}
		p10 := math3d.Vec3{X: float32(cx + r0*c1), Y: float32(y0), Z: float32(cz + r0*s1)}
		p11 := math3d.Vec3{X: float32(cx + r1*c1), Y: float32(y1), Z: float32(cz + r1*s1)}
		p01 := math3d.Vec3{X: float32(cx + r1*c0), Y: float32(y1), Z: float32(cz + r1*s0)}

		n0 := mnwsVecNorm(math3d.Vec3{X: nr * float32(c0), Y: ny, Z: nr * float32(s0)})
		n1 := mnwsVecNorm(math3d.Vec3{X: nr * float32(c1), Y: ny, Z: nr * float32(s1)})

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vTop := float32(dy)

		base := uint32(len(sub.positions))
		sub.positions = append(sub.positions, p00, p10, p11, p01)
		sub.normals = append(sub.normals, n0, n1, n1, n0)
		sub.uvs = append(sub.uvs,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: vTop},
			math3d.Vec2{X: u0, Y: vTop},
		)
		// Outward winding for standard right-handed Y-up where angle increases from +X toward +Z:
		// (p00 -> p01 -> p11) faces outward!
		sub.indices = append(sub.indices, base, base+3, base+2, base, base+2, base+1)
	}

	if capTop && r1 > 1e-6 {
		centerIdx := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			a := angleOffset + 2*math.Pi*float64(i)/float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + r1*c), Y: float32(y1), Z: float32(cz + r1*s)})
			sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, centerIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capBottom && r0 > 1e-6 {
		centerIdx := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			a := angleOffset + 2*math.Pi*float64(i)/float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + r0*c), Y: float32(y0), Z: float32(cz + r0*s)})
			sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, centerIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *mnwsBuilder) addCylinder(mat mnwsMatKind, cx, cz, y0, y1, r float64, segs int) {
	b.addFrustum(mat, cx, cz, y0, y1, r, r, segs, 0, true, true)
}

func (b *mnwsBuilder) addSphere(mat mnwsMatKind, cx, cy, cz, r float64, stacks, slices int) {
	if r <= 0 || stacks < 3 || slices < 4 {
		return
	}
	sub := b.subs[mat]
	base := uint32(len(sub.positions))
	for i := 0; i <= stacks; i++ {
		phi := math.Pi * float64(i) / float64(stacks)
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		v := float32(i) / float32(stacks)
		for j := 0; j <= slices; j++ {
			theta := 2 * math.Pi * float64(j) / float64(slices)
			sinT, cosT := math.Sin(theta), math.Cos(theta)
			nx := sinP * cosT
			ny := cosP
			nz := sinP * sinT
			sub.positions = append(sub.positions, math3d.Vec3{
				X: float32(cx + r*nx),
				Y: float32(cy + r*ny),
				Z: float32(cz + r*nz),
			})
			sub.normals = append(sub.normals, mnwsVecNorm(math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}))
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(j) / float32(slices), Y: v})
		}
	}
	stride := uint32(slices + 1)
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			if i > 0 {
				sub.indices = append(sub.indices, a, a+1, c)
			}
			if i < stacks-1 {
				sub.indices = append(sub.indices, a+1, c+1, c)
			}
		}
	}
}

// mnwsAddMagazineRow stocks a rack shelf from xStart to xEnd at (yBase, zBase) tilted backward by pitchX.
func mnwsAddMagazineRow(b *mnwsBuilder, rng *mnwsRNG, xStart, xEnd, yBase, zBase, pitchX, yawY float64) {
	span := xEnd - xStart
	if span < 0.14 {
		return
	}
	cxMid := 0.5 * (xStart + xEnd)
	cyw, syw := math.Cos(yawY), math.Sin(yawY)

	cur := -0.5*span + 0.03
	limit := 0.5*span - 0.03
	for cur < limit {
		magW := rng.rangeF(0.14, 0.19)
		if cur+magW > limit {
			break
		}
		magH := rng.rangeF(0.21, 0.27)
		magT := rng.rangeF(0.014, 0.024)
		localX := cur + 0.5*magW
		// Offset slight depth jitter so stacked copies look natural.
		localZ := rng.rangeF(-0.008, 0.008)

		wx := cxMid + localX*cyw + localZ*syw
		wz := zBase - localX*syw + localZ*cyw
		wy := yBase + 0.5*magH*math.Cos(pitchX)

		mat := rng.pickMagMat()
		b.addOrientedBox(mat, wx, wy, wz, 0.5*magW, 0.5*magH, 0.5*magT, pitchX, yawY)
		// White newsprint page-block backing slightly behind the cover.
		backX := wx - 0.006*syw
		backZ := wz - 0.006*cyw
		b.addOrientedBox(mnwsMatPaper, backX, wy, backZ, 0.47*magW, 0.48*magH, 0.45*magT, pitchX, yawY)

		cur += magW + rng.rangeF(0.012, 0.028)
	}
}

// mnwsAddNewspaperStack builds a stack of folded broadsheets grounded on yBase at (cx, cz).
func mnwsAddNewspaperStack(b *mnwsBuilder, rng *mnwsRNG, cx, yBase, cz, w, d float64, layers int) {
	y := yBase
	for i := 0; i < layers; i++ {
		h := rng.rangeF(0.018, 0.028)
		yaw := rng.rangeF(-0.09, 0.09)
		jx := rng.rangeF(-0.006, 0.006)
		jz := rng.rangeF(-0.006, 0.006)
		b.addOrientedBox(mnwsMatPaper, cx+jx, y+0.5*h, cz+jz, 0.5*w, 0.5*h, 0.5*d, 0, yaw)
		// Top newspaper masthead color accent strip on the top sheet.
		if i == layers-1 {
			b.addOrientedBox(rng.pickMagMat(), cx+jx, y+h+0.002, cz+jz+0.22*d, 0.44*w, 0.002, 0.16*d, 0, yaw)
		}
		y += h + 0.001
	}
}

// mnwsAddCashRegister adds a compact countertop POS/cash register at (cx, yBase, cz).
func mnwsAddCashRegister(b *mnwsBuilder, cx, yBase, cz float64, modern bool) {
	// Cash drawer base
	b.addBox(mnwsMatDark, cx-0.17, yBase, cz-0.16, cx+0.17, yBase+0.075, cz+0.16)
	b.addBox(mnwsMatTrim, cx-0.15, yBase+0.025, cz+0.158, cx+0.15, yBase+0.05, cz+0.168)
	if modern {
		// Sleek angled touchscreen POS terminal + IC card reader pad
		b.addBox(mnwsMatDark, cx-0.04, yBase+0.075, cz-0.06, cx+0.04, yBase+0.20, cz+0.02)
		b.addOrientedBox(mnwsMatDark, cx, yBase+0.24, cz+0.02, 0.12, 0.08, 0.015, -0.35, 0)
		b.addOrientedBox(mnwsMatSign, cx, yBase+0.24, cz+0.036, 0.105, 0.065, 0.004, -0.35, 0)
		// Customer IC card reader pad beside register
		b.addBox(mnwsMatTrim, cx+0.19, yBase, cz+0.02, cx+0.29, yBase+0.025, cz+0.13)
		b.addBox(mnwsMatSign, cx+0.205, yBase+0.025, cz+0.035, cx+0.275, yBase+0.03, cz+0.115)
	} else {
		// Classic register upper housing + tilted keypad + raised display turret
		b.addBox(mnwsMatTrim, cx-0.15, yBase+0.075, cz-0.14, cx+0.15, yBase+0.17, cz+0.11)
		b.addOrientedBox(mnwsMatDark, cx, yBase+0.15, cz+0.09, 0.12, 0.04, 0.06, 0.45, 0)
		b.addBox(mnwsMatDark, cx-0.08, yBase+0.17, cz-0.12, cx+0.08, yBase+0.25, cz-0.04)
		b.addBox(mnwsMatSign, cx-0.065, yBase+0.19, cz-0.038, cx+0.065, yBase+0.235, cz-0.032)
	}
}

// mnwsAddDrinkCooler builds a glass-front chilled beverage cooler with illuminated backplate and stocked cans/bottles.
func mnwsAddDrinkCooler(b *mnwsBuilder, rng *mnwsRNG, x0, y0, z0, x1, y1, z1 float64) {
	w := x1 - x0
	h := y1 - y0
	d := z1 - z0
	if w < 0.25 || h < 0.4 || d < 0.2 {
		return
	}
	wall := 0.035
	// Outer shell: back, left, right, top, bottom
	b.addBox(mnwsMatDark, x0, y0, z0, x1, y1, z0+wall)                           // back
	b.addBox(mnwsMatBody, x0, y0, z0, x0+wall, y1, z1)                           // left
	b.addBox(mnwsMatBody, x1-wall, y0, z0, x1, y1, z1)                           // right
	b.addBox(mnwsMatBody, x0, y1-wall, z0, x1, y1, z1)                           // top
	b.addBox(mnwsMatDark, x0, y0, z0, x1, y0+0.14, z1)                           // compressor base
	b.addBox(mnwsMatTrim, x0+0.05, y0+0.03, z1-0.01, x1-0.05, y0+0.11, z1+0.008) // vent grille

	// Illuminated interior back panel
	b.addBox(mnwsMatSign, x0+wall+0.01, y0+0.15, z0+wall, x1-wall-0.01, y1-wall-0.01, z0+wall+0.015)

	// Horizontal shelves & chilled beverage cans/bottles
	innerY0 := y0 + 0.16
	innerY1 := y1 - wall - 0.04
	shelves := int(math.Max(2, math.Floor((innerY1-innerY0)/0.24)))
	stepY := (innerY1 - innerY0) / float64(shelves)
	for s := 0; s < shelves; s++ {
		sy := innerY0 + float64(s)*stepY
		b.addBox(mnwsMatTrim, x0+wall, sy, z0+wall+0.02, x1-wall, sy+0.015, z1-0.04)
		// Stock bottles/cans along shelf
		cols := int(math.Max(2, math.Floor((w-2*wall-0.04)/0.075)))
		colStep := (w - 2*wall - 0.06) / float64(cols)
		for c := 0; c < cols; c++ {
			bx := x0 + wall + 0.03 + (float64(c)+0.5)*colStep
			bz := z0 + wall + 0.5*(d-wall-0.06)
			br := rng.rangeF(0.022, 0.028)
			bh := rng.rangeF(0.11, math.Min(0.17, stepY-0.04))
			mat := rng.pickMagMat()
			b.addCylinder(mat, bx, bz, sy+0.015, sy+0.015+bh, br, 8)
			// Bottle cap / aluminum top
			b.addCylinder(mnwsMatTrim, bx, bz, sy+0.015+bh, sy+0.015+bh+0.015, br*0.55, 8)
		}
	}

	// Front aluminum door frame + vertical handle + glass pane
	frame := 0.03
	b.addBox(mnwsMatTrim, x0, y0+0.14, z1-0.025, x0+frame, y1, z1+0.005)
	b.addBox(mnwsMatTrim, x1-frame, y0+0.14, z1-0.025, x1, y1, z1+0.005)
	b.addBox(mnwsMatTrim, x0, y1-frame, z1-0.025, x1, y1, z1+0.005)
	b.addBox(mnwsMatTrim, x0, y0+0.14, z1-0.025, x1, y0+0.14+frame, z1+0.005)
	// Handle bar
	b.addBox(mnwsMatTrim, x0+0.045, y0+0.40*h, z1+0.005, x0+0.065, y0+0.68*h, z1+0.035)
	// Glass pane
	b.addBox(mnwsMatGlass, x0+frame, y0+0.14+frame, z1-0.015, x1-frame, y1-frame, z1-0.004)
}

// mnwsBuildNYC builds the iconic NYC corner sidewalk newsstand kiosk.
func mnwsBuildNYC(b *mnwsBuilder, rng *mnwsRNG, w, d, h float64) {
	hw := 0.5 * w
	hd := 0.5 * d
	wallT := 0.08
	plinthH := 0.12
	counterY := math.Min(0.96, 0.37*h)
	canopyY := h - 0.38
	if canopyY < counterY+0.85 {
		canopyY = counterY + 0.85
	}

	// 1. Sidewalk curb plinth & dark recessed kickplate
	b.addBox(mnwsMatDark, -hw-0.03, 0, -hd-0.03, hw+0.03, plinthH, hd+0.03)
	// Interior floor slab
	b.addBox(mnwsMatCounter, -hw+wallT, plinthH, -hd+wallT, hw-wallT, plinthH+0.04, hd-wallT)

	// 2. Main steel kiosk enclosure: back wall, left/right side walls, lower front wall
	b.addBox(mnwsMatBody, -hw, plinthH, -hd, hw, canopyY, -hd+wallT)                         // back wall
	b.addBox(mnwsMatBody, -hw, plinthH, -hd, -hw+wallT, canopyY, hd)                         // left wall
	b.addBox(mnwsMatBody, hw-wallT, plinthH, -hd, hw, canopyY, hd)                           // right wall
	b.addBox(mnwsMatBody, -hw, plinthH, hd-wallT, hw, counterY, hd)                          // lower front wall
	b.addBox(mnwsMatBody, -hw, canopyY-0.28, hd-wallT, hw, canopyY, hd)                      // upper front header wall
	b.addBox(mnwsMatDark, -hw+wallT, canopyY-0.30, hd-0.14, hw-wallT, canopyY-0.18, hd+0.02) // retracted roll-up shutter box

	// Corner steel bumper guards & vertical pilasters
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - 0.02)
			cz := sz * (hd - 0.02)
			b.addBox(mnwsMatTrim, cx-0.035, plinthH, cz-0.035, cx+0.035, canopyY, cz+0.035)
		}
	}

	// Decorative steel wainscoting ribs along lower front and sides
	ribCount := 6
	for i := 1; i < ribCount; i++ {
		rx := -hw + float64(i)*w/float64(ribCount)
		b.addBox(mnwsMatTrim, rx-0.01, plinthH+0.06, hd-0.002, rx+0.01, counterY-0.06, hd+0.015)
	}

	// 3. Open serving window framing, stainless serving counter & interior props
	winHalfW := hw - 0.24
	if winHalfW < 0.4 {
		winHalfW = hw * 0.7
	}
	// Front side piers flanking the serving window
	b.addBox(mnwsMatBody, -hw+wallT, counterY, hd-wallT, -winHalfW, canopyY-0.28, hd)
	b.addBox(mnwsMatBody, winHalfW, counterY, hd-wallT, hw-wallT, canopyY-0.28, hd)
	// Aluminum window jambs & mullion
	b.addBox(mnwsMatTrim, -winHalfW, counterY, hd-0.05, -winHalfW+0.04, canopyY-0.28, hd+0.02)
	b.addBox(mnwsMatTrim, winHalfW-0.04, counterY, hd-0.05, winHalfW, canopyY-0.28, hd+0.02)
	// Protruding stainless serving counter
	b.addBox(mnwsMatCounter, -winHalfW-0.06, counterY, hd-0.22, winHalfW+0.06, counterY+0.055, hd+0.24)
	b.addBox(mnwsMatTrim, -winHalfW-0.06, counterY-0.015, hd+0.22, winHalfW+0.06, counterY+0.055, hd+0.255)

	// Countertop cash register & candy/gum display tray
	mnwsAddCashRegister(b, winHalfW-0.30, counterY+0.055, hd-0.02, false)
	// Small snack/candy display rack on left side of counter
	b.addBox(mnwsMatTrim, -winHalfW+0.10, counterY+0.055, hd-0.08, -winHalfW+0.44, counterY+0.12, hd+0.12)
	for i := 0; i < 4; i++ {
		px := -winHalfW + 0.14 + float64(i)*0.075
		b.addBox(rng.pickMagMat(), px, counterY+0.12, hd-0.04, px+0.055, counterY+0.21, hd+0.08)
	}

	// Interior dark back shelving + illuminated ceiling fluorescent lamp + hanging drink cooler
	b.addBox(mnwsMatDark, -hw+wallT, plinthH+0.04, -hd+wallT, hw-wallT, canopyY-0.04, -hd+wallT+0.02)
	for _, sy := range []float64{counterY + 0.18, counterY + 0.56} {
		if sy < canopyY-0.45 {
			b.addBox(mnwsMatCounter, -hw+wallT+0.04, sy, -hd+wallT+0.02, hw-wallT-0.04, sy+0.025, -hd+wallT+0.28)
			mnwsAddMagazineRow(b, rng, -hw+wallT+0.08, hw-wallT-0.08, sy+0.025, -hd+wallT+0.14, -0.10, 0)
		}
	}
	// Illuminated interior ceiling lamp
	b.addBox(mnwsMatTrim, -0.42*w, canopyY-0.08, -0.12, 0.42*w, canopyY-0.02, 0.16)
	b.addBox(mnwsMatSign, -0.38*w, canopyY-0.11, -0.08, 0.38*w, canopyY-0.075, 0.12)

	// Chilled drink cooler inside right side visible through window
	coolerW := math.Min(0.58, 0.24*w)
	mnwsAddDrinkCooler(b, rng, hw-wallT-coolerW-0.04, plinthH+0.04, -hd+wallT+0.06, hw-wallT-0.04, math.Min(canopyY-0.18, counterY+0.88), -hd+wallT+0.46)

	// 4. Side glazed illuminated poster vitrines on left and right exterior walls
	for _, side := range []float64{-1, 1} {
		sx0 := side * hw
		sx1 := sx0 + side*0.07
		if sx0 > sx1 {
			sx0, sx1 = sx1, sx0
		}
		vz0, vz1 := -hd+0.22, hd-0.22
		vy0, vy1 := plinthH+0.34, canopyY-0.26
		if vz1-vz0 > 0.3 && vy1-vy0 > 0.5 {
			b.addBox(mnwsMatTrim, sx0, vy0, vz0, sx1, vy1, vz1)
			insetX0, insetX1 := sx0+0.01, sx1-0.01
			if side < 0 {
				b.addBox(mnwsMatSign, insetX0-0.01, vy0+0.06, vz0+0.06, insetX0+0.02, vy1-0.06, vz1-0.06)
				b.addBox(mnwsMatGlass, sx0-0.008, vy0+0.05, vz0+0.05, sx0+0.005, vy1-0.05, vz1-0.05)
			} else {
				b.addBox(mnwsMatSign, insetX1-0.02, vy0+0.06, vz0+0.06, insetX1+0.01, vy1-0.06, vz1-0.06)
				b.addBox(mnwsMatGlass, sx1-0.005, vy0+0.05, vz0+0.05, sx1+0.008, vy1-0.05, vz1-0.05)
			}
		}
	}

	// 5. Cantilevered overhanging canopy with backlit sign box
	canopyOverhangFront := 0.68
	canopyOverhangSide := 0.22
	canopyOverhangBack := 0.14
	cx0, cx1 := -hw-canopyOverhangSide, hw+canopyOverhangSide
	cz0, cz1 := -hd-canopyOverhangBack, hd+canopyOverhangFront

	// Main roof deck & slight upper crown
	b.addBox(mnwsMatRoof, cx0, canopyY, cz0, cx1, h-0.06, cz1)
	b.addBox(mnwsMatTrim, cx0-0.02, h-0.06, cz0-0.02, cx1+0.02, h, cz1+0.02)
	b.addBox(mnwsMatTrim, cx0-0.01, canopyY-0.03, cz0-0.01, cx1+0.01, canopyY+0.02, cz1+0.01)

	// Angled steel cantilever support brackets under front overhang
	for _, sx := range []float64{-hw + 0.12, hw - 0.12} {
		b.addOrientedBox(mnwsMatTrim, sx, canopyY-0.16, hd+0.26, 0.025, 0.03, 0.34, 0.55, 0)
	}

	// Backlit front fascia sign box + side sign panels
	signY0 := canopyY + 0.05
	signY1 := h - 0.09
	b.addBox(mnwsMatTrim, cx0+0.08, signY0-0.02, cz1-0.01, cx1-0.08, signY1+0.02, cz1+0.04)
	b.addBox(mnwsMatSign, cx0+0.13, signY0, cz1+0.02, cx1-0.13, signY1, cz1+0.052)
	// Side illuminated strips on canopy fascia
	b.addBox(mnwsMatSign, cx0-0.012, signY0+0.02, -hd+0.12, cx0+0.01, signY1-0.02, cz1-0.12)
	b.addBox(mnwsMatSign, cx1-0.01, signY0+0.02, -hd+0.12, cx1+0.012, signY1-0.02, cz1-0.12)

	// 6. Tiered angled front magazine & newspaper display racks
	rackW := w - 0.16
	rackX0 := -0.5 * rackW
	rackX1 := 0.5 * rackW
	rackDepth := 0.44
	// Lower bin base on sidewalk in front of kiosk
	b.addBox(mnwsMatBody, rackX0, 0, hd, rackX1, 0.24, hd+rackDepth)
	b.addBox(mnwsMatTrim, rackX0-0.02, 0.24, hd, rackX1+0.02, 0.27, hd+rackDepth+0.02)

	// Left and right lower newspaper bins with folded newspaper stacks
	binSplit := 0.26 * rackW
	mnwsAddNewspaperStack(b, rng, rackX0+0.18, 0.27, hd+0.22, 0.28, 0.22, 6)
	mnwsAddNewspaperStack(b, rng, rackX1-0.18, 0.27, hd+0.22, 0.28, 0.22, 7)

	// 3-tier angled magazine rack across the center front span
	magX0 := rackX0 + binSplit
	magX1 := rackX1 - binSplit
	if magX1-magX0 < 0.6 {
		magX0, magX1 = rackX0+0.06, rackX1-0.06
	}
	// Side cheeks of the angled rack
	b.addBox(mnwsMatBody, magX0-0.03, 0.24, hd, magX0, counterY-0.04, hd+rackDepth-0.04)
	b.addBox(mnwsMatBody, magX1, 0.24, hd, magX1+0.03, counterY-0.04, hd+rackDepth-0.04)

	tiers := 3
	for t := 0; t < tiers; t++ {
		frac := float64(t) / float64(tiers)
		ty := 0.28 + frac*(counterY-0.36)
		tz := hd + rackDepth - 0.10 - frac*(rackDepth-0.16)
		// Shelf ledge & aluminum retaining lip
		b.addBox(mnwsMatCounter, magX0, ty-0.02, tz-0.08, magX1, ty, tz+0.06)
		b.addBox(mnwsMatTrim, magX0, ty, tz+0.045, magX1, ty+0.045, tz+0.065)
		// Stock colorful tilted magazines
		mnwsAddMagazineRow(b, rng, magX0+0.03, magX1-0.03, ty, tz, -0.26, 0)
	}
}

// mnwsBuildParisian builds an ornate Haussmannian dark-green octagonal cast-iron Parisian kiosque.
func mnwsBuildParisian(b *mnwsBuilder, rng *mnwsRNG, w, d, h float64) {
	// Octagonal footprint inscribed in min(w, d)
	radius := 0.5 * math.Min(w, d)
	if radius < 0.75 {
		radius = 0.75
	}
	// Rotate octagon by pi/8 so flat facets align cleanly with +Z (front), -Z, +X, -X.
	angOff := math.Pi / 8.0
	apothem := radius * math.Cos(angOff)
	sideLen := 2.0 * radius * math.Sin(angOff)

	plinthH := 0.16
	bodyTopY := 0.62 * h
	corniceY := bodyTopY + 0.14
	domeBaseY := corniceY + 0.18
	domeTopY := 0.89 * h
	finialTopY := h
	counterY := math.Min(0.94, 0.34*bodyTopY+0.12)

	// 1. Stepped octagonal cast-iron & stone plinth
	b.addFrustum(mnwsMatDark, 0, 0, 0, 0.08, radius+0.12, radius+0.10, 8, angOff, true, true)
	b.addFrustum(mnwsMatBody, 0, 0, 0.08, plinthH, radius+0.06, radius+0.03, 8, angOff, false, true)

	// 2. Main octagonal cast-iron drum (recessed slightly so pilasters & vitrines stand proud)
	b.addFrustum(mnwsMatBody, 0, 0, plinthH, bodyTopY, radius-0.04, radius-0.04, 8, angOff, false, true)

	// 8 ornate fluted cast-iron corner pilasters with molded bases and capitals
	for i := 0; i < 8; i++ {
		a := angOff + 2*math.Pi*float64(i)/8.0
		px := (radius - 0.01) * math.Cos(a)
		pz := (radius - 0.01) * math.Sin(a)
		b.addCylinder(mnwsMatBody, px, pz, plinthH, bodyTopY, 0.065, 10)
		// Base collar & brass ring
		b.addFrustum(mnwsMatTrim, px, pz, plinthH, plinthH+0.10, 0.085, 0.072, 10, 0, true, true)
		b.addFrustum(mnwsMatTrim, px, pz, bodyTopY-0.12, bodyTopY, 0.070, 0.095, 10, 0, true, true)
	}

	// 3. Facets around the octagon:
	// Angle for facet i normal: aFacet = (i+0.5)*pi/4 + pi/8? Wait:
	// Vertices are at angOff + i*pi/4 = pi/8, 3pi/8, 5pi/8, 7pi/8, 9pi/8, 11pi/8, 13pi/8, 15pi/8.
	// Midpoint angles of facets are at i*pi/4 + pi/4 = pi/4, pi/2 (+Z!), 3pi/4, pi, 5pi/4, 3pi/2 (-Z), 7pi/4, 0 (+X).
	// Specifically:
	//   facet 1 -> angle pi/2 (+Z front open serving counter)
	//   facet 0 -> angle pi/4 (front-right exterior magazine rack)
	//   facet 2 -> angle 3pi/4 (front-left exterior magazine rack)
	//   facets 3,4,5,6,7 -> glazed backlit poster vitrines
	for i := 0; i < 8; i++ {
		midA := float64(i+1) * math.Pi / 4.0
		nx, nz := math.Cos(midA), math.Sin(midA)
		// Yaw so local +Z points along (nx, nz):
		// In addOrientedBox, local +Z maps to (+sin(yaw), +cos(yaw)), so yaw = atan2(nx, nz).
		yaw := math.Atan2(nx, nz)
		fcx := apothem * nx
		fcz := apothem * nz

		switch i {
		case 1:
			// Front (+Z) open serving counter facet
			// Dark recessed counter opening
			b.addOrientedBox(mnwsMatDark, fcx-0.06*nx, 0.5*(counterY+bodyTopY-0.22), fcz-0.06*nz,
				0.42*sideLen, 0.5*(bodyTopY-0.22-counterY), 0.08, 0, yaw)
			// Molded serving counter ledge
			b.addOrientedBox(mnwsMatCounter, fcx+0.12*nx, counterY, fcz+0.12*nz,
				0.48*sideLen, 0.032, 0.18, 0, yaw)
			b.addOrientedBox(mnwsMatTrim, fcx+0.28*nx, counterY, fcz+0.28*nz,
				0.49*sideLen, 0.036, 0.018, 0, yaw)
			// Stacked newspapers & magazines on the open counter
			mnwsAddNewspaperStack(b, rng, fcx-0.18, counterY+0.032, fcz+0.14, 0.26, 0.20, 5)
			mnwsAddMagazineRow(b, rng, fcx+0.02, fcx+0.42*sideLen, counterY+0.032, fcz+0.10, -0.22, 0)
			// Pendant lamp globe hanging inside the front opening
			b.addCylinder(mnwsMatTrim, fcx-0.02*nx, fcz-0.02*nz, bodyTopY-0.36, bodyTopY-0.18, 0.012, 8)
			b.addSphere(mnwsMatSign, fcx-0.02*nx, bodyTopY-0.42, fcz-0.02*nz, 0.085, 8, 12)
			// Lower tiered front magazine shelf below counter
			b.addOrientedBox(mnwsMatBody, fcx+0.10*nx, 0.5*(plinthH+counterY-0.06), fcz+0.10*nz,
				0.44*sideLen, 0.5*(counterY-0.06-plinthH), 0.10, 0, yaw)
			mnwsAddMagazineRow(b, rng, -0.36*sideLen, 0.36*sideLen, plinthH+0.18, fcz+0.22, -0.25, 0)

		case 0, 2:
			// Flanking front-right and front-left angled magazine & broadsheet display racks
			// Dado panel + 3 stepped magazine shelves rotated to facet normal
			for t := 0; t < 3; t++ {
				ty := plinthH + 0.20 + float64(t)*0.34
				off := 0.18 - float64(t)*0.03
				b.addOrientedBox(mnwsMatTrim, fcx+off*nx, ty-0.02, fcz+off*nz, 0.42*sideLen, 0.018, 0.08, 0, yaw)
				// Stock 3 magazines along this angled facet
				for m := -1; m <= 1; m++ {
					tx := -nz // tangent vector along facet
					tz := nx
					mx := fcx + (off+0.01)*nx + float64(m)*0.22*tx
					mz := fcz + (off+0.01)*nz + float64(m)*0.22*tz
					b.addOrientedBox(rng.pickMagMat(), mx, ty+0.12, mz, 0.085, 0.12, 0.012, -0.24, yaw)
				}
			}
			// Upper glazed transom above side rack
			b.addOrientedBox(mnwsMatTrim, fcx+0.03*nx, bodyTopY-0.46, fcz+0.03*nz, 0.40*sideLen, 0.32, 0.035, 0, yaw)
			b.addOrientedBox(mnwsMatSign, fcx+0.04*nx, bodyTopY-0.46, fcz+0.04*nz, 0.34*sideLen, 0.26, 0.02, 0, yaw)
			b.addOrientedBox(mnwsMatGlass, fcx+0.055*nx, bodyTopY-0.46, fcz+0.055*nz, 0.35*sideLen, 0.27, 0.008, 0, yaw)

		default:
			// Glazed backlit Parisian poster display vitrines on the 5 side/rear facets
			vitY := 0.5 * (plinthH + 0.38 + bodyTopY - 0.16)
			vitHalfH := 0.5 * (bodyTopY - 0.16 - (plinthH + 0.38))
			b.addOrientedBox(mnwsMatTrim, fcx+0.024*nx, vitY, fcz+0.024*nz, 0.41*sideLen, vitHalfH, 0.04, 0, yaw)
			b.addOrientedBox(mnwsMatSign, fcx+0.048*nx, vitY, fcz+0.048*nz, 0.35*sideLen, vitHalfH-0.06, 0.02, 0, yaw)
			b.addOrientedBox(mnwsMatGlass, fcx+0.062*nx, vitY, fcz+0.062*nz, 0.36*sideLen, vitHalfH-0.05, 0.008, 0, yaw)
			// Recessed decorative cast-iron lower dado panel
			b.addOrientedBox(mnwsMatTrim, fcx+0.02*nx, plinthH+0.19, fcz+0.02*nz, 0.38*sideLen, 0.13, 0.025, 0, yaw)
		}
	}

	// 4. Molded octagonal cornice eaves, illuminated frieze & scalloped decorative cresting
	eaveR := radius + 0.32
	b.addFrustum(mnwsMatBody, 0, 0, bodyTopY, corniceY, radius+0.06, eaveR, 8, angOff, true, true)
	b.addFrustum(mnwsMatTrim, 0, 0, corniceY-0.03, corniceY+0.02, eaveR+0.02, eaveR+0.02, 8, angOff, false, true)
	// Illuminated octagonal marquee frieze band
	b.addFrustum(mnwsMatSign, 0, 0, corniceY+0.02, domeBaseY-0.03, eaveR-0.06, eaveR-0.06, 8, angOff, false, true)
	b.addFrustum(mnwsMatTrim, 0, 0, domeBaseY-0.03, domeBaseY, eaveR-0.02, eaveR-0.02, 8, angOff, false, true)

	// Ornate scalloped cast-iron cresting finials around all 8 eaves edges
	eaveApothem := eaveR * math.Cos(angOff)
	eaveSide := 2.0 * eaveR * math.Sin(angOff)
	for i := 0; i < 8; i++ {
		midA := float64(i+1) * math.Pi / 4.0
		nx, nz := math.Cos(midA), math.Sin(midA)
		tx, tz := -nz, nx
		yaw := math.Atan2(nx, nz)
		// 5 scalloped ornamental arches/finials per facet edge
		for k := -2; k <= 2; k++ {
			fx := eaveApothem*nx + float64(k)*(eaveSide/5.2)*tx
			fz := eaveApothem*nz + float64(k)*(eaveSide/5.2)*tz
			b.addOrientedBox(mnwsMatTrim, fx, domeBaseY+0.09, fz, 0.045, 0.09, 0.015, 0, yaw)
			b.addSphere(mnwsMatTrim, fx, domeBaseY+0.19, fz, 0.024, 6, 8)
		}
	}

	// 5. Scalloped domed cupola roof (smooth multi-ring bell-curve profile) + 8 standing-seam ribs
	domeRings := 7
	domeH := domeTopY - domeBaseY
	prevY := domeBaseY
	prevR := eaveR - 0.08
	for r := 1; r <= domeRings; r++ {
		t := float64(r) / float64(domeRings)
		// Classic ogee/bell cupola curve
		curY := domeBaseY + domeH*t
		curR := (eaveR - 0.08) * math.Pow(math.Cos(0.5*math.Pi*t), 0.72)
		if curR < 0.14 {
			curR = 0.14
		}
		b.addFrustum(mnwsMatRoof, 0, 0, prevY, curY, prevR, curR, 8, angOff, false, r == domeRings)
		// Raised decorative brass/cast-iron standing seam beads along the 8 octagon vertices
		for v := 0; v < 8; v++ {
			a := angOff + 2*math.Pi*float64(v)/8.0
			midR := 0.5*(prevR+curR) + 0.025
			midY := 0.5 * (prevY + curY)
			b.addSphere(mnwsMatTrim, midR*math.Cos(a), midY, midR*math.Sin(a), 0.028, 6, 8)
		}
		prevY = curY
		prevR = curR
	}

	// 6. Crown finial spire at apex
	spireH := finialTopY - domeTopY
	b.addFrustum(mnwsMatTrim, 0, 0, domeTopY, domeTopY+0.25*spireH, 0.16, 0.09, 8, angOff, true, true)
	b.addSphere(mnwsMatTrim, 0, domeTopY+0.38*spireH, 0, 0.085, 8, 10)
	b.addFrustum(mnwsMatTrim, 0, 0, domeTopY+0.44*spireH, finialTopY, 0.045, 0.008, 8, angOff, false, true)
}

// mnwsBuildTokyo builds a compact sleek commuter station kiosk booth.
func mnwsBuildTokyo(b *mnwsBuilder, rng *mnwsRNG, w, d, h float64) {
	hw := 0.5 * w
	hd := 0.5 * d
	wallT := 0.065
	plinthH := 0.09
	counterY := math.Min(0.90, 0.38*h)
	headerY := h - 0.36
	if headerY < counterY+0.80 {
		headerY = counterY + 0.80
	}

	// 1. Low brushed-steel station kickplate & floor
	b.addBox(mnwsMatDark, -hw-0.015, 0, -hd-0.015, hw+0.015, plinthH, hd+0.015)
	b.addBox(mnwsMatCounter, -hw+wallT, plinthH, -hd+wallT, hw-wallT, plinthH+0.03, hd-wallT)

	// 2. Modular commuter kiosk shell (sleek charcoal steel + crisp anodized aluminum trim)
	b.addBox(mnwsMatBody, -hw, plinthH, -hd, hw, headerY, -hd+wallT) // back wall
	b.addBox(mnwsMatBody, -hw, plinthH, -hd, -hw+wallT, headerY, hd) // left wall
	b.addBox(mnwsMatBody, hw-wallT, plinthH, -hd, hw, headerY, hd)   // right wall
	b.addBox(mnwsMatBody, -hw, plinthH, hd-wallT, hw, counterY, hd)  // lower front apron

	// Horizontal aluminum architectural reveal strips on side walls
	for _, ry := range []float64{counterY, 0.5 * (counterY + headerY), headerY - 0.06} {
		b.addBox(mnwsMatTrim, -hw-0.01, ry-0.015, -hd, -hw+0.01, ry+0.015, hd)
		b.addBox(mnwsMatTrim, hw-0.01, ry-0.015, -hd, hw+0.01, ry+0.015, hd)
	}

	// Clean aluminum corner columns
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - 0.02)
			cz := sz * (hd - 0.02)
			b.addBox(mnwsMatTrim, cx-0.03, plinthH, cz-0.03, cx+0.03, headerY, cz+0.03)
		}
	}

	// 3. Layout split along front width:
	// Left ~65%: open commuter serving counter + lower neat tiered manga/magazine shelves
	// Right ~35%: tall built-in glass-front chilled beverage showcase cooler
	coolerW := math.Min(0.76, 0.34*w)
	splitX := hw - wallT - coolerW - 0.04

	// Integrated chilled beverage cooler on right bay
	mnwsAddDrinkCooler(b, rng, splitX+0.04, plinthH, -hd+wallT+0.06, hw-wallT, headerY-0.04, hd+0.04)

	// Serving counter on left/center bay
	b.addBox(mnwsMatCounter, -hw+wallT, counterY, hd-0.28, splitX, counterY+0.05, hd+0.16)
	b.addBox(mnwsMatTrim, -hw+wallT, counterY-0.01, hd+0.145, splitX, counterY+0.05, hd+0.17)

	// Modern POS cash register + IC transit card reader on right side of serving counter
	mnwsAddCashRegister(b, splitX-0.34, counterY+0.05, hd-0.06, true)

	// Neat interior back shelving stocked with magazines/snacks & bright overhead LED ceiling strip
	b.addBox(mnwsMatCounter, -hw+wallT, plinthH+0.03, -hd+wallT, splitX, headerY-0.04, -hd+wallT+0.02)
	for _, sy := range []float64{counterY + 0.12, counterY + 0.44, counterY + 0.76} {
		if sy < headerY-0.28 {
			b.addBox(mnwsMatTrim, -hw+wallT+0.03, sy, -hd+wallT+0.02, splitX-0.03, sy+0.02, -hd+wallT+0.24)
			mnwsAddMagazineRow(b, rng, -hw+wallT+0.06, splitX-0.06, sy+0.02, -hd+wallT+0.12, -0.08, 0)
		}
	}
	// Bright interior overhead LED light panel
	b.addBox(mnwsMatTrim, -hw+0.18, headerY-0.06, -0.14, splitX-0.12, headerY-0.01, 0.14)
	b.addBox(mnwsMatSign, -hw+0.22, headerY-0.085, -0.10, splitX-0.16, headerY-0.055, 0.10)

	// 4. Neat tiered manga & magazine shelves along the lower front apron (left/center)
	rackX0 := -hw + 0.08
	rackX1 := splitX - 0.04
	rackD := 0.30
	// Clean brushed-aluminum rack frame
	b.addBox(mnwsMatTrim, rackX0-0.02, plinthH, hd, rackX0, counterY-0.02, hd+rackD)
	b.addBox(mnwsMatTrim, rackX1, plinthH, hd, rackX1+0.02, counterY-0.02, hd+rackD)
	b.addBox(mnwsMatBody, rackX0, plinthH, hd, rackX1, plinthH+0.10, hd+rackD)

	// 3 neat sloped manga/magazine tiers
	for t := 0; t < 3; t++ {
		frac := float64(t) / 3.0
		ty := plinthH + 0.12 + frac*(counterY-plinthH-0.24)
		tz := hd + rackD - 0.07 - frac*(rackD-0.12)
		b.addBox(mnwsMatCounter, rackX0, ty-0.015, tz-0.06, rackX1, ty, tz+0.05)
		b.addBox(mnwsMatGlass, rackX0, ty, tz+0.04, rackX1, ty+0.045, tz+0.052) // clear acrylic retainer lip
		mnwsAddMagazineRow(b, rng, rackX0+0.02, rackX1-0.02, ty, tz, -0.20, 0)
	}

	// Neat folded newspaper stack on the left side of the counter
	mnwsAddNewspaperStack(b, rng, -hw+wallT+0.24, counterY+0.05, hd-0.02, 0.26, 0.20, 5)

	// 5. Overhead illuminated commuter header sign fascia
	fasciaOverhang := 0.28
	fx0, fx1 := -hw-0.06, hw+0.06
	fz0, fz1 := -hd-0.04, hd+fasciaOverhang
	b.addBox(mnwsMatRoof, fx0, headerY, fz0, fx1, h-0.04, fz1)
	b.addBox(mnwsMatTrim, fx0-0.01, h-0.04, fz0-0.01, fx1+0.01, h, fz1+0.01)
	// Full-width crisp illuminated front header signbox
	b.addBox(mnwsMatTrim, fx0+0.04, headerY+0.03, fz1-0.01, fx1-0.04, h-0.06, fz1+0.03)
	b.addBox(mnwsMatSign, fx0+0.08, headerY+0.06, fz1+0.015, fx1-0.08, h-0.09, fz1+0.042)
	// Side illuminated accent strips on header
	b.addBox(mnwsMatSign, fx0-0.01, headerY+0.08, -hd+0.12, fx0+0.01, h-0.11, fz1-0.08)
	b.addBox(mnwsMatSign, fx1-0.01, headerY+0.08, -hd+0.12, fx1+0.01, h-0.11, fz1-0.08)

	// Side commuter route / timetable display board on left exterior wall
	b.addBox(mnwsMatTrim, -hw-0.04, counterY+0.06, -0.36, -hw, headerY-0.14, 0.36)
	b.addBox(mnwsMatSign, -hw-0.048, counterY+0.10, -0.31, -hw-0.03, headerY-0.18, 0.31)
}

func mnwsBuild(opts mnwsOptions) (*scenemodel.Built, mnwsResult, error) {
	defW, defD, defH := mnwsDefaultDims(opts.style)
	w, d, h := opts.width, opts.depth, opts.height
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}

	b := mnwsNewBuilder()
	rng := mnwsNewRNG(opts.seed)

	switch opts.style {
	case "parisian":
		mnwsBuildParisian(b, rng, w, d, h)
	case "tokyo":
		mnwsBuildTokyo(b, rng, w, d, h)
	default:
		mnwsBuildNYC(b, rng, w, d, h)
	}

	// Ground strictly to y = 0.
	minY := math.Inf(1)
	for _, sub := range b.subs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sub := range b.subs {
			for i := range sub.positions {
				sub.positions[i].Y -= shift
			}
		}
	}

	pal := mnwsResolvePalette(opts.style, opts.lit)
	mats := [mnwsMatCount]scenemodel.Material{
		{
			Name:      "newsstand_body",
			BaseColor: math3d.Vec4{X: pal.bodyColor[0], Y: pal.bodyColor[1], Z: pal.bodyColor[2], W: 1},
			Roughness: pal.bodyRough,
			Metallic:  pal.bodyMetal,
		},
		{
			Name:      "newsstand_trim",
			BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1},
			Roughness: pal.trimRough,
			Metallic:  pal.trimMetal,
		},
		{
			Name:      "newsstand_roof",
			BaseColor: math3d.Vec4{X: pal.roofColor[0], Y: pal.roofColor[1], Z: pal.roofColor[2], W: 1},
			Roughness: pal.roofRough,
			Metallic:  pal.roofMetal,
		},
		{
			Name:      "newsstand_counter",
			BaseColor: math3d.Vec4{X: pal.counterColor[0], Y: pal.counterColor[1], Z: pal.counterColor[2], W: 1},
			Roughness: pal.counterRough,
			Metallic:  pal.counterMetal,
		},
		{
			Name:      "newsstand_glass",
			BaseColor: math3d.Vec4{X: pal.glassColor[0], Y: pal.glassColor[1], Z: pal.glassColor[2], W: 1},
			Roughness: pal.glassRough,
			Metallic:  pal.glassMetal,
		},
		{
			Name:      "newsstand_sign",
			BaseColor: math3d.Vec4{X: pal.signColor[0], Y: pal.signColor[1], Z: pal.signColor[2], W: 1},
			Roughness: 0.22,
			Metallic:  0.0,
			Emissive:  math3d.Vec3{X: pal.signEmissive[0], Y: pal.signEmissive[1], Z: pal.signEmissive[2]},
		},
		{
			Name:      "newsstand_paper",
			BaseColor: math3d.Vec4{X: pal.paperColor[0], Y: pal.paperColor[1], Z: pal.paperColor[2], W: 1},
			Roughness: 0.88,
			Metallic:  0.0,
		},
		{
			Name:      "newsstand_mag_red",
			BaseColor: math3d.Vec4{X: pal.magRed[0], Y: pal.magRed[1], Z: pal.magRed[2], W: 1},
			Roughness: 0.26,
			Metallic:  0.02,
		},
		{
			Name:      "newsstand_mag_blue",
			BaseColor: math3d.Vec4{X: pal.magBlue[0], Y: pal.magBlue[1], Z: pal.magBlue[2], W: 1},
			Roughness: 0.26,
			Metallic:  0.02,
		},
		{
			Name:      "newsstand_mag_yellow",
			BaseColor: math3d.Vec4{X: pal.magYellow[0], Y: pal.magYellow[1], Z: pal.magYellow[2], W: 1},
			Roughness: 0.26,
			Metallic:  0.02,
		},
		{
			Name:      "newsstand_mag_green",
			BaseColor: math3d.Vec4{X: pal.magGreen[0], Y: pal.magGreen[1], Z: pal.magGreen[2], W: 1},
			Roughness: 0.26,
			Metallic:  0.02,
		},
		{
			Name:      "newsstand_dark",
			BaseColor: math3d.Vec4{X: pal.darkColor[0], Y: pal.darkColor[1], Z: pal.darkColor[2], W: 1},
			Roughness: 0.72,
			Metallic:  0.22,
		},
	}

	parts := make([]scenemodel.Part, 0, mnwsMatCount)
	matNames := make([]string, 0, mnwsMatCount)
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i, sub := range b.subs {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[i],
		})
		matNames = append(matNames, mats[i].Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sub.indices) / 3
		for _, v := range sub.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("newsstand")
	if err := root.AddChild(node); err != nil {
		return nil, mnwsResult{}, fmt.Errorf("gen mesh newsstand: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"newsstand": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "newsstand",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	doc := mnwsResult{
		Style:     opts.style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mnwsCleanVec3(bMin),
		BoundsMax: mnwsCleanVec3(bMax),
	}
	return built, doc, nil
}

func mnwsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mnwsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshnewsstand-*.tmp")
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
