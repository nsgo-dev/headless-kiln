package authormeshcatapult

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mcrvDefaultPreset   = "booth"
	mcrvDefaultWidth    = 3.2
	mcrvDefaultDepth    = 2.2
	mcrvDefaultHeight   = 3.4
	mcrvDefaultBulbs    = 16
	mcrvDefaultStripes  = 8
	mcrvDefaultBays     = 3
	mcrvDefaultSegments = 16
	mcrvDefaultSeed     = int64(1)

	mcrvDefaultStripeA = "#d62828"
	mcrvDefaultStripeB = "#f7f1e1"
	mcrvDefaultWood    = "#6d4528"
	mcrvDefaultGold    = "#d4a238"
	mcrvDefaultLight   = "#ffcf60"

	mcrvMinBulbs    = 0
	mcrvMaxBulbs    = 64
	mcrvMinStripes  = 2
	mcrvMaxStripes  = 32
	mcrvMinBays     = 1
	mcrvMaxBays     = 8
	mcrvMinSegments = 6
	mcrvMaxSegments = 48
)

// MeshCarnivalOptions configures BuildMeshCarnival and WriteMeshCarnivalGLB.
type MeshCarnivalOptions struct {
	Preset   string  `json:"preset,omitempty"`
	Width    float64 `json:"width,omitempty"`
	Depth    float64 `json:"depth,omitempty"`
	Height   float64 `json:"height,omitempty"`
	Bulbs    int     `json:"bulbs"`
	Stripes  int     `json:"stripes"`
	Bays     int     `json:"bays"`
	Segments int     `json:"segments"`
	Seed     int64   `json:"seed"`
	StripeA  string  `json:"stripeA,omitempty"`
	StripeB  string  `json:"stripeB,omitempty"`
	Wood     string  `json:"wood,omitempty"`
	Gold     string  `json:"gold,omitempty"`
	Light    string  `json:"light,omitempty"`
}

// DefaultMeshCarnivalOptions returns the default procedural carnival prop options.
func DefaultMeshCarnivalOptions() MeshCarnivalOptions {
	return MeshCarnivalOptions{
		Preset:   mcrvDefaultPreset,
		Width:    mcrvDefaultWidth,
		Depth:    mcrvDefaultDepth,
		Height:   mcrvDefaultHeight,
		Bulbs:    mcrvDefaultBulbs,
		Stripes:  mcrvDefaultStripes,
		Bays:     mcrvDefaultBays,
		Segments: mcrvDefaultSegments,
		Seed:     mcrvDefaultSeed,
		StripeA:  mcrvDefaultStripeA,
		StripeB:  mcrvDefaultStripeB,
		Wood:     mcrvDefaultWood,
		Gold:     mcrvDefaultGold,
		Light:    mcrvDefaultLight,
	}
}

// MeshCarnivalReport summarizes a BuildMeshCarnival or WriteMeshCarnivalGLB run.
type MeshCarnivalReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Bulbs     int        `json:"bulbs"`
	Stripes   int        `json:"stripes"`
	Bays      int        `json:"bays"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrvNormalizedOpts struct {
	preset   string
	width    float64
	depth    float64
	height   float64
	bulbs    int
	stripes  int
	bays     int
	segments int
	seed     int64
	stripeA  [3]float64
	stripeB  [3]float64
	wood     [3]float64
	gold     [3]float64
	light    [3]float64
}

func mcrvNormalizeOptions(opts MeshCarnivalOptions) (mcrvNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcrvDefaultPreset
	}
	switch preset {
	case "booth", "ticket", "striker", "funhouse", "midway":
	default:
		return mcrvNormalizedOpts{}, fmt.Errorf("gen mesh carnival: unsupported preset %q (want booth, ticket, striker, funhouse, or midway)", opts.Preset)
	}

	if !mcrvIsFinite(opts.Width) || opts.Width <= 0 {
		return mcrvNormalizedOpts{}, fmt.Errorf("gen mesh carnival: width must be finite and > 0, got %v", opts.Width)
	}
	if !mcrvIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mcrvNormalizedOpts{}, fmt.Errorf("gen mesh carnival: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mcrvIsFinite(opts.Height) || opts.Height <= 0 {
		return mcrvNormalizedOpts{}, fmt.Errorf("gen mesh carnival: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Bulbs < mcrvMinBulbs || opts.Bulbs > mcrvMaxBulbs {
		return mcrvNormalizedOpts{}, fmt.Errorf("gen mesh carnival: bulbs must be in [%d, %d], got %d", mcrvMinBulbs, mcrvMaxBulbs, opts.Bulbs)
	}
	if opts.Stripes < mcrvMinStripes || opts.Stripes > mcrvMaxStripes {
		return mcrvNormalizedOpts{}, fmt.Errorf("gen mesh carnival: stripes must be in [%d, %d], got %d", mcrvMinStripes, mcrvMaxStripes, opts.Stripes)
	}
	if opts.Bays < mcrvMinBays || opts.Bays > mcrvMaxBays {
		return mcrvNormalizedOpts{}, fmt.Errorf("gen mesh carnival: bays must be in [%d, %d], got %d", mcrvMinBays, mcrvMaxBays, opts.Bays)
	}
	if opts.Segments < mcrvMinSegments || opts.Segments > mcrvMaxSegments {
		return mcrvNormalizedOpts{}, fmt.Errorf("gen mesh carnival: segments must be in [%d, %d], got %d", mcrvMinSegments, mcrvMaxSegments, opts.Segments)
	}

	parseColor := func(field, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mcrvParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", field, err)
		}
		return c, nil
	}

	stripeA, err := parseColor("stripe-a", opts.StripeA, mcrvDefaultStripeA)
	if err != nil {
		return mcrvNormalizedOpts{}, err
	}
	stripeB, err := parseColor("stripe-b", opts.StripeB, mcrvDefaultStripeB)
	if err != nil {
		return mcrvNormalizedOpts{}, err
	}
	wood, err := parseColor("wood", opts.Wood, mcrvDefaultWood)
	if err != nil {
		return mcrvNormalizedOpts{}, err
	}
	gold, err := parseColor("gold", opts.Gold, mcrvDefaultGold)
	if err != nil {
		return mcrvNormalizedOpts{}, err
	}
	light, err := parseColor("light", opts.Light, mcrvDefaultLight)
	if err != nil {
		return mcrvNormalizedOpts{}, err
	}

	return mcrvNormalizedOpts{
		preset:   preset,
		width:    opts.Width,
		depth:    opts.Depth,
		height:   opts.Height,
		bulbs:    opts.Bulbs,
		stripes:  opts.Stripes,
		bays:     opts.Bays,
		segments: opts.Segments,
		seed:     opts.Seed,
		stripeA:  stripeA,
		stripeB:  stripeB,
		wood:     wood,
		gold:     gold,
		light:    light,
	}, nil
}

type mcrvBuckets struct {
	wood    *mcrvSubmesh
	stripeA *mcrvSubmesh
	stripeB *mcrvSubmesh
	gold    *mcrvSubmesh
	light   *mcrvSubmesh
	glass   *mcrvSubmesh
}

// BuildMeshCarnival constructs a deterministic procedural carnival attraction or midway prop model.
func BuildMeshCarnival(opts MeshCarnivalOptions) (*scenemodel.Built, MeshCarnivalReport, error) {
	cfg, err := mcrvNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCarnivalReport{}, err
	}

	b := &mcrvBuckets{
		wood:    &mcrvSubmesh{},
		stripeA: &mcrvSubmesh{},
		stripeB: &mcrvSubmesh{},
		gold:    &mcrvSubmesh{},
		light:   &mcrvSubmesh{},
		glass:   &mcrvSubmesh{},
	}
	rng := mcrvNewRNG(cfg.seed)

	switch cfg.preset {
	case "booth":
		mcrvBuildBooth(cfg, rng, b)
	case "ticket":
		mcrvBuildTicket(cfg, rng, b)
	case "striker":
		mcrvBuildStriker(cfg, rng, b)
	case "funhouse":
		mcrvBuildFunhouse(cfg, rng, b)
	case "midway":
		mcrvBuildMidway(cfg, rng, b)
	}

	type slot struct {
		mesh *mcrvSubmesh
		mat  scenemodel.Material
	}
	slots := []slot{
		{
			mesh: b.wood,
			mat: scenemodel.Material{
				Name: "carnival_wood",
				BaseColor: math3d.Vec4{
					X: float32(cfg.wood[0]),
					Y: float32(cfg.wood[1]),
					Z: float32(cfg.wood[2]),
					W: 1.0,
				},
				Roughness: 0.68,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.stripeA,
			mat: scenemodel.Material{
				Name: "carnival_stripe_a",
				BaseColor: math3d.Vec4{
					X: float32(cfg.stripeA[0]),
					Y: float32(cfg.stripeA[1]),
					Z: float32(cfg.stripeA[2]),
					W: 1.0,
				},
				Roughness: 0.80,
				Metallic:  0.02,
			},
		},
		{
			mesh: b.stripeB,
			mat: scenemodel.Material{
				Name: "carnival_stripe_b",
				BaseColor: math3d.Vec4{
					X: float32(cfg.stripeB[0]),
					Y: float32(cfg.stripeB[1]),
					Z: float32(cfg.stripeB[2]),
					W: 1.0,
				},
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			mesh: b.gold,
			mat: scenemodel.Material{
				Name:        "carnival_gold",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.gold[0]),
					Y: float32(cfg.gold[1]),
					Z: float32(cfg.gold[2]),
					W: 1.0,
				},
				Roughness: 0.26,
				Metallic:  0.88,
			},
		},
		{
			mesh: b.light,
			mat: scenemodel.Material{
				Name: "carnival_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.light[0]),
					Y: float32(cfg.light[1]),
					Z: float32(cfg.light[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.light[0] * 1.65),
					Y: float32(cfg.light[1] * 1.65),
					Z: float32(cfg.light[2] * 1.65),
				},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
		{
			mesh: b.glass,
			mat: scenemodel.Material{
				Name:      "carnival_glass",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.18, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.18,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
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
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("carnival")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCarnivalReport{}, fmt.Errorf("gen mesh carnival: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"carnival": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "carnival",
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

	rep := MeshCarnivalReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Bulbs:     cfg.bulbs,
		Stripes:   cfg.stripes,
		Bays:      cfg.bays,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcrvCleanVec3(bMin),
		BoundsMax: mcrvCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCarnivalGLB generates a procedural carnival prop and writes it atomically to outPath.
func WriteMeshCarnivalGLB(outPath string, opts MeshCarnivalOptions) (MeshCarnivalReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCarnivalReport{}, errors.New("gen mesh carnival: output path is required")
	}

	built, rep, err := BuildMeshCarnival(opts)
	if err != nil {
		return MeshCarnivalReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCarnivalReport{}, fmt.Errorf("gen mesh carnival: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCarnivalReport{}, fmt.Errorf("gen mesh carnival: mkdir: %w", err)
	}
	if err := mcrvWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCarnivalReport{}, fmt.Errorf("gen mesh carnival: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mcrvSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mcrvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrvSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrvNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrvSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcrvSubmesh) AddQuad(a, b, c, d mcrvVec3, u0, v0, u1, v1 float64) {
	n := mcrvUnit(mcrvCross(mcrvSub(b, a), mcrvSub(c, a)))
	va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

func (m *mcrvSubmesh) AddFlatTri(a, b, c mcrvVec3, au, av, bu, bv, cu, cv float64) {
	n := mcrvUnit(mcrvCross(mcrvSub(b, a), mcrvSub(c, a)))
	va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, au, av)
	vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, bu, bv)
	vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, cu, cv)
	m.AddTri(va, vb, vc)
}

type mcrvVec3 struct {
	x, y, z float64
}

func mcrvAdd(a, b mcrvVec3) mcrvVec3 { return mcrvVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcrvSub(a, b mcrvVec3) mcrvVec3 { return mcrvVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcrvScale(a mcrvVec3, s float64) mcrvVec3 { return mcrvVec3{a.x * s, a.y * s, a.z * s} }

func mcrvCross(a, b mcrvVec3) mcrvVec3 {
	return mcrvVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcrvUnit(a mcrvVec3) mcrvVec3 {
	nx, ny, nz := mcrvNormalize3(a.x, a.y, a.z)
	return mcrvVec3{nx, ny, nz}
}

func mcrvOrthoBasis(axis mcrvVec3) (mcrvVec3, mcrvVec3, mcrvVec3) {
	w := mcrvUnit(axis)
	ref := mcrvVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcrvVec3{1, 0, 0}
	}
	u := mcrvUnit(mcrvCross(ref, w))
	v := mcrvUnit(mcrvCross(w, u))
	return u, v, w
}

// mcrvAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mcrvAddBox(m *mcrvSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddQuad(mcrvVec3{x0, y0, z1}, mcrvVec3{x1, y0, z1}, mcrvVec3{x1, y1, z1}, mcrvVec3{x0, y1, z1}, 0, 0, 1, 1)
	// -Z back
	m.AddQuad(mcrvVec3{x1, y0, z0}, mcrvVec3{x0, y0, z0}, mcrvVec3{x0, y1, z0}, mcrvVec3{x1, y1, z0}, 0, 0, 1, 1)
	// +X right
	m.AddQuad(mcrvVec3{x1, y0, z1}, mcrvVec3{x1, y0, z0}, mcrvVec3{x1, y1, z0}, mcrvVec3{x1, y1, z1}, 0, 0, 1, 1)
	// -X left
	m.AddQuad(mcrvVec3{x0, y0, z0}, mcrvVec3{x0, y0, z1}, mcrvVec3{x0, y1, z1}, mcrvVec3{x0, y1, z0}, 0, 0, 1, 1)
	// +Y top
	m.AddQuad(mcrvVec3{x0, y1, z1}, mcrvVec3{x1, y1, z1}, mcrvVec3{x1, y1, z0}, mcrvVec3{x0, y1, z0}, 0, 0, 1, 1)
	// -Y bottom
	m.AddQuad(mcrvVec3{x0, y0, z0}, mcrvVec3{x1, y0, z0}, mcrvVec3{x1, y0, z1}, mcrvVec3{x0, y0, z1}, 0, 0, 1, 1)
}

// mcrvAddOrientedBox adds a box centered at center with orthonormal axes u, v, w and extents su, sv, sw.
func mcrvAddOrientedBox(m *mcrvSubmesh, center, u, v, w mcrvVec3, su, sv, sw float64) {
	if su <= 1e-8 || sv <= 1e-8 || sw <= 1e-8 {
		return
	}
	du := mcrvScale(u, su*0.5)
	dv := mcrvScale(v, sv*0.5)
	dw := mcrvScale(w, sw*0.5)

	pt := func(suSign, svSign, swSign float64) mcrvVec3 {
		return mcrvAdd(center, mcrvAdd(mcrvScale(du, suSign), mcrvAdd(mcrvScale(dv, svSign), mcrvScale(dw, swSign))))
	}

	// +w
	m.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, 1, 1)
	// -w
	m.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, 1, 1)
	// +u
	m.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, 1, 1)
	// -u
	m.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, 1, 1)
	// +v
	m.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, 1, 1)
	// -v
	m.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, 1, 1)
}

// mcrvAddCylinder builds an oriented frustum or prism from p0 to p1.
func mcrvAddCylinder(m *mcrvSubmesh, p0, p1 mcrvVec3, r0, r1 float64, sides int, rotOffset float64, capStart, capEnd bool) {
	axis := mcrvSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcrvOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcrvVec3, rad, angle float64) mcrvVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcrvAdd(base, mcrvAdd(mcrvScale(uAxis, rad*c), mcrvScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcrvVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcrvAdd(mcrvScale(uAxis, c), mcrvScale(vAxis, s))
		return mcrvUnit(mcrvAdd(mcrvScale(radDir, nr), mcrvScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)
		n0 := ringNorm(t0)
		n1 := ringNorm(t1)

		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		if r0 > 1e-8 {
			m.AddTri(va, vb, vc)
		}
		if r1 > 1e-8 {
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mcrvScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mcrvAddSphere builds a UV ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func mcrvAddSphere(m *mcrvSubmesh, cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 || vSegs < 3 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	for iv := 0; iv < vSegs; iv++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(iv)/float64(vSegs)
		phi1 := -math.Pi*0.5 + math.Pi*float64(iv+1)/float64(vSegs)
		v0 := float64(iv) / float64(vSegs)
		v1 := float64(iv+1) / float64(vSegs)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for iu := 0; iu < uSegs; iu++ {
			th0 := 2.0 * math.Pi * float64(iu) / float64(uSegs)
			th1 := 2.0 * math.Pi * float64(iu+1) / float64(uSegs)
			u0 := float64(iu) / float64(uSegs)
			u1 := float64(iu+1) / float64(uSegs)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(cp, sp, ct, st float64) (float64, float64, float64, float64, float64, float64) {
				px, py, pz := cx+rx*cp*ct, cy+ry*sp, cz+rz*cp*st
				nx, ny, nz := (cp*ct)/rx, sp/ry, (cp*st)/rz
				return px, py, pz, nx, ny, nz
			}

			ax, ay, az, anx, any, anz := pt(cp0, sp0, ct0, st0)
			bx, by, bz, bnx, bny, bnz := pt(cp0, sp0, ct1, st1)
			cx2, cy2, cz2, cnx, cny, cnz := pt(cp1, sp1, ct1, st1)
			dx, dy, dz, dnx, dny, dnz := pt(cp1, sp1, ct0, st0)

			va := m.AddVertex(ax, ay, az, anx, any, anz, u0, v0)
			vb := m.AddVertex(bx, by, bz, bnx, bny, bnz, u1, v0)
			vc := m.AddVertex(cx2, cy2, cz2, cnx, cny, cnz, u1, v1)
			vd := m.AddVertex(dx, dy, dz, dnx, dny, dnz, u0, v1)

			if iv > 0 {
				m.AddTri(va, vd, vc)
			}
			if iv < vSegs-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

type mcrvProfilePt struct {
	y float64
	r float64
}

// mcrvAddLathe revolves a vertical profile around (cx, *, cz).
func mcrvAddLathe(m *mcrvSubmesh, cx, cz float64, pts []mcrvProfilePt, segs int, capBottom, capTop bool) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		totalArc += math.Hypot(pts[i].y-pts[i-1].y, pts[i].r-pts[i-1].r)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dy, dr := p1.y-p0.y, p1.r-p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			va := m.AddVertex(cx+p0.r*c0, p0.y, cz+p0.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i])
			vb := m.AddVertex(cx+p0.r*c1, p0.y, cz+p0.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i])
			vc := m.AddVertex(cx+p1.r*c1, p1.y, cz+p1.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i+1])
			vd := m.AddVertex(cx+p1.r*c0, p1.y, cz+p1.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i+1])

			if p0.r > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if p1.r > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+pts[0].r*c, y0, cz+pts[0].r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+last.r*c, y1, cz+last.r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mcrvAddTorus builds a closed torus ring centered at center with normal along axis.
func mcrvAddTorus(m *mcrvSubmesh, center, axis mcrvVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mcrvOrthoBasis(axis)
	ringPtNorm := func(a, b float64) (mcrvVec3, mcrvVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mcrvAdd(mcrvScale(uAxis, ca), mcrvScale(vAxis, sa))
		n := mcrvUnit(mcrvAdd(mcrvScale(radDir, cb), mcrvScale(wAxis, sb)))
		p := mcrvAdd(center, mcrvAdd(mcrvScale(radDir, majorR+minorR*cb), mcrvScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mcrvAddStar builds an extruded multi-point carnival star facing +/-Z centered at (cx, cy, cz).
func mcrvAddStar(m *mcrvSubmesh, cx, cy, cz, outerR, innerR, depth float64, points int) {
	if points < 3 || outerR <= 0 || innerR <= 0 || depth <= 0 {
		return
	}
	nVerts := points * 2
	ring := make([][2]float64, nVerts)
	for i := 0; i < nVerts; i++ {
		angle := math.Pi*0.5 + 2.0*math.Pi*float64(i)/float64(nVerts)
		r := outerR
		if i%2 == 1 {
			r = innerR
		}
		ring[i] = [2]float64{cx + r*math.Cos(angle), cy + r*math.Sin(angle)}
	}

	zf := cz + depth*0.5
	zb := cz - depth*0.5
	cf := mcrvVec3{cx, cy, zf}
	cb := mcrvVec3{cx, cy, zb}

	for i := 0; i < nVerts; i++ {
		j := (i + 1) % nVerts
		p0f := mcrvVec3{ring[i][0], ring[i][1], zf}
		p1f := mcrvVec3{ring[j][0], ring[j][1], zf}
		p0b := mcrvVec3{ring[i][0], ring[i][1], zb}
		p1b := mcrvVec3{ring[j][0], ring[j][1], zb}

		// Front face (+Z)
		m.AddFlatTri(cf, p0f, p1f, 0.5, 0.5, 1, 0, 1, 1)
		// Back face (-Z)
		m.AddFlatTri(cb, p1b, p0b, 0.5, 0.5, 1, 1, 1, 0)
		// Perimeter side quad
		m.AddQuad(p0f, p0b, p1b, p1f, 0, 0, 1, 1)
	}
}

// mcrvAddBulb places a glowing marquee bulb with a brass collar socket.
func mcrvAddBulb(light, gold *mcrvSubmesh, pos, dir mcrvVec3, r float64, segs int) {
	if r <= 1e-6 {
		return
	}
	d := mcrvUnit(dir)
	bSegs := segs / 2
	if bSegs < 6 {
		bSegs = 6
	}
	if bSegs > 12 {
		bSegs = 12
	}
	// Brass socket collar
	p0 := pos
	p1 := mcrvAdd(pos, mcrvScale(d, r*0.55))
	mcrvAddCylinder(gold, p0, p1, r*0.72, r*0.62, bSegs, 0, true, false)
	// Emissive glass bulb
	bc := mcrvAdd(pos, mcrvScale(d, r*1.05))
	mcrvAddSphere(light, bc.x, bc.y, bc.z, r, r, r, bSegs, 5)
}

// mcrvAddBulbRow distributes count marquee bulbs evenly along segment p0..p1 pointing along dir.
func mcrvAddBulbRow(light, gold *mcrvSubmesh, p0, p1, dir mcrvVec3, count int, r float64, segs int) {
	if count <= 0 || r <= 0 {
		return
	}
	if count == 1 {
		mid := mcrvScale(mcrvAdd(p0, p1), 0.5)
		mcrvAddBulb(light, gold, mid, dir, r, segs)
		return
	}
	for i := 0; i < count; i++ {
		t := float64(i) / float64(count-1)
		p := mcrvAdd(p0, mcrvScale(mcrvSub(p1, p0), t))
		mcrvAddBulb(light, gold, p, dir, r, segs)
	}
}

// mcrvAddStripedAwning builds a sloped striped canvas awning with scalloped front valence tabs.
func mcrvAddStripedAwning(stripeA, stripeB *mcrvSubmesh, x0, x1, yBack, yFront, zBack, zFront, thick, scallopDrop float64, stripes int) {
	if stripes < 2 {
		stripes = 2
	}
	spanX := x1 - x0
	stripW := spanX / float64(stripes)

	slope := mcrvSub(mcrvVec3{0, yFront, zFront}, mcrvVec3{0, yBack, zBack})
	slopeLen := math.Hypot(slope.y, slope.z)
	if slopeLen < 1e-6 {
		return
	}
	wDir := mcrvVec3{0, slope.y / slopeLen, slope.z / slopeLen}
	uDir := mcrvVec3{1, 0, 0}
	vDir := mcrvUnit(mcrvCross(wDir, uDir))

	for i := 0; i < stripes; i++ {
		target := stripeA
		if i%2 == 1 {
			target = stripeB
		}
		sx0 := x0 + float64(i)*stripW
		scx := sx0 + stripW*0.5
		center := mcrvVec3{scx, 0.5 * (yBack + yFront), 0.5 * (zBack + zFront)}
		mcrvAddOrientedBox(target, center, uDir, vDir, wDir, stripW*1.002, thick, slopeLen)

		// Scalloped front valence tab hanging from front edge.
		if scallopDrop > 1e-4 {
			tabH := scallopDrop * 0.65
			mcrvAddBox(target, scx, yFront-tabH*0.5, zFront-thick*0.4, stripW*0.96, tabH, thick*0.9)
			// Rounded lower scallop tip (tapered prism).
			mcrvAddBox(target, scx, yFront-tabH-scallopDrop*0.18, zFront-thick*0.4, stripW*0.64, scallopDrop*0.36, thick*0.85)
		}
	}
}

// mcrvAddMilkBottle adds a lathed carnival milk-bottle target at (x, yBase, z).
func mcrvAddMilkBottle(m *mcrvSubmesh, x, yBase, z, r, h float64, segs int) {
	bSegs := segs / 2
	if bSegs < 6 {
		bSegs = 6
	}
	if bSegs > 14 {
		bSegs = 14
	}
	pts := []mcrvProfilePt{
		{y: yBase, r: r},
		{y: yBase + h*0.52, r: r},
		{y: yBase + h*0.72, r: r * 0.52},
		{y: yBase + h*0.90, r: r * 0.44},
		{y: yBase + h*0.94, r: r * 0.55},
		{y: yBase + h, r: r * 0.48},
	}
	mcrvAddLathe(m, x, z, pts, bSegs, true, true)
}

// mcrvBuildBooth constructs a classic striped carnival midway game stall.
func mcrvBuildBooth(cfg mcrvNormalizedOpts, rng *mcrvRNG, b *mcrvBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// Grounded timber floor plinth (0..0.05*H).
	plinthH := 0.05 * H
	mcrvAddBox(b.wood, 0, plinthH*0.5, 0, W, plinthH, D)

	// Waist-high counter box (front & sides) + back wall.
	counterH := 0.34 * H
	wallT := math.Min(0.08*W, 0.10*D)
	if wallT < 0.05 {
		wallT = 0.05
	}
	// Front counter wall.
	mcrvAddBox(b.wood, 0, plinthH+(counterH-plinthH)*0.5, D*0.5-wallT*0.5, W*0.96, counterH-plinthH, wallT)
	// Side counter walls.
	mcrvAddBox(b.wood, -W*0.48+wallT*0.5, plinthH+(counterH-plinthH)*0.5, 0, wallT, counterH-plinthH, D*0.92)
	mcrvAddBox(b.wood, W*0.48-wallT*0.5, plinthH+(counterH-plinthH)*0.5, 0, wallT, counterH-plinthH, D*0.92)
	// Full-height back wall.
	backH := 0.78 * H
	mcrvAddBox(b.wood, 0, plinthH+(backH-plinthH)*0.5, -D*0.5+wallT*0.5, W*0.96, backH-plinthH, wallT)

	// Striped front apron panels & backcloth panels.
	frontPanelY := plinthH + (counterH-plinthH)*0.5
	frontPanelH := (counterH - plinthH) * 0.78
	stripW := (W * 0.90) / float64(cfg.stripes)
	for i := 0; i < cfg.stripes; i++ {
		target := b.stripeA
		if i%2 == 1 {
			target = b.stripeB
		}
		sx := -W*0.45 + (float64(i)+0.5)*stripW
		mcrvAddBox(target, sx, frontPanelY, D*0.5+0.008*D, stripW*0.92, frontPanelH, 0.018*D)
		// Backcloth vertical carnival stripes inside the booth.
		mcrvAddBox(target, sx, counterH+(backH-counterH)*0.5, -D*0.5+wallT+0.01*D, stripW*0.95, (backH-counterH)*0.92, 0.016*D)
	}

	// Painted countertop ledge + brass counter rail.
	ledgeH := 0.035 * H
	ledgeD := math.Min(0.24*D, 0.42)
	mcrvAddBox(b.wood, 0, counterH+ledgeH*0.5, D*0.5-ledgeD*0.35, W*1.02, ledgeH, ledgeD)
	railY := counterH + ledgeH + 0.018*H
	mcrvAddCylinder(b.gold,
		mcrvVec3{-W * 0.48, railY, D*0.5 + ledgeD*0.10},
		mcrvVec3{W * 0.48, railY, D*0.5 + ledgeD*0.10},
		0.012*H, 0.012*H, 8, 0, true, true)

	// Four corner timber posts.
	postW := math.Min(0.045*W, 0.06*D)
	if postW < 0.04 {
		postW = 0.04
	}
	postH := backH - counterH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (W*0.48 - postW*0.5)
			pz := sz * (D*0.48 - postW*0.5)
			mcrvAddBox(b.wood, px, counterH+postH*0.5, pz, postW, postH, postW)
			// Brass base collar on front posts.
			if sz > 0 {
				mcrvAddBox(b.gold, px, counterH+ledgeH+0.025*H, pz, postW*1.25, 0.03*H, postW*1.25)
			}
		}
	}

	// Interior prize shelf stocked with milk-bottle targets.
	shelfY := 0.48 * H
	shelfD := 0.22 * D
	shelfZ := -D*0.5 + wallT + shelfD*0.55
	mcrvAddBox(b.wood, 0, shelfY, shelfZ, W*0.86, 0.025*H, shelfD)

	bottleCount := cfg.bays * 3
	if bottleCount < 3 {
		bottleCount = 3
	}
	if bottleCount > 12 {
		bottleCount = 12
	}
	bottleH := 0.095 * H
	bottleR := math.Min(0.022*W, 0.025*H)
	for i := 0; i < bottleCount; i++ {
		t := (float64(i) + 0.5) / float64(bottleCount)
		bx := -W*0.38 + t*(W*0.76) + (rng.Float64()-0.5)*0.015*W
		bz := shelfZ + (rng.Float64()-0.5)*0.12*shelfD
		target := b.stripeB
		if i%3 == 1 {
			target = b.glass
		}
		mcrvAddMilkBottle(target, bx, shelfY+0.0125*H, bz, bottleR, bottleH, segs)
	}
	// Ring-toss brass hoops resting on the front counter.
	for i := 0; i < 3; i++ {
		hx := -W*0.26 + float64(i)*0.26*W + (rng.Float64()-0.5)*0.03*W
		mcrvAddTorus(b.gold, mcrvVec3{hx, counterH + ledgeH + 0.008*H, D*0.5 - ledgeD*0.25}, mcrvVec3{0, 1, 0}, 0.032*W, 0.006*H, 12, 6)
	}

	// Hanging plush-style prize spheres suspended under the upper beam.
	beamY := 0.74 * H
	mcrvAddBox(b.wood, 0, beamY, 0.12*D, W*0.92, 0.025*H, 0.03*D)
	plushCount := cfg.bays + 2
	if plushCount > 7 {
		plushCount = 7
	}
	plushR := math.Min(0.048*H, 0.055*W)
	for i := 0; i < plushCount; i++ {
		t := (float64(i) + 0.5) / float64(plushCount)
		px := -W*0.36 + t*(W*0.72)
		drop := (0.075 + rng.Float64()*0.035) * H
		mcrvAddCylinder(b.gold, mcrvVec3{px, beamY, 0.12 * D}, mcrvVec3{px, beamY - drop, 0.12 * D}, 0.004*H, 0.004*H, 6, 0, false, false)
		target := b.stripeA
		if i%2 == 1 {
			target = b.stripeB
		}
		mcrvAddSphere(target, px, beamY-drop-plushR*0.7, 0.12*D, plushR, plushR*1.08, plushR, 10, 6)
	}

	// Sloped striped canvas awning canopy with scalloped front valence.
	awnBackY := 0.87 * H
	awnFrontY := 0.77 * H
	mcrvAddStripedAwning(b.stripeA, b.stripeB,
		-W*0.52, W*0.52,
		awnBackY, awnFrontY,
		-D*0.50, D*0.58,
		0.022*H, 0.055*H, cfg.stripes)

	// Top marquee header box reaching exact Y = H.
	headerBottom := 0.86 * H
	headerTop := 0.992 * H
	headerH := headerTop - headerBottom
	headerZ := D*0.44 - 0.04*D
	mcrvAddBox(b.wood, 0, headerBottom+headerH*0.5, headerZ, W*0.94, headerH, 0.10*D)
	// Brass crest rail reaching exact Y = H.
	mcrvAddBox(b.gold, 0, H-0.008*H*0.5, headerZ, W*0.98, 0.008*H, 0.12*D)
	mcrvAddBox(b.gold, 0, headerBottom, headerZ, W*0.98, 0.012*H, 0.12*D)
	// Glowing neon sign strip on header face.
	mcrvAddBox(b.light, 0, headerBottom+headerH*0.5, headerZ+0.055*D, W*0.72, headerH*0.42, 0.016*D)

	// Warm marquee bulbs along header top and bottom rows.
	if cfg.bulbs > 0 {
		bulbR := math.Min(0.016*H, 0.018*W)
		topCount := (cfg.bulbs + 1) / 2
		botCount := cfg.bulbs - topCount
		frontZ := headerZ + 0.052*D
		mcrvAddBulbRow(b.light, b.gold,
			mcrvVec3{-W * 0.44, headerTop - 0.018*H, frontZ},
			mcrvVec3{W * 0.44, headerTop - 0.018*H, frontZ},
			mcrvVec3{0, 0, 1}, topCount, bulbR, segs)
		if botCount > 0 {
			mcrvAddBulbRow(b.light, b.gold,
				mcrvVec3{-W * 0.44, headerBottom + 0.018*H, frontZ},
				mcrvVec3{W * 0.44, headerBottom + 0.018*H, frontZ},
				mcrvVec3{0, 0, 1}, botCount, bulbR, segs)
		}
	}
}

// mcrvBuildTicket constructs an ornate octagonal vintage carnival ticket & popcorn kiosk.
func mcrvBuildTicket(cfg mcrvNormalizedOpts, rng *mcrvRNG, b *mcrvBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments
	octR := math.Min(W, D) * 0.46

	// Stepped octagonal wooden plinth (0..0.07*H).
	mcrvAddCylinder(b.wood, mcrvVec3{0, 0, 0}, mcrvVec3{0, 0.04 * H, 0}, octR*1.08, octR*1.05, 8, math.Pi/8.0, true, true)
	mcrvAddCylinder(b.wood, mcrvVec3{0, 0.04 * H, 0}, mcrvVec3{0, 0.075 * H, 0}, octR*1.02, octR*0.99, 8, math.Pi/8.0, false, true)

	// Lower paneled wainscot (0.075*H..0.38*H).
	wainBot := 0.075 * H
	wainTop := 0.38 * H
	mcrvAddCylinder(b.wood, mcrvVec3{0, wainBot, 0}, mcrvVec3{0, wainTop, 0}, octR*0.96, octR*0.96, 8, math.Pi/8.0, false, true)

	// Decorative alternating panels on each of the 8 octagonal faces.
	faceDist := octR * 0.96 * math.Cos(math.Pi/8.0)
	faceW := 2.0 * octR * 0.96 * math.Sin(math.Pi/8.0)
	for i := 0; i < 8; i++ {
		angle := float64(i) * math.Pi / 4.0
		dir := mcrvVec3{math.Sin(angle), 0, math.Cos(angle)}
		tang := mcrvVec3{math.Cos(angle), 0, -math.Sin(angle)}
		up := mcrvVec3{0, 1, 0}

		target := b.stripeA
		if i%2 == 1 {
			target = b.stripeB
		}
		panelCenter := mcrvAdd(mcrvVec3{0, (wainBot + wainTop) * 0.5, 0}, mcrvScale(dir, faceDist+0.01*octR))
		mcrvAddOrientedBox(target, panelCenter, tang, up, dir, faceW*0.74, (wainTop-wainBot)*0.72, 0.025*octR)
		// Brass panel molding frame top/bottom.
		topTrim := mcrvAdd(mcrvVec3{0, wainTop - 0.015*H, 0}, mcrvScale(dir, faceDist+0.02*octR))
		mcrvAddOrientedBox(b.gold, topTrim, tang, up, dir, faceW*0.86, 0.018*H, 0.03*octR)
	}

	// Counter ledge ring + projecting front ticket shelf (+Z).
	mcrvAddCylinder(b.wood, mcrvVec3{0, wainTop, 0}, mcrvVec3{0, wainTop + 0.028*H, 0}, octR*1.04, octR*1.04, 8, math.Pi/8.0, true, true)
	mcrvAddBox(b.wood, 0, wainTop+0.014*H, faceDist+0.12*octR, faceW*0.92, 0.03*H, 0.24*octR)
	mcrvAddBox(b.gold, 0, wainTop+0.031*H, faceDist+0.13*octR, faceW*0.42, 0.008*H, 0.12*octR)

	// Upper window bay (0.408*H..0.69*H): glossy glass core, 8 wood corner mullions, brass grilles.
	winBot := wainTop + 0.028*H
	winTop := 0.69 * H
	winH := winTop - winBot
	mcrvAddCylinder(b.glass, mcrvVec3{0, winBot, 0}, mcrvVec3{0, winTop, 0}, octR*0.86, octR*0.86, 8, math.Pi/8.0, false, false)

	// Warm popcorn-kettle / interior light lantern glow visible inside.
	mcrvAddSphere(b.light, 0, winBot+winH*0.52, 0, octR*0.24, winH*0.22, octR*0.24, 10, 6)
	mcrvAddCylinder(b.gold, mcrvVec3{0, winBot, 0}, mcrvVec3{0, winBot + winH*0.35, 0}, octR*0.18, octR*0.12, 10, 0, true, true)

	// 8 corner mullions + brass ticket grilles on every window face.
	for i := 0; i < 8; i++ {
		vAngle := math.Pi/8.0 + float64(i)*math.Pi/4.0
		mx := octR * 0.94 * math.Sin(vAngle)
		mz := octR * 0.94 * math.Cos(vAngle)
		mcrvAddCylinder(b.wood, mcrvVec3{mx, winBot, mz}, mcrvVec3{mx, winTop, mz}, 0.045*octR, 0.045*octR, 6, vAngle, false, false)

		// Face grille bars.
		fAngle := float64(i) * math.Pi / 4.0
		dir := mcrvVec3{math.Sin(fAngle), 0, math.Cos(fAngle)}
		tang := mcrvVec3{math.Cos(fAngle), 0, -math.Sin(fAngle)}
		bars := 4
		for k := 0; k < bars; k++ {
			off := (-0.30 + 0.60*float64(k)/float64(bars-1)) * faceW
			base := mcrvAdd(mcrvScale(dir, faceDist*0.95), mcrvScale(tang, off))
			yStart := winBot
			if i == 0 && (k == 1 || k == 2) {
				// Pass-through ticket arch opening on front face.
				yStart = winBot + winH*0.36
			}
			mcrvAddCylinder(b.gold, mcrvVec3{base.x, yStart, base.z}, mcrvVec3{base.x, winTop, base.z}, 0.011*octR, 0.011*octR, 6, 0, false, false)
		}
	}

	// Ornate cornice & glowing marquee fascia ring (0.69*H..0.78*H).
	cornBot := winTop
	cornTop := 0.78 * H
	mcrvAddCylinder(b.wood, mcrvVec3{0, cornBot, 0}, mcrvVec3{0, cornTop, 0}, octR*1.04, octR*1.08, 8, math.Pi/8.0, true, true)
	mcrvAddCylinder(b.gold, mcrvVec3{0, cornBot - 0.012*H, 0}, mcrvVec3{0, cornBot, 0}, octR*1.06, octR*1.06, 8, math.Pi/8.0, true, false)

	// Glowing marquee sign panels on 4 cardinal faces.
	for i := 0; i < 4; i++ {
		angle := float64(i) * math.Pi * 0.5
		dir := mcrvVec3{math.Sin(angle), 0, math.Cos(angle)}
		tang := mcrvVec3{math.Cos(angle), 0, -math.Sin(angle)}
		up := mcrvVec3{0, 1, 0}
		sc := mcrvAdd(mcrvVec3{0, (cornBot + cornTop) * 0.5, 0}, mcrvScale(dir, octR*1.06*math.Cos(math.Pi/8.0)+0.02*octR))
		mcrvAddOrientedBox(b.light, sc, tang, up, dir, faceW*0.72, (cornTop-cornBot)*0.56, 0.025*octR)
	}

	// Marquee bulbs distributed around the octagonal cornice.
	if cfg.bulbs > 0 {
		bulbR := math.Min(0.016*H, 0.032*octR)
		ringR := octR * 1.07
		bulbY := cornTop - 0.015*H
		jitterPhase := rng.Float64() * 0.02
		for i := 0; i < cfg.bulbs; i++ {
			a := jitterPhase + 2.0*math.Pi*float64(i)/float64(cfg.bulbs)
			dir := mcrvVec3{math.Sin(a), 0.15, math.Cos(a)}
			pos := mcrvVec3{ringR * math.Sin(a), bulbY, ringR * math.Cos(a)}
			mcrvAddBulb(b.light, b.gold, pos, dir, bulbR, segs)
		}
	}

	// Peaked striped dome roof (0.78*H..0.93*H) with alternating A/B gores.
	roofBot := cornTop
	roofTop := 0.93 * H
	roofStripes := cfg.stripes
	if roofStripes < 8 {
		roofStripes = 8
	}
	rings := 6
	for s := 0; s < roofStripes; s++ {
		target := b.stripeA
		if s%2 == 1 {
			target = b.stripeB
		}
		t0 := 2.0 * math.Pi * float64(s) / float64(roofStripes)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(roofStripes)
		for r := 0; r < rings; r++ {
			f0 := float64(r) / float64(rings)
			f1 := float64(r+1) / float64(rings)
			// Ogee dome profile.
			rad0 := octR * 1.08 * math.Pow(1.0-f0, 0.78)
			rad1 := octR * 1.08 * math.Pow(1.0-f1, 0.78)
			if r == rings-1 {
				rad1 = octR * 0.06
			}
			y0 := roofBot + (roofTop-roofBot)*f0
			y1 := roofBot + (roofTop-roofBot)*f1

			p00 := mcrvVec3{rad0 * math.Sin(t0), y0, rad0 * math.Cos(t0)}
			p10 := mcrvVec3{rad0 * math.Sin(t1), y0, rad0 * math.Cos(t1)}
			p11 := mcrvVec3{rad1 * math.Sin(t1), y1, rad1 * math.Cos(t1)}
			p01 := mcrvVec3{rad1 * math.Sin(t0), y1, rad1 * math.Cos(t0)}
			target.AddQuad(p00, p10, p11, p01, 0, f0, 1, f1)
		}
	}

	// Brass dome ribs along the 8 corners.
	for i := 0; i < 8; i++ {
		a := math.Pi/8.0 + float64(i)*math.Pi/4.0
		p0 := mcrvVec3{octR * 1.07 * math.Sin(a), roofBot, octR * 1.07 * math.Cos(a)}
		p1 := mcrvVec3{octR * 0.08 * math.Sin(a), roofTop, octR * 0.08 * math.Cos(a)}
		mcrvAddCylinder(b.gold, p0, p1, 0.018*octR, 0.010*octR, 6, a, false, false)
	}

	// Crowning lathed brass finial reaching exact Y = H.
	finialPts := []mcrvProfilePt{
		{y: roofTop - 0.005*H, r: octR * 0.14},
		{y: roofTop + 0.015*H, r: octR * 0.07},
		{y: roofTop + 0.032*H, r: octR * 0.11},
		{y: roofTop + 0.048*H, r: octR * 0.045},
		{y: H, r: 0.002 * octR},
	}
	mcrvAddLathe(b.gold, 0, 0, finialPts, segs, true, true)
}

// mcrvBuildStriker constructs a tall fairground high-striker strength-tester bell tower.
func mcrvBuildStriker(cfg mcrvNormalizedOpts, rng *mcrvRNG, b *mcrvBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	baseW := math.Min(W, 0.42*H)
	baseD := math.Min(D, 0.48*H)
	if baseW < 0.35 {
		baseW = W
	}
	if baseD < 0.35 {
		baseD = D
	}

	// Sturdy timber base deck (0..0.06*H) with striped side trim.
	deckH := 0.06 * H
	mcrvAddBox(b.wood, 0, deckH*0.5, 0, baseW, deckH, baseD)
	mcrvAddBox(b.stripeA, 0, deckH*0.5, baseD*0.5+0.006*baseD, baseW*0.92, deckH*0.65, 0.012*baseD)
	mcrvAddBox(b.gold, 0, deckH+0.004*H, 0, baseW*0.96, 0.008*H, baseD*0.96)

	// Seesaw lever & strike pad in front (+Z) of the column.
	colZ := -baseD * 0.18
	fulcrumZ := baseD * 0.12
	fulcrumH := 0.055 * H
	mcrvAddBox(b.wood, 0, deckH+fulcrumH*0.5, fulcrumZ, baseW*0.24, fulcrumH, baseD*0.14)
	mcrvAddCylinder(b.gold,
		mcrvVec3{-baseW * 0.15, deckH + fulcrumH*0.85, fulcrumZ},
		mcrvVec3{baseW * 0.15, deckH + fulcrumH*0.85, fulcrumZ},
		0.010*H, 0.010*H, 8, 0, true, true)

	// Seesaw lever plank tilted slightly down toward the front strike pad.
	leverLen := baseD * 0.68
	leverAngle := 0.10
	uL := mcrvVec3{1, 0, 0}
	wL := mcrvVec3{0, -math.Sin(leverAngle), math.Cos(leverAngle)}
	vL := mcrvVec3{0, math.Cos(leverAngle), math.Sin(leverAngle)}
	mcrvAddOrientedBox(b.wood, mcrvVec3{0, deckH + fulcrumH, fulcrumZ}, uL, vL, wL, baseW*0.16, 0.022*H, leverLen)

	// Red strike pad cylinder on the front end of the seesaw.
	padZ := fulcrumZ + leverLen*0.42
	padY := deckH + fulcrumH - leverLen*0.42*math.Sin(leverAngle) + 0.012*H
	mcrvAddCylinder(b.stripeA, mcrvVec3{0, padY, padZ}, mcrvVec3{0, padY + 0.035*H, padZ}, baseW*0.12, baseW*0.11, segs, 0, true, true)
	mcrvAddCylinder(b.gold, mcrvVec3{0, padY + 0.032*H, padZ}, mcrvVec3{0, padY + 0.040*H, padZ}, baseW*0.125, baseW*0.125, segs, 0, true, true)

	// Wooden carnival mallet resting beside the seesaw on the deck.
	malletX := baseW * 0.30
	malletZ := baseD * 0.18
	handleLen := 0.24 * H
	pHandle0 := mcrvVec3{malletX, deckH + 0.028*H, malletZ + handleLen*0.45}
	pHandle1 := mcrvVec3{malletX - 0.02*baseW, deckH + 0.045*H, malletZ - handleLen*0.45}
	mcrvAddCylinder(b.wood, pHandle0, pHandle1, 0.011*H, 0.013*H, 8, 0, true, true)
	// Mallet barrel head with brass bands.
	headR := 0.032 * H
	headHalf := 0.055 * H
	mcrvAddCylinder(b.stripeA,
		mcrvVec3{pHandle1.x - headHalf, pHandle1.y, pHandle1.z},
		mcrvVec3{pHandle1.x + headHalf, pHandle1.y, pHandle1.z},
		headR, headR, 12, 0, true, true)
	for _, sign := range []float64{-1, 1} {
		mcrvAddCylinder(b.gold,
			mcrvVec3{pHandle1.x + sign*headHalf*0.75, pHandle1.y, pHandle1.z},
			mcrvVec3{pHandle1.x + sign*headHalf*0.92, pHandle1.y, pHandle1.z},
			headR*1.06, headR*1.06, 12, 0, true, true)
	}

	// Tall graduated vertical scale column (0.06*H..0.88*H).
	colBot := deckH
	colTop := 0.88 * H
	colH := colTop - colBot
	colW := baseW * 0.38
	colD := baseD * 0.14
	mcrvAddBox(b.wood, 0, colBot+colH*0.5, colZ, colW, colH, colD)

	// Diagonal timber buttress struts stabilizing the tower column.
	for _, sx := range []float64{-1, 1} {
		mcrvAddCylinder(b.wood,
			mcrvVec3{sx * baseW * 0.40, deckH, colZ - baseD*0.18},
			mcrvVec3{sx * colW * 0.42, deckH + colH*0.30, colZ},
			0.020*baseW, 0.018*baseW, 6, 0, true, true)
	}

	// Graduated alternating horizontal score bands along the front face.
	tiers := cfg.stripes
	tierH := (colH * 0.92) / float64(tiers)
	for i := 0; i < tiers; i++ {
		target := b.stripeB
		if i%2 == 1 {
			target = b.stripeA
		}
		ty := colBot + colH*0.04 + (float64(i)+0.5)*tierH
		mcrvAddBox(target, 0, ty, colZ+colD*0.5+0.006*colD, colW*0.82, tierH*0.88, 0.016*colD)
	}

	// Twin vertical brass guide rods in front of the scale board.
	rodZ := colZ + colD*0.5 + 0.042*baseD
	rodSpan := colW * 0.24
	for _, sx := range []float64{-1, 1} {
		mcrvAddCylinder(b.gold,
			mcrvVec3{sx * rodSpan, colBot, rodZ},
			mcrvVec3{sx * rodSpan, colTop, rodZ},
			0.008*baseW, 0.008*baseW, 8, 0, true, true)
	}

	// Sliding metallic puck along the guide rods (height varied deterministically by seed).
	puckFrac := 0.22 + rng.Float64()*0.38
	puckY := colBot + colH*puckFrac
	mcrvAddCylinder(b.gold, mcrvVec3{0, puckY - 0.018*H, rodZ}, mcrvVec3{0, puckY + 0.018*H, rodZ}, colW*0.32, colW*0.32, segs, 0, true, true)
	mcrvAddCylinder(b.stripeA, mcrvVec3{0, puckY - 0.008*H, rodZ}, mcrvVec3{0, puckY + 0.008*H, rodZ}, colW*0.35, colW*0.35, segs, 0, true, true)

	// Side marquee bulb columns flanking the scale board.
	if cfg.bulbs > 0 {
		leftCount := (cfg.bulbs + 1) / 2
		rightCount := cfg.bulbs - leftCount
		bulbR := math.Min(0.013*H, 0.032*colW)
		mcrvAddBulbRow(b.light, b.gold,
			mcrvVec3{-colW * 0.54, colBot + 0.06*colH, colZ + colD*0.45},
			mcrvVec3{-colW * 0.54, colTop - 0.04*colH, colZ + colD*0.45},
			mcrvVec3{0, 0, 1}, leftCount, bulbR, segs)
		if rightCount > 0 {
			mcrvAddBulbRow(b.light, b.gold,
				mcrvVec3{colW * 0.54, colBot + 0.06*colH, colZ + colD*0.45},
				mcrvVec3{colW * 0.54, colTop - 0.04*colH, colZ + colD*0.45},
				mcrvVec3{0, 0, 1}, rightCount, bulbR, segs)
		}
	}

	// Crowning brass bell assembly (0.88*H..1.00*H).
	mcrvAddBox(b.wood, 0, colTop+0.012*H, colZ, colW*1.22, 0.024*H, colD*1.35)
	// Brass yoke uprights & top crossbar.
	yokeH := 0.068 * H
	for _, sx := range []float64{-1, 1} {
		mcrvAddCylinder(b.gold,
			mcrvVec3{sx * colW * 0.42, colTop + 0.024*H, colZ},
			mcrvVec3{sx * colW * 0.42, colTop + 0.024*H + yokeH, colZ},
			0.016*colW, 0.014*colW, 8, 0, false, true)
	}
	mcrvAddBox(b.gold, 0, colTop+0.024*H+yokeH, colZ, colW*0.92, 0.014*H, 0.06*colW)

	// Lathed resonant brass bell hanging from the yoke.
	bellBot := colTop + 0.030*H
	bellTop := colTop + 0.024*H + yokeH - 0.007*H
	bellR := colW * 0.34
	bellPts := []mcrvProfilePt{
		{y: bellBot, r: bellR},
		{y: bellBot + (bellTop-bellBot)*0.20, r: bellR * 0.78},
		{y: bellBot + (bellTop-bellBot)*0.55, r: bellR * 0.56},
		{y: bellBot + (bellTop-bellBot)*0.85, r: bellR * 0.42},
		{y: bellTop, r: bellR * 0.14},
	}
	mcrvAddLathe(b.gold, 0, colZ, bellPts, segs, false, true)
	mcrvAddSphere(b.light, 0, bellBot+0.008*H, colZ, bellR*0.18, bellR*0.18, bellR*0.18, 8, 5)

	// Glowing topper beacon/finial reaching exact Y = H.
	topBase := colTop + 0.024*H + yokeH + 0.007*H
	remH := H - topBase
	if remH > 1e-4 {
		mcrvAddCylinder(b.gold, mcrvVec3{0, topBase, colZ}, mcrvVec3{0, H, colZ}, 0.022*colW, 0.005*colW, 8, 0, false, true)
		mcrvAddSphere(b.light, 0, topBase+remH*0.55, colZ, remH*0.42, remH*0.42, remH*0.42, 10, 6)
	}
}

// mcrvBuildFunhouse constructs a flamboyant curved carnival funhouse entrance arch.
func mcrvBuildFunhouse(cfg mcrvNormalizedOpts, rng *mcrvRNG, b *mcrvBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	colX := W * 0.36
	colW := W * 0.22
	colD := math.Min(D*0.65, colW*1.15)
	pedH := 0.13 * H
	colTop := 0.54 * H

	// Twin stepped pedestal bases + glowing striped columns.
	for _, sx := range []float64{-1, 1} {
		cx := sx * colX
		mcrvAddBox(b.wood, cx, pedH*0.35, 0, colW*1.26, pedH*0.70, colD*1.22)
		mcrvAddBox(b.gold, cx, pedH*0.78, 0, colW*1.16, pedH*0.16, colD*1.12)
		mcrvAddBox(b.wood, cx, pedH*0.93, 0, colW*1.08, pedH*0.14, colD*1.06)

		// Column shaft with alternating horizontal carnival bands.
		shaftH := colTop - pedH
		bands := 6
		bandH := shaftH / float64(bands)
		for i := 0; i < bands; i++ {
			target := b.stripeA
			if i%2 == 1 {
				target = b.stripeB
			}
			by := pedH + (float64(i)+0.5)*bandH
			mcrvAddBox(target, cx, by, 0, colW*0.94, bandH*0.98, colD*0.94)
		}
		// Brass capital molding.
		mcrvAddBox(b.gold, cx, colTop+0.015*H, 0, colW*1.18, 0.03*H, colD*1.14)
	}

	// Flamboyant curved horseshoe/semicircular arch spanning between the twin columns.
	archCenterY := colTop
	archOuterRX := W * 0.48
	archInnerRX := W * 0.26
	archOuterRY := 0.36 * H
	archInnerRY := 0.22 * H

	archWedges := cfg.stripes
	if archWedges < 6 {
		archWedges = 6
	}
	for i := 0; i < archWedges; i++ {
		target := b.stripeA
		if i%2 == 1 {
			target = b.stripeB
		}
		a0 := math.Pi * float64(i) / float64(archWedges)
		a1 := math.Pi * float64(i+1) / float64(archWedges)
		am := 0.5 * (a0 + a1)

		// Outer and inner corners in XY plane, extruded along Z = [-colD*0.45, +colD*0.45].
		zf, zb := colD*0.45, -colD*0.45
		pIn0 := mcrvVec3{archInnerRX * math.Cos(a0), archCenterY + archInnerRY*math.Sin(a0), 0}
		pIn1 := mcrvVec3{archInnerRX * math.Cos(a1), archCenterY + archInnerRY*math.Sin(a1), 0}
		pOut0 := mcrvVec3{archOuterRX * math.Cos(a0), archCenterY + archOuterRY*math.Sin(a0), 0}
		pOut1 := mcrvVec3{archOuterRX * math.Cos(a1), archCenterY + archOuterRY*math.Sin(a1), 0}

		// Front (+Z) & Back (-Z) faces.
		target.AddQuad(
			mcrvVec3{pIn0.x, pIn0.y, zf}, mcrvVec3{pOut0.x, pOut0.y, zf},
			mcrvVec3{pOut1.x, pOut1.y, zf}, mcrvVec3{pIn1.x, pIn1.y, zf},
			0, 0, 1, 1)
		target.AddQuad(
			mcrvVec3{pOut0.x, pOut0.y, zb}, mcrvVec3{pIn0.x, pIn0.y, zb},
			mcrvVec3{pIn1.x, pIn1.y, zb}, mcrvVec3{pOut1.x, pOut1.y, zb},
			0, 0, 1, 1)
		// Outer rim & inner soffit.
		target.AddQuad(
			mcrvVec3{pOut0.x, pOut0.y, zf}, mcrvVec3{pOut0.x, pOut0.y, zb},
			mcrvVec3{pOut1.x, pOut1.y, zb}, mcrvVec3{pOut1.x, pOut1.y, zf},
			0, 0, 1, 1)
		target.AddQuad(
			mcrvVec3{pIn1.x, pIn1.y, zf}, mcrvVec3{pIn1.x, pIn1.y, zb},
			mcrvVec3{pIn0.x, pIn0.y, zb}, mcrvVec3{pIn0.x, pIn0.y, zf},
			0, 0, 1, 1)

		// Oversized brass chevron fin protruding along the outer arch crest.
		if i%2 == 0 {
			chevRX := archOuterRX + 0.04*W
			chevRY := archOuterRY + 0.035*H
			dir := mcrvUnit(mcrvVec3{math.Cos(am), math.Sin(am), 0})
			tang := mcrvVec3{-dir.y, dir.x, 0}
			zAxis := mcrvVec3{0, 0, 1}
			center := mcrvVec3{chevRX * math.Cos(am), archCenterY + chevRY*math.Sin(am), 0}
			mcrvAddOrientedBox(b.gold, center, tang, dir, zAxis, 0.045*W, 0.055*H, colD*0.55)
		}
	}

	// Draped velvet entry curtains framing the walk-through opening.
	curtainTop := colTop + archInnerRY*0.42
	curtainBot := 0.02 * H
	pleats := 5
	for _, sx := range []float64{-1, 1} {
		for p := 0; p < pleats; p++ {
			f := float64(p) / float64(pleats-1)
			cx := sx * (archInnerRX*0.95 - f*archInnerRX*0.32)
			zWave := math.Sin(f*math.Pi*2.0+rng.Float64()*0.2) * colD * 0.14
			// Slight inward drape at tieback height.
			tieY := 0.32 * H
			mcrvAddCylinder(b.stripeA,
				mcrvVec3{cx, curtainBot, zWave},
				mcrvVec3{cx + sx*0.03*W, tieY, zWave * 0.6},
				0.024*W, 0.018*W, 6, 0, true, false)
			mcrvAddCylinder(b.stripeA,
				mcrvVec3{cx + sx*0.03*W, tieY, zWave * 0.6},
				mcrvVec3{cx, curtainTop, zWave},
				0.018*W, 0.026*W, 6, 0, false, true)
		}
		// Brass curtain tieback ring.
		mcrvAddTorus(b.gold, mcrvVec3{sx * archInnerRX * 0.86, 0.32 * H, 0}, mcrvVec3{0, 1, 0}, 0.048*W, 0.010*H, 10, 6)
	}

	// Glowing marquee bulbs along twin columns and arch face.
	if cfg.bulbs > 0 {
		bulbR := math.Min(0.017*H, 0.018*W)
		colBulbs := cfg.bulbs / 4
		archBulbs := cfg.bulbs - 2*colBulbs
		frontZ := colD*0.48 + 0.005*D
		if colBulbs > 0 {
			for _, sx := range []float64{-1, 1} {
				mcrvAddBulbRow(b.light, b.gold,
					mcrvVec3{sx * colX, pedH + 0.04*H, frontZ},
					mcrvVec3{sx * colX, colTop - 0.03*H, frontZ},
					mcrvVec3{0, 0, 1}, colBulbs, bulbR, segs)
			}
		}
		if archBulbs > 0 {
			midRX := 0.5 * (archInnerRX + archOuterRX)
			midRY := 0.5 * (archInnerRY + archOuterRY)
			for i := 0; i < archBulbs; i++ {
				t := float64(i) / float64(archBulbs-1)
				if archBulbs == 1 {
					t = 0.5
				}
				a := 0.08*math.Pi + t*0.84*math.Pi
				pos := mcrvVec3{midRX * math.Cos(a), archCenterY + midRY*math.Sin(a), colD * 0.45}
				mcrvAddBulb(b.light, b.gold, pos, mcrvVec3{0, 0, 1}, bulbR, segs)
			}
		}
	}

	// Crowning oversized 5-point carnival star reaching exact Y = H.
	starOuterR := 0.095 * H
	starCenterY := H - starOuterR
	mcrvAddStar(b.gold, 0, starCenterY, 0, starOuterR, starOuterR*0.44, colD*0.26, 5)
	mcrvAddStar(b.light, 0, starCenterY, colD*0.14, starOuterR*0.66, starOuterR*0.28, colD*0.08, 5)
}

// mcrvBuildMidway constructs a multi-bay boardwalk carnival game arcade.
func mcrvBuildMidway(cfg mcrvNormalizedOpts, rng *mcrvRNG, b *mcrvBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments
	bays := cfg.bays
	bayW := W / float64(bays)

	// Continuous boardwalk timber deck (0..0.05*H).
	deckH := 0.05 * H
	mcrvAddBox(b.wood, 0, deckH*0.5, 0, W, deckH, D)

	// Continuous back wall & front waist-high counter structure.
	counterH := 0.33 * H
	wallT := math.Min(0.08*D, 0.12)
	backH := 0.78 * H
	mcrvAddBox(b.wood, 0, deckH+(backH-deckH)*0.5, -D*0.5+wallT*0.5, W*0.98, backH-deckH, wallT)
	mcrvAddBox(b.wood, 0, deckH+(counterH-deckH)*0.5, D*0.48-wallT*0.5, W*0.98, counterH-deckH, wallT)
	// Side end walls.
	for _, sx := range []float64{-1, 1} {
		mcrvAddBox(b.wood, sx*(W*0.49-wallT*0.5), deckH+(backH-deckH)*0.5, 0, wallT, backH-deckH, D*0.96)
	}

	// Continuous countertop & brass guard rail.
	ledgeH := 0.032 * H
	ledgeD := math.Min(0.24*D, 0.42)
	mcrvAddBox(b.wood, 0, counterH+ledgeH*0.5, D*0.48-ledgeD*0.32, W*1.02, ledgeH, ledgeD)
	mcrvAddCylinder(b.gold,
		mcrvVec3{-W * 0.49, counterH + ledgeH + 0.018*H, D*0.48 + ledgeD*0.14},
		mcrvVec3{W * 0.49, counterH + ledgeH + 0.018*H, D*0.48 + ledgeD*0.14},
		0.010*H, 0.010*H, 8, 0, true, true)

	// Divider pilasters between bays + per-bay striped front panels, canopies, and prize display racks.
	postW := math.Min(0.06*bayW, 0.07*D)
	if postW < 0.035 {
		postW = 0.035
	}
	for i := 0; i <= bays; i++ {
		px := -W*0.5 + float64(i)*bayW
		if i == 0 {
			px += postW * 0.6
		} else if i == bays {
			px -= postW * 0.6
		}
		mcrvAddBox(b.wood, px, counterH+(backH-counterH)*0.5, D*0.46-postW*0.5, postW, backH-counterH, postW)
		mcrvAddBox(b.gold, px, counterH+ledgeH+0.02*H, D*0.46-postW*0.5, postW*1.28, 0.025*H, postW*1.28)
	}

	bayStripes := cfg.stripes / bays
	if bayStripes < 2 {
		bayStripes = 2
	}
	for bi := 0; bi < bays; bi++ {
		bx0 := -W*0.5 + float64(bi)*bayW
		bx1 := bx0 + bayW
		bcx := 0.5 * (bx0 + bx1)

		// Striped front kick panel per bay.
		panelW := (bayW * 0.86) / float64(bayStripes)
		for s := 0; s < bayStripes; s++ {
			target := b.stripeA
			if (s+bi)%2 == 1 {
				target = b.stripeB
			}
			sx := bcx - bayW*0.43 + (float64(s)+0.5)*panelW
			mcrvAddBox(target, sx, deckH+(counterH-deckH)*0.5, D*0.48+0.008*D, panelW*0.92, (counterH-deckH)*0.76, 0.016*D)
		}

		// Striped sloped canopy for this bay.
		mcrvAddStripedAwning(b.stripeA, b.stripeB,
			bx0+0.01*bayW, bx1-0.01*bayW,
			0.84*H, 0.75*H,
			-D*0.48, D*0.56,
			0.020*H, 0.048*H, bayStripes)

		// Prize display rack (2 tiers) on the back wall of each bay.
		rackZ := -D*0.5 + wallT + 0.14*D
		for tier := 0; tier < 2; tier++ {
			sy := 0.44*H + float64(tier)*0.15*H
			mcrvAddBox(b.wood, bcx, sy, rackZ, bayW*0.82, 0.022*H, 0.22*D)
			// Targets/prizes on each rack tier.
			items := 3
			for k := 0; k < items; k++ {
				ix := bcx + (float64(k)-1.0)*bayW*0.24 + (rng.Float64()-0.5)*0.02*bayW
				if (bi+tier)%2 == 0 {
					target := b.stripeB
					if k == 1 {
						target = b.glass
					}
					mcrvAddMilkBottle(target, ix, sy+0.011*H, rackZ, math.Min(0.03*bayW, 0.022*H), 0.085*H, segs)
				} else {
					target := b.stripeA
					if k == 1 {
						target = b.gold
					}
					pr := math.Min(0.055*bayW, 0.042*H)
					mcrvAddSphere(target, ix, sy+0.011*H+pr, rackZ, pr, pr*1.05, pr, 8, 5)
				}
			}
		}

		// Ring-toss brass pegs on the counter of alternating bays.
		if bi%2 == 0 {
			for k := 0; k < 3; k++ {
				px := bcx + (float64(k)-1.0)*bayW*0.22
				mcrvAddCylinder(b.gold,
					mcrvVec3{px, counterH + ledgeH, D*0.48 - ledgeD*0.30},
					mcrvVec3{px, counterH + ledgeH + 0.055*H, D*0.48 - ledgeD*0.30},
					0.009*H, 0.007*H, 8, 0, false, true)
			}
		} else {
			mcrvAddTorus(b.gold, mcrvVec3{bcx, counterH + ledgeH + 0.008*H, D*0.48 - ledgeD*0.28}, mcrvVec3{0, 1, 0}, math.Min(0.08*bayW, 0.04*H), 0.006*H, 10, 6)
		}
	}

	// Illuminated signage fascia across all bays (0.83*H..0.95*H).
	fasBot := 0.83 * H
	fasTop := 0.945 * H
	fasH := fasTop - fasBot
	fasZ := D*0.44 - 0.02*D
	mcrvAddBox(b.wood, 0, fasBot+fasH*0.5, fasZ, W*0.98, fasH, 0.10*D)
	mcrvAddBox(b.gold, 0, fasTop, fasZ, W*1.00, 0.010*H, 0.12*D)
	mcrvAddBox(b.gold, 0, fasBot, fasZ, W*1.00, 0.010*H, 0.12*D)

	// Per-bay glowing neon signage bars + crowning brass finial stars reaching exact Y = H.
	starR := (H - fasTop) * 0.5
	for bi := 0; bi < bays; bi++ {
		bcx := -W*0.5 + (float64(bi)+0.5)*bayW
		mcrvAddBox(b.light, bcx, fasBot+fasH*0.5, fasZ+0.056*D, bayW*0.72, fasH*0.44, 0.016*D)
		if starR > 0.004*H {
			mcrvAddStar(b.gold, bcx, H-starR, fasZ, starR, starR*0.45, 0.03*D, 5)
		}
	}

	// Marquee bulbs spanning the illuminated fascia.
	if cfg.bulbs > 0 {
		bulbR := math.Min(0.014*H, 0.014*W)
		frontZ := fasZ + 0.054*D
		mcrvAddBulbRow(b.light, b.gold,
			mcrvVec3{-W * 0.47, fasTop - 0.016*H, frontZ},
			mcrvVec3{W * 0.47, fasTop - 0.016*H, frontZ},
			mcrvVec3{0, 0, 1}, cfg.bulbs, bulbR, segs)
	}
}

// mcrvRNG is a deterministic splitmix64/xorshift PRNG.
type mcrvRNG struct {
	state uint64
}

func mcrvNewRNG(seed int64) *mcrvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mcrvRNG{state: s}
}

func (r *mcrvRNG) Float64() float64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) / float64(1<<53)
}

func mcrvIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrvNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrvCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mcrvSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mcrvParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mcrvSRGBToLinear(r), mcrvSRGBToLinear(g), mcrvSRGBToLinear(b)}, nil
}

func mcrvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcarnival-*.tmp")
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
