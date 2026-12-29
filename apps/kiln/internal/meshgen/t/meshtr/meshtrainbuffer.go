package meshtr

import (
	"errors"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtbfDefaultStyle  = "steel"
	mtbfDefaultWidth  = 2.6
	mtbfDefaultDepth  = 3.4
	mtbfDefaultHeight = 1.25
	mtbfDefaultGauge  = 1.435
	mtbfDefaultLamp   = true
	mtbfDefaultSeed   = int64(1)

	mtbfMinWidth  = 1.4
	mtbfMaxWidth  = 5.0
	mtbfMinDepth  = 1.6
	mtbfMaxDepth  = 8.0
	mtbfMinHeight = 0.7
	mtbfMaxHeight = 2.6
	mtbfMinGauge  = 0.6
	mtbfMaxGauge  = 2.2
)

var MeshtrainbufferCommand = &clikit.Command{
	Name:    "meshtrainbuffer",
	Summary: "Generate procedural European steel rail buffer stop, heavy hydraulic terminal bumper, and wooden timber bump-post GLBs",
	Define:  mtbfDefine,
}

type mtbfOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Gauge  float64
	Lamp   bool
	Seed   int64
}

type mtbfResolved struct {
	style  string
	width  float64
	depth  float64
	height float64
	gauge  float64
	lamp   bool
	seed   int64
}

type mtbfReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Gauge     float64    `json:"gauge"`
	Lamp      bool       `json:"lamp"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtbfResult struct {
	clikit.Result
	mtbfReport
}

func mtbfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		gauge   float64
		lamp    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtbfDefaultStyle, "buffer stop `style`: steel, hydraulic, or timber")
	fs.Float64Var(&width, "width", mtbfDefaultWidth, "track bed and sleeper `width` in meters (1.4..5.0)")
	fs.Float64Var(&depth, "depth", mtbfDefaultDepth, "track bed `depth` in meters along Z (1.6..8.0)")
	fs.Float64Var(&height, "height", mtbfDefaultHeight, "buffer stop `height` in meters above track bed (0.7..2.6)")
	fs.Float64Var(&gauge, "gauge", mtbfDefaultGauge, "rail `gauge` spacing in meters (0.6..2.2; standard 1.435)")
	fs.BoolVar(&lamp, "lamp", mtbfDefaultLamp, "include emissive red end-of-track marker lamp and stop sign")
	fs.Int64Var(&seed, "seed", mtbfDefaultSeed, "deterministic PRNG `seed` for ballast and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh trainbuffer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh trainbuffer needs -o <output.glb>")
		}

		cfg, err := mtbfResolveOptions(mtbfOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Gauge:  gauge,
			Lamp:   lamp,
			Seed:   seed,
		})
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := mtbfWriteGLB(outPath, cfg)
		if err != nil {
			return err
		}

		doc := mtbfResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtrainbuffer"},
			mtbfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, gauge=%.3f, lamp=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Gauge, rep.Lamp, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtbfResolveOptions(opts mtbfOptions) (mtbfResolved, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtbfDefaultStyle
	}
	switch style {
	case "steel", "hydraulic", "timber":
	default:
		return mtbfResolved{}, fmt.Errorf("-style must be steel, hydraulic, or timber, got %q", opts.Style)
	}

	if !mtbfIsFinite(opts.Width) || opts.Width < mtbfMinWidth || opts.Width > mtbfMaxWidth {
		return mtbfResolved{}, fmt.Errorf("-width must be finite and in [%.1f, %.1f], got %v", mtbfMinWidth, mtbfMaxWidth, opts.Width)
	}
	if !mtbfIsFinite(opts.Depth) || opts.Depth < mtbfMinDepth || opts.Depth > mtbfMaxDepth {
		return mtbfResolved{}, fmt.Errorf("-depth must be finite and in [%.1f, %.1f], got %v", mtbfMinDepth, mtbfMaxDepth, opts.Depth)
	}
	if !mtbfIsFinite(opts.Height) || opts.Height < mtbfMinHeight || opts.Height > mtbfMaxHeight {
		return mtbfResolved{}, fmt.Errorf("-height must be finite and in [%.1f, %.1f], got %v", mtbfMinHeight, mtbfMaxHeight, opts.Height)
	}
	if !mtbfIsFinite(opts.Gauge) || opts.Gauge < mtbfMinGauge || opts.Gauge > mtbfMaxGauge {
		return mtbfResolved{}, fmt.Errorf("-gauge must be finite and in [%.1f, %.1f], got %v", mtbfMinGauge, mtbfMaxGauge, opts.Gauge)
	}
	if opts.Gauge >= opts.Width-0.15 {
		return mtbfResolved{}, fmt.Errorf("-gauge (%.3f) must be narrower than -width (%.3f) by at least 0.15m", opts.Gauge, opts.Width)
	}

	return mtbfResolved{
		style:  style,
		width:  opts.Width,
		depth:  opts.Depth,
		height: opts.Height,
		gauge:  opts.Gauge,
		lamp:   opts.Lamp,
		seed:   opts.Seed,
	}, nil
}

// --- Geometry container and material slots ---

type mtbfVec3 struct {
	x, y, z float64
}

func (v mtbfVec3) add(o mtbfVec3) mtbfVec3  { return mtbfVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mtbfVec3) sub(o mtbfVec3) mtbfVec3  { return mtbfVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mtbfVec3) scale(s float64) mtbfVec3 { return mtbfVec3{v.x * s, v.y * s, v.z * s} }
func (v mtbfVec3) dot(o mtbfVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mtbfVec3) cross(o mtbfVec3) mtbfVec3 {
	return mtbfVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mtbfVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mtbfVec3) norm() mtbfVec3 {
	l := v.length()
	if l < 1e-12 {
		return mtbfVec3{0, 1, 0}
	}
	return mtbfVec3{v.x / l, v.y / l, v.z / l}
}

type mtbfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mtbfSubmesh) addVert(p, n mtbfVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mtbfSubmesh) addQuad(p0, p1, p2, p3 mtbfVec3, uvScale float64) {
	e1 := p1.sub(p0)
	e2 := p3.sub(p0)
	n := e1.cross(e2).norm()
	if uvScale <= 0 {
		uvScale = 1.0
	}
	uLen := e1.length() * uvScale
	vLen := e2.length() * uvScale
	i0 := sm.addVert(p0, n, 0, 0)
	i1 := sm.addVert(p1, n, uLen, 0)
	i2 := sm.addVert(p2, n, uLen, vLen)
	i3 := sm.addVert(p3, n, 0, vLen)
	sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
}

func (sm *mtbfSubmesh) addTri(p0, p1, p2 mtbfVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := sm.addVert(p0, n, 0, 0)
	i1 := sm.addVert(p1, n, 1, 0)
	i2 := sm.addVert(p2, n, 0.5, 1)
	sm.indices = append(sm.indices, i0, i1, i2)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (sm *mtbfSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addOrientedBox(
		mtbfVec3{cx, cy, cz},
		mtbfVec3{1, 0, 0},
		mtbfVec3{0, 1, 0},
		mtbfVec3{0, 0, 1},
		sx, sy, sz,
	)
}

// addOrientedBox appends a box with orthonormal axes ax, ay, az and full extents sx, sy, sz.
func (sm *mtbfSubmesh) addOrientedBox(center, ax, ay, az mtbfVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx := ax.scale(sx * 0.5)
	hy := ay.scale(sy * 0.5)
	hz := az.scale(sz * 0.5)

	c000 := center.sub(hx).sub(hy).sub(hz)
	c100 := center.add(hx).sub(hy).sub(hz)
	c110 := center.add(hx).add(hy).sub(hz)
	c010 := center.sub(hx).add(hy).sub(hz)
	c001 := center.sub(hx).sub(hy).add(hz)
	c101 := center.add(hx).sub(hy).add(hz)
	c111 := center.add(hx).add(hy).add(hz)
	c011 := center.sub(hx).add(hy).add(hz)

	// +Z front
	sm.addQuad(c001, c101, c111, c011, 1.0)
	// -Z back
	sm.addQuad(c100, c000, c010, c110, 1.0)
	// +X right
	sm.addQuad(c101, c100, c110, c111, 1.0)
	// -X left
	sm.addQuad(c000, c001, c011, c010, 1.0)
	// +Y top
	sm.addQuad(c011, c111, c110, c010, 1.0)
	// -Y bottom
	sm.addQuad(c000, c100, c101, c001, 1.0)
}

// addBeamBetween builds a rectangular structural beam from a to b with cross-section (w, h).
func (sm *mtbfSubmesh) addBeamBetween(a, b mtbfVec3, w, h float64) {
	dir := b.sub(a)
	length := dir.length()
	if length < 1e-6 {
		return
	}
	az := dir.scale(1.0 / length)
	upRef := mtbfVec3{0, 1, 0}
	if math.Abs(az.dot(upRef)) > 0.95 {
		upRef = mtbfVec3{1, 0, 0}
	}
	ax := upRef.cross(az).norm()
	ay := az.cross(ax).norm()
	center := a.add(b).scale(0.5)
	sm.addOrientedBox(center, ax, ay, az, w, h, length)
}

// addCylinder appends a capped cylinder/frustum between a (radius rA) and b (radius rB).
func (sm *mtbfSubmesh) addCylinder(a, b mtbfVec3, rA, rB float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := b.sub(a)
	length := axis.length()
	if length < 1e-6 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	az := axis.scale(1.0 / length)
	ref := mtbfVec3{0, 1, 0}
	if math.Abs(az.dot(ref)) > 0.95 {
		ref = mtbfVec3{1, 0, 0}
	}
	ax := ref.cross(az).norm()
	ay := az.cross(ax).norm()

	slope := (rA - rB) / length
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := ax.scale(ca).add(ay.scale(sa))
		sideN := radial.add(az.scale(slope)).norm()
		pA := a.add(radial.scale(rA))
		pB := b.add(radial.scale(rB))
		sm.addVert(pA, sideN, u, 0)
		sm.addVert(pB, sideN, u, length)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.indices = append(sm.indices, i0, i2, i3, i0, i3, i1)
	}

	// Bottom cap at a (facing -az)
	if rA > 1e-6 {
		capN := az.scale(-1)
		cIdx := sm.addVert(a, capN, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := a.add(ax.scale(ca * rA)).add(ay.scale(sa * rA))
			sm.addVert(p, capN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	// Top cap at b (facing +az)
	if rB > 1e-6 {
		capN := az
		cIdx := sm.addVert(b, capN, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := b.add(ax.scale(ca * rB)).add(ay.scale(sa * rB))
			sm.addVert(p, capN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addTrapezoidPrism appends a trapezoidal ballast bed along Z from z0 to z1, bottom at y0, top at y1.
func (sm *mtbfSubmesh) addTrapezoidPrism(cx, y0, y1, z0, z1, botW, topW float64) {
	hb := botW * 0.5
	ht := topW * 0.5

	// 8 corners: front is z1 (+Z), back is z0 (-Z)
	blF := mtbfVec3{cx - hb, y0, z1}
	brF := mtbfVec3{cx + hb, y0, z1}
	trF := mtbfVec3{cx + ht, y1, z1}
	tlF := mtbfVec3{cx - ht, y1, z1}

	blB := mtbfVec3{cx - hb, y0, z0}
	brB := mtbfVec3{cx + hb, y0, z0}
	trB := mtbfVec3{cx + ht, y1, z0}
	tlB := mtbfVec3{cx - ht, y1, z0}

	// Top
	sm.addQuad(tlF, trF, trB, tlB, 0.5)
	// Bottom
	sm.addQuad(blB, brB, brF, blF, 0.5)
	// Front (+Z)
	sm.addQuad(blF, brF, trF, tlF, 0.5)
	// Back (-Z)
	sm.addQuad(brB, blB, tlB, trB, 0.5)
	// Right (+X slope)
	sm.addQuad(brF, brB, trB, trF, 0.5)
	// Left (-X slope)
	sm.addQuad(blB, blF, tlF, tlB, 0.5)
}

// addWedgePlate appends a triangular gusset plate in the YZ plane centered at x with thickness thick.
func (sm *mtbfSubmesh) addWedgePlateYZ(x, thick float64, p0, p1, p2 mtbfVec3) {
	hx := thick * 0.5
	// Ensure consistent orientation so +X face has outward normal (+1, 0, 0).
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	if e1.cross(e2).x < 0 {
		p1, p2 = p2, p1
	}
	r0 := mtbfVec3{x + hx, p0.y, p0.z}
	r1 := mtbfVec3{x + hx, p1.y, p1.z}
	r2 := mtbfVec3{x + hx, p2.y, p2.z}
	l0 := mtbfVec3{x - hx, p0.y, p0.z}
	l1 := mtbfVec3{x - hx, p1.y, p1.z}
	l2 := mtbfVec3{x - hx, p2.y, p2.z}

	sm.addTri(r0, r1, r2)
	sm.addTri(l0, l2, l1)
	sm.addQuad(r0, l0, l1, r1, 1.0)
	sm.addQuad(r1, l1, l2, r2, 1.0)
	sm.addQuad(r2, l2, l0, r0, 1.0)
}

type mtbfMaterials struct {
	railSteel    *mtbfSubmesh
	iron         *mtbfSubmesh
	chrome       *mtbfSubmesh
	wood         *mtbfSubmesh
	ballast      *mtbfSubmesh
	concrete     *mtbfSubmesh
	hazardRed    *mtbfSubmesh
	hazardWhite  *mtbfSubmesh
	hazardYellow *mtbfSubmesh
	hazardBlack  *mtbfSubmesh
	lampRed      *mtbfSubmesh
}

func mtbfNewMaterials() *mtbfMaterials {
	return &mtbfMaterials{
		railSteel:    &mtbfSubmesh{},
		iron:         &mtbfSubmesh{},
		chrome:       &mtbfSubmesh{},
		wood:         &mtbfSubmesh{},
		ballast:      &mtbfSubmesh{},
		concrete:     &mtbfSubmesh{},
		hazardRed:    &mtbfSubmesh{},
		hazardWhite:  &mtbfSubmesh{},
		hazardYellow: &mtbfSubmesh{},
		hazardBlack:  &mtbfSubmesh{},
		lampRed:      &mtbfSubmesh{},
	}
}

func (m *mtbfMaterials) all() []*mtbfSubmesh {
	return []*mtbfSubmesh{
		m.railSteel,
		m.iron,
		m.chrome,
		m.wood,
		m.ballast,
		m.concrete,
		m.hazardRed,
		m.hazardWhite,
		m.hazardYellow,
		m.hazardBlack,
		m.lampRed,
	}
}

// --- Scene construction ---

func mtbfBuildScene(cfg mtbfResolved) (*scenemodel.Built, mtbfReport, error) {
	rng := mtbfNewRNG(cfg.seed)
	mats := mtbfNewMaterials()

	// Build shared track bed (ballast, sleepers, twin steel I-rails).
	railTopY := mtbfBuildTrackBase(mats, cfg, rng)

	switch cfg.style {
	case "steel":
		mtbfBuildSteelBuffer(mats, cfg, railTopY, rng)
	case "hydraulic":
		mtbfBuildHydraulicBuffer(mats, cfg, railTopY, rng)
	case "timber":
		mtbfBuildTimberBuffer(mats, cfg, railTopY, rng)
	}

	// Ground geometry cleanly on y = 0.
	allMeshes := mats.all()
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	shiftY := float32(-minY)
	for _, sm := range allMeshes {
		for i := range sm.positions {
			sm.positions[i].Y += shiftY
		}
	}

	matDefs := mtbfMaterialDefs(mats)
	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sm.positions) == 0 || len(md.sm.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sm.positions,
				Normals:   md.sm.normals,
				UVs:       md.sm.uvs,
				Indices:   md.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("train_buffer")
	if err := root.AddChild(node); err != nil {
		return nil, mtbfReport{}, fmt.Errorf("gen mesh trainbuffer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"train_buffer": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "train_buffer",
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

	rep := mtbfReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Gauge:     cfg.gauge,
		Lamp:      cfg.lamp,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtbfCleanVec3(bMin),
		BoundsMax: mtbfCleanVec3(bMax),
	}
	return built, rep, nil
}

type mtbfMatDef struct {
	sm  *mtbfSubmesh
	mat scenemodel.Material
}

func mtbfMakeMat(name, hex string, rough, metal float32) scenemodel.Material {
	c := mtbfMustHexLinear(hex)
	return scenemodel.Material{
		Name:      name,
		BaseColor: math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0},
		Roughness: rough,
		Metallic:  metal,
	}
}

func mtbfMaterialDefs(m *mtbfMaterials) []mtbfMatDef {
	lampCol := mtbfMustHexLinear("#ff2418")
	lampMat := scenemodel.Material{
		Name:      "trainbuffer_lamp_red",
		BaseColor: math3d.Vec4{X: float32(lampCol[0]), Y: float32(lampCol[1]), Z: float32(lampCol[2]), W: 1.0},
		Emissive:  math3d.Vec3{X: 2.6, Y: 0.14, Z: 0.08},
		Roughness: 0.15,
		Metallic:  0.04,
	}

	return []mtbfMatDef{
		{m.railSteel, mtbfMakeMat("trainbuffer_rail_steel", "#5c4033", 0.58, 0.78)},
		{m.iron, mtbfMakeMat("trainbuffer_iron", "#2c3138", 0.46, 0.85)},
		{m.chrome, mtbfMakeMat("trainbuffer_chrome", "#cfd6de", 0.16, 0.96)},
		{m.wood, mtbfMakeMat("trainbuffer_wood", "#4a3321", 0.84, 0.0)},
		{m.ballast, mtbfMakeMat("trainbuffer_ballast", "#6e6a64", 0.94, 0.0)},
		{m.concrete, mtbfMakeMat("trainbuffer_concrete", "#9b9890", 0.86, 0.0)},
		{m.hazardRed, mtbfMakeMat("trainbuffer_hazard_red", "#c62822", 0.34, 0.10)},
		{m.hazardWhite, mtbfMakeMat("trainbuffer_hazard_white", "#eceae2", 0.36, 0.06)},
		{m.hazardYellow, mtbfMakeMat("trainbuffer_hazard_yellow", "#e8b416", 0.32, 0.12)},
		{m.hazardBlack, mtbfMakeMat("trainbuffer_hazard_black", "#1a1c1e", 0.62, 0.08)},
		{m.lampRed, lampMat},
	}
}

// --- Track bed, sleepers, tie plates, and twin I-profile rails ---

func mtbfBuildTrackBase(m *mtbfMaterials, cfg mtbfResolved, rng *mtbfRNG) float64 {
	halfD := cfg.depth * 0.5
	ballastH := 0.18
	if cfg.style == "hydraulic" {
		ballastH = 0.14
	}
	ballastBotW := cfg.width + 0.55
	ballastTopW := cfg.width + 0.08

	// Main trapezoidal gravel ballast bed.
	m.ballast.addTrapezoidPrism(0, 0, ballastH, -halfD, halfD, ballastBotW, ballastTopW)

	// Scattered deterministic ballast stones along both embankment shoulders.
	stoneCount := int(cfg.depth * 7.0)
	if stoneCount < 14 {
		stoneCount = 14
	}
	for i := 0; i < stoneCount; i++ {
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		sz := rng.rangeF(-halfD+0.12, halfD-0.12)
		sx := side * rng.rangeF(cfg.width*0.42, ballastBotW*0.48)
		rX := rng.rangeF(0.05, 0.11)
		rY := rng.rangeF(0.035, 0.075)
		rZ := rng.rangeF(0.05, 0.11)
		yaw := rng.rangeF(0, math.Pi)
		ca, sa := math.Cos(yaw), math.Sin(yaw)
		t := (math.Abs(sx) - ballastTopW*0.5) / math.Max(0.05, (ballastBotW-ballastTopW)*0.5)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		sy := ballastH*(1.0-t) + rY*0.35
		m.ballast.addOrientedBox(
			mtbfVec3{sx, sy, sz},
			mtbfVec3{ca, 0, sa},
			mtbfVec3{0, 1, 0},
			mtbfVec3{-sa, 0, ca},
			rX, rY, rZ,
		)
	}

	// Creosoted oak sleepers embedded slightly into top of ballast.
	sleeperH := 0.14
	sleeperD := 0.24
	sleeperY := ballastH + sleeperH*0.32 // partially sunken into ballast
	sleeperTopY := sleeperY + sleeperH*0.5

	sleeperStartZ := -halfD + 0.24
	sleeperEndZ := halfD - 0.24
	if cfg.style == "hydraulic" {
		// Concrete abutment occupies the rear section.
		sleeperStartZ = -halfD + cfg.depth*0.36
	}
	spanZ := sleeperEndZ - sleeperStartZ
	numSleepers := int(math.Round(spanZ/0.58)) + 1
	if numSleepers < 3 {
		numSleepers = 3
	}

	halfG := cfg.gauge * 0.5
	for i := 0; i < numSleepers; i++ {
		t := 0.0
		if numSleepers > 1 {
			t = float64(i) / float64(numSleepers-1)
		}
		z := sleeperStartZ + t*spanZ + rng.rangeF(-0.008, 0.008)
		yaw := rng.rangeF(-0.007, 0.007)
		ca, sa := math.Cos(yaw), math.Sin(yaw)
		wJitter := cfg.width + rng.rangeF(-0.025, 0.025)

		m.wood.addOrientedBox(
			mtbfVec3{rng.rangeF(-0.01, 0.01), sleeperY, z},
			mtbfVec3{ca, 0, sa},
			mtbfVec3{0, 1, 0},
			mtbfVec3{-sa, 0, ca},
			wJitter, sleeperH, sleeperD,
		)

		// Steel tie plates and rail clips on each rail seat.
		for _, rx := range []float64{-halfG, halfG} {
			m.iron.addBox(rx, sleeperTopY+0.01, z, 0.22, 0.02, 0.20)
			// Pair of rail spike / clip lugs flanking the rail foot.
			m.iron.addBox(rx-0.085, sleeperTopY+0.026, z-0.05, 0.032, 0.024, 0.032)
			m.iron.addBox(rx+0.085, sleeperTopY+0.026, z+0.05, 0.032, 0.024, 0.032)
		}
	}

	// Twin steel I-profile rails.
	railBaseY := sleeperTopY + 0.02
	railFootH := 0.028
	railWebH := 0.084
	railHeadH := 0.044
	railTopY := railBaseY + railFootH + railWebH + railHeadH

	railStartZ := -halfD + 0.08
	railEndZ := halfD - 0.02
	if cfg.style == "hydraulic" {
		railStartZ = -halfD + cfg.depth*0.30
	}
	railLen := railEndZ - railStartZ
	railMidZ := (railStartZ + railEndZ) * 0.5

	for _, rx := range []float64{-halfG, halfG} {
		// Foot flange
		m.railSteel.addBox(rx, railBaseY+railFootH*0.5, railMidZ, 0.135, railFootH, railLen)
		// Narrow web
		m.railSteel.addBox(rx, railBaseY+railFootH+railWebH*0.5, railMidZ, 0.026, railWebH, railLen)
		// Head body
		m.railSteel.addBox(rx, railBaseY+railFootH+railWebH+railHeadH*0.42, railMidZ, 0.072, railHeadH*0.84, railLen)
		// Bright polished running top surface of railhead
		m.chrome.addBox(rx, railTopY-0.005, railMidZ, 0.064, 0.010, railLen)

		// Fishplate joint plates near the front (+Z) end of the rails.
		jointZ := railEndZ - 0.32
		m.iron.addBox(rx-0.028, railBaseY+railFootH+railWebH*0.5, jointZ, 0.022, railWebH*0.78, 0.42)
		m.iron.addBox(rx+0.028, railBaseY+railFootH+railWebH*0.5, jointZ, 0.022, railWebH*0.78, 0.42)
		for _, bz := range []float64{-0.14, -0.045, 0.045, 0.14} {
			m.iron.addCylinder(
				mtbfVec3{rx - 0.048, railBaseY + railFootH + railWebH*0.5, jointZ + bz},
				mtbfVec3{rx + 0.048, railBaseY + railFootH + railWebH*0.5, jointZ + bz},
				0.014, 0.014, 6,
			)
		}
	}

	return railTopY
}

// --- Style 1: European Riveted Steel A-Frame Railway Buffer Stop ---

func mtbfBuildSteelBuffer(m *mtbfMaterials, cfg mtbfResolved, railTopY float64, rng *mtbfRNG) {
	halfG := cfg.gauge * 0.5
	halfD := cfg.depth * 0.5

	// Buffer beam sits at buffer height above rail top (~0.84 * height, typical ~1.05m above rail).
	beamY := railTopY + cfg.height*0.82
	beamZ := math.Min(halfD*0.18, 0.35)
	frontFootZ := math.Min(halfD-0.30, beamZ+cfg.depth*0.32)
	rearFootZ := math.Max(-halfD+0.26, beamZ-cfg.depth*0.42)

	// Build left and right A-frame riveted steel legs clamped onto each rail.
	for _, rx := range []float64{-halfG, halfG} {
		// Front and rear rail clamp shoes with heavy bolts.
		for _, fz := range []float64{frontFootZ, rearFootZ} {
			m.iron.addBox(rx, railTopY+0.025, fz, 0.21, 0.11, 0.36)
			// Clamp jaw cheeks gripping rail web
			m.iron.addBox(rx-0.095, railTopY-0.035, fz, 0.035, 0.12, 0.32)
			m.iron.addBox(rx+0.095, railTopY-0.035, fz, 0.035, 0.12, 0.32)
			// Horizontal clamp bolts
			for _, bz := range []float64{-0.10, 0.10} {
				m.iron.addCylinder(
					mtbfVec3{rx - 0.13, railTopY - 0.045, fz + bz},
					mtbfVec3{rx + 0.13, railTopY - 0.045, fz + bz},
					0.016, 0.016, 6,
				)
			}
		}

		// Front inclined steel rail-section leg (from frontFootZ up-back to beamZ).
		frontBot := mtbfVec3{rx, railTopY + 0.05, frontFootZ}
		apex := mtbfVec3{rx, beamY, beamZ}
		rearBot := mtbfVec3{rx, railTopY + 0.05, rearFootZ}

		// I-beam flanges + web approximated with layered steel beams for rich silhouette.
		m.railSteel.addBeamBetween(frontBot, apex, 0.11, 0.13)
		m.iron.addBeamBetween(
			frontBot.add(mtbfVec3{0, 0.03, 0}),
			apex.add(mtbfVec3{0, 0.03, 0}),
			0.135, 0.024,
		)

		// Rear inclined compression strut (from apex down-back to rearFootZ).
		m.railSteel.addBeamBetween(apex, rearBot, 0.11, 0.13)
		m.iron.addBeamBetween(
			apex.add(mtbfVec3{0, 0.03, 0}),
			rearBot.add(mtbfVec3{0, 0.03, 0}),
			0.135, 0.024,
		)

		// Mid-height horizontal tie bar connecting front leg and rear strut.
		midFront := frontBot.add(apex.sub(frontBot).scale(0.45))
		midRear := rearBot.add(apex.sub(rearBot).scale(0.45))
		m.iron.addBeamBetween(midFront, midRear, 0.08, 0.09)

		// Riveted triangular apex gusset plate on outer & inner cheeks.
		gP0 := apex.add(mtbfVec3{0, 0.08, 0})
		gP1 := apex.add(frontBot.sub(apex).scale(0.32))
		gP2 := apex.add(rearBot.sub(apex).scale(0.32))
		m.iron.addWedgePlateYZ(rx-0.068, 0.018, gP0, gP1, gP2)
		m.iron.addWedgePlateYZ(rx+0.068, 0.018, gP0, gP1, gP2)

		// Rivet domes on gusset plates.
		rivetPts := []mtbfVec3{
			gP0.add(gP1).add(gP2).scale(1.0 / 3.0),
			gP0.scale(0.55).add(gP1.scale(0.45)),
			gP0.scale(0.55).add(gP2.scale(0.45)),
			gP1.scale(0.55).add(gP2.scale(0.45)),
		}
		for _, rp := range rivetPts {
			m.iron.addCylinder(
				mtbfVec3{rx - 0.086, rp.y, rp.z},
				mtbfVec3{rx + 0.086, rp.y, rp.z},
				0.013, 0.013, 6,
			)
		}
	}

	// Diagonal X-bracing between left and right rear struts.
	lApex := mtbfVec3{-halfG, beamY - 0.08, beamZ - 0.06}
	rApex := mtbfVec3{halfG, beamY - 0.08, beamZ - 0.06}
	lRearMid := mtbfVec3{-halfG, railTopY + cfg.height*0.26, rearFootZ + (beamZ-rearFootZ)*0.25}
	rRearMid := mtbfVec3{halfG, railTopY + cfg.height*0.26, rearFootZ + (beamZ-rearFootZ)*0.25}
	m.iron.addBeamBetween(lApex, rRearMid, 0.055, 0.055)
	m.iron.addBeamBetween(rApex, lRearMid, 0.055, 0.055)
	// Horizontal rear spreader bar
	m.iron.addBeamBetween(lRearMid, rRearMid, 0.075, 0.075)

	// Heavy horizontal box-girder buffer cross-beam spanning beyond both rails.
	beamW := math.Max(cfg.gauge+0.78, cfg.width*0.92)
	beamH := math.Min(0.32, cfg.height*0.28)
	beamD := 0.24
	m.iron.addBox(0, beamY, beamZ, beamW, beamH, beamD)
	// Top and bottom steel lip flanges on the cross-beam.
	m.iron.addBox(0, beamY+beamH*0.5+0.015, beamZ, beamW+0.04, 0.03, beamD+0.04)
	m.iron.addBox(0, beamY-beamH*0.5-0.015, beamZ, beamW+0.04, 0.03, beamD+0.04)

	// Red-and-white striped enamel warning face on the front (+Z) of the cross-beam.
	numStripes := 9
	stripeW := (beamW - 0.08) / float64(numStripes)
	stripeZ := beamZ + beamD*0.5 + 0.012
	for i := 0; i < numStripes; i++ {
		sx := -beamW*0.5 + 0.04 + (float64(i)+0.5)*stripeW
		target := m.hazardRed
		if i%2 == 1 {
			target = m.hazardWhite
		}
		target.addBox(sx, beamY, stripeZ, stripeW-0.002, beamH-0.03, 0.022)
	}

	// Twin circular spring-loaded European steel buffer plates.
	bufSpan := math.Min(halfG*1.12, beamW*0.38)
	bufFaceZ := beamZ + beamD*0.5 + 0.44
	plateR := math.Min(0.21, cfg.height*0.17)
	for _, bx := range []float64{-bufSpan, bufSpan} {
		// Square bolted mounting baseplate
		m.iron.addBox(bx, beamY, beamZ+beamD*0.5+0.026, plateR*1.45, plateR*1.35, 0.042)
		for _, ox := range []float64{-1, 1} {
			for _, oy := range []float64{-1, 1} {
				m.iron.addCylinder(
					mtbfVec3{bx + ox*plateR*0.54, beamY + oy*plateR*0.48, beamZ + beamD*0.5 + 0.02},
					mtbfVec3{bx + ox*plateR*0.54, beamY + oy*plateR*0.48, beamZ + beamD*0.5 + 0.068},
					0.018, 0.018, 6,
				)
			}
		}

		// Outer tapered steel buffer housing sleeve
		m.railSteel.addCylinder(
			mtbfVec3{bx, beamY, beamZ + beamD*0.5 + 0.045},
			mtbfVec3{bx, beamY, beamZ + beamD*0.5 + 0.24},
			plateR*0.58, plateR*0.46, 16,
		)
		// Inner telescoping chrome plunger shaft
		m.chrome.addCylinder(
			mtbfVec3{bx, beamY, beamZ + beamD*0.5 + 0.22},
			mtbfVec3{bx, beamY, bufFaceZ - 0.055},
			plateR*0.36, plateR*0.36, 14,
		)
		// Stacked spring coil collar rings around the plunger
		for k := 0; k < 4; k++ {
			rz := beamZ + beamD*0.5 + 0.245 + float64(k)*0.034
			m.iron.addCylinder(
				mtbfVec3{bx, beamY, rz},
				mtbfVec3{bx, beamY, rz + 0.016},
				plateR*0.45, plateR*0.45, 14,
			)
		}
		// Circular steel buffer head plate with slightly convex front face
		m.iron.addCylinder(
			mtbfVec3{bx, beamY, bufFaceZ - 0.055},
			mtbfVec3{bx, beamY, bufFaceZ - 0.015},
			plateR, plateR*0.98, 20,
		)
		m.railSteel.addCylinder(
			mtbfVec3{bx, beamY, bufFaceZ - 0.015},
			mtbfVec3{bx, beamY, bufFaceZ + 0.008},
			plateR*0.92, plateR*0.72, 20,
		)
	}

	// End-of-track red marker lamp and European stop target board on top mast.
	if cfg.lamp {
		mastBaseY := beamY + beamH*0.5 + 0.03
		mastH := math.Max(0.42, cfg.height*0.36)
		mastTopY := mastBaseY + mastH
		m.iron.addCylinder(
			mtbfVec3{0, mastBaseY, beamZ},
			mtbfVec3{0, mastTopY, beamZ},
			0.028, 0.024, 10,
		)

		// Sh 0 white/black/red square stop signboard below the lantern.
		signY := mastBaseY + mastH*0.46
		m.hazardBlack.addBox(0, signY, beamZ+0.026, 0.34, 0.34, 0.022)
		m.hazardWhite.addBox(0, signY, beamZ+0.036, 0.28, 0.28, 0.016)
		m.hazardRed.addBox(0, signY, beamZ+0.044, 0.26, 0.085, 0.014)

		// Hooded iron lantern housing at top of mast.
		lampY := mastTopY + 0.08
		m.iron.addBox(0, lampY, beamZ, 0.16, 0.18, 0.15)
		// Lantern chimney cap
		m.iron.addCylinder(
			mtbfVec3{0, lampY + 0.09, beamZ},
			mtbfVec3{0, lampY + 0.15, beamZ},
			0.065, 0.045, 10,
		)
		// Visor hood over front lens
		m.iron.addBox(0, lampY+0.072, beamZ+0.10, 0.15, 0.018, 0.08)
		// Glowing emissive red marker lens facing incoming train (+Z)
		m.lampRed.addCylinder(
			mtbfVec3{0, lampY, beamZ + 0.07},
			mtbfVec3{0, lampY, beamZ + 0.092},
			0.056, 0.052, 16,
		)
		// Small rear glowing lens
		m.lampRed.addCylinder(
			mtbfVec3{0, lampY, beamZ - 0.07},
			mtbfVec3{0, lampY, beamZ - 0.086},
			0.034, 0.032, 12,
		)
	}

	// Deterministic subtle ballast bolt/plate debris near base.
	_ = rng.float64()
}

// --- Style 2: Heavy Passenger Terminal Concrete-and-Steel Hydraulic Buffer Stop ---

func mtbfBuildHydraulicBuffer(m *mtbfMaterials, cfg mtbfResolved, railTopY float64, rng *mtbfRNG) {
	halfG := cfg.gauge * 0.5
	halfD := cfg.depth * 0.5

	// Massive reinforced concrete terminal abutment block at the rear (-Z).
	abutD := math.Max(0.95, cfg.depth*0.34)
	abutW := math.Max(cfg.width*0.98, cfg.gauge+0.88)
	abutH := cfg.height * 0.96
	abutZ := -halfD + abutD*0.5 + 0.06
	abutFrontZ := abutZ + abutD*0.5
	baseY := 0.12

	// Lower foundation plinth
	m.concrete.addBox(0, baseY+0.14, abutZ+0.10, abutW+0.16, 0.28, abutD+0.26)
	// Main concrete body block
	m.concrete.addBox(0, baseY+0.28+abutH*0.44, abutZ, abutW, abutH*0.88, abutD)
	// Chamfered concrete cap slab
	capY := baseY + 0.28 + abutH*0.88
	m.concrete.addBox(0, capY+0.045, abutZ, abutW-0.08, 0.09, abutD-0.08)

	// Heavy steel anchor soleplate bolted to the front face of the concrete abutment.
	beamY := railTopY + cfg.height*0.66
	m.iron.addBox(0, beamY, abutFrontZ+0.035, abutW*0.90, cfg.height*0.52, 0.07)
	// Corner anchor bolts on the soleplate.
	for _, ox := range []float64{-0.41, -0.18, 0.18, 0.41} {
		for _, oy := range []float64{-0.21, 0.21} {
			m.iron.addCylinder(
				mtbfVec3{abutW * ox, beamY + cfg.height*oy, abutFrontZ + 0.05},
				mtbfVec3{abutW * ox, beamY + cfg.height*oy, abutFrontZ + 0.10},
				0.024, 0.024, 6,
			)
		}
	}

	// Twin massive telescoping hydraulic shock-absorber cylinders.
	cylSpan := math.Min(halfG*1.04, abutW*0.36)
	cylLen := math.Max(0.68, cfg.depth*0.26)
	pistonExt := math.Max(0.46, cfg.depth*0.18)
	cylR := math.Min(0.16, cfg.height*0.13)
	pistonR := cylR * 0.62

	cylStartZ := abutFrontZ + 0.06
	cylEndZ := cylStartZ + cylLen
	bumperZ := cylEndZ + pistonExt

	for _, cx := range []float64{-cylSpan, cylSpan} {
		// Lower cradle saddle supporting the cylinder on the track bed
		m.iron.addBox(cx, (railTopY+beamY-cylR)*0.5, cylStartZ+cylLen*0.5, cylR*1.6, math.Max(0.18, beamY-cylR-railTopY+0.06), cylLen*0.72)

		// Outer heavy hydraulic steel barrel
		m.iron.addCylinder(
			mtbfVec3{cx, beamY, cylStartZ},
			mtbfVec3{cx, beamY, cylEndZ},
			cylR, cylR, 20,
		)
		// Rear & front bolted gland flanges
		m.railSteel.addCylinder(
			mtbfVec3{cx, beamY, cylStartZ},
			mtbfVec3{cx, beamY, cylStartZ + 0.07},
			cylR*1.26, cylR*1.26, 18,
		)
		m.railSteel.addCylinder(
			mtbfVec3{cx, beamY, cylEndZ - 0.06},
			mtbfVec3{cx, beamY, cylEndZ + 0.02},
			cylR*1.22, cylR*1.18, 18,
		)
		// Cooling / reinforcing collar rings along barrel
		for k := 1; k <= 3; k++ {
			rz := cylStartZ + cylLen*float64(k)/4.0
			m.iron.addCylinder(
				mtbfVec3{cx, beamY, rz - 0.018},
				mtbfVec3{cx, beamY, rz + 0.018},
				cylR*1.14, cylR*1.14, 18,
			)
		}

		// Telescoping mirror-finish chrome piston ram
		m.chrome.addCylinder(
			mtbfVec3{cx, beamY, cylEndZ},
			mtbfVec3{cx, beamY, bumperZ - 0.04},
			pistonR, pistonR, 20,
		)
		// Wiper seal ring at cylinder mouth
		m.hazardBlack.addCylinder(
			mtbfVec3{cx, beamY, cylEndZ + 0.01},
			mtbfVec3{cx, beamY, cylEndZ + 0.055},
			pistonR*1.24, pistonR*1.16, 16,
		)
	}

	// Cross-over hydraulic equalizer pipe & accumulator manifold between the two cylinders.
	pipeY := beamY + cylR*1.08
	pipeZ := cylStartZ + cylLen*0.38
	m.chrome.addCylinder(
		mtbfVec3{-cylSpan, pipeY, pipeZ},
		mtbfVec3{cylSpan, pipeY, pipeZ},
		0.026, 0.026, 10,
	)
	// Central hydraulic pressure reservoir dome
	m.iron.addCylinder(
		mtbfVec3{0, pipeY - 0.04, pipeZ},
		mtbfVec3{0, pipeY + 0.22, pipeZ},
		0.085, 0.085, 14,
	)
	m.hazardRed.addCylinder(
		mtbfVec3{0, pipeY + 0.22, pipeZ},
		mtbfVec3{0, pipeY + 0.25, pipeZ},
		0.052, 0.052, 12,
	)

	// Heavy steel impact cross-beam with hazard yellow/black stripes and rubber buffer pads.
	faceW := math.Max(cfg.gauge+0.84, cfg.width*0.92)
	faceH := math.Min(0.42, cfg.height*0.36)
	faceD := 0.20
	m.iron.addBox(0, beamY, bumperZ+faceD*0.5, faceW, faceH, faceD)

	// Alternating yellow & black hazard stripes across the front face.
	numStripes := 10
	stripeW := (faceW - 0.06) / float64(numStripes)
	frontFaceZ := bumperZ + faceD + 0.012
	for i := 0; i < numStripes; i++ {
		sx := -faceW*0.5 + 0.03 + (float64(i)+0.5)*stripeW
		target := m.hazardYellow
		if i%2 == 1 {
			target = m.hazardBlack
		}
		target.addBox(sx, beamY, frontFaceZ, stripeW-0.002, faceH-0.03, 0.022)
	}

	// Twin heavy rectangular rubber impact buffer pads over the piston axes.
	for _, cx := range []float64{-cylSpan, cylSpan} {
		m.hazardBlack.addBox(cx, beamY, frontFaceZ+0.055, 0.34, faceH*0.86, 0.09)
		m.iron.addBox(cx, beamY, frontFaceZ+0.014, 0.38, faceH*0.92, 0.024)
	}

	// Lower rail-clamped sliding friction shoes under the front impact beam.
	for _, rx := range []float64{-halfG, halfG} {
		m.iron.addBox(rx, railTopY+0.03, bumperZ+faceD*0.5, 0.22, 0.10, 0.38)
		m.iron.addBeamBetween(
			mtbfVec3{rx, railTopY + 0.06, bumperZ + faceD*0.5},
			mtbfVec3{rx, beamY - faceH*0.42, bumperZ + faceD*0.5},
			0.09, 0.12,
		)
	}

	// Red stop sign & glowing terminal signal lamp mounted on the concrete abutment.
	if cfg.lamp {
		mastBaseY := capY + 0.08
		mastH := math.Max(0.55, cfg.height*0.48)
		mastTopY := mastBaseY + mastH
		mastZ := abutFrontZ - 0.16

		m.iron.addCylinder(
			mtbfVec3{0, mastBaseY, mastZ},
			mtbfVec3{0, mastTopY, mastZ},
			0.036, 0.032, 12,
		)
		// Red stop signboard with white border & bar.
		signY := mastBaseY + mastH*0.48
		m.hazardWhite.addBox(0, signY, mastZ+0.035, 0.44, 0.32, 0.022)
		m.hazardRed.addBox(0, signY, mastZ+0.048, 0.38, 0.26, 0.018)
		m.hazardWhite.addBox(0, signY, mastZ+0.058, 0.28, 0.068, 0.014)

		// Dual-lens hooded red terminal signal lamp at top of mast.
		lampY := mastTopY + 0.09
		m.iron.addBox(0, lampY, mastZ, 0.30, 0.17, 0.15)
		for _, lx := range []float64{-0.075, 0.075} {
			m.iron.addCylinder(
				mtbfVec3{lx, lampY, mastZ + 0.07},
				mtbfVec3{lx, lampY, mastZ + 0.125},
				0.058, 0.058, 14,
			)
			m.lampRed.addCylinder(
				mtbfVec3{lx, lampY, mastZ + 0.072},
				mtbfVec3{lx, lampY, mastZ + 0.098},
				0.048, 0.044, 14,
			)
		}
	}

	_ = rng.float64()
}

// --- Style 3: Rustic Wooden Timber & Gravel-Ballast Rail Bump-Post ---

func mtbfBuildTimberBuffer(m *mtbfMaterials, cfg mtbfResolved, railTopY float64, rng *mtbfRNG) {
	halfG := cfg.gauge * 0.5
	halfD := cfg.depth * 0.5

	// Rear heaped gravel ballast mound piled behind the timber bulkhead to absorb impact.
	moundZ0 := -halfD + 0.05
	moundZ1 := -halfD + cfg.depth*0.44
	moundH := math.Min(cfg.height*0.62, 0.78)
	m.ballast.addTrapezoidPrism(0, 0.14, 0.14+moundH, moundZ0, moundZ1, cfg.width+0.36, cfg.width*0.58)

	// Extra boulders/gravel chunks embedded in the impact mound.
	for i := 0; i < 12; i++ {
		bx := rng.rangeF(-cfg.width*0.44, cfg.width*0.44)
		bz := rng.rangeF(moundZ0+0.12, moundZ1-0.06)
		by := 0.14 + moundH*rng.rangeF(0.45, 0.96)
		m.ballast.addBox(bx, by, bz, rng.rangeF(0.08, 0.16), rng.rangeF(0.06, 0.12), rng.rangeF(0.08, 0.16))
	}

	// Main timber structure positioned just in front of the gravel mound.
	postZ := moundZ1 + 0.14
	beamY := railTopY + cfg.height*0.76
	postTopY := beamY + 0.24
	postSpan := halfG + 0.18

	// Four heavy vertical creosoted oak posts (two outer, two inner near rails).
	postXs := []float64{-postSpan, -halfG * 0.42, halfG * 0.42, postSpan}
	for _, px := range postXs {
		pThick := 0.20
		if math.Abs(px) < halfG {
			pThick = 0.17
		}
		hJitter := rng.rangeF(-0.015, 0.015)
		pH := (postTopY + hJitter) - 0.10
		m.wood.addBox(px, 0.10+pH*0.5, postZ, pThick, pH, pThick)
		// Forged iron cap strap over each post top
		m.iron.addBox(px, postTopY+hJitter+0.01, postZ, pThick+0.016, 0.022, pThick+0.016)
	}

	// Stacked horizontal timber cribbing planks retaining the gravel mound behind the posts.
	plankW := postSpan*2.0 + 0.30
	numPlanks := 4
	plankH := (moundH + 0.06) / float64(numPlanks)
	for i := 0; i < numPlanks; i++ {
		py := 0.18 + (float64(i)+0.5)*plankH
		m.wood.addBox(0, py, postZ-0.14, plankW, plankH-0.014, 0.10)
	}

	// Angled rear timber raker braces anchoring the posts back into the ballast bed.
	rearAnchorZ := moundZ0 + 0.22
	for _, px := range []float64{-postSpan, postSpan} {
		topPt := mtbfVec3{px, beamY - 0.04, postZ - 0.08}
		botPt := mtbfVec3{px, 0.16, rearAnchorZ}
		m.wood.addBeamBetween(topPt, botPt, 0.16, 0.16)

		// Front inclined timber knee-brace down to rail/sleeper level.
		frontPt := mtbfVec3{px, railTopY + 0.02, math.Min(halfD-0.25, postZ+0.78)}
		m.wood.addBeamBetween(mtbfVec3{px, beamY - 0.08, postZ + 0.08}, frontPt, 0.14, 0.14)

		// Wrought-iron strap brackets & through-bolts at brace joints.
		m.iron.addBox(px, beamY-0.06, postZ, 0.24, 0.22, 0.24)
		m.iron.addCylinder(
			mtbfVec3{px - 0.145, beamY - 0.06, postZ},
			mtbfVec3{px + 0.145, beamY - 0.06, postZ},
			0.018, 0.018, 6,
		)
	}

	// Timber X-bracing across the front face below the main bumper beam.
	m.wood.addBeamBetween(
		mtbfVec3{-postSpan + 0.06, railTopY + 0.08, postZ + 0.11},
		mtbfVec3{postSpan - 0.06, beamY - 0.14, postZ + 0.11},
		0.10, 0.06,
	)
	m.wood.addBeamBetween(
		mtbfVec3{postSpan - 0.06, railTopY + 0.08, postZ + 0.11},
		mtbfVec3{-postSpan + 0.06, beamY - 0.14, postZ + 0.11},
		0.10, 0.06,
	)

	// Massive horizontal hardwood bumper beam facing incoming train (+Z).
	beamW := math.Max(cfg.gauge+0.86, cfg.width*0.95)
	beamH := math.Min(0.34, cfg.height*0.28)
	beamD := 0.28
	beamFrontZ := postZ + 0.12 + beamD*0.5
	m.wood.addBox(0, beamY, beamFrontZ, beamW, beamH, beamD)

	// Forged iron reinforcing end-bands & bolt plates wrapping the main bumper beam.
	for _, bx := range []float64{-beamW*0.5 + 0.09, -halfG, halfG, beamW*0.5 - 0.09} {
		m.iron.addBox(bx, beamY, beamFrontZ, 0.075, beamH+0.024, beamD+0.024)
		// Heavy dome-head carriage bolts on front face
		for _, oy := range []float64{-0.08, 0.08} {
			m.iron.addCylinder(
				mtbfVec3{bx, beamY + oy, beamFrontZ + beamD*0.5},
				mtbfVec3{bx, beamY + oy, beamFrontZ + beamD*0.5 + 0.036},
				0.020, 0.016, 8,
			)
		}
	}

	// Painted red-and-white warning plank stripes in the center of the wooden bumper beam.
	stripeSpan := halfG * 1.45
	numStripes := 5
	sw := stripeSpan / float64(numStripes)
	for i := 0; i < numStripes; i++ {
		sx := -stripeSpan*0.5 + (float64(i)+0.5)*sw
		target := m.hazardRed
		if i%2 == 1 {
			target = m.hazardWhite
		}
		target.addBox(sx, beamY, beamFrontZ+beamD*0.5+0.012, sw-0.004, beamH*0.72, 0.018)
	}

	// Bent-up iron rail end-stops bolted onto each rail just ahead of the timber posts.
	for _, rx := range []float64{-halfG, halfG} {
		m.iron.addBox(rx, railTopY+0.06, postZ+0.26, 0.16, 0.14, 0.24)
	}

	// Rustic iron lantern post with glowing red kerosene/electric marker lamp.
	if cfg.lamp {
		lampX := 0.0
		lampPostBaseY := beamY + beamH*0.5
		lampPostTopY := lampPostBaseY + math.Max(0.36, cfg.height*0.32)
		m.iron.addBox(lampX, (lampPostBaseY+lampPostTopY)*0.5, postZ+0.06, 0.055, lampPostTopY-lampPostBaseY, 0.055)

		// Lantern base & domed top cap
		ly := lampPostTopY + 0.09
		m.iron.addCylinder(
			mtbfVec3{lampX, lampPostTopY, postZ + 0.06},
			mtbfVec3{lampX, lampPostTopY + 0.035, postZ + 0.06},
			0.085, 0.075, 12,
		)
		m.iron.addCylinder(
			mtbfVec3{lampX, ly + 0.065, postZ + 0.06},
			mtbfVec3{lampX, ly + 0.135, postZ + 0.06},
			0.092, 0.036, 12,
		)
		// Glowing red cylindrical glass globe
		m.lampRed.addCylinder(
			mtbfVec3{lampX, lampPostTopY + 0.035, postZ + 0.06},
			mtbfVec3{lampX, ly + 0.065, postZ + 0.06},
			0.058, 0.058, 16,
		)
		// Four vertical iron cage bars protecting the lantern globe
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			gx := lampX + math.Cos(ang)*0.072
			gz := postZ + 0.06 + math.Sin(ang)*0.072
			m.iron.addCylinder(
				mtbfVec3{gx, lampPostTopY + 0.03, gz},
				mtbfVec3{gx, ly + 0.07, gz},
				0.008, 0.008, 6,
			)
		}
	}
}

// --- Export, RNG, and utility helpers ---

func mtbfWriteGLB(outPath string, cfg mtbfResolved) (mtbfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtbfReport{}, errors.New("gen mesh trainbuffer: output path is required")
	}

	built, rep, err := mtbfBuildScene(cfg)
	if err != nil {
		return mtbfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtbfReport{}, fmt.Errorf("gen mesh trainbuffer: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtbfReport{}, fmt.Errorf("gen mesh trainbuffer: mkdir: %w", err)
	}
	if err := mtbfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtbfReport{}, fmt.Errorf("gen mesh trainbuffer: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}

type mtbfRNG struct {
	state uint64
}

func mtbfNewRNG(seed int64) *mtbfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mtbfRNG{state: s}
}

func (r *mtbfRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtbfRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mtbfRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mtbfIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtbfCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtbfCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtbfCleanZero(v[0]), mtbfCleanZero(v[1]), mtbfCleanZero(v[2])}
}

func mtbfMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mtbfSRGBToLinear(float64(r) / 255.0),
		mtbfSRGBToLinear(float64(g) / 255.0),
		mtbfSRGBToLinear(float64(b) / 255.0),
	}
}

func mtbfSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtbfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtrainbuffer-*.tmp")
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
