package meshgr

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
	mgrmillDefaultStyle = "millstone"
	mgrmillDefaultSeed  = int64(1)
	mgrmillMinDim       = 0.4
	mgrmillMaxDim       = 6.0
)

var MeshgrainmillCommand = &clikit.Command{
	Name:    "meshgrainmill",
	Summary: "Generate procedural medieval millstone, rotary quern, and cast-iron roller grain mill GLBs",
	Define:  mgrmillDefine,
}

type mgrmillOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Props  bool
	Seed   int64
}

type mgrmillReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgrmillResult struct {
	clikit.Result
	mgrmillReport
}

func mgrmillDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgrmillDefaultStyle, "grain mill `style`: millstone, quern, or roller")
	fs.Float64Var(&width, "width", 0, "overall footprint `width` in meters (0 uses style default; range 0.4..6.0)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint `depth` in meters (0 uses style default; range 0.4..6.0)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses style default; range 0.4..6.0)")
	fs.BoolVar(&props, "props", true, "include canvas flour sacks, wooden scoop, grain bowl, and spilled flour dust")
	fs.Int64Var(&seed, "seed", mgrmillDefaultSeed, "deterministic PRNG `seed` for flour sack posture and prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh grainmill takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh grainmill needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mgrmillValidStyle(styleNorm) {
			return clikit.Usagef("-style must be millstone, quern, or roller, got %q", style)
		}

		if err := mgrmillValidateDim("-width", width); err != nil {
			return err
		}
		if err := mgrmillValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mgrmillValidateDim("-height", height); err != nil {
			return err
		}

		opts := mgrmillOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mgrmillWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrmillResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshgrainmill"},
			mgrmillReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgrmillValidStyle(s string) bool {
	switch s {
	case "millstone", "quern", "roller":
		return true
	default:
		return false
	}
}

func mgrmillValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || (v > 0 && (v < mgrmillMinDim || v > mgrmillMaxDim)) {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", name, mgrmillMinDim, mgrmillMaxDim, v)
	}
	return nil
}

func mgrmillDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "quern":
		return 1.35, 0.95, 1.20
	case "roller":
		return 1.45, 1.15, 1.95
	default:
		return 1.85, 1.65, 2.15
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mgrmillRNG struct {
	state uint64
}

func mgrmillNewRNG(seed int64) *mgrmillRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgrmillRNG{state: s}
}

func (r *mgrmillRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgrmillRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgrmillRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Buckets & Submesh Builder
// -----------------------------------------------------------------------------

type mgrmillSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgrmillSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgrmillNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgrmillSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgrmillSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mgrmillMats struct {
	stone   *mgrmillSubmesh
	oak     *mgrmillSubmesh
	darkOak *mgrmillSubmesh
	burlap  *mgrmillSubmesh
	flour   *mgrmillSubmesh
	grain   *mgrmillSubmesh
	iron    *mgrmillSubmesh
	brass   *mgrmillSubmesh
	leather *mgrmillSubmesh
}

func mgrmillNewMats() *mgrmillMats {
	return &mgrmillMats{
		stone:   &mgrmillSubmesh{},
		oak:     &mgrmillSubmesh{},
		darkOak: &mgrmillSubmesh{},
		burlap:  &mgrmillSubmesh{},
		flour:   &mgrmillSubmesh{},
		grain:   &mgrmillSubmesh{},
		iron:    &mgrmillSubmesh{},
		brass:   &mgrmillSubmesh{},
		leather: &mgrmillSubmesh{},
	}
}

func (m *mgrmillMats) all() []*mgrmillSubmesh {
	return []*mgrmillSubmesh{
		m.stone, m.oak, m.darkOak, m.burlap, m.flour, m.grain, m.iron, m.brass, m.leather,
	}
}

func mgrmillSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mgrmillHexColor(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: mgrmillSRGBToLinear(float64(r) / 255.0),
		Y: mgrmillSRGBToLinear(float64(g) / 255.0),
		Z: mgrmillSRGBToLinear(float64(b) / 255.0),
		W: 1.0,
	}
}

// -----------------------------------------------------------------------------
// Build Pipeline
// -----------------------------------------------------------------------------

func mgrmillBuild(opts mgrmillOptions) (*scenemodel.Built, mgrmillReport, error) {
	if !mgrmillValidStyle(opts.Style) {
		return nil, mgrmillReport{}, fmt.Errorf("gen mesh grainmill: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mgrmillDefaultDims(opts.Style)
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

	mats := mgrmillNewMats()
	rng := mgrmillNewRNG(opts.Seed)

	switch opts.Style {
	case "millstone":
		mgrmillBuildMillstone(mats, rng, opts.Props)
	case "quern":
		mgrmillBuildQuern(mats, rng, opts.Props)
	case "roller":
		mgrmillBuildRoller(mats, rng, opts.Props)
	}

	// Normalize bounds to target width/depth/height and ground cleanly at y=0.
	mgrmillFitAndGround(mats.all(), targetW, targetD, targetH)

	type matDef struct {
		sub *mgrmillSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.stone,
			mat: scenemodel.Material{
				Name:      "granite_millstone",
				BaseColor: mgrmillHexColor(0x8a, 0x87, 0x7f),
				Metallic:  0.0,
				Roughness: 0.88,
			},
		},
		{
			sub: mats.oak,
			mat: scenemodel.Material{
				Name:      "aged_oak_timber",
				BaseColor: mgrmillHexColor(0x78, 0x54, 0x34),
				Metallic:  0.0,
				Roughness: 0.78,
			},
		},
		{
			sub: mats.darkOak,
			mat: scenemodel.Material{
				Name:      "dark_oak_trim",
				BaseColor: mgrmillHexColor(0x4e, 0x35, 0x20),
				Metallic:  0.0,
				Roughness: 0.82,
			},
		},
		{
			sub: mats.burlap,
			mat: scenemodel.Material{
				Name:      "burlap_flour_sack",
				BaseColor: mgrmillHexColor(0xbd, 0xa2, 0x76),
				Metallic:  0.0,
				Roughness: 0.94,
			},
		},
		{
			sub: mats.flour,
			mat: scenemodel.Material{
				Name:      "white_flour_dust",
				BaseColor: mgrmillHexColor(0xf2, 0xee, 0xe2),
				Metallic:  0.0,
				Roughness: 0.96,
			},
		},
		{
			sub: mats.grain,
			mat: scenemodel.Material{
				Name:      "golden_wheat_grain",
				BaseColor: mgrmillHexColor(0xd2, 0xa6, 0x49),
				Metallic:  0.0,
				Roughness: 0.86,
			},
		},
		{
			sub: mats.iron,
			mat: scenemodel.Material{
				Name:      "forged_cast_iron",
				BaseColor: mgrmillHexColor(0x28, 0x2c, 0x31),
				Metallic:  0.78,
				Roughness: 0.46,
			},
		},
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "burnished_brass_trim",
				BaseColor: mgrmillHexColor(0xc8, 0x9e, 0x3e),
				Metallic:  0.88,
				Roughness: 0.28,
			},
		},
		{
			sub: mats.leather,
			mat: scenemodel.Material{
				Name:      "oiled_leather_strap",
				BaseColor: mgrmillHexColor(0x5c, 0x39, 0x1e),
				Metallic:  0.0,
				Roughness: 0.74,
			},
		},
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("grainmill")
	if err := root.AddChild(node); err != nil {
		return nil, mgrmillReport{}, fmt.Errorf("gen mesh grainmill: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grainmill": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "grainmill",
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

	rep := mgrmillReport{
		Style:     opts.Style,
		Width:     mgrmillCleanZero(bMax[0] - bMin[0]),
		Depth:     mgrmillCleanZero(bMax[2] - bMin[2]),
		Height:    mgrmillCleanZero(bMax[1] - bMin[1]),
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgrmillCleanVec3(bMin),
		BoundsMax: mgrmillCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrmillFitAndGround(subs []*mgrmillSubmesh, targetW, targetD, targetH float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	count := 0
	for _, s := range subs {
		for _, p := range s.positions {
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
			count++
		}
	}
	if count == 0 {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx, ny, nz := mgrmillNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

// -----------------------------------------------------------------------------
// Style 1: Medieval Gristmill Stone-Burr Millstone Vat & Overhead Hopper
// -----------------------------------------------------------------------------

func mgrmillBuildMillstone(mats *mgrmillMats, rng *mgrmillRNG, includeProps bool) {
	// Heavy oak hurst frame supporting the millstones.
	frameW := 1.24
	frameD := 1.24
	deckY := 0.66
	postW := 0.11

	// Four mortised corner posts with chamfered base plinths.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (frameW*0.5 - postW*0.5)
			pz := sz * (frameD*0.5 - postW*0.5)
			mgrmillAddBox(mats.oak, px, deckY*0.5, pz, postW, deckY, postW)
			mgrmillAddBox(mats.darkOak, px, 0.035, pz, postW+0.03, 0.07, postW+0.03)
		}
	}

	// Lower tie-beams and upper ledger beams around perimeter.
	spanX := frameW - postW*1.6
	spanZ := frameD - postW*1.6
	for _, sz := range []float64{-1, 1} {
		pz := sz * (frameD*0.5 - postW*0.5)
		mgrmillAddBox(mats.oak, 0, 0.16, pz, spanX, 0.09, 0.08)
		mgrmillAddBox(mats.oak, 0, deckY-0.06, pz, spanX, 0.10, 0.09)
		// Diagonal knee braces.
		for _, sx := range []float64{-1, 1} {
			x0 := sx * (frameW*0.5 - postW)
			x1 := sx * (frameW*0.5 - postW - 0.24)
			mgrmillAddOrientedCylinder(mats.darkOak, [3]float64{x0, 0.36, pz}, [3]float64{x1, deckY - 0.08, pz}, 0.032, 8, true)
		}
	}
	for _, sx := range []float64{-1, 1} {
		px := sx * (frameW*0.5 - postW*0.5)
		mgrmillAddBox(mats.oak, px, 0.16, 0, 0.08, 0.09, spanZ)
		mgrmillAddBox(mats.oak, px, deckY-0.06, 0, 0.09, 0.10, spanZ)
	}

	// Central bridge-tree beam and vertical iron main drive shaft underneath.
	mgrmillAddBox(mats.darkOak, 0, 0.20, 0, frameW-0.14, 0.10, 0.13)
	mgrmillAddCylinder(mats.iron, 0, 0.22, 0, 0.055, 0.055, 0.96, 16, true, true)
	// Cast-iron lantern pinion gear under the deck.
	mgrmillAddCylinder(mats.iron, 0, 0.32, 0, 0.22, 0.22, 0.04, 18, true, true)
	mgrmillAddCylinder(mats.iron, 0, 0.48, 0, 0.22, 0.22, 0.04, 18, true, true)
	for i := 0; i < 10; i++ {
		ang := 2 * math.Pi * float64(i) / 10.0
		rx := math.Cos(ang) * 0.175
		rz := math.Sin(ang) * 0.175
		mgrmillAddCylinder(mats.darkOak, rx, 0.35, rz, 0.018, 0.018, 0.14, 8, true, true)
	}

	// Heavy planked oak mill deck.
	plankCount := 7
	plankW := (frameW + 0.08) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -(frameW+0.08)*0.5 + (float64(i)+0.5)*plankW
		mgrmillAddBox(mats.oak, px, deckY+0.025, 0, plankW-0.008, 0.05, frameD+0.08)
	}

	// Millstone bedstone + wooden stave vat (tun) + grooved granite runner stone.
	vatBaseY := deckY + 0.05
	stoneR := 0.48
	bedH := 0.15
	runnerH := 0.19

	// Stationary lower granite bedstone.
	mgrmillAddCylinder(mats.stone, 0, vatBaseY, 0, stoneR, stoneR, bedH, 28, true, true)

	// Open-top wooden stave vat (tun) encircling the bedstone and lower skirt of the runner stone,
	// leaving the grooved upper runner stone proudly exposed above the rim.
	vatR := stoneR + 0.065
	vatH := bedH + 0.11
	staveCount := 24
	staveW := 2.0 * math.Pi * vatR / float64(staveCount)
	for i := 0; i < staveCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(staveCount)
		// Leave a narrow chute gap at the front (+Z, ang around pi/2).
		if math.Abs(ang-math.Pi*0.5) < 0.22 {
			continue
		}
		sx := math.Cos(ang) * vatR
		sz := math.Sin(ang) * vatR
		mgrmillAddRotatedBox(mats.oak, sx, vatBaseY+vatH*0.5, sz, 0.036, vatH, staveW*0.92, 0, -ang, 0)
	}
	// Two forged iron hoops binding the stave vat.
	for _, hy := range []float64{vatBaseY + 0.055, vatBaseY + vatH - 0.045} {
		mgrmillAddTorus(mats.iron, [3]float64{0, hy, 0}, [3]float64{0, 1, 0}, vatR+0.022, 0.013, 32, 8)
	}

	// Upper grooved granite runner stone with radial furrows, iron outer band, and central eye.
	runnerY := vatBaseY + bedH + 0.012
	mgrmillAddGroovedMillstone(mats.stone, 0, runnerY, 0, stoneR-0.005, 0.105, runnerH, 28, 12)
	// Forged iron hoop band around the runner stone circumference.
	mgrmillAddTorus(mats.iron, [3]float64{0, runnerY + runnerH*0.5, 0}, [3]float64{0, 1, 0}, stoneR-0.002, 0.014, 32, 8)
	// Iron rynd cross-bar inside the runner eye.
	mgrmillAddBox(mats.iron, 0, runnerY+runnerH-0.04, 0, 0.19, 0.028, 0.038)
	mgrmillAddBox(mats.iron, 0, runnerY+runnerH-0.04, 0, 0.038, 0.028, 0.19)
	// Flour dust collar in the narrow gap around the millstone vat rim.
	mgrmillAddTorus(mats.flour, [3]float64{0, vatBaseY + vatH + 0.004, 0}, [3]float64{0, 1, 0}, stoneR+0.03, 0.022, 24, 8)

	// Overhead timber horse-frame supporting the wooden grain hopper.
	horseTopY := runnerY + runnerH + 0.44
	horseBaseY := vatBaseY
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := [3]float64{sx * 0.57, horseBaseY, sz * 0.52}
			p1 := [3]float64{sx * 0.36, horseTopY, sz * 0.34}
			mgrmillAddOrientedCylinder(mats.oak, p0, p1, 0.036, 8, true)
		}
	}
	// Upper horse-frame rails cradling the hopper.
	for _, sz := range []float64{-1, 1} {
		mgrmillAddBox(mats.oak, 0, horseTopY, sz*0.34, 0.80, 0.06, 0.06)
	}
	for _, sx := range []float64{-1, 1} {
		mgrmillAddBox(mats.oak, sx*0.36, horseTopY, 0, 0.06, 0.06, 0.76)
	}

	// Inverted truncated-pyramid wooden grain hopper.
	hopperBotY := horseTopY - 0.10
	hopperH := 0.56
	mgrmillAddPyramidalFrustum(mats.oak, 0, hopperBotY, 0, 0.17, 0.17, 0.72, 0.72, hopperH, 0.032)
	// Dark oak hopper rim molding and corner straps.
	rimY := hopperBotY + hopperH
	mgrmillAddBox(mats.darkOak, 0, rimY+0.02, 0.36, 0.78, 0.045, 0.045)
	mgrmillAddBox(mats.darkOak, 0, rimY+0.02, -0.36, 0.78, 0.045, 0.045)
	mgrmillAddBox(mats.darkOak, 0.36, rimY+0.02, 0, 0.045, 0.045, 0.72)
	mgrmillAddBox(mats.darkOak, -0.36, rimY+0.02, 0, 0.045, 0.045, 0.72)
	// Golden wheat grain heaped inside the hopper.
	mgrmillAddPyramidalFrustum(mats.grain, 0, hopperBotY+0.34, 0, 0.44, 0.44, 0.62, 0.62, 0.16, 0)
	mgrmillAddLathe(mats.grain, 0, hopperBotY+0.50, 0, [][2]float64{
		{0.30, 0.0},
		{0.22, 0.045},
		{0.10, 0.075},
		{0.001, 0.085},
	}, 16, false, false)

	// Sloped wooden grain feed shoe (shaker trough) under hopper mouth.
	shoeY := runnerY + runnerH + 0.17
	mgrmillAddRotatedBox(mats.darkOak, 0, shoeY, 0.03, 0.15, 0.022, 0.32, 0.24, 0, 0)
	mgrmillAddRotatedBox(mats.darkOak, -0.072, shoeY+0.028, 0.03, 0.018, 0.06, 0.32, 0.24, 0, 0)
	mgrmillAddRotatedBox(mats.darkOak, 0.072, shoeY+0.028, 0.03, 0.018, 0.06, 0.32, 0.24, 0, 0)
	// Damsel iron shaker rod & wooden adjustment cord post.
	mgrmillAddCylinder(mats.iron, 0, runnerY+runnerH-0.02, 0, 0.022, 0.022, 0.28, 10, true, true)
	mgrmillAddOrientedCylinder(mats.leather, [3]float64{0, shoeY + 0.03, 0.16}, [3]float64{0.34, horseTopY, 0.34}, 0.008, 6, true)

	// Angled front flour discharge chute emerging from the vat (+Z).
	chuteMidY := vatBaseY + 0.03
	chuteMidZ := vatR + 0.21
	mgrmillAddRotatedBox(mats.oak, 0, chuteMidY, chuteMidZ, 0.22, 0.024, 0.46, 0.36, 0, 0)
	mgrmillAddRotatedBox(mats.darkOak, -0.105, chuteMidY+0.038, chuteMidZ, 0.022, 0.085, 0.46, 0.36, 0, 0)
	mgrmillAddRotatedBox(mats.darkOak, 0.105, chuteMidY+0.038, chuteMidZ, 0.022, 0.085, 0.46, 0.36, 0, 0)
	// White flour stream coating the inside of the chute.
	mgrmillAddRotatedBox(mats.flour, 0, chuteMidY+0.018, chuteMidZ+0.02, 0.16, 0.018, 0.40, 0.36, 0, 0)

	if includeProps {
		// Open upright canvas flour sack catching flour beneath the discharge chute.
		sackZ := chuteMidZ + 0.22
		mgrmillAddOpenFlourSack(mats, 0, 0, sackZ, 0.21, 0.52, rng.rangeF(-0.15, 0.15))

		// Plump tied burlap flour sack leaning near the right-front corner.
		s1X := 0.76 + rng.rangeF(-0.04, 0.05)
		s1Z := 0.32 + rng.rangeF(-0.06, 0.06)
		mgrmillAddTiedFlourSack(mats, s1X, 0, s1Z, 0.20, 0.56, rng.rangeF(0.0, math.Pi*2))

		// Second slumped tied burlap sack on the left side.
		s2X := -0.78 + rng.rangeF(-0.05, 0.04)
		s2Z := 0.18 + rng.rangeF(-0.08, 0.08)
		mgrmillAddTiedFlourSack(mats, s2X, 0, s2Z, 0.19, 0.48, rng.rangeF(0.0, math.Pi*2))

		// Wooden grain scoop resting atop the front edge of the mill deck.
		scoopX := 0.44 + rng.rangeF(-0.03, 0.03)
		mgrmillAddWoodenScoop(mats, scoopX, vatBaseY+0.015, 0.56, rng.rangeF(0.25, 0.55))

		// Spilled white flour dust mounds around the chute & open sack.
		mgrmillAddFlourMound(mats.flour, 0.04, 0, sackZ+0.20, 0.24, 0.035)
		mgrmillAddFlourMound(mats.flour, -0.18, 0, sackZ+0.08, 0.16, 0.025)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Rustic Village Hand-Turned Rotary Stone Quern on Oak Trestle Table
// -----------------------------------------------------------------------------

func mgrmillBuildQuern(mats *mgrmillMats, rng *mgrmillRNG, includeProps bool) {
	tableW := 1.28
	tableD := 0.84
	tableTopY := 0.78
	topThick := 0.065

	// Heavy oak slab tabletop (3 thick planks with end breadboard cleats).
	plankD := (tableD - 0.02) / 3.0
	for i := 0; i < 3; i++ {
		pz := -tableD*0.5 + 0.01 + (float64(i)+0.5)*plankD
		mgrmillAddBox(mats.oak, 0, tableTopY-topThick*0.5, pz, tableW-0.12, topThick, plankD-0.008)
	}
	for _, sx := range []float64{-1, 1} {
		mgrmillAddBox(mats.darkOak, sx*(tableW*0.5-0.035), tableTopY-topThick*0.5, 0, 0.07, topThick+0.006, tableD)
	}

	// Twin splayed oak trestle legs with bottom sled feet and mortised stretcher.
	legSpanX := tableW*0.5 - 0.20
	legTopY := tableTopY - topThick
	for _, sx := range []float64{-1, 1} {
		lx := sx * legSpanX
		// Horizontal sled foot resting on ground.
		mgrmillAddBox(mats.darkOak, lx, 0.04, 0, 0.10, 0.08, tableD-0.06)
		// Upper cross cleat under tabletop.
		mgrmillAddBox(mats.darkOak, lx, legTopY-0.035, 0, 0.09, 0.07, tableD-0.10)
		// Twin splayed A-frame trestle legs.
		mgrmillAddOrientedCylinder(mats.oak, [3]float64{lx, 0.06, -tableD*0.5 + 0.12}, [3]float64{lx, legTopY - 0.02, -0.14}, 0.044, 8, true)
		mgrmillAddOrientedCylinder(mats.oak, [3]float64{lx, 0.06, tableD*0.5 - 0.12}, [3]float64{lx, legTopY - 0.02, 0.14}, 0.044, 8, true)
		// Center vertical trestle post.
		mgrmillAddBox(mats.oak, lx, legTopY*0.5, 0, 0.075, legTopY-0.08, 0.095)
	}
	// Heavy mortised stretcher beam with wedged tenons protruding past legs.
	mgrmillAddBox(mats.darkOak, 0, 0.28, 0, tableW-0.18, 0.085, 0.075)
	for _, sx := range []float64{-1, 1} {
		mgrmillAddBox(mats.oak, sx*(legSpanX+0.085), 0.28, 0, 0.028, 0.14, 0.032)
		// Diagonal knee braces from stretcher to tabletop center.
		mgrmillAddOrientedCylinder(mats.oak, [3]float64{sx * (legSpanX - 0.04), 0.30, 0}, [3]float64{sx * 0.18, legTopY - 0.02, 0}, 0.032, 8, true)
	}

	// Circular wooden flour catch-tray mounted on the tabletop (shifted slightly left of center).
	quernX := -0.14
	quernZ := 0.0
	trayR := 0.31
	trayH := 0.055
	mgrmillAddCylinder(mats.darkOak, quernX, tableTopY, quernZ, trayR, trayR, 0.018, 28, true, true)
	// Stave rim around catch-tray with front flour spout notch.
	rimSegs := 20
	for i := 0; i < rimSegs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(rimSegs)
		if math.Abs(ang-math.Pi*0.5) < 0.25 {
			continue
		}
		rx := quernX + math.Cos(ang)*(trayR-0.014)
		rz := quernZ + math.Sin(ang)*(trayR-0.014)
		mgrmillAddRotatedBox(mats.darkOak, rx, tableTopY+trayH*0.5, rz, 0.026, trayH, 0.095, 0, -ang, 0)
	}
	// Front flour spout lip.
	mgrmillAddRotatedBox(mats.darkOak, quernX, tableTopY+0.016, quernZ+trayR+0.045, 0.12, 0.018, 0.12, 0.18, 0, 0)

	// Rotary granite quern millstones.
	stoneR := 0.245
	bedY := tableTopY + 0.018
	bedH := 0.095
	mgrmillAddCylinder(mats.stone, quernX, bedY, quernZ, stoneR, stoneR-0.005, bedH, 26, true, true)

	runnerY := bedY + bedH + 0.006
	runnerH := 0.115
	mgrmillAddGroovedMillstone(mats.stone, quernX, runnerY, quernZ, stoneR-0.008, 0.068, runnerH, 26, 10)
	// Iron reinforcing collar around runner stone.
	mgrmillAddTorus(mats.iron, [3]float64{quernX, runnerY + runnerH*0.55, quernZ}, [3]float64{0, 1, 0}, stoneR-0.006, 0.009, 28, 8)
	// Wooden central pivot spindle and grain inside the funnel eye.
	mgrmillAddCylinder(mats.darkOak, quernX, bedY+bedH-0.01, quernZ, 0.018, 0.014, runnerH+0.04, 10, true, true)
	mgrmillAddCylinder(mats.grain, quernX, runnerY+runnerH-0.035, quernZ, 0.062, 0.066, 0.03, 14, true, true)

	// Vertical turned oak hand-crank handle inserted into the perimeter of the runner stone.
	handleAng := 0.55 + rng.rangeF(-0.25, 0.25)
	hx := quernX + math.Cos(handleAng)*(stoneR-0.045)
	hz := quernZ + math.Sin(handleAng)*(stoneR-0.045)
	hy := runnerY + runnerH
	// Brass collar ferrule at handle socket.
	mgrmillAddCylinder(mats.brass, hx, hy-0.005, hz, 0.026, 0.024, 0.03, 12, true, true)
	// Turned ergonomic wooden crank handle.
	mgrmillAddLathe(mats.oak, hx, hy+0.02, hz, [][2]float64{
		{0.020, 0.00},
		{0.022, 0.05},
		{0.028, 0.11},
		{0.026, 0.17},
		{0.019, 0.22},
		{0.024, 0.25},
		{0.016, 0.275},
		{0.001, 0.285},
	}, 14, false, false)

	// Ring of white flour dust inside the catch-tray and spilling out the front spout.
	mgrmillAddTorus(mats.flour, [3]float64{quernX, tableTopY + 0.024, quernZ}, [3]float64{0, 1, 0}, stoneR+0.022, 0.024, 24, 8)
	mgrmillAddFlourMound(mats.flour, quernX, tableTopY+0.005, quernZ+trayR+0.06, 0.095, 0.026)

	if includeProps {
		// Turned wooden grain bowl filled with golden wheat sitting on the right side of the table.
		bowlX := 0.36 + rng.rangeF(-0.03, 0.03)
		bowlZ := -0.06 + rng.rangeF(-0.04, 0.04)
		mgrmillAddLathe(mats.oak, bowlX, tableTopY, bowlZ, [][2]float64{
			{0.095, 0.00},
			{0.135, 0.04},
			{0.155, 0.095},
			{0.150, 0.115},
			{0.132, 0.115},
			{0.118, 0.075},
			{0.080, 0.025},
			{0.001, 0.020},
		}, 18, true, false)
		// Heaped golden wheat inside the bowl.
		mgrmillAddLathe(mats.grain, bowlX, tableTopY+0.075, bowlZ, [][2]float64{
			{0.130, 0.00},
			{0.100, 0.035},
			{0.045, 0.058},
			{0.001, 0.065},
		}, 16, false, false)

		// Wooden scoop resting on the tabletop beside the grain bowl.
		mgrmillAddWoodenScoop(mats, 0.34, tableTopY+0.015, 0.22+rng.rangeF(-0.03, 0.03), rng.rangeF(-0.4, 0.2))

		// Spilled flour dust patch on tabletop.
		mgrmillAddFlourMound(mats.flour, 0.14, tableTopY, 0.25, 0.11, 0.014)

		// Tied burlap flour sack resting on the floor under/beside the right trestle leg.
		mgrmillAddTiedFlourSack(mats, 0.16+rng.rangeF(-0.05, 0.05), 0, 0.06+rng.rangeF(-0.05, 0.05), 0.19, 0.50, rng.rangeF(0, math.Pi*2))
	}
}

// -----------------------------------------------------------------------------
// Style 3: Vintage Victorian Cast-Iron Belt-Driven Flour Roller Mill Cabinet
// -----------------------------------------------------------------------------

func mgrmillBuildRoller(mats *mgrmillMats, rng *mgrmillRNG, includeProps bool) {
	cabW := 0.88
	cabD := 0.72
	pedH := 0.68
	headH := 0.54

	// Cast-iron splayed base plinth with four bolted feet.
	mgrmillAddBox(mats.iron, 0, 0.045, 0, cabW+0.12, 0.09, cabD+0.12)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (cabW*0.5 + 0.05)
			fz := sz * (cabD*0.5 + 0.05)
			mgrmillAddCylinder(mats.iron, fx, 0, fz, 0.065, 0.055, 0.07, 10, true, true)
			mgrmillAddCylinder(mats.brass, fx, 0.07, fz, 0.022, 0.022, 0.025, 8, true, true)
		}
	}

	// Lower cast-iron pedestal cabinet body with recessed panel ribs & brass inspection latch.
	mgrmillAddBox(mats.iron, 0, 0.09+pedH*0.5, 0, cabW, pedH, cabD)
	// Decorative Victorian waist molding ring.
	waistY := 0.09 + pedH
	mgrmillAddBox(mats.iron, 0, waistY, 0, cabW+0.08, 0.055, cabD+0.08)
	mgrmillAddBox(mats.brass, 0, waistY+0.032, 0, cabW+0.06, 0.016, cabD+0.06)

	// Corner fluted pilasters on the pedestal.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgrmillAddCylinder(mats.iron, sx*(cabW*0.5), 0.09, sz*(cabD*0.5), 0.042, 0.038, pedH, 10, true, true)
		}
	}

	// Front cast-iron inspection door frame & brass handle.
	doorZ := cabD*0.5 + 0.012
	mgrmillAddBox(mats.iron, 0, 0.09+pedH*0.48, doorZ, cabW*0.58, pedH*0.62, 0.024)
	mgrmillAddBox(mats.brass, cabW*0.21, 0.09+pedH*0.48, doorZ+0.022, 0.026, 0.085, 0.022)

	// Upper cast-iron roller drum housing cabinet.
	headBaseY := waistY + 0.035
	headMidY := headBaseY + headH*0.5
	mgrmillAddBox(mats.iron, 0, headMidY, 0, cabW-0.02, headH, cabD-0.02)
	// Twin horizontal roller drum cheek bosses bulging front and back.
	rollerY := headBaseY + headH*0.52
	for _, rz := range []float64{-0.16, 0.16} {
		mgrmillAddOrientedCylinder(mats.iron, [3]float64{-cabW*0.5 - 0.04, rollerY, rz}, [3]float64{cabW*0.5 + 0.04, rollerY, rz}, 0.155, 20, true)
		// Brass bearing end-caps on both sides of each roller shaft.
		for _, sx := range []float64{-1, 1} {
			mgrmillAddOrientedCylinder(mats.brass,
				[3]float64{sx * (cabW*0.5 + 0.03), rollerY, rz},
				[3]float64{sx * (cabW*0.5 + 0.075), rollerY, rz},
				0.055, 14, true)
		}
	}

	// Crown cornice molding on top of roller housing.
	crownY := headBaseY + headH
	mgrmillAddBox(mats.iron, 0, crownY+0.025, 0, cabW+0.07, 0.05, cabD+0.07)

	// Front brass maker's nameplate plaque & twin brass tension adjustment handwheels.
	mgrmillAddBox(mats.brass, 0, headMidY+0.12, cabD*0.5+0.01, 0.34, 0.09, 0.018)
	for _, sx := range []float64{-1, 1} {
		wx := sx * 0.25
		wy := headMidY - 0.06
		wz := cabD*0.5 + 0.09
		mgrmillAddOrientedCylinder(mats.iron, [3]float64{wx, wy, cabD * 0.5}, [3]float64{wx, wy, wz}, 0.018, 10, true)
		mgrmillAddTorus(mats.brass, [3]float64{wx, wy, wz}, [3]float64{0, 0, 1}, 0.075, 0.012, 18, 8)
		for k := 0; k < 4; k++ {
			a := float64(k) * math.Pi * 0.5
			mgrmillAddOrientedCylinder(mats.iron,
				[3]float64{wx, wy, wz},
				[3]float64{wx + math.Cos(a)*0.072, wy + math.Sin(a)*0.072, wz},
				0.008, 6, true)
		}
	}

	// Twin spoked cast-iron drive pulleys on the right (+X) and left (-X) sides.
	rightPulleyX := cabW*0.5 + 0.14
	mgrmillAddOrientedCylinder(mats.iron, [3]float64{cabW * 0.5, rollerY, 0.16}, [3]float64{rightPulleyX + 0.05, rollerY, 0.16}, 0.036, 12, true)
	mgrmillAddSpokedPulley(mats, rightPulleyX, rollerY, 0.16, 0.31, 0.095, 6)

	// Lower secondary counter-shaft pulley on the right side + leather drive belt connecting both pulleys.
	lowerPulleyY := 0.38
	mgrmillAddOrientedCylinder(mats.iron, [3]float64{cabW * 0.5, lowerPulleyY, -0.14}, [3]float64{rightPulleyX + 0.05, lowerPulleyY, -0.14}, 0.030, 12, true)
	mgrmillAddSpokedPulley(mats, rightPulleyX, lowerPulleyY, -0.14, 0.17, 0.085, 5)
	// Tensioned leather drive belt spanning upper and lower right pulleys.
	mgrmillAddOrientedCylinder(mats.leather, [3]float64{rightPulleyX, rollerY + 0.25, 0.31}, [3]float64{rightPulleyX, lowerPulleyY + 0.12, -0.02}, 0.018, 8, true)
	mgrmillAddOrientedCylinder(mats.leather, [3]float64{rightPulleyX, rollerY - 0.25, -0.01}, [3]float64{rightPulleyX, lowerPulleyY - 0.12, -0.27}, 0.018, 8, true)

	// Left-side spoked drive pulley.
	leftPulleyX := -(cabW*0.5 + 0.13)
	mgrmillAddOrientedCylinder(mats.iron, [3]float64{-cabW * 0.5, rollerY, -0.16}, [3]float64{leftPulleyX - 0.05, rollerY, -0.16}, 0.034, 12, true)
	mgrmillAddSpokedPulley(mats, leftPulleyX, rollerY, -0.16, 0.25, 0.085, 6)

	// Overhead brass-trimmed wooden grain hopper mounted on four turned brass standoffs.
	hopBaseY := crownY + 0.12
	hopH := 0.48
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgrmillAddCylinder(mats.brass, sx*0.20, crownY+0.04, sz*0.17, 0.022, 0.018, 0.10, 10, true, true)
		}
	}
	mgrmillAddPyramidalFrustum(mats.oak, 0, hopBaseY, 0, 0.34, 0.28, 0.78, 0.64, hopH, 0.028)
	// Burnished brass hopper top rim and corner strips.
	hopTopY := hopBaseY + hopH
	mgrmillAddBox(mats.brass, 0, hopTopY+0.018, 0.32, 0.82, 0.036, 0.036)
	mgrmillAddBox(mats.brass, 0, hopTopY+0.018, -0.32, 0.82, 0.036, 0.036)
	mgrmillAddBox(mats.brass, 0.39, hopTopY+0.018, 0, 0.036, 0.036, 0.64)
	mgrmillAddBox(mats.brass, -0.39, hopTopY+0.018, 0, 0.036, 0.036, 0.64)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgrmillAddOrientedCylinder(mats.brass,
				[3]float64{sx * 0.17, hopBaseY, sz * 0.14},
				[3]float64{sx * 0.39, hopTopY, sz * 0.32},
				0.014, 6, true)
		}
	}
	// Golden wheat fill inside hopper.
	mgrmillAddPyramidalFrustum(mats.grain, 0, hopBaseY+0.30, 0, 0.54, 0.44, 0.70, 0.56, 0.14, 0)

	// Sliding brass feed gate & cranked control lever under the hopper throat.
	gateY := crownY + 0.08
	gateZ := 0.21
	mgrmillAddBox(mats.brass, 0, gateY, gateZ, 0.24, 0.075, 0.024)
	// Lever arm extending to the right-front with turned wooden grip knob.
	leverEnd := [3]float64{0.34, gateY + 0.08, gateZ + 0.10}
	mgrmillAddOrientedCylinder(mats.brass, [3]float64{0.10, gateY, gateZ}, leverEnd, 0.012, 8, true)
	mgrmillAddLathe(mats.darkOak, leverEnd[0], leverEnd[1]-0.02, leverEnd[2], [][2]float64{
		{0.014, 0.0},
		{0.026, 0.025},
		{0.024, 0.055},
		{0.001, 0.070},
	}, 10, false, false)

	// Lower front inclined iron-and-brass flour discharge chute.
	chuteY := 0.36
	chuteZ := cabD*0.5 + 0.15
	mgrmillAddRotatedBox(mats.iron, 0, chuteY, chuteZ, 0.26, 0.022, 0.34, 0.42, 0, 0)
	mgrmillAddRotatedBox(mats.brass, -0.125, chuteY+0.032, chuteZ, 0.018, 0.07, 0.34, 0.42, 0, 0)
	mgrmillAddRotatedBox(mats.brass, 0.125, chuteY+0.032, chuteZ, 0.018, 0.07, 0.34, 0.42, 0, 0)
	mgrmillAddRotatedBox(mats.flour, 0, chuteY+0.016, chuteZ+0.02, 0.20, 0.016, 0.28, 0.42, 0, 0)

	if includeProps {
		// Open upright flour sack under the front discharge chute.
		sackZ := chuteZ + 0.22
		mgrmillAddOpenFlourSack(mats, 0, 0, sackZ, 0.19, 0.42, rng.rangeF(-0.12, 0.12))
		// Second tied sack on the front-left floor.
		mgrmillAddTiedFlourSack(mats, -0.46+rng.rangeF(-0.04, 0.04), 0, sackZ-0.06+rng.rangeF(-0.04, 0.04), 0.18, 0.48, rng.rangeF(0, math.Pi*2))
		// White flour dust around chute mouth and sack base.
		mgrmillAddFlourMound(mats.flour, 0.05, 0, sackZ+0.18, 0.20, 0.028)
	}
}

// -----------------------------------------------------------------------------
// Shared Prop & Sub-Assembly Builders
// -----------------------------------------------------------------------------

func mgrmillAddSpokedPulley(mats *mgrmillMats, cx, cy, cz, radius, width float64, spokes int) {
	// Outer rim band (hollow look using twin flange tori + wide flat rim cylinder).
	mgrmillAddTorus(mats.iron, [3]float64{cx - width*0.35, cy, cz}, [3]float64{1, 0, 0}, radius, width*0.18, 28, 8)
	mgrmillAddTorus(mats.iron, [3]float64{cx + width*0.35, cy, cz}, [3]float64{1, 0, 0}, radius, width*0.18, 28, 8)
	mgrmillAddTorus(mats.iron, [3]float64{cx, cy, cz}, [3]float64{1, 0, 0}, radius-0.004, width*0.22, 28, 8)
	// Central hub + brass keyway collar.
	mgrmillAddOrientedCylinder(mats.iron, [3]float64{cx - width*0.55, cy, cz}, [3]float64{cx + width*0.55, cy, cz}, radius*0.22, 14, true)
	mgrmillAddOrientedCylinder(mats.brass, [3]float64{cx + width*0.45, cy, cz}, [3]float64{cx + width*0.62, cy, cz}, radius*0.14, 12, true)
	// Radial spokes.
	for i := 0; i < spokes; i++ {
		ang := 2 * math.Pi * float64(i) / float64(spokes)
		p0 := [3]float64{cx, cy + math.Cos(ang)*(radius*0.18), cz + math.Sin(ang)*(radius*0.18)}
		p1 := [3]float64{cx, cy + math.Cos(ang)*(radius-0.015), cz + math.Sin(ang)*(radius-0.015)}
		mgrmillAddOrientedCylinder(mats.iron, p0, p1, 0.015, 8, true)
	}
}

func mgrmillAddGroovedMillstone(sub *mgrmillSubmesh, cx, baseY, cz, outerR, eyeR, height float64, segs, grooves int) {
	// Outer cylindrical drum wall with subtle top bevel.
	mgrmillAddLathe(sub, cx, baseY, cz, [][2]float64{
		{outerR, 0.0},
		{outerR, height * 0.88},
		{outerR - 0.018, height},
		{eyeR, height},
		{eyeR, height * 0.15},
		{eyeR, 0.0},
	}, segs, true, false)

	// Radial carved grinding furrows / ridges on top face of the runner stone.
	ridgeY := baseY + height + 0.008
	midR := 0.5 * (eyeR + outerR - 0.025)
	ridgeLen := (outerR - 0.03) - (eyeR + 0.02)
	for i := 0; i < grooves; i++ {
		ang := 2 * math.Pi * float64(i) / float64(grooves)
		// Slightly canted harp-style millstone furrow angle.
		rx := cx + math.Cos(ang)*midR
		rz := cz + math.Sin(ang)*midR
		mgrmillAddRotatedBox(sub, rx, ridgeY, rz, ridgeLen, 0.016, 0.022, 0, -ang+0.18, 0)
	}
}

func mgrmillAddOpenFlourSack(mats *mgrmillMats, cx, baseY, cz, r, h, yaw float64) {
	// Plump burlap sack body with folded open collar at top.
	profile := [][2]float64{
		{r * 0.86, 0.00},
		{r * 1.05, h * 0.18},
		{r * 1.02, h * 0.52},
		{r * 0.90, h * 0.82},
		{r * 0.96, h * 0.96},
		{r * 0.88, h * 1.00},
		{r * 0.78, h * 0.86},
	}
	mgrmillAddLathe(mats.burlap, cx, baseY, cz, profile, 16, true, false)
	// Heaped white flour mound brimming from the open sack mouth.
	mgrmillAddLathe(mats.flour, cx, baseY+h*0.84, cz, [][2]float64{
		{r * 0.78, 0.00},
		{r * 0.62, h * 0.12},
		{r * 0.30, h * 0.20},
		{0.001, h * 0.23},
	}, 14, false, false)
	_ = yaw
}

func mgrmillAddTiedFlourSack(mats *mgrmillMats, cx, baseY, cz, r, h, yaw float64) {
	// Plump tied burlap sack with cinched neck and flared ruffle ears.
	profile := [][2]float64{
		{r * 0.84, 0.00},
		{r * 1.08, h * 0.20},
		{r * 1.04, h * 0.50},
		{r * 0.80, h * 0.74},
		{r * 0.32, h * 0.84},
		{r * 0.44, h * 0.96},
		{r * 0.26, h * 1.00},
		{0.001, h * 0.95},
	}
	mgrmillAddLathe(mats.burlap, cx, baseY, cz, profile, 16, true, false)
	// Hemp/leather tie cord wrapped around the cinched neck.
	mgrmillAddTorus(mats.leather, [3]float64{cx, baseY + h*0.84, cz}, [3]float64{0, 1, 0}, r*0.34, 0.014, 14, 6)
	// Slight burlap ear creases at top.
	ex := math.Cos(yaw) * r * 0.22
	ez := math.Sin(yaw) * r * 0.22
	mgrmillAddRotatedBox(mats.burlap, cx+ex, baseY+h*0.95, cz+ez, 0.07, 0.06, 0.035, 0.2, yaw, 0.25)
	mgrmillAddRotatedBox(mats.burlap, cx-ex, baseY+h*0.95, cz-ez, 0.07, 0.06, 0.035, -0.2, yaw, -0.25)
}

func mgrmillAddWoodenScoop(mats *mgrmillMats, cx, baseY, cz, yaw float64) {
	// Scoop trough + cylindrical wooden handle.
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	mgrmillAddRotatedBox(mats.oak, cx, baseY+0.018, cz, 0.14, 0.032, 0.085, 0, yaw, 0)
	// Recessed flour inside the scoop bowl.
	mgrmillAddRotatedBox(mats.flour, cx+cosY*0.01, baseY+0.032, cz-sinY*0.01, 0.095, 0.016, 0.062, 0, yaw, 0)
	// Turned wooden handle protruding along -X local axis.
	p0 := [3]float64{cx - cosY*0.06, baseY + 0.022, cz + sinY*0.06}
	p1 := [3]float64{cx - cosY*0.18, baseY + 0.036, cz + sinY*0.18}
	mgrmillAddOrientedCylinder(mats.darkOak, p0, p1, 0.014, 8, true)
}

func mgrmillAddFlourMound(sub *mgrmillSubmesh, cx, baseY, cz, r, h float64) {
	mgrmillAddLathe(sub, cx, baseY, cz, [][2]float64{
		{r, 0.00},
		{r * 0.72, h * 0.42},
		{r * 0.36, h * 0.82},
		{0.001, h},
	}, 16, true, false)
}

// -----------------------------------------------------------------------------
// Geometry Primitives (all prefixed mgrmill)
// -----------------------------------------------------------------------------

func mgrmillAddBox(sub *mgrmillSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mgrmillAddRotatedBox(sub, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mgrmillAddRotatedBox(sub *mgrmillSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := mgrmillRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			vx, vy, vz := mgrmillRotateXYZ(f.v[i][0], f.v[i][1], f.v[i][2], rx, ry, rz)
			idx[i] = sub.addVertex(cx+vx, cy+vy, cz+vz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mgrmillAddPyramidalFrustum(sub *mgrmillSubmesh, cx, baseY, cz, botW, botD, topW, topD, h, wallThick float64) {
	b := [4][3]float64{
		{cx - botW*0.5, baseY, cz + botD*0.5},
		{cx + botW*0.5, baseY, cz + botD*0.5},
		{cx + botW*0.5, baseY, cz - botD*0.5},
		{cx - botW*0.5, baseY, cz - botD*0.5},
	}
	t := [4][3]float64{
		{cx - topW*0.5, baseY + h, cz + topD*0.5},
		{cx + topW*0.5, baseY + h, cz + topD*0.5},
		{cx + topW*0.5, baseY + h, cz - topD*0.5},
		{cx - topW*0.5, baseY + h, cz - topD*0.5},
	}

	// Outer four sloped walls.
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		mgrmillAddFlatQuad(sub, b[i], b[j], t[j], t[i])
	}

	if wallThick <= 0 {
		// Solid frustum: cap top and bottom.
		mgrmillAddFlatQuad(sub, t[0], t[1], t[2], t[3])
		mgrmillAddFlatQuad(sub, b[3], b[2], b[1], b[0])
		return
	}

	// Hollow hopper with wall thickness: inner sloped walls + top rim + bottom rim.
	ibW := math.Max(0.02, botW-wallThick*2)
	ibD := math.Max(0.02, botD-wallThick*2)
	itW := math.Max(0.02, topW-wallThick*2)
	itD := math.Max(0.02, topD-wallThick*2)
	ib := [4][3]float64{
		{cx - ibW*0.5, baseY, cz + ibD*0.5},
		{cx + ibW*0.5, baseY, cz + ibD*0.5},
		{cx + ibW*0.5, baseY, cz - ibD*0.5},
		{cx - ibW*0.5, baseY, cz - ibD*0.5},
	}
	it := [4][3]float64{
		{cx - itW*0.5, baseY + h, cz + itD*0.5},
		{cx + itW*0.5, baseY + h, cz + itD*0.5},
		{cx + itW*0.5, baseY + h, cz - itD*0.5},
		{cx - itW*0.5, baseY + h, cz - itD*0.5},
	}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		mgrmillAddFlatQuad(sub, ib[j], ib[i], it[i], it[j])
		mgrmillAddFlatQuad(sub, t[i], t[j], it[j], it[i])
		mgrmillAddFlatQuad(sub, ib[i], ib[j], b[j], b[i])
	}
}

func mgrmillAddFlatQuad(sub *mgrmillSubmesh, p0, p1, p2, p3 [3]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p3[0]-p0[0], p3[1]-p0[1], p3[2]-p0[2]
	nx, ny, nz := mgrmillNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	a := sub.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	b := sub.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	c := sub.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
	d := sub.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
	sub.addQuad(a, b, c, d)
}

func mgrmillAddCylinder(sub *mgrmillSubmesh, cx, baseY, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	mgrmillAddLathe(sub, cx, baseY, cz, [][2]float64{
		{rBot, 0.0},
		{rTop, h},
	}, segs, capBot, capTop)
}

func mgrmillAddLathe(sub *mgrmillSubmesh, cx, baseY, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	nPts := len(profile)
	if nPts < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		r, y := profile[i][0], profile[i][1]
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == nPts-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal in (r, y) plane for upward profile.
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl > 1e-12 {
			nr /= nl
			ny /= nl
		} else {
			nr, ny = 1, 0
		}

		vCoord := float64(i) / float64(nPts-1)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := 2 * math.Pi * u
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := cx + ca*r
			py := baseY + y
			pz := cz + sa*r
			ring[s] = sub.addVertex(px, py, pz, ca*nr, ny, sa*nr, u, vCoord)
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for s := 0; s < segs; s++ {
			a := rings[i][s]
			b := rings[i][s+1]
			c := rings[i+1][s+1]
			d := rings[i+1][s]
			sub.addQuad(a, d, c, b)
		}
	}

	if capBot && profile[0][0] > 1e-6 {
		mgrmillAddCap(sub, cx, baseY+profile[0][1], cz, profile[0][0], segs, false)
	}
	if capTop && profile[nPts-1][0] > 1e-6 {
		mgrmillAddCap(sub, cx, baseY+profile[nPts-1][1], cz, profile[nPts-1][0], segs, true)
	}
}

func mgrmillAddCap(sub *mgrmillSubmesh, cx, y, cz, r float64, segs int, top bool) {
	ny := -1.0
	if top {
		ny = 1.0
	}
	center := sub.addVertex(cx, y, cz, 0, ny, 0, 0.5, 0.5)
	rim := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		ang := 2 * math.Pi * float64(s) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rim[s] = sub.addVertex(cx+ca*r, y, cz+sa*r, 0, ny, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for s := 0; s < segs; s++ {
		if top {
			sub.addTri(center, rim[s+1], rim[s])
		} else {
			sub.addTri(center, rim[s], rim[s+1])
		}
	}
}

func mgrmillAddOrientedCylinder(sub *mgrmillSubmesh, p0, p1 [3]float64, r float64, segs int, capEnds bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	u, v := mgrmillOrthoBasis(ax, ay, az)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		t := float64(s) / float64(segs)
		ang := 2 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := u[0]*ca + v[0]*sa
		ny := u[1]*ca + v[1]*sa
		nz := u[2]*ca + v[2]*sa
		ring0[s] = sub.addVertex(p0[0]+nx*r, p0[1]+ny*r, p0[2]+nz*r, nx, ny, nz, t, 0)
		ring1[s] = sub.addVertex(p1[0]+nx*r, p1[1]+ny*r, p1[2]+nz*r, nx, ny, nz, t, 1)
	}
	for s := 0; s < segs; s++ {
		sub.addQuad(ring0[s], ring0[s+1], ring1[s+1], ring1[s])
	}

	if capEnds {
		c0 := sub.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		c1 := sub.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		cap0 := make([]uint32, segs+1)
		cap1 := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ox := (u[0]*ca + v[0]*sa) * r
			oy := (u[1]*ca + v[1]*sa) * r
			oz := (u[2]*ca + v[2]*sa) * r
			cap0[s] = sub.addVertex(p0[0]+ox, p0[1]+oy, p0[2]+oz, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
			cap1[s] = sub.addVertex(p1[0]+ox, p1[1]+oy, p1[2]+oz, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			sub.addTri(c0, cap0[s+1], cap0[s])
			sub.addTri(c1, cap1[s], cap1[s+1])
		}
	}
}

func mgrmillAddTorus(sub *mgrmillSubmesh, center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	ax, ay, az := mgrmillNormalize3(axis[0], axis[1], axis[2])
	u, v := mgrmillOrthoBasis(ax, ay, az)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		uCoord := float64(i) / float64(majorSegs)
		theta := 2 * math.Pi * uCoord
		ct, st := math.Cos(theta), math.Sin(theta)
		rx := u[0]*ct + v[0]*st
		ry := u[1]*ct + v[1]*st
		rz := u[2]*ct + v[2]*st

		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			vCoord := float64(j) / float64(minorSegs)
			phi := 2 * math.Pi * vCoord
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := rx*cp + ax*sp
			ny := ry*cp + ay*sp
			nz := rz*cp + az*sp
			px := center[0] + rx*majorR + nx*minorR
			py := center[1] + ry*majorR + ny*minorR
			pz := center[2] + rz*majorR + nz*minorR
			ring[j] = sub.addVertex(px, py, pz, nx, ny, nz, uCoord, vCoord)
		}
		grid[i] = ring
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sub.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func mgrmillOrthoBasis(ax, ay, az float64) (u, v [3]float64) {
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mgrmillNormalize3(ry*az-rz*ay, rz*ax-rx*az, rx*ay-ry*ax)
	vx, vy, vz := mgrmillNormalize3(ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

func mgrmillRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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
	return x, y, z
}

func mgrmillNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgrmillCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgrmillCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgrmillCleanZero(v[0]), mgrmillCleanZero(v[1]), mgrmillCleanZero(v[2])}
}

// -----------------------------------------------------------------------------
// GLB Export
// -----------------------------------------------------------------------------

func mgrmillWriteGLB(outPath string, opts mgrmillOptions) (mgrmillReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrmillReport{}, errors.New("gen mesh grainmill: output path is required")
	}

	built, rep, err := mgrmillBuild(opts)
	if err != nil {
		return mgrmillReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrmillReport{}, fmt.Errorf("gen mesh grainmill: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrmillReport{}, fmt.Errorf("gen mesh grainmill: mkdir: %w", err)
	}
	if err := mgrmillWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrmillReport{}, fmt.Errorf("gen mesh grainmill: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgrmillWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgrainmill-*.tmp")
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
