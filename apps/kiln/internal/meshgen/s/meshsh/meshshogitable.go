package meshsh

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
	mshgtDefaultStyle  = "traditional"
	mshgtDefaultWidth  = 0.86
	mshgtDefaultDepth  = 1.44
	mshgtDefaultHeight = 0.28
	mshgtDefaultPieces = true
	mshgtDefaultSeed   = int64(1)
)

var MeshshogitableCommand = &clikit.Command{
	Name:    "meshshogitable",
	Summary: "Generate procedural Japanese shogi board tables (traditional floor shogiban, shogun castle lacquer set, and modern parlor club table) as GLBs",
	Define:  mshgtDefine,
}

type mshgtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Pieces    bool       `json:"pieces"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mshgtResult struct {
	clikit.Result
	mshgtReport
}

type mshgtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Pieces bool
	Seed   int64
}

func mshgtStyles() []string {
	return []string{"traditional", "castle", "club"}
}

func mshgtDefaultDimsForStyle(style string) (width, depth, height float64) {
	switch style {
	case "castle":
		return 0.98, 1.56, 0.34
	case "club":
		return 1.08, 0.86, 0.74
	default: // traditional
		return mshgtDefaultWidth, mshgtDefaultDepth, mshgtDefaultHeight
	}
}

func mshgtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		pieces  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mshgtDefaultStyle,
		fmt.Sprintf("shogi table `style`: %s", strings.Join(mshgtStyles(), ", ")))
	fs.Float64Var(&width, "width", mshgtDefaultWidth, "overall footprint `width` in meters (> 0; defaults per style when unset)")
	fs.Float64Var(&depth, "depth", mshgtDefaultDepth, "overall footprint `depth` in meters (> 0; defaults per style when unset)")
	fs.Float64Var(&height, "height", mshgtDefaultHeight, "board playing surface `height` in meters (> 0; defaults per style when unset)")
	fs.BoolVar(&pieces, "pieces", mshgtDefaultPieces, "include 9x9 mid-game tapered pentagonal wooden shogi pieces on board and captured pieces on komadai stands")
	fs.Int64Var(&seed, "seed", mshgtDefaultSeed, "deterministic PRNG `seed` for subtle piece placement and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh shogitable takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh shogitable needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "traditional", "castle", "club":
		default:
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(mshgtStyles(), ", "), style)
		}

		widthSet, depthSet, heightSet := false, false, false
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

		defW, defD, defH := mshgtDefaultDimsForStyle(style)
		if !widthSet {
			width = defW
		}
		if !depthSet {
			depth = defD
		}
		if !heightSet {
			height = defH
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

		opts := mshgtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Pieces: pieces,
			Seed:   seed,
		}

		rep, err := mshgtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mshgtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshshogitable"},
			mshgtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, pieces=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Pieces, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Math & deterministic PRNG helpers
// ---------------------------------------------------------------------------

type mshgtVec3 struct {
	x, y, z float64
}

func mshgtV(x, y, z float64) mshgtVec3 {
	return mshgtVec3{x, y, z}
}

func (v mshgtVec3) add(o mshgtVec3) mshgtVec3 {
	return mshgtVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mshgtVec3) sub(o mshgtVec3) mshgtVec3 {
	return mshgtVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mshgtVec3) scale(s float64) mshgtVec3 {
	return mshgtVec3{v.x * s, v.y * s, v.z * s}
}

func (v mshgtVec3) cross(o mshgtVec3) mshgtVec3 {
	return mshgtVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mshgtVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mshgtVec3) norm() mshgtVec3 {
	l := v.length()
	if l < 1e-12 || math.IsNaN(l) {
		return mshgtVec3{0, 1, 0}
	}
	return mshgtVec3{v.x / l, v.y / l, v.z / l}
}

func (v mshgtVec3) rotY(angle float64) mshgtVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return mshgtVec3{
		x: v.x*c + v.z*s,
		y: v.y,
		z: -v.x*s + v.z*c,
	}
}

func (v mshgtVec3) toF32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mshgtRNG struct {
	state uint64
}

func mshgtNewRNG(seed int64) *mshgtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mshgtRNG{state: s}
}

func (r *mshgtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mshgtRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mshgtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Submesh containers & PBR materials
// ---------------------------------------------------------------------------

type mshgtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mshgtMeshes struct {
	kayaWood     *mshgtSubmesh // golden kaya-wood playing surface & traditional board top
	boardBody    *mshgtSubmesh // aged kaya (traditional), black urushi lacquer (castle), walnut (club)
	gridInk      *mshgtSubmesh // inlaid sumi-ink 9x9 grid lines, 4 star dots, piece calligraphy & clock hands
	boxwoodPiece *mshgtSubmesh // pale Japanese boxwood (tsuge) tapered pentagonal shogi pieces
	fabric       *mshgtSubmesh // indigo silk zabuton (traditional), crimson silk (castle), green felt (club)
	goldAccent   *mshgtSubmesh // brass/gold lacquer brackets, trim, tassels, ferrules & clock plungers
	accentProp   *mshgtSubmesh // cream silk piping (traditional), vermilion lacquer (castle), ceramic mugs (club)
	clockFace    *mshgtSubmesh // cream clock dial face (club)
	teaLiquid    *mshgtSubmesh // green tea surface inside mugs (club)
	clockRed     *mshgtSubmesh // crimson clock flag accent (club)
}

func mshgtNewMeshes() *mshgtMeshes {
	return &mshgtMeshes{
		kayaWood:     &mshgtSubmesh{},
		boardBody:    &mshgtSubmesh{},
		gridInk:      &mshgtSubmesh{},
		boxwoodPiece: &mshgtSubmesh{},
		fabric:       &mshgtSubmesh{},
		goldAccent:   &mshgtSubmesh{},
		accentProp:   &mshgtSubmesh{},
		clockFace:    &mshgtSubmesh{},
		teaLiquid:    &mshgtSubmesh{},
		clockRed:     &mshgtSubmesh{},
	}
}

func (m *mshgtMeshes) all() []*mshgtSubmesh {
	return []*mshgtSubmesh{
		m.kayaWood,
		m.boardBody,
		m.gridInk,
		m.boxwoodPiece,
		m.fabric,
		m.goldAccent,
		m.accentProp,
		m.clockFace,
		m.teaLiquid,
		m.clockRed,
	}
}

func mshgtBuildMaterials(opts mshgtOptions) [10]scenemodel.Material {
	var bodyCol, fabCol, propCol [3]float32
	var bodyRough, fabRough, propRough float32
	var bodyMetal float32

	switch opts.Style {
	case "castle":
		// Glossy black urushi lacquer body, royal crimson silk, vermilion interior lacquer.
		bodyCol = [3]float32{0.06, 0.05, 0.06}
		bodyRough = 0.16
		bodyMetal = 0.04
		fabCol = [3]float32{0.62, 0.08, 0.10}
		fabRough = 0.76
		propCol = [3]float32{0.58, 0.10, 0.08}
		propRough = 0.22
	case "club":
		// Rich dark walnut parlor table, forest-green felt wells, glazed stoneware ceramic mugs.
		bodyCol = [3]float32{0.26, 0.16, 0.10}
		bodyRough = 0.44
		bodyMetal = 0.02
		fabCol = [3]float32{0.13, 0.30, 0.19}
		fabRough = 0.88
		propCol = [3]float32{0.80, 0.77, 0.70}
		propRough = 0.26
	default: // traditional
		// Warm aged kaya-wood sides/legs, deep indigo silk zabuton, warm cream silk piping.
		bodyCol = [3]float32{0.66, 0.45, 0.21}
		bodyRough = 0.48
		bodyMetal = 0.0
		fabCol = [3]float32{0.14, 0.23, 0.36}
		fabRough = 0.84
		propCol = [3]float32{0.85, 0.79, 0.66}
		propRough = 0.80
	}

	return [10]scenemodel.Material{
		{
			Name:      "shogi_kaya_wood",
			BaseColor: math3d.Vec4{X: 0.79, Y: 0.59, Z: 0.28, W: 1},
			Roughness: 0.40,
			Metallic:  0.0,
		},
		{
			Name:      "shogi_board_body",
			BaseColor: math3d.Vec4{X: bodyCol[0], Y: bodyCol[1], Z: bodyCol[2], W: 1},
			Roughness: bodyRough,
			Metallic:  bodyMetal,
		},
		{
			Name:      "shogi_grid_ink",
			BaseColor: math3d.Vec4{X: 0.05, Y: 0.04, Z: 0.04, W: 1},
			Roughness: 0.34,
			Metallic:  0.02,
		},
		{
			Name:      "shogi_boxwood_piece",
			BaseColor: math3d.Vec4{X: 0.89, Y: 0.77, Z: 0.51, W: 1},
			Roughness: 0.36,
			Metallic:  0.0,
		},
		{
			Name:      "shogi_fabric_primary",
			BaseColor: math3d.Vec4{X: fabCol[0], Y: fabCol[1], Z: fabCol[2], W: 1},
			Roughness: fabRough,
			Metallic:  0.0,
		},
		{
			Name:      "shogi_gold_accent",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.22, W: 1},
			Roughness: 0.24,
			Metallic:  0.88,
		},
		{
			Name:      "shogi_accent_prop",
			BaseColor: math3d.Vec4{X: propCol[0], Y: propCol[1], Z: propCol[2], W: 1},
			Roughness: propRough,
			Metallic:  0.0,
		},
		{
			Name:      "shogi_clock_face",
			BaseColor: math3d.Vec4{X: 0.93, Y: 0.90, Z: 0.82, W: 1},
			Roughness: 0.38,
			Metallic:  0.0,
		},
		{
			Name:      "shogi_tea_liquid",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.36, Z: 0.14, W: 1},
			Roughness: 0.12,
			Metallic:  0.0,
		},
		{
			Name:      "shogi_clock_red",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.14, Z: 0.12, W: 1},
			Roughness: 0.32,
			Metallic:  0.0,
		},
	}
}

// ---------------------------------------------------------------------------
// Low-level geometry builders
// ---------------------------------------------------------------------------

func mshgtAddTri(sm *mshgtSubmesh, p0, p1, p2 mshgtVec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-11 {
		return
	}
	nu := n.norm().toF32()
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0.toF32(), p1.toF32(), p2.toF32())
	sm.normals = append(sm.normals, nu, nu, nu)
	sm.uvs = append(sm.uvs, uv0, uv1, uv2)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mshgtAddQuad(sm *mshgtSubmesh, p0, p1, p2, p3 mshgtVec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	mshgtAddTri(sm, p0, p1, p2, uv0, uv1, uv2)
	mshgtAddTri(sm, p0, p2, p3, uv0, uv2, uv3)
}

// mshgtAddBox adds an axis-aligned box with center (cx, cy, cz) and full extents (sx, sy, sz).
func mshgtAddBox(sm *mshgtSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mshgtAddOrientedBox(sm, cx, cy, cz, sx, sy, sz, 0)
}

// mshgtAddOrientedBox adds a Y-rotated box centered at (cx, cy, cz) with extents (sx, sy, sz).
func mshgtAddOrientedBox(sm *mshgtSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	center := mshgtV(cx, cy, cz)
	xf := func(lx, ly, lz float64) mshgtVec3 {
		return center.add(mshgtV(lx, ly, lz).rotY(yaw))
	}

	v000 := xf(-hx, -hy, -hz)
	v100 := xf(+hx, -hy, -hz)
	v110 := xf(+hx, +hy, -hz)
	v010 := xf(-hx, +hy, -hz)
	v001 := xf(-hx, -hy, +hz)
	v101 := xf(+hx, -hy, +hz)
	v111 := xf(+hx, +hy, +hz)
	v011 := xf(-hx, +hy, +hz)

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	// +Z front
	mshgtAddQuad(sm, v001, v101, v111, v011, u00, u10, u11, u01)
	// -Z back
	mshgtAddQuad(sm, v100, v000, v010, v110, u00, u10, u11, u01)
	// +X right
	mshgtAddQuad(sm, v101, v100, v110, v111, u00, u10, u11, u01)
	// -X left
	mshgtAddQuad(sm, v000, v001, v011, v010, u00, u10, u11, u01)
	// +Y top
	mshgtAddQuad(sm, v011, v111, v110, v010, u00, u10, u11, u01)
	// -Y bottom
	mshgtAddQuad(sm, v000, v100, v101, v001, u00, u10, u11, u01)
}

// mshgtAddChamferedSlab builds a rectangular block spanning [y0, y1] with beveled top and bottom rims.
func mshgtAddChamferedSlab(sm *mshgtSubmesh, cx, cz, y0, y1, sx, sz, bevel float64) {
	h := y1 - y0
	if h <= 1e-6 || sx <= 1e-6 || sz <= 1e-6 {
		return
	}
	b := math.Min(bevel, math.Min(h*0.35, math.Min(sx, sz)*0.2))
	if b < 1e-5 {
		mshgtAddBox(sm, cx, (y0+y1)*0.5, cz, sx, h, sz)
		return
	}

	type mshgtRing struct {
		y, hx, hz float64
	}
	rings := []mshgtRing{
		{y0, sx*0.5 - b, sz*0.5 - b},
		{y0 + b, sx * 0.5, sz * 0.5},
		{y1 - b, sx * 0.5, sz * 0.5},
		{y1, sx*0.5 - b, sz*0.5 - b},
	}

	corners := func(r mshgtRing) [4]mshgtVec3 {
		return [4]mshgtVec3{
			mshgtV(cx-r.hx, r.y, cz+r.hz),
			mshgtV(cx+r.hx, r.y, cz+r.hz),
			mshgtV(cx+r.hx, r.y, cz-r.hz),
			mshgtV(cx-r.hx, r.y, cz-r.hz),
		}
	}

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	for ri := 0; ri < len(rings)-1; ri++ {
		c0 := corners(rings[ri])
		c1 := corners(rings[ri+1])
		for s := 0; s < 4; s++ {
			sn := (s + 1) % 4
			mshgtAddQuad(sm, c0[s], c0[sn], c1[sn], c1[s], u00, u10, u11, u01)
		}
	}

	// Bottom cap (-Y)
	cb := corners(rings[0])
	mshgtAddQuad(sm, cb[3], cb[2], cb[1], cb[0], u00, u10, u11, u01)
	// Top cap (+Y)
	ct := corners(rings[len(rings)-1])
	mshgtAddQuad(sm, ct[0], ct[1], ct[2], ct[3], u00, u10, u11, u01)
}

// mshgtAddCylinder builds a vertical frustum from y0 (radius r0) to y1 (radius r1).
func mshgtAddCylinder(sm *mshgtSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mshgtV(cx+r0*c0, y0, cz+r0*s0)
		p10 := mshgtV(cx+r0*c1, y0, cz+r0*s1)
		p11 := mshgtV(cx+r1*c1, y1, cz+r1*s1)
		p01 := mshgtV(cx+r1*c0, y1, cz+r1*s0)

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		// Reverse order so outward normal points radially outward in right-handed Y-up coords.
		mshgtAddQuad(sm, p10, p00, p01, p11,
			math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})

		if capBot && r0 > 1e-6 {
			mshgtAddTri(sm, mshgtV(cx, y0, cz), p00, p10,
				math3d.Vec2{X: 0.5, Y: 0.5},
				math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)},
				math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
		}
		if capTop && r1 > 1e-6 {
			mshgtAddTri(sm, mshgtV(cx, y1, cz), p11, p01,
				math3d.Vec2{X: 0.5, Y: 0.5},
				math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)},
				math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)})
		}
	}
}

type mshgtLathePt struct {
	r, y float64
}

// mshgtAddLathe revolves a profile around the Y axis, with optional radial fluting.
func mshgtAddLathe(sm *mshgtSubmesh, cx, cz float64, pts []mshgtLathePt, segs int, fluteLobes int, fluteAmp float64) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	radiusAt := func(baseR, angle float64, fluteWeight float64) float64 {
		if fluteLobes <= 0 || fluteAmp == 0 || fluteWeight == 0 {
			return baseR
		}
		return baseR * (1.0 + fluteAmp*fluteWeight*math.Cos(float64(fluteLobes)*angle))
	}

	for j := 0; j < len(pts)-1; j++ {
		pA, pB := pts[j], pts[j+1]
		// Concentrate fluting on the middle bulge of the profile.
		wA := math.Sin(math.Pi * float64(j) / float64(len(pts)-1))
		wB := math.Sin(math.Pi * float64(j+1) / float64(len(pts)-1))
		vA := float32(j) / float32(len(pts)-1)
		vB := float32(j+1) / float32(len(pts)-1)

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			rA0 := radiusAt(pA.r, a0, wA)
			rA1 := radiusAt(pA.r, a1, wA)
			rB0 := radiusAt(pB.r, a0, wB)
			rB1 := radiusAt(pB.r, a1, wB)

			q00 := mshgtV(cx+rA0*c0, pA.y, cz+rA0*s0)
			q10 := mshgtV(cx+rA1*c1, pA.y, cz+rA1*s1)
			q11 := mshgtV(cx+rB1*c1, pB.y, cz+rB1*s1)
			q01 := mshgtV(cx+rB0*c0, pB.y, cz+rB0*s0)

			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)
			mshgtAddQuad(sm, q10, q00, q01, q11,
				math3d.Vec2{X: u1, Y: vA}, math3d.Vec2{X: u0, Y: vA},
				math3d.Vec2{X: u0, Y: vB}, math3d.Vec2{X: u1, Y: vB})
		}
	}

	// Bottom and top caps if open.
	if pts[0].r > 1e-6 {
		p0 := pts[0]
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			mshgtAddTri(sm,
				mshgtV(cx, p0.y, cz),
				mshgtV(cx+p0.r*math.Cos(a0), p0.y, cz+p0.r*math.Sin(a0)),
				mshgtV(cx+p0.r*math.Cos(a1), p0.y, cz+p0.r*math.Sin(a1)),
				math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
	if pts[len(pts)-1].r > 1e-6 {
		pN := pts[len(pts)-1]
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			mshgtAddTri(sm,
				mshgtV(cx, pN.y, cz),
				mshgtV(cx+pN.r*math.Cos(a1), pN.y, cz+pN.r*math.Sin(a1)),
				mshgtV(cx+pN.r*math.Cos(a0), pN.y, cz+pN.r*math.Sin(a0)),
				math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0.5})
		}
	}
}

// ---------------------------------------------------------------------------
// Shared shogi components (kuchinashi legs, 9x9 grid, shogi pieces, cushions)
// ---------------------------------------------------------------------------

// mshgtAddKuchinashiLeg builds a traditional carved gardenia-fruit shogiban leg from y=0 to y=legH.
func mshgtAddKuchinashiLeg(body, gold *mshgtSubmesh, cx, cz, legH, maxR float64, gilded bool) {
	pts := []mshgtLathePt{
		{maxR * 0.56, 0.00},
		{maxR * 0.62, legH * 0.10},
		{maxR * 0.48, legH * 0.22},
		{maxR * 0.88, legH * 0.42},
		{maxR * 1.00, legH * 0.58},
		{maxR * 0.86, legH * 0.74},
		{maxR * 0.56, legH * 0.86},
		{maxR * 0.72, legH * 0.94},
		{maxR * 0.68, legH},
	}
	mshgtAddLathe(body, cx, cz, pts, 16, 8, 0.09)
	if gilded && gold != nil {
		// Ornate gilded collar ring near ankle and top neck.
		mshgtAddCylinder(gold, cx, cz, legH*0.18, legH*0.25, maxR*0.58, maxR*0.58, 16, true, true)
		mshgtAddCylinder(gold, cx, cz, legH*0.85, legH*0.92, maxR*0.76, maxR*0.76, 16, true, true)
	}
}

// mshgtAddShogibanGrid inlays the 9x9 dark urushi grid lines and 4 star dots (hoshi) on top of the board.
func mshgtAddShogibanGrid(ink *mshgtSubmesh, cx, cz, topY, playW, playD float64) {
	lineW := math.Max(0.0014, math.Min(playW, playD)*0.0042)
	lineH := 0.0006
	lineY := topY + lineH*0.5

	cellW := playW / 9.0
	cellD := playD / 9.0
	x0 := cx - playW*0.5
	z0 := cz - playD*0.5

	// 10 vertical lines (files)
	for i := 0; i <= 9; i++ {
		x := x0 + float64(i)*cellW
		w := lineW
		if i == 0 || i == 9 {
			w = lineW * 1.35
		}
		mshgtAddBox(ink, x, lineY, cz, w, lineH, playD+lineW)
	}
	// 10 horizontal lines (ranks)
	for j := 0; j <= 9; j++ {
		z := z0 + float64(j)*cellD
		w := lineW
		if j == 0 || j == 9 {
			w = lineW * 1.35
		}
		mshgtAddBox(ink, cx, lineY, z, playW+lineW, lineH, w)
	}

	// 4 star dots (hoshi) at promotion-zone intersections (3,3), (3,6), (6,3), (6,6).
	dotR := lineW * 2.1
	dotH := 0.0008
	for _, ix := range []int{3, 6} {
		for _, iz := range []int{3, 6} {
			dx := x0 + float64(ix)*cellW
			dz := z0 + float64(iz)*cellD
			mshgtAddCylinder(ink, dx, dz, topY, topY+dotH, dotR, dotR, 10, false, true)
		}
	}
}

type mshgtPieceKind int

const (
	mshgtKing mshgtPieceKind = iota
	mshgtRook
	mshgtBishop
	mshgtGold
	mshgtSilver
	mshgtKnight
	mshgtLance
	mshgtPawn
)

func mshgtPieceScale(kind mshgtPieceKind) float64 {
	switch kind {
	case mshgtKing:
		return 1.00
	case mshgtRook, mshgtBishop:
		return 0.95
	case mshgtGold, mshgtSilver:
		return 0.90
	case mshgtKnight, mshgtLance:
		return 0.85
	default: // pawn
		return 0.78
	}
}

// mshgtAddShogiPiece builds an authentic tapered pentagonal boxwood shogi piece (koma)
// with beveled sides, wedge-sloped top face, and crisp minimal sumi-ink calligraphy bars.
// When yaw=0, the pointed tip faces -Z (Sente attacking toward Gote).
func mshgtAddShogiPiece(wood, ink *mshgtSubmesh, cx, baseY, cz, cellW, cellD, yaw float64, kind mshgtPieceKind) {
	sc := mshgtPieceScale(kind)
	pw := cellW * 0.76 * sc
	pd := cellD * 0.80 * sc
	thickBack := math.Max(0.0075, cellW*0.27*sc)
	thickTip := thickBack * 0.54

	// 5-sided shogi silhouette in local XZ (centered around 0, tip at -Z, flat base at +Z).
	halfBase := pw * 0.46
	halfShoulder := pw * 0.50
	zBack := pd * 0.46
	zShoulder := -pd * 0.20
	zTip := -pd * 0.54

	botXZ := [5][2]float64{
		{-halfBase, zBack},         // 0: back-left
		{+halfBase, zBack},         // 1: back-right
		{+halfShoulder, zShoulder}, // 2: shoulder-right
		{0, zTip},                  // 3: front tip
		{-halfShoulder, zShoulder}, // 4: shoulder-left
	}

	topInset := 0.86
	topH := [5]float64{
		thickBack,
		thickBack,
		thickTip + (thickBack-thickTip)*0.30,
		thickTip,
		thickTip + (thickBack-thickTip)*0.30,
	}

	origin := mshgtV(cx, baseY, cz)
	xf := func(lx, ly, lz float64) mshgtVec3 {
		return origin.add(mshgtV(lx, ly, lz).rotY(yaw))
	}

	var bPts, tPts [5]mshgtVec3
	for i := 0; i < 5; i++ {
		bx, bz := botXZ[i][0], botXZ[i][1]
		bPts[i] = xf(bx, 0, bz)
		tPts[i] = xf(bx*topInset, topH[i], bz*topInset)
	}

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	// 5 beveled side quads.
	for i := 0; i < 5; i++ {
		in := (i + 1) % 5
		mshgtAddQuad(wood, bPts[i], bPts[in], tPts[in], tPts[i], u00, u10, u11, u01)
	}

	// Top pentagon (CCW looking from +Y: 0, 1, 2, 3, 4).
	mshgtAddTri(wood, tPts[0], tPts[1], tPts[2], u00, u10, u11)
	mshgtAddTri(wood, tPts[0], tPts[2], tPts[3], u00, u11, u01)
	mshgtAddTri(wood, tPts[0], tPts[3], tPts[4], u00, u01, u10)

	// Bottom pentagon (CW looking from +Y so normal points -Y).
	mshgtAddTri(wood, bPts[0], bPts[2], bPts[1], u00, u11, u10)
	mshgtAddTri(wood, bPts[0], bPts[3], bPts[2], u00, u01, u11)
	mshgtAddTri(wood, bPts[0], bPts[4], bPts[3], u00, u10, u01)

	// Crisp minimal sumi-ink kanji stroke motif slightly proud of the sloped top surface.
	slopeY := func(lz float64) float64 {
		t := (zBack*topInset - lz) / (pd * topInset)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		return thickBack + (thickTip-thickBack)*t + 0.0005
	}
	addInkBar := func(lx0, lz0, lx1, lz1, halfW float64) {
		dx, dz := lx1-lx0, lz1-lz0
		l := math.Hypot(dx, dz)
		if l < 1e-6 {
			return
		}
		px, pz := -dz/l*halfW, dx/l*halfW
		q0 := xf(lx0-px, slopeY(lz0-pz), lz0-pz)
		q1 := xf(lx0+px, slopeY(lz0+pz), lz0+pz)
		q2 := xf(lx1+px, slopeY(lz1+pz), lz1+pz)
		q3 := xf(lx1-px, slopeY(lz1-pz), lz1-pz)
		mshgtAddQuad(ink, q0, q1, q2, q3, u00, u10, u11, u01)
	}

	barW := pw * 0.045
	// Vertical center spine stroke.
	addInkBar(0, -pd*0.24, 0, pd*0.24, barW)
	// Horizontal bars differentiating rank hierarchy.
	switch kind {
	case mshgtKing:
		addInkBar(-pw*0.22, -pd*0.18, pw*0.22, -pd*0.18, barW)
		addInkBar(-pw*0.18, 0.0, pw*0.18, 0.0, barW)
		addInkBar(-pw*0.24, pd*0.18, pw*0.24, pd*0.18, barW)
	case mshgtRook, mshgtBishop:
		addInkBar(-pw*0.22, -pd*0.14, pw*0.22, -pd*0.14, barW)
		addInkBar(-pw*0.20, pd*0.12, pw*0.20, pd*0.12, barW)
	case mshgtGold, mshgtSilver:
		addInkBar(-pw*0.20, -pd*0.08, pw*0.20, -pd*0.08, barW)
		addInkBar(-pw*0.16, pd*0.14, pw*0.16, pd*0.14, barW)
	default:
		addInkBar(-pw*0.16, 0.0, pw*0.16, 0.0, barW)
	}
}

type mshgtBoardPlacement struct {
	col   int // 0..8 left to right
	row   int // 0..8 back (-Z, Gote) to front (+Z, Sente)
	kind  mshgtPieceKind
	sente bool
}

// mshgtAddMidGamePieces populates a realistic 9x9 mid-game shogi position on the board
// and places captured pieces neatly on both flanking komadai stands.
func mshgtAddMidGamePieces(
	wood, ink *mshgtSubmesh,
	boardCX, boardCZ, boardTopY, playW, playD float64,
	senteKomadaiCX, senteKomadaiCZ, senteKomadaiY float64,
	goteKomadaiCX, goteKomadaiCZ, goteKomadaiY float64,
	komadaiSpan float64,
	rng *mshgtRNG,
) {
	cellW := playW / 9.0
	cellD := playD / 9.0
	x0 := boardCX - playW*0.5
	z0 := boardCZ - playD*0.5

	// Classic mid-game Yagura / Static Rook skirmish (32 pieces on the 9x9 board).
	placements := []mshgtBoardPlacement{
		// Gote (facing +Z)
		{0, 0, mshgtLance, false},
		{1, 0, mshgtKnight, false},
		{2, 1, mshgtSilver, false},
		{3, 1, mshgtGold, false},
		{4, 1, mshgtKing, false},
		{5, 1, mshgtGold, false},
		{6, 2, mshgtSilver, false},
		{7, 0, mshgtKnight, false},
		{8, 0, mshgtLance, false},
		{1, 1, mshgtRook, false},
		{7, 2, mshgtBishop, false},
		{0, 2, mshgtPawn, false},
		{2, 2, mshgtPawn, false},
		{3, 2, mshgtPawn, false},
		{4, 3, mshgtPawn, false},
		{5, 2, mshgtPawn, false},
		{8, 3, mshgtPawn, false},

		// Sente (facing -Z)
		{0, 8, mshgtLance, true},
		{1, 8, mshgtKnight, true},
		{2, 7, mshgtSilver, true},
		{3, 7, mshgtGold, true},
		{4, 7, mshgtKing, true},
		{5, 7, mshgtGold, true},
		{6, 6, mshgtSilver, true},
		{7, 8, mshgtKnight, true},
		{8, 8, mshgtLance, true},
		{7, 7, mshgtRook, true},
		{2, 6, mshgtBishop, true},
		{0, 6, mshgtPawn, true},
		{1, 5, mshgtPawn, true},
		{3, 6, mshgtPawn, true},
		{4, 5, mshgtPawn, true},
		{5, 6, mshgtPawn, true},
		{8, 5, mshgtPawn, true},
	}

	for _, p := range placements {
		jitterX := rng.rangeF(-cellW*0.055, cellW*0.055)
		jitterZ := rng.rangeF(-cellD*0.055, cellD*0.055)
		jitterYaw := rng.rangeF(-0.07, 0.07)
		px := x0 + (float64(p.col)+0.5)*cellW + jitterX
		pz := z0 + (float64(p.row)+0.5)*cellD + jitterZ
		yaw := 0.0
		if !p.sente {
			yaw = math.Pi
		}
		mshgtAddShogiPiece(wood, ink, px, boardTopY, pz, cellW, cellD, yaw+jitterYaw, p.kind)
	}

	// Captured pieces on Sente's komadai (facing -Z).
	senteCaptured := []mshgtPieceKind{mshgtPawn, mshgtPawn, mshgtSilver, mshgtKnight}
	step := komadaiSpan * 0.25
	for i, kind := range senteCaptured {
		gx := float64(i%2)*2 - 1
		gz := float64(i/2)*2 - 1
		px := senteKomadaiCX + gx*step + rng.rangeF(-0.004, 0.004)
		pz := senteKomadaiCZ + gz*step + rng.rangeF(-0.004, 0.004)
		mshgtAddShogiPiece(wood, ink, px, senteKomadaiY, pz, cellW, cellD, rng.rangeF(-0.10, 0.10), kind)
	}

	// Captured pieces on Gote's komadai (facing +Z).
	goteCaptured := []mshgtPieceKind{mshgtPawn, mshgtPawn, mshgtGold}
	for i, kind := range goteCaptured {
		gx := float64(i%2)*2 - 1
		gz := float64(i/2)*2 - 1
		px := goteKomadaiCX + gx*step + rng.rangeF(-0.004, 0.004)
		pz := goteKomadaiCZ + gz*step + rng.rangeF(-0.004, 0.004)
		mshgtAddShogiPiece(wood, ink, px, goteKomadaiY, pz, cellW, cellD, math.Pi+rng.rangeF(-0.10, 0.10), kind)
	}
}

// mshgtAddZabuton builds a pillowed silk tatami cushion grounded at y=0, with piping and optional tassels.
func mshgtAddZabuton(fabric, piping, gold *mshgtSubmesh, cx, cz, w, d, h float64, withTassels bool) {
	// Multi-ring pillowed silhouette from y=0 to y=h.
	nx, nz := 6, 6
	hw, hd := w*0.5, d*0.5

	// Build bottom, mid-seam, and domed top surfaces using a 7x7 grid.
	topPt := func(ix, iz int) mshgtVec3 {
		u := float64(ix)/float64(nx)*2 - 1
		v := float64(iz)/float64(nz)*2 - 1
		edge := math.Max(math.Abs(u), math.Abs(v))
		dome := math.Cos(u*math.Pi*0.5) * math.Cos(v*math.Pi*0.5)
		// Subtle central tuft dimple.
		r := math.Hypot(u, v)
		tuft := 0.14 * math.Exp(-r*r*14.0)
		y := h*0.42 + h*0.58*math.Pow(math.Max(0, dome), 0.55) - h*tuft
		if edge >= 0.999 {
			y = h * 0.44
		}
		return mshgtV(cx+u*hw, y, cz+v*hd)
	}
	botPt := func(ix, iz int) mshgtVec3 {
		u := float64(ix)/float64(nx)*2 - 1
		v := float64(iz)/float64(nz)*2 - 1
		edge := math.Max(math.Abs(u), math.Abs(v))
		y := 0.0
		if edge >= 0.999 {
			y = h * 0.36
		} else if edge > 0.75 {
			t := (edge - 0.75) / 0.25
			y = h * 0.20 * t * t
		}
		return mshgtV(cx+u*hw, y, cz+v*hd)
	}

	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			u0, u1 := float32(ix)/float32(nx), float32(ix+1)/float32(nx)
			v0, v1 := float32(iz)/float32(nz), float32(iz+1)/float32(nz)

			// Top surface (+Y)
			p00 := topPt(ix, iz)
			p10 := topPt(ix+1, iz)
			p11 := topPt(ix+1, iz+1)
			p01 := topPt(ix, iz+1)
			mshgtAddQuad(fabric, p01, p11, p10, p00,
				math3d.Vec2{X: u0, Y: v1}, math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0}, math3d.Vec2{X: u0, Y: v0})

			// Bottom surface (-Y)
			b00 := botPt(ix, iz)
			b10 := botPt(ix+1, iz)
			b11 := botPt(ix+1, iz+1)
			b01 := botPt(ix, iz+1)
			mshgtAddQuad(fabric, b00, b10, b11, b01,
				math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1})
		}
	}

	// Stitch perimeter seam walls between bottom and top edges.
	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}
	for ix := 0; ix < nx; ix++ {
		// +Z edge
		mshgtAddQuad(fabric, botPt(ix, nz), botPt(ix+1, nz), topPt(ix+1, nz), topPt(ix, nz), u00, u10, u11, u01)
		// -Z edge
		mshgtAddQuad(fabric, botPt(ix+1, 0), botPt(ix, 0), topPt(ix, 0), topPt(ix+1, 0), u00, u10, u11, u01)
	}
	for iz := 0; iz < nz; iz++ {
		// +X edge
		mshgtAddQuad(fabric, botPt(nx, iz+1), botPt(nx, iz), topPt(nx, iz), topPt(nx, iz+1), u00, u10, u11, u01)
		// -X edge
		mshgtAddQuad(fabric, botPt(0, iz), botPt(0, iz+1), topPt(0, iz+1), topPt(0, iz), u00, u10, u11, u01)
	}

	// Stitched perimeter welt/piping around cushion waist.
	pipeT := math.Max(0.005, h*0.14)
	pipeY := h * 0.40
	mshgtAddBox(piping, cx, pipeY, cz+hd, w+pipeT, pipeT, pipeT)
	mshgtAddBox(piping, cx, pipeY, cz-hd, w+pipeT, pipeT, pipeT)
	mshgtAddBox(piping, cx+hw, pipeY, cz, pipeT, pipeT, d+pipeT)
	mshgtAddBox(piping, cx-hw, pipeY, cz, pipeT, pipeT, d+pipeT)

	// Center tuft knot.
	mshgtAddCylinder(piping, cx, cz, h*0.80, h*0.88, h*0.16, h*0.12, 10, false, true)

	// Corner tassels (for castle style) or subtle corner silk knots (for traditional).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			tx := cx + sx*(hw+pipeT*0.6)
			tz := cz + sz*(hd+pipeT*0.6)
			if withTassels && gold != nil {
				// Hanging gilded bell cap + crimson flared tassel resting on floor.
				mshgtAddCylinder(gold, tx, tz, pipeY-0.006, pipeY+0.006, 0.009, 0.007, 10, true, true)
				mshgtAddCylinder(fabric, tx, tz, 0.002, pipeY-0.006, 0.015, 0.007, 10, true, true)
			} else {
				mshgtAddBox(piping, tx, pipeY, tz, pipeT*1.6, pipeT*1.3, pipeT*1.6)
			}
		}
	}
}

// mshgtAddKomadaiStand builds a traditional single-pillar wooden piece-capture side table grounded at y=0.
func mshgtAddKomadaiStand(topMat, bodyMat, trimMat *mshgtSubmesh, cx, cz, standH, traySize float64, ornate bool) (trayTopY float64) {
	trayThick := math.Max(0.014, standH*0.09)
	rimH := 0.006
	rimW := 0.009
	baseH := math.Max(0.018, standH*0.11)
	pillarH := standH - trayThick - baseH

	// Stepped square base grounded at y=0.
	mshgtAddChamferedSlab(bodyMat, cx, cz, 0, baseH*0.65, traySize*0.92, traySize*0.92, 0.003)
	mshgtAddChamferedSlab(bodyMat, cx, cz, baseH*0.65, baseH, traySize*0.64, traySize*0.64, 0.003)

	// Central octagonal pillar.
	pillarR := traySize * 0.17
	if pillarH > 0.01 {
		mshgtAddCylinder(bodyMat, cx, cz, baseH, baseH+pillarH, pillarR*1.08, pillarR*0.92, 8, false, false)
	}

	// Top tray slab.
	trayY0 := standH - trayThick
	mshgtAddChamferedSlab(topMat, cx, cz, trayY0, standH, traySize, traySize, 0.003)

	// Subtle perimeter rim to keep captured pieces from sliding off.
	half := traySize * 0.5
	mshgtAddBox(topMat, cx, standH+rimH*0.5, cz+half-rimW*0.5, traySize, rimH, rimW)
	mshgtAddBox(topMat, cx, standH+rimH*0.5, cz-half+rimW*0.5, traySize, rimH, rimW)
	mshgtAddBox(topMat, cx+half-rimW*0.5, standH+rimH*0.5, cz, rimW, rimH, traySize-2*rimW)
	mshgtAddBox(topMat, cx-half+rimW*0.5, standH+rimH*0.5, cz, rimW, rimH, traySize-2*rimW)

	if ornate && trimMat != nil {
		// Gilded trim collar on pillar and gold edge band on tray.
		mshgtAddCylinder(trimMat, cx, cz, baseH+pillarH*0.15, baseH+pillarH*0.24, pillarR*1.16, pillarR*1.16, 8, true, true)
		mshgtAddCylinder(trimMat, cx, cz, baseH+pillarH*0.80, baseH+pillarH*0.89, pillarR*1.05, pillarR*1.05, 8, true, true)
		mshgtAddBox(trimMat, cx, trayY0+trayThick*0.5, cz+half+0.001, traySize+0.002, 0.004, 0.003)
		mshgtAddBox(trimMat, cx, trayY0+trayThick*0.5, cz-half-0.001, traySize+0.002, 0.004, 0.003)
		mshgtAddBox(trimMat, cx+half+0.001, trayY0+trayThick*0.5, cz, 0.003, 0.004, traySize+0.002)
		mshgtAddBox(trimMat, cx-half-0.001, trayY0+trayThick*0.5, cz, 0.003, 0.004, traySize+0.002)
	}

	return standH
}

// ---------------------------------------------------------------------------
// Style 1: Traditional golden kaya-wood floor shogiban
// ---------------------------------------------------------------------------

func mshgtBuildTraditional(ms *mshgtMeshes, opts mshgtOptions, rng *mshgtRNG) {
	// Proportions derived from requested footprint & height.
	boardW := math.Min(opts.Width*0.44, opts.Depth*0.28)
	boardD := boardW * 1.094 // Authentic shogiban 11:12 width-to-depth ratio.
	if boardD > opts.Depth*0.36 {
		boardD = opts.Depth * 0.36
		boardW = boardD / 1.094
	}

	boardTopY := opts.Height
	slabThick := boardTopY * 0.58
	legH := boardTopY - slabThick

	// Thick golden kaya-wood shogiban slab (chamfered top playing block + aged kaya lower skirt).
	mshgtAddChamferedSlab(ms.kayaWood, 0, 0, legH+slabThick*0.72, boardTopY, boardW, boardD, 0.004)
	mshgtAddChamferedSlab(ms.boardBody, 0, 0, legH, legH+slabThick*0.76, boardW*0.998, boardD*0.998, 0.004)

	// Underside acoustic navel recess rim (heso) framed beneath the slab.
	hesoW, hesoD := boardW*0.30, boardD*0.30
	mshgtAddBox(ms.boardBody, 0, legH-0.003, hesoD*0.5, hesoW, 0.006, 0.012)
	mshgtAddBox(ms.boardBody, 0, legH-0.003, -hesoD*0.5, hesoW, 0.006, 0.012)
	mshgtAddBox(ms.boardBody, hesoW*0.5, legH-0.003, 0, 0.012, 0.006, hesoD)
	mshgtAddBox(ms.boardBody, -hesoW*0.5, legH-0.003, 0, 0.012, 0.006, hesoD)

	// 4 carved kuchinashi (gardenia-fruit) legs grounded at y=0.
	legOffX := boardW * 0.35
	legOffZ := boardD * 0.35
	legR := math.Min(boardW, boardD) * 0.095
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mshgtAddKuchinashiLeg(ms.boardBody, nil, sx*legOffX, sz*legOffZ, legH+0.004, legR, false)
		}
	}

	// Crisp 9x9 inlaid dark grid lines and 4 star dots.
	playW := boardW * 0.88
	playD := boardD * 0.88
	mshgtAddShogibanGrid(ms.gridInk, 0, 0, boardTopY, playW, playD)

	// Flanking single-pillar komadai piece stands on each player's right side.
	komadaiSize := math.Min(boardW*0.38, (opts.Width-boardW)*0.42)
	if komadaiSize < 0.08 {
		komadaiSize = 0.08
	}
	komadaiH := boardTopY * 0.90
	komadaiX := boardW*0.5 + komadaiSize*0.5 + math.Max(0.025, (opts.Width-boardW-2*komadaiSize)*0.22)
	komadaiZ := boardD * 0.24

	senteKY := mshgtAddKomadaiStand(ms.kayaWood, ms.boardBody, nil, +komadaiX, +komadaiZ, komadaiH, komadaiSize, false)
	goteKY := mshgtAddKomadaiStand(ms.kayaWood, ms.boardBody, nil, -komadaiX, -komadaiZ, komadaiH, komadaiSize, false)

	// Folded silk tatami cushions (zabuton) at +Z (Sente) and -Z (Gote).
	cushW := math.Min(opts.Width*0.64, boardW*1.45)
	cushD := math.Min((opts.Depth-boardD)*0.42, cushW*0.94)
	if cushD < 0.24 {
		cushD = 0.24
	}
	cushH := math.Min(0.065, boardTopY*0.24)
	cushZ := boardD*0.5 + cushD*0.5 + math.Max(0.05, (opts.Depth-boardD-2*cushD)*0.35)

	mshgtAddZabuton(ms.fabric, ms.accentProp, nil, 0, +cushZ, cushW, cushD, cushH, false)
	mshgtAddZabuton(ms.fabric, ms.accentProp, nil, 0, -cushZ, cushW, cushD, cushH, false)

	// Subtle brass decorative nameplate plaque on the front board apron.
	mshgtAddBox(ms.goldAccent, 0, legH+slabThick*0.36, boardD*0.5+0.001, boardW*0.16, slabThick*0.14, 0.003)

	if opts.Pieces {
		mshgtAddMidGamePieces(
			ms.boxwoodPiece, ms.gridInk,
			0, 0, boardTopY, playW, playD,
			+komadaiX, +komadaiZ, senteKY,
			-komadaiX, -komadaiZ, goteKY,
			komadaiSize*0.86,
			rng,
		)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Ornate crimson-and-gold lacquer shogun castle ceremonial shogi set
// ---------------------------------------------------------------------------

func mshgtBuildCastle(ms *mshgtMeshes, opts mshgtOptions, rng *mshgtRNG) {
	boardW := math.Min(opts.Width*0.42, opts.Depth*0.28)
	boardD := boardW * 1.094
	if boardD > opts.Depth*0.35 {
		boardD = opts.Depth * 0.35
		boardW = boardD / 1.094
	}

	boardTopY := opts.Height
	slabThick := boardTopY * 0.56
	legH := boardTopY - slabThick

	// Glossy black urushi lacquer shogiban body with recessed golden kaya playing surface.
	mshgtAddChamferedSlab(ms.boardBody, 0, 0, legH, boardTopY-0.006, boardW, boardD, 0.005)
	// Golden kaya inlaid playing surface plate set flush into the lacquer frame.
	mshgtAddChamferedSlab(ms.kayaWood, 0, 0, boardTopY-0.010, boardTopY, boardW*0.92, boardD*0.92, 0.002)

	// Gilded lacquer perimeter inlay bands around the board waist.
	bandH := 0.006
	for _, yBand := range []float64{legH + slabThick*0.22, legH + slabThick*0.78} {
		mshgtAddBox(ms.goldAccent, 0, yBand, boardD*0.5+0.0015, boardW+0.003, bandH, 0.003)
		mshgtAddBox(ms.goldAccent, 0, yBand, -boardD*0.5-0.0015, boardW+0.003, bandH, 0.003)
		mshgtAddBox(ms.goldAccent, boardW*0.5+0.0015, yBand, 0, 0.003, bandH, boardD+0.003)
		mshgtAddBox(ms.goldAccent, -boardW*0.5-0.0015, yBand, 0, 0.003, bandH, boardD+0.003)
	}

	// Ornate gilded corner brackets (kanagu) with raised studs on all 4 corners (top & bottom).
	brLen := boardW * 0.14
	brH := slabThick * 0.22
	brT := 0.005
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for _, yPos := range []float64{legH + brH*0.55, boardTopY - brH*0.55} {
				cx := sx * (boardW*0.5 - brLen*0.5 + brT*0.5)
				cz := sz * (boardD*0.5 + brT*0.4)
				mshgtAddBox(ms.goldAccent, cx, yPos, cz, brLen, brH, brT)

				cx2 := sx * (boardW*0.5 + brT*0.4)
				cz2 := sz * (boardD*0.5 - brLen*0.5 + brT*0.5)
				mshgtAddBox(ms.goldAccent, cx2, yPos, cz2, brT, brH, brLen)

				// Decorative brass corner stud.
				mshgtAddCylinder(ms.goldAccent, sx*(boardW*0.5-brLen*0.22), sz*(boardD*0.5+brT), yPos-0.004, yPos+0.004, 0.004, 0.004, 8, true, true)
			}
		}
	}

	// 4 lacquered & gilded kuchinashi legs grounded at y=0.
	legOffX := boardW * 0.35
	legOffZ := boardD * 0.35
	legR := math.Min(boardW, boardD) * 0.10
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mshgtAddKuchinashiLeg(ms.boardBody, ms.goldAccent, sx*legOffX, sz*legOffZ, legH+0.004, legR, true)
		}
	}

	// Crisp 9x9 inlaid dark grid lines & 4 star dots.
	playW := boardW * 0.84
	playD := boardD * 0.84
	mshgtAddShogibanGrid(ms.gridInk, 0, 0, boardTopY, playW, playD)

	// Ornate flanking black-and-gold lacquered komadai stands with vermilion recessed liners.
	komadaiSize := math.Min(boardW*0.38, (opts.Width-boardW)*0.40)
	if komadaiSize < 0.09 {
		komadaiSize = 0.09
	}
	komadaiH := boardTopY * 0.88
	komadaiX := boardW*0.5 + komadaiSize*0.5 + math.Max(0.03, (opts.Width-boardW-2*komadaiSize)*0.22)
	komadaiZ := boardD * 0.24

	senteKY := mshgtAddKomadaiStand(ms.boardBody, ms.boardBody, ms.goldAccent, +komadaiX, +komadaiZ, komadaiH, komadaiSize, true)
	goteKY := mshgtAddKomadaiStand(ms.boardBody, ms.boardBody, ms.goldAccent, -komadaiX, -komadaiZ, komadaiH, komadaiSize, true)
	// Vermilion lacquer tray inserts.
	mshgtAddBox(ms.accentProp, +komadaiX, senteKY+0.001, +komadaiZ, komadaiSize*0.80, 0.002, komadaiSize*0.80)
	mshgtAddBox(ms.accentProp, -komadaiX, goteKY+0.001, -komadaiZ, komadaiSize*0.80, 0.002, komadaiSize*0.80)

	// Ceremonial crimson silk zabuton cushions with gilded corner tassels.
	cushW := math.Min(opts.Width*0.64, boardW*1.48)
	cushD := math.Min((opts.Depth-boardD)*0.42, cushW*0.92)
	if cushD < 0.26 {
		cushD = 0.26
	}
	cushH := math.Min(0.075, boardTopY*0.24)
	cushZ := boardD*0.5 + cushD*0.5 + math.Max(0.055, (opts.Depth-boardD-2*cushD)*0.35)

	mshgtAddZabuton(ms.fabric, ms.goldAccent, ms.goldAccent, 0, +cushZ, cushW, cushD, cushH, true)
	mshgtAddZabuton(ms.fabric, ms.goldAccent, ms.goldAccent, 0, -cushZ, cushW, cushD, cushH, true)

	// Lacquered piece box (komabako) with fitted lid & gilded crest (mon) resting on a small tray beside the board.
	boxCX := -komadaiX
	boxCZ := +komadaiZ + rng.rangeF(-0.015, 0.015)
	boxS := komadaiSize * 0.86
	boxH := math.Min(0.078, boardTopY*0.24)
	// Lacquer tray grounded at y=0.
	mshgtAddChamferedSlab(ms.boardBody, boxCX, boxCZ, 0, 0.010, boxS*1.16, boxS*1.16, 0.002)
	// Komabako base box & vermilion inner lip.
	mshgtAddChamferedSlab(ms.boardBody, boxCX, boxCZ, 0.010, 0.010+boxH*0.68, boxS*0.92, boxS*0.92, 0.003)
	mshgtAddBox(ms.accentProp, boxCX, 0.010+boxH*0.68, boxCZ, boxS*0.94, 0.006, boxS*0.94)
	// Overhanging lacquered lid.
	mshgtAddChamferedSlab(ms.boardBody, boxCX, boxCZ, 0.010+boxH*0.66, 0.010+boxH, boxS, boxS, 0.003)
	// Gilded circular shogunate crest (mon) on the lid.
	mshgtAddCylinder(ms.goldAccent, boxCX, boxCZ, 0.010+boxH, 0.010+boxH+0.0025, boxS*0.22, boxS*0.20, 16, false, true)
	mshgtAddCylinder(ms.accentProp, boxCX, boxCZ, 0.010+boxH+0.0025, 0.010+boxH+0.0035, boxS*0.11, boxS*0.11, 12, false, true)

	if opts.Pieces {
		mshgtAddMidGamePieces(
			ms.boxwoodPiece, ms.gridInk,
			0, 0, boardTopY, playW, playD,
			+komadaiX, +komadaiZ, senteKY+0.002,
			-komadaiX, -komadaiZ, goteKY+0.002,
			komadaiSize*0.80,
			rng,
		)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Modern walnut parlor shogi table with chess clock & ceramic tea mugs
// ---------------------------------------------------------------------------

// mshgtAddChessClock builds a dual-button analog chess/shogi clock resting at baseY.
func mshgtAddChessClock(body, face, ink, gold, red *mshgtSubmesh, cx, baseY, cz, yaw float64, leftPressed bool) {
	cw, ch, cd := 0.175, 0.095, 0.056
	origin := mshgtV(cx, baseY, cz)
	xf := func(lx, ly, lz float64) mshgtVec3 {
		return origin.add(mshgtV(lx, ly, lz).rotY(yaw))
	}

	// Main walnut clock casing & rubber feet.
	mshgtAddOrientedBox(body, cx, baseY+0.004+ch*0.5, cz, cw, ch, cd, yaw)
	for _, sx := range []float64{-0.38, 0.38} {
		for _, sz := range []float64{-0.34, 0.34} {
			fp := xf(sx*cw, 0.002, sz*cd)
			mshgtAddBox(ink, fp.x, fp.y, fp.z, 0.014, 0.004, 0.012)
		}
	}

	// Brass top trim plate.
	mshgtAddOrientedBox(gold, cx, baseY+0.004+ch+0.0015, cz, cw*0.92, 0.003, cd*0.84, yaw)

	// Two top brass plunger buttons (one depressed, one raised).
	for i, sx := range []float64{-0.26, 0.26} {
		btnH := 0.014
		if (i == 0 && leftPressed) || (i == 1 && !leftPressed) {
			btnH = 0.006
		}
		bp := xf(sx*cw, 0.004+ch+0.003, 0)
		mshgtAddCylinder(gold, bp.x, bp.z, bp.y, bp.y+btnH, 0.016, 0.015, 14, false, true)
	}

	// Two circular analog clock dials on the +Z local face.
	dialR := ch * 0.36
	dialY := 0.004 + ch*0.50
	dialZ := cd*0.5 + 0.001
	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	for di, sx := range []float64{-0.25, 0.25} {
		dcx := sx * cw
		segs := 16
		// Cream dial face polygon.
		center := xf(dcx, dialY, dialZ+0.001)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf(dcx+dialR*math.Cos(a0), dialY+dialR*math.Sin(a0), dialZ+0.001)
			p1 := xf(dcx+dialR*math.Cos(a1), dialY+dialR*math.Sin(a1), dialZ+0.001)
			mshgtAddTri(face, center, p0, p1, u00, u10, u11)

			// Brass bezel ring around dial.
			rOut := dialR * 1.12
			b0 := xf(dcx+dialR*math.Cos(a0), dialY+dialR*math.Sin(a0), dialZ+0.0025)
			b1 := xf(dcx+dialR*math.Cos(a1), dialY+dialR*math.Sin(a1), dialZ+0.0025)
			o1 := xf(dcx+rOut*math.Cos(a1), dialY+rOut*math.Sin(a1), dialZ+0.0025)
			o0 := xf(dcx+rOut*math.Cos(a0), dialY+rOut*math.Sin(a0), dialZ+0.0025)
			mshgtAddQuad(gold, b0, o0, o1, b1, u00, u10, u11, u01)
		}

		// Hour and minute hands (thin quads slightly proud of dial).
		angMin := 0.8 + float64(di)*1.4
		angHr := -0.6 - float64(di)*0.9
		addHand := func(ang, length, halfW float64) {
			dx, dy := math.Cos(ang), math.Sin(ang)
			px, py := -dy*halfW, dx*halfW
			q0 := xf(dcx-px, dialY-py, dialZ+0.0025)
			q1 := xf(dcx+px, dialY+py, dialZ+0.0025)
			q2 := xf(dcx+dx*length+px, dialY+dy*length+py, dialZ+0.0025)
			q3 := xf(dcx+dx*length-px, dialY+dy*length-py, dialZ+0.0025)
			mshgtAddQuad(ink, q0, q1, q2, q3, u00, u10, u11, u01)
		}
		addHand(angMin, dialR*0.76, 0.0014)
		addHand(angHr, dialR*0.50, 0.0020)

		// Red time-control flag near 12 o'clock.
		f0 := xf(dcx-0.005, dialY+dialR*0.58, dialZ+0.0022)
		f1 := xf(dcx+0.002, dialY+dialR*0.58, dialZ+0.0022)
		f2 := xf(dcx+0.002, dialY+dialR*0.86, dialZ+0.0022)
		f3 := xf(dcx-0.005, dialY+dialR*0.86, dialZ+0.0022)
		mshgtAddQuad(red, f0, f1, f2, f3, u00, u10, u11, u01)
	}
}

// mshgtAddTeaMug builds a Japanese ceramic yunomi tea mug on a coaster with green tea inside.
func mshgtAddTeaMug(ceramic, coaster, tea *mshgtSubmesh, cx, baseY, cz float64) {
	// Circular wooden/felt coaster.
	mshgtAddCylinder(coaster, cx, cz, baseY, baseY+0.005, 0.048, 0.046, 16, true, true)

	// Lathed ceramic yunomi cup body (outer profile + lip + inner wall down to tea surface).
	cupY := baseY + 0.005
	pts := []mshgtLathePt{
		{0.026, cupY},
		{0.028, cupY + 0.008},
		{0.036, cupY + 0.028},
		{0.038, cupY + 0.062},
		{0.037, cupY + 0.084},
		{0.034, cupY + 0.086},
		{0.032, cupY + 0.083},
		{0.031, cupY + 0.062},
	}
	mshgtAddLathe(ceramic, cx, cz, pts, 18, 0, 0)

	// Matcha / sencha tea disc inside the mug.
	mshgtAddCylinder(tea, cx, cz, cupY+0.060, cupY+0.064, 0.0315, 0.0315, 16, false, true)
}

func mshgtBuildClub(ms *mshgtMeshes, opts mshgtOptions, rng *mshgtRNG) {
	tableW := opts.Width
	tableD := opts.Depth
	tableTopY := opts.Height

	topThick := math.Min(0.044, tableTopY*0.08)
	apronH := math.Min(0.072, tableTopY*0.12)
	legH := tableTopY - topThick

	// Recessed golden kaya-wood 9x9 shogi board in the center of the walnut tabletop.
	boardD := math.Min(tableD*0.74, tableW*0.44*1.094)
	boardW := boardD / 1.094
	if boardW > tableW*0.44 {
		boardW = tableW * 0.44
		boardD = boardW * 1.094
	}
	recessDepth := 0.004
	boardTopY := tableTopY - recessDepth

	// Walnut tabletop built as 4 mitered border rails framing the recessed kaya board.
	railSideW := (tableW - boardW) * 0.5
	railFrontD := (tableD - boardD) * 0.5
	// Full under-table core slab supporting the recessed board.
	mshgtAddChamferedSlab(ms.boardBody, 0, 0, legH, boardTopY-0.002, tableW*0.99, tableD*0.99, 0.004)
	// Left & right walnut tabletop wings.
	mshgtAddChamferedSlab(ms.boardBody, -(boardW*0.5 + railSideW*0.5), 0, boardTopY-0.004, tableTopY, railSideW, tableD, 0.003)
	mshgtAddChamferedSlab(ms.boardBody, +(boardW*0.5 + railSideW*0.5), 0, boardTopY-0.004, tableTopY, railSideW, tableD, 0.003)
	// Front & back walnut tabletop rails.
	mshgtAddChamferedSlab(ms.boardBody, 0, +(boardD*0.5 + railFrontD*0.5), boardTopY-0.004, tableTopY, boardW+0.004, railFrontD, 0.003)
	mshgtAddChamferedSlab(ms.boardBody, 0, -(boardD*0.5 + railFrontD*0.5), boardTopY-0.004, tableTopY, boardW+0.004, railFrontD, 0.003)

	// Recessed golden kaya-wood shogi board surface.
	mshgtAddBox(ms.kayaWood, 0, boardTopY-0.003, 0, boardW, 0.006, boardD)

	// Crisp inlaid 9x9 dark grid lines & 4 star dots.
	playW := boardW * 0.88
	playD := boardD * 0.88
	mshgtAddShogibanGrid(ms.gridInk, 0, 0, boardTopY, playW, playD)

	// Under-table walnut apron rails.
	apronInsetX := tableW*0.5 - 0.055
	apronInsetZ := tableD*0.5 - 0.055
	apronY := legH - apronH*0.5
	mshgtAddBox(ms.boardBody, 0, apronY, +apronInsetZ, apronInsetX*2, apronH, 0.024)
	mshgtAddBox(ms.boardBody, 0, apronY, -apronInsetZ, apronInsetX*2, apronH, 0.024)
	mshgtAddBox(ms.boardBody, +apronInsetX, apronY, 0, 0.024, apronH, apronInsetZ*2)
	mshgtAddBox(ms.boardBody, -apronInsetX, apronY, 0, 0.024, apronH, apronInsetZ*2)

	// 4 tapered walnut parlor legs with brushed brass foot ferrules grounded at y=0.
	legTopS := 0.052
	legBotS := 0.034
	ferruleH := math.Min(0.055, legH*0.10)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * apronInsetX
			lz := sz * apronInsetZ
			// Brass ferrule grounded at y=0.
			mshgtAddCylinder(ms.goldAccent, lx, lz, 0, ferruleH, legBotS*0.64, legBotS*0.68, 4, true, true)
			// Tapered square walnut leg (4-sided frustum rotated 45 deg? Let's use clean lofted box segments).
			mshgtAddChamferedSlab(ms.boardBody, lx, lz, ferruleH, legH*0.55, (legTopS+legBotS)*0.48, (legTopS+legBotS)*0.48, 0.003)
			mshgtAddChamferedSlab(ms.boardBody, lx, lz, legH*0.55, legH+0.002, legTopS, legTopS, 0.003)
		}
	}

	// Lower H-stretcher rails for parlor table rigidity.
	stretcherY := legH * 0.24
	mshgtAddBox(ms.boardBody, +apronInsetX, stretcherY, 0, 0.026, 0.026, apronInsetZ*2)
	mshgtAddBox(ms.boardBody, -apronInsetX, stretcherY, 0, 0.026, 0.026, apronInsetZ*2)
	mshgtAddBox(ms.boardBody, 0, stretcherY, 0, apronInsetX*2, 0.024, 0.030)

	// Flanking tabletop komadai piece trays (walnut rimmed with green felt well liners).
	traySize := math.Min(railSideW*0.76, boardD*0.36)
	if traySize < 0.09 {
		traySize = 0.09
	}
	trayX := boardW*0.5 + railSideW*0.5
	trayZ := boardD * 0.22
	trayH := 0.012
	addTableTray := func(tx, tz float64) float64 {
		mshgtAddChamferedSlab(ms.boardBody, tx, tz, tableTopY, tableTopY+trayH, traySize, traySize, 0.002)
		// Green baize felt insert.
		mshgtAddBox(ms.fabric, tx, tableTopY+trayH+0.001, tz, traySize*0.84, 0.002, traySize*0.84)
		// Low walnut rim.
		rw, rh := 0.007, 0.007
		half := traySize * 0.5
		mshgtAddBox(ms.boardBody, tx, tableTopY+trayH+rh*0.5, tz+half-rw*0.5, traySize, rh, rw)
		mshgtAddBox(ms.boardBody, tx, tableTopY+trayH+rh*0.5, tz-half+rw*0.5, traySize, rh, rw)
		mshgtAddBox(ms.boardBody, tx+half-rw*0.5, tableTopY+trayH+rh*0.5, tz, rw, rh, traySize-2*rw)
		mshgtAddBox(ms.boardBody, tx-half+rw*0.5, tableTopY+trayH+rh*0.5, tz, rw, rh, traySize-2*rw)
		return tableTopY + trayH + 0.002
	}
	senteKY := addTableTray(+trayX, +trayZ)
	goteKY := addTableTray(-trayX, -trayZ)

	// Dual-button analog chess clock resting on the left wing (+Z side, angled slightly toward the center).
	clockX := -trayX
	clockZ := +trayZ * 0.85
	clockYaw := math.Pi*0.5 + rng.rangeF(-0.08, 0.08)
	leftPressed := rng.float64() < 0.5
	mshgtAddChessClock(ms.boardBody, ms.clockFace, ms.gridInk, ms.goldAccent, ms.clockRed, clockX, tableTopY, clockZ, clockYaw, leftPressed)

	// Two glazed ceramic Japanese tea mugs (yunomi) on felt coasters at opposite corners.
	mugX := trayX
	mugZ := -trayZ * 1.05
	mshgtAddTeaMug(ms.accentProp, ms.fabric, ms.teaLiquid, +mugX+rng.rangeF(-0.01, 0.01), tableTopY, mugZ+rng.rangeF(-0.01, 0.01))
	mshgtAddTeaMug(ms.accentProp, ms.fabric, ms.teaLiquid, -mugX+rng.rangeF(-0.01, 0.01), tableTopY, -mugZ+rng.rangeF(-0.01, 0.01))

	if opts.Pieces {
		mshgtAddMidGamePieces(
			ms.boxwoodPiece, ms.gridInk,
			0, 0, boardTopY, playW, playD,
			+trayX, +trayZ, senteKY,
			-trayX, -trayZ, goteKY,
			traySize*0.80,
			rng,
		)
	}
}

// ---------------------------------------------------------------------------
// Scene assembly, grounding & GLB export
// ---------------------------------------------------------------------------

func mshgtBuild(opts mshgtOptions) (*scenemodel.Built, mshgtReport, error) {
	ms := mshgtNewMeshes()
	rng := mshgtNewRNG(opts.Seed)

	switch opts.Style {
	case "traditional":
		mshgtBuildTraditional(ms, opts, rng)
	case "castle":
		mshgtBuildCastle(ms, opts, rng)
	case "club":
		mshgtBuildClub(ms, opts, rng)
	default:
		return nil, mshgtReport{}, fmt.Errorf("gen mesh shogitable: unknown style %q", opts.Style)
	}

	// Ground cleanly at Y=0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range ms.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mshgtBuildMaterials(opts)
	type mshgtGroup struct {
		mesh *mshgtSubmesh
		mat  scenemodel.Material
	}
	groups := []mshgtGroup{
		{ms.kayaWood, mats[0]},
		{ms.boardBody, mats[1]},
		{ms.gridInk, mats[2]},
		{ms.boxwoodPiece, mats[3]},
		{ms.fabric, mats[4]},
		{ms.goldAccent, mats[5]},
		{ms.accentProp, mats[6]},
		{ms.clockFace, mats[7]},
		{ms.teaLiquid, mats[8]},
		{ms.clockRed, mats[9]},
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
	node := scene3d.NewNode("shogitable")
	if err := root.AddChild(node); err != nil {
		return nil, mshgtReport{}, fmt.Errorf("gen mesh shogitable: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shogitable": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shogitable",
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
	for i := 0; i < 3; i++ {
		if math.Abs(bMin[i]) < 1e-9 {
			bMin[i] = 0
		}
		if math.Abs(bMax[i]) < 1e-9 {
			bMax[i] = 0
		}
	}

	rep := mshgtReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Pieces:    opts.Pieces,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mshgtWriteGLB(outPath string, opts mshgtOptions) (mshgtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mshgtReport{}, errors.New("gen mesh shogitable: output path is required")
	}

	built, rep, err := mshgtBuild(opts)
	if err != nil {
		return mshgtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mshgtReport{}, fmt.Errorf("gen mesh shogitable: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mshgtReport{}, fmt.Errorf("gen mesh shogitable: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshshogitable-*.tmp")
	if err != nil {
		return mshgtReport{}, fmt.Errorf("gen mesh shogitable: temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return mshgtReport{}, fmt.Errorf("gen mesh shogitable: write %s: %w", outPath, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return mshgtReport{}, fmt.Errorf("gen mesh shogitable: close %s: %w", outPath, err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		_ = os.Remove(tmpName)
		return mshgtReport{}, fmt.Errorf("gen mesh shogitable: rename %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
