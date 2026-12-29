package meshli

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mlhbDefaultStyle = "fresnel"
	mlhbDefaultLit   = true
	mlhbDefaultSeed  = int64(1)
	mlhbMinDim       = 0.5
	mlhbMaxDim       = 50.0
)

var MeshlighthousebeaconCommand = &clikit.Command{
	Name:    "meshlighthousebeacon",
	Summary: "Generate procedural Fresnel lighthouse lantern assembly, harbor breakwater steel beacon tower, and coastal stone fire-brazier beacon GLBs",
	Define:  mlhbDefine,
}

type mlhbOptions struct {
	Style       string
	Width       float64
	Depth       float64
	Height      float64
	Lit         bool
	BeaconColor string
	Seed        int64
}

type mlhbReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	BeaconColor string     `json:"beaconColor"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	Bytes       int        `json:"bytes,omitempty"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mlhbResult struct {
	clikit.Result
	mlhbReport
}

func mlhbStyles() []string {
	return []string{"fresnel", "breakwater", "firebeacon"}
}

func mlhbBeaconColors() []string {
	return []string{"amber", "red", "green", "white"}
}

func mlhbDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "breakwater":
		return 3.4, 3.4, 8.5
	case "firebeacon":
		return 4.4, 4.4, 5.8
	default: // fresnel
		return 3.8, 3.8, 6.8
	}
}

func mlhbDefaultBeaconColor(style string) string {
	switch style {
	case "breakwater":
		return "red"
	case "firebeacon":
		return "amber"
	default: // fresnel
		return "amber"
	}
}

func mlhbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		style       string
		width       float64
		depth       float64
		height      float64
		lit         bool
		beaconColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlhbDefaultStyle,
		fmt.Sprintf("coastal beacon `style`: %s", strings.Join(mlhbStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "overall X `width` in metres (0 uses style default; else in [0.5, 50])")
	fs.Float64Var(&depth, "depth", 0, "overall Z `depth` in metres (0 uses style default; else in [0.5, 50])")
	fs.Float64Var(&height, "height", 0, "overall Y `height` in metres (0 uses style default; else in [0.5, 50])")
	fs.BoolVar(&lit, "lit", mlhbDefaultLit, "enable emissive glowing Fresnel lamp, navigation beacon, or fire-brazier flame")
	fs.StringVar(&beaconColor, "beacon-color", "",
		fmt.Sprintf("signal light / marine livery `color`: %s (empty uses style default)", strings.Join(mlhbBeaconColors(), ", ")))
	fs.Int64Var(&seed, "seed", mlhbDefaultSeed, "deterministic PRNG `seed` for masonry, boulder, and flame variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lighthousebeacon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lighthousebeacon needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "fresnel", "breakwater", "firebeacon":
		default:
			return clikit.Usagef("-style must be fresnel, breakwater, or firebeacon, got %q", style)
		}

		if err := mlhbValidateDim("width", width); err != nil {
			return err
		}
		if err := mlhbValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mlhbValidateDim("height", height); err != nil {
			return err
		}

		colorNorm := strings.ToLower(strings.TrimSpace(beaconColor))
		if colorNorm == "" {
			colorNorm = mlhbDefaultBeaconColor(styleNorm)
		} else {
			switch colorNorm {
			case "amber", "red", "green", "white":
			default:
				return clikit.Usagef("-beacon-color must be amber, red, green, or white, got %q", beaconColor)
			}
		}

		opts := mlhbOptions{
			Style:       styleNorm,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Lit:         lit,
			BeaconColor: colorNorm,
			Seed:        seed,
		}

		rep, err := mlhbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlhbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlighthousebeacon"},
			mlhbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, color=%s, lit=%t, size=%.3gx%.3gx%.3gm, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.BeaconColor, rep.Lit,
				rep.Width, rep.Depth, rep.Height,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlhbValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v != 0 && (v < mlhbMinDim || v > mlhbMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%.1f, %.1f], got %v", name, mlhbMinDim, mlhbMaxDim, v)
	}
	return nil
}

// --- Deterministic PRNG (xorshift64*) ---

type mlhbRNG struct {
	state uint64
}

func mlhbNewRNG(seed int64) *mlhbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mlhbRNG{state: s}
}

func (r *mlhbRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mlhbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mlhbRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Vector math ---

type mlhbVec3 struct {
	x, y, z float64
}

func mlhbV3(x, y, z float64) mlhbVec3 { return mlhbVec3{x, y, z} }

func (v mlhbVec3) add(o mlhbVec3) mlhbVec3 { return mlhbVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mlhbVec3) sub(o mlhbVec3) mlhbVec3 { return mlhbVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mlhbVec3) mul(s float64) mlhbVec3  { return mlhbVec3{v.x * s, v.y * s, v.z * s} }
func (v mlhbVec3) dot(o mlhbVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mlhbVec3) cross(o mlhbVec3) mlhbVec3 {
	return mlhbVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mlhbVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mlhbVec3) norm() mlhbVec3 {
	l := v.len()
	if l < 1e-12 {
		return mlhbVec3{0, 1, 0}
	}
	return mlhbVec3{v.x / l, v.y / l, v.z / l}
}
func (v mlhbVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// --- Submesh accumulator ---

type mlhbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mlhbSubmesh) addVertex(p, n mlhbVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p.to32())
	sm.normals = append(sm.normals, n.norm().to32())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mlhbSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mlhbSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func (sm *mlhbSubmesh) addFlatQuad(p0, p1, p2, p3 mlhbVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v0)
	i2 := sm.addVertex(p2, n, u1, v1)
	i3 := sm.addVertex(p3, n, u0, v1)
	sm.addQuad(i0, i1, i2, i3)
}

func (sm *mlhbSubmesh) addFlatTri(p0, p1, p2 mlhbVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v1)
	i2 := sm.addVertex(p2, n, u2, v2)
	sm.addTri(i0, i1, i2)
}

func (sm *mlhbSubmesh) transformBounds(shiftX, shiftY, shiftZ, sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i, p := range sm.positions {
		sm.positions[i] = math3d.Vec3{
			X: float32((float64(p.X) + shiftX) * sx),
			Y: float32((float64(p.Y) + shiftY) * sy),
			Z: float32((float64(p.Z) + shiftZ) * sz),
		}
	}
	for i, n := range sm.normals {
		nn := mlhbV3(float64(n.X)*invX, float64(n.Y)*invY, float64(n.Z)*invZ).norm()
		sm.normals[i] = nn.to32()
	}
}

// --- Material buckets ---

type mlhbMeshSet struct {
	brass      *mlhbSubmesh
	crystal    *mlhbSubmesh
	copper     *mlhbSubmesh
	iron       *mlhbSubmesh
	stone      *mlhbSubmesh
	steelColor *mlhbSubmesh
	steelWhite *mlhbSubmesh
	solar      *mlhbSubmesh
	timber     *mlhbSubmesh
	emitter    *mlhbSubmesh
	flameOuter *mlhbSubmesh
}

func mlhbNewMeshSet() *mlhbMeshSet {
	return &mlhbMeshSet{
		brass:      &mlhbSubmesh{},
		crystal:    &mlhbSubmesh{},
		copper:     &mlhbSubmesh{},
		iron:       &mlhbSubmesh{},
		stone:      &mlhbSubmesh{},
		steelColor: &mlhbSubmesh{},
		steelWhite: &mlhbSubmesh{},
		solar:      &mlhbSubmesh{},
		timber:     &mlhbSubmesh{},
		emitter:    &mlhbSubmesh{},
		flameOuter: &mlhbSubmesh{},
	}
}

func (ms *mlhbMeshSet) all() []*mlhbSubmesh {
	return []*mlhbSubmesh{
		ms.brass, ms.crystal, ms.copper, ms.iron, ms.stone,
		ms.steelColor, ms.steelWhite, ms.solar, ms.timber,
		ms.emitter, ms.flameOuter,
	}
}

// --- Geometry primitives ---

func mlhbAddBox(sm *mlhbSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z
	sm.addFlatQuad(mlhbV3(x0, y0, z1), mlhbV3(x1, y0, z1), mlhbV3(x1, y1, z1), mlhbV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z
	sm.addFlatQuad(mlhbV3(x1, y0, z0), mlhbV3(x0, y0, z0), mlhbV3(x0, y1, z0), mlhbV3(x1, y1, z0), 0, 0, sx, sy)
	// +X
	sm.addFlatQuad(mlhbV3(x1, y0, z1), mlhbV3(x1, y0, z0), mlhbV3(x1, y1, z0), mlhbV3(x1, y1, z1), 0, 0, sz, sy)
	// -X
	sm.addFlatQuad(mlhbV3(x0, y0, z0), mlhbV3(x0, y0, z1), mlhbV3(x0, y1, z1), mlhbV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y
	sm.addFlatQuad(mlhbV3(x0, y1, z1), mlhbV3(x1, y1, z1), mlhbV3(x1, y1, z0), mlhbV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y
	sm.addFlatQuad(mlhbV3(x0, y0, z0), mlhbV3(x1, y0, z0), mlhbV3(x1, y0, z1), mlhbV3(x0, y0, z1), 0, 0, sx, sz)
}

func mlhbAddRotatedBox(sm *mlhbSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) mlhbVec3 {
		return mlhbV3(cx+lx*c+lz*s, cy+ly, cz-lx*s+lz*c)
	}
	// +Z
	sm.addFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 0, 0, sx, sy)
	// -Z
	sm.addFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 0, 0, sx, sy)
	// +X
	sm.addFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 0, 0, sz, sy)
	// -X
	sm.addFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 0, 0, sz, sy)
	// +Y
	sm.addFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 0, 0, sx, sz)
	// -Y
	sm.addFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 0, 0, sx, sz)
}

// mlhbAddCylinder appends a vertical tapered cylinder from y0 to y1 centered at (cx, cz).
func mlhbAddCylinder(sm *mlhbSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-12 {
		ny = dr / slopeLen
		nr = dy / slopeLen
	}

	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mlhbV3(ca*nr, ny, sa*nr).norm()
		sm.addVertex(mlhbV3(cx+ca*r0, y0, cz+sa*r0), n, u*2*math.Pi*math.Max(r0, r1), 0)
		sm.addVertex(mlhbV3(cx+ca*r1, y1, cz+sa*r1), n, u*2*math.Pi*math.Max(r0, r1), dy)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.addQuad(i0, i1, i3, i2)
	}

	if capBot && r0 > 1e-6 {
		nBot := mlhbV3(0, -1, 0)
		cIdx := sm.addVertex(mlhbV3(cx, y0, cz), nBot, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sm.addVertex(mlhbV3(cx+ca*r0, y0, cz+sa*r0), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}

	if capTop && r1 > 1e-6 {
		nTop := mlhbV3(0, 1, 0)
		cIdx := sm.addVertex(mlhbV3(cx, y1, cz), nTop, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sm.addVertex(mlhbV3(cx+ca*r1, y1, cz+sa*r1), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// mlhbAddHollowCylinder appends a vertical hollow ring wall with outer radius rOut and inner radius rIn.
func mlhbAddHollowCylinder(sm *mlhbSubmesh, cx, cz, y0, y1, rIn, rOut float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	// Outer wall
	mlhbAddCylinder(sm, cx, cz, y0, y1, rOut, rOut, segs, false, false)

	// Inner wall (inward normals)
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mlhbV3(-ca, 0, -sa)
		sm.addVertex(mlhbV3(cx+ca*rIn, y0, cz+sa*rIn), n, u*2*math.Pi*rIn, 0)
		sm.addVertex(mlhbV3(cx+ca*rIn, y1, cz+sa*rIn), n, u*2*math.Pi*rIn, dy)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.addQuad(i0, i2, i3, i1)
	}

	// Top annular rim
	nTop := mlhbV3(0, 1, 0)
	tBase := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sm.addVertex(mlhbV3(cx+ca*rIn, y1, cz+sa*rIn), nTop, u, 0)
		sm.addVertex(mlhbV3(cx+ca*rOut, y1, cz+sa*rOut), nTop, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := tBase + uint32(2*i)
		sm.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// Bottom annular rim
	nBot := mlhbV3(0, -1, 0)
	bBase := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sm.addVertex(mlhbV3(cx+ca*rIn, y0, cz+sa*rIn), nBot, u, 0)
		sm.addVertex(mlhbV3(cx+ca*rOut, y0, cz+sa*rOut), nBot, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := bBase + uint32(2*i)
		sm.addQuad(i0, i0+1, i0+3, i0+2)
	}
}

// mlhbAddTube connects p0 to p1 with a circular strut/pipe of radius r0..r1.
func mlhbAddTube(sm *mlhbSubmesh, p0, p1 mlhbVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-7 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	dir := axis.mul(1.0 / length)
	ref := mlhbV3(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = mlhbV3(1, 0, 0)
	}
	uAxis := dir.cross(ref).norm()
	vAxis := dir.cross(uAxis).norm()

	dr := r0 - r1
	sLen := math.Hypot(length, dr)
	nAxial := dr / sLen
	nRadial := length / sLen

	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := uAxis.mul(ca).add(vAxis.mul(sa))
		n := rad.mul(nRadial).add(dir.mul(nAxial)).norm()
		sm.addVertex(p0.add(rad.mul(r0)), n, u, 0)
		sm.addVertex(p1.add(rad.mul(r1)), n, u, length)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		sm.addQuad(i0, i0+1, i0+3, i0+2)
	}

	if capEnds {
		if r0 > 1e-6 {
			n0 := dir.mul(-1)
			c0 := sm.addVertex(p0, n0, 0.5, 0.5)
			rStart := uint32(len(sm.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := uAxis.mul(ca).add(vAxis.mul(sa))
				sm.addVertex(p0.add(rad.mul(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				sm.addTri(c0, rStart+uint32(i+1), rStart+uint32(i))
			}
		}
		if r1 > 1e-6 {
			c1 := sm.addVertex(p1, dir, 0.5, 0.5)
			rStart := uint32(len(sm.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := uAxis.mul(ca).add(vAxis.mul(sa))
				sm.addVertex(p1.add(rad.mul(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				sm.addTri(c1, rStart+uint32(i), rStart+uint32(i+1))
			}
		}
	}
}

// mlhbAddTorus appends a horizontal torus ring centered at (cx, cy, cz).
func mlhbAddTorus(sm *mlhbSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 4 {
		minSegs = 4
	}
	base := uint32(len(sm.positions))
	stride := uint32(minSegs + 1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := mlhbV3(cx+r*ct, cy+minorR*sp, cz+r*st)
			n := mlhbV3(cp*ct, sp, cp*st).norm()
			sm.addVertex(p, n, u*4.0, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := base + uint32(i+1)*stride + uint32(j)
			sm.addQuad(a, a+1, b+1, b)
		}
	}
}

// mlhbAddEllipsoid appends a UV sphere or ellipsoid centered at (cx, cy, cz).
func mlhbAddEllipsoid(sm *mlhbSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(sm.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi // 0 (top) to pi (bottom)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			p := mlhbV3(cx+rx*sp*ct, cy+ry*cp, cz+rz*sp*st)
			n := mlhbV3(sp*ct/rx, cp/ry, sp*st/rz).norm()
			sm.addVertex(p, n, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := base + uint32(r+1)*stride + uint32(s)
			sm.addQuad(a, a+1, b+1, b)
		}
	}
}

// mlhbAddDome appends a dome cap from yBase upward with radius r and dome height h.
func mlhbAddDome(sm *mlhbSubmesh, cx, yBase, cz, r, h float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(sm.positions))
	stride := uint32(segs + 1)
	for ri := 0; ri <= rings; ri++ {
		v := float64(ri) / float64(rings)
		phi := v * math.Pi * 0.5 // 0 (apex) to pi/2 (rim)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			p := mlhbV3(cx+r*sp*ct, yBase+h*cp, cz+r*sp*st)
			n := mlhbV3(sp*ct/r, cp/h, sp*st/r).norm()
			sm.addVertex(p, n, u*2.0, v)
		}
	}
	for ri := 0; ri < rings; ri++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(ri)*stride + uint32(s)
			b := base + uint32(ri+1)*stride + uint32(s)
			sm.addQuad(a, a+1, b+1, b)
		}
	}
}

// mlhbAddRock appends a craggy seeded boulder centered at (cx, cy, cz) with approximate radii (rx, ry, rz).
func mlhbAddRock(sm *mlhbSubmesh, cx, cy, cz, rx, ry, rz float64, rng *mlhbRNG) {
	const rings = 5
	const segs = 8
	// Precompute deterministic low-frequency angular perturbation phases.
	p1 := rng.rangeFloat(0, 2*math.Pi)
	p2 := rng.rangeFloat(0, 2*math.Pi)
	p3 := rng.rangeFloat(0, 2*math.Pi)

	pts := make([][]mlhbVec3, rings+1)
	for r := 0; r <= rings; r++ {
		pts[r] = make([]mlhbVec3, segs+1)
		phi := float64(r) / float64(rings) * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			theta := float64(s%segs) / float64(segs) * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			disp := 1.0 +
				0.14*math.Sin(2*theta+p1)*sp +
				0.10*math.Cos(3*theta+p2)*sp +
				0.08*math.Sin(2*phi+p3)
			y := cy + ry*cp*disp
			if cp < -0.55 {
				// Flatten underside slightly so boulders seat firmly.
				y = cy - ry*0.62
			}
			pts[r][s] = mlhbV3(cx+rx*sp*ct*disp, y, cz+rz*sp*st*disp)
		}
	}

	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			p00 := pts[r][s]
			p10 := pts[r+1][s]
			p11 := pts[r+1][s+1]
			p01 := pts[r][s+1]
			if r == 0 {
				sm.addFlatTri(p00, p11, p10, 0.5, 0, 1, 1, 0, 1)
			} else if r == rings-1 {
				sm.addFlatTri(p00, p10, p01, 0, 0, 0.5, 1, 1, 0)
			} else {
				sm.addFlatQuad(p10, p00, p01, p11, 1, 0, 0, 1)
			}
		}
	}
}

// mlhbAddGear appends a horizontal spur gear wheel with teeth around the perimeter.
func mlhbAddGear(sm *mlhbSubmesh, cx, cy, cz, r, thickness float64, teeth int) {
	mlhbAddCylinder(sm, cx, cz, cy-thickness*0.5, cy+thickness*0.5, r, r, teeth*2, true, true)
	toothDepth := r * 0.14
	toothWidth := (2 * math.Pi * r / float64(teeth)) * 0.42
	for i := 0; i < teeth; i++ {
		ang := float64(i) / float64(teeth) * 2 * math.Pi
		tx := cx + (r+toothDepth*0.45)*math.Cos(ang)
		tz := cz + (r+toothDepth*0.45)*math.Sin(ang)
		mlhbAddRotatedBox(sm, tx, cy, tz, toothDepth, thickness*0.92, toothWidth, -ang)
	}
}

// mlhbAddFlameTongue appends a curved, tapering organic flame tongue rising from (cx, yBase, cz).
func mlhbAddFlameTongue(sm *mlhbSubmesh, cx, yBase, cz, baseR, height, leanX, leanZ, twist float64, segs int) {
	const rings = 7
	if segs < 5 {
		segs = 5
	}
	base := uint32(len(sm.positions))
	stride := uint32(segs + 1)
	for ri := 0; ri <= rings; ri++ {
		t := float64(ri) / float64(rings)
		// Swell near bottom, taper sharply to tip.
		prof := math.Sin(math.Pow(1.0-t, 0.72) * math.Pi * 0.88)
		if ri == rings {
			prof = 0.015
		}
		rad := baseR * prof
		y := yBase + height*t
		offX := leanX * t * t
		offZ := leanZ * t * t
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u*2*math.Pi + twist*t
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Subtle lobed flutter along flame edge.
			lobe := 1.0 + 0.16*math.Sin(3*ang+t*4.0)
			px := cx + offX + rad*lobe*ca
			pz := cz + offZ + rad*lobe*sa
			n := mlhbV3(ca, 0.25, sa).norm()
			sm.addVertex(mlhbV3(px, y, pz), n, u, t)
		}
	}
	for ri := 0; ri < rings; ri++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(ri)*stride + uint32(s)
			b := base + uint32(ri+1)*stride + uint32(s)
			sm.addQuad(a, b, b+1, a+1)
		}
	}
}

// --- Style 1: Victorian First-Order Fresnel Lighthouse Lantern Assembly ---

func mlhbBuildFresnel(ms *mlhbMeshSet, opts mlhbOptions, rng *mlhbRNG) {
	// 1. Stone & cast-iron lantern gallery deck (y = 0 .. 0.36)
	mlhbAddCylinder(ms.stone, 0, 0, 0.0, 0.24, 1.88, 1.84, 24, true, true)
	mlhbAddCylinder(ms.stone, 0, 0, 0.24, 0.34, 1.92, 1.90, 24, true, true)
	// Cast-iron gallery deck plates and outer drip rim
	mlhbAddCylinder(ms.iron, 0, 0, 0.34, 0.38, 1.86, 1.86, 24, true, true)
	mlhbAddTorus(ms.iron, 0, 0.36, 0, 1.88, 0.04, 24, 8)

	// 2. Perimeter iron catwalk railing (y = 0.38 .. 1.42)
	const railR = 1.78
	const railPosts = 16
	mlhbAddTorus(ms.iron, 0, 1.38, 0, railR, 0.028, 32, 8)
	mlhbAddTorus(ms.iron, 0, 0.90, 0, railR, 0.018, 32, 8)
	mlhbAddTorus(ms.iron, 0, 0.48, 0, railR, 0.020, 32, 8)
	for i := 0; i < railPosts; i++ {
		ang := float64(i) / float64(railPosts) * 2 * math.Pi
		px, pz := railR*math.Cos(ang), railR*math.Sin(ang)
		mlhbAddCylinder(ms.iron, px, pz, 0.36, 1.40, 0.026, 0.020, 8, false, true)
		// Decorative brass ball finial atop every alternate stanchion
		if i%2 == 0 {
			mlhbAddEllipsoid(ms.brass, px, 1.44, pz, 0.038, 0.038, 0.038, 6, 8)
		}
		// Base flange collar
		mlhbAddCylinder(ms.iron, px, pz, 0.36, 0.42, 0.048, 0.036, 8, false, true)
	}

	// 3. Lower cylindrical watch-room parapet / cast-iron murette (y = 0.38 .. 1.55)
	const lanternR = 1.32
	mlhbAddCylinder(ms.stone, 0, 0, 0.36, 0.62, lanternR+0.08, lanternR+0.05, 24, false, true)
	mlhbAddHollowCylinder(ms.iron, 0, 0, 0.60, 1.54, lanternR-0.12, lanternR, 24)
	// Bolted iron cornice band at parapet sill
	mlhbAddTorus(ms.iron, 0, 1.54, 0, lanternR+0.03, 0.045, 24, 8)
	// 12 decorative recessed dado ribs & brass draft-vent louvers around parapet
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2 * math.Pi
		rx, rz := (lanternR+0.01)*math.Cos(ang), (lanternR+0.01)*math.Sin(ang)
		mlhbAddRotatedBox(ms.iron, rx, 1.07, rz, 0.05, 0.88, 0.06, -ang)
		if i%3 == 0 {
			// Brass ventilation louver grille between pilasters
			vAng := ang + math.Pi/12.0
			vx, vz := (lanternR+0.015)*math.Cos(vAng), (lanternR+0.015)*math.Sin(vAng)
			mlhbAddRotatedBox(ms.brass, vx, 1.08, vz, 0.03, 0.28, 0.32, -vAng)
		}
	}
	// Heavy riveted iron gallery access door on +Z side
	mlhbAddBox(ms.iron, 0, 0.96, lanternR+0.02, 0.56, 1.12, 0.07)
	mlhbAddBox(ms.brass, 0.18, 0.96, lanternR+0.07, 0.04, 0.14, 0.05) // brass door handle

	// 4. Glazed storm-pane lantern room enclosure (y = 1.54 .. 4.35)
	const glassY0 = 1.56
	const glassY1 = 4.32
	const glassR = 1.26
	// Translucent cylindrical storm glazing (16-sided glass drum)
	mlhbAddHollowCylinder(ms.crystal, 0, 0, glassY0, glassY1, glassR-0.025, glassR, 16)

	// Helical/diagonal astragal iron storm-bar mullion cage
	const astragals = 12
	for i := 0; i < astragals; i++ {
		ang0 := float64(i) / float64(astragals) * 2 * math.Pi
		ang1 := float64(i+1) / float64(astragals) * 2 * math.Pi
		// Vertical main stanchions
		vx, vz := (glassR+0.02)*math.Cos(ang0), (glassR+0.02)*math.Sin(ang0)
		mlhbAddCylinder(ms.iron, vx, vz, glassY0-0.02, glassY1+0.04, 0.028, 0.028, 6, false, false)

		// Helical diamond-lattice glazing bars (clockwise & counter-clockwise)
		pBot := mlhbV3((glassR+0.02)*math.Cos(ang0), glassY0, (glassR+0.02)*math.Sin(ang0))
		pMid1 := mlhbV3((glassR+0.02)*math.Cos(ang1), (glassY0+glassY1)*0.5, (glassR+0.02)*math.Sin(ang1))
		pTop0 := mlhbV3((glassR+0.02)*math.Cos(ang0), glassY1, (glassR+0.02)*math.Sin(ang0))
		mlhbAddTube(ms.iron, pBot, pMid1, 0.015, 0.015, 5, false)
		mlhbAddTube(ms.iron, pMid1, pTop0, 0.015, 0.015, 5, false)
	}
	// Horizontal glazing transoms
	mlhbAddTorus(ms.iron, 0, 2.48, 0, glassR+0.02, 0.020, 24, 6)
	mlhbAddTorus(ms.iron, 0, 3.42, 0, glassR+0.02, 0.020, 24, 6)
	// Upper lantern cornice & eaves ring
	mlhbAddHollowCylinder(ms.iron, 0, 0, 4.30, 4.52, lanternR-0.14, lanternR+0.12, 24)
	mlhbAddTorus(ms.copper, 0, 4.50, 0, lanternR+0.12, 0.055, 24, 8)

	// 5. Cast-iron clockwork pedestal & mercury-float carriage inside lantern room (y = 0.38 .. 2.18)
	mlhbAddCylinder(ms.iron, 0, 0, 0.38, 0.56, 0.54, 0.44, 16, false, true)
	mlhbAddCylinder(ms.iron, 0, 0, 0.56, 1.56, 0.30, 0.25, 16, false, true)
	// Fluted ribs on pedestal column
	for i := 0; i < 8; i++ {
		ang := float64(i) / 8.0 * 2 * math.Pi
		mlhbAddCylinder(ms.iron, 0.28*math.Cos(ang), 0.28*math.Sin(ang), 0.58, 1.54, 0.032, 0.026, 6, false, false)
	}
	// Mercury bath float trough & brass bearing ring
	mlhbAddHollowCylinder(ms.iron, 0, 0, 1.56, 1.88, 0.34, 0.58, 20)
	mlhbAddTorus(ms.brass, 0, 1.88, 0, 0.56, 0.036, 20, 8)

	// Clockwork brass gear train & drive pinion
	mlhbAddGear(ms.brass, 0, 1.94, 0, 0.62, 0.045, 24)
	mlhbAddGear(ms.brass, 0.68, 1.86, 0.10, 0.16, 0.040, 12)
	mlhbAddCylinder(ms.brass, 0.68, 0.10, 1.48, 2.02, 0.024, 0.024, 8, true, true)
	// Brass clockwork housing box on pedestal side
	mlhbAddBox(ms.brass, 0.58, 1.32, 0.10, 0.28, 0.34, 0.26)

	// 6. First-Order Rotating Brass & Crystal Bullseye Fresnel Lens Assembly (y = 2.02 .. 3.92)
	const lensYCenter = 2.96
	const lensR = 0.78
	// Lower brass carriage table & 8 brass support struts
	mlhbAddTorus(ms.brass, 0, 2.02, 0, lensR, 0.040, 24, 8)
	mlhbAddTorus(ms.brass, 0, 2.38, 0, lensR, 0.026, 24, 8)
	mlhbAddTorus(ms.brass, 0, 3.54, 0, lensR, 0.026, 24, 8)
	mlhbAddTorus(ms.brass, 0, 3.88, 0, lensR*0.58, 0.032, 20, 8)

	const flashPanels = 8
	for i := 0; i < flashPanels; i++ {
		ang := float64(i) / float64(flashPanels) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Vertical brass armature rib from carriage to upper crown
		mlhbAddTube(ms.brass,
			mlhbV3(0.54*ca, 1.92, 0.54*sa),
			mlhbV3(lensR*ca, 2.06, lensR*sa),
			0.022, 0.022, 6, true)
		mlhbAddTube(ms.brass,
			mlhbV3(lensR*ca, 2.06, lensR*sa),
			mlhbV3(lensR*ca, 3.54, lensR*sa),
			0.020, 0.020, 6, true)
		mlhbAddTube(ms.brass,
			mlhbV3(lensR*ca, 3.54, lensR*sa),
			mlhbV3(lensR*0.56*ca, 3.90, lensR*0.56*sa),
			0.018, 0.016, 6, true)

		// Concentric stepped crystal bullseye flash panel centered between ribs
		pAng := ang + math.Pi/float64(flashPanels)
		pca, psa := math.Cos(pAng), math.Sin(pAng)
		bx, bz := (lensR-0.01)*pca, (lensR-0.01)*psa
		// Central bullseye convex crystal lens
		mlhbAddEllipsoid(ms.crystal, bx, lensYCenter, bz, 0.14, 0.14, 0.14, 6, 10)
		// Two concentric stepped crystal Fresnel dioptric rings around each bullseye
		for _, ringRad := range []float64{0.22, 0.30} {
			const segPts = 12
			tAxis := mlhbV3(-psa, 0, pca)
			uAxis := mlhbV3(0, 1, 0)
			for s := 0; s < segPts; s++ {
				a0 := float64(s) / float64(segPts) * 2 * math.Pi
				a1 := float64(s+1) / float64(segPts) * 2 * math.Pi
				q0 := mlhbV3(bx, lensYCenter, bz).
					add(tAxis.mul(ringRad * math.Cos(a0))).
					add(uAxis.mul(ringRad * math.Sin(a0)))
				q1 := mlhbV3(bx, lensYCenter, bz).
					add(tAxis.mul(ringRad * math.Cos(a1))).
					add(uAxis.mul(ringRad * math.Sin(a1)))
				mlhbAddTube(ms.crystal, q0, q1, 0.022, 0.022, 5, false)
			}
		}
		// Brass panel framing bezel
		mlhbAddRotatedBox(ms.brass, (lensR+0.01)*pca, lensYCenter+0.44, (lensR+0.01)*psa, 0.025, 0.03, 0.54, -pAng)
		mlhbAddRotatedBox(ms.brass, (lensR+0.01)*pca, lensYCenter-0.44, (lensR+0.01)*psa, 0.025, 0.03, 0.54, -pAng)
	}

	// Upper & lower catadioptric crystal prism crown rings (classic beehive silhouette)
	for step := 0; step < 5; step++ {
		t := float64(step) / 4.0
		yTop := 3.56 + t*0.32
		rTop := lensR * (0.98 - 0.38*t)
		mlhbAddTorus(ms.crystal, 0, yTop, 0, rTop, 0.034, 24, 6)
	}
	for step := 0; step < 3; step++ {
		t := float64(step) / 2.0
		yBot := 2.08 + t*0.24
		rBot := lensR * (0.86 + 0.12*t)
		mlhbAddTorus(ms.crystal, 0, yBot, 0, rBot, 0.032, 24, 6)
	}

	// Central incandescent / oil-vapor lamp burner & glowing mantle inside the lens
	mlhbAddCylinder(ms.brass, 0, 0, 2.02, 2.62, 0.11, 0.08, 12, true, true)
	mlhbAddCylinder(ms.brass, 0, 0, 2.62, 2.74, 0.14, 0.12, 12, true, true)
	// Emissive lamp mantle core
	mlhbAddEllipsoid(ms.emitter, 0, lensYCenter, 0, 0.22, 0.30, 0.22, 8, 12)
	// Brass exhaust chimney above lamp
	mlhbAddCylinder(ms.brass, 0, 0, 3.26, 4.48, 0.09, 0.075, 12, false, true)

	// 7. Weathered verdigris copper cupola dome & ventilator ball (y = 4.50 .. 6.80)
	mlhbAddDome(ms.copper, 0, 4.50, 0, lanternR+0.08, 1.18, 10, 16)
	// Standing copper roof ribs
	for i := 0; i < 16; i++ {
		ang := float64(i) / 16.0 * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		for seg := 0; seg < 6; seg++ {
			phi0 := float64(seg) / 6.0 * math.Pi * 0.5
			phi1 := float64(seg+1) / 6.0 * math.Pi * 0.5
			rDome := lanternR + 0.09
			p0 := mlhbV3(rDome*math.Sin(phi0)*ca, 4.50+1.19*math.Cos(phi0), rDome*math.Sin(phi0)*sa)
			p1 := mlhbV3(rDome*math.Sin(phi1)*ca, 4.50+1.19*math.Cos(phi1), rDome*math.Sin(phi1)*sa)
			mlhbAddTube(ms.copper, p0, p1, 0.016, 0.016, 5, false)
		}
	}
	// Ventilator neck, spherical copper vent cowl, and brass lightning rod + weathervane
	mlhbAddCylinder(ms.copper, 0, 0, 5.62, 5.88, 0.22, 0.18, 12, false, true)
	mlhbAddEllipsoid(ms.copper, 0, 6.04, 0, 0.28, 0.24, 0.28, 8, 14)
	mlhbAddTorus(ms.brass, 0, 6.04, 0, 0.29, 0.020, 16, 6)
	mlhbAddCylinder(ms.brass, 0, 0, 6.26, 6.80, 0.022, 0.008, 8, false, true)
	// Weathervane arrow (seeded orientation)
	vaneYaw := rng.rangeFloat(0, 2*math.Pi)
	mlhbAddRotatedBox(ms.brass, 0, 6.54, 0, 0.58, 0.025, 0.018, vaneYaw)
	mlhbAddRotatedBox(ms.brass, -0.24*math.Cos(vaneYaw), 6.54, 0.24*math.Sin(vaneYaw), 0.14, 0.11, 0.016, vaneYaw)
}

// --- Style 2: Harbor Breakwater Tubular Steel Skeletal Daymark Beacon Tower ---

func mlhbBuildBreakwater(ms *mlhbMeshSet, opts mlhbOptions, rng *mlhbRNG) {
	// 1. Stone-jetty riprap boulders & octagonal poured-concrete caisson plinth (y = 0 .. 1.35)
	mlhbAddCylinder(ms.stone, 0, 0, 0.0, 0.52, 1.56, 1.44, 8, true, true)
	mlhbAddCylinder(ms.stone, 0, 0, 0.52, 1.32, 1.36, 1.24, 8, true, true)
	// Chamfered concrete coping collar
	mlhbAddCylinder(ms.stone, 0, 0, 1.32, 1.42, 1.28, 1.22, 8, true, true)

	// Ring of coastal armor-stone breakwater boulders around the base
	const boulders = 12
	for i := 0; i < boulders; i++ {
		ang := float64(i)/float64(boulders)*2*math.Pi + rng.rangeFloat(-0.14, 0.14)
		dist := rng.rangeFloat(1.30, 1.58)
		rx := rng.rangeFloat(0.28, 0.44)
		ry := rng.rangeFloat(0.22, 0.36)
		rz := rng.rangeFloat(0.28, 0.42)
		mlhbAddRock(ms.stone, dist*math.Cos(ang), ry*0.62, dist*math.Sin(ang), rx, ry, rz, rng)
	}
	// Mooring bollard cleat on jetty plinth
	mlhbAddCylinder(ms.iron, 1.05, 0, 1.40, 1.66, 0.075, 0.068, 10, false, true)
	mlhbAddCylinder(ms.iron, 1.05, 0, 1.64, 1.70, 0.11, 0.10, 10, true, true)

	// 2. Four battered tubular steel legs & X-braced skeletal tower (y = 1.42 .. 6.45)
	const yBase = 1.42
	const yDeck = 6.42
	const rBase = 0.96
	const rTop = 0.58
	levels := []float64{1.42, 2.67, 3.92, 5.17, 6.42}

	legPos := func(corner int, y float64) mlhbVec3 {
		t := (y - yBase) / (yDeck - yBase)
		r := rBase + (rTop-rBase)*t
		ang := float64(corner)*math.Pi*0.5 + math.Pi*0.25
		return mlhbV3(r*math.Cos(ang), y, r*math.Sin(ang))
	}

	// Anchor baseplates & 4 battered tubular steel legs (alternating red/green & white marine bands)
	for c := 0; c < 4; c++ {
		pB := legPos(c, yBase)
		mlhbAddBox(ms.iron, pB.x, yBase+0.03, pB.z, 0.24, 0.06, 0.24)
		for bay := 0; bay < len(levels)-1; bay++ {
			p0 := legPos(c, levels[bay])
			p1 := legPos(c, levels[bay+1])
			sub := ms.steelColor
			if bay == 1 {
				sub = ms.steelWhite
			}
			mlhbAddTube(sub, p0, p1, 0.055, 0.052, 8, true)
		}
	}

	// Horizontal ring beams & diagonal X-braces across all 4 faces
	for bay := 0; bay < len(levels)-1; bay++ {
		y0, y1 := levels[bay], levels[bay+1]
		sub := ms.steelColor
		if bay == 1 {
			sub = ms.steelWhite
		}
		for c := 0; c < 4; c++ {
			cNext := (c + 1) % 4
			a0 := legPos(c, y0)
			b0 := legPos(cNext, y0)
			a1 := legPos(c, y1)
			b1 := legPos(cNext, y1)
			// Upper horizontal tie beam
			mlhbAddTube(sub, a1, b1, 0.034, 0.034, 6, false)
			// X-braces
			mlhbAddTube(sub, a0, b1, 0.024, 0.024, 6, false)
			mlhbAddTube(sub, b0, a1, 0.024, 0.024, 6, false)
		}
	}

	// 3. High-visibility slatted maritime daymark target boards on upper bays (y = 3.92 .. 6.22)
	for c := 0; c < 4; c++ {
		ang := float64(c) * math.Pi * 0.5
		if c == 0 {
			// Leave +X face clear for caged access ladder.
			continue
		}
		rMid := 0.52
		cx, cz := rMid*math.Cos(ang), rMid*math.Sin(ang)
		// White outer daymark slat frame
		mlhbAddRotatedBox(ms.steelWhite, cx, 5.10, cz, 0.04, 1.56, 0.78, -ang)
		// Inner high-contrast marine red/green daymark panel
		mlhbAddRotatedBox(ms.steelColor, (rMid+0.025)*math.Cos(ang), 5.10, (rMid+0.025)*math.Sin(ang), 0.025, 1.12, 0.54, -ang)
	}

	// 4. Caged access ladder up +X face (y = 1.42 .. 6.45)
	const ladX = 0.88
	const ladHalfW = 0.20
	mlhbAddTube(ms.iron, mlhbV3(ladX, yBase, -ladHalfW), mlhbV3(0.66, yDeck+0.90, -ladHalfW), 0.020, 0.020, 6, true)
	mlhbAddTube(ms.iron, mlhbV3(ladX, yBase, ladHalfW), mlhbV3(0.66, yDeck+0.90, ladHalfW), 0.020, 0.020, 6, true)
	const rungs = 15
	for i := 0; i < rungs; i++ {
		t := float64(i) / float64(rungs-1)
		y := yBase + 0.22 + t*(yDeck-yBase-0.12)
		x := ladX + (0.66-ladX)*t
		mlhbAddTube(ms.iron, mlhbV3(x, y, -ladHalfW), mlhbV3(x, y, ladHalfW), 0.012, 0.012, 5, false)
	}
	// Safety cage hoops (from y = 3.2 upward)
	for _, yHoop := range []float64{3.25, 4.15, 5.05, 5.95} {
		t := (yHoop - yBase) / (yDeck - yBase)
		xCage := ladX + (0.66-ladX)*t + 0.34
		// Semicircular safety hoop around ladder back
		const hoopSegs = 10
		for s := 0; s < hoopSegs; s++ {
			a0 := -math.Pi*0.5 + float64(s)/float64(hoopSegs)*math.Pi
			a1 := -math.Pi*0.5 + float64(s+1)/float64(hoopSegs)*math.Pi
			p0 := mlhbV3(xCage+0.34*math.Cos(a0), yHoop, 0.34*math.Sin(a0))
			p1 := mlhbV3(xCage+0.34*math.Cos(a1), yHoop, 0.34*math.Sin(a1))
			mlhbAddTube(ms.iron, p0, p1, 0.012, 0.012, 5, false)
		}
	}
	// Vertical cage spine straps
	for _, ang := range []float64{-math.Pi * 0.25, 0, math.Pi * 0.25} {
		pBot := mlhbV3(ladX+(0.66-ladX)*0.36+0.34+0.34*math.Cos(ang), 3.25, 0.34*math.Sin(ang))
		pTop := mlhbV3(ladX+(0.66-ladX)*0.90+0.34+0.34*math.Cos(ang), 5.95, 0.34*math.Sin(ang))
		mlhbAddTube(ms.iron, pBot, pTop, 0.011, 0.011, 5, false)
	}

	// 5. Top service platform, guardrail & marine battery cabinet (y = 6.42 .. 7.42)
	mlhbAddCylinder(ms.iron, 0, 0, yDeck, yDeck+0.10, 0.92, 0.92, 12, true, true)
	mlhbAddTorus(ms.steelWhite, 0, yDeck+1.00, 0, 0.88, 0.022, 20, 6)
	mlhbAddTorus(ms.steelWhite, 0, yDeck+0.56, 0, 0.88, 0.016, 20, 6)
	for i := 0; i < 8; i++ {
		ang := float64(i) / 8.0 * 2 * math.Pi
		mlhbAddCylinder(ms.steelWhite, 0.88*math.Cos(ang), 0.88*math.Sin(ang), yDeck+0.08, yDeck+1.02, 0.020, 0.020, 6, false, true)
	}
	// Weatherproof marine battery & controller cabinet
	mlhbAddBox(ms.steelWhite, -0.34, yDeck+0.42, -0.24, 0.44, 0.62, 0.34)
	mlhbAddBox(ms.iron, -0.34, yDeck+0.42, -0.06, 0.38, 0.54, 0.02)

	// 6. Tilted photovoltaic solar panel array on south side (-Z)
	const solY = yDeck + 0.54
	mlhbAddTube(ms.iron, mlhbV3(0.0, yDeck+0.08, -0.45), mlhbV3(0.0, solY, -0.78), 0.025, 0.025, 6, true)
	// Angled solar frame & deep-navy PV cell surface (built as tilted box via explicit quad/frame)
	mlhbAddTiltedPanel(ms.iron, 0.0, solY+0.04, -0.80, 0.82, 0.56, 0.04, 0.58)
	mlhbAddTiltedPanel(ms.solar, 0.0, solY+0.065, -0.815, 0.74, 0.48, 0.02, 0.58)

	// 7. Octahedral marine radar reflector on mast bracket (+Z side)
	mlhbAddTube(ms.iron, mlhbV3(0, yDeck+0.10, 0.48), mlhbV3(0, yDeck+1.26, 0.54), 0.018, 0.018, 6, true)
	rc := mlhbV3(0, yDeck+1.34, 0.54)
	const refR = 0.22
	mlhbAddBox(ms.steelWhite, rc.x, rc.y, rc.z, refR*2, refR*2, 0.014)
	mlhbAddBox(ms.steelWhite, rc.x, rc.y, rc.z, 0.014, refR*2, refR*2)
	mlhbAddBox(ms.steelWhite, rc.x, rc.y, rc.z, refR*2, 0.014, refR*2)

	// 8. Central beacon pedestal & marine LED navigation lantern (y = 6.52 .. 8.50)
	mlhbAddCylinder(ms.steelColor, 0, 0, yDeck+0.10, 7.56, 0.20, 0.16, 12, false, true)
	mlhbAddCylinder(ms.iron, 0, 0, 7.56, 7.72, 0.24, 0.22, 12, true, true)
	// Translucent polycarbonate Fresnel drum optic
	mlhbAddHollowCylinder(ms.crystal, 0, 0, 7.72, 8.16, 0.15, 0.19, 16)
	// Emissive LED beacon emitter core
	mlhbAddCylinder(ms.emitter, 0, 0, 7.76, 8.12, 0.12, 0.12, 12, true, true)
	// Protective lantern cage ribs & cast-aluminum cap with bird-spike crown
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2 * math.Pi
		mlhbAddCylinder(ms.iron, 0.21*math.Cos(ang), 0.21*math.Sin(ang), 7.70, 8.20, 0.010, 0.010, 5, false, false)
	}
	mlhbAddCylinder(ms.steelColor, 0, 0, 8.16, 8.28, 0.23, 0.16, 12, true, true)
	mlhbAddDome(ms.steelColor, 0, 8.26, 0, 0.16, 0.10, 5, 12)
	// Anti-perch bird spikes
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2 * math.Pi
		p0 := mlhbV3(0.06*math.Cos(ang), 8.34, 0.06*math.Sin(ang))
		p1 := mlhbV3(0.16*math.Cos(ang), 8.50, 0.16*math.Sin(ang))
		mlhbAddTube(ms.iron, p0, p1, 0.006, 0.002, 4, true)
	}
}

// mlhbAddTiltedPanel appends a rectangular panel pitched around X by pitchRad.
func mlhbAddTiltedPanel(sm *mlhbSubmesh, cx, cy, cz, w, h, thick, pitchRad float64) {
	hx, hy, hz := w*0.5, h*0.5, thick*0.5
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	pt := func(lx, ly, lz float64) mlhbVec3 {
		ry := ly*cp - lz*sp
		rz := ly*sp + lz*cp
		return mlhbV3(cx+lx, cy+ry, cz+rz)
	}
	sm.addFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 0, 0, w, h)
	sm.addFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 0, 0, w, h)
	sm.addFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 0, 0, thick, h)
	sm.addFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 0, 0, thick, h)
	sm.addFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 0, 0, w, thick)
	sm.addFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 0, 0, w, thick)
}

// --- Style 3: Ancient Coastal Rocky-Headland Stone Signal Fire-Brazier Beacon ---

func mlhbBuildFireBeacon(ms *mlhbMeshSet, opts mlhbOptions, rng *mlhbRNG) {
	// 1. Stratified coastal rocky-headland outcrop (y = 0 .. 1.05)
	mlhbAddCylinder(ms.stone, 0, 0, 0.0, 0.48, 2.08, 1.84, 10, true, true)
	mlhbAddCylinder(ms.stone, 0, 0, 0.48, 0.92, 1.76, 1.54, 10, true, true)
	const headRocks = 14
	for i := 0; i < headRocks; i++ {
		ang := float64(i)/float64(headRocks)*2*math.Pi + rng.rangeFloat(-0.15, 0.15)
		dist := rng.rangeFloat(1.48, 1.88)
		rx := rng.rangeFloat(0.38, 0.62)
		ry := rng.rangeFloat(0.28, 0.56)
		rz := rng.rangeFloat(0.36, 0.58)
		mlhbAddRock(ms.stone, dist*math.Cos(ang), ry*0.64, dist*math.Sin(ang), rx, ry, rz, rng)
	}

	// 2. Battered dry-stone circular signal tower with coursed masonry rings (y = 0.88 .. 3.42)
	const courses = 7
	const towerY0 = 0.88
	const towerY1 = 3.38
	courseH := (towerY1 - towerY0) / float64(courses)
	for c := 0; c < courses; c++ {
		t0 := float64(c) / float64(courses)
		t1 := float64(c+1) / float64(courses)
		y0 := towerY0 + t0*(towerY1-towerY0)
		y1 := towerY0 + t1*(towerY1-towerY0)
		r0 := 1.48 - 0.24*t0 + rng.rangeFloat(-0.018, 0.018)
		r1 := 1.48 - 0.24*t1 + rng.rangeFloat(-0.018, 0.018)
		mlhbAddCylinder(ms.stone, 0, 0, y0, y1, r0, r1, 12, false, true)
		// Individual projecting ashlar quoins/blocks for masonry relief
		const blocks = 10
		for b := 0; b < blocks; b++ {
			ang := (float64(b)+0.5*float64(c%2))/float64(blocks)*2*math.Pi + rng.rangeFloat(-0.04, 0.04)
			rBlk := (r0+r1)*0.5 + rng.rangeFloat(0.0, 0.03)
			bx, bz := rBlk*math.Cos(ang), rBlk*math.Sin(ang)
			mlhbAddRotatedBox(ms.stone, bx, (y0+y1)*0.5, bz, 0.14, courseH*0.86, 0.52, -ang)
		}
	}

	// 3. Projecting stone corbels & crenellated watch-platform parapet (y = 3.32 .. 4.02)
	mlhbAddCylinder(ms.stone, 0, 0, 3.34, 3.54, 1.38, 1.44, 16, true, true)
	const corbels = 12
	for i := 0; i < corbels; i++ {
		ang := float64(i) / float64(corbels) * 2 * math.Pi
		cx, cz := 1.30*math.Cos(ang), 1.30*math.Sin(ang)
		mlhbAddRotatedBox(ms.stone, cx, 3.24, cz, 0.24, 0.24, 0.18, -ang)
	}
	// 8 crenellated parapet merlons around the circular top deck
	const merlons = 8
	for i := 0; i < merlons; i++ {
		ang := float64(i) / float64(merlons) * 2 * math.Pi
		mx, mz := 1.32*math.Cos(ang), 1.32*math.Sin(ang)
		mlhbAddRotatedBox(ms.stone, mx, 3.78, mz, 0.22, 0.48, 0.54, -ang)
	}

	// 4. External curved stone access steps wrapping up the lower headland (+Z/+X flank)
	const steps = 8
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps-1)
		ang := 0.25 + t*1.35
		rStep := 1.82 - t*0.24
		yStep := 0.22 + t*1.58
		sx, sz := rStep*math.Cos(ang), rStep*math.Sin(ang)
		mlhbAddRotatedBox(ms.stone, sx, yStep*0.5, sz, 0.58, yStep, 0.44, -ang)
	}
	// Reserve stacked firewood logs beside the stair landing
	for row := 0; row < 3; row++ {
		count := 4 - row
		for k := 0; k < count; k++ {
			off := (float64(k) - float64(count-1)*0.5) * 0.13
			yLog := 0.96 + float64(row)*0.11
			p0 := mlhbV3(-1.35+off, yLog, 0.95)
			p1 := mlhbV3(-1.35+off, yLog, 1.55)
			mlhbAddTube(ms.timber, p0, p1, 0.055, 0.050, 7, true)
		}
	}

	// 5. Raised stone hearth & forged-iron signal brazier basket (y = 3.54 .. 4.78)
	mlhbAddCylinder(ms.stone, 0, 0, 3.54, 3.82, 0.88, 0.78, 12, false, true)
	// Four forged-iron tripod/quadruped brazier legs with riveted collar
	const legs = 4
	for i := 0; i < legs; i++ {
		ang := float64(i)/float64(legs)*2*math.Pi + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		mlhbAddTube(ms.iron,
			mlhbV3(0.68*ca, 3.78, 0.68*sa),
			mlhbV3(0.56*ca, 4.18, 0.56*sa),
			0.045, 0.038, 6, true)
		// Outer scrolled iron buttress strut
		mlhbAddTube(ms.iron,
			mlhbV3(0.82*ca, 3.56, 0.82*sa),
			mlhbV3(0.64*ca, 4.30, 0.64*sa),
			0.028, 0.024, 6, true)
	}
	// Heavy riveted iron fire-bowl base, grate & upper basket rings
	mlhbAddCylinder(ms.iron, 0, 0, 4.10, 4.24, 0.58, 0.66, 16, true, true)
	mlhbAddTorus(ms.iron, 0, 4.24, 0, 0.66, 0.036, 20, 8)
	mlhbAddTorus(ms.iron, 0, 4.54, 0, 0.78, 0.032, 20, 8)
	mlhbAddTorus(ms.iron, 0, 4.82, 0, 0.88, 0.038, 20, 8)
	// 12 curved vertical wrought-iron basket ribs
	const basketRibs = 12
	for i := 0; i < basketRibs; i++ {
		ang := float64(i) / float64(basketRibs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mlhbV3(0.64*ca, 4.20, 0.64*sa)
		p1 := mlhbV3(0.78*ca, 4.54, 0.78*sa)
		p2 := mlhbV3(0.88*ca, 4.84, 0.88*sa)
		mlhbAddTube(ms.iron, p0, p1, 0.022, 0.020, 5, false)
		mlhbAddTube(ms.iron, p1, p2, 0.020, 0.018, 5, true)
	}

	// 6. Criss-crossed timber pyre logs inside the brazier (y = 4.24 .. 4.78)
	const pyreLogs = 10
	for i := 0; i < pyreLogs; i++ {
		ang := float64(i)/float64(pyreLogs)*2*math.Pi + rng.rangeFloat(-0.15, 0.15)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rOut := rng.rangeFloat(0.54, 0.72)
		yTop := rng.rangeFloat(4.58, 4.84)
		p0 := mlhbV3(rOut*ca, 4.24, rOut*sa)
		p1 := mlhbV3(-0.18*ca, yTop, -0.18*sa)
		mlhbAddTube(ms.timber, p0, p1, 0.062, 0.048, 7, true)
	}

	// 7. Glowing ember bed & roaring procedural beacon flames (y = 4.30 .. 5.80)
	// Glowing/charred coal bed mound
	mlhbAddDome(ms.emitter, 0, 4.24, 0, 0.62, 0.34, 6, 12)
	if opts.Lit {
		// Central tall bright core flame tongue
		mlhbAddFlameTongue(ms.emitter, 0, 4.46, 0, 0.34, 1.32,
			rng.rangeFloat(-0.10, 0.10), rng.rangeFloat(-0.10, 0.10), 1.4, 8)
		// Ring of 6 outer curled amber-orange flame tongues
		for i := 0; i < 6; i++ {
			ang := float64(i)/6.0*2*math.Pi + rng.rangeFloat(-0.2, 0.2)
			rF := rng.rangeFloat(0.22, 0.40)
			hF := rng.rangeFloat(0.76, 1.18)
			lean := rng.rangeFloat(0.08, 0.22)
			mlhbAddFlameTongue(ms.flameOuter,
				rF*math.Cos(ang), 4.42, rF*math.Sin(ang),
				rng.rangeFloat(0.16, 0.24), hF,
				lean*math.Cos(ang+0.5), lean*math.Sin(ang+0.5),
				rng.rangeFloat(-1.8, 1.8), 7)
		}
		// Rising glowing spark embers above the brazier
		for i := 0; i < 5; i++ {
			ang := rng.rangeFloat(0, 2*math.Pi)
			rS := rng.rangeFloat(0.10, 0.42)
			yS := rng.rangeFloat(5.22, 5.76)
			mlhbAddEllipsoid(ms.emitter, rS*math.Cos(ang), yS, rS*math.Sin(ang), 0.032, 0.048, 0.032, 4, 6)
		}
	}
}

// --- Material palette & scene assembly ---

func mlhbBuildMaterials(opts mlhbOptions) map[string]scenemodel.Material {
	// Marine steel primary color tracks -beacon-color (red or green for harbor daymarks, or amber/white).
	steelCol := [3]float32{0.78, 0.14, 0.12} // marine port red
	switch opts.BeaconColor {
	case "green":
		steelCol = [3]float32{0.11, 0.48, 0.24} // marine starboard green
	case "amber":
		steelCol = [3]float32{0.82, 0.56, 0.10} // marine yellow/amber special mark
	case "white":
		steelCol = [3]float32{0.84, 0.86, 0.88}
	}

	// Emissive beacon glow & base color
	emitBase := [3]float32{0.34, 0.30, 0.24}
	emitGlow := math3d.Vec3{}
	flameBase := [3]float32{0.42, 0.22, 0.10}
	flameGlow := math3d.Vec3{}

	if opts.Lit {
		if opts.Style == "firebeacon" {
			emitBase = [3]float32{1.00, 0.86, 0.48}
			emitGlow = math3d.Vec3{X: 3.10, Y: 1.85, Z: 0.45}
			flameBase = [3]float32{0.98, 0.44, 0.10}
			flameGlow = math3d.Vec3{X: 2.60, Y: 0.92, Z: 0.14}
		} else {
			switch opts.BeaconColor {
			case "red":
				emitBase = [3]float32{1.00, 0.26, 0.18}
				emitGlow = math3d.Vec3{X: 2.80, Y: 0.30, Z: 0.16}
			case "green":
				emitBase = [3]float32{0.24, 1.00, 0.44}
				emitGlow = math3d.Vec3{X: 0.22, Y: 2.60, Z: 0.52}
			case "white":
				emitBase = [3]float32{1.00, 0.98, 0.94}
				emitGlow = math3d.Vec3{X: 2.80, Y: 2.75, Z: 2.55}
			default: // amber / warm Fresnel lamp
				emitBase = [3]float32{1.00, 0.90, 0.64}
				emitGlow = math3d.Vec3{X: 3.00, Y: 2.25, Z: 1.05}
			}
		}
	} else if opts.Style == "firebeacon" {
		// Cold ash & charcoal bed when unlit.
		emitBase = [3]float32{0.18, 0.17, 0.16}
	}

	return map[string]scenemodel.Material{
		"burnished_brass": {
			Name:      "burnished_brass",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.65, Z: 0.28, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.90,
		},
		"crystal_fresnel": {
			Name:        "crystal_fresnel",
			BaseColor:   math3d.Vec4{X: 0.84, Y: 0.94, Z: 0.97, W: 0.42},
			Roughness:   0.08,
			Metallic:    0.06,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		},
		"copper_dome": {
			Name:      "copper_dome",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.50, Z: 0.43, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.68,
		},
		"cast_iron": {
			Name:      "cast_iron",
			BaseColor: math3d.Vec4{X: 0.17, Y: 0.19, Z: 0.21, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.80,
		},
		"coastal_stone": {
			Name:      "coastal_stone",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.54, Z: 0.49, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.03,
		},
		"marine_steel_primary": {
			Name:      "marine_steel_primary",
			BaseColor: math3d.Vec4{X: steelCol[0], Y: steelCol[1], Z: steelCol[2], W: 1.0},
			Roughness: 0.38,
			Metallic:  0.35,
		},
		"marine_steel_white": {
			Name:      "marine_steel_white",
			BaseColor: math3d.Vec4{X: 0.91, Y: 0.92, Z: 0.90, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.25,
		},
		"solar_panel": {
			Name:      "solar_panel",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.13, Z: 0.28, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.45,
		},
		"weathered_timber": {
			Name:      "weathered_timber",
			BaseColor: math3d.Vec4{X: 0.30, Y: 0.20, Z: 0.12, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.02,
		},
		"beacon_emissive": {
			Name:      "beacon_emissive",
			BaseColor: math3d.Vec4{X: emitBase[0], Y: emitBase[1], Z: emitBase[2], W: 1.0},
			Emissive:  emitGlow,
			Roughness: 0.20,
			Metallic:  0.04,
		},
		"beacon_flame_outer": {
			Name:      "beacon_flame_outer",
			BaseColor: math3d.Vec4{X: flameBase[0], Y: flameBase[1], Z: flameBase[2], W: 1.0},
			Emissive:  flameGlow,
			Roughness: 0.28,
			Metallic:  0.02,
		},
	}
}

func mlhbBuildScene(opts mlhbOptions) (*scenemodel.Built, mlhbReport, error) {
	if opts.Style == "" {
		opts.Style = mlhbDefaultStyle
	}
	if opts.BeaconColor == "" {
		opts.BeaconColor = mlhbDefaultBeaconColor(opts.Style)
	}
	defW, defD, defH := mlhbDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW <= 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD <= 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH <= 0 {
		targetH = defH
	}

	rng := mlhbNewRNG(opts.Seed)
	ms := mlhbNewMeshSet()

	switch opts.Style {
	case "fresnel":
		mlhbBuildFresnel(ms, opts, rng)
	case "breakwater":
		mlhbBuildBreakwater(ms, opts, rng)
	case "firebeacon":
		mlhbBuildFireBeacon(ms, opts, rng)
	default:
		return nil, mlhbReport{}, fmt.Errorf("gen mesh lighthousebeacon: unsupported style %q", opts.Style)
	}

	// Compute raw bounds to ground on y=0, center on X/Z, and match target dimensions.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range ms.all() {
		for _, v := range sm.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-6)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-6)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-6)
	shiftX := -0.5 * (rawMin[0] + rawMax[0])
	shiftY := -rawMin[1]
	shiftZ := -0.5 * (rawMin[2] + rawMax[2])
	sx := targetW / rawW
	sy := targetH / rawH
	sz := targetD / rawD

	for _, sm := range ms.all() {
		if len(sm.positions) > 0 {
			sm.transformBounds(shiftX, shiftY, shiftZ, sx, sy, sz)
		}
	}

	mats := mlhbBuildMaterials(opts)
	entries := []struct {
		sm  *mlhbSubmesh
		key string
	}{
		{ms.brass, "burnished_brass"},
		{ms.crystal, "crystal_fresnel"},
		{ms.copper, "copper_dome"},
		{ms.iron, "cast_iron"},
		{ms.stone, "coastal_stone"},
		{ms.steelColor, "marine_steel_primary"},
		{ms.steelWhite, "marine_steel_white"},
		{ms.solar, "solar_panel"},
		{ms.timber, "weathered_timber"},
		{ms.emitter, "beacon_emissive"},
		{ms.flameOuter, "beacon_flame_outer"},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := mats[e.key]
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lighthouse_beacon")
	if err := root.AddChild(node); err != nil {
		return nil, mlhbReport{}, fmt.Errorf("gen mesh lighthousebeacon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lighthouse_beacon": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lighthouse_beacon",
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

	rep := mlhbReport{
		Style:       opts.Style,
		BeaconColor: opts.BeaconColor,
		Width:       mlhbRound6(bMax[0] - bMin[0]),
		Depth:       mlhbRound6(bMax[2] - bMin[2]),
		Height:      mlhbRound6(bMax[1] - bMin[1]),
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mlhbCleanVec3(bMin),
		BoundsMax:   mlhbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlhbRound6(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mlhbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = mlhbRound6(v[i])
	}
	return v
}

func mlhbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlighthousebeacon-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func mlhbWriteGLB(outPath string, opts mlhbOptions) (mlhbReport, error) {
	built, rep, err := mlhbBuildScene(opts)
	if err != nil {
		return mlhbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlhbReport{}, fmt.Errorf("gen mesh lighthousebeacon: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlhbReport{}, fmt.Errorf("gen mesh lighthousebeacon: mkdir: %w", err)
	}
	if err := mlhbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlhbReport{}, fmt.Errorf("gen mesh lighthousebeacon: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
