package meshi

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
	miglDefaultStyle   = "snow"
	miglDefaultWidth   = 4.0
	miglDefaultDepth   = 5.4
	miglDefaultHeight  = 2.5
	miglDefaultCourses = 7
	miglDefaultLit     = true
	miglDefaultSeed    = int64(1)

	miglMinWidth   = 2.0
	miglMaxWidth   = 20.0
	miglMinDepth   = 2.5
	miglMaxDepth   = 25.0
	miglMinHeight  = 1.4
	miglMaxHeight  = 14.0
	miglMinCourses = 4
	miglMaxCourses = 14
)

var MeshiglooCommand = &clikit.Command{
	Name:    "meshigloo",
	Summary: "Generate procedural arctic snow-block igloo, glacial ice dome, and sci-fi polar outpost geodesic igloo GLBs",
	Define:  miglDefine,
}

type miglOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Courses int
	Lit     bool
	Seed    int64
}

type miglReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Courses   int        `json:"courses"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type miglResult struct {
	clikit.Result
	miglReport
}

func miglDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		courses int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", miglDefaultStyle, "igloo `style`: snow, ice, or outpost; kiln gen mesh outpost is the full version of outpost")
	fs.Float64Var(&width, "width", miglDefaultWidth, "dome diameter along X in `meters` in [2.0, 20.0]")
	fs.Float64Var(&depth, "depth", miglDefaultDepth, "overall footprint depth including entry tunnel along Z in `meters` in [2.5, 25.0]")
	fs.Float64Var(&height, "height", miglDefaultHeight, "dome crown height above Y=0 in `meters` in [1.4, 14.0]")
	fs.IntVar(&courses, "courses", miglDefaultCourses, "number of snow-block or panel `courses` (4..14)")
	fs.BoolVar(&lit, "lit", miglDefaultLit, "illuminate warm interior hearth, lantern, or porthole glow")
	fs.Int64Var(&seed, "seed", miglDefaultSeed, "deterministic PRNG `seed` for block jitter, snowdrifts, and icicles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh igloo takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh igloo needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !miglValidStyle(style) {
			return clikit.Usagef("-style must be snow, ice, or outpost, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < miglMinWidth || width > miglMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", miglMinWidth, miglMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < miglMinDepth || depth > miglMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", miglMinDepth, miglMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < miglMinHeight || height > miglMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", miglMinHeight, miglMaxHeight, height)
		}
		if courses < miglMinCourses || courses > miglMaxCourses {
			return clikit.Usagef("-courses must be in [%d, %d], got %d", miglMinCourses, miglMaxCourses, courses)
		}

		opts := miglOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Courses: courses,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := miglWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := miglResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshigloo"},
			miglReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, courses=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Courses, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func miglValidStyle(style string) bool {
	switch style {
	case "snow", "ice", "outpost":
		return true
	default:
		return false
	}
}

// miglRNG is a deterministic SplitMix64 PRNG for repeatable procedural detail.
type miglRNG struct {
	state uint64
}

func miglNewRNG(seed int64) *miglRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &miglRNG{state: s}
}

func (r *miglRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *miglRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *miglRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type miglVec3 struct {
	x, y, z float64
}

func miglV(x, y, z float64) miglVec3 {
	return miglVec3{x: x, y: y, z: z}
}

func (v miglVec3) add(o miglVec3) miglVec3 {
	return miglVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v miglVec3) sub(o miglVec3) miglVec3 {
	return miglVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v miglVec3) scale(s float64) miglVec3 {
	return miglVec3{v.x * s, v.y * s, v.z * s}
}

func (v miglVec3) cross(o miglVec3) miglVec3 {
	return miglVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v miglVec3) dot(o miglVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v miglVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v miglVec3) norm() miglVec3 {
	l := v.length()
	if l < 1e-12 {
		return miglVec3{0, 1, 0}
	}
	return miglVec3{v.x / l, v.y / l, v.z / l}
}

func miglLerp3(a, b miglVec3, t float64) miglVec3 {
	return miglVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

type miglSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *miglSubmesh) addTri(a, b, c miglVec3, ua, ub, uc [2]float64) {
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

func (s *miglSubmesh) addQuad(a, b, c, d miglVec3, u0, v0, u1, v1 float64) {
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

// addHexahedron adds a closed 6-face hexahedron.
// Bottom face (viewed from outside/below): b0, b1, b2, b3 (CCW when viewed from +Y).
// Top face: t0, t1, t2, t3 aligned directly above b0..b3.
func (s *miglSubmesh) addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3 miglVec3) {
	// Top (+Y)
	s.addQuad(t0, t1, t2, t3, 0, 0, 1, 1)
	// Bottom (-Y)
	s.addQuad(b3, b2, b1, b0, 0, 0, 1, 1)
	// Sides
	s.addQuad(b0, b1, t1, t0, 0, 0, 1, 1)
	s.addQuad(b1, b2, t2, t1, 0, 0, 1, 1)
	s.addQuad(b2, b3, t3, t2, 0, 0, 1, 1)
	s.addQuad(b3, b0, t0, t3, 0, 0, 1, 1)
}

// addBeveledBlock adds a hexahedron whose outer face (out0..out3) is slightly inset
// by bevelFrac to create realistic mortar seams between stacked snow/ice blocks.
func (s *miglSubmesh) addBeveledBlock(in0, in1, in2, in3, out0, out1, out2, out3 miglVec3, bevelFrac float64) {
	if bevelFrac <= 0 || bevelFrac >= 0.4 {
		s.addHexahedron(in0, in1, in2, in3, out0, out1, out2, out3)
		return
	}
	center := out0.add(out1).add(out2).add(out3).scale(0.25)
	inCenter := in0.add(in1).add(in2).add(in3).scale(0.25)
	outDir := center.sub(inCenter)
	bevelDepth := outDir.scale(0.22)

	// Shoulder ring slightly recessed from outer face
	s0 := out0.sub(bevelDepth)
	s1 := out1.sub(bevelDepth)
	s2 := out2.sub(bevelDepth)
	s3 := out3.sub(bevelDepth)

	// Inset outer face
	f0 := miglLerp3(out0, center, bevelFrac)
	f1 := miglLerp3(out1, center, bevelFrac)
	f2 := miglLerp3(out2, center, bevelFrac)
	f3 := miglLerp3(out3, center, bevelFrac)

	// Inner back face
	s.addQuad(in3, in2, in1, in0, 0, 0, 1, 1)
	// Main side walls (in -> shoulder)
	s.addQuad(in0, in1, s1, s0, 0, 0, 1, 0.75)
	s.addQuad(in1, in2, s2, s1, 0, 0, 1, 0.75)
	s.addQuad(in2, in3, s3, s2, 0, 0, 1, 0.75)
	s.addQuad(in3, in0, s0, s3, 0, 0, 1, 0.75)
	// Bevel chamfers (shoulder -> inset outer face)
	s.addQuad(s0, s1, f1, f0, 0, 0.75, 1, 1)
	s.addQuad(s1, s2, f2, f1, 0, 0.75, 1, 1)
	s.addQuad(s2, s3, f3, f2, 0, 0.75, 1, 1)
	s.addQuad(s3, s0, f0, f3, 0, 0.75, 1, 1)
	// Outer face
	s.addQuad(f0, f1, f2, f3, 0.1, 0.1, 0.9, 0.9)
}

func (s *miglSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	b0 := miglV(cx-hx, cy-hy, cz+hz)
	b1 := miglV(cx+hx, cy-hy, cz+hz)
	b2 := miglV(cx+hx, cy-hy, cz-hz)
	b3 := miglV(cx-hx, cy-hy, cz-hz)
	t0 := miglV(cx-hx, cy+hy, cz+hz)
	t1 := miglV(cx+hx, cy+hy, cz+hz)
	t2 := miglV(cx+hx, cy+hy, cz-hz)
	t3 := miglV(cx-hx, cy+hy, cz-hz)
	s.addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3)
}

func (s *miglSubmesh) addOrientedBox(center, axisX, axisY, axisZ miglVec3, sx, sy, sz float64) {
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

func miglBasis(axis miglVec3) (miglVec3, miglVec3) {
	n := axis.norm()
	ref := miglV(0, 1, 0)
	if math.Abs(n.dot(ref)) > 0.92 {
		ref = miglV(1, 0, 0)
	}
	u := ref.cross(n).norm()
	v := n.cross(u).norm()
	return u, v
}

// addCylinder adds a tapered cylinder or cone between p0 (radius r0) and p1 (radius r1).
func (s *miglSubmesh) addCylinder(p0, p1 miglVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	if axis.length() < 1e-8 || segs < 3 {
		return
	}
	u, v := miglBasis(axis)
	ring0 := make([]miglVec3, segs)
	ring1 := make([]miglVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := u.scale(ca).add(v.scale(sa))
		ring0[i] = p0.add(dir.scale(r0))
		ring1[i] = p1.add(dir.scale(r1))
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		if r0 > 1e-6 && r1 > 1e-6 {
			s.addQuad(ring0[i], ring0[j], ring1[j], ring1[i], u0, 0, u1, 1)
		} else if r1 <= 1e-6 && r0 > 1e-6 {
			s.addTri(ring0[i], ring0[j], p1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{(u0 + u1) * 0.5, 1})
		} else if r0 <= 1e-6 && r1 > 1e-6 {
			s.addTri(p0, ring1[j], ring1[i], [2]float64{(u0 + u1) * 0.5, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		}
		if cap0 && r0 > 1e-6 {
			s.addTri(p0, ring0[j], ring0[i], [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5 + 0.5*math.Sin(2*math.Pi*float64(j)/float64(segs))}, [2]float64{0.5 + 0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5 + 0.5*math.Sin(2*math.Pi*float64(i)/float64(segs))})
		}
		if cap1 && r1 > 1e-6 {
			s.addTri(p1, ring1[i], ring1[j], [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5 + 0.5*math.Sin(2*math.Pi*float64(i)/float64(segs))}, [2]float64{0.5 + 0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5 + 0.5*math.Sin(2*math.Pi*float64(j)/float64(segs))})
		}
	}
}

// addTorus adds a closed ring centered at center, oriented with normal axis.
func (s *miglSubmesh) addTorus(center, axis miglVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	u, v := miglBasis(axis)
	n := axis.norm()
	pts := make([][]miglVec3, majSegs)
	for i := 0; i < majSegs; i++ {
		theta := 2 * math.Pi * float64(i) / float64(majSegs)
		radDir := u.scale(math.Cos(theta)).add(v.scale(math.Sin(theta)))
		ringCenter := center.add(radDir.scale(majorR))
		pts[i] = make([]miglVec3, minSegs)
		for j := 0; j < minSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minSegs)
			offset := radDir.scale(math.Cos(phi) * minorR).add(n.scale(math.Sin(phi) * minorR))
			pts[i][j] = ringCenter.add(offset)
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			s.addQuad(pts[i][j], pts[ni][j], pts[ni][nj], pts[i][nj], u0, v0, u1, v1)
		}
	}
}

// miglBuilder holds all material submesh buckets for the igloo.
type miglBuilder struct {
	snow            *miglSubmesh
	ice             *miglSubmesh
	hide            *miglSubmesh
	compositeOrange *miglSubmesh
	compositeWhite  *miglSubmesh
	rubber          *miglSubmesh
	metal           *miglSubmesh
	solar           *miglSubmesh
	glow            *miglSubmesh
}

func miglNewBuilder() *miglBuilder {
	return &miglBuilder{
		snow:            &miglSubmesh{},
		ice:             &miglSubmesh{},
		hide:            &miglSubmesh{},
		compositeOrange: &miglSubmesh{},
		compositeWhite:  &miglSubmesh{},
		rubber:          &miglSubmesh{},
		metal:           &miglSubmesh{},
		solar:           &miglSubmesh{},
		glow:            &miglSubmesh{},
	}
}

func (b *miglBuilder) allSubmeshes() []*miglSubmesh {
	return []*miglSubmesh{
		b.snow,
		b.ice,
		b.hide,
		b.compositeOrange,
		b.compositeWhite,
		b.rubber,
		b.metal,
		b.solar,
		b.glow,
	}
}

// miglDomeProfile maps normalized elevation t in [0, 1] to (radiusFrac, heightFrac)
// along a catenary-inspired igloo dome curve that is steeper near the base than a sphere.
func miglDomeProfile(t float64) (rFrac, yFrac float64) {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	phi := t * (math.Pi * 0.5)
	// Slightly fuller catenary profile for authentic snow-dome silhouette.
	rFrac = math.Pow(math.Cos(phi), 0.88)
	yFrac = math.Sin(phi)
	return rFrac, yFrac
}

// miglAddSnowdriftSkirt builds an organic undulating snowdrift ring around the dome and tunnel.
func miglAddSnowdriftSkirt(sub *miglSubmesh, domeR, tunnelLen, tunnelHalfW, skirtH float64, rng *miglRNG) {
	segs := 40
	rings := 3
	// Compute outer profile around dome (with forward bulge around tunnel on +Z).
	ringPts := make([][]miglVec3, rings+1)
	for ri := 0; ri <= rings; ri++ {
		ringPts[ri] = make([]miglVec3, segs)
	}

	phase1 := rng.rangeF(0, 2*math.Pi)
	phase2 := rng.rangeF(0, 2*math.Pi)

	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		sx, sz := math.Sin(ang), math.Cos(ang)
		// Base radius hugs dome; near +Z, avoid blocking tunnel doorway.
		inDoorway := sz > 0.72 && math.Abs(sx*domeR) < tunnelHalfW*1.05

		wave := 0.5 + 0.3*math.Sin(3*ang+phase1) + 0.2*math.Cos(5*ang+phase2)
		innerR := domeR * 0.94
		outerR := domeR * (1.18 + 0.14*wave)
		if inDoorway {
			// Push skirt forward to the sides of the doorway, keep doorway threshold low.
			outerR = domeR * 1.04
		}

		peakH := skirtH * (0.65 + 0.55*wave)
		if inDoorway {
			peakH = skirtH * 0.12
		}

		for ri := 0; ri <= rings; ri++ {
			frac := float64(ri) / float64(rings)
			r := innerR + (outerR-innerR)*frac
			// Arch profile: rises near dome wall, tapers smoothly to ground at outer edge.
			h := peakH * math.Sin((1.0-frac)*math.Pi*0.85)
			if ri == rings {
				h = 0
			}
			ringPts[ri][i] = miglV(sx*r, h, sz*r)
		}
	}

	for ri := 0; ri < rings; ri++ {
		v0 := float64(ri) / float64(rings)
		v1 := float64(ri+1) / float64(rings)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			sub.addQuad(ringPts[ri][ni], ringPts[ri][i], ringPts[ri+1][i], ringPts[ri+1][ni], u1, v0, u0, v1)
		}
	}

	// Side snowdrifts banked along the left and right flanks of the protruding tunnel.
	if tunnelLen > 0.2 {
		for _, side := range []float64{-1, 1} {
			steps := 6
			zStart := domeR * 0.86
			zEnd := domeR + tunnelLen*0.95
			for k := 0; k < steps; k++ {
				t0 := float64(k) / float64(steps)
				t1 := float64(k+1) / float64(steps)
				z0 := zStart + (zEnd-zStart)*t0
				z1 := zStart + (zEnd-zStart)*t1
				h0 := skirtH * 0.85 * (1.0 - 0.55*t0)
				h1 := skirtH * 0.85 * (1.0 - 0.55*t1)
				wOut := tunnelHalfW * 0.55
				pIn0 := miglV(side*tunnelHalfW*0.96, h0, z0)
				pIn1 := miglV(side*tunnelHalfW*0.96, h1, z1)
				pOut0 := miglV(side*(tunnelHalfW+wOut), 0, z0)
				pOut1 := miglV(side*(tunnelHalfW+wOut), 0, z1)
				if side > 0 {
					sub.addQuad(pIn0, pIn1, pOut1, pOut0, t0, 0, t1, 1)
				} else {
					sub.addQuad(pIn1, pIn0, pOut0, pOut1, t0, 0, t1, 1)
				}
			}
		}
	}
}

// miglAddInteriorFloor adds a grounded circular floor disk inside the dome and tunnel.
func miglAddInteriorFloor(sub *miglSubmesh, domeR, tunnelLen, tunnelHalfW float64) {
	sub.addCylinder(miglV(0, 0, 0), miglV(0, 0.04, 0), domeR*0.98, domeR*0.97, 28, true, true)
	if tunnelLen > 0.1 {
		sub.addBox(0, 0.02, domeR*0.85+tunnelLen*0.5, tunnelHalfW*1.95, 0.04, tunnelLen+domeR*0.3)
	}
}

// miglAddHearth builds an interior stone fire-ring and warm glowing ember/fire core.
func miglAddHearth(b *miglBuilder, domeR float64, lit bool, rng *miglRNG) {
	hearthR := math.Max(0.28, domeR*0.22)
	stoneCount := 10
	for i := 0; i < stoneCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(stoneCount)
		sr := hearthR * rng.rangeF(0.95, 1.08)
		sx := math.Sin(ang) * sr
		sz := math.Cos(ang) * sr
		stoneW := hearthR * 0.42 * rng.rangeF(0.85, 1.15)
		stoneH := hearthR * 0.30 * rng.rangeF(0.8, 1.2)
		b.rubber.addBox(sx, 0.04+stoneH*0.5, sz, stoneW, stoneH, stoneW*0.85)
	}

	// Glowing ember mound and subtle flame core.
	b.glow.addCylinder(miglV(0, 0.04, 0), miglV(0, 0.04+hearthR*0.32, 0), hearthR*0.72, hearthR*0.38, 12, false, true)
	if lit {
		// Stylized faceted flame tongues rising from the embers.
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + 0.3
			ox := math.Sin(ang) * hearthR * 0.22
			oz := math.Cos(ang) * hearthR * 0.22
			fh := hearthR * rng.rangeF(0.65, 1.05)
			b.glow.addCylinder(miglV(ox, 0.08, oz), miglV(ox*0.3, 0.08+fh, oz*0.3), hearthR*0.22, 0.0, 6, false, false)
		}
	}
}

// miglBuildSnowStyle constructs the classic Inuit spiral-coursed packed snow-block igloo.
func miglBuildSnowStyle(b *miglBuilder, opts miglOptions, rng *miglRNG) {
	domeR := opts.Width * 0.5
	domeH := opts.Height
	tunnelLen := math.Max(domeR*0.55, opts.Depth-opts.Width)
	tunnelHalfW := math.Min(domeR*0.44, 0.85*domeR/2.0+0.35)
	tunnelH := math.Min(domeH*0.56, tunnelHalfW*1.65)
	wallThick := math.Max(0.14, domeR*0.11)

	miglAddInteriorFloor(b.snow, domeR, tunnelLen, tunnelHalfW)
	miglAddSnowdriftSkirt(b.snow, domeR, tunnelLen, tunnelHalfW, domeH*0.18, rng)
	miglAddHearth(b, domeR, opts.Lit, rng)

	// Spiral-coursed beveled snow blocks across courses tiers, leaving a smoke vent at top.
	courses := opts.Courses
	maxElev := 0.90   // Leave top ~10% open for smoke vent
	winAngle := -0.62 // Front-left upper quadrant window
	winHalfAng := 0.24
	winTierLo := courses / 2
	winTierHi := winTierLo + 1
	if winTierHi >= courses-1 {
		winTierHi = courses - 2
	}

	for ci := 0; ci < courses; ci++ {
		t0Base := float64(ci) / float64(courses) * maxElev
		t1Base := float64(ci+1) / float64(courses) * maxElev
		tMid := (t0Base + t1Base) * 0.5
		rMidFrac, _ := miglDomeProfile(tMid)

		// Number of blocks around circumference scales with ring radius.
		blocksInRing := int(math.Round(math.Max(8, 22*rMidFrac)))
		// Stagger running-bond offset each course.
		angOffset := float64(ci%2) * (math.Pi / float64(blocksInRing))

		for bi := 0; bi < blocksInRing; bi++ {
			// Gentle spiral rise across the ring.
			spiralFrac0 := float64(bi) / float64(blocksInRing)
			spiralFrac1 := float64(bi+1) / float64(blocksInRing)
			stepElev := (t1Base - t0Base) * 0.28

			t0a := math.Min(maxElev, t0Base+stepElev*spiralFrac0)
			t0b := math.Min(maxElev, t0Base+stepElev*spiralFrac1)
			t1a := math.Min(maxElev, t1Base+stepElev*spiralFrac0)
			t1b := math.Min(maxElev, t1Base+stepElev*spiralFrac1)

			a0 := angOffset + 2*math.Pi*spiralFrac0
			a1 := angOffset + 2*math.Pi*spiralFrac1
			aMid := (a0 + a1) * 0.5

			// Small angular gap for crisp snow-block mortar lines.
			gapAng := (a1 - a0) * 0.035
			a0 += gapAng
			a1 -= gapAng

			// Check if block falls inside entry tunnel arch opening (+Z, angle near 0).
			_, yMidFrac := miglDomeProfile(tMid)
			yMid := yMidFrac * domeH
			xMid := math.Sin(aMid) * rMidFrac * domeR
			zMid := math.Cos(aMid) * rMidFrac * domeR
			if zMid > 0 && math.Abs(xMid) < tunnelHalfW*0.92 && yMid < tunnelH*0.92 {
				// Parabolic tunnel arch cutout test.
				archNormX := xMid / (tunnelHalfW * 0.94)
				archCeiling := tunnelH * (1.0 - 0.55*archNormX*archNormX)
				if yMid < archCeiling {
					continue
				}
			}

			// Check if block falls in the translucent ice-block window slot.
			angDiffWin := math.Atan2(math.Sin(aMid-winAngle), math.Cos(aMid-winAngle))
			isWindow := ci >= winTierLo && ci <= winTierHi && math.Abs(angDiffWin) < winHalfAng

			// Subtle seeded radial jitter for hand-cut snow block realism.
			jitter := rng.rangeF(-0.018, 0.018) * domeR
			if isWindow {
				jitter = -0.02 * domeR
			}

			r0a, y0a := miglDomeProfile(t0a)
			r0b, y0b := miglDomeProfile(t0b)
			r1a, y1a := miglDomeProfile(t1a)
			r1b, y1b := miglDomeProfile(t1b)

			pt := func(rFrac, yFrac, ang, dr float64) miglVec3 {
				rr := math.Max(0.08, rFrac*domeR+dr)
				return miglV(math.Sin(ang)*rr, yFrac*domeH, math.Cos(ang)*rr)
			}

			thick := wallThick
			if isWindow {
				thick = wallThick * 0.55
			}
			in0 := pt(r0a, y0a, a0, -thick+jitter)
			in1 := pt(r0b, y0b, a1, -thick+jitter)
			in2 := pt(r1b, y1b, a1, -thick+jitter)
			in3 := pt(r1a, y1a, a0, -thick+jitter)

			out0 := pt(r0a, y0a, a0, jitter)
			out1 := pt(r0b, y0b, a1, jitter)
			out2 := pt(r1b, y1b, a1, jitter)
			out3 := pt(r1a, y1a, a0, jitter)

			if isWindow {
				b.ice.addBeveledBlock(in0, in1, in2, in3, out0, out1, out2, out3, 0.06)
			} else {
				b.snow.addBeveledBlock(in0, in1, in2, in3, out0, out1, out2, out3, 0.10)
			}
		}
	}

	// Crown smoke vent keystone collar and dark inner vent throat.
	rVentFrac, yVentFrac := miglDomeProfile(maxElev)
	ventR := math.Max(0.18, rVentFrac*domeR)
	ventY := yVentFrac * domeH
	b.snow.addTorus(miglV(0, ventY, 0), miglV(0, 1, 0), ventR, wallThick*0.42, 18, 8)
	b.rubber.addCylinder(miglV(0, ventY-wallThick*0.5, 0), miglV(0, ventY+0.02, 0), ventR*0.68, ventR*0.62, 14, false, false)

	// Arched protruding entry wind-tunnel made of stacked curved snow-block courses.
	tunnelRings := 5
	archSegs := 8
	zStart := domeR * 0.80
	zEnd := domeR + tunnelLen
	ringStep := (zEnd - zStart) / float64(tunnelRings)

	for ri := 0; ri < tunnelRings; ri++ {
		z0 := zStart + float64(ri)*ringStep
		z1 := z0 + ringStep*0.95
		// Slight taper toward the tunnel mouth.
		taper0 := 1.0 - 0.08*float64(ri)/float64(tunnelRings)
		taper1 := 1.0 - 0.08*float64(ri+1)/float64(tunnelRings)

		for si := 0; si < archSegs; si++ {
			a0 := math.Pi * float64(si) / float64(archSegs)
			a1 := math.Pi * float64(si+1) / float64(archSegs)
			// Arch goes from right (+X, angle 0) over top (+Y, angle pi/2) to left (-X, angle pi).
			archPt := func(ang, z, taper, dr float64) miglVec3 {
				rx := (tunnelHalfW*taper + dr) * math.Cos(ang)
				ry := (tunnelH*taper + dr) * math.Sin(ang)
				if ry < 0 {
					ry = 0
				}
				return miglV(rx, ry, z)
			}
			jit := rng.rangeF(-0.012, 0.012) * domeR
			in0 := archPt(a0, z0, taper0, -wallThick*0.8+jit)
			in1 := archPt(a0, z1, taper1, -wallThick*0.8+jit)
			in2 := archPt(a1, z1, taper1, -wallThick*0.8+jit)
			in3 := archPt(a1, z0, taper0, -wallThick*0.8+jit)

			out0 := archPt(a0, z0, taper0, jit)
			out1 := archPt(a0, z1, taper1, jit)
			out2 := archPt(a1, z1, taper1, jit)
			out3 := archPt(a1, z0, taper0, jit)

			b.snow.addBeveledBlock(in0, in1, in2, in3, out0, out1, out2, out3, 0.09)
		}
	}

	// Animal-hide entry flap draped across the tunnel mouth with wooden lintel cross-bar.
	mouthZ := zEnd - ringStep*0.18
	mouthW := tunnelHalfW * 0.88
	mouthH := tunnelH * 0.82
	// Lintel cross-bar (using rubber/dark-wood tone or metal-free natural material).
	b.rubber.addCylinder(miglV(-mouthW*0.95, mouthH*0.86, mouthZ), miglV(mouthW*0.95, mouthH*0.86, mouthZ), 0.035, 0.035, 8, true, true)

	// Draped, slightly billowing hide curtain split slightly at the bottom right to show hearth glow.
	uSteps, vSteps := 8, 6
	grid := make([][]miglVec3, vSteps+1)
	for vi := 0; vi <= vSteps; vi++ {
		vf := float64(vi) / float64(vSteps) // 0=top, 1=bottom
		grid[vi] = make([]miglVec3, uSteps+1)
		for ui := 0; ui <= uSteps; ui++ {
			uf := float64(ui) / float64(uSteps) // 0=left, 1=right
			// Part the lower-right corner inward slightly.
			partShift := 0.0
			if uf > 0.55 && vf > 0.35 {
				partShift = (uf - 0.55) * (vf - 0.35) * mouthW * 0.65
			}
			x := (-mouthW*0.84 + uf*mouthW*1.68) - partShift
			y := mouthH*0.86*(1.0-vf) + 0.06
			billow := math.Sin(vf*math.Pi)*0.07 + math.Sin(uf*math.Pi*3)*0.025*vf
			z := mouthZ + billow
			grid[vi][ui] = miglV(x, y, z)
		}
	}
	for vi := 0; vi < vSteps; vi++ {
		for ui := 0; ui < uSteps; ui++ {
			b.hide.addQuad(
				grid[vi][ui], grid[vi][ui+1], grid[vi+1][ui+1], grid[vi+1][ui],
				float64(ui)/float64(uSteps), float64(vi)/float64(vSteps),
				float64(ui+1)/float64(uSteps), float64(vi+1)/float64(vSteps),
			)
		}
	}
}

// miglBuildIceStyle constructs the fantasy crystalline glacial ice-block dome shelter.
func miglBuildIceStyle(b *miglBuilder, opts miglOptions, rng *miglRNG) {
	domeR := opts.Width * 0.5
	domeH := opts.Height
	tunnelLen := math.Max(domeR*0.58, opts.Depth-opts.Width)
	tunnelHalfW := math.Min(domeR*0.44, 0.85*domeR/2.0+0.35)
	tunnelH := math.Min(domeH*0.56, tunnelHalfW*1.62)
	wallThick := math.Max(0.13, domeR*0.10)

	miglAddInteriorFloor(b.snow, domeR, tunnelLen, tunnelHalfW)
	miglAddSnowdriftSkirt(b.snow, domeR, tunnelLen, tunnelHalfW, domeH*0.20, rng)
	miglAddHearth(b, domeR, opts.Lit, rng)

	// Faceted crystalline ice-block dome courses.
	courses := opts.Courses
	maxElev := 0.92
	for ci := 0; ci < courses; ci++ {
		t0 := float64(ci) / float64(courses) * maxElev
		t1 := float64(ci+1) / float64(courses) * maxElev
		tMid := (t0 + t1) * 0.5
		rMidFrac, yMidFrac := miglDomeProfile(tMid)

		blocksInRing := int(math.Round(math.Max(7, 16*rMidFrac)))
		angOffset := float64(ci%2) * (math.Pi / float64(blocksInRing))

		for bi := 0; bi < blocksInRing; bi++ {
			a0 := angOffset + 2*math.Pi*float64(bi)/float64(blocksInRing)
			a1 := angOffset + 2*math.Pi*float64(bi+1)/float64(blocksInRing)
			aMid := (a0 + a1) * 0.5

			yMid := yMidFrac * domeH
			xMid := math.Sin(aMid) * rMidFrac * domeR
			zMid := math.Cos(aMid) * rMidFrac * domeR
			if zMid > 0 && math.Abs(xMid) < tunnelHalfW*0.92 && yMid < tunnelH*0.94 {
				archNormX := xMid / (tunnelHalfW * 0.95)
				if yMid < tunnelH*(1.0-0.55*archNormX*archNormX) {
					continue
				}
			}

			r0, y0 := miglDomeProfile(t0)
			r1, y1 := miglDomeProfile(t1)

			// Angular jagged crystal tilt per facet.
			jit0 := rng.rangeF(-0.03, 0.045) * domeR
			jit1 := rng.rangeF(-0.025, 0.05) * domeR

			pt := func(rFrac, yFrac, ang, dr float64) miglVec3 {
				rr := math.Max(0.08, rFrac*domeR+dr)
				return miglV(math.Sin(ang)*rr, yFrac*domeH, math.Cos(ang)*rr)
			}

			in0 := pt(r0, y0, a0, -wallThick)
			in1 := pt(r0, y0, a1, -wallThick)
			in2 := pt(r1, y1, a1, -wallThick)
			in3 := pt(r1, y1, a0, -wallThick)

			out0 := pt(r0, y0, a0, jit0)
			out1 := pt(r0, y0, a1, jit1)
			out2 := pt(r1, y1, a1, jit1*0.85)
			out3 := pt(r1, y1, a0, jit0*0.85)

			b.ice.addBeveledBlock(in0, in1, in2, in3, out0, out1, out2, out3, 0.14)
		}
	}

	// Crystalline crown spire cluster jutting around the apex vent.
	rCrownFrac, yCrownFrac := miglDomeProfile(maxElev)
	crownR := math.Max(0.20, rCrownFrac*domeR)
	crownY := yCrownFrac * domeH
	spires := 8
	for i := 0; i < spires; i++ {
		ang := 2 * math.Pi * float64(i) / float64(spires)
		sx, sz := math.Sin(ang), math.Cos(ang)
		base := miglV(sx*crownR*1.05, crownY-0.06, sz*crownR*1.05)
		spireH := domeH * rng.rangeF(0.16, 0.28)
		tip := miglV(sx*(crownR*1.32), crownY+spireH, sz*(crownR*1.32))
		b.ice.addCylinder(base, tip, domeR*0.065, 0.0, 5, true, false)
	}
	// Frost-snow collar around the crown base.
	b.snow.addTorus(miglV(0, crownY-0.02, 0), miglV(0, 1, 0), crownR*1.02, wallThick*0.35, 16, 6)

	// Faceted glacial ice tunnel arch.
	tunnelRings := 4
	archSegs := 7
	zStart := domeR * 0.80
	zEnd := domeR + tunnelLen
	ringStep := (zEnd - zStart) / float64(tunnelRings)

	for ri := 0; ri < tunnelRings; ri++ {
		z0 := zStart + float64(ri)*ringStep
		z1 := z0 + ringStep*0.96
		taper0 := 1.0 - 0.06*float64(ri)/float64(tunnelRings)
		taper1 := 1.0 - 0.06*float64(ri+1)/float64(tunnelRings)
		for si := 0; si < archSegs; si++ {
			a0 := math.Pi * float64(si) / float64(archSegs)
			a1 := math.Pi * float64(si+1) / float64(archSegs)
			archPt := func(ang, z, taper, dr float64) miglVec3 {
				rx := (tunnelHalfW*taper + dr) * math.Cos(ang)
				ry := (tunnelH*taper + dr) * math.Sin(ang)
				if ry < 0 {
					ry = 0
				}
				return miglV(rx, ry, z)
			}
			jit := rng.rangeF(-0.015, 0.03) * domeR
			in0 := archPt(a0, z0, taper0, -wallThick*0.8)
			in1 := archPt(a0, z1, taper1, -wallThick*0.8)
			in2 := archPt(a1, z1, taper1, -wallThick*0.8)
			in3 := archPt(a1, z0, taper0, -wallThick*0.8)

			out0 := archPt(a0, z0, taper0, jit)
			out1 := archPt(a0, z1, taper1, jit)
			out2 := archPt(a1, z1, taper1, jit)
			out3 := archPt(a1, z0, taper0, jit)

			b.ice.addBeveledBlock(in0, in1, in2, in3, out0, out1, out2, out3, 0.12)
		}
	}

	// Icicle fringe hanging from the tunnel mouth arch.
	icicleCount := 11
	mouthZ := zEnd - 0.04
	for i := 0; i < icicleCount; i++ {
		frac := float64(i+1) / float64(icicleCount+1)
		ang := math.Pi * (0.14 + 0.72*frac)
		ix := tunnelHalfW * 0.92 * math.Cos(ang)
		iy := tunnelH * 0.92 * math.Sin(ang)
		icicleLen := tunnelH * rng.rangeF(0.14, 0.30)
		icicleRad := math.Max(0.018, domeR*rng.rangeF(0.014, 0.026))
		b.ice.addCylinder(miglV(ix, iy+0.02, mouthZ), miglV(ix, iy-icicleLen, mouthZ), icicleRad, 0.0, 5, true, false)
	}

	// Frozen lantern post standing outside the right side of the tunnel entrance.
	postX := tunnelHalfW + domeR*0.26
	postZ := zEnd + domeR*0.08
	postH := math.Min(domeH*0.78, tunnelH*1.28)
	postR := math.Max(0.045, domeR*0.028)

	// Frost-capped timber/iron post and diagonal brace.
	b.rubber.addCylinder(miglV(postX, 0, postZ), miglV(postX, postH, postZ), postR*1.2, postR, 8, true, true)
	armEndX := postX - domeR*0.22
	b.metal.addCylinder(miglV(postX, postH*0.94, postZ), miglV(armEndX, postH*0.94, postZ), postR*0.45, postR*0.4, 6, true, true)
	b.metal.addCylinder(miglV(postX, postH*0.76, postZ), miglV(postX-domeR*0.14, postH*0.94, postZ), postR*0.32, postR*0.32, 6, true, true)
	// Snow cap on post top.
	b.snow.addCylinder(miglV(postX, postH, postZ), miglV(postX, postH+postR*1.4, postZ), postR*1.35, postR*0.4, 8, true, true)

	// Hanging crystal lantern housing & glowing core.
	lanTopY := postH * 0.92
	lanH := math.Max(0.20, domeR*0.14)
	lanW := lanH * 0.62
	b.metal.addCylinder(miglV(armEndX, postH*0.94, postZ), miglV(armEndX, lanTopY, postZ), 0.012, 0.012, 6, false, false)
	// Lantern cap & base.
	b.metal.addCylinder(miglV(armEndX, lanTopY-lanH*0.15, postZ), miglV(armEndX, lanTopY+lanH*0.08, postZ), lanW*0.72, lanW*0.18, 6, true, true)
	b.metal.addCylinder(miglV(armEndX, lanTopY-lanH, postZ), miglV(armEndX, lanTopY-lanH*0.86, postZ), lanW*0.62, lanW*0.68, 6, true, true)
	// Four corner struts.
	for ci := 0; ci < 4; ci++ {
		ca := float64(ci)*math.Pi*0.5 + math.Pi*0.25
		cx := armEndX + math.Cos(ca)*lanW*0.54
		cz := postZ + math.Sin(ca)*lanW*0.54
		b.metal.addCylinder(miglV(cx, lanTopY-lanH*0.88, cz), miglV(cx, lanTopY-lanH*0.14, cz), 0.012, 0.012, 5, false, false)
	}
	// Translucent ice panes & warm glowing core.
	b.ice.addCylinder(miglV(armEndX, lanTopY-lanH*0.86, postZ), miglV(armEndX, lanTopY-lanH*0.15, postZ), lanW*0.48, lanW*0.48, 6, false, false)
	b.glow.addCylinder(miglV(armEndX, lanTopY-lanH*0.72, postZ), miglV(armEndX, lanTopY-lanH*0.30, postZ), lanW*0.26, lanW*0.16, 8, true, true)
}

// miglBuildOutpostStyle constructs the modern/sci-fi polar expedition insulated geodesic fiberglass igloo.
func miglBuildOutpostStyle(b *miglBuilder, opts miglOptions, rng *miglRNG) {
	domeR := opts.Width * 0.5
	domeH := opts.Height
	tunnelLen := math.Max(domeR*0.52, opts.Depth-opts.Width)
	tunnelHalfW := math.Min(domeR*0.42, 0.82*domeR/2.0+0.34)
	tunnelH := math.Min(domeH*0.58, tunnelHalfW*1.65)
	wallThick := math.Max(0.10, domeR*0.07)

	miglAddInteriorFloor(b.rubber, domeR, tunnelLen, tunnelHalfW)
	miglAddSnowdriftSkirt(b.snow, domeR, tunnelLen, tunnelHalfW, domeH*0.15, rng)

	// Heavy dark-rubber & metal anchored base plinth ring + tie-down stakes.
	b.rubber.addTorus(miglV(0, 0.08, 0), miglV(0, 1, 0), domeR*0.99, 0.09, 28, 8)
	stakes := 10
	for i := 0; i < stakes; i++ {
		ang := 2 * math.Pi * float64(i) / float64(stakes)
		if math.Cos(ang) > 0.78 {
			continue // Don't block airlock entrance
		}
		sx, sz := math.Sin(ang), math.Cos(ang)
		pBase := miglV(sx*domeR*1.04, 0.14, sz*domeR*1.04)
		pTip := miglV(sx*domeR*1.16, 0.0, sz*domeR*1.16)
		b.metal.addCylinder(pBase, pTip, 0.025, 0.015, 6, true, true)
	}

	// Geodesic composite fiberglass panels in orange & white with dark-rubber gasket ribs.
	courses := opts.Courses
	maxElev := 0.90
	strutR := math.Max(0.022, domeR*0.014)

	for ci := 0; ci < courses; ci++ {
		t0 := float64(ci) / float64(courses) * maxElev
		t1 := float64(ci+1) / float64(courses) * maxElev
		tMid := (t0 + t1) * 0.5
		rMidFrac, yMidFrac := miglDomeProfile(tMid)

		panelsInRing := int(math.Round(math.Max(6, 12*rMidFrac)))
		angOffset := float64(ci%2) * (math.Pi / float64(panelsInRing))

		r0, y0 := miglDomeProfile(t0)
		r1, y1 := miglDomeProfile(t1)

		for pi := 0; pi < panelsInRing; pi++ {
			a0 := angOffset + 2*math.Pi*float64(pi)/float64(panelsInRing)
			a1 := angOffset + 2*math.Pi*float64(pi+1)/float64(panelsInRing)
			aMid := (a0 + a1) * 0.5

			yMid := yMidFrac * domeH
			xMid := math.Sin(aMid) * rMidFrac * domeR
			zMid := math.Cos(aMid) * rMidFrac * domeR
			if zMid > 0 && math.Abs(xMid) < tunnelHalfW*0.95 && yMid < tunnelH*0.96 {
				continue
			}

			pt := func(rFrac, yFrac, ang, dr float64) miglVec3 {
				rr := math.Max(0.08, rFrac*domeR+dr)
				return miglV(math.Sin(ang)*rr, yFrac*domeH, math.Cos(ang)*rr)
			}

			in0 := pt(r0, y0, a0, -wallThick)
			in1 := pt(r0, y0, a1, -wallThick)
			in2 := pt(r1, y1, a1, -wallThick)
			in3 := pt(r1, y1, a0, -wallThick)

			out0 := pt(r0, y0, a0, 0)
			out1 := pt(r0, y0, a1, 0)
			out2 := pt(r1, y1, a1, 0)
			out3 := pt(r1, y1, a0, 0)

			// Alternate expedition orange lower/accent bands and white upper insulated panels.
			target := b.compositeWhite
			if ci == 0 || (ci%2 == 1 && pi%2 == 0) || ci == courses-1 {
				target = b.compositeOrange
			}
			target.addBeveledBlock(in0, in1, in2, in3, out0, out1, out2, out3, 0.06)

			// Dark-rubber weatherproof geodesic seam gaskets along bottom and left edges.
			b.rubber.addCylinder(out0, out1, strutR, strutR, 6, false, false)
			b.rubber.addCylinder(out0, out3, strutR, strutR, 6, false, false)
			// Metallic vertex bolt hub at out0.
			b.metal.addCylinder(out0.sub(out0.norm().scale(0.01)), out0.add(miglV(math.Sin(a0), 0.35, math.Cos(a0)).norm().scale(strutR*1.4)), strutR*1.5, strutR*1.2, 6, true, true)
		}
	}

	// Warm lit circular porthole windows set around the mid-dome.
	portholeAngles := []float64{-math.Pi * 0.32, math.Pi * 0.32, -math.Pi * 0.68, math.Pi * 0.68, math.Pi}
	portT := 0.42
	rPortFrac, yPortFrac := miglDomeProfile(portT)
	portR := math.Max(0.22, domeR*0.14)
	for _, ang := range portholeAngles {
		sx, sz := math.Sin(ang), math.Cos(ang)
		center := miglV(sx*rPortFrac*domeR*1.01, yPortFrac*domeH, sz*rPortFrac*domeR*1.01)
		outNormal := miglV(sx*domeH, domeR*0.55, sz*domeH).norm()
		// Rubber gasket ring + metallic bolted bezel + glowing window pane.
		b.rubber.addTorus(center, outNormal, portR, portR*0.18, 16, 6)
		b.metal.addTorus(center.add(outNormal.scale(portR*0.08)), outNormal, portR*0.88, portR*0.09, 16, 6)
		b.glow.addCylinder(center.sub(outNormal.scale(0.03)), center.add(outNormal.scale(0.025)), portR*0.80, portR*0.80, 14, true, true)
	}

	// Bolted airlock entry vestibule (+Z).
	zStart := domeR * 0.78
	zEnd := domeR + tunnelLen
	vestMidZ := (zStart + zEnd) * 0.5
	vestLen := zEnd - zStart
	vestW := tunnelHalfW * 2.0
	vestH := tunnelH * 1.05

	// Main insulated orange/white vestibule shell.
	b.compositeWhite.addBox(0, vestH*0.5, vestMidZ, vestW, vestH, vestLen)
	b.compositeOrange.addBox(0, vestH+0.06, vestMidZ, vestW*1.04, 0.12, vestLen*1.02)

	// Dark-rubber expansion bellows ribs along the vestibule.
	bellowCount := 3
	for bi := 0; bi < bellowCount; bi++ {
		bz := zStart + vestLen*float64(bi+1)/float64(bellowCount+1)
		b.rubber.addBox(0, vestH*0.5, bz, vestW*1.05, vestH*1.04, 0.08)
	}

	// Heavy framed airlock bulkhead hatch door on the front (+Z) face.
	doorZ := zEnd + 0.02
	doorW := vestW * 0.68
	doorH := vestH * 0.84
	b.rubber.addBox(0, doorH*0.5+0.05, doorZ, doorW+0.14, doorH+0.10, 0.08)
	b.compositeOrange.addBox(0, doorH*0.5+0.05, doorZ+0.04, doorW, doorH, 0.06)
	// Door recessed porthole.
	doorPortCenter := miglV(0, doorH*0.68, doorZ+0.08)
	doorPortR := math.Min(doorW*0.24, 0.24)
	b.rubber.addTorus(doorPortCenter, miglV(0, 0, 1), doorPortR, doorPortR*0.16, 14, 6)
	b.glow.addCylinder(doorPortCenter.sub(miglV(0, 0, 0.02)), doorPortCenter.add(miglV(0, 0, 0.02)), doorPortR*0.82, doorPortR*0.82, 12, true, true)
	// Locking wheel handle & exterior side grab rails.
	b.metal.addTorus(miglV(doorW*0.30, doorH*0.44, doorZ+0.10), miglV(0, 0, 1), 0.08, 0.015, 10, 5)
	for _, side := range []float64{-1, 1} {
		gx := side * (vestW*0.5 + 0.06)
		b.metal.addCylinder(miglV(gx, vestH*0.25, zEnd-0.08), miglV(gx, vestH*0.75, zEnd-0.08), 0.018, 0.018, 6, true, true)
		b.metal.addCylinder(miglV(side*vestW*0.5, vestH*0.28, zEnd-0.08), miglV(gx, vestH*0.28, zEnd-0.08), 0.015, 0.015, 6, false, false)
		b.metal.addCylinder(miglV(side*vestW*0.5, vestH*0.72, zEnd-0.08), miglV(gx, vestH*0.72, zEnd-0.08), 0.015, 0.015, 6, false, false)
	}
	// Bulkhead beacon light above the door.
	b.metal.addBox(0, vestH*0.95, doorZ+0.04, 0.18, 0.08, 0.08)
	b.glow.addCylinder(miglV(0, vestH*0.95, doorZ+0.07), miglV(0, vestH*0.95, doorZ+0.13), 0.045, 0.035, 8, true, true)

	// Rooftop crown hub, solar panel array, and weather/comms mast.
	rTopFrac, yTopFrac := miglDomeProfile(maxElev)
	hubR := math.Max(0.28, rTopFrac*domeR*1.08)
	hubY := yTopFrac * domeH
	b.metal.addCylinder(miglV(0, hubY-0.06, 0), miglV(0, hubY+0.12, 0), hubR, hubR*0.92, 16, true, true)
	b.rubber.addTorus(miglV(0, hubY, 0), miglV(0, 1, 0), hubR*1.02, 0.045, 16, 6)

	// Angled solar panel array mounted on the south/front-left side of the crown hub.
	solarW := math.Max(0.75, domeR*0.55)
	solarD := solarW * 0.65
	solarCenter := miglV(-hubR*0.55, hubY+0.34, -hubR*0.15)
	tilt := 0.48
	axisX := miglV(1, 0, 0)
	axisY := miglV(0, math.Cos(tilt), math.Sin(tilt))
	axisZ := miglV(0, -math.Sin(tilt), math.Cos(tilt))
	b.metal.addCylinder(miglV(-hubR*0.55, hubY+0.08, -hubR*0.15), solarCenter, 0.03, 0.025, 8, true, true)
	b.metal.addOrientedBox(solarCenter, axisX, axisY, axisZ, solarW+0.06, 0.035, solarD+0.06)
	b.solar.addOrientedBox(solarCenter.add(axisY.scale(0.022)), axisX, axisY, axisZ, solarW, 0.018, solarD)

	// Vertical weather/comms mast on the right side of the crown hub.
	mastX := hubR * 0.45
	mastZ := -hubR * 0.15
	mastH := math.Max(0.95, domeH*0.48)
	b.metal.addCylinder(miglV(mastX, hubY+0.10, mastZ), miglV(mastX, hubY+mastH, mastZ), 0.035, 0.02, 8, true, true)
	// Cross-arm with anemometer cups.
	crossY := hubY + mastH*0.74
	crossHalf := math.Max(0.24, domeR*0.14)
	b.metal.addCylinder(miglV(mastX-crossHalf, crossY, mastZ), miglV(mastX+crossHalf, crossY, mastZ), 0.014, 0.014, 6, true, true)
	b.metal.addCylinder(miglV(mastX-crossHalf, crossY, mastZ), miglV(mastX-crossHalf, crossY+0.08, mastZ), 0.045, 0.01, 6, true, true)
	b.metal.addCylinder(miglV(mastX+crossHalf, crossY, mastZ), miglV(mastX+crossHalf, crossY+0.08, mastZ), 0.045, 0.01, 6, true, true)
	// Aviation beacon strobe at mast apex.
	b.glow.addCylinder(miglV(mastX, hubY+mastH, mastZ), miglV(mastX, hubY+mastH+0.10, mastZ), 0.038, 0.028, 8, true, true)
}

func miglBuild(opts miglOptions) (*scenemodel.Built, miglReport, error) {
	if !miglValidStyle(opts.Style) {
		return nil, miglReport{}, fmt.Errorf("gen mesh igloo: invalid style %q", opts.Style)
	}

	b := miglNewBuilder()
	rng := miglNewRNG(opts.Seed)

	switch opts.Style {
	case "snow":
		miglBuildSnowStyle(b, opts, rng)
	case "ice":
		miglBuildIceStyle(b, opts, rng)
	case "outpost":
		miglBuildOutpostStyle(b, opts, rng)
	}

	// Ground every submesh so minimum Y is exactly 0.
	minY := math.Inf(1)
	for _, sub := range b.allSubmeshes() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range b.allSubmeshes() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	glowColor := math3d.Vec4{X: 0.18, Y: 0.16, Z: 0.15, W: 1}
	glowEmissive := math3d.Vec3{}
	if opts.Lit {
		glowColor = math3d.Vec4{X: 1.0, Y: 0.78, Z: 0.42, W: 1}
		glowEmissive = math3d.Vec3{X: 2.1, Y: 1.15, Z: 0.36}
	}

	type miglSlot struct {
		sub *miglSubmesh
		mat scenemodel.Material
	}
	slots := []miglSlot{
		{
			sub: b.snow,
			mat: scenemodel.Material{
				Name:        "igloo_snow",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.93, Y: 0.96, Z: 0.99, W: 1},
				Roughness:   0.88,
				Metallic:    0.0,
				AlphaMode:   render3d.AlphaOpaque,
			},
		},
		{
			sub: b.ice,
			mat: scenemodel.Material{
				Name:        "igloo_ice",
				BaseColor:   math3d.Vec4{X: 0.62, Y: 0.86, Z: 0.98, W: 0.74},
				Roughness:   0.12,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: b.hide,
			mat: scenemodel.Material{
				Name:        "igloo_hide",
				BaseColor:   math3d.Vec4{X: 0.42, Y: 0.30, Z: 0.20, W: 1},
				Roughness:   0.92,
				Metallic:    0.0,
				AlphaMode:   render3d.AlphaOpaque,
				DoubleSided: true,
			},
		},
		{
			sub: b.compositeOrange,
			mat: scenemodel.Material{
				Name:      "igloo_composite_orange",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.34, Z: 0.08, W: 1},
				Roughness: 0.36,
				Metallic:  0.08,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.compositeWhite,
			mat: scenemodel.Material{
				Name:      "igloo_composite_white",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1},
				Roughness: 0.34,
				Metallic:  0.08,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.rubber,
			mat: scenemodel.Material{
				Name:      "igloo_rubber",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1},
				Roughness: 0.78,
				Metallic:  0.06,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.metal,
			mat: scenemodel.Material{
				Name:      "igloo_metal",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.70, Z: 0.75, W: 1},
				Roughness: 0.30,
				Metallic:  0.85,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.solar,
			mat: scenemodel.Material{
				Name:      "igloo_solar",
				BaseColor: math3d.Vec4{X: 0.06, Y: 0.12, Z: 0.26, W: 1},
				Roughness: 0.18,
				Metallic:  0.35,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.glow,
			mat: scenemodel.Material{
				Name:      "igloo_glow",
				BaseColor: glowColor,
				Emissive:  glowEmissive,
				Roughness: 0.28,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("igloo")
	if err := root.AddChild(node); err != nil {
		return nil, miglReport{}, fmt.Errorf("gen mesh igloo: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"igloo": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "igloo",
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

	rep := miglReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Courses:   opts.Courses,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: miglCleanVec3(bMin),
		BoundsMax: miglCleanVec3(bMax),
	}
	return built, rep, nil
}

func miglCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func miglWriteGLB(outPath string, opts miglOptions) (miglReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return miglReport{}, errors.New("gen mesh igloo: output path is required")
	}

	built, rep, err := miglBuild(opts)
	if err != nil {
		return miglReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return miglReport{}, fmt.Errorf("gen mesh igloo: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return miglReport{}, fmt.Errorf("gen mesh igloo: mkdir: %w", err)
	}
	if err := miglWriteFileAtomic(outPath, glbBytes); err != nil {
		return miglReport{}, fmt.Errorf("gen mesh igloo: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func miglWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshigloo-*.tmp")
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
