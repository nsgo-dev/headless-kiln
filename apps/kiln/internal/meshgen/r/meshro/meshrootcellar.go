package meshro

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	mrclStyleMound = "mound"
	mrclStyleStorm = "storm"
	mrclStyleVault = "vault"

	mrclDefaultStyle   = mrclStyleMound
	mrclDefaultOpen    = 0.0
	mrclDefaultLantern = true
	mrclDefaultProps   = true
	mrclDefaultSeed    = int64(1)

	mrclMinDim = 0.5
	mrclMaxDim = 24.0
)

var MeshrootcellarCommand = &clikit.Command{
	Name:    "meshrootcellar",
	Summary: "Generate procedural root cellar and subterranean vault entrance GLBs (mound, storm, vault) with articulated doors",
	Define:  mrclDefine,
}

type mrclOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Open    float64
	Lantern bool
	Props   bool
	Seed    int64
}

type mrclReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lantern   bool       `json:"lantern"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrclResult struct {
	clikit.Result
	mrclReport
}

func mrclStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case mrclStyleStorm:
		return 2.6, 3.6, 1.55
	case mrclStyleVault:
		return 3.8, 4.6, 2.7
	default: // mound
		return 4.6, 4.2, 2.6
	}
}

func mrclValidStyle(s string) bool {
	switch s {
	case mrclStyleMound, mrclStyleStorm, mrclStyleVault:
		return true
	default:
		return false
	}
}

func mrclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		lantern bool
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrclDefaultStyle, "root cellar `style`: mound, storm, or vault")
	fs.Float64Var(&width, "width", 0, "overall cellar entrance `width` in meters (0 uses style default; range 0.5..24.0)")
	fs.Float64Var(&depth, "depth", 0, "overall cellar entrance `depth` in meters (0 uses style default; range 0.5..24.0)")
	fs.Float64Var(&height, "height", 0, "overall cellar entrance `height` in meters (0 uses style default; range 0.5..24.0)")
	fs.Float64Var(&open, "open", mrclDefaultOpen, "door opening `fraction` in [0, 1] (0 closed, 1 fully open)")
	fs.BoolVar(&lantern, "lantern", mrclDefaultLantern, "include hanging or wall-mounted emissive lantern")
	fs.BoolVar(&props, "props", mrclDefaultProps, "include exterior dressing props (harvest crate, padlock hasp, wine cask, or moss)")
	fs.Int64Var(&seed, "seed", mrclDefaultSeed, "deterministic PRNG `seed` for masonry, earth mound, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh rootcellar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh rootcellar needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mrclValidStyle(style) {
			return clikit.Usagef("-style must be mound, storm, or vault, got %q", style)
		}

		defW, defD, defH := mrclStyleDefaults(style)
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mrclMinDim || width > mrclMaxDim {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mrclMinDim, mrclMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mrclMinDim || depth > mrclMaxDim {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mrclMinDim, mrclMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mrclMinDim || height > mrclMaxDim {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mrclMinDim, mrclMaxDim, height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mrclOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Open:    open,
			Lantern: lantern,
			Props:   props,
			Seed:    seed,
		}

		rep, err := mrclWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrclResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrootcellar"},
			mrclReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mrclRNG struct {
	state uint64
}

func mrclNewRNG(seed int64) *mrclRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrclRNG{state: s}
}

func (r *mrclRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mrclRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mrclRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- 3D Vector & Geometry Helpers ---

type mrclVec3 struct {
	x, y, z float64
}

func mrclAdd(a, b mrclVec3) mrclVec3         { return mrclVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mrclSub(a, b mrclVec3) mrclVec3         { return mrclVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mrclMul(a mrclVec3, s float64) mrclVec3 { return mrclVec3{a.x * s, a.y * s, a.z * s} }
func mrclDot(a, b mrclVec3) float64          { return a.x*b.x + a.y*b.y + a.z*b.z }

func mrclCross(a, b mrclVec3) mrclVec3 {
	return mrclVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mrclLen(v mrclVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mrclNormalize(v mrclVec3) mrclVec3 {
	l := mrclLen(v)
	if l <= 1e-12 {
		return mrclVec3{0, 1, 0}
	}
	return mrclVec3{v.x / l, v.y / l, v.z / l}
}

// mrclRotateAroundAxis rotates point p around a line passing through origin with unit direction axis by angle radians.
func mrclRotateAroundAxis(p, origin, axis mrclVec3, angle float64) mrclVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	k := mrclNormalize(axis)
	v := mrclSub(p, origin)
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)
	term1 := mrclMul(v, cosA)
	term2 := mrclMul(mrclCross(k, v), sinA)
	term3 := mrclMul(k, mrclDot(k, v)*(1-cosA))
	return mrclAdd(origin, mrclAdd(term1, mrclAdd(term2, term3)))
}

type mrclSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mrclSubmesh) addVertex(pos, nrm mrclVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(pos.x), Y: float32(pos.y), Z: float32(pos.z)})
	n := mrclNormalize(nrm)
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mrclSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mrclSubmesh) addQuadFlat(p0, p1, p2, p3 mrclVec3, uScale, vScale float64) {
	n := mrclCross(mrclSub(p1, p0), mrclSub(p2, p0))
	if mrclLen(n) <= 1e-12 {
		n = mrclCross(mrclSub(p2, p0), mrclSub(p3, p0))
	}
	n = mrclNormalize(n)
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, uScale, 0)
	i2 := s.addVertex(p2, n, uScale, vScale)
	i3 := s.addVertex(p3, n, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mrclSubmesh) addBox(center, size mrclVec3) {
	s.addBoxTransformed(center, size, nil)
}

func (s *mrclSubmesh) addBoxTransformed(center, size mrclVec3, xform func(mrclVec3) mrclVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	pt := func(dx, dy, dz float64) mrclVec3 {
		p := mrclVec3{center.x + dx, center.y + dy, center.z + dz}
		if xform != nil {
			return xform(p)
		}
		return p
	}
	// Front (+Z)
	s.addQuadFlat(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), size.x, size.y)
	// Back (-Z)
	s.addQuadFlat(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), size.x, size.y)
	// Right (+X)
	s.addQuadFlat(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), size.z, size.y)
	// Left (-X)
	s.addQuadFlat(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), size.z, size.y)
	// Top (+Y)
	s.addQuadFlat(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), size.x, size.z)
	// Bottom (-Y)
	s.addQuadFlat(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), size.x, size.z)
}

// addHexahedron emits a general 6-face block given bottom quad (b0..b3 CCW looking from +Y? No: b0,b1,b2,b3 ordered around the perimeter so (b1-b0)x(t0-b0) points outward).
// Specifically:
// Front face: b0 -> b1 -> t1 -> t0
// Right face: b1 -> b2 -> t2 -> t1
// Back face:  b2 -> b3 -> t3 -> t2
// Left face:  b3 -> b0 -> t0 -> t3
// Top face:   t0 -> t1 -> t2 -> t3
// Bottom:     b3 -> b2 -> b1 -> b0
func (s *mrclSubmesh) addHexahedron(b0, b1, b2, b3, t0, t1, t2, t3 mrclVec3) {
	u01 := mrclLen(mrclSub(b1, b0))
	u12 := mrclLen(mrclSub(b2, b1))
	u23 := mrclLen(mrclSub(b3, b2))
	u30 := mrclLen(mrclSub(b0, b3))
	vh := mrclLen(mrclSub(t0, b0))
	s.addQuadFlat(b0, b1, t1, t0, u01, vh)
	s.addQuadFlat(b1, b2, t2, t1, u12, vh)
	s.addQuadFlat(b2, b3, t3, t2, u23, vh)
	s.addQuadFlat(b3, b0, t0, t3, u30, vh)
	s.addQuadFlat(t0, t1, t2, t3, u01, u12)
	s.addQuadFlat(b3, b2, b1, b0, u01, u12)
}

func (s *mrclSubmesh) addCylinder(p0, p1 mrclVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	axis := mrclSub(p1, p0)
	h := mrclLen(axis)
	if h <= 1e-6 || segs < 3 {
		return
	}
	uAxis := mrclMul(axis, 1.0/h)
	ref := mrclVec3{0, 1, 0}
	if math.Abs(mrclDot(uAxis, ref)) > 0.95 {
		ref = mrclVec3{1, 0, 0}
	}
	tangent := mrclNormalize(mrclCross(ref, uAxis))
	bitangent := mrclCross(uAxis, tangent)

	slope := (r0 - r1) / h
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mrclAdd(mrclMul(tangent, ca), mrclMul(bitangent, sa))
		nrm := mrclNormalize(mrclAdd(radial, mrclMul(uAxis, slope)))
		v0 := mrclAdd(p0, mrclMul(radial, r0))
		v1 := mrclAdd(p1, mrclMul(radial, r1))
		ring0[i] = s.addVertex(v0, nrm, t*2*math.Pi*math.Max(r0, r1), 0)
		ring1[i] = s.addVertex(v1, nrm, t*2*math.Pi*math.Max(r0, r1), h)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capBottom && r0 > 1e-6 {
		negAxis := mrclMul(uAxis, -1)
		cIdx := s.addVertex(p0, negAxis, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mrclAdd(mrclMul(tangent, ca), mrclMul(bitangent, sa))
			capRing[i] = s.addVertex(mrclAdd(p0, mrclMul(radial, r0)), negAxis, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, capRing[next], capRing[i])
		}
	}
	if capTop && r1 > 1e-6 {
		cIdx := s.addVertex(p1, uAxis, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mrclAdd(mrclMul(tangent, ca), mrclMul(bitangent, sa))
			capRing[i] = s.addVertex(mrclAdd(p1, mrclMul(radial, r1)), uAxis, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, capRing[i], capRing[next])
		}
	}
}

func (s *mrclSubmesh) addEllipsoid(center, radii mrclVec3, segsU, segsV int) {
	if segsU < 4 || segsV < 3 {
		return
	}
	grid := make([][]uint32, segsV+1)
	for iv := 0; iv <= segsV; iv++ {
		v := float64(iv) / float64(segsV)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[iv] = make([]uint32, segsU+1)
		for iu := 0; iu <= segsU; iu++ {
			u := float64(iu) / float64(segsU)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			pos := mrclVec3{
				center.x + radii.x*nx,
				center.y + radii.y*ny,
				center.z + radii.z*nz,
			}
			nrm := mrclNormalize(mrclVec3{
				nx / math.Max(radii.x, 1e-4),
				ny / math.Max(radii.y, 1e-4),
				nz / math.Max(radii.z, 1e-4),
			})
			grid[iv][iu] = s.addVertex(pos, nrm, u, v)
		}
	}
	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			a := grid[iv][iu]
			b := grid[iv+1][iu]
			c := grid[iv+1][iu+1]
			d := grid[iv][iu+1]
			if iv > 0 {
				s.addTri(a, c, b)
			}
			if iv < segsV-1 {
				s.addTri(a, d, c)
			}
		}
	}
}

// --- Materials & Palette ---

type mrclMats struct {
	earth    *mrclSubmesh
	stone    *mrclSubmesh
	trim     *mrclSubmesh
	concrete *mrclSubmesh
	wood     *mrclSubmesh
	metal    *mrclSubmesh
	iron     *mrclSubmesh
	brick    *mrclSubmesh
	glow     *mrclSubmesh
	interior *mrclSubmesh
	moss     *mrclSubmesh
	harvest  *mrclSubmesh
}

func mrclMustHexLinear(hex string) [3]float64 {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	r, _ := strconv.ParseUint(h[0:2], 16, 8)
	g, _ := strconv.ParseUint(h[2:4], 16, 8)
	b, _ := strconv.ParseUint(h[4:6], 16, 8)
	toLin := func(v uint64) float64 {
		c := float64(v) / 255.0
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return [3]float64{toLin(r), toLin(g), toLin(b)}
}

func mrclMakeMat(name, hex string, rough, metal, emissive float32) scenemodel.Material {
	c := mrclMustHexLinear(hex)
	m := scenemodel.Material{
		Name: name,
		BaseColor: math3d.Vec4{
			X: float32(c[0]),
			Y: float32(c[1]),
			Z: float32(c[2]),
			W: 1.0,
		},
		Roughness: rough,
		Metallic:  metal,
	}
	if emissive > 0 {
		m.Emissive = math3d.Vec3{
			X: float32(c[0]) * emissive,
			Y: float32(c[1]) * emissive,
			Z: float32(c[2]) * emissive,
		}
	}
	return m
}

// --- Shared Architectural Builders ---

// mrclAddLantern builds a forged-iron lantern hanging from bracketPos (pointing toward bracketDir) with emissive glass.
func mrclAddLantern(mats *mrclMats, wallPos mrclVec3, outDir mrclVec3, hangLen float64) {
	dir := mrclNormalize(outDir)
	tip := mrclAdd(wallPos, mrclMul(dir, 0.24))
	// Wall mount plate
	mats.iron.addBox(wallPos, mrclVec3{0.08, 0.18, 0.05})
	// Horizontal arm + diagonal brace
	mats.iron.addCylinder(wallPos, tip, 0.014, 0.012, 8, true, true)
	braceStart := mrclAdd(wallPos, mrclVec3{0, -0.10, 0})
	braceEnd := mrclAdd(wallPos, mrclMul(dir, 0.16))
	mats.iron.addCylinder(braceStart, braceEnd, 0.011, 0.011, 8, true, true)

	// Hanging chain/rod
	topPos := mrclAdd(tip, mrclVec3{0, -hangLen, 0})
	mats.iron.addCylinder(tip, topPos, 0.009, 0.009, 8, true, true)

	// Lantern cap (cone)
	capBot := mrclAdd(topPos, mrclVec3{0, -0.07, 0})
	mats.iron.addCylinder(capBot, topPos, 0.10, 0.025, 8, true, true)

	// Emissive glass core
	glassCenter := mrclAdd(capBot, mrclVec3{0, -0.09, 0})
	mats.glow.addCylinder(mrclAdd(glassCenter, mrclVec3{0, -0.08, 0}), mrclAdd(glassCenter, mrclVec3{0, 0.08, 0}), 0.068, 0.078, 8, true, true)

	// 4 vertical cage bars
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		off := mrclVec3{math.Cos(ang) * 0.082, 0, math.Sin(ang) * 0.082}
		pBot := mrclAdd(glassCenter, mrclAdd(off, mrclVec3{0, -0.09, 0}))
		pTop := mrclAdd(glassCenter, mrclAdd(off, mrclVec3{0, 0.09, 0}))
		mats.iron.addCylinder(pBot, pTop, 0.008, 0.008, 6, true, true)
	}

	// Bottom base & finial
	baseTop := mrclAdd(glassCenter, mrclVec3{0, -0.09, 0})
	baseBot := mrclAdd(baseTop, mrclVec3{0, -0.04, 0})
	mats.iron.addCylinder(baseBot, baseTop, 0.055, 0.09, 8, true, true)
}

// mrclAddGrassTuft adds a small cluster of mossy foliage blades/mounds at pos.
func mrclAddGrassTuft(mats *mrclMats, rng *mrclRNG, pos mrclVec3, radius float64) {
	mats.moss.addEllipsoid(
		mrclVec3{pos.x, pos.y + radius*0.28, pos.z},
		mrclVec3{radius, radius * 0.45, radius * rng.rangeF(0.8, 1.2)},
		8, 5,
	)
}

// --- Style 1: Hobbit-Style Earth-Mound Stone Root Cellar (`mound`) ---

func mrclBuildMound(opts mrclOptions, rng *mrclRNG, mats *mrclMats) {
	// Canonical dimensions: width ~4.6, depth ~4.2, height ~2.6
	const (
		facadeZ   = 1.05
		doorW     = 1.24
		doorH     = 1.72
		archR     = doorW * 0.5 // 0.62
		springY   = doorH - archR
		moundRX   = 2.30
		moundRZ   = 2.65
		moundH    = 2.38
		moundCenZ = -0.55
	)

	// 1. Grassy earth-covered hillside berm (deformed organic half-ellipsoid clipped cleanly behind facadeZ).
	// Use a polar/grid dome over (u in [0..1] azimuth, v in [0..1] elevation).
	const (
		segsU = 28
		segsV = 12
	)
	grid := make([][]uint32, segsV+1)
	pts := make([][]mrclVec3, segsV+1)
	for iv := 0; iv <= segsV; iv++ {
		v := float64(iv) / float64(segsV)
		elev := v * (math.Pi * 0.5)
		ce, se := math.Cos(elev), math.Sin(elev)
		pts[iv] = make([]mrclVec3, segsU+1)
		grid[iv] = make([]uint32, segsU+1)
		for iu := 0; iu <= segsU; iu++ {
			u := float64(iu) / float64(segsU)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			// Subtle deterministic organic hill undulation
			ripple := 1.0 + 0.04*math.Sin(theta*3.0+float64(opts.Seed)*0.7)*ce +
				0.025*math.Cos(theta*5.0-v*4.0+float64(opts.Seed))

			px := ct * ce * moundRX * ripple
			pz := moundCenZ + st*ce*moundRZ*ripple
			py := se * moundH * (0.96 + 0.05*math.Sin(theta*2.0+float64(opts.Seed)))

			// Blend front face smoothly behind the stone retaining facade so it wraps around the wing walls
			// without poking through the doorway opening.
			if pz > facadeZ-0.18 {
				// Keep mound tucked behind the stone retaining wall near center, flaring out at wings
				distX := math.Abs(px)
				maxZ := facadeZ - 0.14
				if distX > 1.35 {
					maxZ = facadeZ + 0.25*math.Min(1.0, (distX-1.35)/0.9)
				}
				if pz > maxZ {
					pz = maxZ
				}
			}
			if iv == 0 {
				py = 0.0
			} else if iv == segsV {
				py = moundH * 0.96 // the crest is one point, whatever the direction
			}
			pts[iv][iu] = mrclVec3{px, py, pz}
		}
	}
	for iv := 0; iv <= segsV; iv++ {
		for iu := 0; iu <= segsU; iu++ {
			p := pts[iv][iu]
			// Approximate smooth outward normal from neighbors
			iuPrev := (iu - 1 + segsU) % segsU
			iuNext := (iu + 1) % segsU
			du := mrclSub(pts[iv][iuNext], pts[iv][iuPrev])
			var dv mrclVec3
			if iv == 0 {
				dv = mrclSub(pts[1][iu], pts[0][iu])
			} else if iv == segsV {
				dv = mrclSub(pts[segsV][iu], pts[segsV-1][iu])
			} else {
				dv = mrclSub(pts[iv+1][iu], pts[iv-1][iu])
			}
			nrm := mrclCross(dv, du)
			if mrclLen(nrm) < 1e-8 || iv == segsV {
				nrm = mrclVec3{0, 1, 0}
			}
			grid[iv][iu] = mats.earth.addVertex(p, nrm, float64(iu)/float64(segsU)*4.0, float64(iv)/float64(segsV)*2.0)
		}
	}
	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			a := grid[iv][iu]
			b := grid[iv][iu+1]
			c := grid[iv+1][iu+1]
			d := grid[iv+1][iu]
			mats.earth.addTri(a, d, c)
			mats.earth.addTri(a, c, b)
		}
	}
	// Close bottom of mound at y = 0
	botCenter := mats.earth.addVertex(mrclVec3{0, 0, moundCenZ}, mrclVec3{0, -1, 0}, 0.5, 0.5)
	botRing := make([]uint32, segsU)
	for iu := 0; iu < segsU; iu++ {
		p := pts[0][iu]
		botRing[iu] = mats.earth.addVertex(p, mrclVec3{0, -1, 0}, p.x*0.2, p.z*0.2)
	}
	for iu := 0; iu < segsU; iu++ {
		next := (iu + 1) % segsU
		mats.earth.addTri(botCenter, botRing[iu], botRing[next])
	}

	// 2. Dressed-stone retaining facade & flaring wing walls
	// Left & right main piers flanking the doorway
	pierW := 0.58
	pierD := 0.52
	pierH := 1.98
	for _, side := range []float64{-1, 1} {
		px := side * (doorW*0.5 + pierW*0.5 + 0.04)
		mats.stone.addBox(mrclVec3{px, pierH * 0.5, facadeZ - pierD*0.35}, mrclVec3{pierW, pierH, pierD})

		// Coursed protruding fieldstone blocks on the front pier face
		for row := 0; row < 6; row++ {
			by := 0.16 + float64(row)*0.31
			bw := pierW * rng.rangeF(0.78, 0.94)
			bh := 0.26
			bd := rng.rangeF(0.05, 0.09)
			bx := px + side*rng.rangeF(-0.03, 0.03)
			mats.stone.addBox(mrclVec3{bx, by, facadeZ + 0.06}, mrclVec3{bw, bh, bd})
		}

		// Flaring curved/angled stone wing wall retaining the hillside berm
		for seg := 0; seg < 3; seg++ {
			t0 := float64(seg) / 3.0
			t1 := float64(seg+1) / 3.0
			x0 := side * (doorW*0.5 + pierW + t0*1.12)
			x1 := side * (doorW*0.5 + pierW + t1*1.12)
			z0 := facadeZ + t0*0.42
			z1 := facadeZ + t1*0.42
			h0 := 1.62 - t0*0.95
			h1 := 1.62 - t1*0.95
			thick := 0.34

			// Build wing wall segment as hexahedron
			if side > 0 {
				mats.stone.addHexahedron(
					mrclVec3{x0, 0, z0},
					mrclVec3{x1, 0, z1},
					mrclVec3{x1, 0, z1 - thick},
					mrclVec3{x0, 0, z0 - thick},
					mrclVec3{x0, h0, z0},
					mrclVec3{x1, h1, z1},
					mrclVec3{x1, h1, z1 - thick},
					mrclVec3{x0, h0, z0 - thick},
				)
				// Coping cap stone
				mats.trim.addHexahedron(
					mrclVec3{x0 - 0.02, h0, z0 + 0.04},
					mrclVec3{x1 + 0.02, h1, z1 + 0.04},
					mrclVec3{x1 + 0.02, h1, z1 - thick - 0.04},
					mrclVec3{x0 - 0.02, h0, z0 - thick - 0.04},
					mrclVec3{x0 - 0.02, h0 + 0.09, z0 + 0.04},
					mrclVec3{x1 + 0.02, h1 + 0.09, z1 + 0.04},
					mrclVec3{x1 + 0.02, h1 + 0.09, z1 - thick - 0.04},
					mrclVec3{x0 - 0.02, h0 + 0.09, z0 - thick - 0.04},
				)
			} else {
				mats.stone.addHexahedron(
					mrclVec3{x1, 0, z1},
					mrclVec3{x0, 0, z0},
					mrclVec3{x0, 0, z0 - thick},
					mrclVec3{x1, 0, z1 - thick},
					mrclVec3{x1, h1, z1},
					mrclVec3{x0, h0, z0},
					mrclVec3{x0, h0, z0 - thick},
					mrclVec3{x1, h1, z1 - thick},
				)
				mats.trim.addHexahedron(
					mrclVec3{x1 - 0.02, h1, z1 + 0.04},
					mrclVec3{x0 + 0.02, h0, z0 + 0.04},
					mrclVec3{x0 + 0.02, h0, z0 - thick - 0.04},
					mrclVec3{x1 - 0.02, h1, z1 - thick - 0.04},
					mrclVec3{x1 - 0.02, h1 + 0.09, z1 + 0.04},
					mrclVec3{x0 + 0.02, h0 + 0.09, z0 + 0.04},
					mrclVec3{x0 + 0.02, h0 + 0.09, z0 - thick - 0.04},
					mrclVec3{x1 - 0.02, h1 + 0.09, z1 - thick - 0.04},
				)
			}
		}
	}

	// Spandrel stone masonry wall above the arch connecting the two piers
	mats.stone.addBox(mrclVec3{0, springY + archR + 0.24, facadeZ - 0.22}, mrclVec3{doorW + pierW*2 + 0.08, 0.44, 0.44})
	// Curved / arched stone parapet cap above facade
	mats.trim.addBox(mrclVec3{0, springY + archR + 0.49, facadeZ - 0.16}, mrclVec3{doorW + pierW*2 + 0.20, 0.10, 0.56})

	// 3. Semicircular voussoir stone arch (13 radial wedge blocks + raised keystone)
	const archCount = 13
	innerR := archR + 0.02
	outerR := archR + 0.34
	for i := 0; i < archCount; i++ {
		a0 := math.Pi * float64(i) / float64(archCount)
		a1 := math.Pi * float64(i+1) / float64(archCount)
		isKeystone := i == archCount/2
		rOut := outerR + rng.rangeF(-0.015, 0.02)
		zFront := facadeZ + 0.10
		zBack := facadeZ - 0.38
		target := mats.stone
		if isKeystone {
			rOut = outerR + 0.09
			zFront = facadeZ + 0.16
			target = mats.trim
		}
		// Angles run from 0 (+X) to Pi (-X).
		// To keep outward normals, b0..b3 at zFront -> zBack:
		pIn0 := mrclVec3{math.Cos(a0) * innerR, springY + math.Sin(a0)*innerR, zFront}
		pIn1 := mrclVec3{math.Cos(a1) * innerR, springY + math.Sin(a1)*innerR, zFront}
		pOut0 := mrclVec3{math.Cos(a0) * rOut, springY + math.Sin(a0)*rOut, zFront}
		pOut1 := mrclVec3{math.Cos(a1) * rOut, springY + math.Sin(a1)*rOut, zFront}

		bIn0 := mrclVec3{pIn0.x, pIn0.y, zBack}
		bIn1 := mrclVec3{pIn1.x, pIn1.y, zBack}
		bOut0 := mrclVec3{pOut0.x, pOut0.y, zBack}
		bOut1 := mrclVec3{pOut1.x, pOut1.y, zBack}

		// Winding: front face is pOut1 -> pOut0 -> pIn0 -> pIn1 (CCW from +Z)
		target.addHexahedron(pOut1, pOut0, bOut0, bOut1, pIn1, pIn0, bIn0, bIn1)
	}

	// 4. Flagstone threshold & stepping stones
	mats.trim.addBox(mrclVec3{0, 0.05, facadeZ + 0.16}, mrclVec3{doorW + 0.56, 0.10, 0.62})
	mats.stone.addBox(mrclVec3{-0.22, 0.03, facadeZ + 0.72}, mrclVec3{0.68, 0.06, 0.44})
	mats.stone.addBox(mrclVec3{0.34, 0.025, facadeZ + 0.96}, mrclVec3{0.54, 0.05, 0.38})

	// 5. Recessed dark cellar vestibule interior & timber door frame
	mats.interior.addBox(mrclVec3{0, doorH*0.5 + 0.05, facadeZ - 0.66}, mrclVec3{doorW + 0.12, doorH + 0.10, 0.88})
	// Timber door jambs
	jambW := 0.08
	mats.wood.addBox(mrclVec3{-doorW*0.5 - jambW*0.3, springY*0.5 + 0.05, facadeZ - 0.10}, mrclVec3{jambW, springY + 0.08, 0.22})
	mats.wood.addBox(mrclVec3{doorW*0.5 + jambW*0.3, springY*0.5 + 0.05, facadeZ - 0.10}, mrclVec3{jambW, springY + 0.08, 0.22})

	// 6. Heavy arched oak plank door with iron straps, rivets & ring handle (articulated by -open)
	doorZ := facadeZ - 0.05
	hingeOrigin := mrclVec3{-doorW * 0.5, 0.10, doorZ + 0.04}
	hingeAxis := mrclVec3{0, -1, 0} // swings outward toward +Z and -X
	swingAngle := opts.Open * (105.0 * math.Pi / 180.0)
	doorXform := func(p mrclVec3) mrclVec3 {
		return mrclRotateAroundAxis(p, hingeOrigin, hingeAxis, swingAngle)
	}

	const numPlanks = 7
	plankW := (doorW - 0.04) / float64(numPlanks)
	plankThick := 0.08
	for i := 0; i < numPlanks; i++ {
		px := -doorW*0.5 + 0.02 + (float64(i)+0.5)*plankW
		// Arch top height at plank center
		dx := math.Abs(px)
		archH := 0.0
		if dx < archR-0.01 {
			archH = math.Sqrt((archR-0.01)*(archR-0.01) - dx*dx)
		}
		topY := springY + archH
		botY := 0.10
		ph := topY - botY
		if ph > 0.1 {
			mats.wood.addBoxTransformed(
				mrclVec3{px, botY + ph*0.5, doorZ},
				mrclVec3{plankW - 0.012, ph, plankThick},
				doorXform,
			)
		}
	}
	// Horizontal timber battens on front face
	for _, by := range []float64{0.44, 1.06} {
		mats.wood.addBoxTransformed(mrclVec3{0, by, doorZ + 0.048}, mrclVec3{doorW - 0.08, 0.11, 0.03}, doorXform)
	}
	// Forged-iron strap hinges with pointed finials and rivet heads
	for _, sy := range []float64{0.44, 1.06} {
		strapW := doorW * 0.68
		strapCX := -doorW*0.5 + strapW*0.5 + 0.02
		mats.iron.addBoxTransformed(mrclVec3{strapCX, sy, doorZ + 0.068}, mrclVec3{strapW, 0.065, 0.018}, doorXform)
		// Hinge barrel at left edge
		pB0 := doorXform(mrclVec3{-doorW*0.5 + 0.01, sy - 0.05, doorZ + 0.055})
		pB1 := doorXform(mrclVec3{-doorW*0.5 + 0.01, sy + 0.05, doorZ + 0.055})
		mats.iron.addCylinder(pB0, pB1, 0.022, 0.022, 8, true, true)
		// Rivet heads along strap
		for r := 0; r < 4; r++ {
			rx := -doorW*0.5 + 0.14 + float64(r)*0.20
			mats.iron.addBoxTransformed(mrclVec3{rx, sy, doorZ + 0.082}, mrclVec3{0.024, 0.024, 0.016}, doorXform)
		}
	}
	// Forged-iron ring pull handle on right side
	handleX := doorW*0.5 - 0.18
	handleY := 0.86
	mats.iron.addBoxTransformed(mrclVec3{handleX, handleY, doorZ + 0.055}, mrclVec3{0.08, 0.11, 0.02}, doorXform)
	// Ring pull (approximated by octagon of iron segments)
	ringCenter := mrclVec3{handleX, handleY - 0.065, doorZ + 0.085}
	ringR := 0.052
	for i := 0; i < 8; i++ {
		a0 := float64(i) * 2 * math.Pi / 8.0
		a1 := float64(i+1) * 2 * math.Pi / 8.0
		rp0 := doorXform(mrclVec3{ringCenter.x + math.Cos(a0)*ringR, ringCenter.y + math.Sin(a0)*ringR, ringCenter.z})
		rp1 := doorXform(mrclVec3{ringCenter.x + math.Cos(a1)*ringR, ringCenter.y + math.Sin(a1)*ringR, ringCenter.z})
		mats.iron.addCylinder(rp0, rp1, 0.011, 0.011, 6, true, true)
	}

	// 7. Protruding clay-brick ventilation chimney rising through the grassy earth mound
	chimX := 0.42
	chimZ := -0.45
	chimBaseY := 1.72
	chimTopY := 2.48
	mats.brick.addBox(mrclVec3{chimX, (chimBaseY + chimTopY) * 0.5, chimZ}, mrclVec3{0.44, chimTopY - chimBaseY, 0.44})
	// Corbeled brick necking band
	mats.brick.addBox(mrclVec3{chimX, chimTopY - 0.06, chimZ}, mrclVec3{0.52, 0.09, 0.52})
	// Four small corner piers supporting the stone chimney cap (ventilation gap)
	for _, sx := range []float64{-0.16, 0.16} {
		for _, sz := range []float64{-0.16, 0.16} {
			mats.brick.addBox(mrclVec3{chimX + sx, chimTopY + 0.06, chimZ + sz}, mrclVec3{0.08, 0.12, 0.08})
		}
	}
	// Stone chimney cap slab
	mats.trim.addBox(mrclVec3{chimX, chimTopY + 0.15, chimZ}, mrclVec3{0.58, 0.07, 0.58})

	// 8. Hanging forged-iron lantern beside the stone arch
	if opts.Lantern {
		mrclAddLantern(mats, mrclVec3{doorW*0.5 + 0.34, 1.72, facadeZ + 0.08}, mrclVec3{0.18, 0, 1}, 0.14)
	}

	// 9. Exterior dressing props: harvest wooden crate of vegetables + mossy tufts
	if opts.Props {
		crateX := -1.32
		crateZ := facadeZ + 0.42
		crateW, crateH, crateD := 0.56, 0.36, 0.42
		// Crate bottom & 4 corner posts
		mats.wood.addBox(mrclVec3{crateX, 0.03, crateZ}, mrclVec3{crateW, 0.05, crateD})
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mats.wood.addBox(
					mrclVec3{crateX + sx*(crateW*0.5-0.03), crateH * 0.5, crateZ + sz*(crateD*0.5-0.03)},
					mrclVec3{0.05, crateH, 0.05},
				)
			}
		}
		// Slatted sides
		for _, sy := range []float64{0.11, 0.21, 0.31} {
			mats.wood.addBox(mrclVec3{crateX, sy, crateZ + crateD*0.5 - 0.015}, mrclVec3{crateW, 0.065, 0.025})
			mats.wood.addBox(mrclVec3{crateX, sy, crateZ - crateD*0.5 + 0.015}, mrclVec3{crateW, 0.065, 0.025})
			mats.wood.addBox(mrclVec3{crateX - crateW*0.5 + 0.015, sy, crateZ}, mrclVec3{0.025, 0.065, crateD})
			mats.wood.addBox(mrclVec3{crateX + crateW*0.5 - 0.015, sy, crateZ}, mrclVec3{0.025, 0.065, crateD})
		}
		// Harvest pumpkins/gourds & root vegetables nestled inside crate
		mats.harvest.addEllipsoid(mrclVec3{crateX - 0.12, 0.34, crateZ - 0.04}, mrclVec3{0.13, 0.11, 0.13}, 10, 7)
		mats.harvest.addEllipsoid(mrclVec3{crateX + 0.13, 0.33, crateZ + 0.04}, mrclVec3{0.11, 0.10, 0.12}, 10, 7)
		mats.harvest.addEllipsoid(mrclVec3{crateX + 0.01, 0.37, crateZ - 0.07}, mrclVec3{0.09, 0.08, 0.09}, 8, 6)
		// Stems
		mats.moss.addCylinder(
			mrclVec3{crateX - 0.12, 0.43, crateZ - 0.04},
			mrclVec3{crateX - 0.11, 0.49, crateZ - 0.03},
			0.016, 0.010, 6, true, true,
		)
		mats.moss.addCylinder(
			mrclVec3{crateX + 0.13, 0.42, crateZ + 0.04},
			mrclVec3{crateX + 0.14, 0.47, crateZ + 0.05},
			0.014, 0.009, 6, true, true,
		)

		// Moss tufts around retaining walls and mound crest
		tuftSpots := []mrclVec3{
			{-1.75, 0.0, facadeZ + 0.42},
			{1.65, 0.0, facadeZ + 0.35},
			{-0.95, 1.92, facadeZ - 0.18},
			{0.85, 1.88, facadeZ - 0.22},
			{1.25, 0.0, facadeZ + 0.65},
		}
		for _, sp := range tuftSpots {
			mrclAddGrassTuft(mats, rng, sp, rng.rangeF(0.14, 0.24))
		}
	}
}

// --- Style 2: Midwestern Prairie Storm-Cellar Bilco Doors (`storm`) ---

func mrclBuildStorm(opts mrclOptions, rng *mrclRNG, mats *mrclMats) {
	// Canonical dimensions: width ~2.6, depth ~3.6, height ~1.55
	// Pit floor rests at y = 0.06, concrete yard plinth rises to y = 0.56 so descending steps sit cleanly above y = 0!
	const (
		plinthW  = 2.60
		plinthD  = 3.60
		groundY  = 0.54
		wellW    = 1.44
		wellZ0   = -0.95 // rear of stairwell (meets farmhouse foundation stub)
		wellZ1   = 1.15  // front of stairwell curb
		curbW    = 0.18
		backH    = 1.18 // top of sloped bulkhead at wellZ0
		frontH   = 0.72 // top of sloped bulkhead at wellZ1
		wallBack = -1.60
	)

	// 1. Yard turf / concrete apron surrounding the stairwell (4 segments leaving the stairwell pit open!)
	// Pit base slab at y = 0..0.06
	mats.concrete.addBox(mrclVec3{0, 0.03, 0}, mrclVec3{plinthW, 0.06, plinthD})
	// Left and right yard banks, from the curbs to the edge of the plinth and from the foundation stub to the front, on the pit slab.
	bankIn, bankD := wellW*0.5+curbW, plinthD*0.5-wellZ0
	bankW := plinthW*0.5 - bankIn
	for _, side := range []float64{-1, 1} {
		mats.earth.addBox(mrclVec3{side * (bankIn + bankW*0.5), 0.06 + (groundY-0.06)*0.5, wellZ0 + bankD*0.5}, mrclVec3{bankW, groundY - 0.06, bankD})
	}
	// Front yard apron in front of curb
	frontD := plinthD*0.5 - wellZ1
	mats.concrete.addBox(mrclVec3{0, groundY * 0.5, wellZ1 + frontD*0.5}, mrclVec3{wellW + curbW*2, groundY, frontD})

	// 2. Farmhouse rear foundation stub wall behind the bulkhead
	stubD := wellZ0 - wallBack
	mats.concrete.addBox(mrclVec3{0, 0.76, wallBack + stubD*0.5}, mrclVec3{plinthW, 1.52, stubD})
	// Dressed stone water-table cap along top of foundation stub
	mats.trim.addBox(mrclVec3{0, 1.54, wallBack + stubD*0.5}, mrclVec3{plinthW + 0.08, 0.08, stubD + 0.08})
	// Recessed dark inner cellar doorway at bottom of stairs (at wellZ0)
	mats.interior.addBox(mrclVec3{0, 0.56, wellZ0 - 0.04}, mrclVec3{wellW - 0.18, 0.98, 0.12})

	// 3. Poured-concrete sloped bulkhead cheek curbs (left & right) + front sill
	for _, side := range []float64{-1, 1} {
		xIn := side * (wellW * 0.5)
		xOut := side * (wellW*0.5 + curbW)
		if side > 0 {
			mats.concrete.addHexahedron(
				mrclVec3{xIn, 0.06, wellZ1},
				mrclVec3{xOut, 0.06, wellZ1},
				mrclVec3{xOut, 0.06, wellZ0},
				mrclVec3{xIn, 0.06, wellZ0},
				mrclVec3{xIn, frontH, wellZ1},
				mrclVec3{xOut, frontH, wellZ1},
				mrclVec3{xOut, backH, wellZ0},
				mrclVec3{xIn, backH, wellZ0},
			)
		} else {
			mats.concrete.addHexahedron(
				mrclVec3{xOut, 0.06, wellZ1},
				mrclVec3{xIn, 0.06, wellZ1},
				mrclVec3{xIn, 0.06, wellZ0},
				mrclVec3{xOut, 0.06, wellZ0},
				mrclVec3{xOut, frontH, wellZ1},
				mrclVec3{xIn, frontH, wellZ1},
				mrclVec3{xIn, backH, wellZ0},
				mrclVec3{xOut, backH, wellZ0},
			)
		}
	}
	// Front concrete curb sill
	mats.concrete.addBox(mrclVec3{0, frontH * 0.5, wellZ1 + 0.09}, mrclVec3{wellW + curbW*2, frontH, 0.18})
	// Steel header flashing against farmhouse wall
	mats.metal.addBox(mrclVec3{0, backH + 0.04, wellZ0 + 0.04}, mrclVec3{wellW + curbW*2 + 0.04, 0.10, 0.10})

	// 4. Descending stone/concrete cellar steps inside the stairwell
	const numSteps = 5
	stepStartZ := wellZ1 - 0.18
	stepEndZ := wellZ0 + 0.36
	stepRun := (stepStartZ - stepEndZ) / float64(numSteps)
	for i := 0; i < numSteps; i++ {
		frac := float64(i) / float64(numSteps)
		topY := groundY - frac*(groundY-0.12)
		zFront := stepStartZ - float64(i)*stepRun
		zBack := zFront - stepRun
		mats.stone.addBox(
			mrclVec3{0, topY * 0.5, (zFront + zBack) * 0.5},
			mrclVec3{wellW - 0.04, topY, stepRun + 0.03},
		)
	}

	// 5. Slanted double-leaf steel/timber Bilco bulkhead doors (articulated by -open)
	// Slope vector from rear (wellZ0, backH) to front (wellZ1, frontH)
	slopeVec := mrclVec3{0, frontH - backH, wellZ1 - wellZ0}
	slopeLen := mrclLen(slopeVec)
	slopeDir := mrclNormalize(slopeVec)
	// Outward normal to the sloped door plane (pointing +Y and +Z)
	slopeNrm := mrclNormalize(mrclCross(mrclVec3{1, 0, 0}, slopeDir))
	if slopeNrm.y < 0 {
		slopeNrm = mrclMul(slopeNrm, -1)
	}

	leafW := wellW*0.5 + curbW*0.72
	leafThick := 0.055
	openAngle := opts.Open * (102.0 * math.Pi / 180.0)

	for _, side := range []float64{-1, 1} {
		// Hinge line runs along the outer sloped top edge of the curb
		hingeX := side * (wellW*0.5 + curbW*0.65)
		hingeOrigin := mrclVec3{hingeX, backH + 0.02, wellZ0}
		// Right leaf (+1) opens clockwise looking from +Z (rotates +angle around +slopeDir? Let's verify):
		// For right leaf, point on center seam is at (-leafW, 0, 0) from hinge.
		// Cross(slopeDir=(0,-s,+c), (-1,0,0)) = (0, -c, -s) -> -Y! So negative angle around slopeDir lifts right leaf upward!
		// Wait: let's check left leaf (-1): point on center seam is (+leafW, 0, 0) from hinge.
		// Cross(slopeDir=(0,-s,+c), (+1,0,0)) = (0, +c, +s) -> +Y! So +angle around slopeDir lifts left leaf upward!
		ang := -side * openAngle
		leafXform := func(p mrclVec3) mrclVec3 {
			return mrclRotateAroundAxis(p, hingeOrigin, slopeDir, ang)
		}

		// Helper to place a box in door-local coords:
		// lx in [0..leafW] inward from hinge toward center (multiplied by -side)
		// ly = offset along slopeNrm above the sloped plane
		// lz in [0..slopeLen] from rear (wellZ0) to front (wellZ1)
		addDoorBox := func(lx0, lx1, ly0, ly1, lz0, lz1 float64, target *mrclSubmesh) {
			pt := func(lx, ly, lz float64) mrclVec3 {
				x := hingeX - side*lx
				base := mrclAdd(mrclVec3{x, backH + 0.02, wellZ0}, mrclMul(slopeDir, lz))
				return leafXform(mrclAdd(base, mrclMul(slopeNrm, ly)))
			}
			// Ensure consistent outward winding for both sides
			if side > 0 {
				// -side is -1, so increasing lx goes toward -X
				target.addHexahedron(
					pt(lx1, ly0, lz1), pt(lx0, ly0, lz1), pt(lx0, ly0, lz0), pt(lx1, ly0, lz0),
					pt(lx1, ly1, lz1), pt(lx0, ly1, lz1), pt(lx0, ly1, lz0), pt(lx1, ly1, lz0),
				)
			} else {
				// -side is +1, so increasing lx goes toward +X
				target.addHexahedron(
					pt(lx0, ly0, lz1), pt(lx1, ly0, lz1), pt(lx1, ly0, lz0), pt(lx0, ly0, lz0),
					pt(lx0, ly1, lz1), pt(lx1, ly1, lz1), pt(lx1, ly1, lz0), pt(lx0, ly1, lz0),
				)
			}
		}

		// Main sloped steel bulkhead leaf
		addDoorBox(0.0, leafW-0.015, 0.0, leafThick, 0.0, slopeLen+0.08, mats.metal)
		// Raised perimeter stiffening flange
		addDoorBox(0.0, 0.06, leafThick, leafThick+0.022, 0.02, slopeLen+0.06, mats.metal)
		addDoorBox(0.02, leafW-0.03, leafThick, leafThick+0.022, 0.02, 0.09, mats.metal)
		addDoorBox(0.02, leafW-0.03, leafThick, leafThick+0.022, slopeLen-0.02, slopeLen+0.06, mats.metal)

		// Corrugated / ribbed reinforcement channels across leaf
		for r := 0; r < 5; r++ {
			rz := 0.24 + float64(r)*(slopeLen-0.38)/4.0
			addDoorBox(0.08, leafW-0.08, leafThick, leafThick+0.018, rz, rz+0.055, mats.metal)
		}

		// Center overlap weather lip on the right leaf
		if side > 0 {
			addDoorBox(leafW-0.02, leafW+0.05, leafThick, leafThick+0.024, 0.0, slopeLen+0.08, mats.metal)
		}

		// Forged-iron barrel hinges along the outer sloped edge
		for _, hz := range []float64{0.32, slopeLen - 0.30} {
			h0 := mrclAdd(hingeOrigin, mrclMul(slopeDir, hz-0.06))
			h1 := mrclAdd(hingeOrigin, mrclMul(slopeDir, hz+0.06))
			mats.iron.addCylinder(h0, h1, 0.024, 0.024, 8, true, true)
		}

		// Iron lift handle near front center of each leaf
		hx := leafW - 0.16
		hz := slopeLen - 0.14
		addDoorBox(hx-0.06, hx+0.06, leafThick, leafThick+0.06, hz-0.015, hz+0.015, mats.iron)
		addDoorBox(hx-0.06, hx+0.06, leafThick+0.045, leafThick+0.065, hz-0.015, hz+0.015, mats.iron)

		// Padlock hasp staple at center seam
		if opts.Props {
			addDoorBox(leafW-0.08, leafW-0.01, leafThick, leafThick+0.035, slopeLen-0.28, slopeLen-0.22, mats.iron)
		}
	}

	// 6. Mounted bulkhead lantern on farmhouse foundation header
	if opts.Lantern {
		mrclAddLantern(mats, mrclVec3{-wellW*0.5 - 0.30, 1.32, wellZ0 + 0.02}, mrclVec3{0, 0, 1}, 0.10)
	}

	// 7. Props: brass padlock (when closed), stepping stone, prairie grass tufts
	if opts.Props {
		if opts.Open < 0.05 {
			lockPos := mrclAdd(mrclVec3{0, backH + 0.02, wellZ0}, mrclMul(slopeDir, slopeLen-0.25))
			lockPos = mrclAdd(lockPos, mrclMul(slopeNrm, leafThick+0.04))
			mats.harvest.addBox(lockPos, mrclVec3{0.065, 0.075, 0.038})
		}
		// Stepping slab in front of bulkhead
		mats.stone.addBox(mrclVec3{0, groundY + 0.025, wellZ1 + 0.36}, mrclVec3{1.10, 0.05, 0.42})
		for _, sp := range []mrclVec3{
			{-wellW*0.5 - 0.38, groundY, wellZ1 + 0.15},
			{wellW*0.5 + 0.36, groundY, wellZ1 - 0.35},
			{-wellW*0.5 - 0.42, groundY, -0.45},
			{wellW*0.5 + 0.40, groundY, 0.35},
		} {
			mrclAddGrassTuft(mats, rng, sp, rng.rangeF(0.11, 0.18))
		}
	}
}

// --- Style 3: Gothic Estate Mossy Ashlar Underground Wine-Cellar Vault (`vault`) ---

func mrclBuildVault(opts mrclOptions, rng *mrclRNG, mats *mrclMats) {
	// Canonical dimensions: width ~3.8, depth ~4.6, height ~2.7
	// Sunken stone landing at y = 0.08, upper garden terrace at y = 0.96
	const (
		totalW   = 3.80
		totalD   = 4.60
		terraceY = 0.96
		stairW   = 1.66
		wallW    = 0.46
		portalZ  = -0.92
		frontZ   = 2.10
		doorW    = 1.36
		doorH    = 1.94
		springY  = 1.34
	)

	// 1. Sunken cellar landing floor & upper terrace banks flanking the stairwell
	mats.stone.addBox(mrclVec3{0, 0.04, 0}, mrclVec3{totalW, 0.08, totalD})
	bankW := (totalW - stairW - wallW*2) * 0.5
	if bankW > 0.05 {
		for _, side := range []float64{-1, 1} {
			bx := side * (stairW*0.5 + wallW + bankW*0.5)
			mats.earth.addBox(mrclVec3{bx, terraceY * 0.5, 0.15}, mrclVec3{bankW, terraceY, totalD - 0.50})
		}
	}

	// 2. Stepped mossy ashlar retaining walls flanking the descending stair
	wallLen := frontZ - portalZ
	for _, side := range []float64{-1, 1} {
		wx := side * (stairW*0.5 + wallW*0.5)
		// Main retaining wall body
		mats.stone.addBox(mrclVec3{wx, (terraceY + 0.42) * 0.5, (frontZ + portalZ) * 0.5}, mrclVec3{wallW, terraceY + 0.42, wallLen})
		// Molded ashlar coping cap along top of retaining wall
		mats.trim.addBox(mrclVec3{wx, terraceY + 0.46, (frontZ + portalZ) * 0.5}, mrclVec3{wallW + 0.08, 0.10, wallLen + 0.06})

		// Individual dressed ashlar relief blocks along inner stair wall
		for row := 0; row < 4; row++ {
			by := 0.28 + float64(row)*0.28
			for col := 0; col < 5; col++ {
				bz := portalZ + 0.34 + float64(col)*0.56 + float64(row%2)*0.18
				if bz > frontZ-0.25 {
					continue
				}
				mats.stone.addBox(
					mrclVec3{side * (stairW*0.5 + 0.01), by, bz},
					mrclVec3{0.05, 0.24, 0.48 + rng.rangeF(-0.04, 0.04)},
				)
			}
		}

		// Front carved entrance gate pier with stepped pyramidal finial
		pierZ := frontZ + 0.08
		pierH := terraceY + 0.78
		mats.stone.addBox(mrclVec3{wx, pierH * 0.5, pierZ}, mrclVec3{wallW + 0.14, pierH, wallW + 0.14})
		mats.trim.addBox(mrclVec3{wx, pierH + 0.06, pierZ}, mrclVec3{wallW + 0.24, 0.12, wallW + 0.24})
		mats.trim.addCylinder(
			mrclVec3{wx, pierH + 0.12, pierZ},
			mrclVec3{wx, pierH + 0.30, pierZ},
			0.18, 0.03, 4, true, true,
		)

		// 3. Wrought-iron handrail along inner edge of retaining wall following stair slope
		railX := side * (stairW*0.5 - 0.08)
		pRailTop := mrclVec3{railX, terraceY + 0.86, frontZ - 0.16}
		pRailBot := mrclVec3{railX, 0.94, portalZ + 0.58}
		mats.iron.addCylinder(pRailBot, pRailTop, 0.022, 0.022, 8, true, true)
		// Lower parallel bar
		mats.iron.addCylinder(
			mrclAdd(pRailBot, mrclVec3{0, -0.14, 0}),
			mrclAdd(pRailTop, mrclVec3{0, -0.14, 0}),
			0.012, 0.012, 8, true, true,
		)
		// Vertical wrought-iron balusters & newel posts
		const numPosts = 6
		for p := 0; p < numPosts; p++ {
			t := float64(p) / float64(numPosts-1)
			topP := mrclAdd(pRailBot, mrclMul(mrclSub(pRailTop, pRailBot), t))
			botY := 0.12 + t*(terraceY-0.12)
			rad := 0.014
			if p == 0 || p == numPosts-1 {
				rad = 0.024
				// Finial ball on newel posts
				mats.iron.addEllipsoid(mrclAdd(topP, mrclVec3{0, 0.04, 0}), mrclVec3{0.036, 0.036, 0.036}, 8, 6)
			}
			mats.iron.addCylinder(mrclVec3{railX, botY, topP.z}, topP, rad, rad, 8, true, true)
		}
	}

	// 4. Descending carved stone steps from frontZ to sunken landing
	const numSteps = 6
	stairStartZ := frontZ - 0.10
	stairEndZ := portalZ + 0.72
	stepRun := (stairStartZ - stairEndZ) / float64(numSteps)
	for i := 0; i < numSteps; i++ {
		frac := float64(i) / float64(numSteps)
		topY := terraceY - frac*(terraceY-0.14)
		zFront := stairStartZ - float64(i)*stepRun
		zBack := zFront - stepRun
		mats.stone.addBox(mrclVec3{0, topY * 0.5, (zFront + zBack) * 0.5}, mrclVec3{stairW, topY, stepRun + 0.02})
		// Projecting bullnose tread lip
		mats.trim.addBox(mrclVec3{0, topY - 0.025, zFront + 0.015}, mrclVec3{stairW + 0.02, 0.05, 0.08})
	}

	// 5. Gothic stone portal facade & mossy earth vault crown at rear (-Z)
	portalBackZ := -totalD * 0.5
	portalThick := portalZ - portalBackZ
	// Flanking portal buttress walls
	for _, side := range []float64{-1, 1} {
		px := side * (doorW*0.5 + 0.58)
		mats.stone.addBox(mrclVec3{px, 1.24, (portalZ + portalBackZ) * 0.5}, mrclVec3{1.16, 2.48, portalThick})
		// Stepped buttress pilaster on front face
		mats.trim.addBox(mrclVec3{side * (doorW*0.5 + 0.34), 1.15, portalZ + 0.08}, mrclVec3{0.26, 2.30, 0.22})
	}
	// Upper gable / parapet header above portal
	mats.stone.addBox(mrclVec3{0, 2.28, (portalZ + portalBackZ) * 0.5}, mrclVec3{totalW - 0.20, 0.58, portalThick})
	mats.trim.addBox(mrclVec3{0, 2.60, (portalZ + portalBackZ) * 0.5}, mrclVec3{totalW, 0.12, portalThick + 0.12})
	// Mossy earth vault mound crowning the rear cellar roof
	mats.earth.addEllipsoid(mrclVec3{0, 2.32, portalBackZ + portalThick*0.42}, mrclVec3{1.75, 0.42, portalThick * 0.48}, 16, 8)

	// Pointed gothic stone arch voussoirs (left & right arcs meeting at apex)
	const halfArchSegs = 6
	// Two-centered pointed arch: left arc centered at (+offset, springY), right arc at (-offset, springY)
	archOffset := 0.26
	archInnerR := doorW*0.5 + archOffset
	archOuterR := archInnerR + 0.28
	maxTheta := math.Acos(archOffset / archInnerR)

	for _, side := range []float64{-1, 1} {
		cx := -side * archOffset
		for i := 0; i < halfArchSegs; i++ {
			t0 := float64(i) / float64(halfArchSegs) * maxTheta
			t1 := float64(i+1) / float64(halfArchSegs) * maxTheta
			// Point on arc: x = cx + side * R * cos(t), y = springY + R * sin(t)
			zF := portalZ + 0.12
			zB := portalZ - 0.36
			in0 := mrclVec3{cx + side*archInnerR*math.Cos(t0), springY + archInnerR*math.Sin(t0), zF}
			in1 := mrclVec3{cx + side*archInnerR*math.Cos(t1), springY + archInnerR*math.Sin(t1), zF}
			out0 := mrclVec3{cx + side*archOuterR*math.Cos(t0), springY + archOuterR*math.Sin(t0), zF}
			out1 := mrclVec3{cx + side*archOuterR*math.Cos(t1), springY + archOuterR*math.Sin(t1), zF}

			bin0 := mrclVec3{in0.x, in0.y, zB}
			bin1 := mrclVec3{in1.x, in1.y, zB}
			bout0 := mrclVec3{out0.x, out0.y, zB}
			bout1 := mrclVec3{out1.x, out1.y, zB}

			if side > 0 {
				mats.trim.addHexahedron(out1, out0, bout0, bout1, in1, in0, bin0, bin1)
			} else {
				mats.trim.addHexahedron(out0, out1, bout1, bout0, in0, in1, bin1, bin0)
			}
		}
	}
	// Prominent gothic keystone at arch apex
	apexY := springY + archInnerR*math.Sin(maxTheta)
	mats.trim.addBox(mrclVec3{0, apexY + 0.15, portalZ + 0.14}, mrclVec3{0.24, 0.34, 0.44})

	// Recessed dark wine-cellar interior behind the gothic portal
	mats.interior.addBox(mrclVec3{0, doorH*0.5 + 0.08, portalZ - 0.56}, mrclVec3{doorW + 0.08, doorH + 0.14, 0.86})

	// 6. Double-leaf arched studded oak cellar doors (articulated by -open)
	doorZ := portalZ - 0.06
	leafW := doorW*0.5 - 0.015
	openAngle := opts.Open * (92.0 * math.Pi / 180.0)

	for _, side := range []float64{-1, 1} {
		hingeOrigin := mrclVec3{side * (doorW * 0.5), 0.10, doorZ + 0.04}
		hingeAxis := mrclVec3{0, side, 0} // left (-1) rotates -Y (swings out toward +Z/-X), right (+1) rotates +Y (swings out toward +Z/+X)
		leafXform := func(p mrclVec3) mrclVec3 {
			return mrclRotateAroundAxis(p, hingeOrigin, hingeAxis, openAngle)
		}

		// Vertical oak planks for this leaf shaped to the pointed arch
		const planksPerLeaf = 4
		pw := leafW / float64(planksPerLeaf)
		for i := 0; i < planksPerLeaf; i++ {
			lx := side * (0.015 + (float64(i)+0.5)*pw)
			// Distance from opposite arc center
			cx := -side * archOffset
			dx := math.Abs(lx - cx)
			archH := 0.0
			if dx < archInnerR-0.02 {
				archH = math.Sqrt((archInnerR-0.02)*(archInnerR-0.02) - dx*dx)
			}
			topY := springY + archH
			botY := 0.10
			ph := topY - botY
			if ph > 0.1 {
				mats.wood.addBoxTransformed(
					mrclVec3{lx, botY + ph*0.5, doorZ},
					mrclVec3{pw - 0.010, ph, 0.08},
					leafXform,
				)
			}
		}

		// Forged-iron strap hinges & gothic studs
		for _, sy := range []float64{0.46, 1.18} {
			strapW := leafW * 0.78
			strapCX := side * (doorW*0.5 - strapW*0.5 - 0.01)
			mats.iron.addBoxTransformed(mrclVec3{strapCX, sy, doorZ + 0.052}, mrclVec3{strapW, 0.06, 0.018}, leafXform)
		}
		// Grid of iron studs across oak leaf
		for _, sy := range []float64{0.30, 0.72, 1.02, 1.42} {
			for _, fx := range []float64{0.25, 0.55, 0.82} {
				sx := side * (fx * leafW)
				mats.iron.addBoxTransformed(mrclVec3{sx, sy, doorZ + 0.048}, mrclVec3{0.026, 0.026, 0.018}, leafXform)
			}
		}
		// Iron drop-ring handle near center seam
		hx := side * 0.12
		hy := 0.92
		mats.iron.addBoxTransformed(mrclVec3{hx, hy, doorZ + 0.052}, mrclVec3{0.07, 0.10, 0.02}, leafXform)
		for i := 0; i < 8; i++ {
			a0 := float64(i) * 2 * math.Pi / 8.0
			a1 := float64(i+1) * 2 * math.Pi / 8.0
			rp0 := leafXform(mrclVec3{hx + math.Cos(a0)*0.045, hy - 0.055 + math.Sin(a0)*0.045, doorZ + 0.078})
			rp1 := leafXform(mrclVec3{hx + math.Cos(a1)*0.045, hy - 0.055 + math.Sin(a1)*0.045, doorZ + 0.078})
			mats.iron.addCylinder(rp0, rp1, 0.010, 0.010, 6, true, true)
		}
	}

	// 7. Flanking gothic wall-mounted lanterns
	if opts.Lantern {
		for _, side := range []float64{-1, 1} {
			mrclAddLantern(mats, mrclVec3{side * (doorW*0.5 + 0.34), 1.88, portalZ + 0.19}, mrclVec3{0, 0, 1}, 0.14)
		}
	}

	// 8. Props: oak wine barrel on upper terrace + mossy clumps along ashlar joints
	if opts.Props {
		// Oak wine barrel resting upright on the right upper terrace
		barX := stairW*0.5 + wallW + 0.32
		barZ := portalZ + 1.15
		barY := terraceY
		mats.wood.addCylinder(mrclVec3{barX, barY, barZ}, mrclVec3{barX, barY + 0.34, barZ}, 0.22, 0.26, 14, true, false)
		mats.wood.addCylinder(mrclVec3{barX, barY + 0.34, barZ}, mrclVec3{barX, barY + 0.68, barZ}, 0.26, 0.22, 14, false, true)
		// Iron barrel hoops
		for _, hy := range []float64{0.10, 0.26, 0.42, 0.58} {
			r := 0.232
			if hy > 0.20 && hy < 0.48 {
				r = 0.264
			}
			mats.iron.addCylinder(mrclVec3{barX, barY + hy - 0.018, barZ}, mrclVec3{barX, barY + hy + 0.018, barZ}, r, r, 14, false, false)
		}
		// Mossy patches on retaining walls & portal
		for _, sp := range []mrclVec3{
			{-stairW*0.5 - wallW*0.5, terraceY + 0.50, portalZ + 0.90},
			{stairW*0.5 + wallW*0.5, terraceY + 0.50, portalZ + 1.60},
			{-doorW*0.5 - 0.45, 2.64, portalZ + 0.02},
			{doorW*0.5 + 0.52, 2.64, portalZ - 0.15},
		} {
			mrclAddGrassTuft(mats, rng, sp, rng.rangeF(0.14, 0.22))
		}
	}
}

// --- Scene Assembly & GLB Export ---

func mrclBuild(opts mrclOptions) (*scenemodel.Built, mrclReport, error) {
	mats := &mrclMats{
		earth:    &mrclSubmesh{},
		stone:    &mrclSubmesh{},
		trim:     &mrclSubmesh{},
		concrete: &mrclSubmesh{},
		wood:     &mrclSubmesh{},
		metal:    &mrclSubmesh{},
		iron:     &mrclSubmesh{},
		brick:    &mrclSubmesh{},
		glow:     &mrclSubmesh{},
		interior: &mrclSubmesh{},
		moss:     &mrclSubmesh{},
		harvest:  &mrclSubmesh{},
	}
	rng := mrclNewRNG(opts.Seed)

	switch opts.Style {
	case mrclStyleStorm:
		mrclBuildStorm(opts, rng, mats)
	case mrclStyleVault:
		mrclBuildVault(opts, rng, mats)
	default:
		mrclBuildMound(opts, rng, mats)
	}

	defW, defD, defH := mrclStyleDefaults(opts.Style)
	scaleX := opts.Width / defW
	scaleY := opts.Height / defH
	scaleZ := opts.Depth / defD

	allSubs := []*mrclSubmesh{
		mats.earth, mats.stone, mats.trim, mats.concrete,
		mats.wood, mats.metal, mats.iron, mats.brick,
		mats.glow, mats.interior, mats.moss, mats.harvest,
	}

	// Ground cleanly on y = 0 and apply target dimension scaling (with inverse-transpose normal transform).
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shiftY := -minY
		invSX := 1.0 / scaleX
		invSY := 1.0 / scaleY
		invSZ := 1.0 / scaleZ
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].X = float32(float64(sub.positions[i].X) * scaleX)
				sub.positions[i].Y = float32((float64(sub.positions[i].Y) + shiftY) * scaleY)
				sub.positions[i].Z = float32(float64(sub.positions[i].Z) * scaleZ)

				nx := float64(sub.normals[i].X) * invSX
				ny := float64(sub.normals[i].Y) * invSY
				nz := float64(sub.normals[i].Z) * invSZ
				n := mrclNormalize(mrclVec3{nx, ny, nz})
				sub.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
			}
		}
	}

	// Style-tuned PBR materials
	earthHex := "#475e33"
	stoneHex := "#7f7b72"
	trimHex := "#6b7061"
	if opts.Style == mrclStyleVault {
		stoneHex = "#78776f"
		trimHex = "#8d8a7e"
	} else if opts.Style == mrclStyleStorm {
		earthHex = "#576b3b"
		stoneHex = "#7a7b75"
		trimHex = "#959288"
	}

	matDefs := []struct {
		sub *mrclSubmesh
		mat scenemodel.Material
	}{
		{mats.earth, mrclMakeMat("earth_mound", earthHex, 0.92, 0.0, 0)},
		{mats.stone, mrclMakeMat("stone_masonry", stoneHex, 0.86, 0.02, 0)},
		{mats.trim, mrclMakeMat("stone_trim", trimHex, 0.80, 0.03, 0)},
		{mats.concrete, mrclMakeMat("concrete_curb", "#96948c", 0.84, 0.02, 0)},
		{mats.wood, mrclMakeMat("oak_wood", "#5c3f29", 0.76, 0.02, 0)},
		{mats.metal, mrclMakeMat("bulkhead_steel", "#5c686b", 0.46, 0.74, 0)},
		{mats.iron, mrclMakeMat("forged_iron", "#2b2d30", 0.42, 0.86, 0)},
		{mats.brick, mrclMakeMat("clay_brick", "#944a34", 0.85, 0.02, 0)},
		{mats.glow, mrclMakeMat("lantern_glow", "#ffcf75", 0.16, 0.02, 2.0)},
		{mats.interior, mrclMakeMat("dark_interior", "#1a1613", 0.96, 0.0, 0)},
		{mats.moss, mrclMakeMat("foliage_moss", "#395a2c", 0.88, 0.0, 0)},
		{mats.harvest, mrclMakeMat("harvest_accent", "#c96e2c", 0.62, 0.04, 0)},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("root_cellar")
	if err := root.AddChild(node); err != nil {
		return nil, mrclReport{}, fmt.Errorf("gen mesh rootcellar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"root_cellar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "root_cellar",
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

	rep := mrclReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Lantern:   opts.Lantern,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrclCleanVec3(bMin),
		BoundsMax: mrclCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrclCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e5) / 1e5
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}

func mrclWriteGLB(outPath string, opts mrclOptions) (mrclReport, error) {
	built, rep, err := mrclBuild(opts)
	if err != nil {
		return mrclReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrclReport{}, fmt.Errorf("gen mesh rootcellar: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrclReport{}, fmt.Errorf("gen mesh rootcellar: mkdir: %w", err)
	}
	if err := mrclWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrclReport{}, fmt.Errorf("gen mesh rootcellar: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mrclWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshrootcellar-*.tmp")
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
