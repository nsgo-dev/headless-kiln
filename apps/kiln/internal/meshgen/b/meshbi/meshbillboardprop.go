package meshbi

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mblbpStyleHighway = "highway"
	mblbpStyleRooftop = "rooftop"
	mblbpStyleCyber   = "cyber"

	mblbpMatGalvanized = "galvanized"
	mblbpMatPainted    = "painted"
	mblbpMatWeathered  = "weathered"
	mblbpMatDarkSteel  = "darksteel"

	mblbpDefaultStyle  = mblbpStyleHighway
	mblbpDefaultWidth  = 12.0
	mblbpDefaultDepth  = 1.8
	mblbpDefaultHeight = 11.0
	mblbpDefaultLit    = true
	mblbpDefaultSeed   = int64(1)
	mblbpMaxDim        = 100.0
)

var MeshbillboardpropCommand = &clikit.Command{
	Name:    "meshbillboardprop",
	Summary: "Generate procedural highway monopole, rooftop steel-truss, and cyberpunk neon curved LED advertising billboard GLBs",
	Define:  mblbpDefine,
}

type mblbpOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Material string
	Lit      bool
	Seed     int64
}

type mblbpReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Material  string     `json:"material"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mblbpResult struct {
	clikit.Result
	mblbpReport
}

func mblbpDefaultDimsForStyle(style string) (width, depth, height float64) {
	switch style {
	case mblbpStyleRooftop:
		return 8.0, 2.8, 6.5
	case mblbpStyleCyber:
		return 10.0, 2.2, 9.5
	default:
		return mblbpDefaultWidth, mblbpDefaultDepth, mblbpDefaultHeight
	}
}

func mblbpDefaultMaterialForStyle(style string) string {
	switch style {
	case mblbpStyleRooftop:
		return mblbpMatWeathered
	case mblbpStyleCyber:
		return mblbpMatDarkSteel
	default:
		return mblbpMatGalvanized
	}
}

func mblbpValidMaterial(mat string) bool {
	switch mat {
	case mblbpMatGalvanized, mblbpMatPainted, mblbpMatWeathered, mblbpMatDarkSteel:
		return true
	default:
		return false
	}
}

func mblbpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mblbpDefaultStyle, "billboard `style`: highway, rooftop, or cyber; kiln gen mesh billboard makes crossed foliage cards")
	fs.Float64Var(&width, "width", mblbpDefaultWidth, "display face `width` in meters (> 0, <= 100; defaults by style if omitted)")
	fs.Float64Var(&depth, "depth", mblbpDefaultDepth, "structural `depth` in meters (> 0, <= 100; defaults by style if omitted)")
	fs.Float64Var(&height, "height", mblbpDefaultHeight, "overall billboard `height` in meters (> 0, <= 100; defaults by style if omitted)")
	fs.StringVar(&material, "material", "", "structural steel `material` preset: galvanized, painted, weathered, or darksteel (empty uses style default)")
	fs.BoolVar(&lit, "lit", mblbpDefaultLit, "illuminate display face, floodlight lenses, and neon border strips")
	fs.Int64Var(&seed, "seed", mblbpDefaultSeed, "deterministic PRNG `seed` for structural and display variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh billboardprop takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh billboardprop needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mblbpStyleHighway, mblbpStyleRooftop, mblbpStyleCyber:
		default:
			return clikit.Usagef("-style must be highway, rooftop, or cyber, got %q", style)
		}

		var widthSet, depthSet, heightSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			}
		})

		defW, defD, defH := mblbpDefaultDimsForStyle(style)
		if !widthSet {
			width = defW
		}
		if !depthSet {
			depth = defD
		}
		if !heightSet {
			height = defH
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 || width > mblbpMaxDim {
			return clikit.Usagef("-width must be finite and in (0, %.0f], got %v", mblbpMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 || depth > mblbpMaxDim {
			return clikit.Usagef("-depth must be finite and in (0, %.0f], got %v", mblbpMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 || height > mblbpMaxDim {
			return clikit.Usagef("-height must be finite and in (0, %.0f], got %v", mblbpMaxDim, height)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mblbpDefaultMaterialForStyle(style)
		} else if !mblbpValidMaterial(material) {
			return clikit.Usagef("-material must be galvanized, painted, weathered, or darksteel, got %q", material)
		}

		opts := mblbpOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mblbpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblbpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbillboardprop"},
			mblbpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, lit=%t, width=%.2f, depth=%.2f, height=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Lit, rep.Width, rep.Depth, rep.Height,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Vector math & deterministic PRNG ---

type mblbpVec3 struct {
	x, y, z float64
}

func mblbpAdd(a, b mblbpVec3) mblbpVec3           { return mblbpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mblbpSub(a, b mblbpVec3) mblbpVec3           { return mblbpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mblbpScale(v mblbpVec3, s float64) mblbpVec3 { return mblbpVec3{v.x * s, v.y * s, v.z * s} }
func mblbpDot(a, b mblbpVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mblbpCross(a, b mblbpVec3) mblbpVec3 {
	return mblbpVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mblbpLen(v mblbpVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mblbpNorm(v mblbpVec3) mblbpVec3 {
	l := mblbpLen(v)
	if l < 1e-12 {
		return mblbpVec3{0, 1, 0}
	}
	return mblbpVec3{v.x / l, v.y / l, v.z / l}
}

func mblbpLerp(a, b mblbpVec3, t float64) mblbpVec3 {
	return mblbpVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mblbpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mblbpRNG struct {
	state uint64
}

func mblbpNewRNG(seed int64) *mblbpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xd1b54a32d192ed03
	}
	return &mblbpRNG{state: s}
}

func (r *mblbpRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mblbpRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mblbpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// --- Submesh & Geometry Primitives ---

type mblbpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mblbpSubmesh) addVert(p, n mblbpVec3, u, v float64) uint32 {
	nn := mblbpNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mblbpSubmesh) addTriIdx(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mblbpSubmesh) addQuadFlat(p0, p1, p2, p3 mblbpVec3, uScale, vScale float64) {
	n := mblbpNorm(mblbpCross(mblbpSub(p1, p0), mblbpSub(p3, p0)))
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, uScale, 0)
	i2 := s.addVert(p2, n, uScale, vScale)
	i3 := s.addVert(p3, n, 0, vScale)
	s.addTriIdx(i0, i1, i2)
	s.addTriIdx(i0, i2, i3)
}

func (s *mblbpSubmesh) addBox(c mblbpVec3, sx, sy, sz float64) {
	s.addOrientedBox(c, mblbpVec3{1, 0, 0}, mblbpVec3{0, 1, 0}, mblbpVec3{0, 0, 1}, sx, sy, sz)
}

func (s *mblbpSubmesh) addOrientedBox(c, ax, ay, az mblbpVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) mblbpVec3 {
		return mblbpAdd(c, mblbpAdd(mblbpScale(ax, lx), mblbpAdd(mblbpScale(ay, ly), mblbpScale(az, lz))))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	// +Z front
	s.addQuadFlat(p001, p101, p111, p011, sx, sy)
	// -Z back
	s.addQuadFlat(p100, p000, p010, p110, sx, sy)
	// +X right
	s.addQuadFlat(p101, p100, p110, p111, sz, sy)
	// -X left
	s.addQuadFlat(p000, p001, p011, p010, sz, sy)
	// +Y top
	s.addQuadFlat(p011, p111, p110, p010, sx, sz)
	// -Y bottom
	s.addQuadFlat(p000, p100, p101, p001, sx, sz)
}

// addBeam appends a rectangular structural strut from a to b with cross-section (w, t).
func (s *mblbpSubmesh) addBeam(a, b mblbpVec3, w, t float64) {
	delta := mblbpSub(b, a)
	length := mblbpLen(delta)
	if length < 1e-6 || w <= 1e-6 || t <= 1e-6 {
		return
	}
	ay := mblbpScale(delta, 1.0/length)
	ref := mblbpVec3{0, 0, 1}
	if math.Abs(mblbpDot(ay, ref)) > 0.92 {
		ref = mblbpVec3{1, 0, 0}
	}
	ax := mblbpNorm(mblbpCross(ay, ref))
	az := mblbpNorm(mblbpCross(ax, ay))
	mid := mblbpLerp(a, b, 0.5)
	s.addOrientedBox(mid, ax, ay, az, w, length, t)
}

// addCylinder appends a tapered cylinder/pipe from a (radius r0) to b (radius r1).
func (s *mblbpSubmesh) addCylinder(a, b mblbpVec3, r0, r1 float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 3
	}
	delta := mblbpSub(b, a)
	length := mblbpLen(delta)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	axis := mblbpScale(delta, 1.0/length)
	ref := mblbpVec3{1, 0, 0}
	if math.Abs(mblbpDot(axis, ref)) > 0.92 {
		ref = mblbpVec3{0, 0, 1}
	}
	uAxis := mblbpNorm(mblbpCross(axis, ref))
	vAxis := mblbpNorm(mblbpCross(axis, uAxis))

	slope := (r0 - r1) / length
	ringA := make([]mblbpVec3, segs+1)
	ringB := make([]mblbpVec3, segs+1)
	norms := make([]mblbpVec3, segs+1)

	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mblbpAdd(mblbpScale(uAxis, ca), mblbpScale(vAxis, sa))
		ringA[i] = mblbpAdd(a, mblbpScale(radial, r0))
		ringB[i] = mblbpAdd(b, mblbpScale(radial, r1))
		norms[i] = mblbpNorm(mblbpAdd(radial, mblbpScale(axis, slope)))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i0 := s.addVert(ringA[i], norms[i], u0, 0)
		i1 := s.addVert(ringA[i+1], norms[i+1], u1, 0)
		i2 := s.addVert(ringB[i+1], norms[i+1], u1, length)
		i3 := s.addVert(ringB[i], norms[i], u0, length)
		s.addTriIdx(i0, i1, i2)
		s.addTriIdx(i0, i2, i3)
	}

	if capA && r0 > 1e-6 {
		nA := mblbpScale(axis, -1)
		cIdx := s.addVert(a, nA, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			i0 := s.addVert(ringA[i], nA, 0, 0)
			i1 := s.addVert(ringA[i+1], nA, 1, 0)
			s.addTriIdx(cIdx, i1, i0)
		}
	}
	if capB && r1 > 1e-6 {
		nB := axis
		cIdx := s.addVert(b, nB, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			i0 := s.addVert(ringB[i], nB, 0, 0)
			i1 := s.addVert(ringB[i+1], nB, 1, 0)
			s.addTriIdx(cIdx, i0, i1)
		}
	}
}

// --- Material Submesh Rig ---

type mblbpRig struct {
	structure *mblbpSubmesh
	concrete  *mblbpSubmesh
	catwalk   *mblbpSubmesh
	frame     *mblbpSubmesh
	display   *mblbpSubmesh
	emissive  *mblbpSubmesh
}

func mblbpNewRig() *mblbpRig {
	return &mblbpRig{
		structure: &mblbpSubmesh{},
		concrete:  &mblbpSubmesh{},
		catwalk:   &mblbpSubmesh{},
		frame:     &mblbpSubmesh{},
		display:   &mblbpSubmesh{},
		emissive:  &mblbpSubmesh{},
	}
}

func (r *mblbpRig) allSubmeshes() []*mblbpSubmesh {
	return []*mblbpSubmesh{r.structure, r.concrete, r.catwalk, r.frame, r.display, r.emissive}
}

// --- Shared Architectural Builders ---

// mblbpAddCatwalkSegment builds a grated service catwalk along X from x0 to x1 at y, centered at z.
// railSide is +1 for railing on +Z edge, -1 for railing on -Z edge.
func mblbpAddCatwalkSegment(rig *mblbpRig, x0, x1, y, z, walkDepth, railHeight, railSide float64) {
	span := x1 - x0
	if span <= 0.1 {
		return
	}
	cx := 0.5 * (x0 + x1)
	deckThick := 0.045

	// Longitudinal front & rear deck stringer rails.
	rig.catwalk.addBox(mblbpVec3{cx, y, z + walkDepth*0.46}, span, deckThick, 0.05)
	rig.catwalk.addBox(mblbpVec3{cx, y, z - walkDepth*0.46}, span, deckThick, 0.05)

	// Transverse grating slats for crisp industrial silhouette.
	slatStep := mblbpClamp(span/28.0, 0.16, 0.34)
	nSlats := int(math.Floor(span / slatStep))
	if nSlats < 4 {
		nSlats = 4
	}
	for i := 0; i <= nSlats; i++ {
		sx := x0 + span*float64(i)/float64(nSlats)
		rig.catwalk.addBox(mblbpVec3{sx, y, z}, 0.035, 0.03, walkDepth*0.90)
	}

	// Safety railing on outer edge.
	railZ := z + railSide*(walkDepth*0.47)
	nPosts := int(math.Max(3, math.Round(span/1.6)+1))
	for i := 0; i < nPosts; i++ {
		px := x0 + span*float64(i)/float64(nPosts-1)
		rig.catwalk.addBox(mblbpVec3{px, y + railHeight*0.5, railZ}, 0.04, railHeight, 0.04)
	}
	// Top handrail, mid-rail, and toe kick-plate.
	rig.catwalk.addBox(mblbpVec3{cx, y + railHeight, railZ}, span+0.04, 0.045, 0.045)
	rig.catwalk.addBox(mblbpVec3{cx, y + railHeight*0.52, railZ}, span, 0.032, 0.032)
	rig.catwalk.addBox(mblbpVec3{cx, y + 0.08, railZ}, span, 0.12, 0.02)

	// End return rails.
	for _, ex := range []float64{x0, x1} {
		rig.catwalk.addBox(mblbpVec3{ex, y + railHeight, z}, 0.04, 0.045, walkDepth*0.92)
		rig.catwalk.addBox(mblbpVec3{ex, y + railHeight*0.52, z}, 0.032, 0.032, walkDepth*0.92)
	}
}

// mblbpAddAccessLadder builds a vertical steel ladder with rungs, standoffs, and optional safety cage hoops.
// facingDir is the outward normal direction of the ladder (+1 or -1 along Z, or along X when alongX=true).
func mblbpAddAccessLadder(rig *mblbpRig, x, y0, y1, z, ladderWidth, facingZ float64, withCage bool) {
	climbH := y1 - y0
	if climbH <= 0.4 {
		return
	}
	halfW := ladderWidth * 0.5
	railThick := 0.038
	midY := 0.5 * (y0 + y1)

	// Side rails.
	rig.structure.addBox(mblbpVec3{x - halfW, midY, z}, railThick, climbH, railThick)
	rig.structure.addBox(mblbpVec3{x + halfW, midY, z}, railThick, climbH, railThick)

	// Rungs every ~0.30m.
	nRungs := int(math.Max(3, math.Floor(climbH/0.30)))
	for i := 0; i <= nRungs; i++ {
		ry := y0 + 0.15 + (climbH-0.25)*float64(i)/float64(nRungs)
		rig.structure.addCylinder(
			mblbpVec3{x - halfW, ry, z},
			mblbpVec3{x + halfW, ry, z},
			0.014, 0.014, 6, false, false,
		)
	}

	// Wall standoff brackets.
	nBrackets := int(math.Max(2, math.Floor(climbH/1.8)+1))
	for i := 0; i < nBrackets; i++ {
		by := y0 + climbH*float64(i)/float64(nBrackets-1)
		rig.structure.addBox(mblbpVec3{x - halfW, by, z - facingZ*0.14}, 0.03, 0.04, 0.28)
		rig.structure.addBox(mblbpVec3{x + halfW, by, z - facingZ*0.14}, 0.03, 0.04, 0.28)
	}

	// Protective semicircular safety cage hoops on upper section.
	if withCage && climbH > 2.2 {
		cageY0 := y0 + climbH*0.28
		cageR := ladderWidth * 0.85
		nHoops := int(math.Max(3, math.Floor((y1-cageY0)/0.95)+1))
		hoopSegs := 6
		for h := 0; h < nHoops; h++ {
			hy := cageY0 + (y1-cageY0)*float64(h)/float64(nHoops-1)
			var prev mblbpVec3
			for s := 0; s <= hoopSegs; s++ {
				ang := math.Pi * float64(s) / float64(hoopSegs)
				px := x + math.Cos(ang)*cageR
				pz := z + facingZ*math.Sin(ang)*cageR
				cur := mblbpVec3{px, hy, pz}
				if s > 0 {
					rig.catwalk.addBeam(prev, cur, 0.025, 0.035)
				}
				prev = cur
			}
		}
		// Vertical cage straps.
		for _, frac := range []float64{0.2, 0.5, 0.8} {
			ang := math.Pi * frac
			sx := x + math.Cos(ang)*cageR
			sz := z + facingZ*math.Sin(ang)*cageR
			rig.catwalk.addBeam(mblbpVec3{sx, cageY0, sz}, mblbpVec3{sx, y1, sz}, 0.024, 0.024)
		}
	}
}

// mblbpAddFloodlightBoom builds an angled floodlight boom arm with yoke, ribbed lamp housing, and emissive lens.
// dirZ is +1 for front-facing boom (+Z), -1 for rear-facing boom (-Z).
// aimUp is +1 for bottom-mounted lights aiming up, -1 for top-mounted lights aiming down.
func mblbpAddFloodlightBoom(rig *mblbpRig, mountPt mblbpVec3, boomLen, dirZ, aimUp float64) {
	tip := mblbpVec3{
		x: mountPt.x,
		y: mountPt.y - aimUp*0.08,
		z: mountPt.z + dirZ*boomLen,
	}
	// Main tubular boom arm and diagonal stiffener brace.
	rig.catwalk.addCylinder(mountPt, tip, 0.032, 0.026, 8, true, true)
	braceBase := mblbpVec3{mountPt.x, mountPt.y - aimUp*0.26, mountPt.z}
	braceMid := mblbpLerp(mountPt, tip, 0.58)
	rig.catwalk.addBeam(braceBase, braceMid, 0.024, 0.024)

	// Aiming basis: lens faces back toward billboard (-dirZ) and up/down (+aimUp).
	az := mblbpNorm(mblbpVec3{0, aimUp * 0.58, -dirZ * 0.82})
	ax := mblbpVec3{1, 0, 0}
	ay := mblbpNorm(mblbpCross(az, ax))

	// U-yoke bracket and floodlight housing.
	headCenter := mblbpAdd(tip, mblbpVec3{0, aimUp * 0.10, 0})
	rig.catwalk.addBox(mblbpLerp(tip, headCenter, 0.5), 0.30, 0.12, 0.04)
	rig.catwalk.addOrientedBox(headCenter, ax, ay, az, 0.38, 0.24, 0.16)

	// Rear cooling fin ridges on the housing.
	backPt := mblbpAdd(headCenter, mblbpScale(az, -0.095))
	for _, ox := range []float64{-0.11, 0.0, 0.11} {
		rig.catwalk.addOrientedBox(mblbpAdd(backPt, mblbpScale(ax, ox)), ax, ay, az, 0.025, 0.20, 0.04)
	}

	// Emissive lamp lens face.
	lensCenter := mblbpAdd(headCenter, mblbpScale(az, 0.082))
	rig.emissive.addOrientedBox(lensCenter, ax, ay, az, 0.32, 0.18, 0.022)
}

// mblbpAddJunctionBox builds an industrial NEMA electrical junction box with door flange and conduit riser.
func mblbpAddJunctionBox(rig *mblbpRig, center mblbpVec3, w, h, d, conduitTopY float64) {
	// Main enclosure cabinet.
	rig.catwalk.addBox(center, w, h, d)
	// Hinged front door lip and latch handle.
	rig.frame.addBox(mblbpVec3{center.x, center.y, center.z + d*0.5 + 0.015}, w*0.92, h*0.90, 0.03)
	rig.structure.addBox(mblbpVec3{center.x + w*0.36, center.y, center.z + d*0.5 + 0.04}, 0.03, 0.11, 0.03)
	// Top rain hood overhang.
	rig.catwalk.addBox(mblbpVec3{center.x, center.y + h*0.5 + 0.02, center.z + 0.03}, w*1.06, 0.03, d*1.12)
	// Small status indicator LED on door.
	rig.emissive.addBox(mblbpVec3{center.x - w*0.28, center.y + h*0.24, center.z + d*0.5 + 0.035}, 0.045, 0.045, 0.02)

	// Vertical armored conduit pipe rising from top of junction box.
	if conduitTopY > center.y+h*0.5+0.2 {
		cX := center.x - w*0.18
		cZ := center.z
		rig.catwalk.addCylinder(
			mblbpVec3{cX, center.y + h*0.5, cZ},
			mblbpVec3{cX, conduitTopY, cZ},
			0.032, 0.032, 8, false, true,
		)
		// Second parallel conduit for data/lighting circuit.
		rig.catwalk.addCylinder(
			mblbpVec3{cX + 0.10, center.y + h*0.5, cZ},
			mblbpVec3{cX + 0.10, conduitTopY - 0.15, cZ},
			0.024, 0.024, 8, false, true,
		)
	}
}

// --- Style 1: Highway Single-Monopole Double-Sided Billboard ---

func mblbpBuildHighway(rig *mblbpRig, opts mblbpOptions, rng *mblbpRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Display panel height is ~36% of total height (clamped for realistic aspect ratio).
	panelH := mblbpClamp(H*0.36, 1.4, H*0.62)
	cabinetD := mblbpClamp(D*0.52, 0.45, 1.6)
	panelBottomY := H - panelH
	panelCenterY := panelBottomY + panelH*0.5
	if panelBottomY < 1.8 {
		panelBottomY = math.Max(0.8, H*0.35)
		panelH = H - panelBottomY
		panelCenterY = panelBottomY + panelH*0.5
	}

	// Concrete foundation pier with chamfered collar and steel base flange + anchor bolts.
	poleR := mblbpClamp(math.Min(W, H)*0.048, 0.22, 0.65)
	pierH := mblbpClamp(H*0.065, 0.35, 0.95)
	pierR := poleR * 2.1
	rig.concrete.addCylinder(mblbpVec3{0, 0, 0}, mblbpVec3{0, pierH, 0}, pierR, pierR*0.94, 8, true, true)
	rig.structure.addCylinder(mblbpVec3{0, pierH, 0}, mblbpVec3{0, pierH + 0.08, 0}, poleR*1.55, poleR*1.55, 12, true, true)

	// Ring of hex anchor bolts & stiffener gussets around monopole base.
	nBolts := 8
	for i := 0; i < nBolts; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(nBolts)
		bx := math.Cos(ang) * poleR * 1.32
		bz := math.Sin(ang) * poleR * 1.32
		rig.catwalk.addCylinder(mblbpVec3{bx, pierH + 0.08, bz}, mblbpVec3{bx, pierH + 0.17, bz}, 0.032, 0.032, 6, false, true)
		// Triangular-profile base stiffener fin.
		gx := math.Cos(ang) * poleR * 1.18
		gz := math.Sin(ang) * poleR * 1.18
		rig.structure.addBeam(mblbpVec3{gx, pierH + 0.08, gz}, mblbpVec3{math.Cos(ang) * poleR * 0.98, pierH + 0.55, math.Sin(ang) * poleR * 0.98}, 0.04, 0.16)
	}

	// Main tapered steel monopole column.
	headY := panelBottomY + 0.22
	rig.structure.addCylinder(mblbpVec3{0, pierH + 0.08, 0}, mblbpVec3{0, headY, 0}, poleR, poleR*0.86, 16, false, true)

	// Welded horizontal stiffener splice rings along monopole.
	for _, frac := range []float64{0.35, 0.68} {
		ry := pierH + (headY-pierH)*frac
		rr := poleR*(1.0-0.14*frac) + 0.045
		rig.catwalk.addCylinder(mblbpVec3{0, ry - 0.04, 0}, mblbpVec3{0, ry + 0.04, 0}, rr, rr, 16, true, true)
	}

	// Top T-head torque tube and horizontal saddle beams supporting the double-sided cabinet.
	torqueSpan := W * 0.88
	torqueR := poleR * 0.62
	rig.structure.addCylinder(
		mblbpVec3{-torqueSpan * 0.5, panelBottomY - torqueR*0.65, 0},
		mblbpVec3{torqueSpan * 0.5, panelBottomY - torqueR*0.65, 0},
		torqueR, torqueR, 12, true, true,
	)
	// Gusseted steel saddle collar connecting monopole to torque tube.
	rig.structure.addBox(mblbpVec3{0, panelBottomY - torqueR*0.85, 0}, poleR*2.4, torqueR*1.5, cabinetD*0.95)

	// Vertical I-beam ribs inside the double-sided billboard cabinet.
	nRibs := int(math.Max(4, math.Round(W/2.2)+1))
	for i := 0; i < nRibs; i++ {
		rx := -W*0.46 + (W*0.92)*float64(i)/float64(nRibs-1)
		rig.structure.addBox(mblbpVec3{rx, panelCenterY, 0}, 0.12, panelH*0.96, cabinetD*0.94)
	}

	// Double-sided billboard cabinet body + perimeter bevelled frame trim.
	frameTrim := mblbpClamp(math.Min(W, panelH)*0.055, 0.12, 0.28)
	rig.frame.addBox(mblbpVec3{0, panelCenterY, 0}, W, panelH, cabinetD*0.86)

	// Top, bottom, left, and right outer frame molding strips protruding slightly past display faces.
	bezelD := cabinetD + 0.08
	rig.frame.addBox(mblbpVec3{0, panelBottomY + panelH - frameTrim*0.5, 0}, W+0.08, frameTrim, bezelD)
	rig.frame.addBox(mblbpVec3{0, panelBottomY + frameTrim*0.5, 0}, W+0.08, frameTrim, bezelD)
	rig.frame.addBox(mblbpVec3{-W*0.5 + frameTrim*0.5, panelCenterY, 0}, frameTrim, panelH, bezelD)
	rig.frame.addBox(mblbpVec3{W*0.5 - frameTrim*0.5, panelCenterY, 0}, frameTrim, panelH, bezelD)

	// Corner structural reinforcement brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			rig.structure.addBox(
				mblbpVec3{sx * (W*0.5 - frameTrim*0.4), panelCenterY + sy*(panelH*0.5-frameTrim*0.4), 0},
				frameTrim*1.4, frameTrim*1.4, bezelD+0.04,
			)
		}
	}

	// Front (+Z) and rear (-Z) advertising display faces.
	dispW := W - frameTrim*2.05
	dispH := panelH - frameTrim*2.05
	for _, sideZ := range []float64{1, -1} {
		faceZ := sideZ * (cabinetD*0.43 + 0.025)
		rig.display.addBox(mblbpVec3{0, panelCenterY, faceZ}, dispW, dispH, 0.04)

		// Subtle horizontal vinyl panel seam trim strips for geometric surface interest.
		seamY := panelCenterY + rng.rangeF(-0.18, 0.18)*dispH
		rig.frame.addBox(mblbpVec3{0, seamY, faceZ + sideZ*0.022}, dispW, 0.022, 0.015)
	}

	// Dual service catwalks (front +Z and rear -Z) with cantilever brackets and safety railings.
	catwalkY := panelBottomY - 0.18
	walkDepth := mblbpClamp(D*0.44, 0.55, 0.95)
	railH := mblbpClamp(panelH*0.26, 0.85, 1.10)
	for _, sideZ := range []float64{1, -1} {
		walkCenterZ := sideZ * (cabinetD*0.5 + walkDepth*0.5 + 0.08)
		mblbpAddCatwalkSegment(rig, -W*0.48, W*0.48, catwalkY, walkCenterZ, walkDepth, railH, sideZ)

		// Cantilevered catwalk support brackets tying back into torque tube / cabinet bottom.
		nBrackets := int(math.Max(4, math.Round(W/2.4)+1))
		for i := 0; i < nBrackets; i++ {
			bx := -W*0.44 + (W*0.88)*float64(i)/float64(nBrackets-1)
			rig.structure.addBeam(
				mblbpVec3{bx, catwalkY - 0.04, sideZ * cabinetD * 0.4},
				mblbpVec3{bx, catwalkY - 0.04, sideZ * (cabinetD*0.5 + walkDepth + 0.04)},
				0.06, 0.08,
			)
			rig.structure.addBeam(
				mblbpVec3{bx, catwalkY - 0.48, sideZ * cabinetD * 0.35},
				mblbpVec3{bx, catwalkY - 0.04, sideZ * (cabinetD*0.5 + walkDepth*0.82)},
				0.05, 0.05,
			)
		}

		// Angled floodlight boom arms along each catwalk.
		nLights := int(math.Max(2, math.Round(W/2.6)))
		boomLen := mblbpClamp(panelH*0.32, 0.95, 1.75)
		for i := 0; i < nLights; i++ {
			lx := -W*0.40 + (W*0.80)*(float64(i)+0.5)/float64(nLights)
			mount := mblbpVec3{lx, catwalkY + 0.04, sideZ * (cabinetD*0.5 + walkDepth + 0.06)}
			mblbpAddFloodlightBoom(rig, mount, boomLen, sideZ, 1.0)
		}
	}

	// Access ladder with safety cage climbing the monopole column on the +X side (facing +Z).
	ladderStartY := mblbpClamp(H*0.18, 1.2, 2.2)
	ladderEndY := catwalkY + 0.05
	if ladderEndY-ladderStartY > 1.0 {
		mblbpAddAccessLadder(rig, poleR*0.25, ladderStartY, ladderEndY, poleR+0.20, 0.44, 1.0, true)
	}

	// Weatherproof electrical junction box mounted near monopole base + conduit rising to torque tube.
	jboxY := pierH + 1.15
	if jboxY > catwalkY-0.8 {
		jboxY = pierH + 0.55
	}
	mblbpAddJunctionBox(rig, mblbpVec3{-poleR - 0.24, jboxY, 0.0}, 0.42, 0.56, 0.26, panelBottomY-0.1)

	// Top aviation obstruction warning beacon on short mast.
	beaconBaseY := panelBottomY + panelH
	rig.structure.addCylinder(mblbpVec3{0, beaconBaseY, 0}, mblbpVec3{0, beaconBaseY + 0.45, 0}, 0.03, 0.025, 8, false, true)
	rig.emissive.addCylinder(mblbpVec3{0, beaconBaseY + 0.45, 0}, mblbpVec3{0, beaconBaseY + 0.62, 0}, 0.075, 0.055, 10, true, true)
}

// --- Style 2: Rooftop Steel-Truss Vintage Advertising Signboard ---

func mblbpBuildRooftop(rig *mblbpRig, opts mblbpOptions, rng *mblbpRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Rooftop isolation plinth pads and longitudinal steel I-beam skids.
	skidH := 0.22
	padH := 0.16
	frontZ := D * 0.32
	backZ := -D * 0.50

	nBays := int(math.Max(3, math.Round(W/2.2)+1))
	for i := 0; i < nBays; i++ {
		bx := -W*0.46 + (W*0.92)*float64(i)/float64(nBays-1)
		// Concrete mounting pads at front and rear.
		rig.concrete.addBox(mblbpVec3{bx, padH * 0.5, frontZ}, 0.44, padH, 0.44)
		rig.concrete.addBox(mblbpVec3{bx, padH * 0.5, backZ}, 0.44, padH, 0.44)
		// Cross tie channel beam connecting front and rear pads.
		rig.structure.addBox(mblbpVec3{bx, padH + skidH*0.5, 0.5 * (frontZ + backZ)}, 0.14, skidH, (frontZ-backZ)+0.28)
	}
	// Longitudinal front & rear base runner beams.
	rig.structure.addBox(mblbpVec3{0, padH + skidH*0.5, frontZ}, W*0.96, skidH, 0.16)
	rig.structure.addBox(mblbpVec3{0, padH + skidH*0.5, backZ}, W*0.96, skidH, 0.16)

	baseTopY := padH + skidH
	panelBottomY := mblbpClamp(baseTopY+H*0.18, baseTopY+0.6, H*0.42)
	panelH := H - panelBottomY - 0.35
	if panelH < 1.2 {
		panelH = math.Max(1.0, H-panelBottomY)
	}
	panelCenterY := panelBottomY + panelH*0.5
	panelTopY := panelBottomY + panelH

	// Rear A-frame steel truss bracing: vertical stanchions, diagonal rear rakers, horizontal struts, and X-bracing.
	trussZ := frontZ - 0.14
	for i := 0; i < nBays; i++ {
		bx := -W*0.46 + (W*0.92)*float64(i)/float64(nBays-1)
		// Vertical main upright column.
		rig.structure.addBeam(mblbpVec3{bx, baseTopY, trussZ}, mblbpVec3{bx, panelTopY - 0.10, trussZ}, 0.11, 0.11)
		// Angled rear A-frame raker strut from top of upright down to rear skid.
		rig.structure.addBeam(mblbpVec3{bx, panelTopY - 0.25, trussZ}, mblbpVec3{bx, baseTopY, backZ}, 0.10, 0.10)
		// Mid-height horizontal tie and knee diagonal bracing within each A-frame leg.
		midY := baseTopY + (panelTopY-baseTopY)*0.48
		rakerMidZ := trussZ + (backZ-trussZ)*0.52
		rig.structure.addBeam(mblbpVec3{bx, midY, trussZ}, mblbpVec3{bx, midY, rakerMidZ}, 0.075, 0.075)
		rig.structure.addBeam(mblbpVec3{bx, baseTopY + 0.1, trussZ}, mblbpVec3{bx, midY, rakerMidZ}, 0.065, 0.065)
		rig.structure.addBeam(mblbpVec3{bx, midY, trussZ}, mblbpVec3{bx, baseTopY + 0.1, backZ}, 0.065, 0.065)
		// Steel gusset plate at base of raker.
		rig.catwalk.addBox(mblbpVec3{bx, baseTopY + 0.14, backZ + 0.08}, 0.04, 0.28, 0.32)
	}

	// Longitudinal purlins and criss-cross X-bracing between adjacent bays.
	for i := 0; i < nBays-1; i++ {
		x0 := -W*0.46 + (W*0.92)*float64(i)/float64(nBays-1)
		x1 := -W*0.46 + (W*0.92)*float64(i+1)/float64(nBays-1)
		midY := baseTopY + (panelTopY-baseTopY)*0.50
		rakerMidZ := trussZ + (backZ-trussZ)*0.50

		// Horizontal purlins along vertical face.
		rig.structure.addBeam(mblbpVec3{x0, panelBottomY + 0.15, trussZ}, mblbpVec3{x1, panelBottomY + 0.15, trussZ}, 0.08, 0.08)
		rig.structure.addBeam(mblbpVec3{x0, panelTopY - 0.22, trussZ}, mblbpVec3{x1, panelTopY - 0.22, trussZ}, 0.08, 0.08)
		// Rear raker tie beam.
		rig.structure.addBeam(mblbpVec3{x0, midY, rakerMidZ}, mblbpVec3{x1, midY, rakerMidZ}, 0.07, 0.07)
		// X-bracing on the rear raker plane.
		rig.structure.addBeam(mblbpVec3{x0, baseTopY + 0.1, backZ}, mblbpVec3{x1, midY, rakerMidZ}, 0.05, 0.05)
		rig.structure.addBeam(mblbpVec3{x1, baseTopY + 0.1, backZ}, mblbpVec3{x0, midY, rakerMidZ}, 0.05, 0.05)
		rig.structure.addBeam(mblbpVec3{x0, midY, rakerMidZ}, mblbpVec3{x1, panelTopY - 0.25, trussZ}, 0.05, 0.05)
		rig.structure.addBeam(mblbpVec3{x1, midY, rakerMidZ}, mblbpVec3{x0, panelTopY - 0.25, trussZ}, 0.05, 0.05)
	}

	// Vintage signboard cabinet with stepped marquee trim and decorative crown pediment.
	signD := 0.26
	signZ := frontZ + 0.06
	frameTrim := mblbpClamp(math.Min(W, panelH)*0.065, 0.12, 0.26)
	rig.frame.addBox(mblbpVec3{0, panelCenterY, signZ}, W, panelH, signD)

	// Stepped outer marquee bezel molding.
	rig.frame.addBox(mblbpVec3{0, panelTopY - frameTrim*0.5, signZ + 0.04}, W+0.12, frameTrim, signD+0.10)
	rig.frame.addBox(mblbpVec3{0, panelBottomY + frameTrim*0.5, signZ + 0.04}, W+0.12, frameTrim, signD+0.10)
	rig.frame.addBox(mblbpVec3{-W*0.5 + frameTrim*0.5, panelCenterY, signZ + 0.04}, frameTrim, panelH, signD+0.10)
	rig.frame.addBox(mblbpVec3{W*0.5 - frameTrim*0.5, panelCenterY, signZ + 0.04}, frameTrim, panelH, signD+0.10)

	// Ornate vintage stepped crown crest at top center.
	crestW := W * rng.rangeF(0.36, 0.48)
	rig.frame.addBox(mblbpVec3{0, panelTopY + 0.14, signZ + 0.02}, crestW, 0.24, signD*0.85)
	rig.frame.addBox(mblbpVec3{0, panelTopY + 0.28, signZ + 0.02}, crestW*0.62, 0.12, signD*0.75)

	// Recessed vintage display face (+Z).
	dispW := W - frameTrim*2.1
	dispH := panelH - frameTrim*2.1
	rig.display.addBox(mblbpVec3{0, panelCenterY, signZ + signD*0.5 + 0.015}, dispW, dispH, 0.03)

	// Vintage perimeter neon border tubes on standoffs around front face.
	neonZ := signZ + signD*0.5 + 0.075
	neonW := dispW + 0.06
	neonH := dispH + 0.06
	neonR := 0.024
	rig.emissive.addCylinder(mblbpVec3{-neonW * 0.5, panelCenterY + neonH*0.5, neonZ}, mblbpVec3{neonW * 0.5, panelCenterY + neonH*0.5, neonZ}, neonR, neonR, 8, true, true)
	rig.emissive.addCylinder(mblbpVec3{-neonW * 0.5, panelCenterY - neonH*0.5, neonZ}, mblbpVec3{neonW * 0.5, panelCenterY - neonH*0.5, neonZ}, neonR, neonR, 8, true, true)
	rig.emissive.addCylinder(mblbpVec3{-neonW * 0.5, panelCenterY - neonH*0.5, neonZ}, mblbpVec3{-neonW * 0.5, panelCenterY + neonH*0.5, neonZ}, neonR, neonR, 8, true, true)
	rig.emissive.addCylinder(mblbpVec3{neonW * 0.5, panelCenterY - neonH*0.5, neonZ}, mblbpVec3{neonW * 0.5, panelCenterY + neonH*0.5, neonZ}, neonR, neonR, 8, true, true)

	// Overhead angled gooseneck/boom floodlights mounted along top edge aiming downward.
	nLights := int(math.Max(2, math.Round(W/2.1)))
	boomLen := mblbpClamp(panelH*0.28, 0.75, 1.35)
	for i := 0; i < nLights; i++ {
		lx := -W*0.40 + (W*0.80)*(float64(i)+0.5)/float64(nLights)
		mount := mblbpVec3{lx, panelTopY - 0.06, signZ + signD*0.5}
		mblbpAddFloodlightBoom(rig, mount, boomLen, 1.0, -1.0)
	}

	// Front service catwalk & safety railing along bottom of signboard.
	catwalkY := panelBottomY - 0.14
	walkDepth := mblbpClamp(D*0.28, 0.55, 0.85)
	walkCenterZ := signZ + signD*0.5 + walkDepth*0.5 + 0.06
	mblbpAddCatwalkSegment(rig, -W*0.48, W*0.48, catwalkY, walkCenterZ, walkDepth, 0.92, 1.0)

	// Support brackets under rooftop catwalk.
	for i := 0; i < nBays; i++ {
		bx := -W*0.46 + (W*0.92)*float64(i)/float64(nBays-1)
		rig.structure.addBeam(mblbpVec3{bx, catwalkY - 0.04, trussZ}, mblbpVec3{bx, catwalkY - 0.04, walkCenterZ + walkDepth*0.45}, 0.055, 0.07)
		rig.structure.addBeam(mblbpVec3{bx, math.Max(baseTopY, catwalkY-0.55), trussZ}, mblbpVec3{bx, catwalkY - 0.04, walkCenterZ + walkDepth*0.35}, 0.045, 0.045)
	}

	// Side access ladder climbing from rooftop skid up to catwalk.
	mblbpAddAccessLadder(rig, W*0.46, baseTopY, catwalkY+0.05, walkCenterZ+walkDepth*0.48, 0.42, 1.0, false)

	// Vintage neon transformer & electrical junction box mounted on left rear stanchion.
	mblbpAddJunctionBox(rig, mblbpVec3{-W*0.46 + 0.30, baseTopY + 0.85, trussZ - 0.24}, 0.46, 0.58, 0.28, panelTopY-0.15)
}

// --- Style 3: Cyberpunk Neon Curved LED Mega-Billboard ---

func mblbpBuildCyber(rig *mblbpRig, opts mblbpOptions, rng *mblbpRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Curved arc geometry parameters (gently concave toward +Z viewer).
	arcAngle := rng.rangeF(0.46, 0.58) // ~26..33 degrees total sweep
	halfArc := arcAngle * 0.5
	radius := (W * 0.5) / math.Sin(halfArc)
	// Center of curvature sits at (0, y, arcCenterZ) in front (+Z) so the screen wraps gently around viewer.
	sagitta := radius * (1.0 - math.Cos(halfArc))
	arcCenterZ := radius - sagitta*0.5

	arcPt := func(theta, radialOffset, y float64) mblbpVec3 {
		r := radius + radialOffset
		return mblbpVec3{
			x: r * math.Sin(theta),
			y: y,
			z: arcCenterZ - r*math.Cos(theta),
		}
	}
	arcBasis := func(theta float64) (ax, ay, az mblbpVec3) {
		// Tangent along +X, up along +Y, front normal facing viewer (+Z inward toward arc center).
		ax = mblbpVec3{math.Cos(theta), 0, math.Sin(theta)}
		ay = mblbpVec3{0, 1, 0}
		az = mblbpVec3{-math.Sin(theta), 0, math.Cos(theta)}
		return ax, ay, az
	}

	// Heavy armored concrete & darksteel plinth at Y=0.
	plinthH := mblbpClamp(H*0.075, 0.42, 0.90)
	pylonX := W * 0.34
	pylonBaseZ := -sagitta*0.45 - 0.15
	rig.concrete.addBox(mblbpVec3{0, plinthH * 0.5, pylonBaseZ}, W*0.82, plinthH, mblbpClamp(D*0.72, 0.9, 2.2))

	// Dual heavy structural steel pylons + diagonal cross-bracing between them.
	panelH := mblbpClamp(H*0.54, 1.8, H*0.68)
	panelBottomY := H - panelH - 0.25
	if panelBottomY < plinthH+1.2 {
		panelBottomY = plinthH + 1.2
		panelH = math.Max(1.4, H-panelBottomY-0.15)
	}
	panelCenterY := panelBottomY + panelH*0.5
	panelTopY := panelBottomY + panelH
	pylonW := mblbpClamp(W*0.055, 0.28, 0.65)
	pylonD := mblbpClamp(D*0.36, 0.35, 0.85)

	for _, sx := range []float64{-1, 1} {
		px := sx * pylonX
		rig.structure.addBox(mblbpVec3{px, plinthH + (panelTopY-plinthH)*0.5, pylonBaseZ}, pylonW, panelTopY-plinthH, pylonD)
		// Angled hydraulic/armor buttress fin at plinth base.
		rig.frame.addBeam(
			mblbpVec3{px + sx*pylonW*1.1, plinthH, pylonBaseZ},
			mblbpVec3{px + sx*pylonW*0.45, plinthH + 1.6, pylonBaseZ},
			0.18, pylonD*0.75,
		)
		// Top cyber antenna spire + warning beacon on each pylon.
		rig.structure.addCylinder(
			mblbpVec3{px, panelTopY, pylonBaseZ},
			mblbpVec3{px, panelTopY + 1.05, pylonBaseZ},
			0.04, 0.015, 8, false, true,
		)
		rig.emissive.addCylinder(
			mblbpVec3{px, panelTopY + 1.05, pylonBaseZ},
			mblbpVec3{px, panelTopY + 1.22, pylonBaseZ},
			0.06, 0.045, 8, true, true,
		)
	}

	// Cross-truss X-bracing between dual pylons beneath the curved mega-screen.
	rig.structure.addBeam(mblbpVec3{-pylonX, plinthH + 0.2, pylonBaseZ}, mblbpVec3{pylonX, panelBottomY - 0.1, pylonBaseZ}, 0.12, 0.12)
	rig.structure.addBeam(mblbpVec3{pylonX, plinthH + 0.2, pylonBaseZ}, mblbpVec3{-pylonX, panelBottomY - 0.1, pylonBaseZ}, 0.12, 0.12)
	rig.structure.addBeam(mblbpVec3{-pylonX, panelBottomY - 0.15, pylonBaseZ}, mblbpVec3{pylonX, panelBottomY - 0.15, pylonBaseZ}, 0.16, 0.18)

	// Segmented curved LED mega-billboard cabinet, modular LED panels, neon border strips, and rear cooling pods.
	segs := 10
	segArcW := (radius * arcAngle) / float64(segs)
	cabinetT := mblbpClamp(D*0.24, 0.28, 0.65)
	bezelH := mblbpClamp(panelH*0.075, 0.16, 0.34)
	screenH := panelH - bezelH*2.0

	for i := 0; i < segs; i++ {
		theta := -halfArc + arcAngle*(float64(i)+0.5)/float64(segs)
		ax, ay, az := arcBasis(theta)
		segW := segArcW * 1.015

		// Main curved dark housing segment.
		cabCenter := arcPt(theta, cabinetT*0.5, panelCenterY)
		rig.frame.addOrientedBox(cabCenter, ax, ay, az, segW, panelH, cabinetT)

		// Top and bottom overhanging armor bezel lips.
		topCenter := arcPt(theta, cabinetT*0.35-0.05, panelTopY-bezelH*0.45)
		botCenter := arcPt(theta, cabinetT*0.35-0.05, panelBottomY+bezelH*0.45)
		rig.frame.addOrientedBox(topCenter, ax, ay, az, segW+0.02, bezelH, cabinetT+0.12)
		rig.frame.addOrientedBox(botCenter, ax, ay, az, segW+0.02, bezelH, cabinetT+0.12)

		// Curved glowing LED screen module face (with thin mullion gap between modules).
		ledCenter := arcPt(theta, -0.025, panelCenterY)
		rig.display.addOrientedBox(ledCenter, ax, ay, az, segArcW*0.955, screenH*0.96, 0.04)

		// Continuous curved top and bottom neon border strips along front bezel.
		topNeon := arcPt(theta, -0.075, panelTopY-bezelH*0.52)
		botNeon := arcPt(theta, -0.075, panelBottomY+bezelH*0.52)
		rig.emissive.addOrientedBox(topNeon, ax, ay, az, segW, 0.075, 0.055)
		rig.emissive.addOrientedBox(botNeon, ax, ay, az, segW, 0.075, 0.055)

		// Rear cooling/ventilation louver pods on alternating segments.
		if i%2 == 0 {
			podCenter := arcPt(theta, cabinetT+0.10, panelCenterY)
			rig.catwalk.addOrientedBox(podCenter, ax, ay, az, segArcW*0.72, panelH*0.42, 0.18)
		}

		// Curved service catwalk segment following the lower arc in front of the screen.
		walkDepth := mblbpClamp(D*0.30, 0.55, 0.85)
		catwalkY := panelBottomY - 0.18
		walkCenter := arcPt(theta, -walkDepth*0.5-0.10, catwalkY)
		rig.catwalk.addOrientedBox(walkCenter, ax, ay, az, segW*0.98, 0.05, walkDepth)
		// Curved safety railing top & mid bars.
		railTop := arcPt(theta, -walkDepth-0.06, catwalkY+0.92)
		railMid := arcPt(theta, -walkDepth-0.06, catwalkY+0.48)
		rig.catwalk.addOrientedBox(railTop, ax, ay, az, segW, 0.04, 0.04)
		rig.catwalk.addOrientedBox(railMid, ax, ay, az, segW, 0.03, 0.03)
		// Vertical railing stanchion post at segment boundary.
		stanchion := arcPt(theta, -walkDepth-0.06, catwalkY+0.46)
		rig.catwalk.addOrientedBox(stanchion, ax, ay, az, 0.04, 0.92, 0.04)
	}

	// Vertical side neon edge tubes & armored cyber corner fins at left and right ends of arc.
	for _, endSign := range []float64{-1, 1} {
		theta := endSign * halfArc
		ax, ay, az := arcBasis(theta)
		// Side vertical neon light strip.
		sideNeon := arcPt(theta, -0.075, panelCenterY)
		rig.emissive.addOrientedBox(sideNeon, ax, ay, az, 0.08, panelH-bezelH*0.8, 0.06)
		// Projecting angular cyber corner fin.
		finCenter := mblbpAdd(arcPt(theta, cabinetT*0.2, panelCenterY), mblbpScale(ax, endSign*0.18))
		rig.structure.addOrientedBox(finCenter, ax, ay, az, 0.24, panelH*1.06, cabinetT*0.72)
	}

	// Angled cyber projector/floodlight boom arms along the curved upper and lower edge.
	nLights := 4
	for i := 0; i < nLights; i++ {
		theta := -halfArc*0.78 + (arcAngle*0.78)*(float64(i)+0.5)/float64(nLights)
		mount := arcPt(theta, -0.18, panelBottomY-0.14)
		mblbpAddFloodlightBoom(rig, mount, mblbpClamp(panelH*0.24, 0.85, 1.45), 1.0, 1.0)
	}

	// Side caged access ladder climbing the right pylon up to the catwalk level.
	mblbpAddAccessLadder(rig, pylonX+pylonW*0.5+0.12, plinthH+0.8, panelBottomY-0.12, pylonBaseZ+pylonD*0.5+0.18, 0.44, 1.0, true)

	// Armored high-voltage electrical junction box on left pylon base + conduit up into rear screen housing.
	mblbpAddJunctionBox(rig, mblbpVec3{-pylonX, plinthH + 0.95, pylonBaseZ + pylonD*0.5 + 0.18}, 0.56, 0.72, 0.32, panelBottomY+0.4)
}

// --- Material Presets ---

func mblbpBuildMaterials(opts mblbpOptions) (structure, concrete, catwalk, frame, display, emissive scenemodel.Material) {
	// Primary structural steel preset.
	switch opts.Material {
	case mblbpMatPainted:
		structure = scenemodel.Material{
			Name:      "billboard_steel_painted",
			BaseColor: math3d.Vec4{X: 0.20, Y: 0.26, Z: 0.33, W: 1.0},
			Roughness: 0.48,
			Metallic:  0.38,
		}
	case mblbpMatWeathered:
		structure = scenemodel.Material{
			Name:      "billboard_steel_weathered",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.23, Z: 0.17, W: 1.0},
			Roughness: 0.76,
			Metallic:  0.42,
		}
	case mblbpMatDarkSteel:
		structure = scenemodel.Material{
			Name:      "billboard_steel_darksteel",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.15, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.86,
		}
	default: // galvanized
		structure = scenemodel.Material{
			Name:      "billboard_steel_galvanized",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.78,
		}
	}

	concreteColor := math3d.Vec4{X: 0.52, Y: 0.51, Z: 0.49, W: 1.0}
	if opts.Style == mblbpStyleCyber {
		concreteColor = math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.28, W: 1.0}
	}
	concrete = scenemodel.Material{
		Name:      "billboard_concrete",
		BaseColor: concreteColor,
		Roughness: 0.88,
		Metallic:  0.02,
	}

	catwalk = scenemodel.Material{
		Name:      "billboard_catwalk_metal",
		BaseColor: math3d.Vec4{X: 0.34, Y: 0.37, Z: 0.40, W: 1.0},
		Roughness: 0.50,
		Metallic:  0.68,
	}

	switch opts.Style {
	case mblbpStyleRooftop:
		frame = scenemodel.Material{
			Name:      "billboard_frame_vintage",
			BaseColor: math3d.Vec4{X: 0.28, Y: 0.15, Z: 0.13, W: 1.0},
			Roughness: 0.58,
			Metallic:  0.26,
		}
	case mblbpStyleCyber:
		frame = scenemodel.Material{
			Name:      "billboard_frame_cyber",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.12, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.74,
		}
	default:
		frame = scenemodel.Material{
			Name:      "billboard_frame_highway",
			BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.52,
		}
	}

	// Display face & emissive lights/neon border strips.
	switch opts.Style {
	case mblbpStyleRooftop:
		display = scenemodel.Material{
			Name:      "billboard_display_rooftop",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.82, Z: 0.68, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.04,
		}
		emissive = scenemodel.Material{
			Name:      "billboard_neon_rooftop",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.12, Z: 0.10, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.10,
		}
		if opts.Lit {
			display.Emissive = math3d.Vec3{X: 0.28, Y: 0.24, Z: 0.18}
			emissive.BaseColor = math3d.Vec4{X: 1.0, Y: 0.38, Z: 0.16, W: 1.0}
			emissive.Emissive = math3d.Vec3{X: 2.2, Y: 0.72, Z: 0.28}
		}
	case mblbpStyleCyber:
		display = scenemodel.Material{
			Name:      "billboard_display_cyber_led",
			BaseColor: math3d.Vec4{X: 0.04, Y: 0.06, Z: 0.09, W: 1.0},
			Roughness: 0.16,
			Metallic:  0.12,
		}
		emissive = scenemodel.Material{
			Name:      "billboard_neon_cyber",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.16, Z: 0.20, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.10,
		}
		if opts.Lit {
			display.BaseColor = math3d.Vec4{X: 0.10, Y: 0.72, Z: 0.92, W: 1.0}
			display.Emissive = math3d.Vec3{X: 0.24, Y: 1.35, Z: 1.85}
			emissive.BaseColor = math3d.Vec4{X: 0.98, Y: 0.16, Z: 0.72, W: 1.0}
			emissive.Emissive = math3d.Vec3{X: 2.4, Y: 0.35, Z: 1.65}
		}
	default: // highway
		display = scenemodel.Material{
			Name:      "billboard_display_highway",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.90, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.02,
		}
		emissive = scenemodel.Material{
			Name:      "billboard_floodlight_lens",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.15,
		}
		if opts.Lit {
			display.Emissive = math3d.Vec3{X: 0.30, Y: 0.31, Z: 0.28}
			emissive.BaseColor = math3d.Vec4{X: 1.0, Y: 0.95, Z: 0.82, W: 1.0}
			emissive.Emissive = math3d.Vec3{X: 2.4, Y: 2.2, Z: 1.75}
		}
	}
	return
}

// --- Build & GLB Export ---

func mblbpBuild(opts mblbpOptions) (*scenemodel.Built, mblbpReport, error) {
	rng := mblbpNewRNG(opts.Seed)
	rig := mblbpNewRig()

	switch opts.Style {
	case mblbpStyleHighway:
		mblbpBuildHighway(rig, opts, rng)
	case mblbpStyleRooftop:
		mblbpBuildRooftop(rig, opts, rng)
	case mblbpStyleCyber:
		mblbpBuildCyber(rig, opts, rng)
	default:
		return nil, mblbpReport{}, fmt.Errorf("gen mesh billboardprop: unknown style %q", opts.Style)
	}

	// Ground cleanly so lowest foundation / pad rests at Y = 0.
	minY := math.Inf(1)
	for _, sm := range rig.allSubmeshes() {
		for _, p := range sm.positions {
			if y := float64(p.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(-minY)
		for _, sm := range rig.allSubmeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shiftY
			}
		}
	}

	structureMat, concreteMat, catwalkMat, frameMat, displayMat, emissiveMat := mblbpBuildMaterials(opts)
	type mblbpGroup struct {
		mesh *mblbpSubmesh
		mat  scenemodel.Material
	}
	groups := []mblbpGroup{
		{rig.structure, structureMat},
		{rig.concrete, concreteMat},
		{rig.catwalk, catwalkMat},
		{rig.frame, frameMat},
		{rig.display, displayMat},
		{rig.emissive, emissiveMat},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("billboard_prop")
	if err := root.AddChild(node); err != nil {
		return nil, mblbpReport{}, fmt.Errorf("gen mesh billboardprop: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"billboard_prop": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "billboard_prop",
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

	rep := mblbpReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Material:  opts.Material,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mblbpCleanVec3(bMin),
		BoundsMax: mblbpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mblbpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mblbpWriteGLB(outPath string, opts mblbpOptions) (mblbpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mblbpReport{}, errors.New("gen mesh billboardprop: output path is required")
	}
	built, rep, err := mblbpBuild(opts)
	if err != nil {
		return mblbpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mblbpReport{}, fmt.Errorf("gen mesh billboardprop: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mblbpReport{}, fmt.Errorf("gen mesh billboardprop: mkdir: %w", err)
	}
	if err := mblbpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mblbpReport{}, fmt.Errorf("gen mesh billboardprop: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mblbpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbillboardprop-*.tmp")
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
