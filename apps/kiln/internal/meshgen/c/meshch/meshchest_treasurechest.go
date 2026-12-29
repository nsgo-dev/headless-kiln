package meshch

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
	mtrchDefaultStyle = "pirate"
	mtrchDefaultOpen  = 0.7
	mtrchDefaultSeed  = int64(1)
	mtrchMinDim       = 0.3
	mtrchMaxDim       = 10.0
	mtrchMaxOpenDeg   = 95.0
)

// mtrchCommand builds the pirate-hoard, royal and boss styles of kiln gen mesh chest, the models kiln gen mesh treasurechest made before it was merged into chest.
var mtrchCommand = &clikit.Command{
	Name:   "meshchest",
	Define: mtrchDefine,
}

type mtrchOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type mtrchReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtrchResult struct {
	clikit.Result
	mtrchReport
}

func mtrchDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtrchDefaultStyle, "treasure chest `style`: pirate, royal, or boss")
	fs.Float64Var(&width, "width", 0, "chest body `width` in meters (0 uses style default; range 0.3..10.0)")
	fs.Float64Var(&depth, "depth", 0, "chest body `depth` in meters (0 uses style default; range 0.3..10.0)")
	fs.Float64Var(&height, "height", 0, "closed chest `height` in meters (0 uses style default; range 0.3..10.0)")
	fs.Float64Var(&open, "open", mtrchDefaultOpen, "hinged lid opening `ratio` (0.0 closed .. 1.0 wide open at 95 deg)")
	fs.BoolVar(&lit, "lit", true, "enable emissive glow on arcane gemstones and boss runes")
	fs.Int64Var(&seed, "seed", mtrchDefaultSeed, "deterministic PRNG `seed` for coin stacks, chalices, and gems")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chest takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chest needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mtrchValidStyle(styleNorm) {
			return clikit.Usagef("-style must be pirate, royal, or boss, got %q", style)
		}

		if err := mtrchValidateDim("-width", width); err != nil {
			return err
		}
		if err := mtrchValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mtrchValidateDim("-height", height); err != nil {
			return err
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mtrchOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mtrchWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrchResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshchest"},
			mtrchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtrchValidStyle(s string) bool {
	switch s {
	case "pirate", "royal", "boss":
		return true
	default:
		return false
	}
}

func mtrchValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || (v > 0 && (v < mtrchMinDim || v > mtrchMaxDim)) {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", name, mtrchMinDim, mtrchMaxDim, v)
	}
	return nil
}

func mtrchDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "royal":
		return 1.22, 0.76, 0.84
	case "boss":
		return 1.32, 0.82, 0.90
	default:
		return 1.15, 0.72, 0.78
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mtrchRNG struct {
	state uint64
}

func mtrchNewRNG(seed int64) *mtrchRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrchRNG{state: s}
}

func (r *mtrchRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrchRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtrchRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func (r *mtrchRNG) intN(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// -----------------------------------------------------------------------------
// Vector Math & Lid Hinge Transform
// -----------------------------------------------------------------------------

type mtrchVec3 struct {
	x, y, z float64
}

func mtrchV(x, y, z float64) mtrchVec3            { return mtrchVec3{x, y, z} }
func mtrchAdd(a, b mtrchVec3) mtrchVec3           { return mtrchVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mtrchSub(a, b mtrchVec3) mtrchVec3           { return mtrchVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mtrchScale(a mtrchVec3, s float64) mtrchVec3 { return mtrchVec3{a.x * s, a.y * s, a.z * s} }
func mtrchDot(a, b mtrchVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mtrchCross(a, b mtrchVec3) mtrchVec3 {
	return mtrchVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtrchNorm(v mtrchVec3) mtrchVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mtrchVec3{0, 1, 0}
	}
	return mtrchVec3{v.x / l, v.y / l, v.z / l}
}

func mtrchRotXYZ(v mtrchVec3, rx, ry, rz float64) mtrchVec3 {
	x, y, z := v.x, v.y, v.z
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
	return mtrchVec3{x, y, z}
}

func mtrchOrthoBasis(axis mtrchVec3) (u, v, n mtrchVec3) {
	n = mtrchNorm(axis)
	ref := mtrchVec3{0, 1, 0}
	if math.Abs(mtrchDot(n, ref)) > 0.92 {
		ref = mtrchVec3{1, 0, 0}
	}
	u = mtrchNorm(mtrchCross(ref, n))
	v = mtrchNorm(mtrchCross(n, u))
	return u, v, n
}

// mtrchHinge rotates lid geometry around the rear hinge line (y = pivotY, z = pivotZ).
type mtrchHinge struct {
	pivotY float64
	pivotZ float64
	cosA   float64
	sinA   float64
}

func mtrchNewHinge(pivotY, pivotZ, openRatio float64) mtrchHinge {
	// Negative X rotation lifts the +Z front edge upward and backward.
	theta := -openRatio * mtrchMaxOpenDeg * math.Pi / 180.0
	return mtrchHinge{
		pivotY: pivotY,
		pivotZ: pivotZ,
		cosA:   math.Cos(theta),
		sinA:   math.Sin(theta),
	}
}

func (h mtrchHinge) point(p mtrchVec3) mtrchVec3 {
	dy := p.y - h.pivotY
	dz := p.z - h.pivotZ
	return mtrchVec3{
		x: p.x,
		y: h.pivotY + dy*h.cosA - dz*h.sinA,
		z: h.pivotZ + dy*h.sinA + dz*h.cosA,
	}
}

func (h mtrchHinge) normal(n mtrchVec3) mtrchVec3 {
	return mtrchNorm(mtrchVec3{
		x: n.x,
		y: n.y*h.cosA - n.z*h.sinA,
		z: n.y*h.sinA + n.z*h.cosA,
	})
}

// -----------------------------------------------------------------------------
// Material Buckets & Submesh Builder
// -----------------------------------------------------------------------------

type mtrchSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtrchSubmesh) addVertex(p, n mtrchVec3, u, v float64) uint32 {
	nn := mtrchNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mtrchSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mtrchSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mtrchSubmesh) addFlatQuad(p0, p1, p2, p3 mtrchVec3) {
	e1 := mtrchSub(p1, p0)
	e2 := mtrchSub(p3, p0)
	n := mtrchNorm(mtrchCross(e1, e2))
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.addQuad(i0, i1, i2, i3)
}

func (s *mtrchSubmesh) addFlatTri(p0, p1, p2 mtrchVec3) {
	e1 := mtrchSub(p1, p0)
	e2 := mtrchSub(p2, p0)
	n := mtrchNorm(mtrchCross(e1, e2))
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 0.5, 1)
	s.addTri(i0, i1, i2)
}

func (s *mtrchSubmesh) applyHinge(startIdx int, h mtrchHinge) {
	for i := startIdx; i < len(s.positions); i++ {
		p := h.point(mtrchV(float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z)))
		n := h.normal(mtrchV(float64(s.normals[i].X), float64(s.normals[i].Y), float64(s.normals[i].Z)))
		s.positions[i] = math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)}
		s.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

type mtrchMats struct {
	wood       *mtrchSubmesh
	woodAccent *mtrchSubmesh
	metal      *mtrchSubmesh
	metalTrim  *mtrchSubmesh
	lining     *mtrchSubmesh
	gold       *mtrchSubmesh
	ruby       *mtrchSubmesh
	emerald    *mtrchSubmesh
	sapphire   *mtrchSubmesh
	arcane     *mtrchSubmesh
}

func mtrchNewMats() *mtrchMats {
	return &mtrchMats{
		wood:       &mtrchSubmesh{},
		woodAccent: &mtrchSubmesh{},
		metal:      &mtrchSubmesh{},
		metalTrim:  &mtrchSubmesh{},
		lining:     &mtrchSubmesh{},
		gold:       &mtrchSubmesh{},
		ruby:       &mtrchSubmesh{},
		emerald:    &mtrchSubmesh{},
		sapphire:   &mtrchSubmesh{},
		arcane:     &mtrchSubmesh{},
	}
}

func (m *mtrchMats) all() []*mtrchSubmesh {
	return []*mtrchSubmesh{
		m.wood, m.woodAccent, m.metal, m.metalTrim, m.lining,
		m.gold, m.ruby, m.emerald, m.sapphire, m.arcane,
	}
}

func (m *mtrchMats) markOffsets() [10]int {
	subs := m.all()
	var offs [10]int
	for i, s := range subs {
		offs[i] = len(s.positions)
	}
	return offs
}

func (m *mtrchMats) applyHingeFrom(offs [10]int, h mtrchHinge) {
	subs := m.all()
	for i, s := range subs {
		s.applyHinge(offs[i], h)
	}
}

func mtrchSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mtrchHexColor(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: mtrchSRGBToLinear(float64(r) / 255.0),
		Y: mtrchSRGBToLinear(float64(g) / 255.0),
		Z: mtrchSRGBToLinear(float64(b) / 255.0),
		W: 1.0,
	}
}

func mtrchHexEmissive(r, g, b uint8, strength float32) math3d.Vec3 {
	return math3d.Vec3{
		X: mtrchSRGBToLinear(float64(r)/255.0) * strength,
		Y: mtrchSRGBToLinear(float64(g)/255.0) * strength,
		Z: mtrchSRGBToLinear(float64(b)/255.0) * strength,
	}
}

// -----------------------------------------------------------------------------
// Build Pipeline
// -----------------------------------------------------------------------------

func mtrchBuild(opts mtrchOptions) (*scenemodel.Built, mtrchReport, error) {
	if !mtrchValidStyle(opts.Style) {
		return nil, mtrchReport{}, fmt.Errorf("gen mesh chest: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mtrchDefaultDims(opts.Style)
	w := opts.Width
	if w <= 0 {
		w = defW
	}
	d := opts.Depth
	if d <= 0 {
		d = defD
	}
	h := opts.Height
	if h <= 0 {
		h = defH
	}

	mats := mtrchNewMats()
	rng := mtrchNewRNG(opts.Seed)

	// Vertical layout of closed chest.
	baseBotY := h * 0.055
	bodyTopY := h * 0.58
	lidH := h - bodyTopY
	wallT := math.Min(w, d) * 0.065
	taper := 0.92 // Bottom footprint tapers to 92% of top rim.

	// 1. Feet / plinth base.
	mtrchBuildFeet(mats, opts.Style, w, d, baseBotY, taper)

	// 2. Tapered planked chest body + interior cavity.
	mtrchBuildBody(mats, opts.Style, w, d, baseBotY, bodyTopY, wallT, taper)

	// 3. Corner straps, perimeter bands, rivets, and style-specific body ornaments.
	mtrchBuildBodyHardware(mats, opts.Style, w, d, baseBotY, bodyTopY, taper)

	// 4. Forged side carrying rings on -X and +X faces.
	mtrchBuildSideRings(mats, opts.Style, w, d, baseBotY, bodyTopY, taper)

	// 5. Ornate front lockplate, keyhole, and style-specific lock centerpiece.
	mtrchBuildFrontLock(mats, opts.Style, w, d, baseBotY, bodyTopY, taper)

	// 6. Rear barrel hinges along z = -d/2, y = bodyTopY.
	mtrchBuildRearHinges(mats, opts.Style, w, d, baseBotY, bodyTopY, taper)

	// 7. Hinged lid (arched barrel-vaulted for pirate/royal, angular obsidian for boss).
	lidOffs := mats.markOffsets()
	mtrchBuildLid(mats, opts.Style, w, d, bodyTopY, lidH, wallT)
	hinge := mtrchNewHinge(bodyTopY, -d*0.5, opts.Open)
	mats.applyHingeFrom(lidOffs, hinge)

	// 8. Overflowing treasure hoard when lid is opened past 0.05.
	if opts.Open > 0.05 {
		mtrchBuildHoard(mats, opts.Style, w, d, baseBotY, bodyTopY, wallT, opts.Open, rng)
	}

	// Ground cleanly at y = 0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mtrchReport{}, errors.New("gen mesh chest: generated empty mesh")
	}
	for _, sub := range mats.all() {
		for i := range sub.positions {
			sub.positions[i].Y = float32(float64(sub.positions[i].Y) - minY)
		}
	}

	matDefs := mtrchMaterialDefs(mats, opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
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

	nodeName := "treasure_chest_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mtrchReport{}, fmt.Errorf("gen mesh chest: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mtrchReport{
		Style:     opts.Style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtrchCleanVec3(bMin),
		BoundsMax: mtrchCleanVec3(bMax),
	}
	return built, rep, nil
}

type mtrchMatDef struct {
	sub *mtrchSubmesh
	mat scenemodel.Material
}

func mtrchMaterialDefs(mats *mtrchMats, style string, lit bool) []mtrchMatDef {
	var woodMat, woodAccMat, metalMat, metalTrimMat, liningMat scenemodel.Material

	switch style {
	case "royal":
		woodMat = scenemodel.Material{
			Name:      "crimson_lacquered_mahogany",
			BaseColor: mtrchHexColor(0x63, 0x1c, 0x1b),
			Metallic:  0.0,
			Roughness: 0.34,
		}
		woodAccMat = scenemodel.Material{
			Name:      "polished_mahogany_trim",
			BaseColor: mtrchHexColor(0x45, 0x15, 0x16),
			Metallic:  0.0,
			Roughness: 0.42,
		}
		metalMat = scenemodel.Material{
			Name:      "gilded_brass_filigree",
			BaseColor: mtrchHexColor(0xd8, 0xaa, 0x42),
			Metallic:  0.94,
			Roughness: 0.24,
		}
		metalTrimMat = scenemodel.Material{
			Name:      "burnished_royal_gold",
			BaseColor: mtrchHexColor(0xf2, 0xc7, 0x52),
			Metallic:  0.96,
			Roughness: 0.18,
		}
		liningMat = scenemodel.Material{
			Name:      "crimson_velvet_lining",
			BaseColor: mtrchHexColor(0x7c, 0x10, 0x20),
			Metallic:  0.0,
			Roughness: 0.92,
		}
	case "boss":
		woodMat = scenemodel.Material{
			Name:      "carved_dark_obsidian",
			BaseColor: mtrchHexColor(0x16, 0x14, 0x20),
			Metallic:  0.16,
			Roughness: 0.24,
		}
		woodAccMat = scenemodel.Material{
			Name:      "engraved_basalt_trim",
			BaseColor: mtrchHexColor(0x25, 0x22, 0x33),
			Metallic:  0.12,
			Roughness: 0.38,
		}
		metalMat = scenemodel.Material{
			Name:      "spiked_dark_iron",
			BaseColor: mtrchHexColor(0x20, 0x23, 0x2c),
			Metallic:  0.88,
			Roughness: 0.36,
		}
		metalTrimMat = scenemodel.Material{
			Name:      "dungeon_gold_trim",
			BaseColor: mtrchHexColor(0xdc, 0xa8, 0x38),
			Metallic:  0.95,
			Roughness: 0.22,
		}
		liningMat = scenemodel.Material{
			Name:      "obsidian_chamber_lining",
			BaseColor: mtrchHexColor(0x11, 0x0f, 0x18),
			Metallic:  0.08,
			Roughness: 0.56,
		}
	default: // pirate
		woodMat = scenemodel.Material{
			Name:      "weathered_dark_oak",
			BaseColor: mtrchHexColor(0x4b, 0x31, 0x1d),
			Metallic:  0.0,
			Roughness: 0.82,
		}
		woodAccMat = scenemodel.Material{
			Name:      "aged_sea_oak_planks",
			BaseColor: mtrchHexColor(0x66, 0x45, 0x2a),
			Metallic:  0.0,
			Roughness: 0.86,
		}
		metalMat = scenemodel.Material{
			Name:      "riveted_black_iron",
			BaseColor: mtrchHexColor(0x24, 0x27, 0x2d),
			Metallic:  0.86,
			Roughness: 0.48,
		}
		metalTrimMat = scenemodel.Material{
			Name:      "tarnished_bronze_hardware",
			BaseColor: mtrchHexColor(0x8f, 0x6f, 0x3b),
			Metallic:  0.84,
			Roughness: 0.40,
		}
		liningMat = scenemodel.Material{
			Name:      "tarred_oak_interior",
			BaseColor: mtrchHexColor(0x2c, 0x1d, 0x12),
			Metallic:  0.0,
			Roughness: 0.90,
		}
	}

	var rubyEm, emeraldEm, sapphireEm, arcaneEm math3d.Vec3
	if lit {
		rubyEm = mtrchHexEmissive(0xff, 0x28, 0x48, 0.95)
		emeraldEm = mtrchHexEmissive(0x20, 0xeb, 0x76, 0.90)
		sapphireEm = mtrchHexEmissive(0x36, 0x86, 0xff, 0.95)
		arcaneEm = mtrchHexEmissive(0x3a, 0xe8, 0xff, 2.40)
	}

	return []mtrchMatDef{
		{sub: mats.wood, mat: woodMat},
		{sub: mats.woodAccent, mat: woodAccMat},
		{sub: mats.metal, mat: metalMat},
		{sub: mats.metalTrim, mat: metalTrimMat},
		{sub: mats.lining, mat: liningMat},
		{
			sub: mats.gold,
			mat: scenemodel.Material{
				Name:      "treasure_gold",
				BaseColor: mtrchHexColor(0xf4, 0xc6, 0x44),
				Metallic:  0.97,
				Roughness: 0.17,
			},
		},
		{
			sub: mats.ruby,
			mat: scenemodel.Material{
				Name:      "faceted_ruby",
				BaseColor: mtrchHexColor(0xd9, 0x1c, 0x38),
				Metallic:  0.05,
				Roughness: 0.10,
				Emissive:  rubyEm,
			},
		},
		{
			sub: mats.emerald,
			mat: scenemodel.Material{
				Name:      "faceted_emerald",
				BaseColor: mtrchHexColor(0x18, 0xb8, 0x5c),
				Metallic:  0.05,
				Roughness: 0.10,
				Emissive:  emeraldEm,
			},
		},
		{
			sub: mats.sapphire,
			mat: scenemodel.Material{
				Name:      "faceted_sapphire",
				BaseColor: mtrchHexColor(0x24, 0x6e, 0xe8),
				Metallic:  0.05,
				Roughness: 0.10,
				Emissive:  sapphireEm,
			},
		},
		{
			sub: mats.arcane,
			mat: scenemodel.Material{
				Name:      "arcane_mana_crystal",
				BaseColor: mtrchHexColor(0x38, 0xe0, 0xff),
				Metallic:  0.08,
				Roughness: 0.12,
				Emissive:  arcaneEm,
			},
		},
	}
}

// -----------------------------------------------------------------------------
// Chest Base / Feet
// -----------------------------------------------------------------------------

func mtrchBuildFeet(mats *mtrchMats, style string, w, d, baseBotY, taper float64) {
	bw := w * taper
	bd := d * taper

	switch style {
	case "royal":
		// Molded mahogany plinth skirt + 4 stepped gilded brass bracket feet.
		mtrchAddBox(mats.woodAccent, 0, baseBotY*0.72, 0, bw*0.96, baseBotY*0.56, bd*0.96)
		footW := bw * 0.14
		footD := bd * 0.18
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fx := sx * (bw*0.5 - footW*0.42)
				fz := sz * (bd*0.5 - footD*0.42)
				mtrchAddTaperedBox(mats.metal, fx, 0, fz, footW*1.12, footD*1.12, footW*0.92, footD*0.92, baseBotY*0.45)
				mtrchAddTaperedBox(mats.metalTrim, fx, baseBotY*0.45, fz, footW*0.96, footD*0.96, footW*1.06, footD*1.06, baseBotY*0.65)
			}
		}
	case "boss":
		// Heavy obsidian base plinth + 4 armored corner claw pedestals.
		mtrchAddTaperedBox(mats.woodAccent, 0, 0, 0, bw*1.03, bd*1.03, bw*0.98, bd*0.98, baseBotY*0.85)
		footW := bw * 0.16
		footD := bd * 0.20
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fx := sx * (bw*0.5 - footW*0.35)
				fz := sz * (bd*0.5 - footD*0.35)
				mtrchAddBox(mats.metal, fx, baseBotY*0.55, fz, footW, baseBotY*1.1, footD)
				// Outward iron claw toe at each corner.
				toeDir := mtrchNorm(mtrchV(sx*0.85, -0.18, sz*0.85))
				toeBase := mtrchV(fx+sx*footW*0.35, baseBotY*0.42, fz+sz*footD*0.35)
				toeTip := mtrchAdd(toeBase, mtrchScale(toeDir, math.Min(w, d)*0.095))
				mtrchAddCone(mats.metal, toeBase, toeTip, baseBotY*0.44, 5)
			}
		}
	default: // pirate
		// Two stout oak sea-chest skid runners + iron corner shoes.
		skidW := bw * 0.14
		for _, sx := range []float64{-1, 1} {
			rx := sx * (bw*0.5 - skidW*0.65)
			mtrchAddBox(mats.woodAccent, rx, baseBotY*0.5, 0, skidW, baseBotY, bd*1.02)
			for _, sz := range []float64{-1, 1} {
				mtrchAddBox(mats.metal, rx, baseBotY*0.48, sz*bd*0.48, skidW*1.08, baseBotY*0.96, bd*0.10)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Tapered Planked Body & Hollow Interior Cavity
// -----------------------------------------------------------------------------

func mtrchBuildBody(mats *mtrchMats, style string, w, d, baseBotY, bodyTopY, wallT, taper float64) {
	bodyH := bodyTopY - baseBotY
	bw := w * taper
	bd := d * taper

	// Outer tapered shell (4 side walls + bottom face) built as watertight hollow box.
	// Outer vertices:
	// Bottom: (-bw/2..+bw/2, baseBotY, -bd/2..+bd/2)
	// Top:    (-w/2..+w/2,   bodyTopY, -d/2..+d/2)
	// Inner cavity vertices:
	inFloorY := baseBotY + wallT*1.15
	inBotW := math.Max(bw-wallT*2.2, w*0.35)
	inBotD := math.Max(bd-wallT*2.2, d*0.35)
	inTopW := math.Max(w-wallT*2.0, w*0.40)
	inTopD := math.Max(d-wallT*2.0, d*0.40)

	// Bottom underside.
	mats.wood.addFlatQuad(
		mtrchV(-bw*0.5, baseBotY, -bd*0.5),
		mtrchV(bw*0.5, baseBotY, -bd*0.5),
		mtrchV(bw*0.5, baseBotY, bd*0.5),
		mtrchV(-bw*0.5, baseBotY, bd*0.5),
	)

	// Outer 4 tapered walls (built from individual horizontal planks for crisp relief).
	planks := 4
	if style == "boss" {
		planks = 3
	}
	for i := 0; i < planks; i++ {
		t0 := float64(i) / float64(planks)
		t1 := float64(i+1) / float64(planks)
		y0 := baseBotY + bodyH*t0
		y1 := baseBotY + bodyH*t1
		w0 := bw + (w-bw)*t0
		w1 := bw + (w-bw)*t1
		d0 := bd + (d-bd)*t0
		d1 := bd + (d-bd)*t1

		sub := mats.wood
		if i%2 == 1 {
			sub = mats.woodAccent
		}

		// Slight outward plank proudness on middle planks for pirate/royal wood texture.
		proud := 0.0
		if style != "boss" && i%2 == 1 {
			proud = wallT * 0.06
			// The proud plank's lower and upper edges, back to the planks or rim beside it.
			mtrchAddLedge(sub, y0, w0*0.5, d0*0.5, proud, false)
			mtrchAddLedge(sub, y1, w1*0.5, d1*0.5, proud, true)
		}
		hw0, hw1 := w0*0.5+proud, w1*0.5+proud
		hd0, hd1 := d0*0.5+proud, d1*0.5+proud

		// Front (+Z)
		sub.addFlatQuad(
			mtrchV(-hw0, y0, hd0),
			mtrchV(hw0, y0, hd0),
			mtrchV(hw1, y1, hd1),
			mtrchV(-hw1, y1, hd1),
		)
		// Back (-Z)
		sub.addFlatQuad(
			mtrchV(hw0, y0, -hd0),
			mtrchV(-hw0, y0, -hd0),
			mtrchV(-hw1, y1, -hd1),
			mtrchV(hw1, y1, -hd1),
		)
		// Right (+X)
		sub.addFlatQuad(
			mtrchV(hw0, y0, hd0),
			mtrchV(hw0, y0, -hd0),
			mtrchV(hw1, y1, -hd1),
			mtrchV(hw1, y1, hd1),
		)
		// Left (-X)
		sub.addFlatQuad(
			mtrchV(-hw0, y0, -hd0),
			mtrchV(-hw0, y0, hd0),
			mtrchV(-hw1, y1, hd1),
			mtrchV(-hw1, y1, -hd1),
		)
	}

	// Top rim lip connecting outer rim to inner cavity rim.
	rimMat := mats.woodAccent
	if style == "royal" || style == "boss" {
		rimMat = mats.metalTrim
	}
	ow, od := w*0.5, d*0.5
	iw, id := inTopW*0.5, inTopD*0.5
	// Front rim strip
	rimMat.addFlatQuad(
		mtrchV(-ow, bodyTopY, od),
		mtrchV(ow, bodyTopY, od),
		mtrchV(iw, bodyTopY, id),
		mtrchV(-iw, bodyTopY, id),
	)
	// Back rim strip
	rimMat.addFlatQuad(
		mtrchV(ow, bodyTopY, -od),
		mtrchV(-ow, bodyTopY, -od),
		mtrchV(-iw, bodyTopY, -id),
		mtrchV(iw, bodyTopY, -id),
	)
	// Right rim strip
	rimMat.addFlatQuad(
		mtrchV(ow, bodyTopY, od),
		mtrchV(ow, bodyTopY, -od),
		mtrchV(iw, bodyTopY, -id),
		mtrchV(iw, bodyTopY, id),
	)
	// Left rim strip
	rimMat.addFlatQuad(
		mtrchV(-ow, bodyTopY, -od),
		mtrchV(-ow, bodyTopY, od),
		mtrchV(-iw, bodyTopY, id),
		mtrchV(-iw, bodyTopY, -id),
	)

	// Inner cavity floor & 4 inward-facing walls (lining material).
	ibw, ibd := inBotW*0.5, inBotD*0.5
	// Floor (+Y normal)
	mats.lining.addFlatQuad(
		mtrchV(-ibw, inFloorY, ibd),
		mtrchV(ibw, inFloorY, ibd),
		mtrchV(ibw, inFloorY, -ibd),
		mtrchV(-ibw, inFloorY, -ibd),
	)
	// Inner front wall (-Z normal)
	mats.lining.addFlatQuad(
		mtrchV(ibw, inFloorY, ibd),
		mtrchV(-ibw, inFloorY, ibd),
		mtrchV(-iw, bodyTopY, id),
		mtrchV(iw, bodyTopY, id),
	)
	// Inner back wall (+Z normal)
	mats.lining.addFlatQuad(
		mtrchV(-ibw, inFloorY, -ibd),
		mtrchV(ibw, inFloorY, -ibd),
		mtrchV(iw, bodyTopY, -id),
		mtrchV(-iw, bodyTopY, -id),
	)
	// Inner right wall (-X normal)
	mats.lining.addFlatQuad(
		mtrchV(ibw, inFloorY, -ibd),
		mtrchV(ibw, inFloorY, ibd),
		mtrchV(iw, bodyTopY, id),
		mtrchV(iw, bodyTopY, -id),
	)
	// Inner left wall (+X normal)
	mats.lining.addFlatQuad(
		mtrchV(-ibw, inFloorY, ibd),
		mtrchV(-ibw, inFloorY, -ibd),
		mtrchV(-iw, bodyTopY, -id),
		mtrchV(-iw, bodyTopY, id),
	)

	// Royal velvet cushioned inner rim bolster.
	if style == "royal" {
		bolR := wallT * 0.24
		mtrchAddCylinder(mats.lining, mtrchV(-iw+bolR, bodyTopY-bolR*0.6, id-bolR*0.6), mtrchV(iw-bolR, bodyTopY-bolR*0.6, id-bolR*0.6), bolR, 8, true)
		mtrchAddCylinder(mats.lining, mtrchV(-iw+bolR, bodyTopY-bolR*0.6, -id+bolR*0.6), mtrchV(iw-bolR, bodyTopY-bolR*0.6, -id+bolR*0.6), bolR, 8, true)
		mtrchAddCylinder(mats.lining, mtrchV(-iw+bolR*0.6, bodyTopY-bolR*0.6, -id+bolR), mtrchV(-iw+bolR*0.6, bodyTopY-bolR*0.6, id-bolR), bolR, 8, true)
		mtrchAddCylinder(mats.lining, mtrchV(iw-bolR*0.6, bodyTopY-bolR*0.6, -id+bolR), mtrchV(iw-bolR*0.6, bodyTopY-bolR*0.6, id-bolR), bolR, 8, true)
	}
}

// mtrchAddLedge adds the flat ring at height y between the rectangle of half-extents hw, hd and the one proud farther out, facing up or down.
func mtrchAddLedge(sub *mtrchSubmesh, y, hw, hd, proud float64, up bool) {
	ow, od := hw+proud, hd+proud
	inner := []mtrchVec3{mtrchV(-hw, y, hd), mtrchV(hw, y, hd), mtrchV(hw, y, -hd), mtrchV(-hw, y, -hd)}
	outer := []mtrchVec3{mtrchV(-ow, y, od), mtrchV(ow, y, od), mtrchV(ow, y, -od), mtrchV(-ow, y, -od)}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		if up {
			sub.addFlatQuad(outer[i], outer[j], inner[j], inner[i])
		} else {
			sub.addFlatQuad(outer[j], outer[i], inner[i], inner[j])
		}
	}
}

// -----------------------------------------------------------------------------
// Corner Metal Straps, Bands, Rivets & Style Ornaments
// -----------------------------------------------------------------------------

func mtrchBuildBodyHardware(mats *mtrchMats, style string, w, d, baseBotY, bodyTopY, taper float64) {
	bodyH := bodyTopY - baseBotY
	bw := w * taper
	bd := d * taper
	strapT := math.Min(w, d) * 0.022
	strapW := math.Min(w, d) * 0.085
	rivetR := strapT * 0.72

	// Helper to interpolate body half-width & half-depth at height fraction t in [0,1].
	halfAt := func(t float64) (hw, hd, y float64) {
		return (bw + (w-bw)*t) * 0.5, (bd + (d-bd)*t) * 0.5, baseBotY + bodyH*t
	}

	// Lower and upper perimeter metal bands.
	for _, bandFrac := range []float64{0.08, 0.92} {
		hw, hd, y := halfAt(bandFrac)
		bh := bodyH * 0.13
		if style == "pirate" {
			// A little short of the rim and the underside, so the bands do not lie in one plane with them.
			bh = bodyH*0.16 - strapT*0.3
		}
		// Front & back horizontal bands
		mtrchAddBox(mats.metal, 0, y, hd+strapT*0.45, hw*2+strapT*1.6, bh, strapT)
		mtrchAddBox(mats.metal, 0, y, -(hd + strapT*0.45), hw*2+strapT*1.6, bh, strapT)
		// Left & right horizontal bands
		mtrchAddBox(mats.metal, hw+strapT*0.45, y, 0, strapT, bh, hd*2+strapT*1.6)
		mtrchAddBox(mats.metal, -(hw + strapT*0.45), y, 0, strapT, bh, hd*2+strapT*1.6)

		// Gold edge beading on royal & boss bands.
		if style == "royal" || style == "boss" {
			beadH := bh * 0.18
			for _, sy := range []float64{-1, 1} {
				by := y + sy*(bh*0.5+beadH*0.4)
				mtrchAddBox(mats.metalTrim, 0, by, hd+strapT*0.55, hw*2+strapT*1.8, beadH, strapT*0.9)
				mtrchAddBox(mats.metalTrim, 0, by, -(hd + strapT*0.55), hw*2+strapT*1.8, beadH, strapT*0.9)
				mtrchAddBox(mats.metalTrim, hw+strapT*0.55, by, 0, strapT*0.9, beadH, hd*2+strapT*1.8)
				mtrchAddBox(mats.metalTrim, -(hw + strapT*0.55), by, 0, strapT*0.9, beadH, hd*2+strapT*1.8)
			}
		}

		// Rivets along front and back horizontal bands.
		rivMat := mats.metal
		if style == "royal" || style == "boss" {
			rivMat = mats.metalTrim
		}
		rivCount := 6
		for i := 0; i < rivCount; i++ {
			rx := -hw*0.82 + (hw*1.64)*float64(i)/float64(rivCount-1)
			mtrchAddRivet(rivMat, mtrchV(rx, y, hd+strapT*0.95), mtrchV(0, 0, 1), rivetR)
			mtrchAddRivet(rivMat, mtrchV(rx, y, -(hd+strapT*0.95)), mtrchV(0, 0, -1), rivetR)
		}
		for i := 0; i < 4; i++ {
			rz := -hd*0.72 + (hd*1.44)*float64(i)/3.0
			mtrchAddRivet(rivMat, mtrchV(hw+strapT*0.95, y, rz), mtrchV(1, 0, 0), rivetR)
			mtrchAddRivet(rivMat, mtrchV(-(hw+strapT*0.95), y, rz), mtrchV(-1, 0, 0), rivetR)
		}
	}

	// Four vertical corner metal L-straps following the body taper.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mtrchV(sx*(bw*0.5+strapT*0.35), baseBotY, sz*(bd*0.5+strapT*0.35))
			p1 := mtrchV(sx*(w*0.5+strapT*0.35), bodyTopY, sz*(d*0.5+strapT*0.35))
			mtrchAddStrut(mats.metal, p0, p1, strapW*0.78, strapW*0.78)

			// Rivets up the vertical corner straps.
			rivMat := mats.metal
			if style == "royal" || style == "boss" {
				rivMat = mats.metalTrim
			}
			for _, f := range []float64{0.28, 0.50, 0.72} {
				hw, hd, y := halfAt(f)
				mtrchAddRivet(rivMat, mtrchV(sx*(hw-strapW*0.18), y, sz*(hd+strapT*0.95)), mtrchV(0, 0, sz), rivetR)
				mtrchAddRivet(rivMat, mtrchV(sx*(hw+strapT*0.95), y, sz*(hd-strapW*0.18)), mtrchV(sx, 0, 0), rivetR)
			}
		}
	}

	// Two vertical reinforcing rib straps on front & back walls.
	for _, sx := range []float64{-1, 1} {
		xFrac := 0.54
		if style == "boss" {
			xFrac = 0.58
		}
		for _, sz := range []float64{-1, 1} {
			p0 := mtrchV(sx*bw*0.5*xFrac, baseBotY, sz*(bd*0.5+strapT*0.45))
			p1 := mtrchV(sx*w*0.5*xFrac, bodyTopY, sz*(d*0.5+strapT*0.45))
			mtrchAddStrut(mats.metal, p0, p1, strapW*0.85, strapT*1.2)
		}
	}

	// Style-specific body ornaments.
	switch style {
	case "royal":
		// Ornate gilded brass filigree corner diamond plates & central medallions on sides.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				for _, f := range []float64{0.18, 0.82} {
					hw, hd, y := halfAt(f)
					// Front/back filigree corner fan
					mtrchAddDiamondPlate(mats.metalTrim, mtrchV(sx*(hw-strapW*0.55), y, sz*(hd+strapT*0.85)), mtrchV(0, 0, sz), strapW*0.85, strapW*0.75, strapT*0.65)
					// Side filigree corner fan
					mtrchAddDiamondPlate(mats.metalTrim, mtrchV(sx*(hw+strapT*0.85), y, sz*(hd-strapW*0.55)), mtrchV(sx, 0, 0), strapW*0.75, strapW*0.75, strapT*0.65)
				}
			}
		}
	case "boss":
		// Spiked iron corner claws at upper body corners.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				base := mtrchV(sx*(w*0.5+strapT*0.5), bodyTopY-bodyH*0.14, sz*(d*0.5+strapT*0.5))
				tip := mtrchAdd(base, mtrchV(sx*strapW*1.15, bodyH*0.10, sz*strapW*1.15))
				mtrchAddCone(mats.metal, base, tip, strapW*0.36, 5)
			}
		}
		// Glowing arcane rune strips inlaid into front, back, left, and right body panels.
		runeThick := strapT * 0.72
		hwMid, hdMid, yMid := halfAt(0.50)
		// Front flanking arcane rune bars (left and right of lockplate)
		for _, sx := range []float64{-1, 1} {
			rx := sx * hwMid * 0.56
			mtrchAddBox(mats.arcane, rx, yMid, hdMid+runeThick*0.45, hwMid*0.24, bodyH*0.055, runeThick)
			mtrchAddBox(mats.arcane, rx, yMid, hdMid+runeThick*0.45, bodyH*0.055, bodyH*0.44, runeThick)
			// Back runes
			mtrchAddBox(mats.arcane, rx, yMid, -(hdMid + runeThick*0.45), hwMid*0.28, bodyH*0.055, runeThick)
			mtrchAddBox(mats.arcane, rx, yMid, -(hdMid + runeThick*0.45), bodyH*0.055, bodyH*0.44, runeThick)
		}
		// Side glowing rune chevrons
		for _, sx := range []float64{-1, 1} {
			mtrchAddBox(mats.arcane, sx*(hwMid+runeThick*0.45), yMid, 0, runeThick, bodyH*0.055, hdMid*1.15)
			mtrchAddBox(mats.arcane, sx*(hwMid+runeThick*0.45), yMid, 0, runeThick, bodyH*0.42, bodyH*0.055)
		}
	}
}

// -----------------------------------------------------------------------------
// Forged Side Carrying Rings
// -----------------------------------------------------------------------------

func mtrchBuildSideRings(mats *mtrchMats, style string, w, d, baseBotY, bodyTopY, taper float64) {
	bodyH := bodyTopY - baseBotY
	y := baseBotY + bodyH*0.54
	hw := (w*taper + (w-w*taper)*0.54) * 0.5
	ringR := math.Min(bodyH, d) * 0.16
	tubeR := ringR * 0.17
	plateT := tubeR * 1.1

	ringMat := mats.metal
	plateMat := mats.metal
	if style == "royal" || style == "boss" {
		ringMat = mats.metalTrim
	}

	for _, sx := range []float64{-1, 1} {
		// Mounting backplate
		px := sx * (hw + plateT*0.55)
		mtrchAddBox(plateMat, px, y+ringR*0.35, 0, plateT, ringR*1.15, ringR*1.35)
		// Staple eye loop
		stapleX := sx * (hw + plateT + tubeR*1.05)
		mtrchAddCylinder(plateMat, mtrchV(stapleX, y+ringR*0.42, -tubeR*1.6), mtrchV(stapleX, y+ringR*0.42, tubeR*1.6), tubeR*0.85, 8, true)
		// Hanging forged carrying ring tilted slightly outward from wall
		ringCenter := mtrchV(sx*(hw+plateT+ringR*0.36), y-ringR*0.35, 0)
		ringAxis := mtrchNorm(mtrchV(sx*0.92, 0.39, 0))
		mtrchAddTorus(ringMat, ringCenter, ringAxis, ringR, tubeR, 18, 8)
	}
}

// -----------------------------------------------------------------------------
// Ornate Front Lockplate & Keyhole Clasp
// -----------------------------------------------------------------------------

func mtrchBuildFrontLock(mats *mtrchMats, style string, w, d, baseBotY, bodyTopY, taper float64) {
	bodyH := bodyTopY - baseBotY
	lockY := bodyTopY - bodyH*0.24
	t := (lockY - baseBotY) / bodyH
	hd := (d*taper + (d-d*taper)*t) * 0.5
	plateW := w * 0.17
	plateH := bodyH * 0.42
	plateT := math.Min(w, d) * 0.026

	plateMat := mats.metal
	trimMat := mats.metalTrim
	if style == "royal" {
		plateMat = mats.metal
		trimMat = mats.metalTrim
	}

	// Main lockplate escutcheon + lower tapered point.
	zFace := hd + plateT*0.55
	mtrchAddBox(plateMat, 0, lockY+plateH*0.08, zFace, plateW, plateH*0.72, plateT)
	mtrchAddTaperedBox(plateMat, 0, lockY-plateH*0.52, zFace, plateW*0.32, plateT*0.95, plateW, plateT, plateH*0.26)
	// Raised outer bezel frame.
	mtrchAddBox(trimMat, 0, lockY+plateH*0.42, zFace+plateT*0.18, plateW*1.08, plateH*0.10, plateT*0.85)

	// Corner rivets on lockplate.
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			mtrchAddRivet(trimMat, mtrchV(sx*plateW*0.38, lockY+plateH*0.08+sy*plateH*0.26, zFace+plateT*0.52), mtrchV(0, 0, 1), plateT*0.42)
		}
	}

	// Dark recessed keyhole (circle + slot) on front face.
	khZ := zFace + plateT*0.52
	mtrchAddCylinder(mats.lining, mtrchV(0, lockY+plateH*0.12, khZ-plateT*0.1), mtrchV(0, lockY+plateH*0.12, khZ+plateT*0.18), plateW*0.095, 10, true)
	mtrchAddBox(mats.lining, 0, lockY-plateH*0.04, khZ+plateT*0.04, plateW*0.085, plateH*0.24, plateT*0.26)

	// Style-specific lock centerpiece.
	switch style {
	case "pirate":
		// Heavy forged iron padlock hanging from staple below keyhole.
		padW := plateW * 0.62
		padH := plateH * 0.44
		padD := plateT * 1.85
		padY := lockY - plateH*0.40
		padZ := zFace + plateT*1.25
		// Shackle torus
		mtrchAddTorus(mats.metal, mtrchV(0, padY+padH*0.55, padZ), mtrchV(0, 0, 1), padW*0.28, padW*0.085, 14, 7)
		// Thick iron padlock body
		mtrchAddBox(mats.metal, 0, padY, padZ, padW, padH, padD)
		mtrchAddBox(mats.metalTrim, 0, padY, padZ+padD*0.52, padW*0.18, padH*0.42, padD*0.14)
	case "royal":
		// Ornate brass filigree diamond surround, its back deeper in the lockplate than the keyhole's, + central crimson ruby cabochon.
		mtrchAddDiamondPlate(mats.metalTrim, mtrchV(0, lockY+plateH*0.08, zFace+plateT*0.38), mtrchV(0, 0, 1), plateW*0.72, plateH*0.62, plateT*0.59)
		mtrchAddGem(mats.ruby, mtrchV(0, lockY+plateH*0.10, zFace+plateT*1.05), plateW*0.18, plateW*0.16, 0, 0, 0)
	case "boss":
		// Warded iron & gold crest with glowing arcane rune core + flanking spikes.
		mtrchAddDiamondPlate(mats.metalTrim, mtrchV(0, lockY+plateH*0.08, zFace+plateT*0.38), mtrchV(0, 0, 1), plateW*0.86, plateH*0.76, plateT*0.69)
		mtrchAddGem(mats.arcane, mtrchV(0, lockY+plateH*0.10, zFace+plateT*1.10), plateW*0.22, plateW*0.20, 0, 0, 0)
		for _, sx := range []float64{-1, 1} {
			sb := mtrchV(sx*plateW*0.48, lockY+plateH*0.10, zFace+plateT*0.4)
			st := mtrchV(sx*plateW*0.78, lockY+plateH*0.14, zFace+plateT*1.5)
			mtrchAddCone(mats.metal, sb, st, plateW*0.12, 5)
		}
	}
}

// -----------------------------------------------------------------------------
// Rear Barrel Hinges
// -----------------------------------------------------------------------------

func mtrchBuildRearHinges(mats *mtrchMats, style string, w, d, baseBotY, bodyTopY, taper float64) {
	bodyH := bodyTopY - baseBotY
	hingeR := math.Min(w, d) * 0.026
	hingeLen := w * 0.14
	zHinge := -d*0.5 - hingeR*0.65
	finialMat := mats.metalTrim
	if style == "pirate" {
		finialMat = mats.metal
	}

	positions := []float64{-w * 0.30, w * 0.30}
	if style == "royal" || style == "boss" {
		positions = []float64{-w * 0.32, 0, w * 0.32}
	}

	for _, hx := range positions {
		// Cylindrical barrel
		mtrchAddCylinder(mats.metal, mtrchV(hx-hingeLen*0.5, bodyTopY, zHinge), mtrchV(hx+hingeLen*0.5, bodyTopY, zHinge), hingeR, 10, true)
		// End finials
		for _, sx := range []float64{-1, 1} {
			mtrchAddRivet(finialMat, mtrchV(hx+sx*hingeLen*0.5, bodyTopY, zHinge), mtrchV(sx, 0, 0), hingeR*1.05)
		}
		// Lower leaf strap bolted to back body wall
		mtrchAddBox(mats.metal, hx, bodyTopY-bodyH*0.18, -d*0.5-hingeR*0.22, hingeLen*0.72, bodyH*0.34, hingeR*0.7)
	}
}

// -----------------------------------------------------------------------------
// Arched Barrel-Vaulted / Angular Boss Hinged Lid
// -----------------------------------------------------------------------------

func mtrchBuildLid(mats *mtrchMats, style string, w, d, bodyTopY, lidH, wallT float64) {
	// The lid overhangs the body by a hair on every side, so the edges of the closed lid's rim lie beside those of the body's rim rather than on them, where the two would weld into one non-manifold surface.
	overhang := math.Min(w, d) * 0.004
	halfW := w*0.5 + overhang
	halfD := d*0.5 + overhang
	strapT := math.Min(w, d) * 0.022
	strapW := math.Min(w, d) * 0.085
	rivetR := strapT * 0.72

	// Profile function: returns (z, y) along arch for u in [0, 1] from back (-halfD) to front (+halfD).
	var segs int
	var profile func(u, rx, ry float64) (z, y float64)
	if style == "boss" {
		// Angular 5-facet chamfered dungeon boss roof profile.
		segs = 6
		pts := [][2]float64{
			{-1.00, 0.00},
			{-0.96, 0.42},
			{-0.62, 0.88},
			{0.00, 1.00},
			{0.62, 0.88},
			{0.96, 0.42},
			{1.00, 0.00},
		}
		profile = func(u, rx, ry float64) (z, y float64) {
			f := u * float64(len(pts)-1)
			i := int(math.Floor(f))
			if i >= len(pts)-1 {
				return pts[len(pts)-1][0] * rx, pts[len(pts)-1][1] * ry
			}
			t := f - float64(i)
			pz := pts[i][0]*(1-t) + pts[i+1][0]*t
			py := pts[i][1]*(1-t) + pts[i+1][1]*t
			return pz * rx, py * ry
		}
	} else {
		// Smooth arched barrel-vaulted lid profile.
		segs = 16
		profile = func(u, rx, ry float64) (z, y float64) {
			ang := math.Pi * (1.0 - u) // pi (back) -> 0 (front)
			return math.Cos(ang) * rx, math.Sin(ang) * ry
		}
	}

	// Build outer and inner vaulted shells along X in [-halfW, +halfW].
	inHalfW := math.Max(halfW-wallT, w*0.25)
	inHalfD := math.Max(halfD-wallT, d*0.25)
	inLidH := math.Max(lidH-wallT, lidH*0.45)

	outerPts := make([][2]float64, segs+1)
	innerPts := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		oz, oy := profile(u, halfD, lidH)
		iz, iy := profile(u, inHalfD, inLidH)
		outerPts[i] = [2]float64{oz, bodyTopY + oy}
		innerPts[i] = [2]float64{iz, bodyTopY + iy}
	}

	// Outer vaulted planks (alternating wood and woodAccent staves).
	for i := 0; i < segs; i++ {
		sub := mats.wood
		if i%2 == 1 {
			sub = mats.woodAccent
		}
		p0 := mtrchV(-halfW, outerPts[i][1], outerPts[i][0])
		p1 := mtrchV(halfW, outerPts[i][1], outerPts[i][0])
		p2 := mtrchV(halfW, outerPts[i+1][1], outerPts[i+1][0])
		p3 := mtrchV(-halfW, outerPts[i+1][1], outerPts[i+1][0])
		sub.addFlatQuad(p0, p3, p2, p1)
	}

	// Inner vaulted cavity ceiling (lining).
	for i := 0; i < segs; i++ {
		p0 := mtrchV(inHalfW, innerPts[i][1], innerPts[i][0])
		p1 := mtrchV(-inHalfW, innerPts[i][1], innerPts[i][0])
		p2 := mtrchV(-inHalfW, innerPts[i+1][1], innerPts[i+1][0])
		p3 := mtrchV(inHalfW, innerPts[i+1][1], innerPts[i+1][0])
		mats.lining.addFlatQuad(p0, p3, p2, p1)
	}

	// Left (-X) and right (+X) arched end-caps (outer & inner). Each fans from the back foot of its arch, so its bottom edge is the one edge between the feet that the rim below has too; a fan from the middle of that edge would leave a T-junction there.
	for i := 1; i < segs; i++ {
		// Left outer cap (-X normal)
		mats.wood.addFlatTri(
			mtrchV(-halfW, outerPts[0][1], outerPts[0][0]),
			mtrchV(-halfW, outerPts[i+1][1], outerPts[i+1][0]),
			mtrchV(-halfW, outerPts[i][1], outerPts[i][0]),
		)
		// Right outer cap (+X normal)
		mats.wood.addFlatTri(
			mtrchV(halfW, outerPts[0][1], outerPts[0][0]),
			mtrchV(halfW, outerPts[i][1], outerPts[i][0]),
			mtrchV(halfW, outerPts[i+1][1], outerPts[i+1][0]),
		)
		// Left inner cap (+X normal)
		mats.lining.addFlatTri(
			mtrchV(-inHalfW, innerPts[0][1], innerPts[0][0]),
			mtrchV(-inHalfW, innerPts[i][1], innerPts[i][0]),
			mtrchV(-inHalfW, innerPts[i+1][1], innerPts[i+1][0]),
		)
		// Right inner cap (-X normal)
		mats.lining.addFlatTri(
			mtrchV(inHalfW, innerPts[0][1], innerPts[0][0]),
			mtrchV(inHalfW, innerPts[i+1][1], innerPts[i+1][0]),
			mtrchV(inHalfW, innerPts[i][1], innerPts[i][0]),
		)
	}

	// Bottom rim underside of lid connecting outer perimeter to inner cavity.
	rimMat := mats.metal
	if style == "royal" || style == "boss" {
		rimMat = mats.metalTrim
	}
	// Front bottom rim (-Y normal)
	rimMat.addFlatQuad(
		mtrchV(-halfW, bodyTopY, halfD),
		mtrchV(-inHalfW, bodyTopY, inHalfD),
		mtrchV(inHalfW, bodyTopY, inHalfD),
		mtrchV(halfW, bodyTopY, halfD),
	)
	// Back bottom rim (-Y normal)
	rimMat.addFlatQuad(
		mtrchV(halfW, bodyTopY, -halfD),
		mtrchV(inHalfW, bodyTopY, -inHalfD),
		mtrchV(-inHalfW, bodyTopY, -inHalfD),
		mtrchV(-halfW, bodyTopY, -halfD),
	)
	// Right bottom rim (-Y normal)
	rimMat.addFlatQuad(
		mtrchV(halfW, bodyTopY, halfD),
		mtrchV(inHalfW, bodyTopY, inHalfD),
		mtrchV(inHalfW, bodyTopY, -inHalfD),
		mtrchV(halfW, bodyTopY, -halfD),
	)
	// Left bottom rim (-Y normal)
	rimMat.addFlatQuad(
		mtrchV(-halfW, bodyTopY, -halfD),
		mtrchV(-inHalfW, bodyTopY, -inHalfD),
		mtrchV(-inHalfW, bodyTopY, inHalfD),
		mtrchV(-halfW, bodyTopY, halfD),
	)

	// Lower lid collar band around base of lid.
	collarH := lidH * 0.14
	mtrchAddBox(mats.metal, 0, bodyTopY+collarH*0.5, halfD+strapT*0.42, w+strapT*1.6, collarH, strapT)
	mtrchAddBox(mats.metal, 0, bodyTopY+collarH*0.5, -(halfD + strapT*0.42), w+strapT*1.6, collarH, strapT)
	mtrchAddBox(mats.metal, halfW+strapT*0.42, bodyTopY+collarH*0.5, 0, strapT, collarH, d+strapT*1.6)
	mtrchAddBox(mats.metal, -(halfW + strapT*0.42), bodyTopY+collarH*0.5, 0, strapT, collarH, d+strapT*1.6)

	// Arched metal barrel bands over the lid.
	bandXs := []float64{-halfW + strapW*0.48, -halfW * 0.54, halfW * 0.54, halfW - strapW*0.48}
	if style == "boss" {
		bandXs = []float64{-halfW + strapW*0.52, -halfW * 0.58, 0, halfW * 0.58, halfW - strapW*0.52}
	}
	rivMat := mats.metal
	if style == "royal" || style == "boss" {
		rivMat = mats.metalTrim
	}

	for bi, bx := range bandXs {
		bandMat := mats.metal
		bwLocal := strapW * 0.92
		if style == "boss" && bi == 2 {
			bandMat = mats.metalTrim
			bwLocal = strapW * 0.72
		}
		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			z0, y0 := profile(u0, halfD+strapT*0.55, lidH+strapT*0.55)
			z1, y1 := profile(u1, halfD+strapT*0.55, lidH+strapT*0.55)
			mtrchAddStrut(bandMat, mtrchV(bx, bodyTopY+y0, z0), mtrchV(bx, bodyTopY+y1, z1), bwLocal, strapT*1.15)

			// Rivets along each arched band.
			if i%2 == 1 && i < segs {
				zm, ym := profile((u0+u1)*0.5, halfD+strapT*1.15, lidH+strapT*1.15)
				nOut := mtrchNorm(mtrchV(0, ym, zm))
				mtrchAddRivet(rivMat, mtrchV(bx, bodyTopY+ym, zm), nOut, rivetR)
			}
		}
	}

	// Lid front clasp hasp (attached to lid front lip, swings up with lid).
	haspW := w * 0.095
	haspH := lidH * 0.34
	haspMat := mats.metal
	if style == "royal" || style == "boss" {
		haspMat = mats.metalTrim
	}
	mtrchAddBox(haspMat, 0, bodyTopY+haspH*0.22, halfD+strapT*0.95, haspW, haspH, strapT*1.1)
	mtrchAddTaperedBox(haspMat, 0, bodyTopY-haspH*0.42, halfD+strapT*0.95, haspW*0.42, strapT*1.0, haspW, strapT*1.1, haspH*0.32)

	// Style-specific lid embellishments.
	switch style {
	case "royal":
		// Gilded brass crown ridge rail + 3 ornamental finials along top of lid.
		mtrchAddBox(mats.metalTrim, 0, bodyTopY+lidH+strapT*0.95, 0, w*0.86, strapT*1.2, strapW*0.55)
		for _, fx := range []float64{-w * 0.34, 0, w * 0.34} {
			mtrchAddGem(mats.metalTrim, mtrchV(fx, bodyTopY+lidH+strapT*2.1, 0), strapW*0.38, strapW*0.48, 0, 0, 0)
		}
		// Central royal ruby medallion on top front slope of lid.
		rz, ry := profile(0.72, halfD+strapT*1.0, lidH+strapT*1.0)
		mtrchAddDiamondPlate(mats.metalTrim, mtrchV(0, bodyTopY+ry, rz), mtrchNorm(mtrchV(0, ry, rz)), strapW*1.35, strapW*1.05, strapT*0.7)
		mtrchAddGem(mats.ruby, mtrchV(0, bodyTopY+ry+strapT*0.8, rz+strapT*0.8), strapW*0.36, strapW*0.32, 0, 0, 0)
	case "boss":
		// Spiked iron corner claws on the 4 upper corners of the lid.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				u := 0.16
				if sz > 0 {
					u = 0.84
				}
				cz, cy := profile(u, halfD+strapT*0.4, lidH+strapT*0.4)
				base := mtrchV(sx*(halfW+strapT*0.3), bodyTopY+cy, cz)
				tip := mtrchAdd(base, mtrchV(sx*strapW*1.35, lidH*0.28, sz*strapW*0.95))
				mtrchAddCone(mats.metal, base, tip, strapW*0.36, 5)
			}
		}
		// Glowing arcane rune strips running longitudinally along front & back lid bevels.
		for _, u := range []float64{0.25, 0.75} {
			rz, ry := profile(u, halfD+strapT*0.55, lidH+strapT*0.55)
			mtrchAddBox(mats.arcane, 0, bodyTopY+ry, rz, w*0.76, strapT*0.95, strapT*0.95)
		}
		// Central boss crest spire along ridge.
		mtrchAddBox(mats.metalTrim, 0, bodyTopY+lidH+strapT*0.9, 0, w*0.88, strapT*1.1, strapW*0.58)
		mtrchAddGem(mats.arcane, mtrchV(0, bodyTopY+lidH+strapT*2.6, 0), strapW*0.44, strapW*0.65, 0, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Overflowing Treasure Hoard (Coins, Chalices, Crown & Faceted Gems)
// -----------------------------------------------------------------------------

func mtrchBuildHoard(mats *mtrchMats, style string, w, d, baseBotY, bodyTopY, wallT, open float64, rng *mtrchRNG) {
	inW := math.Max(w-wallT*2.2, w*0.40)
	inD := math.Max(d-wallT*2.2, d*0.40)
	minDim := math.Min(w, d)

	// Scale hoard overflow height slightly with open ratio so barely-cracked chests don't clip the lid.
	openScale := math.Min(1.0, (open-0.05)/0.45)
	moundBaseY := bodyTopY - (bodyTopY-baseBotY)*0.24
	moundPeakH := minDim * (0.14 + 0.10*openScale)

	// 1. Sculpted gold coin mound filling the interior cavity.
	nx, nz := 12, 8
	grid := make([][]mtrchVec3, nx+1)
	for ix := 0; ix <= nx; ix++ {
		fx := float64(ix)/float64(nx)*2.0 - 1.0 // -1..1
		grid[ix] = make([]mtrchVec3, nz+1)
		for iz := 0; iz <= nz; iz++ {
			fz := float64(iz)/float64(nz)*2.0 - 1.0
			dome := math.Max(0, 1.0-0.62*fx*fx-0.68*fz*fz)
			ripple := 0.08 * math.Sin(fx*5.2+0.7) * math.Cos(fz*4.6-0.4)
			jitter := rng.rangeF(-0.04, 0.04) * dome
			y := moundBaseY + moundPeakH*(dome+ripple*dome+jitter)
			grid[ix][iz] = mtrchV(fx*inW*0.49, y, fz*inD*0.49)
		}
	}
	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			p00 := grid[ix][iz]
			p10 := grid[ix+1][iz]
			p11 := grid[ix+1][iz+1]
			p01 := grid[ix][iz+1]
			// Winding for +Y upward normal (p00 -> p01 -> p11 -> p10)
			mats.gold.addFlatQuad(p00, p01, p11, p10)
		}
	}

	// Closed underneath by a shallow funnel from the mound's border to a point below its middle.
	border := make([]mtrchVec3, 0, 2*(nx+nz))
	for ix := 0; ix < nx; ix++ {
		border = append(border, grid[ix][0])
	}
	for iz := 0; iz < nz; iz++ {
		border = append(border, grid[nx][iz])
	}
	for ix := nx; ix > 0; ix-- {
		border = append(border, grid[ix][nz])
	}
	for iz := nz; iz > 0; iz-- {
		border = append(border, grid[0][iz])
	}
	under := mtrchV(0, moundBaseY-moundPeakH*0.1, 0)
	for i, p := range border {
		mats.gold.addFlatTri(under, p, border[(i+1)%len(border)])
	}

	moundYAt := func(x, z float64) float64 {
		fx := x / (inW * 0.49)
		fz := z / (inD * 0.49)
		dome := math.Max(0, 1.0-0.62*fx*fx-0.68*fz*fz)
		return moundBaseY + moundPeakH*dome
	}

	// 2. Stacked & scattered 3D gold coins / doubloons across the hoard.
	coinR := minDim * 0.036
	coinH := coinR * 0.24
	stackCount := 14
	if style == "pirate" {
		stackCount = 18
	}
	for i := 0; i < stackCount; i++ {
		cx := rng.rangeF(-inW*0.40, inW*0.40)
		cz := rng.rangeF(-inD*0.36, inD*0.38)
		cy := moundYAt(cx, cz) - coinH*0.5
		nCoins := 2 + rng.intN(4)
		leanX := rng.rangeF(-0.18, 0.18)
		leanZ := rng.rangeF(-0.18, 0.18)
		for k := 0; k < nCoins; k++ {
			px := cx + float64(k)*coinH*leanX*1.6 + rng.rangeF(-coinR*0.12, coinR*0.12)
			py := cy + float64(k)*coinH*1.02
			pz := cz + float64(k)*coinH*leanZ*1.6 + rng.rangeF(-coinR*0.12, coinR*0.12)
			axis := mtrchNorm(mtrchV(leanX, 1.0, leanZ))
			p0 := mtrchSub(mtrchV(px, py, pz), mtrchScale(axis, coinH*0.5))
			p1 := mtrchAdd(mtrchV(px, py, pz), mtrchScale(axis, coinH*0.5))
			mtrchAddCylinder(mats.gold, p0, p1, coinR, 10, true)
		}
	}

	// Loose tilted coins scattered across the mound surface.
	looseCoins := 28
	if style == "pirate" {
		looseCoins = 38
	}
	for i := 0; i < looseCoins; i++ {
		cx := rng.rangeF(-inW*0.44, inW*0.44)
		cz := rng.rangeF(-inD*0.40, inD*0.42)
		cy := moundYAt(cx, cz) + coinH*0.45
		axis := mtrchNorm(mtrchV(rng.rangeF(-0.65, 0.65), 1.0, rng.rangeF(-0.65, 0.65)))
		p0 := mtrchSub(mtrchV(cx, cy, cz), mtrchScale(axis, coinH*0.5))
		p1 := mtrchAdd(mtrchV(cx, cy, cz), mtrchScale(axis, coinH*0.5))
		mtrchAddCylinder(mats.gold, p0, p1, coinR*rng.rangeF(0.85, 1.15), 10, true)
	}

	// 3. Spilled gold doubloons & gems on the ground in front of the chest.
	spillCoins := 12
	if style == "pirate" {
		spillCoins = 22
	}
	for i := 0; i < spillCoins; i++ {
		sx := rng.rangeF(-w*0.55, w*0.55)
		sz := d*0.54 + rng.rangeF(coinR*1.4, d*0.42)
		sy := coinH * 0.5
		mtrchAddCylinder(mats.gold, mtrchV(sx, sy-coinH*0.5, sz), mtrchV(sx, sy+coinH*0.5, sz), coinR*rng.rangeF(0.9, 1.15), 10, true)
	}

	// 4. Golden goblets / chalices nestled in the hoard.
	gobletScale := minDim * 0.16
	goblets := [][5]float64{
		{-inW * 0.28, inD * 0.10, 0.42, 0.35, -0.52},
		{inW * 0.30, -inD * 0.08, -0.35, 1.10, 0.48},
	}
	for _, g := range goblets {
		gx, gz := g[0], g[1]
		gy := moundYAt(gx, gz) + gobletScale*0.20
		mtrchAddGoblet(mats.gold, mtrchV(gx, gy, gz), gobletScale, g[2], g[3], g[4])
	}

	// 5. Jewel-encrusted crown (prominent centerpiece in royal; nestled in pirate/boss).
	crownR := minDim * 0.135
	crownPos := mtrchV(0, moundYAt(0, inD*0.08)+crownR*0.18, inD*0.08)
	crownTiltX, crownTiltZ := 0.24, -0.14
	if style == "boss" {
		crownR = minDim * 0.11
		crownPos = mtrchV(-inW*0.22, moundYAt(-inW*0.22, inD*0.14)+crownR*0.12, inD*0.14)
		crownTiltX, crownTiltZ = 0.32, 0.28
	}
	mtrchAddCrown(mats, crownPos, crownR, crownTiltX, 0.2, crownTiltZ)

	// 6. Faceted glowing ruby, emerald & sapphire gemstones across the hoard.
	gemMats := []*mtrchSubmesh{mats.ruby, mats.emerald, mats.sapphire}
	gemCount := 15
	if style == "royal" {
		gemCount = 20
	}
	for i := 0; i < gemCount; i++ {
		gx := rng.rangeF(-inW*0.40, inW*0.40)
		gz := rng.rangeF(-inD*0.34, inD*0.38)
		gr := minDim * rng.rangeF(0.032, 0.055)
		gh := gr * rng.rangeF(1.1, 1.55)
		gy := moundYAt(gx, gz) + gr*0.32
		gm := gemMats[i%len(gemMats)]
		mtrchAddGem(gm, mtrchV(gx, gy, gz), gr, gh, rng.rangeF(-0.5, 0.5), rng.rangeF(0, math.Pi*2), rng.rangeF(-0.5, 0.5))
	}
	// A few spilled gemstones on the ground in front of the chest.
	for i := 0; i < 3; i++ {
		gx := rng.rangeF(-w*0.38, w*0.38)
		gz := d*0.58 + rng.rangeF(0.03, d*0.30)
		gr := minDim * 0.038
		mtrchAddGem(gemMats[i%len(gemMats)], mtrchV(gx, gr*0.72, gz), gr, gr*1.2, 0.25, float64(i)*1.2, -0.2)
	}

	// 7. Boss style: radiant mana crystal cluster bursting from the hoard center.
	if style == "boss" {
		spires := [][5]float64{
			{0.00, 0.00, 0.00, 0.00, 1.00},
			{-0.10, 0.06, 0.16, -0.22, 0.78},
			{0.11, 0.05, 0.14, 0.24, 0.82},
			{-0.07, -0.09, -0.18, -0.16, 0.72},
			{0.09, -0.08, -0.20, 0.18, 0.70},
			{0.00, 0.13, 0.28, 0.04, 0.62},
			{0.18, 0.00, 0.05, 0.34, 0.55},
		}
		for _, sp := range spires {
			cx := sp[0] * inW
			cz := sp[1] * inD
			cy := moundYAt(cx, cz) - minDim*0.03
			cr := minDim * 0.048 * sp[4]
			ch := minDim * 0.34 * sp[4] * (0.55 + 0.45*openScale)
			mtrchAddCrystalSpire(mats.arcane, mtrchV(cx, cy, cz), cr, ch, sp[2], rng.rangeF(0, math.Pi), sp[3])
		}
	}
}

// mtrchAddGoblet builds a lathed golden chalice oriented by Euler angles.
func mtrchAddGoblet(sub *mtrchSubmesh, center mtrchVec3, h, rx, ry, rz float64) {
	// Profile (radius, y) from base foot (0) to cup rim (h).
	profile := [][2]float64{
		{h * 0.30, 0.00},
		{h * 0.28, h * 0.07},
		{h * 0.10, h * 0.16},
		{h * 0.08, h * 0.36},
		{h * 0.15, h * 0.44}, // stem knop
		{h * 0.08, h * 0.52},
		{h * 0.18, h * 0.62},
		{h * 0.34, h * 0.80},
		{h * 0.38, h * 1.00},
		{h * 0.33, h * 1.00}, // rim thickness
		{h * 0.26, h * 0.72}, // inner bowl
		{h * 0.06, h * 0.60},
	}
	segs := 12
	foot := make([]mtrchVec3, segs)
	bowl := make([]mtrchVec3, segs)
	rings := make([][]uint32, len(profile))
	for rIdx, pt := range profile {
		rad, py := pt[0], pt[1]
		ring := make([]uint32, segs+1)
		// Estimate radial/vertical normal from neighbor profile points.
		var dr, dy float64
		if rIdx == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if rIdx == len(profile)-1 {
			dr = profile[rIdx][0] - profile[rIdx-1][0]
			dy = profile[rIdx][1] - profile[rIdx-1][1]
		} else {
			dr = profile[rIdx+1][0] - profile[rIdx-1][0]
			dy = profile[rIdx+1][1] - profile[rIdx-1][1]
		}
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := 2 * math.Pi * u
			ca, sa := math.Cos(ang), math.Sin(ang)
			localP := mtrchV(ca*rad, py, sa*rad)
			localN := mtrchNorm(mtrchV(ca*dy, -dr, sa*dy))
			worldP := mtrchAdd(center, mtrchRotXYZ(localP, rx, ry, rz))
			worldN := mtrchRotXYZ(localN, rx, ry, rz)
			ring[s] = sub.addVertex(worldP, worldN, u, float64(rIdx)/float64(len(profile)-1))
			if rIdx == 0 && s < segs {
				foot[s] = worldP
			}
			if rIdx == len(profile)-1 && s < segs {
				bowl[segs-1-s] = worldP
			}
		}
		rings[rIdx] = ring
	}
	for rIdx := 0; rIdx < len(profile)-1; rIdx++ {
		for s := 0; s < segs; s++ {
			sub.addQuad(rings[rIdx][s], rings[rIdx+1][s], rings[rIdx+1][s+1], rings[rIdx][s+1])
		}
	}
	// Underside of the foot and bottom of the bowl.
	mtrchAddCap(sub, foot)
	mtrchAddCap(sub, bowl)
}

// mtrchAddCrown builds a jewel-encrusted royal crown with pointed arches and embedded gems.
func mtrchAddCrown(mats *mtrchMats, center mtrchVec3, radius, rx, ry, rz float64) {
	bandH := radius * 0.42
	thick := radius * 0.14
	segs := 16
	xform := func(p mtrchVec3) mtrchVec3 {
		return mtrchAdd(center, mtrchRotXYZ(p, rx, ry, rz))
	}

	// Circlet ring (outer, inner, top, bottom).
	rOut := radius
	rIn := radius - thick
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := xform(mtrchV(c0*rOut, 0, s0*rOut))
		o10 := xform(mtrchV(c1*rOut, 0, s1*rOut))
		o11 := xform(mtrchV(c1*rOut, bandH, s1*rOut))
		o01 := xform(mtrchV(c0*rOut, bandH, s0*rOut))
		mats.gold.addFlatQuad(o00, o01, o11, o10)

		i00 := xform(mtrchV(c0*rIn, 0, s0*rIn))
		i10 := xform(mtrchV(c1*rIn, 0, s1*rIn))
		i11 := xform(mtrchV(c1*rIn, bandH, s1*rIn))
		i01 := xform(mtrchV(c0*rIn, bandH, s0*rIn))
		mats.gold.addFlatQuad(i10, i11, i01, i00)

		mats.gold.addFlatQuad(o01, i01, i11, o11)
		mats.gold.addFlatQuad(o00, o10, i10, i00)
	}

	// 8 pointed crown spikes + alternating embedded ruby/emerald/sapphire jewels.
	gemMats := []*mtrchSubmesh{mats.ruby, mats.sapphire, mats.emerald}
	points := 8
	for i := 0; i < points; i++ {
		ang := 2 * math.Pi * float64(i) / float64(points)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBase := xform(mtrchV(ca*(rOut-thick*0.4), bandH*0.95, sa*(rOut-thick*0.4)))
		pTip := xform(mtrchV(ca*(rOut+thick*0.35), bandH*2.05, sa*(rOut+thick*0.35)))
		mtrchAddCone(mats.gold, pBase, pTip, thick*0.95, 5)

		// Gem set on outer circlet face below each prong.
		gPos := xform(mtrchV(ca*(rOut+thick*0.25), bandH*0.52, sa*(rOut+thick*0.25)))
		mtrchAddGem(gemMats[i%len(gemMats)], gPos, thick*0.75, thick*0.75, rx, ry+ang, rz)
	}
}

// mtrchAddGem builds a faceted octahedral / bipyramid gemstone.
func mtrchAddGem(sub *mtrchSubmesh, center mtrchVec3, radius, height, rx, ry, rz float64) {
	facets := 6
	girdleY := height * 0.12
	topP := mtrchAdd(center, mtrchRotXYZ(mtrchV(0, height*0.58, 0), rx, ry, rz))
	botP := mtrchAdd(center, mtrchRotXYZ(mtrchV(0, -height*0.42, 0), rx, ry, rz))

	ring := make([]mtrchVec3, facets)
	for i := 0; i < facets; i++ {
		ang := 2 * math.Pi * float64(i) / float64(facets)
		lp := mtrchV(math.Cos(ang)*radius, girdleY, math.Sin(ang)*radius)
		ring[i] = mtrchAdd(center, mtrchRotXYZ(lp, rx, ry, rz))
	}
	for i := 0; i < facets; i++ {
		j := (i + 1) % facets
		sub.addFlatTri(ring[i], topP, ring[j])
		sub.addFlatTri(ring[j], botP, ring[i])
	}
}

// mtrchAddCrystalSpire builds a hexagonal prism crystal tapering to a faceted point.
func mtrchAddCrystalSpire(sub *mtrchSubmesh, base mtrchVec3, radius, height, rx, ry, rz float64) {
	sides := 6
	shaftH := height * 0.72
	xform := func(p mtrchVec3) mtrchVec3 {
		return mtrchAdd(base, mtrchRotXYZ(p, rx, ry, rz))
	}
	botRing := make([]mtrchVec3, sides)
	topRing := make([]mtrchVec3, sides)
	for i := 0; i < sides; i++ {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		botRing[i] = xform(mtrchV(ca*radius, 0, sa*radius))
		topRing[i] = xform(mtrchV(ca*radius*0.82, shaftH, sa*radius*0.82))
	}
	tip := xform(mtrchV(0, height, 0))
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		sub.addFlatQuad(botRing[i], topRing[i], topRing[j], botRing[j])
		sub.addFlatTri(topRing[i], tip, topRing[j])
	}
	mtrchAddCap(sub, botRing)
}

// -----------------------------------------------------------------------------
// Reusable Primitive Helpers
// -----------------------------------------------------------------------------

func mtrchAddBox(sub *mtrchSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	sub.addFlatQuad(mtrchV(x0, y0, z1), mtrchV(x1, y0, z1), mtrchV(x1, y1, z1), mtrchV(x0, y1, z1))
	// -Z back
	sub.addFlatQuad(mtrchV(x1, y0, z0), mtrchV(x0, y0, z0), mtrchV(x0, y1, z0), mtrchV(x1, y1, z0))
	// +X right
	sub.addFlatQuad(mtrchV(x1, y0, z1), mtrchV(x1, y0, z0), mtrchV(x1, y1, z0), mtrchV(x1, y1, z1))
	// -X left
	sub.addFlatQuad(mtrchV(x0, y0, z0), mtrchV(x0, y0, z1), mtrchV(x0, y1, z1), mtrchV(x0, y1, z0))
	// +Y top
	sub.addFlatQuad(mtrchV(x0, y1, z1), mtrchV(x1, y1, z1), mtrchV(x1, y1, z0), mtrchV(x0, y1, z0))
	// -Y bottom
	sub.addFlatQuad(mtrchV(x0, y0, z0), mtrchV(x1, y0, z0), mtrchV(x1, y0, z1), mtrchV(x0, y0, z1))
}

func mtrchAddTaperedBox(sub *mtrchSubmesh, cx, y0, cz, bw, bd, tw, td, h float64) {
	y1 := y0 + h
	bx0, bx1 := cx-bw*0.5, cx+bw*0.5
	bz0, bz1 := cz-bd*0.5, cz+bd*0.5
	tx0, tx1 := cx-tw*0.5, cx+tw*0.5
	tz0, tz1 := cz-td*0.5, cz+td*0.5

	// +Z
	sub.addFlatQuad(mtrchV(bx0, y0, bz1), mtrchV(bx1, y0, bz1), mtrchV(tx1, y1, tz1), mtrchV(tx0, y1, tz1))
	// -Z
	sub.addFlatQuad(mtrchV(bx1, y0, bz0), mtrchV(bx0, y0, bz0), mtrchV(tx0, y1, tz0), mtrchV(tx1, y1, tz0))
	// +X
	sub.addFlatQuad(mtrchV(bx1, y0, bz1), mtrchV(bx1, y0, bz0), mtrchV(tx1, y1, tz0), mtrchV(tx1, y1, tz1))
	// -X
	sub.addFlatQuad(mtrchV(bx0, y0, bz0), mtrchV(bx0, y0, bz1), mtrchV(tx0, y1, tz1), mtrchV(tx0, y1, tz0))
	// +Y
	sub.addFlatQuad(mtrchV(tx0, y1, tz1), mtrchV(tx1, y1, tz1), mtrchV(tx1, y1, tz0), mtrchV(tx0, y1, tz0))
	// -Y
	sub.addFlatQuad(mtrchV(bx0, y0, bz0), mtrchV(bx1, y0, bz0), mtrchV(bx1, y0, bz1), mtrchV(bx0, y0, bz1))
}

func mtrchAddStrut(sub *mtrchSubmesh, p0, p1 mtrchVec3, w, thick float64) {
	axis := mtrchSub(p1, p0)
	if math.Sqrt(mtrchDot(axis, axis)) < 1e-8 {
		return
	}
	u, v, _ := mtrchOrthoBasis(axis)
	hu := mtrchScale(u, w*0.5)
	hv := mtrchScale(v, thick*0.5)

	a0 := mtrchSub(mtrchSub(p0, hu), hv)
	a1 := mtrchSub(mtrchAdd(p0, hu), hv)
	a2 := mtrchAdd(mtrchAdd(p0, hu), hv)
	a3 := mtrchAdd(mtrchSub(p0, hu), hv)

	b0 := mtrchSub(mtrchSub(p1, hu), hv)
	b1 := mtrchSub(mtrchAdd(p1, hu), hv)
	b2 := mtrchAdd(mtrchAdd(p1, hu), hv)
	b3 := mtrchAdd(mtrchSub(p1, hu), hv)

	sub.addFlatQuad(a0, a1, b1, b0)
	sub.addFlatQuad(a1, a2, b2, b1)
	sub.addFlatQuad(a2, a3, b3, b2)
	sub.addFlatQuad(a3, a0, b0, b3)
	sub.addFlatQuad(a3, a2, a1, a0)
	sub.addFlatQuad(b0, b1, b2, b3)
}

// mtrchAddCap closes a flat convex opening, whose corners ring lists counterclockwise from the side the cap faces.
func mtrchAddCap(sub *mtrchSubmesh, ring []mtrchVec3) {
	for i := 1; i+1 < len(ring); i++ {
		sub.addFlatTri(ring[0], ring[i], ring[i+1])
	}
}

func mtrchAddRivet(sub *mtrchSubmesh, pos, normal mtrchVec3, radius float64) {
	u, v, n := mtrchOrthoBasis(normal)
	segs := 6
	tip := mtrchAdd(pos, mtrchScale(n, radius*0.65))
	ring := make([]mtrchVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		off := mtrchAdd(mtrchScale(u, math.Cos(ang)*radius), mtrchScale(v, math.Sin(ang)*radius))
		ring[i] = mtrchAdd(pos, off)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		sub.addFlatTri(ring[i], ring[j], tip)
	}
	back := make([]mtrchVec3, segs)
	for i := 0; i < segs; i++ {
		back[i] = ring[segs-1-i]
	}
	mtrchAddCap(sub, back)
}

func mtrchAddDiamondPlate(sub *mtrchSubmesh, pos, normal mtrchVec3, width, height, depth float64) {
	u, v, n := mtrchOrthoBasis(normal)
	hu := mtrchScale(u, width*0.5)
	hv := mtrchScale(v, height*0.5)
	hn := mtrchScale(n, depth)

	b0 := mtrchAdd(pos, hu)
	b1 := mtrchAdd(pos, hv)
	b2 := mtrchSub(pos, hu)
	b3 := mtrchSub(pos, hv)
	apex := mtrchAdd(pos, hn)

	sub.addFlatTri(b0, b1, apex)
	sub.addFlatTri(b1, b2, apex)
	sub.addFlatTri(b2, b3, apex)
	sub.addFlatTri(b3, b0, apex)
	sub.addFlatQuad(b3, b2, b1, b0)
}

func mtrchAddCone(sub *mtrchSubmesh, base, tip mtrchVec3, radius float64, segs int) {
	axis := mtrchSub(tip, base)
	if math.Sqrt(mtrchDot(axis, axis)) < 1e-8 || segs < 3 {
		return
	}
	u, v, _ := mtrchOrthoBasis(axis)
	ring := make([]mtrchVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		off := mtrchAdd(mtrchScale(u, math.Cos(ang)*radius), mtrchScale(v, math.Sin(ang)*radius))
		ring[i] = mtrchAdd(base, off)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		sub.addFlatTri(ring[i], ring[j], tip)
		sub.addFlatTri(ring[j], ring[i], base)
	}
}

func mtrchAddCylinder(sub *mtrchSubmesh, p0, p1 mtrchVec3, r float64, segs int, capEnds bool) {
	axis := mtrchSub(p1, p0)
	if math.Sqrt(mtrchDot(axis, axis)) < 1e-8 || segs < 3 {
		return
	}
	u, v, n := mtrchOrthoBasis(axis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		t := float64(s) / float64(segs)
		ang := 2 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		rn := mtrchAdd(mtrchScale(u, ca), mtrchScale(v, sa))
		off := mtrchScale(rn, r)
		ring0[s] = sub.addVertex(mtrchAdd(p0, off), rn, t, 0)
		ring1[s] = sub.addVertex(mtrchAdd(p1, off), rn, t, 1)
	}
	for s := 0; s < segs; s++ {
		sub.addQuad(ring0[s], ring0[s+1], ring1[s+1], ring1[s])
	}

	if capEnds {
		negN := mtrchScale(n, -1)
		c0 := sub.addVertex(p0, negN, 0.5, 0.5)
		c1 := sub.addVertex(p1, n, 0.5, 0.5)
		cap0 := make([]uint32, segs+1)
		cap1 := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mtrchScale(mtrchAdd(mtrchScale(u, ca), mtrchScale(v, sa)), r)
			cap0[s] = sub.addVertex(mtrchAdd(p0, off), negN, 0.5+0.5*ca, 0.5+0.5*sa)
			cap1[s] = sub.addVertex(mtrchAdd(p1, off), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			sub.addTri(c0, cap0[s+1], cap0[s])
			sub.addTri(c1, cap1[s], cap1[s+1])
		}
	}
}

func mtrchAddTorus(sub *mtrchSubmesh, center, axis mtrchVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	u, v, n := mtrchOrthoBasis(axis)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		uCoord := float64(i) / float64(majorSegs)
		theta := 2 * math.Pi * uCoord
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mtrchAdd(mtrchScale(u, ct), mtrchScale(v, st))

		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			vCoord := float64(j) / float64(minorSegs)
			phi := 2 * math.Pi * vCoord
			cp, sp := math.Cos(phi), math.Sin(phi)
			vn := mtrchAdd(mtrchScale(radial, cp), mtrchScale(n, sp))
			pos := mtrchAdd(center, mtrchAdd(mtrchScale(radial, majorR), mtrchScale(vn, minorR)))
			ring[j] = sub.addVertex(pos, vn, uCoord, vCoord)
		}
		grid[i] = ring
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sub.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func mtrchCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtrchCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtrchCleanZero(v[0]), mtrchCleanZero(v[1]), mtrchCleanZero(v[2])}
}

// -----------------------------------------------------------------------------
// GLB Export
// -----------------------------------------------------------------------------

func mtrchWriteGLB(outPath string, opts mtrchOptions) (mtrchReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrchReport{}, errors.New("gen mesh chest: output path is required")
	}

	built, rep, err := mtrchBuild(opts)
	if err != nil {
		return mtrchReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrchReport{}, fmt.Errorf("gen mesh chest: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrchReport{}, fmt.Errorf("gen mesh chest: mkdir: %w", err)
	}
	if err := mtrchWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrchReport{}, fmt.Errorf("gen mesh chest: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtrchWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshchest-*.tmp")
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
