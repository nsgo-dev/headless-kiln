package meshv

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mvlnPresetViolin     = "violin"
	mvlnPresetViola      = "viola"
	mvlnPresetCello      = "cello"
	mvlnPresetDoubleBass = "doublebass"
	mvlnPresetBaroque    = "baroque"
	mvlnPresetElectric   = "electric"

	mvlnVarnishAmber    = "amber"
	mvlnVarnishCrimson  = "crimson"
	mvlnVarnishEbony    = "ebony"
	mvlnVarnishNatural  = "natural"
	mvlnVarnishSunburst = "sunburst"

	mvlnMinScale = 0.05
	mvlnMaxScale = 20.0
	mvlnEps      = 1e-12
)

var MeshviolinCommand = &clikit.Command{
	Name:    "meshviolin",
	Summary: "Generate procedural concert violin, viola, cello, double bass, baroque, and electric string instrument GLBs",
	Define:  mvlnDefine,
}

type mvlnOptions struct {
	Preset  string
	Scale   float64
	Bow     bool
	Stand   bool
	Strings int
	Varnish string
	Seed    int64
}

type mvlnReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Bow       bool       `json:"bow"`
	Stand     bool       `json:"stand"`
	Strings   int        `json:"strings"`
	Varnish   string     `json:"varnish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mvlnResult struct {
	clikit.Result
	mvlnReport
}

func mvlnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		bow      bool
		stand    bool
		stringsN int
		varnish  string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mvlnPresetViolin, "instrument `style`: violin, viola, cello, doublebass, baroque, or electric")
	fs.Float64Var(&scale, "scale", 1.0, "uniform `scale` factor (0.05..20.0)")
	fs.BoolVar(&bow, "bow", true, "include horsehair bow resting beside the instrument")
	fs.BoolVar(&stand, "stand", false, "include collapsible instrument stand")
	fs.IntVar(&stringsN, "strings", 4, "number of `strings` (4 or 5)")
	fs.StringVar(&varnish, "varnish", mvlnVarnishAmber, "varnish `finish`: amber, crimson, ebony, natural, or sunburst")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for subtle wood/peg/bow variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh violin takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh violin needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mvlnValidPreset(preset) {
			return clikit.Usagef("-style must be violin, viola, cello, doublebass, baroque, or electric, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mvlnMinScale || scale > mvlnMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.2f, %.1f], got %v", mvlnMinScale, mvlnMaxScale, scale)
		}

		if stringsN != 4 && stringsN != 5 {
			return clikit.Usagef("-strings must be 4 or 5, got %d", stringsN)
		}

		varnish = strings.ToLower(strings.TrimSpace(varnish))
		if !mvlnValidVarnish(varnish) {
			return clikit.Usagef("-varnish must be amber, crimson, ebony, natural, or sunburst, got %q", varnish)
		}

		opts := mvlnOptions{
			Preset:  preset,
			Scale:   scale,
			Bow:     bow,
			Stand:   stand,
			Strings: stringsN,
			Varnish: varnish,
			Seed:    seed,
		}

		rep, err := mvlnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvlnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshviolin"},
			mvlnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, varnish=%s, strings=%d, bow=%t, stand=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Varnish, rep.Strings, rep.Bow, rep.Stand,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mvlnValidPreset(p string) bool {
	switch p {
	case mvlnPresetViolin, mvlnPresetViola, mvlnPresetCello, mvlnPresetDoubleBass, mvlnPresetBaroque, mvlnPresetElectric:
		return true
	default:
		return false
	}
}

func mvlnValidVarnish(v string) bool {
	switch v {
	case mvlnVarnishAmber, mvlnVarnishCrimson, mvlnVarnishEbony, mvlnVarnishNatural, mvlnVarnishSunburst:
		return true
	default:
		return false
	}
}

type mvlnSpec struct {
	bodyLen        float64
	upperBoutW     float64
	waistW         float64
	lowerBoutW     float64
	ribDepth       float64
	archHeight     float64
	neckLen        float64
	neckWidthNut   float64
	neckWidthHeel  float64
	fingerboardLen float64
	pegboxLen      float64
	scrollRadius   float64
	bridgeT        float64
	bridgeHeight   float64
	bridgeWidth    float64
	tailpieceLen   float64
	endpinLen      float64
	hasEndpin      bool
	hasChinrest    bool
	hasFineTuners  bool
	hasFHoles      bool
	isElectric     bool
	isGamba        bool
	bowLen         float64
	bowCamber      float64
	bowStickRadius float64
}

func mvlnSpecForPreset(preset string) mvlnSpec {
	switch preset {
	case mvlnPresetViola:
		return mvlnSpec{
			bodyLen:        0.415,
			upperBoutW:     0.195,
			waistW:         0.132,
			lowerBoutW:     0.245,
			ribDepth:       0.039,
			archHeight:     0.017,
			neckLen:        0.150,
			neckWidthNut:   0.025,
			neckWidthHeel:  0.044,
			fingerboardLen: 0.305,
			pegboxLen:      0.088,
			scrollRadius:   0.023,
			bridgeT:        0.455,
			bridgeHeight:   0.036,
			bridgeWidth:    0.048,
			tailpieceLen:   0.128,
			hasChinrest:    true,
			hasFineTuners:  true,
			hasFHoles:      true,
			bowLen:         0.745,
			bowCamber:      0.015,
			bowStickRadius: 0.0042,
		}
	case mvlnPresetCello:
		return mvlnSpec{
			bodyLen:        0.755,
			upperBoutW:     0.345,
			waistW:         0.240,
			lowerBoutW:     0.440,
			ribDepth:       0.120,
			archHeight:     0.034,
			neckLen:        0.280,
			neckWidthNut:   0.034,
			neckWidthHeel:  0.064,
			fingerboardLen: 0.580,
			pegboxLen:      0.160,
			scrollRadius:   0.042,
			bridgeT:        0.460,
			bridgeHeight:   0.090,
			bridgeWidth:    0.090,
			tailpieceLen:   0.235,
			endpinLen:      0.300,
			hasEndpin:      true,
			hasChinrest:    false,
			hasFineTuners:  true,
			hasFHoles:      true,
			bowLen:         0.715,
			bowCamber:      0.016,
			bowStickRadius: 0.0052,
		}
	case mvlnPresetDoubleBass:
		return mvlnSpec{
			bodyLen:        1.120,
			upperBoutW:     0.510,
			waistW:         0.365,
			lowerBoutW:     0.675,
			ribDepth:       0.205,
			archHeight:     0.048,
			neckLen:        0.420,
			neckWidthNut:   0.046,
			neckWidthHeel:  0.092,
			fingerboardLen: 0.870,
			pegboxLen:      0.240,
			scrollRadius:   0.064,
			bridgeT:        0.450,
			bridgeHeight:   0.150,
			bridgeWidth:    0.155,
			tailpieceLen:   0.340,
			endpinLen:      0.220,
			hasEndpin:      true,
			hasChinrest:    false,
			hasFineTuners:  false,
			hasFHoles:      true,
			isGamba:        true,
			bowLen:         0.700,
			bowCamber:      0.018,
			bowStickRadius: 0.0062,
		}
	case mvlnPresetBaroque:
		return mvlnSpec{
			bodyLen:        0.355,
			upperBoutW:     0.166,
			waistW:         0.110,
			lowerBoutW:     0.206,
			ribDepth:       0.031,
			archHeight:     0.017,
			neckLen:        0.124,
			neckWidthNut:   0.025,
			neckWidthHeel:  0.040,
			fingerboardLen: 0.225,
			pegboxLen:      0.076,
			scrollRadius:   0.020,
			bridgeT:        0.455,
			bridgeHeight:   0.028,
			bridgeWidth:    0.041,
			tailpieceLen:   0.112,
			hasChinrest:    false,
			hasFineTuners:  false,
			hasFHoles:      true,
			bowLen:         0.680,
			bowCamber:      -0.010,
			bowStickRadius: 0.0038,
		}
	case mvlnPresetElectric:
		return mvlnSpec{
			bodyLen:        0.352,
			upperBoutW:     0.162,
			waistW:         0.104,
			lowerBoutW:     0.202,
			ribDepth:       0.026,
			archHeight:     0.006,
			neckLen:        0.132,
			neckWidthNut:   0.024,
			neckWidthHeel:  0.042,
			fingerboardLen: 0.270,
			pegboxLen:      0.078,
			scrollRadius:   0.019,
			bridgeT:        0.455,
			bridgeHeight:   0.032,
			bridgeWidth:    0.042,
			tailpieceLen:   0.110,
			hasChinrest:    true,
			hasFineTuners:  true,
			hasFHoles:      false,
			isElectric:     true,
			bowLen:         0.740,
			bowCamber:      0.014,
			bowStickRadius: 0.0039,
		}
	default: // mvlnPresetViolin
		return mvlnSpec{
			bodyLen:        0.356,
			upperBoutW:     0.168,
			waistW:         0.112,
			lowerBoutW:     0.208,
			ribDepth:       0.032,
			archHeight:     0.015,
			neckLen:        0.130,
			neckWidthNut:   0.024,
			neckWidthHeel:  0.042,
			fingerboardLen: 0.270,
			pegboxLen:      0.078,
			scrollRadius:   0.020,
			bridgeT:        0.455,
			bridgeHeight:   0.032,
			bridgeWidth:    0.042,
			tailpieceLen:   0.112,
			hasChinrest:    true,
			hasFineTuners:  true,
			hasFHoles:      true,
			bowLen:         0.745,
			bowCamber:      0.014,
			bowStickRadius: 0.0039,
		}
	}
}

type mvlnVec3 struct {
	x, y, z float64
}

func (v mvlnVec3) add(o mvlnVec3) mvlnVec3  { return mvlnVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mvlnVec3) sub(o mvlnVec3) mvlnVec3  { return mvlnVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mvlnVec3) scale(s float64) mvlnVec3 { return mvlnVec3{v.x * s, v.y * s, v.z * s} }
func (v mvlnVec3) dot(o mvlnVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mvlnVec3) cross(o mvlnVec3) mvlnVec3 {
	return mvlnVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mvlnVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mvlnVec3) norm() mvlnVec3 {
	l := v.len()
	if l < mvlnEps {
		return mvlnVec3{0, 1, 0}
	}
	return mvlnVec3{v.x / l, v.y / l, v.z / l}
}

type mvlnMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mvlnMeshBuf) addVertex(p, n mvlnVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	nn := n.norm()
	b.normals = append(b.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mvlnMeshBuf) addTri(p0, p1, p2 mvlnVec3, uv0, uv1, uv2 [2]float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < mvlnEps {
		return
	}
	nn := n.norm()
	i0 := b.addVertex(p0, nn, uv0[0], uv0[1])
	i1 := b.addVertex(p1, nn, uv1[0], uv1[1])
	i2 := b.addVertex(p2, nn, uv2[0], uv2[1])
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mvlnMeshBuf) addQuad(p0, p1, p2, p3 mvlnVec3) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < mvlnEps {
		n = p2.sub(p0).cross(p3.sub(p0))
	}
	if n.len() < mvlnEps {
		return
	}
	nn := n.norm()
	i0 := b.addVertex(p0, nn, 0, 0)
	i1 := b.addVertex(p1, nn, 1, 0)
	i2 := b.addVertex(p2, nn, 1, 1)
	i3 := b.addVertex(p3, nn, 0, 1)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

// addBox emits an axis-aligned box centered at c with full dimensions (sx, sy, sz).
func (b *mvlnMeshBuf) addBox(c mvlnVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := c.x-hx, c.x+hx
	y0, y1 := c.y-hy, c.y+hy
	z0, z1 := c.z-hz, c.z+hz

	// +Z front
	b.addQuad(mvlnVec3{x0, y0, z1}, mvlnVec3{x1, y0, z1}, mvlnVec3{x1, y1, z1}, mvlnVec3{x0, y1, z1})
	// -Z back
	b.addQuad(mvlnVec3{x1, y0, z0}, mvlnVec3{x0, y0, z0}, mvlnVec3{x0, y1, z0}, mvlnVec3{x1, y1, z0})
	// +X right
	b.addQuad(mvlnVec3{x1, y0, z1}, mvlnVec3{x1, y0, z0}, mvlnVec3{x1, y1, z0}, mvlnVec3{x1, y1, z1})
	// -X left
	b.addQuad(mvlnVec3{x0, y0, z0}, mvlnVec3{x0, y0, z1}, mvlnVec3{x0, y1, z1}, mvlnVec3{x0, y1, z0})
	// +Y top
	b.addQuad(mvlnVec3{x0, y1, z1}, mvlnVec3{x1, y1, z1}, mvlnVec3{x1, y1, z0}, mvlnVec3{x0, y1, z0})
	// -Y bottom
	b.addQuad(mvlnVec3{x0, y0, z0}, mvlnVec3{x1, y0, z0}, mvlnVec3{x1, y0, z1}, mvlnVec3{x0, y0, z1})
}

// addCylinder emits a tapered cylinder along the segment a -> b with radii rA and rB.
func (b *mvlnMeshBuf) addCylinder(a, end mvlnVec3, rA, rB float64, segs int, capEnds bool) {
	axis := end.sub(a)
	length := axis.len()
	if length < mvlnEps || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	ref := mvlnVec3{0, 0, 1}
	if math.Abs(dir.dot(ref)) > 0.9 {
		ref = mvlnVec3{1, 0, 0}
	}
	uAxis := dir.cross(ref).norm()
	vAxis := dir.cross(uAxis).norm()

	ringA := make([]mvlnVec3, segs)
	ringB := make([]mvlnVec3, segs)
	norms := make([]mvlnVec3, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		cs, sn := math.Cos(ang), math.Sin(ang)
		radDir := uAxis.scale(cs).add(vAxis.scale(sn))
		ringA[i] = a.add(radDir.scale(rA))
		ringB[i] = end.add(radDir.scale(rB))
		norms[i] = radDir
	}

	for i := range segs {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i0 := b.addVertex(ringA[i], norms[i], u0, 0)
		i1 := b.addVertex(ringA[j], norms[j], u1, 0)
		i2 := b.addVertex(ringB[j], norms[j], u1, 1)
		i3 := b.addVertex(ringB[i], norms[i], u0, 1)
		b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
	}

	if capEnds {
		if rA > mvlnEps {
			negDir := dir.scale(-1)
			cIdx := b.addVertex(a, negDir, 0.5, 0.5)
			for i := range segs {
				j := (i + 1) % segs
				i0 := b.addVertex(ringA[j], negDir, 0, 0)
				i1 := b.addVertex(ringA[i], negDir, 1, 0)
				b.indices = append(b.indices, cIdx, i0, i1)
			}
		}
		if rB > mvlnEps {
			cIdx := b.addVertex(end, dir, 0.5, 0.5)
			for i := range segs {
				j := (i + 1) % segs
				i0 := b.addVertex(ringB[i], dir, 0, 0)
				i1 := b.addVertex(ringB[j], dir, 1, 0)
				b.indices = append(b.indices, cIdx, i0, i1)
			}
		}
	}
}

// addTaperedPrism emits a 4-sided frustum connecting two rectangular cross-sections
// centered at cA and cB with half-extents (hxA, hzA) and (hxB, hzB).
func (b *mvlnMeshBuf) addTaperedPrism(cA mvlnVec3, hxA, hzA float64, cB mvlnVec3, hxB, hzB float64) {
	a0 := mvlnVec3{cA.x - hxA, cA.y, cA.z + hzA}
	a1 := mvlnVec3{cA.x + hxA, cA.y, cA.z + hzA}
	a2 := mvlnVec3{cA.x + hxA, cA.y, cA.z - hzA}
	a3 := mvlnVec3{cA.x - hxA, cA.y, cA.z - hzA}

	b0 := mvlnVec3{cB.x - hxB, cB.y, cB.z + hzB}
	b1 := mvlnVec3{cB.x + hxB, cB.y, cB.z + hzB}
	b2 := mvlnVec3{cB.x + hxB, cB.y, cB.z - hzB}
	b3 := mvlnVec3{cB.x - hxB, cB.y, cB.z - hzB}

	// Sides
	b.addQuad(a0, a1, b1, b0) // +Z
	b.addQuad(a1, a2, b2, b1) // +X
	b.addQuad(a2, a3, b3, b2) // -Z
	b.addQuad(a3, a0, b0, b3) // -X
	// Caps
	b.addQuad(a3, a2, a1, a0) // bottom
	b.addQuad(b0, b1, b2, b3) // top
}

// transform applies an affine rotation around X (tilt) and translation/scale to all vertices.
func (b *mvlnMeshBuf) rotateXAround(pivotY, pivotZ, angleRad float64) {
	if math.Abs(angleRad) < mvlnEps {
		return
	}
	cs, sn := math.Cos(angleRad), math.Sin(angleRad)
	for i := range b.positions {
		p := b.positions[i]
		dy := float64(p.Y) - pivotY
		dz := float64(p.Z) - pivotZ
		ny := dy*cs - dz*sn + pivotY
		nz := dy*sn + dz*cs + pivotZ
		b.positions[i] = math3d.Vec3{X: p.X, Y: float32(ny), Z: float32(nz)}

		n := b.normals[i]
		nny := float64(n.Y)*cs - float64(n.Z)*sn
		nnz := float64(n.Y)*sn + float64(n.Z)*cs
		b.normals[i] = math3d.Vec3{X: n.X, Y: float32(nny), Z: float32(nnz)}
	}
}

func (b *mvlnMeshBuf) scaleAndTranslate(scale float64, offset mvlnVec3) {
	for i := range b.positions {
		p := b.positions[i]
		b.positions[i] = math3d.Vec3{
			X: float32(float64(p.X)*scale + offset.x),
			Y: float32(float64(p.Y)*scale + offset.y),
			Z: float32(float64(p.Z)*scale + offset.z),
		}
	}
}

func (b *mvlnMeshBuf) mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.WithArea(b.positions, b.indices),
	})
}

type mvlnBuilders struct {
	spruce    mvlnMeshBuf // spruce top plate
	maple     mvlnMeshBuf // flamed maple back, ribs, neck, scroll, bridge, bow stick
	ebony     mvlnMeshBuf // fingerboard, pegs, tailpiece, chinrest, f-hole recesses, bow frog
	brass     mvlnMeshBuf // fine tuners, clamps, endpin, strings, bow hardware, electric knobs
	horsehair mvlnMeshBuf // bow horsehair ribbon & ivory tip
	stand     mvlnMeshBuf // collapsible metal stand
}

func (bs *mvlnBuilders) allInstrumentBufs() []*mvlnMeshBuf {
	return []*mvlnMeshBuf{&bs.spruce, &bs.maple, &bs.ebony, &bs.brass}
}

func (bs *mvlnBuilders) allBufs() []*mvlnMeshBuf {
	return []*mvlnMeshBuf{&bs.spruce, &bs.maple, &bs.ebony, &bs.brass, &bs.horsehair, &bs.stand}
}

// mvlnBoutHalfWidth returns the half-width of the violin family body at normalized
// longitudinal parameter t in [0, 1] (0 = bottom block, 1 = neck root).
func mvlnBoutHalfWidth(t float64, spec mvlnSpec) float64 {
	if t <= 0 || t >= 1 {
		return 0
	}
	lowerH := spec.lowerBoutW * 0.5
	waistH := spec.waistW * 0.5
	upperH := spec.upperBoutW * 0.5

	// Smoothly interpolate across lower bout, C-bout waist, and upper bout.
	// Lower bout: [0.00 .. 0.42], C-bout waist: [0.42 .. 0.63], Upper bout: [0.63 .. 1.00]
	switch {
	case t < 0.24:
		u := t / 0.24
		// Rounded elliptical bottom
		return lowerH * math.Sqrt(math.Max(0, 1.0-(1.0-u)*(1.0-u)))
	case t < 0.42:
		u := (t - 0.24) / (0.42 - 0.24)
		// Smooth ease toward lower C-bout corner, with slight corner flare
		s := u * u * (3 - 2*u)
		w := lowerH*(1-s) + (waistH*1.12)*s
		// Subtle bout corner point near t=0.41
		corner := math.Exp(-math.Pow((t-0.41)/0.022, 2)) * (lowerH * 0.045)
		return w + corner
	case t < 0.63:
		u := (t - 0.42) / (0.63 - 0.42)
		// Concave C-bout inward scoop centered at u=0.48
		scoop := math.Sin(u * math.Pi)
		base := (waistH*1.12)*(1-u) + (waistH*1.08)*u
		return base - scoop*(base-waistH)*1.05
	case t < 0.80:
		u := (t - 0.63) / (0.80 - 0.63)
		s := u * u * (3 - 2*u)
		w := (waistH*1.08)*(1-s) + upperH*s
		corner := math.Exp(-math.Pow((t-0.64)/0.022, 2)) * (upperH * 0.04)
		return w + corner
	default:
		u := (t - 0.80) / (1.0 - 0.80)
		if spec.isGamba {
			// Double bass gamba sloped shoulders
			return upperH * math.Pow(math.Max(0, 1.0-u), 0.72)
		}
		return upperH * math.Sqrt(math.Max(0, 1.0-u*u))
	}
}

// mvlnArchHeight returns the belly arch elevation at normalized (t in [0,1], u in [-1,1]).
func mvlnArchHeight(t, u float64, spec mvlnSpec) float64 {
	if t <= 0 || t >= 1 || math.Abs(u) >= 1 {
		return 0
	}
	longProfile := math.Sin(math.Pow(t, 0.88) * math.Pi)
	crossProfile := math.Cos(u * math.Pi * 0.5)
	return spec.archHeight * longProfile * crossProfile * crossProfile
}

// mvlnBuildAcousticBody builds the arched spruce top plate, arched flamed maple back plate,
// and figure-8 maple rib wall for acoustic presets.
func mvlnBuildAcousticBody(bs *mvlnBuilders, spec mvlnSpec, yBase float64) {
	const tSteps = 32
	const uSteps = 14
	halfRib := spec.ribDepth * 0.5

	// Precompute grid vertices for top (+Z) and back (-Z) plates.
	topGrid := make([][]mvlnVec3, tSteps+1)
	backGrid := make([][]mvlnVec3, tSteps+1)
	for ti := 0; ti <= tSteps; ti++ {
		t := float64(ti) / float64(tSteps)
		y := yBase + t*spec.bodyLen
		hw := mvlnBoutHalfWidth(t, spec)
		topGrid[ti] = make([]mvlnVec3, uSteps+1)
		backGrid[ti] = make([]mvlnVec3, uSteps+1)
		for ui := 0; ui <= uSteps; ui++ {
			u := -1.0 + 2.0*float64(ui)/float64(uSteps)
			x := u * hw
			arch := mvlnArchHeight(t, u, spec)
			topGrid[ti][ui] = mvlnVec3{x, y, halfRib + arch}
			backGrid[ti][ui] = mvlnVec3{x, y, -halfRib - arch*0.85}
		}
	}

	// Emit top spruce plate quads (+Z outward) and back maple plate quads (-Z outward).
	for ti := 0; ti < tSteps; ti++ {
		for ui := 0; ui < uSteps; ui++ {
			bs.spruce.addQuad(
				topGrid[ti][ui],
				topGrid[ti][ui+1],
				topGrid[ti+1][ui+1],
				topGrid[ti+1][ui],
			)
			bs.maple.addQuad(
				backGrid[ti][ui+1],
				backGrid[ti][ui],
				backGrid[ti+1][ui],
				backGrid[ti+1][ui+1],
			)
		}
	}

	// Emit side ribs around the right (+X, ui=uSteps) and left (-X, ui=0) perimeter.
	for ti := 0; ti < tSteps; ti++ {
		// Right rib (+X outward)
		rTop0 := topGrid[ti][uSteps]
		rTop1 := topGrid[ti+1][uSteps]
		rBack0 := backGrid[ti][uSteps]
		rBack1 := backGrid[ti+1][uSteps]
		bs.maple.addQuad(rBack0, rBack1, rTop1, rTop0)

		// Left rib (-X outward)
		lTop0 := topGrid[ti][0]
		lTop1 := topGrid[ti+1][0]
		lBack0 := backGrid[ti][0]
		lBack1 := backGrid[ti+1][0]
		bs.maple.addQuad(lTop0, lTop1, lBack1, lBack0)
	}
}

// mvlnBuildElectricBody builds a modern skeletonized electric violin body with a solid
// central tone-spine, sculpted open-frame outer bout rails, pickup bar, and control knobs.
func mvlnBuildElectricBody(bs *mvlnBuilders, spec mvlnSpec, yBase float64) {
	halfRib := spec.ribDepth * 0.5
	// Solid central spine (spruce-finished front cap + maple core)
	spineW := spec.waistW * 0.56
	bs.maple.addBox(mvlnVec3{0, yBase + spec.bodyLen*0.50, -halfRib * 0.25}, spineW, spec.bodyLen*0.92, spec.ribDepth*0.75)
	bs.spruce.addBox(mvlnVec3{0, yBase + spec.bodyLen*0.48, halfRib * 0.42}, spineW*0.92, spec.bodyLen*0.86, spec.ribDepth*0.36)

	// Sculpted skeletal outer bout rails (left and right tubular contours)
	const steps = 28
	railR := spec.ribDepth * 0.24
	for _, side := range []float64{-1, 1} {
		var prev mvlnVec3
		for i := 0; i <= steps; i++ {
			t := 0.04 + 0.92*float64(i)/float64(steps)
			y := yBase + t*spec.bodyLen
			hw := mvlnBoutHalfWidth(t, spec)
			// Asymmetric modern cutout on the right upper bout
			if side > 0 && t > 0.65 {
				hw *= 0.85
			}
			pt := mvlnVec3{side * hw, y, 0}
			if i > 0 {
				bs.maple.addCylinder(prev, pt, railR, railR, 8, true)
			}
			prev = pt
		}
		// Connect rail ends to central spine
		pBot := mvlnVec3{side * mvlnBoutHalfWidth(0.04, spec), yBase + 0.04*spec.bodyLen, 0}
		pTop := mvlnVec3{side * mvlnBoutHalfWidth(0.96, spec), yBase + 0.96*spec.bodyLen, 0}
		bs.maple.addCylinder(mvlnVec3{0, yBase + 0.04*spec.bodyLen, 0}, pBot, railR, railR, 8, true)
		bs.maple.addCylinder(mvlnVec3{0, yBase + 0.96*spec.bodyLen, 0}, pTop, railR, railR, 8, true)
	}

	// Magnetic pickup bar just above the bridge
	pickupY := yBase + (spec.bridgeT+0.075)*spec.bodyLen
	bs.ebony.addBox(mvlnVec3{0, pickupY, halfRib + 0.005}, spec.bridgeWidth*1.25, 0.016, 0.010)
	// Volume and tone brass knobs + output jack on lower right bout
	for i := range 2 {
		kx := spineW * 0.42
		ky := yBase + (0.16+float64(i)*0.09)*spec.bodyLen
		bs.brass.addCylinder(
			mvlnVec3{kx, ky, halfRib * 0.5},
			mvlnVec3{kx, ky, halfRib + 0.014},
			0.009, 0.008, 12, true,
		)
	}
	// 1/4" output jack at bottom right
	bs.brass.addCylinder(
		mvlnVec3{spineW * 0.35, yBase + 0.04*spec.bodyLen, -0.002},
		mvlnVec3{spineW * 0.48, yBase + 0.01*spec.bodyLen, -0.002},
		0.006, 0.006, 10, true,
	)
}

// mvlnBuildFHoles emits symmetric dark recessed S-shaped f-hole accents on the arched spruce top.
func mvlnBuildFHoles(bs *mvlnBuilders, spec mvlnSpec, yBase float64) {
	halfRib := spec.ribDepth * 0.5
	fLen := spec.bodyLen * 0.21
	fCenterT := spec.bridgeT
	xBase := spec.waistW * 0.31

	for _, side := range []float64{-1, 1} {
		const segs = 10
		var prev mvlnVec3
		for i := 0; i <= segs; i++ {
			s := float64(i) / float64(segs) // 0..1 bottom to top
			t := fCenterT + (s-0.5)*(fLen/spec.bodyLen)
			// Classic gentle S-curve converging slightly toward the upper bout
			xOff := xBase + (0.5-s)*spec.waistW*0.09 + math.Sin(s*2*math.Pi)*spec.waistW*0.028
			x := side * xOff
			hw := math.Max(mvlnBoutHalfWidth(t, spec), mvlnEps)
			u := math.Max(-0.95, math.Min(0.95, x/hw))
			z := halfRib + mvlnArchHeight(t, u, spec) + 0.0008
			pt := mvlnVec3{x, yBase + t*spec.bodyLen, z}
			if i > 0 {
				w := spec.bodyLen * 0.0075
				bs.ebony.addCylinder(prev, pt, w, w, 6, true)
			}
			prev = pt
		}
		// Upper and lower circular f-hole eyes
		for _, eye := range []struct {
			dt, dx, r float64
		}{
			{-0.5, 0.055, 0.0115},
			{0.5, -0.045, 0.0095},
		} {
			t := fCenterT + eye.dt*(fLen/spec.bodyLen)
			x := side * (xBase + eye.dx*spec.waistW)
			hw := math.Max(mvlnBoutHalfWidth(t, spec), mvlnEps)
			u := math.Max(-0.95, math.Min(0.95, x/hw))
			z := halfRib + mvlnArchHeight(t, u, spec)
			rad := spec.bodyLen * eye.r
			bs.ebony.addCylinder(
				mvlnVec3{x, yBase + t*spec.bodyLen, z - 0.001},
				mvlnVec3{x, yBase + t*spec.bodyLen, z + 0.0015},
				rad, rad, 10, true,
			)
		}
	}
}

// mvlnBuildNeckAndScroll emits the neck heel, maple neck shaft, ebony fingerboard, nut,
// pegbox, tuning pegs, and carved spiral scroll.
func mvlnBuildNeckAndScroll(bs *mvlnBuilders, spec mvlnSpec, yBase float64, numStrings int, rng *rand.Rand) (nutY, nutZ float64) {
	halfRib := spec.ribDepth * 0.5
	bodyTopY := yBase + spec.bodyLen
	neckTopY := bodyTopY + spec.neckLen

	// Neck heel block joining the upper bout
	bs.maple.addTaperedPrism(
		mvlnVec3{0, bodyTopY - spec.ribDepth*0.35, 0},
		spec.neckWidthHeel*0.46, halfRib*0.92,
		mvlnVec3{0, bodyTopY + spec.neckLen*0.14, halfRib * 0.22},
		spec.neckWidthHeel*0.42, halfRib*0.58,
	)

	// Main maple neck shaft
	neckDepthHeel := spec.neckWidthHeel * 0.48
	neckDepthNut := spec.neckWidthNut * 0.56
	bs.maple.addTaperedPrism(
		mvlnVec3{0, bodyTopY + spec.neckLen*0.08, halfRib * 0.45},
		spec.neckWidthHeel*0.44, neckDepthHeel*0.5,
		mvlnVec3{0, neckTopY, halfRib * 0.48},
		spec.neckWidthNut*0.48, neckDepthNut*0.5,
	)

	// Ebony fingerboard (cantilevered over the upper bout from bridge side up to nut)
	fbStartY := neckTopY - spec.fingerboardLen
	fbZBot := halfRib + spec.archHeight*1.05 + spec.bridgeHeight*0.24
	fbZTop := halfRib*0.48 + neckDepthNut*0.5 + spec.neckWidthNut*0.18
	fbThick := spec.neckWidthNut * 0.24
	bs.ebony.addTaperedPrism(
		mvlnVec3{0, fbStartY, fbZBot},
		spec.neckWidthHeel*0.56, fbThick*0.5,
		mvlnVec3{0, neckTopY, fbZTop},
		spec.neckWidthNut*0.52, fbThick*0.45,
	)

	// Ebony nut at top of fingerboard
	nutY = neckTopY + spec.neckWidthNut*0.10
	nutZ = fbZTop + fbThick*0.55
	bs.ebony.addBox(mvlnVec3{0, nutY, nutZ}, spec.neckWidthNut*1.08, spec.neckWidthNut*0.22, fbThick*0.65)

	// Pegbox (two side cheeks + back wall, angled slightly back)
	pbBotY := nutY
	pbTopY := pbBotY + spec.pegboxLen
	pbHalfW := spec.neckWidthNut * 0.52
	pbCheekW := spec.neckWidthNut * 0.16
	pbDepth := spec.neckWidthNut * 0.92
	pbZCenter := fbZTop - pbDepth*0.42

	// Left and right pegbox cheeks
	for _, side := range []float64{-1, 1} {
		bs.maple.addTaperedPrism(
			mvlnVec3{side * (pbHalfW - pbCheekW*0.5), pbBotY, pbZCenter},
			pbCheekW*0.5, pbDepth*0.5,
			mvlnVec3{side * (pbHalfW*0.85 - pbCheekW*0.5), pbTopY, pbZCenter - pbDepth*0.22},
			pbCheekW*0.45, pbDepth*0.42,
		)
	}
	// Pegbox back plate
	bs.maple.addTaperedPrism(
		mvlnVec3{0, pbBotY, pbZCenter - pbDepth*0.44},
		pbHalfW, pbCheekW*0.45,
		mvlnVec3{0, pbTopY, pbZCenter - pbDepth*0.58},
		pbHalfW*0.85, pbCheekW*0.42,
	)

	// Tuning pegs (4 or 5, alternating left/right)
	for i := range numStrings {
		frac := (float64(i) + 0.8) / (float64(numStrings) + 0.6)
		py := pbBotY + frac*spec.pegboxLen
		pz := pbZCenter - frac*pbDepth*0.20
		side := 1.0
		if i%2 == 0 {
			side = -1.0
		}
		shaftLen := spec.neckWidthNut * 1.45
		shaftR := spec.neckWidthNut * 0.13
		pStart := mvlnVec3{-side * pbHalfW * 1.05, py, pz}
		pEnd := mvlnVec3{side * (pbHalfW + shaftLen), py, pz}
		bs.ebony.addCylinder(pStart, pEnd, shaftR*0.75, shaftR, 8, true)

		// Decorative flattened oval peg head (slightly varied angle via seed)
		headCenter := pEnd.add(mvlnVec3{side * shaftR * 1.6, 0, 0})
		tilt := (rng.Float64()*2 - 1) * 0.35
		headH := spec.neckWidthNut * 0.78
		headW := spec.neckWidthNut * 0.56
		headT := spec.neckWidthNut * 0.22
		if spec.isGamba {
			// Double bass brass geared tuning machine button
			bs.brass.addCylinder(
				pEnd.sub(mvlnVec3{side * shaftR * 0.4, 0, 0}),
				headCenter.add(mvlnVec3{side * headT, 0, 0}),
				headW*0.48, headW*0.52, 10, true,
			)
		} else {
			// Classic ebony peg head
			hA := headCenter.add(mvlnVec3{0, -headH * 0.45 * math.Cos(tilt), -headH * 0.45 * math.Sin(tilt)})
			hB := headCenter.add(mvlnVec3{0, headH * 0.45 * math.Cos(tilt), headH * 0.45 * math.Sin(tilt)})
			bs.ebony.addCylinder(hA, hB, headW*0.44, headW*0.44, 10, true)
		}
	}

	// Carved spiral scroll volute at the top of the pegbox
	scrollCenter := mvlnVec3{0, pbTopY + spec.scrollRadius*0.75, pbZCenter - pbDepth*0.32}
	const spiralSteps = 22
	var prevPt mvlnVec3
	for i := 0; i <= spiralSteps; i++ {
		f := float64(i) / float64(spiralSteps)
		ang := -0.45*math.Pi + f*2.35*math.Pi
		r := spec.scrollRadius * (1.0 - 0.72*f)
		pt := mvlnVec3{
			0,
			scrollCenter.y + r*math.Sin(ang),
			scrollCenter.z + r*math.Cos(ang),
		}
		tubeW := spec.neckWidthNut * (0.48 - 0.16*f)
		if i > 0 {
			bs.maple.addCylinder(prevPt, pt, tubeW*0.58, tubeW*0.54, 10, true)
		}
		prevPt = pt
	}
	// Central scroll eye hub protruding slightly on ±X
	bs.maple.addCylinder(
		mvlnVec3{-spec.neckWidthNut * 0.58, scrollCenter.y, scrollCenter.z},
		mvlnVec3{spec.neckWidthNut * 0.58, scrollCenter.y, scrollCenter.z},
		spec.scrollRadius*0.28, spec.scrollRadius*0.28, 12, true,
	)

	return nutY, nutZ
}

// mvlnBuildBridgeTailpieceAndStrings emits the maple bridge, ebony tailpiece, fine tuners,
// chinrest, endpin/endbutton, and taut strings.
func mvlnBuildBridgeTailpieceAndStrings(bs *mvlnBuilders, spec mvlnSpec, yBase, nutY, nutZ float64, numStrings int) {
	halfRib := spec.ribDepth * 0.5
	bridgeY := yBase + spec.bridgeT*spec.bodyLen
	bellyZ := halfRib + mvlnArchHeight(spec.bridgeT, 0, spec)
	if spec.isElectric {
		bellyZ = halfRib * 0.60
	}

	// Maple bridge: two feet + waisted main body + arched top crown
	bridgeThick := spec.bridgeWidth * 0.13
	footW := spec.bridgeWidth * 0.28
	footH := spec.bridgeHeight * 0.22
	for _, side := range []float64{-1, 1} {
		bs.maple.addBox(
			mvlnVec3{side * spec.bridgeWidth * 0.34, bridgeY, bellyZ + footH*0.5},
			footW, bridgeThick, footH,
		)
	}
	bs.maple.addTaperedPrism(
		mvlnVec3{0, bridgeY - bridgeThick*0.45, bellyZ + footH + (spec.bridgeHeight-footH)*0.5},
		spec.bridgeWidth*0.42, (spec.bridgeHeight-footH)*0.5,
		mvlnVec3{0, bridgeY + bridgeThick*0.45, bellyZ + footH + (spec.bridgeHeight-footH)*0.5},
		spec.bridgeWidth*0.48, (spec.bridgeHeight-footH)*0.48,
	)
	bridgeTopZ := bellyZ + spec.bridgeHeight

	// Ebony tailpiece tapering down to bottom saddle
	tpTopY := yBase + spec.bodyLen*0.06 + spec.tailpieceLen
	tpBotY := yBase + spec.bodyLen*0.05
	tpTopZ := bellyZ + spec.bridgeHeight*0.46
	tpBotZ := halfRib + spec.archHeight*0.22 + 0.004
	if spec.isElectric {
		tpBotZ = halfRib * 0.62
	}
	tpThick := spec.bridgeWidth * 0.14
	bs.ebony.addTaperedPrism(
		mvlnVec3{0, tpBotY, tpBotZ},
		spec.bridgeWidth*0.26, tpThick*0.45,
		mvlnVec3{0, tpTopY, tpTopZ},
		spec.bridgeWidth*0.52, tpThick*0.50,
	)

	// Tailgut loop & ebony saddle/endbutton at bottom block
	bs.ebony.addBox(mvlnVec3{0, yBase + spec.bodyLen*0.015, halfRib * 0.72}, spec.bridgeWidth*0.62, spec.bodyLen*0.03, spec.ribDepth*0.25)
	bs.ebony.addCylinder(
		mvlnVec3{0, yBase, 0},
		mvlnVec3{0, yBase - spec.ribDepth*0.24, 0},
		spec.ribDepth*0.18, spec.ribDepth*0.14, 10, true,
	)

	// Optional telescoping endpin for cello and double bass
	if spec.hasEndpin && spec.endpinLen > 0 {
		collarR := spec.ribDepth * 0.16
		bs.ebony.addCylinder(
			mvlnVec3{0, yBase, 0},
			mvlnVec3{0, yBase - spec.ribDepth*0.30, 0},
			collarR, collarR*0.85, 12, true,
		)
		rodR := spec.ribDepth * 0.048
		bs.brass.addCylinder(
			mvlnVec3{0, yBase - spec.ribDepth*0.28, 0},
			mvlnVec3{0, yBase - spec.endpinLen, 0},
			rodR, rodR*0.82, 10, true,
		)
		// Rubber tip foot
		bs.ebony.addCylinder(
			mvlnVec3{0, yBase - spec.endpinLen + rodR*2.2, 0},
			mvlnVec3{0, yBase - spec.endpinLen - rodR*1.4, 0},
			rodR*1.85, rodR*1.50, 10, true,
		)
	}

	// Optional contoured ebony chinrest on the lower-left bout (-X side)
	if spec.hasChinrest {
		crX := -spec.lowerBoutW * 0.25
		crY := yBase + spec.bodyLen*0.14
		crZ := halfRib + spec.archHeight*0.75 + 0.012
		if spec.isElectric {
			crZ = halfRib*0.65 + 0.012
		}
		// Oval sculpted cup
		bs.ebony.addCylinder(
			mvlnVec3{crX, crY, crZ - 0.005},
			mvlnVec3{crX, crY, crZ + 0.005},
			spec.lowerBoutW*0.22, spec.lowerBoutW*0.20, 16, true,
		)
		// Brass clamp barrels connecting chinrest to lower rib
		for _, off := range []float64{-0.016, 0.016} {
			cx := crX + off
			bs.brass.addCylinder(
				mvlnVec3{cx, yBase + spec.bodyLen*0.04, -halfRib - 0.004},
				mvlnVec3{cx, yBase + spec.bodyLen*0.04, crZ},
				0.0028, 0.0028, 8, true,
			)
		}
	}

	// Strings (4 or 5) spanning from tailpiece -> bridge -> nut -> pegbox, plus optional fine tuners
	stringR := spec.bridgeWidth * 0.014
	for i := range numStrings {
		u := -1.0 + 2.0*float64(i)/float64(numStrings-1) // -1 .. +1
		xTail := u * spec.bridgeWidth * 0.36
		xBridge := u * spec.bridgeWidth * 0.38
		xNut := u * spec.neckWidthNut * 0.36

		// Slight arch crown across strings at the bridge
		archDrop := (u * u) * spec.bridgeHeight * 0.14
		pTail := mvlnVec3{xTail, tpTopY - spec.tailpieceLen*0.06, tpTopZ + tpThick*0.55}
		pBridge := mvlnVec3{xBridge, bridgeY, bridgeTopZ - archDrop}
		pNut := mvlnVec3{xNut, nutY, nutZ + spec.neckWidthNut*0.06}
		pPeg := mvlnVec3{xNut * 0.7, nutY + spec.pegboxLen*0.45, nutZ - spec.neckWidthNut*0.32}

		bs.brass.addCylinder(pTail, pBridge, stringR, stringR, 6, true)
		bs.brass.addCylinder(pBridge, pNut, stringR, stringR, 6, true)
		bs.brass.addCylinder(pNut, pPeg, stringR, stringR, 6, true)

		if spec.hasFineTuners {
			tunerR := spec.bridgeWidth * 0.065
			bs.brass.addCylinder(
				mvlnVec3{xTail, tpTopY - spec.tailpieceLen*0.10, tpTopZ + tpThick*0.35},
				mvlnVec3{xTail, tpTopY - spec.tailpieceLen*0.10, tpTopZ + tpThick*0.35 + tunerR*2.4},
				tunerR, tunerR*0.85, 8, true,
			)
		}
	}
}

// mvlnBuildBow builds a horsehair bow leaning neatly beside the instrument on the +X side.
func mvlnBuildBow(bs *mvlnBuilders, spec mvlnSpec, yBase float64, rng *rand.Rand) {
	// Position bow to the right of the lower bout with slight natural lean angle.
	leanX := 0.055 + rng.Float64()*0.025
	baseX := spec.lowerBoutW*0.58 + spec.bowStickRadius*6.0
	baseZ := spec.ribDepth * 0.25

	const segs = 18
	rStick := spec.bowStickRadius
	var prevStick mvlnVec3
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs) // 0 = frog end (bottom), 1 = tip (top)
		y := yBase + t*spec.bowLen
		// Bow camber curves inward toward the hair ribbon (-Z direction)
		camber := math.Sin(t*math.Pi) * spec.bowCamber
		x := baseX - t*leanX*spec.bowLen
		z := baseZ - camber
		pt := mvlnVec3{x, y, z}
		if i > 0 {
			rad0 := rStick * (1.0 - 0.35*float64(i-1)/float64(segs))
			rad1 := rStick * (1.0 - 0.35*t)
			bs.maple.addCylinder(prevStick, pt, rad0, rad1, 8, true)
		}
		prevStick = pt
	}

	// Ebony frog near bottom of bow (t in [0.06 .. 0.14])
	frogBot := mvlnVec3{baseX - 0.06*leanX*spec.bowLen, yBase + 0.06*spec.bowLen, baseZ + rStick*2.2}
	frogTop := mvlnVec3{baseX - 0.14*leanX*spec.bowLen, yBase + 0.14*spec.bowLen, baseZ + rStick*2.2}
	bs.ebony.addTaperedPrism(frogBot, rStick*1.4, rStick*2.4, frogTop, rStick*1.4, rStick*2.2)

	// Brass adjusting screw button at the bottom of the bow stick
	screwBot := mvlnVec3{baseX + 0.02*leanX*spec.bowLen, yBase - 0.025*spec.bowLen, baseZ}
	screwTop := mvlnVec3{baseX, yBase + 0.005*spec.bowLen, baseZ}
	bs.brass.addCylinder(screwBot, screwTop, rStick*1.35, rStick*1.25, 10, true)

	// Brass ferrule & grip winding above frog
	gripBot := mvlnVec3{baseX - 0.14*leanX*spec.bowLen, yBase + 0.14*spec.bowLen, baseZ}
	gripTop := mvlnVec3{baseX - 0.22*leanX*spec.bowLen, yBase + 0.22*spec.bowLen, baseZ}
	bs.brass.addCylinder(gripBot, gripTop, rStick*1.22, rStick*1.18, 10, true)

	// Ivory bow tip head at t=1
	tipBase := mvlnVec3{baseX - leanX*spec.bowLen, yBase + spec.bowLen, baseZ}
	tipNose := tipBase.add(mvlnVec3{0, 0, rStick * 3.8})
	bs.horsehair.addCylinder(tipBase, tipNose, rStick*1.05, rStick*0.75, 8, true)

	// Flat taut ribbon of horsehair stretched from frog to tip nose
	hairStart := frogTop.add(mvlnVec3{0, 0, rStick * 1.4})
	hairEnd := tipNose
	hairHalfW := rStick * 1.15
	bs.horsehair.addQuad(
		hairStart.add(mvlnVec3{-hairHalfW, 0, 0}),
		hairStart.add(mvlnVec3{hairHalfW, 0, 0}),
		hairEnd.add(mvlnVec3{hairHalfW, 0, 0}),
		hairEnd.add(mvlnVec3{-hairHalfW, 0, 0}),
	)
	bs.horsehair.addQuad(
		hairStart.add(mvlnVec3{hairHalfW, 0, 0}),
		hairStart.add(mvlnVec3{-hairHalfW, 0, 0}),
		hairEnd.add(mvlnVec3{-hairHalfW, 0, 0}),
		hairEnd.add(mvlnVec3{hairHalfW, 0, 0}),
	)
}

// mvlnBuildStand builds a collapsible A-frame metal instrument stand with padded cradle arms
// and neck support yoke. The floor of the stand sits at y = 0.
func mvlnBuildStand(bs *mvlnBuilders, spec mvlnSpec, yBase float64) {
	halfRib := spec.ribDepth * 0.5
	cradleY := yBase
	standTopY := yBase + spec.bodyLen + spec.neckLen*0.65
	legSpreadX := spec.lowerBoutW * 0.58
	legFrontZ := halfRib + spec.ribDepth*1.15
	legBackZ := -halfRib - spec.ribDepth*2.20
	tubeR := math.Max(0.005, spec.lowerBoutW*0.022)

	// Two splayed front-to-back A-frame side legs + rear tripod brace
	apexBack := mvlnVec3{0, standTopY * 0.68, -halfRib - spec.ribDepth*0.72}
	for _, side := range []float64{-1, 1} {
		footFront := mvlnVec3{side * legSpreadX, 0, legFrontZ * 0.55}
		footBack := mvlnVec3{side * legSpreadX * 0.85, 0, legBackZ * 0.72}
		hinge := mvlnVec3{side * legSpreadX * 0.42, cradleY + spec.bodyLen*0.32, -halfRib - spec.ribDepth*0.58}
		bs.stand.addCylinder(footFront, hinge, tubeR, tubeR, 10, true)
		bs.stand.addCylinder(footBack, hinge, tubeR, tubeR, 10, true)
		// Rubber feet
		bs.ebony.addCylinder(footFront.add(mvlnVec3{0, tubeR * 1.4, 0}), footFront, tubeR*1.45, tubeR*1.45, 10, true)
		bs.ebony.addCylinder(footBack.add(mvlnVec3{0, tubeR * 1.4, 0}), footBack, tubeR*1.45, tubeR*1.45, 10, true)

		// Lower padded cradle arm projecting forward to support the lower bout
		armBack := mvlnVec3{side * spec.lowerBoutW * 0.24, cradleY, -halfRib - spec.ribDepth*0.45}
		armFront := mvlnVec3{side * spec.lowerBoutW * 0.24, cradleY, halfRib + spec.ribDepth*0.85}
		armLip := armFront.add(mvlnVec3{0, spec.ribDepth * 0.45, 0})
		bs.stand.addCylinder(hinge, armBack, tubeR*0.9, tubeR*0.9, 8, true)
		bs.ebony.addCylinder(armBack, armFront, tubeR*1.35, tubeR*1.35, 10, true)
		bs.ebony.addCylinder(armFront, armLip, tubeR*1.30, tubeR*1.15, 10, true)
	}

	// Horizontal crossbar connecting left/right hinges
	bs.stand.addCylinder(
		mvlnVec3{-legSpreadX * 0.42, cradleY + spec.bodyLen*0.32, -halfRib - spec.ribDepth*0.58},
		mvlnVec3{legSpreadX * 0.42, cradleY + spec.bodyLen*0.32, -halfRib - spec.ribDepth*0.58},
		tubeR, tubeR, 10, true,
	)

	// Rear center support foot + telescopic spine up to neck yoke
	rearFoot := mvlnVec3{0, 0, legBackZ}
	bs.stand.addCylinder(rearFoot, apexBack, tubeR*1.05, tubeR*1.05, 10, true)
	bs.ebony.addCylinder(rearFoot.add(mvlnVec3{0, tubeR * 1.4, 0}), rearFoot, tubeR*1.45, tubeR*1.45, 10, true)

	neckYokeBase := mvlnVec3{0, standTopY, -halfRib - spec.ribDepth*0.62}
	bs.stand.addCylinder(
		mvlnVec3{0, cradleY + spec.bodyLen*0.32, -halfRib - spec.ribDepth*0.58},
		neckYokeBase,
		tubeR*0.95, tubeR*0.85, 10, true,
	)
	// Padded U-shaped neck yoke cradling the neck
	for _, side := range []float64{-1, 1} {
		yokeCorner := mvlnVec3{side * spec.neckWidthHeel * 0.72, standTopY, -halfRib * 0.35}
		yokeTip := mvlnVec3{side * spec.neckWidthHeel * 0.72, standTopY, halfRib * 0.85}
		bs.ebony.addCylinder(neckYokeBase, yokeCorner, tubeR*1.15, tubeR*1.15, 8, true)
		bs.ebony.addCylinder(yokeCorner, yokeTip, tubeR*1.15, tubeR*1.05, 8, true)
	}
}

type mvlnPalette struct {
	spruceHex   [3]float64
	mapleHex    [3]float64
	spruceRough float32
	mapleRough  float32
}

func mvlnVarnishPalette(varnish string, rng *rand.Rand) mvlnPalette {
	// Subtle deterministic seed-based tint jitter (+/- 2%)
	j := (rng.Float64()*2 - 1) * 0.02
	clamp := func(v float64) float64 {
		if v < 0.01 {
			return 0.01
		}
		if v > 0.99 {
			return 0.99
		}
		return v
	}
	tint := func(r, g, b float64) [3]float64 {
		return [3]float64{clamp(r + j), clamp(g + j*0.7), clamp(b + j*0.4)}
	}

	switch varnish {
	case mvlnVarnishCrimson:
		return mvlnPalette{
			spruceHex:   tint(0.58, 0.14, 0.09),
			mapleHex:    tint(0.42, 0.08, 0.06),
			spruceRough: 0.22,
			mapleRough:  0.26,
		}
	case mvlnVarnishEbony:
		return mvlnPalette{
			spruceHex:   tint(0.11, 0.10, 0.11),
			mapleHex:    tint(0.07, 0.07, 0.08),
			spruceRough: 0.20,
			mapleRough:  0.24,
		}
	case mvlnVarnishNatural:
		return mvlnPalette{
			spruceHex:   tint(0.84, 0.69, 0.46),
			mapleHex:    tint(0.74, 0.56, 0.34),
			spruceRough: 0.34,
			mapleRough:  0.38,
		}
	case mvlnVarnishSunburst:
		return mvlnPalette{
			spruceHex:   tint(0.82, 0.48, 0.14),
			mapleHex:    tint(0.36, 0.14, 0.06),
			spruceRough: 0.24,
			mapleRough:  0.28,
		}
	default: // mvlnVarnishAmber
		return mvlnPalette{
			spruceHex:   tint(0.72, 0.39, 0.14),
			mapleHex:    tint(0.54, 0.25, 0.09),
			spruceRough: 0.24,
			mapleRough:  0.28,
		}
	}
}

func mvlnSRGBToLinear(c [3]float64) math3d.Vec4 {
	conv := func(v float64) float32 {
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: conv(c[0]), Y: conv(c[1]), Z: conv(c[2]), W: 1.0}
}

func mvlnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mvlnBuild(opts mvlnOptions) (*scenemodel.Built, mvlnReport, error) {
	spec := mvlnSpecForPreset(opts.Preset)
	rng := rand.New(rand.NewSource(opts.Seed))

	var bs mvlnBuilders

	// Determine vertical placement of the body bottom block before final grounding.
	yBase := 0.0
	if opts.Stand {
		yBase = math.Max(0.10, spec.bodyLen*0.24)
	} else if spec.hasEndpin {
		yBase = spec.endpinLen
	}

	// 1. Body
	if spec.isElectric {
		mvlnBuildElectricBody(&bs, spec, yBase)
	} else {
		mvlnBuildAcousticBody(&bs, spec, yBase)
		if spec.hasFHoles {
			mvlnBuildFHoles(&bs, spec, yBase)
		}
	}

	// 2. Neck, fingerboard, pegbox, pegs, and scroll
	nutY, nutZ := mvlnBuildNeckAndScroll(&bs, spec, yBase, opts.Strings, rng)

	// 3. Bridge, tailpiece, chinrest, endpin, fine tuners, and strings
	mvlnBuildBridgeTailpieceAndStrings(&bs, spec, yBase, nutY, nutZ, opts.Strings)

	// If on a stand, tilt the instrument slightly backward (~9 degrees) so it reclines into the yoke.
	if opts.Stand {
		tiltRad := -9.0 * math.Pi / 180.0
		for _, buf := range bs.allInstrumentBufs() {
			buf.rotateXAround(yBase, 0, tiltRad)
		}
		mvlnBuildStand(&bs, spec, yBase)
	}

	// 4. Optional horsehair bow
	if opts.Bow {
		bowYBase := 0.0
		if !opts.Stand && !spec.hasEndpin {
			bowYBase = 0.0
		}
		mvlnBuildBow(&bs, spec, bowYBase, rng)
	}

	// Compute unscaled minY so we can ground the entire prop cleanly at y = 0.
	minY := math.Inf(1)
	for _, buf := range bs.allBufs() {
		for _, p := range buf.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mvlnReport{}, fmt.Errorf("gen mesh violin: generated empty mesh")
	}

	// Apply uniform scale and vertical grounding shift.
	offset := mvlnVec3{0, -minY * opts.Scale, 0}
	for _, buf := range bs.allBufs() {
		buf.scaleAndTranslate(opts.Scale, offset)
	}

	// Build materials
	pal := mvlnVarnishPalette(opts.Varnish, rng)
	spruceMat := scenemodel.Material{
		Name:      "violin_spruce_top",
		BaseColor: mvlnSRGBToLinear(pal.spruceHex),
		Roughness: pal.spruceRough,
		Metallic:  0.0,
	}
	mapleMat := scenemodel.Material{
		Name:      "violin_maple_body",
		BaseColor: mvlnSRGBToLinear(pal.mapleHex),
		Roughness: pal.mapleRough,
		Metallic:  0.0,
	}
	ebonyMat := scenemodel.Material{
		Name:      "violin_ebony_fittings",
		BaseColor: mvlnSRGBToLinear([3]float64{0.08, 0.075, 0.08}),
		Roughness: 0.42,
		Metallic:  0.0,
	}
	brassMat := scenemodel.Material{
		Name:      "violin_brass_hardware",
		BaseColor: mvlnSRGBToLinear([3]float64{0.83, 0.68, 0.28}),
		Roughness: 0.24,
		Metallic:  0.88,
	}
	horsehairMat := scenemodel.Material{
		Name:      "violin_bow_horsehair",
		BaseColor: mvlnSRGBToLinear([3]float64{0.93, 0.90, 0.82}),
		Roughness: 0.55,
		Metallic:  0.0,
	}
	standMat := scenemodel.Material{
		Name:      "violin_stand_metal",
		BaseColor: mvlnSRGBToLinear([3]float64{0.16, 0.17, 0.19}),
		Roughness: 0.36,
		Metallic:  0.75,
	}

	type mvlnPartSpec struct {
		buf *mvlnMeshBuf
		mat scenemodel.Material
	}
	candidates := []mvlnPartSpec{
		{&bs.spruce, spruceMat},
		{&bs.maple, mapleMat},
		{&bs.ebony, ebonyMat},
		{&bs.brass, brassMat},
		{&bs.horsehair, horsehairMat},
		{&bs.stand, standMat},
	}

	var parts []scenemodel.Part
	var matNames []string
	var bMin, bMax [3]float64
	hasBounds := false
	totalVerts := 0
	totalTris := 0

	for _, c := range candidates {
		if len(c.buf.positions) == 0 || len(c.buf.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		m := c.buf.mesh()
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     id,
			MaterialID: id,
			Material:   c.mat,
		})
		matNames = append(matNames, c.mat.Name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		for _, v := range m.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				if pt[axis] < bMin[axis] {
					bMin[axis] = pt[axis]
				}
				if pt[axis] > bMax[axis] {
					bMax[axis] = pt[axis]
				}
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = mvlnCleanZero(bMin[axis])
		bMax[axis] = mvlnCleanZero(bMax[axis])
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode(opts.Preset)
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{opts.Preset: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: opts.Preset,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mvlnReport{
		Preset:    opts.Preset,
		Scale:     mvlnCleanZero(opts.Scale),
		Bow:       opts.Bow,
		Stand:     opts.Stand,
		Strings:   opts.Strings,
		Varnish:   opts.Varnish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mvlnWriteGLB(outPath string, opts mvlnOptions) (mvlnReport, error) {
	built, rep, err := mvlnBuild(opts)
	if err != nil {
		return mvlnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mvlnReport{}, fmt.Errorf("gen mesh violin: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mvlnReport{}, fmt.Errorf("gen mesh violin: mkdir: %w", err)
	}
	if err := mvlnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mvlnReport{}, fmt.Errorf("gen mesh violin: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mvlnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshviolin-*.tmp")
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
