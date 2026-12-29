package meshcar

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

const (
	mccrrDefaultStyle = "doubledeck"
	mccrrDefaultSeed  = int64(1)
	mccrrWheelSegs    = 20
	mccrrTubeSegs     = 10
)

var MeshcarcarrierCommand = &clikit.Command{
	Name:    "meshcarcarrier",
	Summary: "Generate procedural double-deck auto-transport car carriers, enclosed motorsport race-car haulers, and low-loader equipment carriers",
	Define:  mccrrDefine,
}

type mccrrOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	ramp   bool
	lit    bool
	seed   int64
}

type mccrrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Ramp      bool       `json:"ramp"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Axles     int        `json:"axles"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mccrrResult struct {
	clikit.Result
	mccrrReport
}

func mccrrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		ramp    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mccrrDefaultStyle, "carrier `style`: doubledeck, motorsport, or lowboy")
	fs.Float64Var(&width, "width", 0, "target overall `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "target overall `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 = style default)")
	fs.BoolVar(&ramp, "ramp", false, "deploy rear hydraulic loading ramps down to ground")
	fs.BoolVar(&lit, "lit", false, "enable glowing headlights, taillights, and amber clearance lights")
	fs.Int64Var(&seed, "seed", mccrrDefaultSeed, "deterministic PRNG `seed` for livery and tie-down variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh carcarrier takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh carcarrier needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "doubledeck", "motorsport", "lowboy":
		default:
			return clikit.Usagef("-style must be doubledeck, motorsport, or lowboy, got %q", style)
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

		opts := mccrrOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			ramp:   ramp,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mccrrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mccrrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcarcarrier"},
			mccrrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, ramp=%t, lit=%t, axles=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Ramp, rep.Lit, rep.Axles, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Submesh & Scene Builder
// ---------------------------------------------------------------------------

type mccrrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mccrrSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, mccrrNormalize3(n))
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mccrrSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	n := mccrrNormalize3(mccrrCross3(mccrrSub3(b, a), mccrrSub3(c, a)))
	i0 := s.addVertex(a, n, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(b, n, math3d.Vec2{X: 1, Y: 0})
	i2 := s.addVertex(c, n, math3d.Vec2{X: 1, Y: 1})
	i3 := s.addVertex(d, n, math3d.Vec2{X: 0, Y: 1})
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mccrrSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addQuad(mccrrV3(x0, y0, z1), mccrrV3(x1, y0, z1), mccrrV3(x1, y1, z1), mccrrV3(x0, y1, z1))
	// -Z back
	s.addQuad(mccrrV3(x1, y0, z0), mccrrV3(x0, y0, z0), mccrrV3(x0, y1, z0), mccrrV3(x1, y1, z0))
	// +X right
	s.addQuad(mccrrV3(x1, y0, z1), mccrrV3(x1, y0, z0), mccrrV3(x1, y1, z0), mccrrV3(x1, y1, z1))
	// -X left
	s.addQuad(mccrrV3(x0, y0, z0), mccrrV3(x0, y0, z1), mccrrV3(x0, y1, z1), mccrrV3(x0, y1, z0))
	// +Y top
	s.addQuad(mccrrV3(x0, y1, z1), mccrrV3(x1, y1, z1), mccrrV3(x1, y1, z0), mccrrV3(x0, y1, z0))
	// -Y bottom
	s.addQuad(mccrrV3(x0, y0, z0), mccrrV3(x1, y0, z0), mccrrV3(x1, y0, z1), mccrrV3(x0, y0, z1))
}

// addBoxBounds adds an axis-aligned box from [x0..x1], [y0..y1], [z0..z1].
func (s *mccrrSubmesh) addBoxBounds(x0, x1, y0, y1, z0, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	s.addBox(0.5*(x0+x1), 0.5*(y0+y1), 0.5*(z0+z1), x1-x0, y1-y0, z1-z0)
}

// addSlopedBox adds a box centered at (cx, cy, cz) pitched around X by pitchRad.
func (s *mccrrSubmesh) addSlopedBox(cx, cy, cz, sx, sy, sz, pitchRad float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		ry := ly*cp - lz*sp
		rz := ly*sp + lz*cp
		return mccrrV3(cx+lx, cy+ry, cz+rz)
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011) // +Z
	s.addQuad(p100, p000, p010, p110) // -Z
	s.addQuad(p101, p100, p110, p111) // +X
	s.addQuad(p000, p001, p011, p010) // -X
	s.addQuad(p011, p111, p110, p010) // +Y
	s.addQuad(p000, p100, p101, p001) // -Y
}

// addPrismX adds a swept prism along X from x0 to x1 with a 2D profile in (y, z) ordered CCW when viewed from +X.
func (s *mccrrSubmesh) addPrismX(x0, x1 float64, profile [][2]float64) {
	n := len(profile)
	if n < 3 {
		return
	}
	// Side quads around perimeter.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		yA, zA := profile[i][0], profile[i][1]
		yB, zB := profile[j][0], profile[j][1]
		s.addQuad(
			mccrrV3(x0, yA, zA),
			mccrrV3(x1, yA, zA),
			mccrrV3(x1, yB, zB),
			mccrrV3(x0, yB, zB),
		)
	}
	// End caps using centroid fan.
	var cy, cz float64
	for _, pt := range profile {
		cy += pt[0]
		cz += pt[1]
	}
	cy /= float64(n)
	cz /= float64(n)

	// +X cap (normal +X)
	cPos := s.addVertex(mccrrV3(x1, cy, cz), mccrrV3(1, 0, 0), math3d.Vec2{X: 0.5, Y: 0.5})
	ringPos := make([]uint32, n)
	for i, pt := range profile {
		ringPos[i] = s.addVertex(mccrrV3(x1, pt[0], pt[1]), mccrrV3(1, 0, 0), math3d.Vec2{X: float32(i) / float32(n), Y: 0})
	}
	for i := 0; i < n; i++ {
		s.indices = append(s.indices, cPos, ringPos[(i+1)%n], ringPos[i])
	}

	// -X cap (normal -X)
	cNeg := s.addVertex(mccrrV3(x0, cy, cz), mccrrV3(-1, 0, 0), math3d.Vec2{X: 0.5, Y: 0.5})
	ringNeg := make([]uint32, n)
	for i, pt := range profile {
		ringNeg[i] = s.addVertex(mccrrV3(x0, pt[0], pt[1]), mccrrV3(-1, 0, 0), math3d.Vec2{X: float32(i) / float32(n), Y: 0})
	}
	for i := 0; i < n; i++ {
		s.indices = append(s.indices, cNeg, ringNeg[i], ringNeg[(i+1)%n])
	}
}

// addTube adds a closed cylinder between p0 and p1 with given radius and radial segment count.
func (s *mccrrSubmesh) addTube(p0, p1 math3d.Vec3, radius float64, segs int) {
	axis := mccrrSub3(p1, p0)
	length := mccrrLen3(axis)
	if length < 1e-6 || radius <= 1e-6 || segs < 3 {
		return
	}
	dir := mccrrScale3(axis, 1.0/length)
	uAxis, vAxis := mccrrBasisFromNormal(dir)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mccrrAdd3(mccrrScale3(uAxis, ca), mccrrScale3(vAxis, sa))
		off := mccrrScale3(radial, radius)
		ring0[i] = s.addVertex(mccrrAdd3(p0, off), radial, math3d.Vec2{X: float32(u), Y: 0})
		ring1[i] = s.addVertex(mccrrAdd3(p1, off), radial, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, ring0[i], ring1[i+1], ring1[i], ring0[i], ring0[i+1], ring1[i+1])
	}

	// Start cap (-dir)
	negDir := mccrrScale3(dir, -1)
	c0 := s.addVertex(p0, negDir, math3d.Vec2{X: 0.5, Y: 0.5})
	cap0 := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		off := mccrrScale3(mccrrAdd3(mccrrScale3(uAxis, ca), mccrrScale3(vAxis, sa)), radius)
		cap0[i] = s.addVertex(mccrrAdd3(p0, off), negDir, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, c0, cap0[(i+1)%segs], cap0[i])
	}

	// End cap (+dir)
	c1 := s.addVertex(p1, dir, math3d.Vec2{X: 0.5, Y: 0.5})
	cap1 := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		off := mccrrScale3(mccrrAdd3(mccrrScale3(uAxis, ca), mccrrScale3(vAxis, sa)), radius)
		cap1[i] = s.addVertex(mccrrAdd3(p1, off), dir, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, c1, cap1[i], cap1[(i+1)%segs])
	}
}

type mccrrMatSlot struct {
	sub *mccrrSubmesh
	mat scenemodel.Material
}

type mccrrSceneBuilder struct {
	slots []*mccrrMatSlot
}

func (b *mccrrSceneBuilder) addSlot(mat scenemodel.Material) *mccrrSubmesh {
	sub := &mccrrSubmesh{}
	b.slots = append(b.slots, &mccrrMatSlot{sub: sub, mat: mat})
	return sub
}

func (b *mccrrSceneBuilder) allSubmeshes() []*mccrrSubmesh {
	out := make([]*mccrrSubmesh, len(b.slots))
	for i, sl := range b.slots {
		out[i] = sl.sub
	}
	return out
}

type mccrrPalette struct {
	cabPaint    *mccrrSubmesh
	accent      *mccrrSubmesh
	galvanized  *mccrrSubmesh
	chrome      *mccrrSubmesh
	chassis     *mccrrSubmesh
	rubber      *mccrrSubmesh
	glass       *mccrrSubmesh
	deckWood    *mccrrSubmesh
	headlight   *mccrrSubmesh
	taillight   *mccrrSubmesh
	amberMarker *mccrrSubmesh
}

func mccrrNewPalette(b *mccrrSceneBuilder, style string, lit bool, rng *mccrrRNG) mccrrPalette {
	var cabRGB, accentRGB [3]float64
	switch style {
	case "doubledeck":
		// Classic highway auto-transport crimson red or cobalt blue cab + silver/safety-yellow trim.
		if rng.nextFloat() < 0.55 {
			cabRGB = [3]float64{0.72 + rng.rangeF(-0.04, 0.04), 0.10, 0.11}
			accentRGB = [3]float64{0.88, 0.88, 0.90}
		} else {
			cabRGB = [3]float64{0.09, 0.24 + rng.rangeF(-0.03, 0.03), 0.58}
			accentRGB = [3]float64{0.92, 0.72, 0.12}
		}
	case "motorsport":
		// Crisp paddock team pearl white + racing crimson/cobalt livery stripe.
		cabRGB = [3]float64{0.93, 0.94, 0.95}
		if rng.nextFloat() < 0.5 {
			accentRGB = [3]float64{0.78, 0.09, 0.12}
		} else {
			accentRGB = [3]float64{0.08, 0.34, 0.74}
		}
	default: // lowboy
		// Heavy-haul industrial safety yellow/orange or dark slate blue + high-vis accent.
		if rng.nextFloat() < 0.6 {
			cabRGB = [3]float64{0.84, 0.52 + rng.rangeF(-0.04, 0.04), 0.07}
			accentRGB = [3]float64{0.16, 0.18, 0.21}
		} else {
			cabRGB = [3]float64{0.14, 0.22, 0.34}
			accentRGB = [3]float64{0.88, 0.62, 0.10}
		}
	}

	headEm := math3d.Vec3{}
	tailEm := math3d.Vec3{}
	amberEm := math3d.Vec3{}
	if lit {
		headEm = math3d.Vec3{X: 2.8, Y: 2.65, Z: 2.35}
		tailEm = math3d.Vec3{X: 2.4, Y: 0.14, Z: 0.10}
		amberEm = math3d.Vec3{X: 2.2, Y: 1.05, Z: 0.08}
	}

	return mccrrPalette{
		cabPaint: b.addSlot(scenemodel.Material{
			Name:      "cab_paint",
			BaseColor: mccrrSRGBVec4(cabRGB[0], cabRGB[1], cabRGB[2]),
			Roughness: 0.24,
			Metallic:  0.28,
		}),
		accent: b.addSlot(scenemodel.Material{
			Name:      "livery_accent",
			BaseColor: mccrrSRGBVec4(accentRGB[0], accentRGB[1], accentRGB[2]),
			Roughness: 0.28,
			Metallic:  0.22,
		}),
		galvanized: b.addSlot(scenemodel.Material{
			Name:      "galvanized_steel",
			BaseColor: mccrrSRGBVec4(0.64, 0.67, 0.70),
			Roughness: 0.38,
			Metallic:  0.80,
		}),
		chrome: b.addSlot(scenemodel.Material{
			Name:      "chrome",
			BaseColor: mccrrSRGBVec4(0.88, 0.90, 0.92),
			Roughness: 0.12,
			Metallic:  0.96,
		}),
		chassis: b.addSlot(scenemodel.Material{
			Name:      "dark_chassis",
			BaseColor: mccrrSRGBVec4(0.14, 0.15, 0.17),
			Roughness: 0.48,
			Metallic:  0.66,
		}),
		rubber: b.addSlot(scenemodel.Material{
			Name:      "rubber_tire",
			BaseColor: mccrrSRGBVec4(0.08, 0.08, 0.09),
			Roughness: 0.88,
			Metallic:  0.02,
		}),
		glass: b.addSlot(scenemodel.Material{
			Name:      "cab_glass",
			BaseColor: mccrrSRGBVec4(0.09, 0.15, 0.21),
			Roughness: 0.08,
			Metallic:  0.14,
		}),
		deckWood: b.addSlot(scenemodel.Material{
			Name:      "deck_wood",
			BaseColor: mccrrSRGBVec4(0.39, 0.27, 0.17),
			Roughness: 0.74,
			Metallic:  0.02,
		}),
		headlight: b.addSlot(scenemodel.Material{
			Name:      "headlight",
			BaseColor: mccrrSRGBVec4(0.95, 0.95, 0.90),
			Roughness: 0.14,
			Metallic:  0.08,
			Emissive:  headEm,
		}),
		taillight: b.addSlot(scenemodel.Material{
			Name:      "taillight",
			BaseColor: mccrrSRGBVec4(0.68, 0.07, 0.07),
			Roughness: 0.18,
			Metallic:  0.06,
			Emissive:  tailEm,
		}),
		amberMarker: b.addSlot(scenemodel.Material{
			Name:      "amber_marker",
			BaseColor: mccrrSRGBVec4(0.86, 0.48, 0.06),
			Roughness: 0.20,
			Metallic:  0.06,
			Emissive:  amberEm,
		}),
	}
}

// ---------------------------------------------------------------------------
// Top-Level Model Builder & GLB Writer
// ---------------------------------------------------------------------------

func mccrrBuildModel(opts mccrrOptions) (*scenemodel.Built, mccrrReport, error) {
	b := &mccrrSceneBuilder{}
	rng := mccrrNewRNG(opts.seed)
	pal := mccrrNewPalette(b, opts.style, opts.lit, rng)

	axles := 0
	switch opts.style {
	case "doubledeck":
		axles = mccrrBuildDoubleDeck(opts, rng, pal)
	case "motorsport":
		axles = mccrrBuildMotorsport(opts, rng, pal)
	case "lowboy":
		axles = mccrrBuildLowboy(opts, rng, pal)
	default:
		return nil, mccrrReport{}, fmt.Errorf("gen mesh carcarrier: unsupported style %q", opts.style)
	}

	mccrrFitScaleAndGround(b.allSubmeshes(), opts.width, opts.depth, opts.height)

	parts := make([]scenemodel.Part, 0, len(b.slots))
	matNames := make([]string, 0, len(b.slots))
	for _, sl := range b.slots {
		if len(sl.sub.positions) == 0 {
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
	nodeName := "carcarrier_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mccrrReport{}, fmt.Errorf("gen mesh carcarrier: build scene graph: %w", err)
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
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	bMin = mccrrCleanVec3(bMin)
	bMax = mccrrCleanVec3(bMax)

	rep := mccrrReport{
		Style:     opts.style,
		Width:     bMax[0] - bMin[0],
		Depth:     bMax[2] - bMin[2],
		Height:    bMax[1] - bMin[1],
		Ramp:      opts.ramp,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Axles:     axles,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mccrrWriteGLB(outPath string, opts mccrrOptions) (mccrrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mccrrReport{}, errors.New("gen mesh carcarrier: output path is required")
	}
	built, rep, err := mccrrBuildModel(opts)
	if err != nil {
		return mccrrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mccrrReport{}, fmt.Errorf("gen mesh carcarrier: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mccrrReport{}, fmt.Errorf("gen mesh carcarrier: mkdir: %w", err)
	}
	if err := mccrrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mccrrReport{}, fmt.Errorf("gen mesh carcarrier: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Shared Truck & Trailer Components
// ---------------------------------------------------------------------------

// mccrrAddWheelPair builds a complete axle with left & right wheel assemblies (single or dual tires)
// resting with tire bottoms exactly at y = 0.
func mccrrAddWheelPair(pal mccrrPalette, z, wheelR, trackHalfW float64, dual bool) {
	axleY := wheelR
	// Solid steel axle tube + central differential housing.
	pal.chassis.addTube(mccrrV3(-trackHalfW+0.12, axleY, z), mccrrV3(trackHalfW-0.12, axleY, z), 0.068, 10)
	pal.chassis.addBox(0, axleY, z, 0.34, 0.24, 0.26)
	// Leaf-spring / airbag suspension mounts.
	for _, sgn := range []float64{-1, 1} {
		sx := sgn * (trackHalfW - 0.52)
		pal.chassis.addBox(sx, axleY+0.14, z, 0.14, 0.24, 0.56)
	}

	tireW := 0.28
	rimR := wheelR * 0.56
	hubR := wheelR * 0.24
	for _, sgn := range []float64{-1, 1} {
		if dual {
			// Outer and inner dual tires with slight gap.
			outerX := sgn * (trackHalfW - tireW*0.5)
			innerX := sgn * (trackHalfW - tireW*1.62)
			mccrrAddTire(pal.rubber, pal.chrome, pal.chassis, outerX, axleY, z, wheelR, rimR, hubR, tireW, sgn > 0, true)
			mccrrAddTire(pal.rubber, pal.chrome, pal.chassis, innerX, axleY, z, wheelR, rimR, hubR, tireW, sgn > 0, false)
		} else {
			wx := sgn * (trackHalfW - tireW*0.5)
			mccrrAddTire(pal.rubber, pal.chrome, pal.chassis, wx, axleY, z, wheelR, rimR, hubR, tireW, sgn > 0, true)
		}
	}
}

func mccrrAddTire(rubber, chrome, chassis *mccrrSubmesh, cx, cy, cz, r, rimR, hubR, w float64, rightSide, showChrome bool) {
	x0, x1 := cx-w*0.5, cx+w*0.5
	rubber.addTube(mccrrV3(x0, cy, cz), mccrrV3(x1, cy, cz), r, mccrrWheelSegs)

	// Rim dish slightly proud on the outer face.
	outX := x0 - 0.015
	inX := x0 + 0.03
	if rightSide {
		outX = x1 + 0.015
		inX = x1 - 0.03
	}
	if showChrome {
		chrome.addTube(mccrrV3(inX, cy, cz), mccrrV3(outX, cy, cz), rimR, 14)
		hubOut := outX - 0.045
		if rightSide {
			hubOut = outX + 0.045
		}
		chrome.addTube(mccrrV3(outX, cy, cz), mccrrV3(hubOut, cy, cz), hubR, 10)
	} else {
		chassis.addTube(mccrrV3(inX, cy, cz), mccrrV3(outX, cy, cz), rimR*0.92, 12)
	}
}

func mccrrAddHydraulicCylinder(pal mccrrPalette, p0, p1 math3d.Vec3, barrelR, rodR float64) {
	mid := mccrrLerpV3(p0, p1, 0.56)
	pal.chassis.addTube(p0, mid, barrelR, 10)
	pal.chrome.addTube(mid, p1, rodR, 10)
	// Clevis end brackets.
	pal.chassis.addBox(float64(p0.X), float64(p0.Y), float64(p0.Z), barrelR*2.4, barrelR*2.4, barrelR*2.4)
	pal.chassis.addBox(float64(p1.X), float64(p1.Y), float64(p1.Z), barrelR*2.2, barrelR*2.2, barrelR*2.2)
}

// mccrrAddRunnerTrack builds parallel left/right galvanized steel car-wheel runner tracks
// with curb flanges, transverse traction cleats, and optional tie-down wheel chocks.
func mccrrAddRunnerTrack(pal mccrrPalette, zRear, zFront, yRear, yFront, trackOffsetX, trackW float64, cleats int, chockZ []float64) {
	dz := zFront - zRear
	dy := yFront - yRear
	length := math.Hypot(dz, dy)
	if length < 0.05 {
		return
	}
	pitch := math.Atan2(dy, dz)
	cz := 0.5 * (zRear + zFront)
	cy := 0.5 * (yRear + yFront)
	deckT := 0.065

	for _, sgn := range []float64{-1, 1} {
		tx := sgn * trackOffsetX
		// Main runner plate.
		pal.galvanized.addSlopedBox(tx, cy, cz, trackW, deckT, length, pitch)
		// Inner and outer raised side curb flanges.
		for _, edge := range []float64{-1, 1} {
			fx := tx + edge*(trackW*0.5-0.025)
			pal.galvanized.addSlopedBox(fx, cy+0.045, cz, 0.045, 0.085, length, pitch)
		}
		// Transverse perforation / traction cleats along the runner.
		if cleats > 0 {
			for i := 0; i < cleats; i++ {
				t := (float64(i) + 0.5) / float64(cleats)
				lz := zRear + t*dz
				ly := yRear + t*dy + deckT*0.5 + 0.012
				pal.chassis.addSlopedBox(tx, ly, lz, trackW-0.08, 0.02, 0.055, pitch)
			}
		}
		// Wheel chocks (triangular-profile stop blocks).
		for _, chz := range chockZ {
			if chz < math.Min(zRear, zFront)+0.15 || chz > math.Max(zRear, zFront)-0.15 {
				continue
			}
			t := (chz - zRear) / dz
			ly := yRear + t*dy + deckT*0.5
			pal.chassis.addBox(tx, ly+0.065, chz, trackW*0.55, 0.13, 0.16)
			pal.accent.addBox(tx, ly+0.13, chz, trackW*0.52, 0.025, 0.10)
		}
	}
}

// mccrrAddFoldingTwinRamps adds twin hinged loading ramps at the rear of a trailer.
// When deployed, the ramp tips touch y = 0 cleanly.
func mccrrAddFoldingTwinRamps(pal mccrrPalette, hingeZ, hingeY, trackOffsetX, trackW, rampLen float64, deployed bool) {
	rampT := 0.065
	if deployed {
		// Compute exact pitch so the bottom edge of the ramp tip touches y = 0.
		drop := hingeY - rampT*0.5
		if drop < 0.05 {
			drop = 0.05
		}
		if rampLen < drop+0.25 {
			rampLen = drop + 0.25
		}
		sinA := drop / rampLen
		cosA := math.Sqrt(math.Max(0.01, 1.0-sinA*sinA))
		pitch := math.Asin(sinA) // +Z rises toward hingeY, -Z descends to ground
		midZ := hingeZ - 0.5*rampLen*cosA
		midY := hingeY - 0.5*rampLen*sinA
		tipZ := hingeZ - rampLen*cosA

		for _, sgn := range []float64{-1, 1} {
			rx := sgn * trackOffsetX
			// Main galvanized ramp plate.
			pal.galvanized.addSlopedBox(rx, midY, midZ, trackW, rampT, rampLen, pitch)
			// Side stiffener rails.
			for _, edge := range []float64{-1, 1} {
				pal.chassis.addSlopedBox(rx+edge*(trackW*0.5-0.022), midY+0.035, midZ, 0.044, 0.09, rampLen, pitch)
			}
			// Traction cleats along ramp.
			const nCleats = 9
			for i := 0; i < nCleats; i++ {
				t := (float64(i) + 0.5) / float64(nCleats)
				cz := hingeZ - t*rampLen*cosA
				cy := hingeY - t*rampLen*sinA + rampT*0.5 + 0.01
				pal.chassis.addSlopedBox(rx, cy, cz, trackW-0.08, 0.02, 0.05, pitch)
			}
			// Ground-contact toe wedge resting at y = 0.
			pal.galvanized.addBoxBounds(rx-trackW*0.5, rx+trackW*0.5, 0.0, 0.05, tipZ-0.14, tipZ+0.04)
			// Hinge knuckles + hydraulic assist cylinder.
			pal.chassis.addTube(mccrrV3(rx-trackW*0.48, hingeY, hingeZ), mccrrV3(rx+trackW*0.48, hingeY, hingeZ), 0.045, 8)
			mccrrAddHydraulicCylinder(
				pal,
				mccrrV3(rx+sgn*0.24, hingeY+0.36, hingeZ+0.35),
				mccrrV3(rx+sgn*0.24, midY+0.12, midZ+0.32*cosA),
				0.036, 0.022,
			)
		}
	} else {
		// Stowed upright at rear with slight forward lean (~6 deg).
		stowedH := math.Min(rampLen, 1.85)
		stowedZ := hingeZ - 0.10
		for _, sgn := range []float64{-1, 1} {
			rx := sgn * trackOffsetX
			pal.galvanized.addBox(rx, hingeY+stowedH*0.5, stowedZ, trackW, stowedH, rampT)
			for _, edge := range []float64{-1, 1} {
				pal.chassis.addBox(rx+edge*(trackW*0.5-0.022), hingeY+stowedH*0.5, stowedZ-0.02, 0.044, stowedH, 0.09)
			}
			// Horizontal cross rungs.
			for i := 1; i <= 6; i++ {
				ry := hingeY + stowedH*float64(i)/7.0
				pal.chassis.addBox(rx, ry, stowedZ-0.035, trackW-0.08, 0.04, 0.03)
			}
			// Hinge knuckles + stowed hydraulic lock cylinder.
			pal.chassis.addTube(mccrrV3(rx-trackW*0.48, hingeY, hingeZ), mccrrV3(rx+trackW*0.48, hingeY, hingeZ), 0.045, 8)
			mccrrAddHydraulicCylinder(
				pal,
				mccrrV3(rx+sgn*0.24, hingeY+0.25, hingeZ+0.32),
				mccrrV3(rx+sgn*0.24, hingeY+0.85, stowedZ+0.02),
				0.034, 0.020,
			)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 1: Double-Deck Highway Auto-Transport Car Carrier (Stinger)
// ---------------------------------------------------------------------------

func mccrrBuildDoubleDeck(opts mccrrOptions, rng *mccrrRNG, pal mccrrPalette) int {
	const (
		wheelR     = 0.50
		trackHalfW = 1.24
		frameY     = 0.88
		frontZ     = 9.10
		rearZ      = -8.90
		cabBackZ   = 3.40
		trailerFZ  = 3.10
		upperDeckY = 2.68
		lowerDeckY = 0.96
	)

	// 1. Tractor chassis rails & stinger fifth-wheel extension.
	for _, sgn := range []float64{-1, 1} {
		pal.chassis.addBoxBounds(sgn*0.42-0.07, sgn*0.42+0.07, frameY-0.14, frameY+0.10, 1.40, frontZ-0.15)
	}
	// Crossmembers & stinger hitch plate behind rear drive axle.
	pal.chassis.addBox(0, frameY-0.02, 2.05, 1.00, 0.16, 0.85)
	pal.chassis.addTube(mccrrV3(0, frameY+0.06, 2.05), mccrrV3(0, frameY+0.18, 2.05), 0.36, 14)

	// Tractor axles: 1 steer axle + 2 tandem drive axles.
	mccrrAddWheelPair(pal, 7.65, wheelR, trackHalfW, false)
	mccrrAddWheelPair(pal, 4.15, wheelR, trackHalfW, true)
	mccrrAddWheelPair(pal, 2.85, wheelR, trackHalfW, true)

	// 2. Low-profile stinger sleeper tractor cab.
	// Front bumper & grille.
	pal.chrome.addBoxBounds(-1.24, 1.24, 0.44, 0.84, frontZ-0.18, frontZ+0.06)
	pal.chassis.addBoxBounds(-1.16, 1.16, 0.48, 0.78, frontZ-0.24, frontZ-0.16)
	// Hood (sloped low-profile conventional nose).
	hoodProfile := [][2]float64{
		{0.92, 6.95},
		{0.92, frontZ - 0.12},
		{1.82, frontZ - 0.18},
		{2.04, 7.05},
	}
	pal.cabPaint.addPrismX(-0.98, 0.98, hoodProfile)
	// Wheel fenders over steer axle.
	for _, sgn := range []float64{-1, 1} {
		pal.cabPaint.addBoxBounds(sgn*0.92, sgn*1.25, 0.92, 1.42, 6.95, frontZ-0.22)
		pal.rubber.addBoxBounds(sgn*0.94, sgn*1.26, 0.24, 0.92, 6.86, 6.94) // mudflap
	}
	// Chrome radiator grille with horizontal slats.
	pal.chrome.addBoxBounds(-0.76, 0.76, 1.02, 1.74, frontZ-0.16, frontZ-0.08)
	for i := 0; i < 6; i++ {
		gy := 1.10 + float64(i)*0.11
		pal.chassis.addBox(0, gy, frontZ-0.075, 1.38, 0.032, 0.03)
	}
	// Headlights & front amber turn signals.
	for _, sgn := range []float64{-1, 1} {
		pal.headlight.addBox(sgn*0.96, 1.12, frontZ-0.10, 0.30, 0.18, 0.08)
		pal.amberMarker.addBox(sgn*1.16, 1.12, frontZ-0.12, 0.09, 0.16, 0.08)
	}

	// Main cab + low sleeper box (kept low at y=2.66 so over-cab headrack fits cleanly above).
	pal.cabPaint.addBoxBounds(-1.14, 1.14, 0.96, 2.66, cabBackZ, 7.02)
	// Livery side accent stripe on cab & hood.
	for _, sgn := range []float64{-1, 1} {
		pal.accent.addBox(sgn*1.148, 1.56, 5.20, 0.02, 0.18, 3.55)
		pal.accent.addBox(sgn*0.988, 1.56, 7.98, 0.02, 0.16, 1.80)
	}
	// Sloped windshield + side cab & sleeper windows.
	pal.glass.addSlopedBox(0, 2.26, 7.00, 2.04, 0.62, 0.08, -0.22)
	for _, sgn := range []float64{-1, 1} {
		pal.glass.addBox(sgn*1.145, 2.24, 6.12, 0.03, 0.56, 1.18)
		pal.glass.addBox(sgn*1.145, 2.24, 4.45, 0.03, 0.44, 0.72)
		// Entry steps & door handle.
		pal.galvanized.addBox(sgn*1.16, 0.62, 6.22, 0.16, 0.05, 0.78)
		pal.chrome.addBox(sgn*1.16, 1.72, 5.75, 0.04, 0.05, 0.18)
		// Side mirrors on chrome arms.
		pal.chrome.addTube(mccrrV3(sgn*1.14, 2.46, 6.72), mccrrV3(sgn*1.38, 2.46, 6.78), 0.018, 6)
		pal.chrome.addTube(mccrrV3(sgn*1.14, 1.98, 6.72), mccrrV3(sgn*1.38, 1.98, 6.78), 0.018, 6)
		pal.chassis.addBox(sgn*1.38, 2.22, 6.78, 0.07, 0.52, 0.18)
		// Cylindrical chrome fuel tanks between steer & drive axles.
		pal.chrome.addTube(mccrrV3(sgn*0.92, 0.72, 4.82), mccrrV3(sgn*0.92, 0.72, 6.55), 0.28, 14)
		// Twin vertical chrome exhaust stacks behind cab.
		pal.chrome.addTube(mccrrV3(sgn*1.04, 0.95, cabBackZ-0.12), mccrrV3(sgn*1.04, 3.12, cabBackZ-0.12), 0.075, 12)
		pal.chrome.addTube(mccrrV3(sgn*1.04, 3.10, cabBackZ-0.12), mccrrV3(sgn*1.16, 3.24, cabBackZ-0.22), 0.072, 10)
	}
	// 5 amber roof clearance lights on cab visor.
	for i := -2; i <= 2; i++ {
		pal.amberMarker.addBox(float64(i)*0.40, 2.70, 6.96, 0.10, 0.06, 0.08)
	}

	// 3. Over-Cab Headrack Structure (car-carrying deck mounted above tractor).
	const (
		hrFrontZ = 9.05
		hrRearZ  = 3.25
		hrFrontY = 2.98
		hrRearY  = 3.16
	)
	// Front bumper-mounted A-frame posts and rear cab-bridge stanchions.
	for _, sgn := range []float64{-1, 1} {
		px := sgn * 1.18
		// Front vertical & angled support tubes.
		pal.cabPaint.addTube(mccrrV3(px, 0.84, frontZ-0.10), mccrrV3(px, hrFrontY, hrFrontZ-0.15), 0.065, mccrrTubeSegs)
		pal.cabPaint.addTube(mccrrV3(px, 0.88, 6.78), mccrrV3(px, hrFrontY+0.06, 7.65), 0.055, mccrrTubeSegs)
		// Rear heavy gantry posts behind sleeper cab.
		pal.cabPaint.addTube(mccrrV3(px, frameY, cabBackZ-0.06), mccrrV3(px, hrRearY, hrRearZ+0.10), 0.075, mccrrTubeSegs)
		pal.cabPaint.addTube(mccrrV3(px, 1.85, cabBackZ-0.06), mccrrV3(px, hrRearY-0.08, 4.95), 0.055, mccrrTubeSegs)
		// Top longitudinal headrack side beams.
		pal.cabPaint.addTube(mccrrV3(px, hrFrontY, hrFrontZ), mccrrV3(px, hrRearY, hrRearZ), 0.068, mccrrTubeSegs)
		// Upper safety side rail.
		pal.accent.addTube(mccrrV3(px, hrFrontY+0.26, hrFrontZ-0.10), mccrrV3(px, hrRearY+0.26, hrRearZ+0.10), 0.032, 8)
		// Hydraulic lift struts on headrack rear.
		mccrrAddHydraulicCylinder(pal, mccrrV3(sgn*1.02, 1.45, cabBackZ-0.06), mccrrV3(sgn*1.02, hrRearY-0.08, 4.25), 0.048, 0.030)
	}
	// Front & rear headrack crossbars.
	pal.cabPaint.addTube(mccrrV3(-1.18, hrFrontY, hrFrontZ), mccrrV3(1.18, hrFrontY, hrFrontZ), 0.062, mccrrTubeSegs)
	pal.cabPaint.addTube(mccrrV3(-1.18, hrRearY, hrRearZ), mccrrV3(1.18, hrRearY, hrRearZ), 0.062, mccrrTubeSegs)
	// Over-cab galvanized wheel runner tracks + chocks.
	mccrrAddRunnerTrack(pal, hrRearZ+0.10, hrFrontZ-0.10, hrRearY, hrFrontY, 0.78, 0.62, 10, []float64{4.35 + rng.rangeF(-0.15, 0.15), 7.90 + rng.rangeF(-0.15, 0.15)})

	// 4. Open Structural Tubular Truss Trailer Frame (2-tier car carrier).
	// Tandem rear trailer axles.
	mccrrAddWheelPair(pal, -6.15, wheelR, trackHalfW, true)
	mccrrAddWheelPair(pal, -7.45, wheelR, trackHalfW, true)

	// Main lower longitudinal chassis beams & side truss rails.
	for _, sgn := range []float64{-1, 1} {
		fx := sgn * 1.22
		// Lower side sill beam.
		pal.cabPaint.addBoxBounds(fx-0.06, fx+0.06, lowerDeckY-0.16, lowerDeckY+0.06, rearZ, trailerFZ)
		// Upper longitudinal truss top chord.
		pal.cabPaint.addTube(mccrrV3(fx, upperDeckY+0.96, rearZ+0.25), mccrrV3(fx, upperDeckY+0.96, trailerFZ-0.15), 0.065, mccrrTubeSegs)
		// Mid-level upper deck support rail.
		pal.cabPaint.addTube(mccrrV3(fx, upperDeckY, rearZ+0.15), mccrrV3(fx, upperDeckY, trailerFZ-0.10), 0.060, mccrrTubeSegs)

		// Vertical stanchions + diagonal Warren truss bracing along both sides.
		const bays = 6
		bayLen := (trailerFZ - 0.15 - (rearZ + 0.25)) / float64(bays)
		for i := 0; i <= bays; i++ {
			bz := rearZ + 0.25 + float64(i)*bayLen
			pal.cabPaint.addTube(mccrrV3(fx, lowerDeckY-0.06, bz), mccrrV3(fx, upperDeckY+0.96, bz), 0.058, mccrrTubeSegs)
			if i < bays {
				nz := bz + bayLen
				if i%2 == 0 {
					pal.cabPaint.addTube(mccrrV3(fx, lowerDeckY+0.04, bz), mccrrV3(fx, upperDeckY+0.92, nz), 0.042, 8)
				} else {
					pal.cabPaint.addTube(mccrrV3(fx, upperDeckY+0.92, bz), mccrrV3(fx, lowerDeckY+0.04, nz), 0.042, 8)
				}
			}
		}

		// Amber side clearance markers along lower rail & upper chord.
		for _, mz := range []float64{-8.40, -5.40, -2.40, 0.60, 2.75} {
			pal.amberMarker.addBox(sgn*1.29, lowerDeckY-0.04, mz, 0.04, 0.07, 0.16)
			pal.amberMarker.addBox(sgn*1.29, upperDeckY+0.96, mz, 0.04, 0.07, 0.16)
		}
		// Rear mudflaps.
		pal.rubber.addBox(sgn*0.92, 0.44, -8.12, 0.62, 0.56, 0.04)
	}

	// Transverse lower chassis crossmembers + rear bumper with taillight clusters.
	for _, cz := range []float64{-8.80, -6.80, -4.40, -2.00, 0.40, 2.80} {
		pal.chassis.addBox(0, lowerDeckY-0.14, cz, 2.38, 0.14, 0.18)
	}
	// Rear underride guard & taillight housings.
	pal.chassis.addBox(0, 0.54, rearZ-0.05, 2.36, 0.14, 0.12)
	for _, sgn := range []float64{-1, 1} {
		pal.taillight.addBox(sgn*1.04, lowerDeckY-0.06, rearZ-0.06, 0.34, 0.14, 0.06)
		pal.amberMarker.addBox(sgn*0.76, lowerDeckY-0.06, rearZ-0.06, 0.14, 0.14, 0.06)
	}

	// 5. Lower & Upper Articulated Runner Decks + Hydraulic Deck Lift Cylinders.
	// Lower deck runner tracks with tie-down chocks.
	lowerChocks := []float64{-7.20 + rng.rangeF(-0.2, 0.2), -3.40 + rng.rangeF(-0.2, 0.2), 0.65 + rng.rangeF(-0.2, 0.2)}
	mccrrAddRunnerTrack(pal, rearZ+0.08, trailerFZ-0.12, lowerDeckY, lowerDeckY, 0.78, 0.64, 22, lowerChocks)

	// Upper deck split into front/mid deck and rear tiltable ramp-bridge section.
	upperSplitZ := -4.40
	upperFrontY := upperDeckY + 0.04 + rng.rangeF(-0.03, 0.03)
	upperRearEndY := upperDeckY - 0.04
	if opts.ramp {
		// Tilt rear upper deck section down toward lower deck for drive-on transition.
		upperRearEndY = lowerDeckY + 0.92
	}
	upperChocks := []float64{-2.80 + rng.rangeF(-0.2, 0.2), 0.80 + rng.rangeF(-0.2, 0.2)}
	mccrrAddRunnerTrack(pal, upperSplitZ, trailerFZ-0.12, upperDeckY, upperFrontY, 0.78, 0.64, 14, upperChocks)
	mccrrAddRunnerTrack(pal, rearZ+0.14, upperSplitZ, upperRearEndY, upperDeckY, 0.78, 0.64, 9, []float64{-6.60})

	// 4 pairs of shiny chrome hydraulic deck lift cylinders along the truss frame.
	cylZ := []float64{2.10, -1.20, -4.40, -7.80}
	for idx, cz := range cylZ {
		topY := upperDeckY
		if idx == 3 {
			topY = upperRearEndY + 0.12
		}
		for _, sgn := range []float64{-1, 1} {
			mccrrAddHydraulicCylinder(
				pal,
				mccrrV3(sgn*1.12, lowerDeckY+0.02, cz+0.32),
				mccrrV3(sgn*1.12, topY-0.04, cz-0.12),
				0.052, 0.032,
			)
		}
	}

	// 6. Twin Folding Rear Loading Ramps (stowed upright or deployed to y = 0).
	mccrrAddFoldingTwinRamps(pal, rearZ, lowerDeckY, 0.78, 0.64, 2.55, opts.ramp)

	return 5 // 1 steer + 2 drive + 2 trailer axles
}

// ---------------------------------------------------------------------------
// Style 2: Enclosed Motorsport Race-Car Transporter Semi-Trailer
// ---------------------------------------------------------------------------

func mccrrBuildMotorsport(opts mccrrOptions, rng *mccrrRNG, pal mccrrPalette) int {
	const (
		wheelR     = 0.50
		trackHalfW = 1.24
		frontZ     = 8.20
		cabBackZ   = 5.15
		trailerFZ  = 4.75
		rearZ      = -8.25
		floorY     = 1.18
		roofY      = 3.92
	)

	// 1. Sleek European / GT Paddock Cab-Over Aero Tractor.
	// Chassis rails & fifth-wheel.
	for _, sgn := range []float64{-1, 1} {
		pal.chassis.addBoxBounds(sgn*0.42-0.07, sgn*0.42+0.07, 0.74, 0.98, 2.50, frontZ-0.12)
	}
	mccrrAddWheelPair(pal, 6.75, wheelR, trackHalfW, false)
	mccrrAddWheelPair(pal, 3.65, wheelR, trackHalfW, true)

	// Aero cab-over body with sloped front nose & roof wind deflector.
	cabProfile := [][2]float64{
		{0.52, cabBackZ},
		{0.52, frontZ},
		{1.65, frontZ + 0.04},
		{3.08, frontZ - 0.24},
		{3.76, cabBackZ + 0.85},
		{roofY - 0.04, cabBackZ},
	}
	pal.cabPaint.addPrismX(-1.24, 1.24, cabProfile)

	// Full aero side skirts between steer and drive axles.
	for _, sgn := range []float64{-1, 1} {
		pal.cabPaint.addBoxBounds(sgn*1.12, sgn*1.25, 0.34, 1.06, 4.30, 6.10)
		// Racing accent stripe continuing from cab nose to rear.
		pal.accent.addBox(sgn*1.252, 1.56, 6.62, 0.02, 0.22, 2.90)
		// Wrap-around side windows & mirrors.
		pal.glass.addBox(sgn*1.25, 2.38, 6.95, 0.03, 0.78, 1.55)
		pal.chrome.addTube(mccrrV3(sgn*1.24, 2.74, 7.68), mccrrV3(sgn*1.44, 2.74, 7.82), 0.020, 6)
		pal.chassis.addBox(sgn*1.44, 2.40, 7.82, 0.08, 0.62, 0.18)
	}
	// Front dark aero grille + chrome slat trim + wide panoramic windshield.
	pal.chassis.addBoxBounds(-0.92, 0.92, 0.76, 1.66, frontZ-0.02, frontZ+0.06)
	for i := 0; i < 4; i++ {
		pal.chrome.addBox(0, 0.94+float64(i)*0.20, frontZ+0.065, 1.72, 0.04, 0.03)
	}
	pal.glass.addSlopedBox(0, 2.42, frontZ-0.08, 2.24, 0.92, 0.08, -0.18)
	// Sleek LED headlight bars & cab-top amber clearance lights.
	for _, sgn := range []float64{-1, 1} {
		pal.headlight.addBox(sgn*0.98, 0.96, frontZ+0.05, 0.42, 0.14, 0.06)
		pal.amberMarker.addBox(sgn*1.18, 1.08, frontZ+0.02, 0.08, 0.12, 0.06)
	}
	for i := -2; i <= 2; i++ {
		pal.amberMarker.addBox(float64(i)*0.44, 3.16, frontZ-0.28, 0.10, 0.06, 0.08)
	}

	// 2. Enclosed Race-Car Transporter Semi-Trailer Box.
	// Tri-axle rear bogie.
	mccrrAddWheelPair(pal, -4.55, wheelR, trackHalfW, true)
	mccrrAddWheelPair(pal, -5.85, wheelR, trackHalfW, true)
	mccrrAddWheelPair(pal, -7.15, wheelR, trackHalfW, true)

	// Main enclosed trailer structure: hollow rear bay so deployed ramp reveals interior deck.
	wallT := 0.12
	// Floor & roof slabs.
	pal.chassis.addBoxBounds(-1.26, 1.26, floorY-0.14, floorY, rearZ, trailerFZ)
	pal.cabPaint.addBoxBounds(-1.26, 1.26, roofY-0.14, roofY, rearZ, trailerFZ)
	// Front bulkhead wall.
	pal.cabPaint.addBoxBounds(-1.26, 1.26, floorY, roofY-0.14, trailerFZ-0.18, trailerFZ)
	// Left & right glossy composite walls.
	for _, sgn := range []float64{-1, 1} {
		if sgn > 0 {
			pal.cabPaint.addBoxBounds(1.26-wallT, 1.26, floorY, roofY-0.14, rearZ, trailerFZ)
		} else {
			pal.cabPaint.addBoxBounds(-1.26, -1.26+wallT, floorY, roofY-0.14, rearZ, trailerFZ)
		}
		// Full-length bold racing livery stripe + thin lower pinstripe.
		pal.accent.addBox(sgn*1.268, 2.32+rng.rangeF(-0.08, 0.08), 0.5*(rearZ+trailerFZ), 0.02, 0.42, trailerFZ-rearZ-0.10)
		pal.accent.addBox(sgn*1.268, 1.88, 0.5*(rearZ+trailerFZ), 0.02, 0.10, trailerFZ-rearZ-0.10)
		// Under-chassis belly storage lockers between tractor and tri-axle bogie.
		pal.cabPaint.addBoxBounds(sgn*0.92, sgn*1.25, 0.36, floorY-0.08, -3.75, 2.60)
		// Locker door seam grooves & chrome T-latches.
		for i := 0; i < 4; i++ {
			lz := -2.95 + float64(i)*1.55
			pal.chassis.addBox(sgn*1.258, 0.74, lz-0.75, 0.02, 0.72, 0.03)
			pal.chrome.addBox(sgn*1.262, 0.72, lz, 0.03, 0.08, 0.14)
		}
		// Side paddock service door near front.
		pal.chassis.addBox(sgn*1.265, 2.24, 3.25, 0.02, 1.86, 0.88)
		pal.chrome.addBox(sgn*1.272, 2.15, 2.94, 0.03, 0.06, 0.14)
		// Amber side clearance lights along lower skirt & roofline.
		for _, mz := range []float64{-7.70, -4.60, -1.50, 1.60, 4.30} {
			pal.amberMarker.addBox(sgn*1.275, 0.48, mz, 0.03, 0.06, 0.16)
			pal.amberMarker.addBox(sgn*1.275, roofY-0.06, mz, 0.03, 0.06, 0.16)
		}
		// Rear mudflap behind tri-axle bogie.
		pal.rubber.addBox(sgn*0.92, 0.44, -7.82, 0.62, 0.56, 0.04)
	}
	// Right-side rooftop awning cassette housing.
	pal.chrome.addBox(1.29, roofY-0.10, -1.60, 0.12, 0.16, 11.40)

	// Interior dual-tier galvanized race-car deck rails (visible when tail-lift ramp deploys).
	mccrrAddRunnerTrack(pal, rearZ+0.15, trailerFZ-0.50, floorY+0.02, floorY+0.02, 0.76, 0.58, 12, nil)
	mccrrAddRunnerTrack(pal, rearZ+0.25, trailerFZ-0.50, floorY+1.42, floorY+1.42, 0.76, 0.58, 10, nil)

	// 3. Upper Observation Balcony / Paddock Viewing Roof Deck.
	const (
		balcRearZ  = -7.85
		balcFrontZ = 0.85
		railTopY   = roofY + 0.82
	)
	// Galvanized non-slip walkway planks on roof.
	pal.galvanized.addBoxBounds(-1.08, 1.08, roofY, roofY+0.05, balcRearZ, balcFrontZ)
	// Perimeter dark steel railing & stanchions.
	for _, sgn := range []float64{-1, 1} {
		rx := sgn * 1.14
		pal.chassis.addTube(mccrrV3(rx, railTopY, balcRearZ), mccrrV3(rx, railTopY, balcFrontZ), 0.026, 8)
		pal.chassis.addTube(mccrrV3(rx, roofY+0.42, balcRearZ), mccrrV3(rx, roofY+0.42, balcFrontZ), 0.020, 8)
		for i := 0; i <= 6; i++ {
			sz := balcRearZ + float64(i)*(balcFrontZ-balcRearZ)/6.0
			pal.chassis.addTube(mccrrV3(rx, roofY, sz), mccrrV3(rx, railTopY, sz), 0.024, 8)
		}
	}
	// Front & rear balcony end rails.
	pal.chassis.addTube(mccrrV3(-1.14, railTopY, balcFrontZ), mccrrV3(1.14, railTopY, balcFrontZ), 0.026, 8)
	pal.chassis.addTube(mccrrV3(-1.14, railTopY, balcRearZ), mccrrV3(1.14, railTopY, balcRearZ), 0.026, 8)
	// Tinted observation glass windbreak at front of balcony.
	pal.glass.addBox(0, roofY+0.42, balcFrontZ, 2.20, 0.72, 0.05)

	// 4. Rear Hydraulic Tail-Lift Ramp & Vertical Chrome Lift Columns.
	for _, sgn := range []float64{-1, 1} {
		// Vertical hydraulic lift columns at rear corners.
		pal.chrome.addTube(mccrrV3(sgn*1.16, floorY-0.10, rearZ-0.06), mccrrV3(sgn*1.16, roofY-0.12, rearZ-0.06), 0.052, 10)
		pal.chassis.addBox(sgn*1.20, floorY-0.25, rearZ-0.08, 0.16, 0.36, 0.16)
		// Vertical LED motorsport taillight bars.
		pal.taillight.addBox(sgn*1.21, 1.85, rearZ-0.08, 0.10, 0.76, 0.06)
	}
	// Rear underride bumper.
	pal.chassis.addBox(0, 0.52, rearZ-0.06, 2.38, 0.14, 0.12)

	if opts.ramp {
		// Full-width hydraulic tail-lift ramp deployed smoothly down to y = 0.
		rampLen := 3.15
		rampT := 0.08
		drop := floorY - rampT*0.5
		sinA := drop / rampLen
		cosA := math.Sqrt(math.Max(0.01, 1.0-sinA*sinA))
		pitch := math.Asin(sinA)
		midZ := rearZ - 0.5*rampLen*cosA
		midY := floorY - 0.5*rampLen*sinA
		tipZ := rearZ - rampLen*cosA

		pal.galvanized.addSlopedBox(0, midY, midZ, 2.26, rampT, rampLen, pitch)
		// Side safety curb rails & transverse traction ribs.
		for _, sgn := range []float64{-1, 1} {
			pal.accent.addSlopedBox(sgn*1.11, midY+0.06, midZ, 0.06, 0.12, rampLen, pitch)
			mccrrAddHydraulicCylinder(
				pal,
				mccrrV3(sgn*1.14, floorY+1.45, rearZ-0.06),
				mccrrV3(sgn*1.10, midY+0.12, midZ+0.35*cosA),
				0.044, 0.028,
			)
		}
		for i := 0; i < 10; i++ {
			t := (float64(i) + 0.5) / 10.0
			pal.chassis.addSlopedBox(0, floorY-t*rampLen*sinA+rampT*0.5+0.01, rearZ-t*rampLen*cosA, 2.12, 0.02, 0.05, pitch)
		}
		// Ground-contact toe flap resting at y = 0.
		pal.galvanized.addBoxBounds(-1.13, 1.13, 0.0, 0.055, tipZ-0.18, tipZ+0.05)
	} else {
		// Closed flush rear tail-lift door with team stripe & chrome lock rods.
		pal.cabPaint.addBoxBounds(-1.14, 1.14, floorY, roofY-0.14, rearZ-0.10, rearZ)
		pal.accent.addBox(0, 2.32, rearZ-0.11, 2.26, 0.42, 0.02)
		for _, sgn := range []float64{-1, 1} {
			pal.chrome.addTube(mccrrV3(sgn*0.42, floorY+0.12, rearZ-0.13), mccrrV3(sgn*0.42, roofY-0.28, rearZ-0.13), 0.022, 8)
		}
	}

	return 5 // 1 steer + 1 drive + 3 trailer axles
}

// ---------------------------------------------------------------------------
// Style 3: Heavy-Duty Stepped Gooseneck Low-Loader Equipment Carrier (Lowboy)
// ---------------------------------------------------------------------------

func mccrrBuildLowboy(opts mccrrOptions, rng *mccrrRNG, pal mccrrPalette) int {
	const (
		wheelR     = 0.52
		trackHalfW = 1.26
		frameY     = 0.92
		frontZ     = 8.75
		cabBackZ   = 3.45
		neckFrontZ = 3.15
		neckDropZ  = 0.75
		wellRearZ  = -4.65
		bridgeRZ   = -7.95
		beaverRZ   = -8.75
		wellDeckY  = 0.68
		bridgeY    = 1.14
		beaverEndY = 0.86
	)

	// 1. Rugged Conventional Long-Nose Heavy-Haul Tractor.
	for _, sgn := range []float64{-1, 1} {
		pal.chassis.addBoxBounds(sgn*0.44-0.08, sgn*0.44+0.08, frameY-0.16, frameY+0.12, 1.25, frontZ-0.10)
	}
	mccrrAddWheelPair(pal, 7.35, wheelR, trackHalfW, false)
	mccrrAddWheelPair(pal, 3.85, wheelR, trackHalfW, true)
	mccrrAddWheelPair(pal, 2.50, wheelR, trackHalfW, true)

	// Heavy steel front bumper + bullbar guard.
	pal.chassis.addBoxBounds(-1.26, 1.26, 0.46, 0.90, frontZ-0.16, frontZ+0.08)
	pal.chrome.addTube(mccrrV3(-1.12, 0.90, frontZ+0.12), mccrrV3(1.12, 0.90, frontZ+0.12), 0.042, 8)
	pal.chrome.addTube(mccrrV3(-1.05, 1.56, frontZ+0.12), mccrrV3(1.05, 1.56, frontZ+0.12), 0.038, 8)
	for _, sgn := range []float64{-1, 1} {
		pal.chrome.addTube(mccrrV3(sgn*0.64, 0.72, frontZ+0.12), mccrrV3(sgn*0.64, 1.58, frontZ+0.12), 0.042, 8)
		pal.chrome.addTube(mccrrV3(sgn*1.08, 0.72, frontZ+0.12), mccrrV3(sgn*1.05, 1.56, frontZ+0.12), 0.038, 8)
	}

	// Squared long-nose hood & heavy fenders.
	pal.cabPaint.addBoxBounds(-0.82, 0.82, 1.02, 2.16, 6.25, frontZ-0.14)
	pal.chrome.addBoxBounds(-0.74, 0.74, 1.08, 2.08, frontZ-0.15, frontZ-0.06)
	for i := 0; i < 7; i++ {
		pal.chassis.addBox(0, 1.18+float64(i)*0.13, frontZ-0.055, 1.36, 0.032, 0.03)
	}
	for _, sgn := range []float64{-1, 1} {
		pal.cabPaint.addBoxBounds(sgn*0.82, sgn*1.26, 0.96, 1.52, 6.45, frontZ-0.22)
		pal.headlight.addBox(sgn*1.04, 1.24, frontZ-0.20, 0.28, 0.18, 0.08)
		pal.amberMarker.addBox(sgn*1.20, 1.24, frontZ-0.22, 0.08, 0.16, 0.08)
		// External chrome air cleaner canisters.
		pal.chrome.addTube(mccrrV3(sgn*0.92, 1.52, 6.48), mccrrV3(sgn*0.92, 2.26, 6.48), 0.15, 12)
	}

	// Tall conventional day/sleeper cab + headache rack.
	pal.cabPaint.addBoxBounds(-1.12, 1.12, 1.00, 3.04, cabBackZ, 6.32)
	pal.glass.addBox(0, 2.52, 6.33, 1.98, 0.68, 0.05)
	// Sun visor + amber roof hazard beacon lightbar.
	pal.chrome.addSlopedBox(0, 2.94, 6.42, 2.22, 0.14, 0.26, 0.24)
	pal.chassis.addBox(0, 3.12, 5.80, 1.24, 0.08, 0.24)
	pal.amberMarker.addBox(0, 3.22, 5.80, 1.16, 0.14, 0.20)
	for _, sgn := range []float64{-1, 1} {
		pal.glass.addBox(sgn*1.125, 2.50, 5.45, 0.03, 0.62, 1.25)
		pal.accent.addBox(sgn*1.128, 1.62, 4.90, 0.02, 0.18, 2.80)
		// Heavy chrome fuel tanks & entry steps.
		pal.chrome.addTube(mccrrV3(sgn*0.92, 0.74, 4.55), mccrrV3(sgn*0.92, 0.74, 6.18), 0.30, 14)
		pal.galvanized.addBox(sgn*1.18, 0.60, 5.55, 0.18, 0.05, 0.85)
		// Tall twin vertical chrome exhaust stacks behind cab.
		pal.chrome.addTube(mccrrV3(sgn*1.06, 0.96, cabBackZ-0.14), mccrrV3(sgn*1.06, 3.55, cabBackZ-0.14), 0.082, 12)
		pal.chrome.addTube(mccrrV3(sgn*1.06, 3.52, cabBackZ-0.14), mccrrV3(sgn*1.18, 3.68, cabBackZ-0.24), 0.078, 10)
		// Side mirrors.
		pal.chrome.addTube(mccrrV3(sgn*1.12, 2.74, 6.08), mccrrV3(sgn*1.38, 2.74, 6.14), 0.020, 6)
		pal.chrome.addTube(mccrrV3(sgn*1.12, 2.18, 6.08), mccrrV3(sgn*1.38, 2.18, 6.14), 0.020, 6)
		pal.chassis.addBox(sgn*1.38, 2.46, 6.14, 0.08, 0.56, 0.18)
	}
	// Heavy headache rack behind cab.
	pal.galvanized.addBoxBounds(-1.16, 1.16, 1.12, 3.02, cabBackZ-0.26, cabBackZ-0.16)
	pal.chassis.addBox(0, 2.08, cabBackZ-0.21, 2.38, 1.92, 0.06)

	// 2. Stepped Hydraulic Detachable Gooseneck.
	// Upper gooseneck beam resting on tractor fifth-wheel, stepping down sharply to the low main deck.
	neckProfile := [][2]float64{
		{1.06, neckFrontZ},
		{1.48, neckFrontZ},
		{1.56, 1.55},
		{0.92, neckDropZ},
		{wellDeckY - 0.14, neckDropZ},
		{wellDeckY - 0.14, 1.15},
		{1.06, 1.75},
	}
	for _, sgn := range []float64{-1, 1} {
		pal.cabPaint.addPrismX(sgn*0.58-0.12, sgn*0.58+0.12, neckProfile)
	}
	// Gooseneck top utility deck plate + hydraulic neck lift cylinders.
	pal.galvanized.addBoxBounds(-0.72, 0.72, 1.48, 1.56, 1.65, neckFrontZ-0.08)
	for _, sgn := range []float64{-1, 1} {
		mccrrAddHydraulicCylinder(pal, mccrrV3(sgn*0.42, 0.94, 1.15), mccrrV3(sgn*0.42, 1.48, 1.65), 0.055, 0.034)
	}

	// 3. Low-Slung Main Equipment Deck (Heavy Steel Perimeter + Oak/Apitone Wood Planks).
	// Heavy welded steel perimeter I-beams & crossmembers.
	for _, sgn := range []float64{-1, 1} {
		pal.cabPaint.addBoxBounds(sgn*1.12, sgn*1.28, wellDeckY-0.26, wellDeckY+0.02, wellRearZ, neckDropZ)
		// Stake pockets & D-ring tie-down brackets along outer rails.
		for i := 0; i < 6; i++ {
			pz := wellRearZ + 0.45 + float64(i)*0.88 + rng.rangeF(-0.04, 0.04)
			pal.chassis.addBox(sgn*1.30, wellDeckY-0.08, pz, 0.08, 0.16, 0.16)
			pal.amberMarker.addBox(sgn*1.31, wellDeckY-0.12, pz+0.26, 0.03, 0.06, 0.14)
		}
	}
	// Longitudinal weathered hardwood planks inlaid across the low deck.
	const numPlanks = 8
	plankSpanW := 2.20
	plankW := plankSpanW/float64(numPlanks) - 0.022
	for i := 0; i < numPlanks; i++ {
		px := -plankSpanW*0.5 + (float64(i)+0.5)*(plankSpanW/float64(numPlanks))
		pal.deckWood.addBoxBounds(px-plankW*0.5, px+plankW*0.5, wellDeckY-0.08, wellDeckY+0.01, wellRearZ+0.04, neckDropZ-0.04)
	}
	// Central galvanized steel spine & transverse deck cross-ribs underneath.
	pal.galvanized.addBoxBounds(-0.22, 0.22, wellDeckY-0.06, wellDeckY+0.025, wellRearZ, neckDropZ)
	for i := 0; i < 7; i++ {
		cz := wellRearZ + 0.30 + float64(i)*0.80
		pal.chassis.addBox(0, wellDeckY-0.18, cz, 2.32, 0.14, 0.14)
	}

	// 4. Rear Tri-Axle Wheel Bridge & Sloped Beaver-Tail Apron.
	mccrrAddWheelPair(pal, -5.35, wheelR*0.92, trackHalfW, true)
	mccrrAddWheelPair(pal, -6.45, wheelR*0.92, trackHalfW, true)
	mccrrAddWheelPair(pal, -7.55, wheelR*0.92, trackHalfW, true)

	// Step-up ramp from low well to rear wheel bridge.
	stepLen := math.Hypot(0.55, bridgeY-wellDeckY)
	stepPitch := math.Atan2(bridgeY-wellDeckY, -0.55)
	pal.galvanized.addSlopedBox(0, 0.5*(wellDeckY+bridgeY)-0.04, wellRearZ-0.25, 2.48, 0.10, stepLen, stepPitch)

	// Rear wheel-bridge deck over tri-axle bogie.
	pal.cabPaint.addBoxBounds(-1.26, 1.26, bridgeY-0.18, bridgeY, bridgeRZ, wellRearZ-0.48)
	pal.galvanized.addBoxBounds(-1.16, 1.16, bridgeY, bridgeY+0.04, bridgeRZ+0.05, wellRearZ-0.52)

	// Sloped beaver-tail rear apron descending from bridgeY to beaverEndY.
	btDZ := bridgeRZ - beaverRZ
	btDY := bridgeY - beaverEndY
	btLen := math.Hypot(btDZ, btDY)
	btPitch := math.Atan2(btDY, btDZ)
	pal.cabPaint.addSlopedBox(0, 0.5*(bridgeY+beaverEndY)-0.06, 0.5*(bridgeRZ+beaverRZ), 2.48, 0.16, btLen, btPitch)
	pal.galvanized.addSlopedBox(0, 0.5*(bridgeY+beaverEndY)+0.03, 0.5*(bridgeRZ+beaverRZ), 2.34, 0.04, btLen, btPitch)

	// Rear taillights & mudflaps at beaver-tail.
	for _, sgn := range []float64{-1, 1} {
		pal.taillight.addBox(sgn*1.04, beaverEndY-0.08, beaverRZ-0.06, 0.30, 0.12, 0.06)
		pal.amberMarker.addBox(sgn*0.76, beaverEndY-0.08, beaverRZ-0.06, 0.12, 0.12, 0.06)
		pal.rubber.addBox(sgn*0.94, 0.38, -8.15, 0.64, 0.50, 0.04)
	}

	// 5. Twin Heavy-Duty Beaver-Tail Folding Ramps (stowed upright or deployed to y = 0).
	mccrrAddFoldingTwinRamps(pal, beaverRZ, beaverEndY, 0.78, 0.72, 2.35, opts.ramp)

	return 6 // 1 steer + 2 drive + 3 lowboy trailer axles
}

// ---------------------------------------------------------------------------
// Scaling, Grounding, PRNG, Math & Atomic File Helpers
// ---------------------------------------------------------------------------

func mccrrFitScaleAndGround(subs []*mccrrSubmesh, targetW, targetD, targetH float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, sub := range subs {
		for _, p := range sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 && curW > 1e-8 {
		sx = targetW / curW
	}
	if targetH > 0 && curH > 1e-8 {
		sy = targetH / curH
	}
	if targetD > 0 && curD > 1e-8 {
		sz = targetD / curD
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sub := range subs {
		for i, p := range sub.positions {
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			sub.normals[i] = mccrrNormalize3(mccrrV3(
				float64(n.X)*invSX,
				float64(n.Y)*invSY,
				float64(n.Z)*invSZ,
			))
		}
	}
}

type mccrrRNG struct {
	state uint64
}

func mccrrNewRNG(seed int64) *mccrrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mccrrRNG{state: s}
}

func (r *mccrrRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mccrrRNG) nextFloat() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mccrrRNG) rangeF(lo, hi float64) float64 {
	return lo + r.nextFloat()*(hi-lo)
}

func mccrrV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mccrrAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mccrrSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mccrrScale3(a math3d.Vec3, s float64) math3d.Vec3 {
	sf := float32(s)
	return math3d.Vec3{X: a.X * sf, Y: a.Y * sf, Z: a.Z * sf}
}

func mccrrLerpV3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	tf := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*tf,
		Y: a.Y + (b.Y-a.Y)*tf,
		Z: a.Z + (b.Z-a.Z)*tf,
	}
}

func mccrrDot3(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mccrrCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mccrrLen3(v math3d.Vec3) float64 {
	return math.Sqrt(mccrrDot3(v, v))
}

func mccrrNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := mccrrLen3(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mccrrBasisFromNormal(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mccrrV3(0, 1, 0)
	if math.Abs(mccrrDot3(n, up)) > 0.92 {
		up = mccrrV3(1, 0, 0)
	}
	u := mccrrNormalize3(mccrrCross3(up, n))
	v := mccrrNormalize3(mccrrCross3(n, u))
	return u, v
}

func mccrrSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mccrrSRGBVec4(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mccrrSRGBToLinear(r),
		Y: mccrrSRGBToLinear(g),
		Z: mccrrSRGBToLinear(b),
		W: 1.0,
	}
}

func mccrrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mccrrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcarcarrier-*.tmp")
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
