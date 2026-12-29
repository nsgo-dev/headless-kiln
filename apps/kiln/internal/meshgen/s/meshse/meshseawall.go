package meshse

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

var MeshseawallCommand = &clikit.Command{
	Name:    "meshseawall",
	Summary: "Generate procedural coastal seawall, stone quay, and tetrapod breakwater GLBs (concrete, quay, tetrapod)",
	Define:  mswlDefine,
}

const (
	mswlDefaultStyle   = "concrete"
	mswlDefaultWidth   = 8.0
	mswlDefaultDepth   = 4.0
	mswlDefaultHeight  = 3.6
	mswlDefaultRailing = true
	mswlDefaultLadder  = true
	mswlDefaultArmor   = 10
	mswlDefaultSeed    = int64(1)
)

type mswlOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Railing bool
	Ladder  bool
	Armor   int
	Seed    int64
}

type mswlReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Railing   bool       `json:"railing"`
	Ladder    bool       `json:"ladder"`
	Armor     int        `json:"armor"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	MinY      float64    `json:"minY"`
	MaxY      float64    `json:"maxY"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mswlResult struct {
	clikit.Result
	mswlReport
}

func mswlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		railing bool
		ladder  bool
		armor   int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mswlDefaultStyle, "seawall `style`: concrete, quay, or tetrapod; each is a section along the shore, kiln gen mesh jetty makes breakwaters that run out to sea and kiln gen mesh pier makes piers, docks and quays to moor at")
	fs.Float64Var(&width, "width", mswlDefaultWidth, "section `width` along shoreline in meters (2..40)")
	fs.Float64Var(&depth, "depth", mswlDefaultDepth, "embankment `depth` from seaward toe to promenade back in meters (1.5..20)")
	fs.Float64Var(&height, "height", mswlDefaultHeight, "seawall `height` from base to promenade coping in meters (1.5..12)")
	fs.BoolVar(&railing, "railing", mswlDefaultRailing, "include promenade safety handrail and mooring bollard")
	fs.BoolVar(&ladder, "ladder", mswlDefaultLadder, "include maintenance ladder (concrete) or stone access stairs (quay)")
	fs.IntVar(&armor, "armor", mswlDefaultArmor, "number of wave-dissipating tetrapod armor units for tetrapod style (0..40)")
	fs.Int64Var(&seed, "seed", mswlDefaultSeed, "deterministic PRNG `seed` for block, boulder, and tetrapod variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh seawall takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh seawall needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mswlValidStyle(style) {
			return clikit.Usagef("-style must be concrete, quay, or tetrapod, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 2.0 || width > 40.0 {
			return clikit.Usagef("-width must be finite and in [2, 40], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 1.5 || depth > 20.0 {
			return clikit.Usagef("-depth must be finite and in [1.5, 20], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.5 || height > 12.0 {
			return clikit.Usagef("-height must be finite and in [1.5, 12], got %v", height)
		}
		if armor < 0 || armor > 40 {
			return clikit.Usagef("-armor must be in [0, 40], got %d", armor)
		}

		opts := mswlOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Railing: railing,
			Ladder:  ladder,
			Armor:   armor,
			Seed:    seed,
		}

		rep, err := mswlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mswlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshseawall"},
			mswlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, mats=%d, verts=%d, tris=%d, y=[%.3g..%.3g])\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mswlValidStyle(s string) bool {
	switch s {
	case "concrete", "quay", "tetrapod":
		return true
	default:
		return false
	}
}

// mswlRNG is a deterministic xorshift64* PRNG.
type mswlRNG struct {
	state uint64
}

func mswlNewRNG(seed int64) *mswlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mswlRNG{state: s}
}

func (r *mswlRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mswlRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mswlRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mswlVec is a float64 3D vector for clean procedural geometry construction.
type mswlVec struct {
	x, y, z float64
}

func mswlV(x, y, z float64) mswlVec {
	return mswlVec{x: x, y: y, z: z}
}

func (v mswlVec) add(o mswlVec) mswlVec {
	return mswlVec{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mswlVec) sub(o mswlVec) mswlVec {
	return mswlVec{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mswlVec) scale(s float64) mswlVec {
	return mswlVec{v.x * s, v.y * s, v.z * s}
}

func (v mswlVec) dot(o mswlVec) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mswlVec) cross(o mswlVec) mswlVec {
	return mswlVec{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mswlVec) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mswlVec) norm() mswlVec {
	l := v.length()
	if l < 1e-12 {
		return mswlVec{0, 1, 0}
	}
	return mswlVec{v.x / l, v.y / l, v.z / l}
}

func (v mswlVec) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mswlUV(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

// mswlSubmesh accumulates triangle geometry for a single material slot.
type mswlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mswlSubmesh) addTri(p0, p1, p2 mswlVec, uv0, uv1, uv2 math3d.Vec2) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-10 {
		return
	}
	n32 := n.norm().to32()
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0.to32(), p1.to32(), p2.to32())
	m.normals = append(m.normals, n32, n32, n32)
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mswlSubmesh) addTriSmooth(p0, p1, p2, n0, n1, n2 mswlVec, uv0, uv1, uv2 math3d.Vec2) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	if e1.cross(e2).length() < 1e-10 {
		return
	}
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0.to32(), p1.to32(), p2.to32())
	m.normals = append(m.normals, n0.norm().to32(), n1.norm().to32(), n2.norm().to32())
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mswlSubmesh) addQuad(p0, p1, p2, p3 mswlVec, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-10 {
		n = p2.sub(p0).cross(p3.sub(p0))
		if n.length() < 1e-10 {
			return
		}
	}
	n32 := n.norm().to32()
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0.to32(), p1.to32(), p2.to32(), p3.to32())
	m.normals = append(m.normals, n32, n32, n32, n32)
	m.uvs = append(m.uvs, uv0, uv1, uv2, uv3)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

// addBox emits an axis-aligned box with outward-facing CCW triangles and world-scaled UVs.
func (m *mswlSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}

	p000 := mswlV(x0, y0, z0)
	p100 := mswlV(x1, y0, z0)
	p110 := mswlV(x1, y1, z0)
	p010 := mswlV(x0, y1, z0)
	p001 := mswlV(x0, y0, z1)
	p101 := mswlV(x1, y0, z1)
	p111 := mswlV(x1, y1, z1)
	p011 := mswlV(x0, y1, z1)

	// +Z front
	m.addQuad(p001, p101, p111, p011, mswlUV(0, 0), mswlUV(dx, 0), mswlUV(dx, dy), mswlUV(0, dy))
	// -Z back
	m.addQuad(p100, p000, p010, p110, mswlUV(0, 0), mswlUV(dx, 0), mswlUV(dx, dy), mswlUV(0, dy))
	// +X right
	m.addQuad(p101, p100, p110, p111, mswlUV(0, 0), mswlUV(dz, 0), mswlUV(dz, dy), mswlUV(0, dy))
	// -X left
	m.addQuad(p000, p001, p011, p010, mswlUV(0, 0), mswlUV(dz, 0), mswlUV(dz, dy), mswlUV(0, dy))
	// +Y top
	m.addQuad(p011, p111, p110, p010, mswlUV(0, 0), mswlUV(dx, 0), mswlUV(dx, dz), mswlUV(0, dz))
	// -Y bottom
	m.addQuad(p000, p100, p101, p001, mswlUV(0, 0), mswlUV(dx, 0), mswlUV(dx, dz), mswlUV(0, dz))
}

// addTaperedCyl emits a tapered cylinder between a and b with radii rA and rB.
func (m *mswlSubmesh) addTaperedCyl(a, b mswlVec, rA, rB float64, segs int, capA, capB bool) {
	axis := b.sub(a)
	length := axis.length()
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	up := mswlV(0, 1, 0)
	if math.Abs(dir.dot(up)) > 0.95 {
		up = mswlV(1, 0, 0)
	}
	uAxis := up.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	ringA := make([]mswlVec, segs)
	ringB := make([]mswlVec, segs)
	norms := make([]mswlVec, segs)

	dr := rA - rB
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := uAxis.scale(ca).add(vAxis.scale(sa))
		ringA[i] = a.add(radDir.scale(rA))
		ringB[i] = b.add(radDir.scale(rB))
		norms[i] = radDir.scale(length).add(dir.scale(dr)).norm()
	}

	circ := math.Pi * (rA + rB)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := circ * float64(i) / float64(segs)
		u1 := circ * float64(i+1) / float64(segs)
		m.addTriSmooth(ringA[i], ringA[j], ringB[j], norms[i], norms[j], norms[j],
			mswlUV(u0, 0), mswlUV(u1, 0), mswlUV(u1, length))
		m.addTriSmooth(ringA[i], ringB[j], ringB[i], norms[i], norms[j], norms[i],
			mswlUV(u0, 0), mswlUV(u1, length), mswlUV(u0, length))
	}

	if capA && rA > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(a, ringA[j], ringA[i], mswlUV(0.5, 0.5), mswlUV(1, 0.5), mswlUV(0.5, 1))
		}
	}
	if capB && rB > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(b, ringB[i], ringB[j], mswlUV(0.5, 0.5), mswlUV(1, 0.5), mswlUV(0.5, 1))
		}
	}
}

// addTorus emits a torus centered at center with normal along axis.
func (m *mswlSubmesh) addTorus(center, axis mswlVec, majorR, minorR float64, majSegs, minSegs int) {
	dir := axis.norm()
	ref := mswlV(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = mswlV(1, 0, 0)
	}
	uAxis := ref.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	ring := func(i, j int) (mswlVec, mswlVec) {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := uAxis.scale(ct).add(vAxis.scale(st))
		n := rad.scale(cp).add(dir.scale(sp)).norm()
		p := center.add(rad.scale(majorR + minorR*cp)).add(dir.scale(minorR * sp))
		return p, n
	}

	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			p00, n00 := ring(i, j)
			p10, n10 := ring(i+1, j)
			p11, n11 := ring(i+1, j+1)
			p01, n01 := ring(i, j+1)
			u0, u1 := float64(i)/float64(majSegs), float64(i+1)/float64(majSegs)
			v0, v1 := float64(j)/float64(minSegs), float64(j+1)/float64(minSegs)
			m.addTriSmooth(p00, p10, p11, n00, n10, n11, mswlUV(u0, v0), mswlUV(u1, v0), mswlUV(u1, v1))
			m.addTriSmooth(p00, p11, p01, n00, n11, n01, mswlUV(u0, v0), mswlUV(u1, v1), mswlUV(u0, v1))
		}
	}
}

// addExtrudedProfileX extrudes a closed 2D (z, y) polygon along X from x0 to x1.
// Profile points must be ordered counter-clockwise in the (z, y) plane so outward normals point away from the polygon.
func (m *mswlSubmesh) addExtrudedProfileX(x0, x1 float64, prof [][2]float64) {
	n := len(prof)
	if n < 3 || math.Abs(x1-x0) < 1e-6 {
		return
	}
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	dx := x1 - x0

	// Side faces around perimeter.
	vDist := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := prof[i][0], prof[i][1]
		z1, y1 := prof[j][0], prof[j][1]
		segLen := math.Hypot(z1-z0, y1-y0)
		p0 := mswlV(x0, y0, z0)
		p1 := mswlV(x0, y1, z1)
		p2 := mswlV(x1, y1, z1)
		p3 := mswlV(x1, y0, z0)
		m.addQuad(p0, p3, p2, p1,
			mswlUV(0, vDist), mswlUV(dx, vDist),
			mswlUV(dx, vDist+segLen), mswlUV(0, vDist+segLen))
		vDist += segLen
	}

	// End caps using centroid fan (profiles are star-shaped).
	cz, cy := 0.0, 0.0
	for _, pt := range prof {
		cz += pt[0]
		cy += pt[1]
	}
	cz /= float64(n)
	cy /= float64(n)

	c0 := mswlV(x0, cy, cz)
	c1 := mswlV(x1, cy, cz)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := prof[i][0], prof[i][1]
		z1, y1 := prof[j][0], prof[j][1]
		// -X end cap (normal -X)
		m.addTri(c0, mswlV(x0, y0, z0), mswlV(x0, y1, z1),
			mswlUV(cz, cy), mswlUV(z0, y0), mswlUV(z1, y1))
		// +X end cap (normal +X)
		m.addTri(c1, mswlV(x1, y1, z1), mswlV(x1, y0, z0),
			mswlUV(cz, cy), mswlUV(z1, y1), mswlUV(z0, y0))
	}
}

// addRock emits a faceted jagged coastal riprap boulder centered at center.
func (m *mswlSubmesh) addRock(center mswlVec, rx, ry, rz float64, rng *mswlRNG) {
	const rings = 5
	const slices = 8
	// Generate deterministic radial perturbation per grid point.
	grid := make([][]mswlVec, rings+1)
	for i := 0; i <= rings; i++ {
		grid[i] = make([]mswlVec, slices)
		phi := math.Pi * float64(i) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j < slices; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(slices)
			ct, st := math.Cos(theta), math.Sin(theta)
			jitter := 0.78 + 0.42*rng.float64()
			if i == 0 || i == rings {
				jitter = 0.88
			}
			// Slightly flatten the underside so boulders sit solidly.
			yScale := ry
			if cp < 0 {
				yScale *= 0.72
			}
			grid[i][j] = mswlV(
				center.x+rx*sp*ct*jitter,
				center.y+yScale*cp*jitter,
				center.z+rz*sp*st*jitter,
			)
		}
	}

	// Ensure pole vertices match across slices.
	topPole := grid[0][0]
	botPole := grid[rings][0]
	for j := 0; j < slices; j++ {
		grid[0][j] = topPole
		grid[rings][j] = botPole
	}

	for i := 0; i < rings; i++ {
		for j := 0; j < slices; j++ {
			jn := (j + 1) % slices
			p00 := grid[i][j]
			p10 := grid[i+1][j]
			p11 := grid[i+1][jn]
			p01 := grid[i][jn]
			u0, u1 := float64(j)/float64(slices), float64(j+1)/float64(slices)
			v0, v1 := float64(i)/float64(rings), float64(i+1)/float64(rings)
			if i < rings-1 {
				m.addTri(p00, p11, p10, mswlUV(u0, v0), mswlUV(u1, v1), mswlUV(u0, v1))
			}
			if i > 0 {
				m.addTri(p00, p01, p11, mswlUV(u0, v0), mswlUV(u1, v0), mswlUV(u1, v1))
			}
		}
	}
}

// addTetrapod emits an authentic 4-legged concrete wave-dissipating tetrapod
// centered at center with leg length legLen and Euler rotation (yaw, pitch, roll).
func (m *mswlSubmesh) addTetrapod(center mswlVec, legLen, yaw, pitch, roll float64) {
	// Standard tetrahedral unit directions.
	invS3 := 1.0 / math.Sqrt(3.0)
	dirs := [4]mswlVec{
		{invS3, invS3, invS3},
		{invS3, -invS3, -invS3},
		{-invS3, invS3, -invS3},
		{-invS3, -invS3, invS3},
	}

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cr, sr := math.Cos(roll), math.Sin(roll)

	rot := func(v mswlVec) mswlVec {
		// Roll around Z
		x1 := v.x*cr - v.y*sr
		y1 := v.x*sr + v.y*cr
		z1 := v.z
		// Pitch around X
		x2 := x1
		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp
		// Yaw around Y
		return mswlV(
			x2*cy+z2*sy,
			y2,
			-x2*sy+z2*cy,
		)
	}

	rBase := legLen * 0.34
	rTip := legLen * 0.19
	for _, d := range dirs {
		rd := rot(d).norm()
		// Start slightly inside the hub so legs fuse cleanly with no gaps.
		a := center.add(rd.scale(-legLen * 0.12))
		b := center.add(rd.scale(legLen))
		m.addTaperedCyl(a, b, rBase, rTip, 10, false, true)
		// Subtle beveled collar at tip.
		bEnd := center.add(rd.scale(legLen * 1.04))
		m.addTaperedCyl(b, bEnd, rTip, rTip*0.78, 10, false, true)
	}
}

// mswlHexToLinear converts #RRGGBB sRGB hex to linear RGB.
func mswlHexToLinear(hex string) [3]float32 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float32{0.5, 0.5, 0.5}
	}
	hexVal := func(b byte) int {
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
	toLin := func(hi, lo byte) float32 {
		v := float64(hexVal(hi)*16+hexVal(lo)) / 255.0
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return [3]float32{toLin(s[0], s[1]), toLin(s[2], s[3]), toLin(s[4], s[5])}
}

func mswlColor(hex string) math3d.Vec4 {
	c := mswlHexToLinear(hex)
	return math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1}
}

type mswlPalette struct {
	concrete   scenemodel.Material
	algae      scenemodel.Material
	granite    scenemodel.Material
	coping     scenemodel.Material
	timber     scenemodel.Material
	iron       scenemodel.Material
	steel      scenemodel.Material
	riprap     scenemodel.Material
	darkRecess scenemodel.Material
}

func mswlBuildPalette() mswlPalette {
	return mswlPalette{
		concrete: scenemodel.Material{
			Name:      "seawall_weathered_concrete",
			BaseColor: mswlColor("#9A9891"),
			Roughness: 0.86,
			Metallic:  0.0,
		},
		algae: scenemodel.Material{
			Name:      "seawall_waterline_algae",
			BaseColor: mswlColor("#3B4A37"),
			Roughness: 0.42,
			Metallic:  0.0,
		},
		granite: scenemodel.Material{
			Name:      "seawall_harbor_granite",
			BaseColor: mswlColor("#7B7A76"),
			Roughness: 0.88,
			Metallic:  0.0,
		},
		coping: scenemodel.Material{
			Name:      "seawall_granite_coping",
			BaseColor: mswlColor("#95928A"),
			Roughness: 0.80,
			Metallic:  0.0,
		},
		timber: scenemodel.Material{
			Name:      "seawall_tarred_timber",
			BaseColor: mswlColor("#382B20"),
			Roughness: 0.78,
			Metallic:  0.0,
		},
		iron: scenemodel.Material{
			Name:      "seawall_forged_iron",
			BaseColor: mswlColor("#2B2F34"),
			Roughness: 0.56,
			Metallic:  0.85,
		},
		steel: scenemodel.Material{
			Name:      "seawall_galvanized_steel",
			BaseColor: mswlColor("#A8B0B7"),
			Roughness: 0.36,
			Metallic:  0.88,
		},
		riprap: scenemodel.Material{
			Name:      "seawall_riprap_basalt",
			BaseColor: mswlColor("#595C5F"),
			Roughness: 0.78,
			Metallic:  0.0,
		},
		darkRecess: scenemodel.Material{
			Name:      "seawall_drain_recess",
			BaseColor: mswlColor("#1A1D20"),
			Roughness: 0.95,
			Metallic:  0.0,
		},
	}
}

type mswlGeom struct {
	concrete   mswlSubmesh
	algae      mswlSubmesh
	granite    mswlSubmesh
	coping     mswlSubmesh
	timber     mswlSubmesh
	iron       mswlSubmesh
	steel      mswlSubmesh
	riprap     mswlSubmesh
	darkRecess mswlSubmesh
}

// mswlAddBollard adds a heavy cast-iron marine mooring bollard on a plinth at (cx, baseY, cz).
func mswlAddBollard(g *mswlGeom, cx, baseY, cz float64) {
	// Concrete / granite mounting pad.
	g.coping.addBox(cx-0.28, baseY, cz-0.28, cx+0.28, baseY+0.06, cz+0.28)
	// Cast-iron bolted base flange.
	g.iron.addTaperedCyl(mswlV(cx, baseY+0.06, cz), mswlV(cx, baseY+0.12, cz), 0.22, 0.20, 12, false, true)
	// Four anchor bolt heads.
	for _, bx := range []float64{-0.15, 0.15} {
		for _, bz := range []float64{-0.15, 0.15} {
			g.iron.addTaperedCyl(mswlV(cx+bx, baseY+0.11, cz+bz), mswlV(cx+bx, baseY+0.145, cz+bz), 0.022, 0.020, 6, false, true)
		}
	}
	// Bollard barrel with slight waist taper.
	g.iron.addTaperedCyl(mswlV(cx, baseY+0.12, cz), mswlV(cx, baseY+0.44, cz), 0.125, 0.11, 12, false, false)
	// Flared mushroom cap / horn crown.
	g.iron.addTaperedCyl(mswlV(cx, baseY+0.44, cz), mswlV(cx, baseY+0.52, cz), 0.11, 0.175, 12, false, false)
	g.iron.addTaperedCyl(mswlV(cx, baseY+0.52, cz), mswlV(cx, baseY+0.57, cz), 0.175, 0.14, 12, false, true)
	// Cross-horn cleats along X.
	g.iron.addTaperedCyl(mswlV(cx-0.22, baseY+0.47, cz), mswlV(cx+0.22, baseY+0.47, cz), 0.042, 0.042, 8, true, true)
}

// mswlAddHandrail adds a galvanized steel coastal promenade safety handrail along X.
func mswlAddHandrail(g *mswlGeom, x0, x1, baseY, zPos, railH float64, gapStart, gapEnd float64) {
	// Concrete curb under handrail.
	if gapStart < gapEnd {
		if gapStart-x0 > 0.25 {
			mswlAddHandrailSpan(g, x0, gapStart, baseY, zPos, railH)
		}
		if x1-gapEnd > 0.25 {
			mswlAddHandrailSpan(g, gapEnd, x1, baseY, zPos, railH)
		}
	} else {
		mswlAddHandrailSpan(g, x0, x1, baseY, zPos, railH)
	}
}

func mswlAddHandrailSpan(g *mswlGeom, x0, x1, baseY, zPos, railH float64) {
	span := x1 - x0
	if span < 0.2 {
		return
	}
	// Raised concrete curb strip.
	g.concrete.addBox(x0, baseY, zPos-0.10, x1, baseY+0.10, zPos+0.10)

	postCount := int(math.Max(2, math.Round(span/1.6)+1))
	curbY := baseY + 0.10
	for i := 0; i < postCount; i++ {
		t := float64(i) / float64(postCount-1)
		px := x0 + 0.08 + t*(span-0.16)
		// Baseplate.
		g.iron.addBox(px-0.065, curbY, zPos-0.065, px+0.065, curbY+0.025, zPos+0.065)
		// Vertical galvanized stanchion.
		g.steel.addTaperedCyl(mswlV(px, curbY+0.025, zPos), mswlV(px, curbY+railH, zPos), 0.028, 0.026, 8, false, true)
	}
	// Top rail and two intermediate horizontal rails.
	for _, frac := range []float64{1.0, 0.64, 0.32} {
		ry := curbY + railH*frac
		r := 0.024
		if frac == 1.0 {
			r = 0.032
		}
		g.steel.addTaperedCyl(mswlV(x0+0.04, ry, zPos), mswlV(x1-0.04, ry, zPos), r, r, 8, true, true)
	}
}

// mswlAddMaintenanceLadder adds a recessed steel harbor maintenance ladder on the seaward face.
func mswlAddMaintenanceLadder(g *mswlGeom, cx, yBot, yTop, faceZ float64) {
	halfW := 0.24
	// Recessed vertical dark niche backing.
	g.darkRecess.addBox(cx-halfW-0.08, yBot, faceZ-0.14, cx+halfW+0.08, yTop-0.02, faceZ-0.02)
	// Side stiles.
	stileZ := faceZ + 0.04
	g.steel.addTaperedCyl(mswlV(cx-halfW, yBot, stileZ), mswlV(cx-halfW, yTop+0.55, stileZ), 0.024, 0.024, 8, true, true)
	g.steel.addTaperedCyl(mswlV(cx+halfW, yBot, stileZ), mswlV(cx+halfW, yTop+0.55, stileZ), 0.024, 0.024, 8, true, true)
	// Safety grab-loop return bars curving onto the deck.
	for _, sx := range []float64{-halfW, halfW} {
		g.steel.addTaperedCyl(mswlV(cx+sx, yTop+0.55, stileZ), mswlV(cx+sx, yTop+0.55, faceZ-0.38), 0.024, 0.024, 8, true, true)
		g.steel.addTaperedCyl(mswlV(cx+sx, yTop+0.55, faceZ-0.38), mswlV(cx+sx, yTop, faceZ-0.38), 0.024, 0.024, 8, true, false)
		g.iron.addBox(cx+sx-0.05, yTop, faceZ-0.43, cx+sx+0.05, yTop+0.025, faceZ-0.33)
	}
	// Horizontal rungs spaced every ~0.32m.
	rungStep := 0.32
	for y := yBot + 0.22; y < yTop-0.08; y += rungStep {
		g.iron.addTaperedCyl(mswlV(cx-halfW, y, stileZ), mswlV(cx+halfW, y, stileZ), 0.016, 0.016, 8, false, false)
	}
	// Standoff wall brackets.
	for _, frac := range []float64{0.18, 0.50, 0.84} {
		by := yBot + (yTop-yBot)*frac
		for _, sx := range []float64{-halfW, halfW} {
			g.iron.addBox(cx+sx-0.03, by-0.025, faceZ-0.06, cx+sx+0.03, by+0.025, stileZ)
		}
	}
}

// mswlBuildConcrete generates a modern curved wave-return reinforced-concrete coastal promenade seawall.
func mswlBuildConcrete(g *mswlGeom, opts mswlOptions, rng *mswlRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	halfW := w * 0.5
	zBack := -d * 0.5
	zToe := d * 0.5
	waterY := h * 0.38

	// 1. Lower tidal / waterline algae-stained skirt profile (y = 0 .. waterY).
	// Profile ordered CCW in (z, y) plane.
	toeStepY := math.Min(0.45, waterY*0.48)
	toeFrontZ := zToe
	skirtTopZ := zToe - d*0.24
	lowerProf := [][2]float64{
		{zBack, 0},
		{toeFrontZ, 0},
		{toeFrontZ, toeStepY},
		{toeFrontZ - d*0.12, toeStepY + 0.08},
		{skirtTopZ, waterY},
		{zBack, waterY},
	}
	g.algae.addExtrudedProfileX(-halfW, halfW, lowerProf)

	// 2. Upper concave curved wave-return reinforced concrete body (y = waterY .. h).
	// Curve sweeps landward then overhangs seaward into a bullnose wave-deflector lip.
	const curveSteps = 9
	upperProf := make([][2]float64, 0, curveSteps+5)
	upperProf = append(upperProf, [2]float64{zBack, waterY})
	upperProf = append(upperProf, [2]float64{skirtTopZ, waterY})

	lipZ := skirtTopZ + d*0.09
	midRecessZ := skirtTopZ - d*0.18
	for i := 1; i <= curveSteps; i++ {
		t := float64(i) / float64(curveSteps)
		y := waterY + t*(h-0.16-waterY)
		// Concave C-curve: pulls back to midRecessZ around t=0.52, then sweeps forward to lipZ at t=1.
		s := 2.0*t - 1.0 // -1 .. +1
		baseZ := skirtTopZ*(1.0-t) + lipZ*t
		scoop := (1.0 - s*s) * (skirtTopZ - midRecessZ)
		z := baseZ - scoop
		upperProf = append(upperProf, [2]float64{z, y})
	}
	// Bullnose wave-return overhang lip and promenade deck top.
	upperProf = append(upperProf,
		[2]float64{lipZ + 0.08, h - 0.06},
		[2]float64{lipZ + 0.04, h},
		[2]float64{zBack, h},
	)
	g.concrete.addExtrudedProfileX(-halfW, halfW, upperProf)

	// 3. Promenade cap coping slabs & expansion-joint ribs along X.
	bayCount := int(math.Max(2, math.Round(w/3.2)))
	bayW := w / float64(bayCount)
	for i := 0; i < bayCount; i++ {
		bx0 := -halfW + float64(i)*bayW + 0.02
		bx1 := -halfW + float64(i+1)*bayW - 0.02
		// Slight concrete coping cap strip along the seaward edge.
		g.coping.addBox(bx0, h, lipZ-0.46, bx1, h+0.055, lipZ+0.06)
	}
	// Structural buttress / joint ribs on the landward side and subtle expansion collars.
	for i := 0; i <= bayCount; i++ {
		rx := -halfW + float64(i)*bayW
		if i > 0 && i < bayCount {
			g.concrete.addBox(rx-0.06, waterY+0.08, midRecessZ-0.06, rx+0.06, h-0.18, skirtTopZ-0.02)
		}
		// Landward counterfort rib.
		g.concrete.addBox(rx-0.14, 0, zBack-0.12, rx+0.14, h-0.12, zBack+0.08)
	}

	// 4. Drainage weep-holes above the waterline.
	weepY := waterY + math.Max(0.24, (h-waterY)*0.22)
	weepZ := skirtTopZ - d*0.09
	weepCount := int(math.Max(2, math.Floor(w/2.6)))
	for i := 0; i < weepCount; i++ {
		wx := -halfW + (float64(i)+0.5)*w/float64(weepCount)
		// Avoid colliding with ladder if enabled near the right side.
		if opts.Ladder && math.Abs(wx-(halfW-1.15)) < 0.75 {
			continue
		}
		// Protruding concrete/iron pipe collar.
		g.iron.addTaperedCyl(mswlV(wx, weepY, weepZ-0.08), mswlV(wx, weepY, weepZ+0.10), 0.11, 0.105, 10, false, true)
		// Dark recessed pipe bore.
		g.darkRecess.addTaperedCyl(mswlV(wx, weepY, weepZ-0.06), mswlV(wx, weepY, weepZ+0.105), 0.075, 0.075, 10, false, true)
	}

	// 5. Optional recessed steel maintenance ladder.
	gapStart, gapEnd := 0.0, 0.0
	if opts.Ladder {
		ladderX := math.Min(halfW-0.95, halfW*0.62)
		ladderZ := lipZ + 0.02
		mswlAddMaintenanceLadder(g, ladderX, toeStepY+0.06, h+0.055, ladderZ)
		gapStart = ladderX - 0.45
		gapEnd = ladderX + 0.45
	}

	// 6. Optional galvanized safety handrail and cast-iron mooring bollard.
	if opts.Railing {
		railZ := lipZ - 0.24
		mswlAddHandrail(g, -halfW, halfW, h+0.055, railZ, 1.05, gapStart, gapEnd)
		bollardX := -halfW + math.Min(1.35, w*0.25)
		bollardZ := math.Max(zBack+0.55, lipZ-0.85)
		mswlAddBollard(g, bollardX, h, bollardZ)
	}

	// 7. Subtle scattered toe pebbles/debris along seabed apron (seeded).
	pebbleCount := int(math.Max(3, math.Round(w*0.8)))
	for i := 0; i < pebbleCount; i++ {
		px := rng.rangeFloat(-halfW+0.3, halfW-0.3)
		pz := zToe + rng.rangeFloat(-0.08, 0.26)
		r := rng.rangeFloat(0.10, 0.24)
		g.riprap.addRock(mswlV(px, r*0.55, pz), r*1.2, r*0.65, r, rng)
	}
}

// mswlBuildQuay generates a historic harbor dressed-granite block seawall quay embankment.
func mswlBuildQuay(g *mswlGeom, opts mswlOptions, rng *mswlRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	halfW := w * 0.5
	zBack := -d * 0.5
	zToe := d * 0.5
	batter := math.Min(0.45, h*0.10)
	copingH := math.Min(0.28, h*0.10)
	wallTopY := h - copingH
	waterY := h * 0.34

	// Optional carved stone access stair niche on the +X end.
	stairW := 0.0
	if opts.Ladder && w >= 4.0 {
		stairW = math.Min(1.35, w*0.24)
	}
	wallMaxX := halfW - stairW

	// 1. Solid backing embankment core behind the dressed ashlar stone courses.
	coreProf := [][2]float64{
		{zBack, 0},
		{zToe - 0.14, 0},
		{zToe - batter - 0.14, wallTopY},
		{zBack, wallTopY},
	}
	g.granite.addExtrudedProfileX(-halfW, wallMaxX, coreProf)

	// 2. Coursed dressed-granite ashlar face blocks with running-bond stagger.
	courseH := 0.44
	nCourses := int(math.Max(4, math.Round(wallTopY/courseH)))
	actualCourseH := wallTopY / float64(nCourses)
	blockW := 0.92
	wallSpan := wallMaxX - (-halfW)

	for c := 0; c < nCourses; c++ {
		y0 := float64(c) * actualCourseH
		y1 := y0 + actualCourseH - 0.015
		tMid := (y0 + y1) * 0.5 / wallTopY
		faceZ := zToe - batter*tMid

		stagger := 0.0
		if c%2 == 1 {
			stagger = blockW * 0.5
		}
		target := &g.granite
		if y0 < waterY {
			target = &g.algae
		}

		for x := -halfW - stagger; x < wallMaxX-0.05; x += blockW {
			bx0 := math.Max(-halfW, x+0.012)
			bx1 := math.Min(wallMaxX, x+blockW-0.012)
			if bx1-bx0 < 0.08 {
				continue
			}
			protrude := rng.rangeFloat(-0.018, 0.032)
			target.addBox(bx0, y0, faceZ-0.22, bx1, y1, faceZ+protrude)
		}
	}

	// 3. Heavy overhanging dressed granite coping slabs & paved quay deck.
	zCopingFront := zToe - batter + 0.12
	slabW := 1.15
	nSlabs := int(math.Max(2, math.Round(wallSpan/slabW)))
	actualSlabW := wallSpan / float64(nSlabs)
	for i := 0; i < nSlabs; i++ {
		sx0 := -halfW + float64(i)*actualSlabW + 0.012
		sx1 := -halfW + float64(i+1)*actualSlabW - 0.012
		g.coping.addBox(sx0, wallTopY, zCopingFront-0.68, sx1, h, zCopingFront)
		// Quay stone paving slab behind coping.
		g.granite.addBox(sx0, wallTopY, zBack, sx1, h-0.02, zCopingFront-0.68)
	}

	// 4. Vertical tarred timber rubbing-fender pilings with iron bands & horizontal walings.
	fenderSpacing := 2.4
	nFenders := int(math.Max(2, math.Floor(wallSpan/fenderSpacing)))
	fenderZ := zToe - batter*0.5 + 0.14
	for i := 0; i < nFenders; i++ {
		fx := -halfW + (float64(i)+0.5)*wallSpan/float64(nFenders)
		// Vertical heavy timber piling (slightly battered with the wall).
		botP := mswlV(fx, 0, zToe+0.12)
		topP := mswlV(fx, wallTopY+0.05, zToe-batter+0.12)
		g.timber.addTaperedCyl(botP, topP, 0.13, 0.12, 10, false, true)

		// Forged iron mounting collar bands & bolts.
		for _, frac := range []float64{0.25, 0.58, 0.88} {
			by := frac * wallTopY
			bz := zToe - batter*frac + 0.12
			g.iron.addBox(fx-0.16, by-0.035, bz-0.20, fx+0.16, by+0.035, bz+0.13)
		}
	}
	// Two horizontal timber waling beams spanning between the fenders.
	if nFenders >= 2 {
		fStart := -halfW + 0.5*wallSpan/float64(nFenders)
		fEnd := -halfW + (float64(nFenders)-0.5)*wallSpan/float64(nFenders)
		for _, frac := range []float64{0.42, 0.80} {
			wy := frac * wallTopY
			wz := zToe - batter*frac + 0.04
			g.timber.addBox(fStart, wy-0.08, wz-0.08, fEnd, wy+0.08, wz+0.08)
		}
	}
	_ = fenderZ

	// 5. Forged-iron mooring rings mounted along the upper masonry face.
	ringY := wallTopY - 0.42
	ringZ := zToe - batter*(ringY/wallTopY) + 0.03
	for i := 0; i < nFenders-1; i++ {
		rx := -halfW + (float64(i)+1.0)*wallSpan/float64(nFenders)
		// Eye-plate & boss.
		g.iron.addBox(rx-0.10, ringY-0.10, ringZ-0.04, rx+0.10, ringY+0.10, ringZ+0.04)
		// Hanging forged mooring ring torus.
		g.iron.addTorus(mswlV(rx, ringY-0.13, ringZ+0.05), mswlV(0, 0, 1), 0.12, 0.024, 14, 8)
	}

	// 6. Optional carved stone access stairs on the +X end.
	if stairW > 0 {
		// Solid rear retaining block behind stairs.
		g.granite.addBox(wallMaxX, 0, zBack, halfW, h-0.02, zCopingFront-0.68)
		// Outer cheek wall on +X edge.
		g.coping.addBox(halfW-0.22, 0, zCopingFront-0.70, halfW, h, zToe)

		// Stepped stone treads descending from wallTopY at zCopingFront-0.68 to y=0.35 at zToe.
		steps := int(math.Max(5, math.Round(h/0.30)))
		stepRise := (h - 0.30) / float64(steps)
		zStart := zCopingFront - 0.68
		zEnd := zToe
		stepRun := (zEnd - zStart) / float64(steps)
		for s := 0; s < steps; s++ {
			syTop := h - float64(s)*stepRise
			sz0 := zStart + float64(s)*stepRun
			sz1 := sz0 + stepRun + 0.04
			mat := &g.coping
			if syTop < waterY {
				mat = &g.algae
			}
			mat.addBox(wallMaxX, 0, sz0, halfW-0.22, syTop, sz1)
		}
		// Iron stair handrail along inner cheek wall.
		g.iron.addTaperedCyl(
			mswlV(wallMaxX+0.08, h+0.88, zStart),
			mswlV(wallMaxX+0.08, 0.35+0.88, zEnd-0.08),
			0.024, 0.024, 8, true, true,
		)
		g.iron.addTaperedCyl(mswlV(wallMaxX+0.08, h, zStart), mswlV(wallMaxX+0.08, h+0.88, zStart), 0.024, 0.024, 8, false, true)
		g.iron.addTaperedCyl(mswlV(wallMaxX+0.08, 0.30, zEnd-0.08), mswlV(wallMaxX+0.08, 0.35+0.88, zEnd-0.08), 0.024, 0.024, 8, false, true)
	}

	// 7. Cast-iron mooring bollard on the quay coping.
	if opts.Railing {
		bollardX := -halfW + math.Min(1.2, wallSpan*0.28)
		mswlAddBollard(g, bollardX, h, zCopingFront-0.36)
		if wallSpan >= 6.0 {
			mswlAddBollard(g, wallMaxX-1.2, h, zCopingFront-0.36)
		}
	}
}

// mswlBuildTetrapod generates a coastal concrete breakwater seawall fronted by
// interlocking 4-legged concrete wave-dissipating tetrapods and jagged riprap boulders.
func mswlBuildTetrapod(g *mswlGeom, opts mswlOptions, rng *mswlRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	halfW := w * 0.5
	zBack := -d * 0.5
	zSea := d * 0.5
	waterY := h * 0.36

	// Wall core occupies the landward ~55% of depth; seaward ~45% holds riprap berm & tetrapods.
	zCoreFrontBot := zBack + d*0.64
	zCoreFrontTop := zBack + d*0.48
	parapetH := math.Min(0.95, h*0.26)
	deckY := h - parapetH

	// 1. Submerged / tidal concrete core skirt (y = 0 .. waterY).
	zAtWater := zCoreFrontBot + (zCoreFrontTop-zCoreFrontBot)*(waterY/deckY)
	lowerProf := [][2]float64{
		{zBack, 0},
		{zCoreFrontBot, 0},
		{zAtWater, waterY},
		{zBack, waterY},
	}
	g.algae.addExtrudedProfileX(-halfW, halfW, lowerProf)

	// 2. Upper stepped concrete breakwater core + seaward wave parapet wall.
	upperProf := [][2]float64{
		{zBack, waterY},
		{zAtWater, waterY},
		{zCoreFrontTop, deckY},
		{zCoreFrontTop, h},
		{zCoreFrontTop - 0.52, h},
		{zCoreFrontTop - 0.52, deckY},
		{zBack, deckY},
	}
	g.concrete.addExtrudedProfileX(-halfW, halfW, upperProf)

	// Coping cap on top of the wave parapet wall & landward curb.
	g.coping.addBox(-halfW, h, zCoreFrontTop-0.56, halfW, h+0.06, zCoreFrontTop+0.04)
	g.coping.addBox(-halfW, deckY, zBack, halfW, deckY+0.08, zBack+0.26)

	// Expansion-joint buttresses on the landward side of the parapet.
	bayCount := int(math.Max(2, math.Round(w/3.0)))
	for i := 1; i < bayCount; i++ {
		bx := -halfW + float64(i)*w/float64(bayCount)
		g.concrete.addBox(bx-0.10, deckY, zCoreFrontTop-0.78, bx+0.10, h-0.10, zCoreFrontTop-0.52)
	}

	// 3. Rubble-mound riprap boulder toe berm along the seaward slope.
	boulderCount := int(math.Max(8, math.Round(w*2.4)))
	for i := 0; i < boulderCount; i++ {
		t := (float64(i) + rng.rangeFloat(0.15, 0.85)) / float64(boulderCount)
		bx := -halfW + 0.35 + t*(w-0.70)
		layer := i % 2
		var bz, by, rx, ry, rz float64
		if layer == 0 {
			// Lower outer toe riprap.
			bz = rng.rangeFloat(zCoreFrontBot+0.15, zSea+0.25)
			rx = rng.rangeFloat(0.32, 0.56)
			ry = rng.rangeFloat(0.24, 0.42)
			rz = rng.rangeFloat(0.30, 0.52)
			by = ry * 0.72
		} else {
			// Upper inner berm riprap leaning against the concrete base.
			bz = rng.rangeFloat(zCoreFrontTop+0.10, zCoreFrontBot+0.15)
			rx = rng.rangeFloat(0.28, 0.48)
			ry = rng.rangeFloat(0.26, 0.44)
			rz = rng.rangeFloat(0.28, 0.46)
			by = rng.rangeFloat(0.35, waterY*0.95)
		}
		g.riprap.addRock(mswlV(bx, by, bz), rx, ry, rz, rng)
	}

	// 4. Interlocking 4-legged concrete wave-dissipating tetrapods.
	if opts.Armor > 0 {
		// Arrange tetrapods in 2 staggered tiers (lower toe row + upper armor slope row).
		legLen := math.Max(0.42, math.Min(0.78, h*0.17))
		lowerCount := (opts.Armor + 1) / 2
		upperCount := opts.Armor - lowerCount

		for i := 0; i < lowerCount; i++ {
			t := (float64(i) + 0.5) / float64(lowerCount)
			tx := -halfW + 0.45 + t*(w-0.90) + rng.rangeFloat(-0.14, 0.14)
			tz := zCoreFrontBot + rng.rangeFloat(0.15, math.Max(0.25, zSea-zCoreFrontBot))
			ty := legLen*0.72 + rng.rangeFloat(0.0, 0.12)
			yaw := rng.rangeFloat(0, 2*math.Pi)
			pitch := rng.rangeFloat(-0.35, 0.35)
			roll := rng.rangeFloat(-0.35, 0.35)
			// Lower waterline tetrapods pick up tidal algae patina.
			if ty < waterY*0.85 {
				g.algae.addTetrapod(mswlV(tx, ty, tz), legLen, yaw, pitch, roll)
			} else {
				g.concrete.addTetrapod(mswlV(tx, ty, tz), legLen, yaw, pitch, roll)
			}
		}

		for i := 0; i < upperCount; i++ {
			t := (float64(i) + 0.5) / float64(upperCount)
			tx := -halfW + 0.55 + t*(w-1.10) + rng.rangeFloat(-0.14, 0.14)
			tz := zCoreFrontTop + rng.rangeFloat(0.35, math.Max(0.55, (zCoreFrontBot-zCoreFrontTop)+0.35))
			ty := math.Min(deckY-legLen*0.25, waterY+legLen*0.55+rng.rangeFloat(0.0, 0.25))
			yaw := rng.rangeFloat(0, 2*math.Pi)
			pitch := rng.rangeFloat(-0.45, 0.45)
			roll := rng.rangeFloat(-0.45, 0.45)
			g.concrete.addTetrapod(mswlV(tx, ty, tz), legLen*0.95, yaw, pitch, roll)
		}
	}

	// 5. Optional galvanized safety handrail on landward edge & mooring bollard.
	if opts.Railing {
		mswlAddHandrail(g, -halfW, halfW, deckY+0.08, zBack+0.13, 0.96, 0, 0)
		bollardX := -halfW + math.Min(1.25, w*0.28)
		bollardZ := (zBack + zCoreFrontTop - 0.52) * 0.5
		mswlAddBollard(g, bollardX, deckY, bollardZ)
	}
}

func mswlBuildModel(opts mswlOptions) (*scenemodel.Built, mswlReport, error) {
	if !mswlValidStyle(opts.Style) {
		return nil, mswlReport{}, fmt.Errorf("gen mesh seawall: unsupported style %q", opts.Style)
	}

	rng := mswlNewRNG(opts.Seed)
	var g mswlGeom

	switch opts.Style {
	case "concrete":
		mswlBuildConcrete(&g, opts, rng)
	case "quay":
		mswlBuildQuay(&g, opts, rng)
	case "tetrapod":
		mswlBuildTetrapod(&g, opts, rng)
	}

	pal := mswlBuildPalette()
	slots := []struct {
		mesh *mswlSubmesh
		mat  scenemodel.Material
	}{
		{&g.concrete, pal.concrete},
		{&g.algae, pal.algae},
		{&g.granite, pal.granite},
		{&g.coping, pal.coping},
		{&g.timber, pal.timber},
		{&g.iron, pal.iron},
		{&g.steel, pal.steel},
		{&g.riprap, pal.riprap},
		{&g.darkRecess, pal.darkRecess},
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.mesh.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.mesh.positions {
				sl.mesh.positions[i].Y += shiftY
			}
		}
	}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sl.mesh.positions {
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
		return nil, mswlReport{}, errors.New("gen mesh seawall: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("seawall")
	if err := root.AddChild(node); err != nil {
		return nil, mswlReport{}, fmt.Errorf("gen mesh seawall: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"seawall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "seawall",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanVec := func(v [3]float64) [3]float64 {
		for i := range v {
			if math.Abs(v[i]) < 1e-6 {
				v[i] = 0
			}
		}
		return v
	}
	bMin = cleanVec(bMin)
	bMax = cleanVec(bMax)

	rep := mswlReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Railing:   opts.Railing,
		Ladder:    opts.Ladder,
		Armor:     opts.Armor,
		Seed:      opts.Seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		MinY:      bMin[1],
		MaxY:      bMax[1],
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mswlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshseawall-*.tmp")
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

func mswlWriteGLB(outPath string, opts mswlOptions) (mswlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mswlReport{}, errors.New("gen mesh seawall: output path is required")
	}

	built, rep, err := mswlBuildModel(opts)
	if err != nil {
		return mswlReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mswlReport{}, fmt.Errorf("gen mesh seawall: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mswlReport{}, fmt.Errorf("gen mesh seawall: mkdir: %w", err)
	}
	if err := mswlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mswlReport{}, fmt.Errorf("gen mesh seawall: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
