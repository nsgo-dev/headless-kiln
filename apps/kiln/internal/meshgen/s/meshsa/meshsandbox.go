package meshsa

import (
	"errors"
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
	msdbxStyleCanopy  = "canopy"
	msdbxStyleOctagon = "octagon"
	msdbxStyleBoat    = "boat"

	msdbxDefaultStyle  = msdbxStyleCanopy
	msdbxDefaultWidth  = 2.10
	msdbxDefaultDepth  = 2.10
	msdbxDefaultHeight = 1.85
	msdbxDefaultSeed   = int64(1)

	msdbxMinDim    = 0.80
	msdbxMaxDim    = 12.0
	msdbxMinHeight = 0.25
	msdbxMaxHeight = 6.0
)

var MeshsandboxCommand = &clikit.Command{
	Name:    "meshsandbox",
	Summary: "Generate procedural playground timber sandbox, shaded canopy sandpit, and pirate-boat sandbox GLBs",
	Define:  msdbxDefine,
}

type msdbxOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	toys   bool
	canopy bool
	seed   int64
}

type msdbxResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Toys      bool       `json:"toys"`
	Canopy    bool       `json:"canopy"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func msdbxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		toys    bool
		canopy  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msdbxDefaultStyle, "sandbox `style`: canopy, octagon, or boat")
	fs.Float64Var(&width, "width", msdbxDefaultWidth, "overall sandbox `width` in meters (0.80..12)")
	fs.Float64Var(&depth, "depth", msdbxDefaultDepth, "overall sandbox `depth` in meters (0.80..12)")
	fs.Float64Var(&height, "height", msdbxDefaultHeight, "overall canopy or mast `height` in meters (0.25..6)")
	fs.BoolVar(&toys, "toys", true, "include sculpted sandcastle, plastic bucket, shovel, rake, and dump truck")
	fs.BoolVar(&canopy, "canopy", true, "include overhead striped canvas sun-shade canopy")
	fs.Int64Var(&seed, "seed", msdbxDefaultSeed, "deterministic PRNG `seed` for sand mounds and toy placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sandbox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sandbox needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case msdbxStyleCanopy, msdbxStyleOctagon, msdbxStyleBoat:
		default:
			return clikit.Usagef("-style must be canopy, octagon, or boat, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < msdbxMinDim || width > msdbxMaxDim {
			return clikit.Usagef("-width must be finite and in [%.2f, %.2f], got %v", msdbxMinDim, msdbxMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msdbxMinDim || depth > msdbxMaxDim {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.2f], got %v", msdbxMinDim, msdbxMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < msdbxMinHeight || height > msdbxMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", msdbxMinHeight, msdbxMaxHeight, height)
		}

		opts := msdbxOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			toys:   toys,
			canopy: canopy,
			seed:   seed,
		}

		rep, err := msdbxWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msdbxResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshsandbox"},
			Output:    rep.Output,
			Style:     rep.Style,
			Width:     rep.Width,
			Depth:     rep.Depth,
			Height:    rep.Height,
			Toys:      rep.Toys,
			Canopy:    rep.Canopy,
			Seed:      rep.Seed,
			Materials: rep.Materials,
			Vertices:  rep.Vertices,
			Triangles: rep.Triangles,
			BoundsMin: rep.BoundsMin,
			BoundsMax: rep.BoundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, toys=%t, canopy=%t, mats=%d, verts=%d, tris=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Toys, doc.Canopy,
				doc.Materials, doc.Vertices, doc.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msdbxWriteGLB(outPath string, opts msdbxOptions) (msdbxResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return msdbxResult{}, errors.New("gen mesh sandbox: output path is required")
	}

	built, rep, err := msdbxBuildScene(opts)
	if err != nil {
		return msdbxResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msdbxResult{}, fmt.Errorf("gen mesh sandbox: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msdbxResult{}, fmt.Errorf("gen mesh sandbox: mkdir: %w", err)
	}
	if err := msdbxWriteFileAtomic(outPath, glbBytes); err != nil {
		return msdbxResult{}, fmt.Errorf("gen mesh sandbox: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msdbxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsandbox-*.tmp")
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

// ---------------------------------------------------------------------------
// Material set and style palettes
// ---------------------------------------------------------------------------

type msdbxMaterialSet struct {
	cedar    *msdbxSubmesh
	bench    *msdbxSubmesh
	painted  *msdbxSubmesh
	sand     *msdbxSubmesh
	canvasA  *msdbxSubmesh
	canvasB  *msdbxSubmesh
	plasticR *msdbxSubmesh
	plasticB *msdbxSubmesh
	plasticY *msdbxSubmesh
	hardware *msdbxSubmesh
}

func msdbxNewMaterialSet() *msdbxMaterialSet {
	return &msdbxMaterialSet{
		cedar:    &msdbxSubmesh{},
		bench:    &msdbxSubmesh{},
		painted:  &msdbxSubmesh{},
		sand:     &msdbxSubmesh{},
		canvasA:  &msdbxSubmesh{},
		canvasB:  &msdbxSubmesh{},
		plasticR: &msdbxSubmesh{},
		plasticB: &msdbxSubmesh{},
		plasticY: &msdbxSubmesh{},
		hardware: &msdbxSubmesh{},
	}
}

func (ms *msdbxMaterialSet) all() []*msdbxSubmesh {
	return []*msdbxSubmesh{
		ms.cedar, ms.bench, ms.painted, ms.sand,
		ms.canvasA, ms.canvasB,
		ms.plasticR, ms.plasticB, ms.plasticY, ms.hardware,
	}
}

type msdbxPalette struct {
	cedarColor   [3]float32
	benchColor   [3]float32
	paintedColor [3]float32
	sandColor    [3]float32
	canvasAColor [3]float32
	canvasBColor [3]float32
}

func msdbxStylePalette(style string) msdbxPalette {
	switch style {
	case msdbxStyleOctagon:
		return msdbxPalette{
			cedarColor:   [3]float32{0.55, 0.36, 0.20}, // heavy park timber
			benchColor:   [3]float32{0.72, 0.51, 0.30}, // sanded cedar seating rim
			paintedColor: [3]float32{0.18, 0.42, 0.26}, // park forest-green accents
			sandColor:    [3]float32{0.87, 0.76, 0.53}, // warm golden play sand
			canvasAColor: [3]float32{0.94, 0.92, 0.85}, // cream canvas
			canvasBColor: [3]float32{0.19, 0.50, 0.31}, // forest-green canopy stripes
		}
	case msdbxStyleBoat:
		return msdbxPalette{
			cedarColor:   [3]float32{0.58, 0.36, 0.19}, // varnished ship planking
			benchColor:   [3]float32{0.75, 0.55, 0.33}, // weathered deck benches
			paintedColor: [3]float32{0.15, 0.28, 0.46}, // maritime navy hull trim & helm
			sandColor:    [3]float32{0.88, 0.77, 0.54}, // bright beach play sand
			canvasAColor: [3]float32{0.95, 0.93, 0.87}, // off-white sail canvas
			canvasBColor: [3]float32{0.78, 0.18, 0.16}, // pirate-red stripes & pennant
		}
	default: // canopy
		return msdbxPalette{
			cedarColor:   [3]float32{0.64, 0.41, 0.22}, // warm backyard cedar planks
			benchColor:   [3]float32{0.76, 0.54, 0.31}, // smooth mitered corner seats
			paintedColor: [3]float32{0.46, 0.24, 0.15}, // stained mahogany post caps
			sandColor:    [3]float32{0.86, 0.75, 0.52}, // golden backyard play sand
			canvasAColor: [3]float32{0.94, 0.92, 0.86}, // sunlit cream canvas
			canvasBColor: [3]float32{0.16, 0.46, 0.76}, // cheerful sky-blue stripes
		}
	}
}

func msdbxBuildScene(opts msdbxOptions) (*scenemodel.Built, msdbxResult, error) {
	ms := msdbxNewMaterialSet()
	rng := rand.New(rand.NewSource(opts.seed*7919 + 131))

	switch opts.style {
	case msdbxStyleCanopy:
		msdbxBuildCanopyStyle(ms, opts, rng)
	case msdbxStyleOctagon:
		msdbxBuildOctagonStyle(ms, opts, rng)
	case msdbxStyleBoat:
		msdbxBuildBoatStyle(ms, opts, rng)
	default:
		return nil, msdbxResult{}, fmt.Errorf("gen mesh sandbox: unsupported style %q", opts.style)
	}

	// Ground the entire sandbox cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			if y := float64(p.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := msdbxStylePalette(opts.style)
	type msdbxMatEntry struct {
		sub *msdbxSubmesh
		mat scenemodel.Material
	}
	entries := []msdbxMatEntry{
		{
			sub: ms.cedar,
			mat: scenemodel.Material{
				Name:      "sandbox_cedar_timber",
				BaseColor: math3d.Vec4{X: pal.cedarColor[0], Y: pal.cedarColor[1], Z: pal.cedarColor[2], W: 1},
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.bench,
			mat: scenemodel.Material{
				Name:      "sandbox_bench_wood",
				BaseColor: math3d.Vec4{X: pal.benchColor[0], Y: pal.benchColor[1], Z: pal.benchColor[2], W: 1},
				Roughness: 0.68,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.painted,
			mat: scenemodel.Material{
				Name:      "sandbox_painted_wood",
				BaseColor: math3d.Vec4{X: pal.paintedColor[0], Y: pal.paintedColor[1], Z: pal.paintedColor[2], W: 1},
				Roughness: 0.54,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.sand,
			mat: scenemodel.Material{
				Name:      "sandbox_play_sand",
				BaseColor: math3d.Vec4{X: pal.sandColor[0], Y: pal.sandColor[1], Z: pal.sandColor[2], W: 1},
				Roughness: 0.94,
				Metallic:  0.0,
			},
		},
		{
			sub: ms.canvasA,
			mat: scenemodel.Material{
				Name:        "sandbox_canvas_cream",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: pal.canvasAColor[0], Y: pal.canvasAColor[1], Z: pal.canvasAColor[2], W: 1},
				Roughness:   0.86,
				Metallic:    0.0,
			},
		},
		{
			sub: ms.canvasB,
			mat: scenemodel.Material{
				Name:        "sandbox_canvas_stripe",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: pal.canvasBColor[0], Y: pal.canvasBColor[1], Z: pal.canvasBColor[2], W: 1},
				Roughness:   0.84,
				Metallic:    0.0,
			},
		},
		{
			sub: ms.plasticR,
			mat: scenemodel.Material{
				Name:      "sandbox_plastic_red",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.16, Z: 0.14, W: 1},
				Roughness: 0.32,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.plasticB,
			mat: scenemodel.Material{
				Name:      "sandbox_plastic_blue",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.48, Z: 0.86, W: 1},
				Roughness: 0.32,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.plasticY,
			mat: scenemodel.Material{
				Name:      "sandbox_plastic_yellow",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.78, Z: 0.14, W: 1},
				Roughness: 0.30,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.hardware,
			mat: scenemodel.Material{
				Name:      "sandbox_galvanized_hardware",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.68, W: 1},
				Roughness: 0.38,
				Metallic:  0.82,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sandbox")
	if err := root.AddChild(node); err != nil {
		return nil, msdbxResult{}, fmt.Errorf("gen mesh sandbox: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sandbox": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sandbox",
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

	rep := msdbxResult{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Toys:      opts.toys,
		Canopy:    opts.canopy,
		Seed:      opts.seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Geometry builder helpers
// ---------------------------------------------------------------------------

type msdbxVec3 struct {
	x, y, z float64
}

func (v msdbxVec3) add(o msdbxVec3) msdbxVec3 { return msdbxVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v msdbxVec3) sub(o msdbxVec3) msdbxVec3 { return msdbxVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v msdbxVec3) scale(s float64) msdbxVec3 { return msdbxVec3{v.x * s, v.y * s, v.z * s} }
func (v msdbxVec3) dot(o msdbxVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v msdbxVec3) cross(o msdbxVec3) msdbxVec3 {
	return msdbxVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v msdbxVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v msdbxVec3) norm() msdbxVec3 {
	l := v.length()
	if l < 1e-12 {
		return msdbxVec3{0, 1, 0}
	}
	return msdbxVec3{v.x / l, v.y / l, v.z / l}
}

func msdbxClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msdbxRotateYPR(v msdbxVec3, yaw, pitch, roll float64) msdbxVec3 {
	// Roll around Z
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := v.x*cr - v.y*sr
	y1 := v.x*sr + v.y*cr
	z1 := v.z
	// Pitch around X
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp
	// Yaw around Y
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return msdbxVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

type msdbxSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msdbxSubmesh) addVertex(p, n msdbxVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msdbxSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *msdbxSubmesh) addQuad(p0, p1, p2, p3 msdbxVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	uLen := p1.sub(p0).length()
	vLen := p3.sub(p0).length()
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, uLen, 0)
	i2 := s.addVertex(p2, n, uLen, vLen)
	i3 := s.addVertex(p3, n, 0, vLen)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *msdbxSubmesh) addOrientedBox(center, size msdbxVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	local := [8]msdbxVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	var pts [8]msdbxVec3
	for i, v := range local {
		pts[i] = msdbxRotateYPR(v, yaw, pitch, roll).add(center)
	}
	// Outward CCW faces:
	s.addQuad(pts[4], pts[5], pts[6], pts[7]) // +Z
	s.addQuad(pts[1], pts[0], pts[3], pts[2]) // -Z
	s.addQuad(pts[5], pts[1], pts[2], pts[6]) // +X
	s.addQuad(pts[0], pts[4], pts[7], pts[3]) // -X
	s.addQuad(pts[7], pts[6], pts[2], pts[3]) // +Y
	s.addQuad(pts[0], pts[1], pts[5], pts[4]) // -Y
}

func (s *msdbxSubmesh) addBox(center, size msdbxVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

// addBeam adds a rectangular beam connecting p0 to p1 with cross-section width w and height h.
func (s *msdbxSubmesh) addBeam(p0, p1 msdbxVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.length()
	if length < 1e-6 {
		return
	}
	fwd := dir.scale(1.0 / length)
	upRef := msdbxVec3{0, 1, 0}
	if math.Abs(fwd.dot(upRef)) > 0.96 {
		upRef = msdbxVec3{1, 0, 0}
	}
	right := fwd.cross(upRef).norm()
	up := right.cross(fwd).norm()

	hw, hh := w*0.5, h*0.5
	c := [8]msdbxVec3{
		p0.add(right.scale(-hw)).add(up.scale(-hh)),
		p0.add(right.scale(+hw)).add(up.scale(-hh)),
		p0.add(right.scale(+hw)).add(up.scale(+hh)),
		p0.add(right.scale(-hw)).add(up.scale(+hh)),
		p1.add(right.scale(-hw)).add(up.scale(-hh)),
		p1.add(right.scale(+hw)).add(up.scale(-hh)),
		p1.add(right.scale(+hw)).add(up.scale(+hh)),
		p1.add(right.scale(-hw)).add(up.scale(+hh)),
	}
	s.addQuad(c[4], c[5], c[6], c[7]) // end p1
	s.addQuad(c[1], c[0], c[3], c[2]) // start p0
	s.addQuad(c[5], c[1], c[2], c[6]) // +right
	s.addQuad(c[0], c[4], c[7], c[3]) // -right
	s.addQuad(c[3], c[2], c[6], c[7]) // +up
	s.addQuad(c[0], c[1], c[5], c[4]) // -up
}

// addCylinder builds a tapered cylinder between p0 (radius r0) and p1 (radius r1).
func (s *msdbxSubmesh) addCylinder(p0, p1 msdbxVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-6 {
		return
	}
	ax := axis.scale(1.0 / length)
	ref := msdbxVec3{0, 1, 0}
	if math.Abs(ax.dot(ref)) > 0.95 {
		ref = msdbxVec3{1, 0, 0}
	}
	uVec := ref.cross(ax).norm()
	vVec := ax.cross(uVec).norm()

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uVec.scale(ca).add(vVec.scale(sa))
		n := radial.add(ax.scale(slope)).norm()
		pt0 := p0.add(radial.scale(r0))
		pt1 := p1.add(radial.scale(r1))
		ring0[i] = s.addVertex(pt0, n, t, 0)
		ring1[i] = s.addVertex(pt1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		nDown := ax.scale(-1)
		cIdx := s.addVertex(p0, nDown, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p0.add(uVec.scale(ca * r0)).add(vVec.scale(sa * r0))
			capVerts[i] = s.addVertex(pt, nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, capVerts[next], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		nUp := ax
		cIdx := s.addVertex(p1, nUp, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p1.add(uVec.scale(ca * r1)).add(vVec.scale(sa * r1))
			capVerts[i] = s.addVertex(pt, nUp, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, capVerts[i], capVerts[next])
		}
	}
}

// addTorus adds a torus centered at center whose main ring lies perpendicular to axis.
func (s *msdbxSubmesh) addTorus(center, axis msdbxVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	ax := axis.norm()
	ref := msdbxVec3{0, 1, 0}
	if math.Abs(ax.dot(ref)) > 0.95 {
		ref = msdbxVec3{1, 0, 0}
	}
	uVec := ref.cross(ax).norm()
	vVec := ax.cross(uVec).norm()

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		grid[i] = make([]uint32, minorSegs+1)
		u := float64(i) / float64(majorSegs)
		phi := u * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		ringDir := uVec.scale(cp).add(vVec.scale(sp))
		ringCenter := center.add(ringDir.scale(majorR))

		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			theta := v * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := ringDir.scale(ct).add(ax.scale(st)).norm()
			pt := ringCenter.add(n.scale(minorR))
			grid[i][j] = s.addVertex(pt, n, u*2.0, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// addPolygonSlab extrudes a convex 2D polygon (CCW in XZ plane, i.e., x right, z forward -> looking from +Y,
// standard math angle where x=cos, z=-sin is CCW from +Y) between y0 and y1.
func (s *msdbxSubmesh) addPolygonSlab(poly [][2]float64, y0, y1 float64) {
	n := len(poly)
	if n < 3 {
		return
	}
	// Ensure polygon is ordered CCW when viewed from +Y (signed area in (x, -z) > 0, i.e. sum(x_i*z_{i+1}-x_{i+1}*z_i) < 0).
	area2 := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area2 += poly[i][0]*poly[j][1] - poly[j][0]*poly[i][1]
	}
	pts := make([][2]float64, n)
	if area2 > 0 {
		// Reverse so outward side normals point away from interior.
		for i := 0; i < n; i++ {
			pts[i] = poly[n-1-i]
		}
	} else {
		copy(pts, poly)
	}

	cx, cz := 0.0, 0.0
	for _, p := range pts {
		cx += p[0]
		cz += p[1]
	}
	cx /= float64(n)
	cz /= float64(n)

	// Top face (+Y)
	topC := s.addVertex(msdbxVec3{cx, y1, cz}, msdbxVec3{0, 1, 0}, 0.5, 0.5)
	topIdx := make([]uint32, n)
	for i, p := range pts {
		topIdx[i] = s.addVertex(msdbxVec3{p[0], y1, p[1]}, msdbxVec3{0, 1, 0}, p[0], p[1])
	}
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		s.addTri(topC, topIdx[i], topIdx[next])
	}

	// Bottom face (-Y)
	botC := s.addVertex(msdbxVec3{cx, y0, cz}, msdbxVec3{0, -1, 0}, 0.5, 0.5)
	botIdx := make([]uint32, n)
	for i, p := range pts {
		botIdx[i] = s.addVertex(msdbxVec3{p[0], y0, p[1]}, msdbxVec3{0, -1, 0}, p[0], p[1])
	}
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		s.addTri(botC, botIdx[next], botIdx[i])
	}

	// Side faces
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		p0 := msdbxVec3{pts[i][0], y0, pts[i][1]}
		p1 := msdbxVec3{pts[next][0], y0, pts[next][1]}
		p2 := msdbxVec3{pts[next][0], y1, pts[next][1]}
		p3 := msdbxVec3{pts[i][0], y1, pts[i][1]}
		s.addQuad(p0, p1, p2, p3)
	}
}

// addSandBed builds a smoothly mounded heightfield surface for the play-sand bed
// over [minX, maxX] x [minZ, maxZ], clipped by insideFn(x,z).
func (s *msdbxSubmesh) addSandBed(minX, maxX, minZ, maxZ, baseY float64, nx, nz int, insideFn func(x, z float64) bool, heightFn func(x, z float64) float64) {
	dx := (maxX - minX) / float64(nx)
	dz := (maxZ - minZ) / float64(nz)

	idxGrid := make([][]int32, nx+1)
	for i := 0; i <= nx; i++ {
		idxGrid[i] = make([]int32, nz+1)
		for j := 0; j <= nz; j++ {
			idxGrid[i][j] = -1
		}
	}

	eps := math.Min(dx, dz) * 0.4
	if eps < 1e-4 {
		eps = 1e-4
	}

	for i := 0; i <= nx; i++ {
		x := minX + float64(i)*dx
		for j := 0; j <= nz; j++ {
			z := minZ + float64(j)*dz
			if insideFn != nil && !insideFn(x, z) {
				continue
			}
			y := heightFn(x, z)
			// Analytical central-difference normal
			dhdx := (heightFn(x+eps, z) - heightFn(x-eps, z)) / (2 * eps)
			dhdz := (heightFn(x, z+eps) - heightFn(x, z-eps)) / (2 * eps)
			n := msdbxVec3{-dhdx, 1.0, -dhdz}.norm()
			u := (x - minX) / math.Max(1e-5, maxX-minX)
			v := (z - minZ) / math.Max(1e-5, maxZ-minZ)
			idxGrid[i][j] = int32(s.addVertex(msdbxVec3{x, y, z}, n, u*2.0, v*2.0))
		}
	}

	for i := 0; i < nx; i++ {
		for j := 0; j < nz; j++ {
			a := idxGrid[i][j]
			b := idxGrid[i+1][j]
			c := idxGrid[i+1][j+1]
			d := idxGrid[i][j+1]
			if a >= 0 && b >= 0 && c >= 0 && d >= 0 {
				// +Y upward winding: (x,z) -> (x,z+dz) -> (x+dx,z+dz) is CCW from +Y
				s.addTri(uint32(a), uint32(d), uint32(c))
				s.addTri(uint32(a), uint32(c), uint32(b))
			} else {
				// Emit single triangle if 3 of 4 corners are inside to hug diagonal walls cleanly.
				if a >= 0 && d >= 0 && c >= 0 {
					s.addTri(uint32(a), uint32(d), uint32(c))
				} else if a >= 0 && c >= 0 && b >= 0 {
					s.addTri(uint32(a), uint32(c), uint32(b))
				} else if a >= 0 && d >= 0 && b >= 0 {
					s.addTri(uint32(a), uint32(d), uint32(b))
				} else if b >= 0 && d >= 0 && c >= 0 {
					s.addTri(uint32(b), uint32(d), uint32(c))
				}
			}
		}
	}

	// Solid sub-base slab underneath so viewing from below never sees holes.
	if baseY >= 0 {
		s.addBox(msdbxVec3{(minX + maxX) * 0.5, baseY * 0.5, (minZ + maxZ) * 0.5},
			msdbxVec3{(maxX - minX) * 0.82, math.Max(0.02, baseY), (maxZ - minZ) * 0.82})
	}
}

// ---------------------------------------------------------------------------
// Shared sand toys: sandcastle, bucket, shovel, rake, and dump truck
// ---------------------------------------------------------------------------

func msdbxAddSandcastle(ms *msdbxMaterialSet, cx, cz, baseY, scale float64, grand bool, rng *rand.Rand) {
	// Main sculpted sand mound base
	moundR := 0.24 * scale
	if grand {
		moundR = 0.30 * scale
	}
	ms.sand.addCylinder(
		msdbxVec3{cx, baseY - 0.03, cz},
		msdbxVec3{cx, baseY + 0.045*scale, cz},
		moundR*1.18, moundR*0.85, 16, false, true,
	)

	// Central keep
	keepW := 0.22 * scale
	keepH := 0.16 * scale
	if grand {
		keepW = 0.26 * scale
		keepH = 0.20 * scale
	}
	ms.sand.addBox(msdbxVec3{cx, baseY + 0.04*scale + keepH*0.5, cz}, msdbxVec3{keepW, keepH, keepW})

	// Upper keep turret
	upperR := 0.068 * scale
	upperH := 0.12 * scale
	topKeepY := baseY + 0.04*scale + keepH
	ms.sand.addCylinder(
		msdbxVec3{cx, topKeepY - 0.01, cz},
		msdbxVec3{cx, topKeepY + upperH, cz},
		upperR*1.06, upperR*0.92, 14, false, true,
	)
	// Conical sand roof on upper keep
	ms.sand.addCylinder(
		msdbxVec3{cx, topKeepY + upperH - 0.005, cz},
		msdbxVec3{cx, topKeepY + upperH + 0.075*scale, cz},
		upperR*1.05, 0.004*scale, 14, true, true,
	)

	// Tiny plastic flag on keep peak
	flagBaseY := topKeepY + upperH + 0.065*scale
	flagPoleH := 0.09 * scale
	ms.plasticY.addCylinder(
		msdbxVec3{cx, flagBaseY, cz},
		msdbxVec3{cx, flagBaseY + flagPoleH, cz},
		0.004*scale, 0.003*scale, 8, false, true,
	)
	ms.plasticR.addOrientedBox(
		msdbxVec3{cx + 0.032*scale, flagBaseY + flagPoleH - 0.018*scale, cz},
		msdbxVec3{0.064 * scale, 0.032 * scale, 0.005 * scale},
		0.15, 0, 0,
	)

	// 4 corner round turrets with crenelated tops
	tOff := keepW * 0.52
	tR := 0.052 * scale
	tH := keepH * 1.15
	corners := [4][2]float64{{-tOff, -tOff}, {tOff, -tOff}, {tOff, tOff}, {-tOff, tOff}}
	for _, c := range corners {
		tx, tz := cx+c[0], cz+c[1]
		ty0 := baseY + 0.03*scale
		ty1 := ty0 + tH
		ms.sand.addCylinder(msdbxVec3{tx, ty0, tz}, msdbxVec3{tx, ty1, tz}, tR*1.12, tR*0.94, 12, false, true)
		if grand {
			// Conical turret cap
			ms.sand.addCylinder(msdbxVec3{tx, ty1 - 0.003, tz}, msdbxVec3{tx, ty1 + 0.055*scale, tz}, tR*1.08, 0.004*scale, 12, true, true)
		} else {
			// Crenelation merlons around turret rim
			for k := 0; k < 4; k++ {
				ang := float64(k)*math.Pi*0.5 + 0.25
				mx := tx + math.Cos(ang)*tR*0.72
				mz := tz + math.Sin(ang)*tR*0.72
				ms.sand.addBox(msdbxVec3{mx, ty1 + 0.014*scale, mz}, msdbxVec3{0.022 * scale, 0.028 * scale, 0.022 * scale})
			}
		}
	}

	// Curtain wall battlements along top edges of keep
	merlonY := topKeepY + 0.014*scale
	for _, sgn := range []float64{-1, 1} {
		for _, pos := range []float64{-0.26, 0.0, 0.26} {
			ms.sand.addBox(msdbxVec3{cx + pos*keepW, merlonY, cz + sgn*keepW*0.44}, msdbxVec3{0.026 * scale, 0.028 * scale, 0.022 * scale})
			ms.sand.addBox(msdbxVec3{cx + sgn*keepW*0.44, merlonY, cz + pos*keepW}, msdbxVec3{0.022 * scale, 0.028 * scale, 0.026 * scale})
		}
	}

	// Small decorative castle doorway arch trim on +Z face
	ms.cedar.addBox(msdbxVec3{cx, baseY + 0.04*scale + 0.036*scale, cz + keepW*0.505}, msdbxVec3{0.048 * scale, 0.072 * scale, 0.012 * scale})

	if grand && rng != nil {
		// Flanking outer gatehouse mounds
		for _, sgn := range []float64{-1, 1} {
			gx := cx + sgn*(keepW*0.78)
			gz := cz + keepW*0.55
			ms.sand.addCylinder(
				msdbxVec3{gx, baseY + 0.01*scale, gz},
				msdbxVec3{gx, baseY + 0.11*scale, gz},
				0.042*scale, 0.034*scale, 10, false, true,
			)
		}
	}
}

func msdbxAddPlasticBucket(ms *msdbxMaterialSet, cx, cz, baseY, scale, yaw float64) {
	rBot := 0.068 * scale
	rTop := 0.095 * scale
	h := 0.18 * scale
	// Red tapered bucket body
	ms.plasticR.addCylinder(
		msdbxVec3{cx, baseY, cz},
		msdbxVec3{cx, baseY + h, cz},
		rBot, rTop, 16, true, true,
	)
	// Recessed sand fill inside top of bucket
	ms.sand.addCylinder(
		msdbxVec3{cx, baseY + h - 0.015*scale, cz},
		msdbxVec3{cx, baseY + h + 0.018*scale, cz},
		rTop*0.86, rTop*0.55, 14, false, true,
	)
	// Yellow rolled lip torus around top
	ms.plasticY.addTorus(msdbxVec3{cx, baseY + h, cz}, msdbxVec3{0, 1, 0}, rTop*0.99, 0.011*scale, 16, 8)

	// Wire bail handle arched to one side
	dirX := math.Cos(yaw)
	dirZ := math.Sin(yaw)
	pL := msdbxVec3{cx - dirX*rTop, baseY + h*0.92, cz - dirZ*rTop}
	pR := msdbxVec3{cx + dirX*rTop, baseY + h*0.92, cz + dirZ*rTop}
	arcMid := msdbxVec3{cx - dirZ*rTop*0.85, baseY + h*0.60, cz + dirX*rTop*0.85}
	ms.hardware.addCylinder(pL, arcMid, 0.004*scale, 0.004*scale, 6, true, true)
	ms.hardware.addCylinder(pR, arcMid, 0.004*scale, 0.004*scale, 6, true, true)
	// Blue molded grip sleeve on handle
	gripA := arcMid.add(pL.sub(arcMid).scale(0.28))
	gripB := arcMid.add(pR.sub(arcMid).scale(0.28))
	ms.plasticB.addCylinder(gripA, gripB, 0.010*scale, 0.010*scale, 8, true, true)
}

func msdbxAddPlasticShovel(ms *msdbxMaterialSet, cx, cz, baseY, scale, yaw float64) {
	// Shovel stuck into sand at ~26 degree tilt
	pitch := 0.44
	upDir := msdbxRotateYPR(msdbxVec3{0, 1, 0}, yaw, pitch, 0).norm()
	p0 := msdbxVec3{cx, baseY + 0.02*scale, cz}
	pShaftEnd := p0.add(upDir.scale(0.24 * scale))

	// Scoop blade (blue plastic)
	scoopCenter := p0.add(upDir.scale(0.03 * scale))
	ms.plasticB.addOrientedBox(scoopCenter, msdbxVec3{0.082 * scale, 0.11 * scale, 0.016 * scale}, yaw, pitch, 0)
	// Raised side rims on scoop
	for _, sgn := range []float64{-1, 1} {
		rimOff := msdbxRotateYPR(msdbxVec3{sgn * 0.038 * scale, 0.03 * scale, 0.012 * scale}, yaw, pitch, 0)
		ms.plasticB.addOrientedBox(p0.add(rimOff), msdbxVec3{0.010 * scale, 0.095 * scale, 0.024 * scale}, yaw, pitch, 0)
	}
	// Shaft
	ms.plasticB.addCylinder(p0.add(upDir.scale(0.07*scale)), pShaftEnd, 0.012*scale, 0.011*scale, 10, true, true)
	// D-grip handle (yellow accent)
	ms.plasticY.addTorus(pShaftEnd.add(upDir.scale(0.032*scale)), msdbxRotateYPR(msdbxVec3{0, 0, 1}, yaw, pitch, 0), 0.032*scale, 0.009*scale, 12, 8)
}

func msdbxAddPlasticRake(ms *msdbxMaterialSet, cx, cz, baseY, scale, yaw float64) {
	// Resting flat on sand
	pHead := msdbxVec3{cx, baseY + 0.018*scale, cz}
	dir := msdbxVec3{math.Cos(yaw), 0, math.Sin(yaw)}
	perp := msdbxVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
	pEnd := pHead.add(dir.scale(0.28 * scale))

	// Red handle
	ms.plasticR.addCylinder(pHead, pEnd, 0.010*scale, 0.011*scale, 8, true, true)
	// Yellow crossbar & 5 tines
	ms.plasticY.addOrientedBox(pHead, msdbxVec3{0.018 * scale, 0.018 * scale, 0.13 * scale}, yaw, 0, 0)
	for i := -2; i <= 2; i++ {
		tinePos := pHead.add(perp.scale(float64(i) * 0.026 * scale)).add(msdbxVec3{0, -0.012 * scale, 0})
		ms.plasticY.addOrientedBox(tinePos, msdbxVec3{0.012 * scale, 0.036 * scale, 0.010 * scale}, yaw, 0, 0)
	}
}

func msdbxAddDumpTruck(ms *msdbxMaterialSet, cx, cz, baseY, scale, yaw float64) {
	// Chunky molded plastic playground dump truck
	fwd := msdbxVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	right := msdbxVec3{math.Cos(yaw), 0, -math.Sin(yaw)}

	// Chassis
	chassisY := baseY + 0.042*scale
	ms.plasticB.addOrientedBox(msdbxVec3{cx, chassisY, cz}, msdbxVec3{0.13 * scale, 0.028 * scale, 0.25 * scale}, yaw, 0, 0)
	// Red cab in front (+fwd)
	cabPos := msdbxVec3{cx, chassisY + 0.056*scale, cz}.add(fwd.scale(0.068 * scale))
	ms.plasticR.addOrientedBox(cabPos, msdbxVec3{0.125 * scale, 0.090 * scale, 0.095 * scale}, yaw, 0, 0)
	// Yellow tipping dump bed in rear (-fwd)
	bedPos := msdbxVec3{cx, chassisY + 0.054*scale, cz}.add(fwd.scale(-0.048 * scale))
	ms.plasticY.addOrientedBox(bedPos, msdbxVec3{0.145 * scale, 0.082 * scale, 0.135 * scale}, yaw, -0.10, 0)
	// Small pile of sand inside dump bed
	ms.sand.addCylinder(
		bedPos.add(msdbxVec3{0, 0.028 * scale, 0}),
		bedPos.add(msdbxVec3{0, 0.062 * scale, 0}),
		0.055*scale, 0.022*scale, 10, false, true,
	)

	// 4 chunky blue plastic wheels with yellow hubs
	wheelY := baseY + 0.036*scale
	for _, zOff := range []float64{-0.072 * scale, 0.072 * scale} {
		for _, xOff := range []float64{-0.074 * scale, 0.074 * scale} {
			wCenter := msdbxVec3{cx, wheelY, cz}.add(fwd.scale(zOff)).add(right.scale(xOff))
			p0 := wCenter.add(right.scale(-0.016 * scale))
			p1 := wCenter.add(right.scale(+0.016 * scale))
			ms.plasticB.addCylinder(p0, p1, 0.036*scale, 0.036*scale, 12, true, true)
			ms.plasticY.addCylinder(
				wCenter.add(right.scale(-0.019*scale)),
				wCenter.add(right.scale(+0.019*scale)),
				0.016*scale, 0.016*scale, 10, true, true,
			)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 1: Backyard Cedar Square Canopy Sandbox ("canopy")
// ---------------------------------------------------------------------------

func msdbxBuildCanopyStyle(ms *msdbxMaterialSet, opts msdbxOptions, rng *rand.Rand) {
	w := opts.width
	d := opts.depth
	hw := w * 0.5
	hd := d * 0.5

	wallH := msdbxClamp(opts.height*0.18, 0.22, 0.42)
	plankT := msdbxClamp(math.Min(w, d)*0.026, 0.036, 0.065)
	courses := 3
	gap := 0.004
	plankH := (wallH - float64(courses-1)*gap) / float64(courses)

	// Stacked horizontal cedar wall planks with interlocking corner overlap
	for i := 0; i < courses; i++ {
		cy := float64(i)*(plankH+gap) + plankH*0.5
		// Front & back (+Z / -Z)
		ms.cedar.addBox(msdbxVec3{0, cy, hd - plankT*0.5}, msdbxVec3{w, plankH, plankT})
		ms.cedar.addBox(msdbxVec3{0, cy, -hd + plankT*0.5}, msdbxVec3{w, plankH, plankT})
		// Left & right (+X / -X)
		ms.cedar.addBox(msdbxVec3{hw - plankT*0.5, cy, 0}, msdbxVec3{plankT, plankH, d - 2*plankT})
		ms.cedar.addBox(msdbxVec3{-hw + plankT*0.5, cy, 0}, msdbxVec3{plankT, plankH, d - 2*plankT})
	}

	// Galvanized steel corner L-brackets & carriage bolts
	brW := plankT * 2.2
	brT := 0.008
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw + brT*0.5)
			cz := sz * (hd + brT*0.5)
			ms.hardware.addBox(msdbxVec3{cx, wallH * 0.5, sz * (hd - brW*0.5)}, msdbxVec3{brT, wallH * 0.90, brW})
			ms.hardware.addBox(msdbxVec3{sx * (hw - brW*0.5), wallH * 0.5, cz}, msdbxVec3{brW, wallH * 0.90, brT})
			for _, by := range []float64{wallH * 0.22, wallH * 0.50, wallH * 0.78} {
				ms.hardware.addBox(msdbxVec3{sx * (hw + brT + 0.004), by, sz * (hd - brW*0.55)}, msdbxVec3{0.010, 0.014, 0.014})
				ms.hardware.addBox(msdbxVec3{sx * (hw - brW*0.55), by, sz * (hd + brT + 0.004)}, msdbxVec3{0.014, 0.014, 0.010})
			}
		}
	}

	// Smooth top-rail cap ledges along all 4 sides
	ledgeW := plankT * 2.4
	ledgeT := 0.028
	ledgeY := wallH + ledgeT*0.5
	ms.bench.addBox(msdbxVec3{0, ledgeY, hd - ledgeW*0.42}, msdbxVec3{w + 0.03, ledgeT, ledgeW})
	ms.bench.addBox(msdbxVec3{0, ledgeY, -hd + ledgeW*0.42}, msdbxVec3{w + 0.03, ledgeT, ledgeW})
	ms.bench.addBox(msdbxVec3{hw - ledgeW*0.42, ledgeY, 0}, msdbxVec3{ledgeW, ledgeT, d - 2*ledgeW + 0.04})
	ms.bench.addBox(msdbxVec3{-hw + ledgeW*0.42, ledgeY, 0}, msdbxVec3{ledgeW, ledgeT, d - 2*ledgeW + 0.04})

	// Wide mitered triangular corner bench seats at all 4 corners
	seatLeg := msdbxClamp(math.Min(w, d)*0.22, 0.24, 0.52)
	seatY0 := wallH
	seatY1 := wallH + ledgeT + 0.008
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - plankT*0.25)
			cz := sz * (hd - plankT*0.25)
			tri := [][2]float64{
				{cx, cz},
				{cx - sx*seatLeg, cz},
				{cx, cz - sz*seatLeg},
			}
			ms.bench.addPolygonSlab(tri, seatY0, seatY1)
		}
	}

	// Softly mounded golden play-sand bed
	sandBaseY := wallH * 0.70
	phaseX := rng.Float64() * 6.28
	phaseZ := rng.Float64() * 6.28
	moundAmp := wallH * 0.14
	inHW := hw - plankT*0.9
	inHD := hd - plankT*0.9
	sandHeight := func(x, z float64) float64 {
		nx := x / math.Max(0.1, inHW)
		nz := z / math.Max(0.1, inHD)
		r2 := nx*nx + nz*nz
		dome := math.Exp(-r2*1.4) * moundAmp
		ripple := math.Sin(nx*3.2+phaseX)*math.Cos(nz*2.8+phaseZ)*(moundAmp*0.35) +
			math.Sin((nx+nz)*4.5+phaseX*0.5)*(moundAmp*0.18)
		// Slightly taper near walls so sand sits neatly below rim
		edgeDrop := msdbxClamp((math.Max(math.Abs(nx), math.Abs(nz))-0.72)*0.12, 0, 0.04)
		return sandBaseY + dome + ripple - edgeDrop
	}
	ms.sand.addSandBed(-inHW, inHW, -inHD, inHD, sandBaseY*0.45, 22, 22, nil, sandHeight)

	// Overhead striped canvas sun-shade canopy on 4 corner timber posts
	if opts.canopy {
		postS := msdbxClamp(math.Min(w, d)*0.036, 0.055, 0.095)
		eaveH := math.Max(wallH+0.55, opts.height*0.80)
		ridgeH := math.Max(eaveH+0.18, opts.height)
		postOffX := hw - postS*0.55
		postOffZ := hd - postS*0.55

		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				px, pz := sx*postOffX, sz*postOffZ
				// Corner vertical timber post from ground up to eave
				ms.cedar.addBox(msdbxVec3{px, eaveH * 0.5, pz}, msdbxVec3{postS, eaveH, postS})
				// Decorative painted post cap & base collar
				ms.painted.addBox(msdbxVec3{px, eaveH + 0.018, pz}, msdbxVec3{postS * 1.32, 0.036, postS * 1.32})
				ms.painted.addBox(msdbxVec3{px, 0.025, pz}, msdbxVec3{postS * 1.24, 0.05, postS * 1.24})

				// Diagonal timber knee braces near eave
				braceDrop := math.Min(0.28, (eaveH-wallH)*0.24)
				braceSpan := math.Min(0.28, w*0.16)
				ms.cedar.addBeam(
					msdbxVec3{px, eaveH - braceDrop, pz},
					msdbxVec3{px - sx*braceSpan, eaveH - 0.03, pz},
					postS*0.55, postS*0.55,
				)
				ms.cedar.addBeam(
					msdbxVec3{px, eaveH - braceDrop, pz},
					msdbxVec3{px, eaveH - 0.03, pz - sz*braceSpan},
					postS*0.55, postS*0.55,
				)
			}
		}

		// Perimeter eave beams & ridge beam
		beamS := postS * 0.78
		ms.cedar.addBox(msdbxVec3{0, eaveH - beamS*0.5, postOffZ}, msdbxVec3{w, beamS, beamS})
		ms.cedar.addBox(msdbxVec3{0, eaveH - beamS*0.5, -postOffZ}, msdbxVec3{w, beamS, beamS})
		ms.cedar.addBox(msdbxVec3{postOffX, eaveH - beamS*0.5, 0}, msdbxVec3{beamS, beamS, d})
		ms.cedar.addBox(msdbxVec3{-postOffX, eaveH - beamS*0.5, 0}, msdbxVec3{beamS, beamS, d})
		ms.cedar.addBox(msdbxVec3{0, ridgeH - beamS*0.45, 0}, msdbxVec3{beamS * 0.9, beamS * 0.9, d + 0.12})

		// Gable rafters at front and back
		for _, sz := range []float64{-1, 1} {
			zR := sz * postOffZ
			ms.cedar.addBeam(msdbxVec3{-postOffX, eaveH, zR}, msdbxVec3{0, ridgeH, zR}, beamS*0.75, beamS*0.75)
			ms.cedar.addBeam(msdbxVec3{postOffX, eaveH, zR}, msdbxVec3{0, ridgeH, zR}, beamS*0.75, beamS*0.75)
		}

		// Alternating striped canvas roof panels along Z (both left and right slopes)
		overhangX := 0.10
		overhangZ := 0.09
		stripes := 8
		totalZ := d + 2*overhangZ
		stripeLen := totalZ / float64(stripes)
		slopeRun := hw + overhangX
		slopeRise := ridgeH - eaveH
		slopeLen := math.Hypot(slopeRun, slopeRise)
		slopeAngle := math.Atan2(slopeRise, slopeRun)
		canvasT := 0.016

		for i := 0; i < stripes; i++ {
			sub := ms.canvasA
			if i%2 == 1 {
				sub = ms.canvasB
			}
			zc := -totalZ*0.5 + (float64(i)+0.5)*stripeLen
			// Right slope (+X)
			sub.addOrientedBox(
				msdbxVec3{slopeRun * 0.5, eaveH + slopeRise*0.5 + canvasT*0.6, zc},
				msdbxVec3{slopeLen, canvasT, stripeLen * 0.995},
				0, 0, -slopeAngle,
			)
			// Left slope (-X)
			sub.addOrientedBox(
				msdbxVec3{-slopeRun * 0.5, eaveH + slopeRise*0.5 + canvasT*0.6, zc},
				msdbxVec3{slopeLen, canvasT, stripeLen * 0.995},
				0, 0, slopeAngle,
			)
			// Hanging side valance flaps along both eaves
			valH := 0.11
			sub.addBox(msdbxVec3{hw + overhangX - 0.008, eaveH - valH*0.42, zc}, msdbxVec3{0.014, valH, stripeLen * 0.94})
			sub.addBox(msdbxVec3{-(hw + overhangX - 0.008), eaveH - valH*0.42, zc}, msdbxVec3{0.014, valH, stripeLen * 0.94})
		}
	}

	// Sculpted sandcastle & molded plastic sand toys
	if opts.toys {
		toyScale := msdbxClamp(math.Min(w, d)/2.10, 0.55, 1.45)
		cx := (rng.Float64() - 0.5) * inHW * 0.25
		cz := -inHD * 0.18
		msdbxAddSandcastle(ms, cx, cz, sandHeight(cx, cz), toyScale, false, rng)

		bx := inHW * 0.44
		bz := inHD * 0.34
		msdbxAddPlasticBucket(ms, bx, bz, sandHeight(bx, bz)-0.005, toyScale, rng.Float64()*6.28)

		sx := -inHW * 0.40
		sz := inHD * 0.26
		msdbxAddPlasticShovel(ms, sx, sz, sandHeight(sx, sz), toyScale, 0.8+rng.Float64()*0.8)

		rx := -inHW * 0.36
		rz := -inHD * 0.44
		msdbxAddPlasticRake(ms, rx, rz, sandHeight(rx, rz), toyScale, 0.4+rng.Float64()*0.6)

		tx := inHW * 0.34
		tz := -inHD * 0.36
		msdbxAddDumpTruck(ms, tx, tz, sandHeight(tx, tz)-0.005, toyScale, -0.6+rng.Float64()*0.5)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Neighborhood Park Octagonal Heavy-Timber Sandpit ("octagon")
// ---------------------------------------------------------------------------

func msdbxOctagonRing(radius float64) [][2]float64 {
	pts := make([][2]float64, 8)
	for i := 0; i < 8; i++ {
		ang := (float64(i) + 0.5) * math.Pi / 4.0
		pts[i] = [2]float64{math.Cos(ang) * radius, math.Sin(ang) * radius}
	}
	return pts
}

func msdbxPointInOctagon(x, z, apothem float64) bool {
	ax, az := math.Abs(x), math.Abs(z)
	if ax > apothem || az > apothem {
		return false
	}
	return (ax+az)*0.70710678 <= apothem
}

func msdbxBuildOctagonStyle(ms *msdbxMaterialSet, opts msdbxOptions, rng *rand.Rand) {
	outerR := math.Min(opts.width, opts.depth) * 0.5
	wallH := msdbxClamp(opts.height*0.20, 0.26, 0.46)
	timberT := msdbxClamp(outerR*0.095, 0.075, 0.14)
	courses := 3
	gap := 0.004
	courseH := (wallH - float64(courses-1)*gap) / float64(courses)

	ring := msdbxOctagonRing(outerR)
	midR := outerR - timberT*0.5
	midRing := msdbxOctagonRing(midR)

	// 8-sided stacked heavy timber crib walls
	for c := 0; c < courses; c++ {
		cy := float64(c)*(courseH+gap) + courseH*0.5
		for i := 0; i < 8; i++ {
			next := (i + 1) % 8
			p0 := msdbxVec3{midRing[i][0], cy, midRing[i][1]}
			p1 := msdbxVec3{midRing[next][0], cy, midRing[next][1]}
			// Slightly extend ends to interlock at vertices
			dir := p1.sub(p0).norm()
			ext := timberT * 0.42
			ms.cedar.addBeam(p0.sub(dir.scale(ext)), p1.add(dir.scale(ext)), timberT, courseH)
		}
	}

	// Vertical corner tie posts & galvanized bolt plates at all 8 vertices
	for i := 0; i < 8; i++ {
		vx, vz := ring[i][0]*0.96, ring[i][1]*0.96
		ms.painted.addCylinder(
			msdbxVec3{vx, 0, vz},
			msdbxVec3{vx, wallH + 0.01, vz},
			timberT*0.42, timberT*0.42, 8, true, true,
		)
		// Hardware tie bolt head on outer face
		ox, oz := ring[i][0]*1.01, ring[i][1]*1.01
		ms.hardware.addBox(msdbxVec3{ox, wallH * 0.5, oz}, msdbxVec3{0.024, wallH * 0.72, 0.024})
	}

	// Continuous wide 8-sided mitered seating rim around entire perimeter
	rimOuterR := outerR + timberT*0.35
	rimInnerR := outerR - timberT*1.65
	rimMidR := (rimOuterR + rimInnerR) * 0.5
	rimW := rimOuterR - rimInnerR
	rimT := 0.036
	rimY := wallH + rimT*0.5
	rimRing := msdbxOctagonRing(rimMidR)
	for i := 0; i < 8; i++ {
		next := (i + 1) % 8
		p0 := msdbxVec3{rimRing[i][0], rimY, rimRing[i][1]}
		p1 := msdbxVec3{rimRing[next][0], rimY, rimRing[next][1]}
		dir := p1.sub(p0).norm()
		ext := rimW * 0.44
		ms.bench.addBeam(p0.sub(dir.scale(ext)), p1.add(dir.scale(ext)), rimW, rimT)
	}

	// Sculpted octagonal play-sand bed
	innerApothem := (outerR - timberT*0.85) * math.Cos(math.Pi/8.0)
	sandBaseY := wallH * 0.68
	phaseA := rng.Float64() * 6.28
	phaseB := rng.Float64() * 6.28
	moundAmp := wallH * 0.16
	sandHeight := func(x, z float64) float64 {
		r := math.Hypot(x, z) / math.Max(0.1, innerApothem)
		dome := math.Exp(-r*r*1.8) * moundAmp
		ripple := math.Sin(x*3.5+phaseA) * math.Cos(z*3.5+phaseB) * (moundAmp * 0.32)
		pit := -math.Exp(-math.Pow((x-innerApothem*0.38)/0.25, 2)-math.Pow((z-innerApothem*0.25)/0.25, 2)) * (moundAmp * 0.55)
		return sandBaseY + dome + ripple + pit
	}
	ms.sand.addSandBed(
		-innerApothem, innerApothem, -innerApothem, innerApothem,
		sandBaseY*0.42, 24, 24,
		func(x, z float64) bool { return msdbxPointInOctagon(x, z, innerApothem) },
		sandHeight,
	)

	// Optional 4-post octagonal hipped canvas shade pavilion
	if opts.canopy {
		postR := outerR * 0.94
		postS := msdbxClamp(outerR*0.072, 0.06, 0.10)
		eaveH := math.Max(wallH+0.60, opts.height*0.76)
		peakH := math.Max(eaveH+0.26, opts.height)

		// 4 corner posts at alternating octagon vertices
		for i := 0; i < 8; i += 2 {
			px, pz := ring[i][0]*0.94, ring[i][1]*0.94
			ms.cedar.addBox(msdbxVec3{px, eaveH * 0.5, pz}, msdbxVec3{postS, eaveH, postS})
			ms.painted.addBox(msdbxVec3{px, eaveH + 0.02, pz}, msdbxVec3{postS * 1.35, 0.04, postS * 1.35})
		}

		// Octagonal eave ring beam
		eaveRing := msdbxOctagonRing(postR)
		for i := 0; i < 8; i++ {
			next := (i + 1) % 8
			ms.cedar.addBeam(
				msdbxVec3{eaveRing[i][0], eaveH - postS*0.4, eaveRing[i][1]},
				msdbxVec3{eaveRing[next][0], eaveH - postS*0.4, eaveRing[next][1]},
				postS*0.72, postS*0.72,
			)
		}

		// 8 hip rafters + 8 alternating striped triangular canvas roof panels
		canopyRing := msdbxOctagonRing(outerR * 1.08)
		apex := msdbxVec3{0, peakH, 0}
		for i := 0; i < 8; i++ {
			next := (i + 1) % 8
			p0 := msdbxVec3{canopyRing[i][0], eaveH, canopyRing[i][1]}
			p1 := msdbxVec3{canopyRing[next][0], eaveH, canopyRing[next][1]}
			ms.cedar.addBeam(msdbxVec3{eaveRing[i][0], eaveH, eaveRing[i][1]}, apex.add(msdbxVec3{0, -0.02, 0}), postS*0.55, postS*0.55)

			sub := ms.canvasA
			if i%2 == 1 {
				sub = ms.canvasB
			}
			// Thickened triangular roof facet (top + underside + edge)
			thick := msdbxVec3{0, 0.018, 0}
			aTop, bTop, cTop := p0.add(thick), p1.add(thick), apex.add(thick)
			// Ensure upward-facing normal
			nTop := bTop.sub(aTop).cross(cTop.sub(aTop))
			if nTop.y < 0 {
				aTop, bTop = bTop, aTop
				p0, p1 = p1, p0
			}
			nU := bTop.sub(aTop).cross(cTop.sub(aTop)).norm()
			ia := sub.addVertex(aTop, nU, 0, 0)
			ib := sub.addVertex(bTop, nU, 1, 0)
			ic := sub.addVertex(cTop, nU, 0.5, 1)
			sub.addTri(ia, ib, ic)

			// Underside
			nD := nU.scale(-1)
			ja := sub.addVertex(p0, nD, 0, 0)
			jb := sub.addVertex(p1, nD, 1, 0)
			jc := sub.addVertex(apex, nD, 0.5, 1)
			sub.addTri(ja, jc, jb)

			// Eave valance strip
			sub.addQuad(p0, p1, p1.add(msdbxVec3{0, -0.09, 0}), p0.add(msdbxVec3{0, -0.09, 0}))
			sub.addQuad(p1, p0, p0.add(msdbxVec3{0, -0.09, 0}), p1.add(msdbxVec3{0, -0.09, 0}))
		}

		// Painted finial cap at apex
		ms.painted.addCylinder(
			msdbxVec3{0, peakH - 0.02, 0},
			msdbxVec3{0, peakH + 0.09, 0},
			0.055, 0.015, 10, true, true,
		)
	}

	// Grand multi-turret sandcastle & scattered toys
	if opts.toys {
		toyScale := msdbxClamp(outerR/1.05, 0.55, 1.45)
		cx := (rng.Float64() - 0.5) * innerApothem * 0.16
		cz := -innerApothem * 0.10
		msdbxAddSandcastle(ms, cx, cz, sandHeight(cx, cz), toyScale, true, rng)

		bx := innerApothem * 0.48
		bz := innerApothem * 0.30
		msdbxAddPlasticBucket(ms, bx, bz, sandHeight(bx, bz)-0.005, toyScale, rng.Float64()*6.28)

		sx := -innerApothem * 0.45
		sz := innerApothem * 0.36
		msdbxAddPlasticShovel(ms, sx, sz, sandHeight(sx, sz), toyScale, 0.5+rng.Float64()*0.9)

		rx := -innerApothem * 0.42
		rz := -innerApothem * 0.42
		msdbxAddPlasticRake(ms, rx, rz, sandHeight(rx, rz), toyScale, 1.1+rng.Float64()*0.7)

		tx := innerApothem * 0.42
		tz := -innerApothem * 0.38
		msdbxAddDumpTruck(ms, tx, tz, sandHeight(tx, tz)-0.005, toyScale, -0.9+rng.Float64()*0.6)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Whimsical Playground Wooden Pirate-Ship Sandbox ("boat")
// ---------------------------------------------------------------------------

// msdbxBoatHalfWidth returns the boat hull half-width at normalized longitudinal coordinate t in [-1, 1]
// where t = -1 is flat stern (-Z) and t = +1 is pointed bow/prow (+Z).
func msdbxBoatHalfWidth(t, halfW float64) float64 {
	if t <= -1.0 || t >= 1.0 {
		return 0
	}
	if t <= 0.25 {
		// Gentle taper toward stern
		u := (t + 1.0) / 1.25 // 0 at stern, 1 at mid-forward
		return halfW * (0.76 + 0.24*math.Sin(u*math.Pi*0.5))
	}
	// Smooth pointed bow curve from t=0.25 to t=1.0
	u := (t - 0.25) / 0.75
	return halfW * math.Pow(1.0-u*u, 0.72)
}

func msdbxBuildBoatStyle(ms *msdbxMaterialSet, opts msdbxOptions, rng *rand.Rand) {
	// Boat length along Z, beam width along X.
	beam := opts.width * 0.78
	if beam < 0.75 {
		beam = 0.75
	}
	length := math.Max(opts.depth, opts.width*1.12)
	halfW := beam * 0.5
	halfL := length * 0.5

	wallH := msdbxClamp(opts.height*0.20, 0.26, 0.44)
	plankT := msdbxClamp(beam*0.042, 0.042, 0.075)
	sternDeckZ := -halfL * 0.44
	sternDeckH := wallH * 1.12

	// Sample hull profile stations from stern (-1) to bow (+1)
	const nSeg = 12
	stations := make([]float64, nSeg+1)
	for i := 0; i <= nSeg; i++ {
		stations[i] = -1.0 + 2.0*float64(i)/float64(nSeg)
	}

	// Stacked wooden hull planking (3 courses) along port and starboard sides
	courses := 3
	gap := 0.004
	courseH := (wallH - float64(courses-1)*gap) / float64(courses)
	for c := 0; c < courses; c++ {
		cy := float64(c)*(courseH+gap) + courseH*0.5
		flare := 1.0 + float64(c)*0.045
		for i := 0; i < nSeg; i++ {
			t0, t1 := stations[i], stations[i+1]
			z0, z1 := t0*halfL, t1*halfL
			x0 := msdbxBoatHalfWidth(t0, halfW) * flare
			x1 := msdbxBoatHalfWidth(t1, halfW) * flare
			// Starboard (+X) and Port (-X)
			ms.cedar.addBeam(msdbxVec3{x0, cy, z0}, msdbxVec3{x1, cy, z1}, plankT, courseH)
			ms.cedar.addBeam(msdbxVec3{-x0, cy, z0}, msdbxVec3{-x1, cy, z1}, plankT, courseH)
		}
		// Transom stern wall at -halfL
		xs := msdbxBoatHalfWidth(-0.999, halfW) * flare
		ms.cedar.addBox(msdbxVec3{0, cy, -halfL + plankT*0.4}, msdbxVec3{xs * 2.0, courseH, plankT})
	}

	// Painted maritime navy rub-rail trim & raised bow stempost
	rubY := wallH * 0.88
	for i := 0; i < nSeg; i++ {
		t0, t1 := stations[i], stations[i+1]
		z0, z1 := t0*halfL, t1*halfL
		x0 := msdbxBoatHalfWidth(t0, halfW)*1.10 + plankT*0.45
		x1 := msdbxBoatHalfWidth(t1, halfW)*1.10 + plankT*0.45
		ms.painted.addBeam(msdbxVec3{x0, rubY, z0}, msdbxVec3{x1, rubY, z1}, 0.028, 0.042)
		ms.painted.addBeam(msdbxVec3{-x0, rubY, z0}, msdbxVec3{-x1, rubY, z1}, 0.028, 0.042)
	}
	// Curved/angled bowsprit & stempost at +halfL
	ms.painted.addBeam(
		msdbxVec3{0, 0.04, halfL - 0.03},
		msdbxVec3{0, wallH * 1.42, halfL + 0.14},
		plankT*1.15, plankT*1.25,
	)
	ms.cedar.addCylinder(
		msdbxVec3{0, wallH * 1.18, halfL + 0.02},
		msdbxVec3{0, wallH * 1.56, halfL + 0.44},
		0.032, 0.018, 10, true, true,
	)

	// Pointed prow triangular bench seat at the bow
	bowSeatZ := halfL * 0.56
	bowSeatW := msdbxBoatHalfWidth(0.56, halfW) * 1.04
	bowPoly := [][2]float64{
		{0, halfL * 0.99},
		{-bowSeatW, bowSeatZ},
		{bowSeatW, bowSeatZ},
	}
	ms.bench.addPolygonSlab(bowPoly, wallH, wallH+0.036)

	// Gunwale seating rims along midship sides
	for i := 2; i < nSeg-2; i++ {
		t0, t1 := stations[i], stations[i+1]
		z0, z1 := t0*halfL, t1*halfL
		x0 := msdbxBoatHalfWidth(t0, halfW) * 1.06
		x1 := msdbxBoatHalfWidth(t1, halfW) * 1.06
		ms.bench.addBeam(msdbxVec3{x0, wallH + 0.018, z0}, msdbxVec3{x1, wallH + 0.018, z1}, plankT*2.2, 0.034)
		ms.bench.addBeam(msdbxVec3{-x0, wallH + 0.018, z0}, msdbxVec3{-x1, wallH + 0.018, z1}, plankT*2.2, 0.034)
	}

	// Raised rear captain's quarterdeck platform at stern (-halfL .. sternDeckZ)
	sternW0 := msdbxBoatHalfWidth(-0.999, halfW) * 1.04
	sternW1 := msdbxBoatHalfWidth(sternDeckZ/halfL, halfW) * 1.04
	sternPoly := [][2]float64{
		{-sternW0, -halfL},
		{sternW0, -halfL},
		{sternW1, sternDeckZ},
		{-sternW1, sternDeckZ},
	}
	ms.bench.addPolygonSlab(sternPoly, wallH*0.85, sternDeckH)
	// Rear railing posts & rail around captain's deck
	railH := sternDeckH + 0.34
	for _, sx := range []float64{-1, 1} {
		ms.painted.addBox(msdbxVec3{sx * (sternW0 - 0.04), (sternDeckH + railH) * 0.5, -halfL + 0.05}, msdbxVec3{0.05, railH - sternDeckH, 0.05})
		ms.painted.addBox(msdbxVec3{sx * (sternW1 - 0.04), (sternDeckH + railH) * 0.5, sternDeckZ + 0.04}, msdbxVec3{0.05, railH - sternDeckH, 0.05})
		ms.bench.addBeam(
			msdbxVec3{sx * (sternW0 - 0.04), railH, -halfL + 0.05},
			msdbxVec3{sx * (sternW1 - 0.04), railH, sternDeckZ + 0.04},
			0.055, 0.035,
		)
	}
	ms.bench.addBox(msdbxVec3{0, railH, -halfL + 0.05}, msdbxVec3{sternW0*2.0 - 0.04, 0.035, 0.06})

	// Captain's steering helm pedestal & spoked ship's wheel on stern deck
	helmZ := sternDeckZ - 0.14
	helmTopY := sternDeckH + 0.50
	ms.painted.addBox(msdbxVec3{0, sternDeckH + 0.25, helmZ}, msdbxVec3{0.10, 0.50, 0.10})
	wheelCenter := msdbxVec3{0, helmTopY, helmZ + 0.08}
	wheelR := msdbxClamp(beam*0.14, 0.14, 0.24)
	// Horizontal axle
	ms.hardware.addCylinder(
		msdbxVec3{0, helmTopY, helmZ - 0.05},
		msdbxVec3{0, helmTopY, helmZ + 0.12},
		0.020, 0.020, 10, true, true,
	)
	// Wooden helm wheel rim & 8 turned spokes
	ms.painted.addTorus(wheelCenter, msdbxVec3{0, 0, 1}, wheelR, 0.018, 18, 8)
	ms.hardware.addCylinder(
		wheelCenter.add(msdbxVec3{0, 0, -0.025}),
		wheelCenter.add(msdbxVec3{0, 0, 0.025}),
		0.042, 0.042, 12, true, true,
	)
	for k := 0; k < 8; k++ {
		ang := float64(k) * math.Pi / 4.0
		dir := msdbxVec3{math.Cos(ang), math.Sin(ang), 0}
		ms.bench.addCylinder(
			wheelCenter.add(dir.scale(0.03)),
			wheelCenter.add(dir.scale(wheelR*1.26)),
			0.012, 0.009, 8, true, true,
		)
	}

	// Sand-filled hull deck between sternDeckZ and bowSeatZ
	sandBaseY := wallH * 0.68
	phaseX := rng.Float64() * 6.28
	phaseZ := rng.Float64() * 6.28
	moundAmp := wallH * 0.14
	sandHeight := func(x, z float64) float64 {
		u := (z - sternDeckZ) / math.Max(0.2, bowSeatZ-sternDeckZ)
		ripple := math.Sin(x*4.2+phaseX)*math.Cos(z*3.6+phaseZ)*(moundAmp*0.35) +
			math.Sin(u*math.Pi)*moundAmp*0.75
		return sandBaseY + ripple
	}
	ms.sand.addSandBed(
		-halfW, halfW, sternDeckZ, bowSeatZ+0.12,
		sandBaseY*0.42, 20, 24,
		func(x, z float64) bool {
			if z < sternDeckZ || z > halfL*0.92 {
				return false
			}
			hw := msdbxBoatHalfWidth(z/halfL, halfW) - plankT*0.75
			return math.Abs(x) <= hw
		},
		sandHeight,
	)

	// Main wooden mast with yardarm and pirate pennant flag
	mastZ := halfL * 0.36
	mastH := math.Max(wallH+0.75, opts.height)
	mastR := msdbxClamp(beam*0.028, 0.032, 0.052)
	ms.cedar.addCylinder(
		msdbxVec3{0, 0.02, mastZ},
		msdbxVec3{0, mastH, mastZ},
		mastR*1.12, mastR*0.78, 12, true, true,
	)
	// Mast collar & finial ball
	ms.painted.addCylinder(msdbxVec3{0, sandBaseY, mastZ}, msdbxVec3{0, sandBaseY + 0.08, mastZ}, mastR*1.65, mastR*1.45, 10, true, true)
	ms.painted.addCylinder(msdbxVec3{0, mastH - 0.02, mastZ}, msdbxVec3{0, mastH + 0.06, mastZ}, mastR*1.15, 0.008, 10, true, true)

	// Cross yardarm
	yardY := mastH * 0.80
	yardW := beam * 0.86
	ms.cedar.addCylinder(
		msdbxVec3{-yardW * 0.5, yardY, mastZ},
		msdbxVec3{yardW * 0.5, yardY, mastZ},
		mastR*0.62, mastR*0.62, 10, true, true,
	)

	// Fluttering pirate pennant flag at mast top
	flagH := 0.16
	flagL := 0.36
	flagY := mastH - flagH*0.55
	ms.canvasB.addOrientedBox(
		msdbxVec3{0, flagY, mastZ - flagL*0.52},
		msdbxVec3{0.014, flagH, flagL},
		0.14, 0, 0,
	)
	ms.canvasA.addOrientedBox(
		msdbxVec3{0, flagY, mastZ - flagL*0.45},
		msdbxVec3{0.020, flagH * 0.42, flagL * 0.32},
		0.14, 0, 0,
	)

	// Optional striped pirate-ship sun canopy stretched from mast yardarm to stern posts
	if opts.canopy {
		rearPostY := math.Max(railH+0.45, mastH*0.72)
		rearX := sternW0 * 0.88
		rearZ := -halfL + 0.08
		for _, sx := range []float64{-1, 1} {
			ms.cedar.addCylinder(
				msdbxVec3{sx * rearX, sternDeckH, rearZ},
				msdbxVec3{sx * rearX, rearPostY, rearZ},
				mastR*0.78, mastR*0.70, 10, true, true,
			)
			ms.painted.addBox(msdbxVec3{sx * rearX, rearPostY + 0.02, rearZ}, msdbxVec3{0.065, 0.036, 0.065})
		}
		// Rear canopy spreader bar
		ms.cedar.addCylinder(
			msdbxVec3{-rearX, rearPostY - 0.02, rearZ},
			msdbxVec3{rearX, rearPostY - 0.02, rearZ},
			mastR*0.55, mastR*0.55, 10, true, true,
		)

		// Striped canvas sun-sail canopy sloping gently from yardarm back to stern bar
		stripes := 7
		canopyW := math.Max(yardW, rearX*2.0) * 1.04
		stripeW := canopyW / float64(stripes)
		runZ := mastZ - rearZ
		riseY := yardY - rearPostY
		canopyLen := math.Hypot(runZ, riseY)
		pitch := math.Atan2(riseY, runZ)
		midZ := (mastZ + rearZ) * 0.5
		midY := (yardY+rearPostY)*0.5 + 0.015

		for i := 0; i < stripes; i++ {
			sub := ms.canvasA
			if i%2 == 1 {
				sub = ms.canvasB
			}
			xc := -canopyW*0.5 + (float64(i)+0.5)*stripeW
			sub.addOrientedBox(
				msdbxVec3{xc, midY, midZ},
				msdbxVec3{stripeW * 0.992, 0.016, canopyLen},
				0, -pitch, 0,
			)
		}
	}

	// Sandcastle & plastic beach toys inside the ship's sand hull
	if opts.toys {
		toyScale := msdbxClamp(beam/1.65, 0.50, 1.35)
		cx := (rng.Float64() - 0.5) * halfW * 0.18
		cz := (sternDeckZ + bowSeatZ) * 0.48
		msdbxAddSandcastle(ms, cx, cz, sandHeight(cx, cz), toyScale*0.92, false, rng)

		bx := halfW * 0.42
		bz := sternDeckZ + (bowSeatZ-sternDeckZ)*0.28
		msdbxAddPlasticBucket(ms, bx, bz, sandHeight(bx, bz)-0.005, toyScale, rng.Float64()*6.28)

		sx := -halfW * 0.38
		sz := sternDeckZ + (bowSeatZ-sternDeckZ)*0.34
		msdbxAddPlasticShovel(ms, sx, sz, sandHeight(sx, sz), toyScale, 0.9+rng.Float64()*0.7)

		rx := -halfW * 0.30
		rz := sternDeckZ + (bowSeatZ-sternDeckZ)*0.72
		msdbxAddPlasticRake(ms, rx, rz, sandHeight(rx, rz), toyScale, 0.3+rng.Float64()*0.6)
	}
}
