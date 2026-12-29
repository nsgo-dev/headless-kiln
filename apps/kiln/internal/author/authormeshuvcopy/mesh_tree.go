package authormeshuvcopy

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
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
	mtreDefaultSpecies     = "pine"
	mtreDefaultHeight      = 5.0
	mtreDefaultTrunkRadius = 0.22
	mtreDefaultCrownRadius = 1.6
	mtreDefaultTiers       = 4
	mtreDefaultBranches    = 4
	mtreDefaultFronds      = 7
	mtreDefaultSeed        = int64(1)

	mtreMinTiers    = 1
	mtreMaxTiers    = 12
	mtreMinBranches = 1
	mtreMaxBranches = 12
	mtreMinFronds   = 2
	mtreMaxFronds   = 16
)

// MeshTreeOptions configures BuildMeshTree and WriteMeshTreeGLB.
type MeshTreeOptions struct {
	Species     string
	Height      float64
	TrunkRadius float64
	CrownRadius float64
	Tiers       int
	Branches    int
	Fronds      int
	WindColors  bool
	BarkColor   string
	LeafColor   string
	Seed        int64
}

// DefaultMeshTreeOptions returns the default procedural game tree generator options.
func DefaultMeshTreeOptions() MeshTreeOptions {
	return MeshTreeOptions{
		Species:     mtreDefaultSpecies,
		Height:      mtreDefaultHeight,
		TrunkRadius: mtreDefaultTrunkRadius,
		CrownRadius: mtreDefaultCrownRadius,
		Tiers:       mtreDefaultTiers,
		Branches:    mtreDefaultBranches,
		Fronds:      mtreDefaultFronds,
		BarkColor:   "",
		LeafColor:   "",
		Seed:        mtreDefaultSeed,
	}
}

// MeshTreeReport summarizes a BuildMeshTree or WriteMeshTreeGLB run.
type MeshTreeReport struct {
	Output     string     `json:"output,omitempty"`
	Species    string     `json:"species"`
	Height     float64    `json:"height"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	WindColors bool       `json:"windColors"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mtreNormalizedOpts struct {
	species     string
	height      float64
	trunkRadius float64
	crownRadius float64
	tiers       int
	branches    int
	fronds      int
	windColors  bool
	barkColor   [3]float64
	leafColor   [3]float64
	seed        int64
}

func mtreDefaultColors(species string) (barkHex, leafHex string) {
	switch species {
	case "pine":
		return "#5c4033", "#2d5a3c"
	case "oak":
		return "#6b4f3a", "#3f7a38"
	case "palm":
		return "#8c6d4f", "#4c8c3a"
	case "birch":
		return "#dcd7cc", "#6da34d"
	case "deadwood":
		return "#5e544b", "#5e544b"
	default:
		return "#5c4033", "#2d5a3c"
	}
}

func mtreNormalizeOptions(opts MeshTreeOptions) (mtreNormalizedOpts, error) {
	species := strings.ToLower(strings.TrimSpace(opts.Species))
	if species == "" {
		species = mtreDefaultSpecies
	}
	switch species {
	case "pine", "oak", "palm", "birch", "deadwood":
	default:
		return mtreNormalizedOpts{}, fmt.Errorf("gen mesh tree: unsupported species %q (want pine, oak, palm, birch, or deadwood)", opts.Species)
	}

	if !mtreIsFinite(opts.Height) || opts.Height <= 0 {
		return mtreNormalizedOpts{}, fmt.Errorf("gen mesh tree: height must be finite and > 0, got %v", opts.Height)
	}
	if !mtreIsFinite(opts.TrunkRadius) || opts.TrunkRadius <= 0 {
		return mtreNormalizedOpts{}, fmt.Errorf("gen mesh tree: trunk-radius must be finite and > 0, got %v", opts.TrunkRadius)
	}
	if !mtreIsFinite(opts.CrownRadius) || opts.CrownRadius <= 0 {
		return mtreNormalizedOpts{}, fmt.Errorf("gen mesh tree: crown-radius must be finite and > 0, got %v", opts.CrownRadius)
	}

	tiers := opts.Tiers
	if tiers == 0 {
		tiers = mtreDefaultTiers
	}
	if tiers < mtreMinTiers || tiers > mtreMaxTiers {
		return mtreNormalizedOpts{}, fmt.Errorf("gen mesh tree: tiers must be in [%d, %d], got %d", mtreMinTiers, mtreMaxTiers, tiers)
	}

	branches := opts.Branches
	if branches == 0 {
		branches = mtreDefaultBranches
	}
	if branches < mtreMinBranches || branches > mtreMaxBranches {
		return mtreNormalizedOpts{}, fmt.Errorf("gen mesh tree: branches must be in [%d, %d], got %d", mtreMinBranches, mtreMaxBranches, branches)
	}

	fronds := opts.Fronds
	if fronds == 0 {
		fronds = mtreDefaultFronds
	}
	if fronds < mtreMinFronds || fronds > mtreMaxFronds {
		return mtreNormalizedOpts{}, fmt.Errorf("gen mesh tree: fronds must be in [%d, %d], got %d", mtreMinFronds, mtreMaxFronds, fronds)
	}

	defBark, defLeaf := mtreDefaultColors(species)
	barkHex := strings.TrimSpace(opts.BarkColor)
	if barkHex == "" {
		barkHex = defBark
	}
	barkLin, err := mtreParseHexRGBLinear(barkHex)
	if err != nil {
		return mtreNormalizedOpts{}, diag.Usagef("-bark-color: %v", err)
	}

	leafHex := strings.TrimSpace(opts.LeafColor)
	if leafHex == "" {
		leafHex = defLeaf
	}
	leafLin, err := mtreParseHexRGBLinear(leafHex)
	if err != nil {
		return mtreNormalizedOpts{}, diag.Usagef("-leaf-color: %v", err)
	}

	return mtreNormalizedOpts{
		species:     species,
		height:      opts.Height,
		trunkRadius: opts.TrunkRadius,
		crownRadius: opts.CrownRadius,
		tiers:       tiers,
		branches:    branches,
		fronds:      fronds,
		windColors:  opts.WindColors,
		barkColor:   barkLin,
		leafColor:   leafLin,
		seed:        opts.Seed,
	}, nil
}

type mtreVec3 struct {
	x, y, z float64
}

func (v mtreVec3) Add(o mtreVec3) mtreVec3 { return mtreVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mtreVec3) Sub(o mtreVec3) mtreVec3 { return mtreVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mtreVec3) Scale(s float64) mtreVec3 { return mtreVec3{v.x * s, v.y * s, v.z * s} }

func (v mtreVec3) Dot(o mtreVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mtreVec3) Cross(o mtreVec3) mtreVec3 {
	return mtreVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mtreVec3) Len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mtreVec3) Norm() mtreVec3 {
	l := v.Len()
	if l <= 1e-12 {
		return mtreVec3{0, 1, 0}
	}
	return mtreVec3{v.x / l, v.y / l, v.z / l}
}

type mtreSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtreSubmesh) AddVertex(p, n mtreVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.Norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mtreSubmesh) AddTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mtreSubmesh) Empty() bool {
	return len(s.positions) == 0 || len(s.indices) == 0
}

// BuildMeshTree constructs a deterministic procedural stylized game tree scene model.
func BuildMeshTree(opts MeshTreeOptions) (*scenemodel.Built, MeshTreeReport, error) {
	cfg, err := mtreNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTreeReport{}, err
	}

	rng := mtreNewRNG(cfg.seed)
	var bark, foliage mtreSubmesh

	switch cfg.species {
	case "pine":
		mtreBuildPine(&bark, &foliage, cfg, rng)
	case "oak":
		mtreBuildOak(&bark, &foliage, cfg, rng)
	case "palm":
		mtreBuildPalm(&bark, &foliage, cfg, rng)
	case "birch":
		mtreBuildBirch(&bark, &foliage, cfg, rng)
	case "deadwood":
		mtreBuildDeadwood(&bark, cfg, rng)
	}

	// Ground strictly at Y = 0 and normalize vertical span to cfg.height so
	// BoundsMin[1] == 0 and BoundsMax[1] == cfg.height across all species and seeds.
	mtreGroundAndScaleHeight(&bark, &foliage, cfg.height)

	parts := make([]scenemodel.Part, 0, 2)
	barkMat := scenemodel.Material{
		Name: "bark",
		BaseColor: math3d.Vec4{
			X: float32(cfg.barkColor[0]),
			Y: float32(cfg.barkColor[1]),
			Z: float32(cfg.barkColor[2]),
			W: 1.0,
		},
		Roughness: 0.9,
		Metallic:  0.0,
	}
	parts = append(parts, mtreMakePart(&bark, 0, 0, barkMat, cfg))

	if !foliage.Empty() {
		foliageMat := scenemodel.Material{
			Name: "foliage",
			BaseColor: math3d.Vec4{
				X: float32(cfg.leafColor[0]),
				Y: float32(cfg.leafColor[1]),
				Z: float32(cfg.leafColor[2]),
				W: 1.0,
			},
			Roughness:   0.78,
			Metallic:    0.0,
			DoubleSided: cfg.species == "palm",
		}
		parts = append(parts, mtreMakePart(&foliage, 1, 1, foliageMat, cfg))
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range parts {
		m := &parts[i].Mesh
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		pMin, pMax := mtreComputeBounds(m.Positions)
		for a := 0; a < 3; a++ {
			if pMin[a] < bMin[a] {
				bMin[a] = pMin[a]
			}
			if pMax[a] > bMax[a] {
				bMax[a] = pMax[a]
			}
		}
	}

	root := scene3d.NewNode("main")
	nodeName := "tree_" + cfg.species
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshTreeReport{}, fmt.Errorf("gen mesh tree: build scene graph: %w", err)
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

	rep := MeshTreeReport{
		Species:    cfg.species,
		Height:     cfg.height,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		WindColors: cfg.windColors,
		BoundsMin:  mtreCleanVec3(bMin),
		BoundsMax:  mtreCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTreeGLB generates a procedural tree mesh and writes it atomically to outPath.
func WriteMeshTreeGLB(outPath string, opts MeshTreeOptions) (MeshTreeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTreeReport{}, errors.New("gen mesh tree: output path is required")
	}

	built, rep, err := BuildMeshTree(opts)
	if err != nil {
		return MeshTreeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTreeReport{}, fmt.Errorf("gen mesh tree: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTreeReport{}, fmt.Errorf("gen mesh tree: mkdir: %w", err)
	}
	if err := mtreWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTreeReport{}, fmt.Errorf("gen mesh tree: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtreMakePart(sm *mtreSubmesh, meshID, matID uint32, mat scenemodel.Material, cfg mtreNormalizedOpts) scenemodel.Part {
	mesh := sceneuvupright.Mesh(render3d.Mesh{
		Positions: sm.positions,
		Normals:   sm.normals,
		UVs:       sm.uvs,
		Indices:   authorwinding.WithArea(sm.positions, sm.indices),
	})
	var vcolors []math3d.Vec4
	if cfg.windColors {
		vcolors = make([]math3d.Vec4, len(mesh.Positions))
		invH := 1.0 / cfg.height
		invCrown := 1.0 / cfg.crownRadius
		for i, p := range mesh.Positions {
			r := mtreClamp(float64(p.Y)*invH, 0, 1)
			g := mtreClamp(math.Hypot(float64(p.X), float64(p.Z))*invCrown, 0, 1)
			vcolors[i] = math3d.Vec4{
				X: float32(r),
				Y: float32(g),
				Z: 0.5,
				W: 1.0,
			}
		}
		mesh.LinearColors = slices.Clone(vcolors)
	}
	return scenemodel.Part{
		Mesh:         mesh,
		VertexColors: vcolors,
		MeshID:       meshID,
		MaterialID:   matID,
		Material:     mat,
	}
}

func mtreGroundAndScaleHeight(bark, foliage *mtreSubmesh, targetHeight float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, sm := range []*mtreSubmesh{bark, foliage} {
		for _, p := range sm.positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	span := maxY - minY
	if !mtreIsFinite(span) || span <= 1e-9 {
		return
	}
	scaleY := targetHeight / span
	invScaleY := 1.0 / scaleY

	for _, sm := range []*mtreSubmesh{bark, foliage} {
		for i := range sm.positions {
			y := (float64(sm.positions[i].Y) - minY) * scaleY
			if math.Abs(y) < 1e-7 {
				y = 0
			}
			sm.positions[i].Y = float32(y)

			// Adjust normal for non-uniform Y scale (inverse-transpose) and re-normalize.
			n := mtreVec3{
				x: float64(sm.normals[i].X),
				y: float64(sm.normals[i].Y) * invScaleY,
				z: float64(sm.normals[i].Z),
			}.Norm()
			sm.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
		}
	}
}

// ---------------------------------------------------------------------------
// Species builders
// ---------------------------------------------------------------------------

func mtreBuildPine(bark, foliage *mtreSubmesh, cfg mtreNormalizedOpts, rng *mtreRNG) {
	h := cfg.height
	tr := cfg.trunkRadius
	cr := cfg.crownRadius

	// Slight organic lean for the trunk.
	leanAngle := rng.Float64() * 2.0 * math.Pi
	leanAmp := 0.03 * h * (0.4 + 0.6*rng.Float64())
	lx, lz := math.Cos(leanAngle)*leanAmp, math.Sin(leanAngle)*leanAmp

	const trunkSegs = 6
	spine := make([]mtreVec3, trunkSegs+1)
	radii := make([]float64, trunkSegs+1)
	trunkTop := h * 0.80
	for i := 0; i <= trunkSegs; i++ {
		t := float64(i) / float64(trunkSegs)
		sway := t * t
		spine[i] = mtreVec3{x: lx * sway, y: t * trunkTop, z: lz * sway}
		r := tr * (1.0 - 0.72*t)
		if i == 0 {
			r = tr * 1.32 // root flare
		}
		radii[i] = math.Max(r, tr*0.18)
	}
	mtreAddTube(bark, spine, radii, 7, rng, 0.04, true, true)

	// Overlapping irregular evergreen conical tiers from ~24% height to 100% height.
	tiers := cfg.tiers
	startY := h * 0.24
	spanY := h - startY
	for i := 0; i < tiers; i++ {
		t := float64(i) / float64(tiers)
		// Bottom tier is widest, top tier tapers to a spire tip.
		tierBaseY := startY + t*spanY*0.74
		tierHeight := spanY * (0.42 - 0.14*t)
		if i == tiers-1 {
			tierHeight = h - tierBaseY
		}
		if tierHeight < h*0.16 {
			tierHeight = h * 0.16
		}
		radiusFrac := 1.0 - 0.62*t
		baseR := cr * radiusFrac * (0.94 + 0.12*rng.Float64())
		topR := baseR * 0.08
		if i == tiers-1 {
			topR = 0.0
		}

		// Follow trunk lean at this tier's base height.
		u := mtreClamp(tierBaseY/trunkTop, 0, 1)
		cx := lx*u*u + (rng.Float64()*2.0-1.0)*cr*0.04
		cz := lz*u*u + (rng.Float64()*2.0-1.0)*cr*0.04
		yaw := rng.Float64() * 2.0 * math.Pi
		mtreAddConeTier(foliage, mtreVec3{cx, tierBaseY, cz}, baseR, topR, tierHeight, 9, yaw, 0.14, 0.12, rng)
	}
}

func mtreBuildOak(bark, foliage *mtreSubmesh, cfg mtreNormalizedOpts, rng *mtreRNG) {
	h := cfg.height
	tr := cfg.trunkRadius
	cr := cfg.crownRadius

	// Stout flared trunk with subtle organic curve.
	leanAngle := rng.Float64() * 2.0 * math.Pi
	leanAmp := 0.05 * h * (0.4 + 0.6*rng.Float64())
	lx, lz := math.Cos(leanAngle)*leanAmp, math.Sin(leanAngle)*leanAmp

	const trunkSegs = 5
	forkY := h * 0.48
	spine := make([]mtreVec3, trunkSegs+1)
	radii := make([]float64, trunkSegs+1)
	for i := 0; i <= trunkSegs; i++ {
		t := float64(i) / float64(trunkSegs)
		spine[i] = mtreVec3{x: lx * t * t, y: t * forkY, z: lz * t * t}
		r := tr * (1.0 - 0.28*t)
		if i == 0 {
			r = tr * 1.45
		} else if i == 1 {
			r = tr * 1.08
		}
		radii[i] = r
	}
	mtreAddTube(bark, spine, radii, 8, rng, 0.06, true, true)
	forkTop := spine[trunkSegs]

	// Angled primary limbs radiating from the fork.
	branches := cfg.branches
	sector := (2.0 * math.Pi) / float64(branches)
	baseYaw := rng.Float64() * 2.0 * math.Pi

	for i := 0; i < branches; i++ {
		yaw := baseYaw + (float64(i)+0.15+0.7*rng.Float64())*sector
		reach := cr * (0.48 + 0.22*rng.Float64())
		tipY := h * (0.68 + 0.14*rng.Float64())
		dx, dz := math.Cos(yaw), math.Sin(yaw)

		startY := forkY * (0.86 + 0.14*rng.Float64())
		u := mtreClamp(startY/forkY, 0, 1)
		p0 := mtreVec3{lx * u * u, startY, lz * u * u}
		p1 := mtreVec3{
			p0.x + dx*reach*0.48,
			p0.y + (tipY-p0.y)*0.55,
			p0.z + dz*reach*0.48,
		}
		p2 := mtreVec3{
			p0.x + dx*reach,
			tipY,
			p0.z + dz*reach,
		}
		bSpine := []mtreVec3{p0, p1, p2}
		bRadii := []float64{tr * 0.48, tr * 0.30, tr * 0.16}
		mtreAddTube(bark, bSpine, bRadii, 6, rng, 0.05, false, true)

		// Foliage puff at branch tip.
		puffR := cr * (0.44 + 0.12*rng.Float64())
		puffCenter := p2.Add(mtreVec3{dx * puffR * 0.22, puffR * 0.20, dz * puffR * 0.22})
		mtreAddIcospherePuff(foliage, puffCenter, puffR, puffR*0.78, puffR, 1, 0.18, rng)
	}

	// Central upper crown puff.
	topR := cr * (0.56 + 0.08*rng.Float64())
	topCenter := mtreVec3{
		forkTop.x + (rng.Float64()*2.0-1.0)*cr*0.08,
		h - topR*0.80,
		forkTop.z + (rng.Float64()*2.0-1.0)*cr*0.08,
	}
	mtreAddIcospherePuff(foliage, topCenter, topR, topR*0.82, topR, 2, 0.16, rng)

	// Two secondary filler puffs for organic silhouette volume.
	for i := 0; i < 2; i++ {
		a := baseYaw + (float64(i)+0.5)*math.Pi + (rng.Float64()*2.0-1.0)*0.4
		r := cr * (0.34 + 0.10*rng.Float64())
		c := mtreVec3{
			forkTop.x + math.Cos(a)*cr*0.32,
			h * (0.64 + 0.12*rng.Float64()),
			forkTop.z + math.Sin(a)*cr*0.32,
		}
		mtreAddIcospherePuff(foliage, c, r, r*0.75, r, 1, 0.16, rng)
	}
}

func mtreBuildPalm(bark, foliage *mtreSubmesh, cfg mtreNormalizedOpts, rng *mtreRNG) {
	h := cfg.height
	tr := cfg.trunkRadius
	cr := cfg.crownRadius

	// Curved segmented palm trunk with subtle ring-bulge articulation.
	curveAngle := rng.Float64() * 2.0 * math.Pi
	curveLean := h * (0.14 + 0.08*rng.Float64())
	cxDir, czDir := math.Cos(curveAngle), math.Sin(curveAngle)

	const segs = 10
	trunkTopY := h * 0.84
	spine := make([]mtreVec3, segs+1)
	radii := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		// Smooth S-curve arch that leans out and straightens near the crown.
		bend := math.Sin(t*math.Pi*0.72) * curveLean
		spine[i] = mtreVec3{
			x: cxDir * bend,
			y: t * trunkTopY,
			z: czDir * bend,
		}
		baseR := tr * (1.0 - 0.50*t)
		if i == 0 {
			baseR = tr * 1.38
		} else if i%2 == 1 {
			baseR *= 1.07 // palm trunk ring bulge
		}
		radii[i] = math.Max(baseR, tr*0.38)
	}
	mtreAddTube(bark, spine, radii, 7, rng, 0.02, true, true)
	crownOrigin := spine[segs]

	// Three coconuts tucked beneath the frond crown (in the bark submesh).
	cocoR := math.Max(tr*0.42, 0.08)
	cocoYaw0 := rng.Float64() * 2.0 * math.Pi
	for i := 0; i < 3; i++ {
		a := cocoYaw0 + float64(i)*(2.0*math.Pi/3.0) + (rng.Float64()*2.0-1.0)*0.2
		offsetR := radii[segs] + cocoR*0.65
		cc := mtreVec3{
			crownOrigin.x + math.Cos(a)*offsetR,
			crownOrigin.y - cocoR*0.55,
			crownOrigin.z + math.Sin(a)*offsetR,
		}
		mtreAddIcospherePuff(bark, cc, cocoR*0.92, cocoR*1.12, cocoR*0.92, 1, 0.05, rng)
	}

	// Arching double-sided palm fronds radiating from the crown.
	fronds := cfg.fronds
	sector := (2.0 * math.Pi) / float64(fronds)
	baseYaw := rng.Float64() * 2.0 * math.Pi
	for i := 0; i < fronds; i++ {
		yaw := baseYaw + (float64(i)+0.15+0.7*rng.Float64())*sector
		fLen := cr * (0.88 + 0.24*rng.Float64())
		fWidth := cr * (0.24 + 0.06*rng.Float64())
		fArch := h * (0.16 + 0.06*rng.Float64())
		fDroop := h * (0.18 + 0.10*rng.Float64())
		mtreAddPalmFrond(foliage, crownOrigin, yaw, fLen, fWidth, fArch, fDroop, 7, rng)
	}
}

func mtreBuildBirch(bark, foliage *mtreSubmesh, cfg mtreNormalizedOpts, rng *mtreRNG) {
	h := cfg.height
	tr := cfg.trunkRadius * 0.72 // slender birch stems
	cr := cfg.crownRadius

	// Primary slender swaying stem + 1 companion multi-stem emerging from the base cluster.
	stemCount := 2
	baseYaw := rng.Float64() * 2.0 * math.Pi

	for s := 0; s < stemCount; s++ {
		stemH := h * 0.88
		stemR := tr
		spread := 0.06 * h
		offsetR := 0.0
		if s == 1 {
			stemH = h * (0.72 + 0.10*rng.Float64())
			stemR = tr * 0.68
			spread = 0.11 * h
			offsetR = tr * 0.85
		}
		dirA := baseYaw + float64(s)*math.Pi + (rng.Float64()*2.0-1.0)*0.45
		dx, dz := math.Cos(dirA), math.Sin(dirA)

		const segs = 7
		spine := make([]mtreVec3, segs+1)
		radii := make([]float64, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			sway := math.Sin(t*math.Pi*0.85) * spread
			spine[i] = mtreVec3{
				x: dx*(offsetR+sway) + math.Sin(t*math.Pi*2.0)*tr*0.18,
				y: t * stemH,
				z: dz*(offsetR+sway) + math.Cos(t*math.Pi*1.5)*tr*0.15,
			}
			r := stemR * (1.0 - 0.74*t)
			if i == 0 {
				r = stemR * 1.25
			}
			radii[i] = math.Max(r, stemR*0.20)
		}
		mtreAddTube(bark, spine, radii, 7, rng, 0.03, true, true)

		// Delicate upper side twigs + light layered foliage clusters along the upper 55%.
		clusters := 3
		if s == 1 {
			clusters = 2
		}
		for c := 0; c < clusters; c++ {
			ct := 0.48 + 0.44*(float64(c)/float64(clusters))
			idx := int(ct * float64(segs))
			if idx >= segs {
				idx = segs - 1
			}
			anchor := spine[idx]
			twigYaw := dirA + float64(c)*2.1 + (rng.Float64()*2.0-1.0)*0.5
			tdx, tdz := math.Cos(twigYaw), math.Sin(twigYaw)
			twigReach := cr * (0.32 + 0.18*rng.Float64()) * (1.0 - 0.35*ct)
			twigTip := anchor.Add(mtreVec3{tdx * twigReach, h * (0.10 + 0.05*rng.Float64()), tdz * twigReach})

			mtreAddTube(bark, []mtreVec3{anchor, twigTip}, []float64{stemR * 0.28, stemR * 0.10}, 5, rng, 0.02, false, true)

			puffR := cr * (0.34 + 0.12*rng.Float64()) * (1.0 - 0.22*ct)
			mtreAddIcospherePuff(foliage, twigTip.Add(mtreVec3{0, puffR * 0.15, 0}), puffR, puffR*0.72, puffR, 1, 0.16, rng)
		}

		// Crown tip puff on each stem.
		tipPuffR := cr * (0.36 + 0.08*rng.Float64())
		if s == 1 {
			tipPuffR *= 0.80
		}
		tipCenter := spine[segs].Add(mtreVec3{0, tipPuffR * 0.45, 0})
		mtreAddIcospherePuff(foliage, tipCenter, tipPuffR, tipPuffR*0.85, tipPuffR, 1, 0.15, rng)
	}
}

func mtreBuildDeadwood(bark *mtreSubmesh, cfg mtreNormalizedOpts, rng *mtreRNG) {
	h := cfg.height
	tr := cfg.trunkRadius
	cr := cfg.crownRadius

	// Twisted bare trunk rising to ~56% height.
	twistDir := rng.Float64() * 2.0 * math.Pi
	const trunkSegs = 7
	trunkTopY := h * 0.56
	spine := make([]mtreVec3, trunkSegs+1)
	radii := make([]float64, trunkSegs+1)
	for i := 0; i <= trunkSegs; i++ {
		t := float64(i) / float64(trunkSegs)
		swirl := twistDir + t*1.9
		wobble := tr * (0.85 * math.Sin(t*math.Pi))
		spine[i] = mtreVec3{
			x: math.Cos(swirl) * wobble,
			y: t * trunkTopY,
			z: math.Sin(swirl) * wobble,
		}
		r := tr * (1.0 - 0.42*t)
		if i == 0 {
			r = tr * 1.38
		}
		radii[i] = math.Max(r, tr*0.42)
	}
	mtreAddTube(bark, spine, radii, 7, rng, 0.09, true, true)

	// Gnarled primary branches splitting into twisted secondary twigs (zero foliage).
	branches := cfg.branches
	sector := (2.0 * math.Pi) / float64(branches)
	baseYaw := rng.Float64() * 2.0 * math.Pi

	for i := 0; i < branches; i++ {
		yaw := baseYaw + (float64(i)+0.15+0.7*rng.Float64())*sector
		dx, dz := math.Cos(yaw), math.Sin(yaw)

		attachIdx := trunkSegs - 2 + (i % 3)
		if attachIdx < 2 {
			attachIdx = 2
		}
		if attachIdx > trunkSegs {
			attachIdx = trunkSegs
		}
		p0 := spine[attachIdx]

		reach := cr * (0.55 + 0.35*rng.Float64())
		targetY := h * (0.82 + 0.18*rng.Float64())
		if i == 0 {
			targetY = h // ensure top reaches full height cleanly
		}

		// 4-point gnarled branch curve.
		perpX, perpZ := -dz, dx
		kink := (rng.Float64()*2.0 - 1.0) * cr * 0.16
		p1 := mtreVec3{
			p0.x + dx*reach*0.35 + perpX*kink*0.5,
			p0.y + (targetY-p0.y)*0.38,
			p0.z + dz*reach*0.35 + perpZ*kink*0.5,
		}
		p2 := mtreVec3{
			p0.x + dx*reach*0.72 - perpX*kink*0.4,
			p0.y + (targetY-p0.y)*0.76,
			p0.z + dz*reach*0.72 - perpZ*kink*0.4,
		}
		p3 := mtreVec3{
			p0.x + dx*reach,
			targetY,
			p0.z + dz*reach,
		}
		bSpine := []mtreVec3{p0, p1, p2, p3}
		bRadii := []float64{tr * 0.42, tr * 0.28, tr * 0.15, tr * 0.05}
		mtreAddTube(bark, bSpine, bRadii, 6, rng, 0.08, false, true)

		// Secondary gnarled twig splitting off mid-branch.
		twigYaw := yaw + (0.55+0.45*rng.Float64())*mtreSign(i)
		tdx, tdz := math.Cos(twigYaw), math.Sin(twigYaw)
		twigLen := reach * (0.42 + 0.22*rng.Float64())
		t1 := p1.Add(mtreVec3{tdx * twigLen * 0.55, (targetY - p1.y) * 0.45, tdz * twigLen * 0.55})
		t2 := p1.Add(mtreVec3{tdx * twigLen, (targetY - p1.y) * 0.82, tdz * twigLen})
		mtreAddTube(bark, []mtreVec3{p1, t1, t2}, []float64{tr * 0.22, tr * 0.12, tr * 0.04}, 5, rng, 0.07, false, true)
	}
}

func mtreSign(i int) float64 {
	if i%2 == 0 {
		return 1.0
	}
	return -1.0
}

// ---------------------------------------------------------------------------
// Procedural mesh primitives
// ---------------------------------------------------------------------------

// mtreAddTube sweeps a closed polygonal ring along spine using parallel-transport frames.
func mtreAddTube(sm *mtreSubmesh, spine []mtreVec3, radii []float64, sides int, rng *mtreRNG, jitter float64, capBottom, capTop bool) {
	nRings := len(spine)
	if nRings < 2 || len(radii) != nRings || sides < 3 {
		return
	}

	// Compute tangents per ring.
	tangents := make([]mtreVec3, nRings)
	for i := 0; i < nRings; i++ {
		switch {
		case i == 0:
			tangents[i] = spine[1].Sub(spine[0]).Norm()
		case i == nRings-1:
			tangents[i] = spine[nRings-1].Sub(spine[nRings-2]).Norm()
		default:
			tangents[i] = spine[i+1].Sub(spine[i-1]).Norm()
		}
	}

	// Parallel-transport frames (R x F = T) so curved trunks/branches do not flip.
	rights := make([]mtreVec3, nRings)
	fwds := make([]mtreVec3, nRings)
	ref := mtreVec3{1, 0, 0}
	if math.Abs(tangents[0].Dot(ref)) > 0.9 {
		ref = mtreVec3{0, 0, 1}
	}
	// Ensure R x F = T: F = T x ref, R = F x T.
	fwds[0] = tangents[0].Cross(ref).Norm()
	rights[0] = fwds[0].Cross(tangents[0]).Norm()

	for i := 1; i < nRings; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		rPrev := rights[i-1]
		// Project previous right onto plane orthogonal to tCur.
		proj := rPrev.Sub(tCur.Scale(rPrev.Dot(tCur)))
		if proj.Len() < 1e-6 {
			axis := tPrev.Cross(tCur)
			if axis.Len() < 1e-6 {
				proj = rPrev
			} else {
				proj = axis
			}
		}
		rights[i] = proj.Norm()
		fwds[i] = tCur.Cross(rights[i]).Norm()
	}

	// Cumulative arc length for V coordinate.
	arcLen := make([]float64, nRings)
	for i := 1; i < nRings; i++ {
		arcLen[i] = arcLen[i-1] + spine[i].Sub(spine[i-1]).Len()
	}
	totalArc := arcLen[nRings-1]
	if totalArc <= 1e-9 {
		totalArc = 1.0
	}

	// Emit side vertices with seam column (sides+1 vertices per ring for clean UV wrap).
	ringBase := make([]uint32, nRings)
	ringPos := make([][]mtreVec3, nRings)
	for i := 0; i < nRings; i++ {
		ringBase[i] = uint32(len(sm.positions))
		ringPos[i] = make([]mtreVec3, sides)
		v := arcLen[i] / totalArc
		for s := 0; s <= sides; s++ {
			var p, n mtreVec3
			if s < sides {
				theta := 2.0 * math.Pi * float64(s) / float64(sides)
				radial := rights[i].Scale(math.Cos(theta)).Add(fwds[i].Scale(math.Sin(theta))).Norm()
				rad := radii[i]
				if jitter > 0 && i > 0 {
					rad *= 1.0 + (rng.Float64()*2.0-1.0)*jitter
				}
				p = spine[i].Add(radial.Scale(rad))
				n = radial
				ringPos[i][s] = p
			} else {
				p = ringPos[i][0]
				n = rights[i]
			}
			u := float64(s) / float64(sides)
			sm.AddVertex(p, n, u, v)
		}
	}

	for i := 0; i < nRings-1; i++ {
		for s := 0; s < sides; s++ {
			v00 := ringBase[i] + uint32(s)
			v10 := v00 + 1
			v01 := ringBase[i+1] + uint32(s)
			v11 := v01 + 1
			sm.AddTri(v00, v10, v11)
			sm.AddTri(v00, v11, v01)
		}
	}

	if capBottom {
		nDown := tangents[0].Scale(-1).Norm()
		cIdx := sm.AddVertex(spine[0], nDown, 0.5, 0.5)
		rim := make([]uint32, sides)
		for s := 0; s < sides; s++ {
			theta := 2.0 * math.Pi * float64(s) / float64(sides)
			rim[s] = sm.AddVertex(ringPos[0][s], nDown, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for s := 0; s < sides; s++ {
			sNext := (s + 1) % sides
			sm.AddTri(cIdx, rim[sNext], rim[s])
		}
	}

	if capTop {
		nUp := tangents[nRings-1].Norm()
		cIdx := sm.AddVertex(spine[nRings-1], nUp, 0.5, 0.5)
		rim := make([]uint32, sides)
		for s := 0; s < sides; s++ {
			theta := 2.0 * math.Pi * float64(s) / float64(sides)
			rim[s] = sm.AddVertex(ringPos[nRings-1][s], nUp, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for s := 0; s < sides; s++ {
			sNext := (s + 1) % sides
			sm.AddTri(cIdx, rim[s], rim[sNext])
		}
	}
}

// mtreAddConeTier emits an irregular stylized evergreen foliage cone tier with an underside cap.
func mtreAddConeTier(sm *mtreSubmesh, center mtreVec3, baseR, topR, height float64, sides int, yaw, droop, irregularity float64, rng *mtreRNG) {
	if sides < 3 || baseR <= 0 || height <= 0 {
		return
	}

	bottomRing := make([]mtreVec3, sides)
	midRing := make([]mtreVec3, sides)
	topRing := make([]mtreVec3, sides)
	apex := mtreVec3{center.x, center.y + height, center.z}

	for s := 0; s < sides; s++ {
		theta := yaw + 2.0*math.Pi*float64(s)/float64(sides)
		ca, sa := math.Cos(theta), math.Sin(theta)
		rJitter := 1.0 + (rng.Float64()*2.0-1.0)*irregularity
		yDroop := -droop * height * (0.4 + 0.6*rng.Float64())

		r0 := baseR * rJitter
		r1 := (baseR*0.52 + topR*0.48) * (1.0 + (rng.Float64()*2.0-1.0)*irregularity*0.6)
		bottomRing[s] = mtreVec3{center.x + ca*r0, center.y + yDroop, center.z + sa*r0}
		midRing[s] = mtreVec3{center.x + ca*r1, center.y + height*0.52, center.z + sa*r1}
		topRing[s] = mtreVec3{center.x + ca*topR, center.y + height, center.z + sa*topR}
	}

	// Build slope triangles with outward normals (computed per-vertex from adjacent faces).
	// Use a dedicated local vertex set for the cone slope so normals are smooth on the slope
	// and crisp at the underside skirt edge.
	nSlopeVerts := 3 * (sides + 1)
	slopePos := make([]mtreVec3, nSlopeVerts)
	slopeUV := make([][2]float64, nSlopeVerts)
	slopeNorm := make([]mtreVec3, nSlopeVerts)
	var slopeTris [][3]int

	for s := 0; s <= sides; s++ {
		sw := s % sides
		u := float64(s) / float64(sides)
		slopePos[s] = bottomRing[sw]
		slopeUV[s] = [2]float64{u, 0.0}
		slopePos[(sides+1)+s] = midRing[sw]
		slopeUV[(sides+1)+s] = [2]float64{u, 0.52}
		if topR > 1e-6 {
			slopePos[2*(sides+1)+s] = topRing[sw]
		} else {
			slopePos[2*(sides+1)+s] = apex
		}
		slopeUV[2*(sides+1)+s] = [2]float64{u, 1.0}
	}

	stride := sides + 1
	for s := 0; s < sides; s++ {
		// Bottom to mid band.
		b0, b1 := s, s+1
		m0, m1 := stride+s, stride+s+1
		t0, t1 := 2*stride+s, 2*stride+s+1

		// Verify outward winding relative to cone center axis.
		slopeTris = append(slopeTris, mtreOrientOutward(slopePos, b0, m0, m1, center))
		slopeTris = append(slopeTris, mtreOrientOutward(slopePos, b0, m1, b1, center))
		if topR > 1e-6 {
			slopeTris = append(slopeTris, mtreOrientOutward(slopePos, m0, t0, t1, center))
			slopeTris = append(slopeTris, mtreOrientOutward(slopePos, m0, t1, m1, center))
		} else {
			slopeTris = append(slopeTris, mtreOrientOutward(slopePos, m0, t0, m1, center))
		}
	}

	for _, tri := range slopeTris {
		p0, p1, p2 := slopePos[tri[0]], slopePos[tri[1]], slopePos[tri[2]]
		fn := p1.Sub(p0).Cross(p2.Sub(p0))
		slopeNorm[tri[0]] = slopeNorm[tri[0]].Add(fn)
		slopeNorm[tri[1]] = slopeNorm[tri[1]].Add(fn)
		slopeNorm[tri[2]] = slopeNorm[tri[2]].Add(fn)
	}
	// Seam vertices share normals for smooth shading across UV seam.
	for row := 0; row < 3; row++ {
		a := row * stride
		b := a + sides
		sum := slopeNorm[a].Add(slopeNorm[b])
		slopeNorm[a] = sum
		slopeNorm[b] = sum
	}

	baseIdx := uint32(len(sm.positions))
	for i := 0; i < nSlopeVerts; i++ {
		n := slopeNorm[i]
		if n.Len() <= 1e-12 {
			n = mtreVec3{0, 1, 0}
		}
		sm.AddVertex(slopePos[i], n, slopeUV[i][0], slopeUV[i][1])
	}
	for _, tri := range slopeTris {
		sm.AddTri(baseIdx+uint32(tri[0]), baseIdx+uint32(tri[1]), baseIdx+uint32(tri[2]))
	}

	// Underside cap facing downward so the cone is closed from below.
	nDown := mtreVec3{0, -1, 0}
	cIdx := sm.AddVertex(center, nDown, 0.5, 0.5)
	rim := make([]uint32, sides)
	for s := 0; s < sides; s++ {
		theta := 2.0 * math.Pi * float64(s) / float64(sides)
		rim[s] = sm.AddVertex(bottomRing[s], nDown, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
	}
	for s := 0; s < sides; s++ {
		sNext := (s + 1) % sides
		// Verify downward winding: (p1-p0) x (p2-p0) should have negative Y.
		p0, p1, p2 := center, bottomRing[s], bottomRing[sNext]
		if p1.Sub(p0).Cross(p2.Sub(p0)).y < 0 {
			sm.AddTri(cIdx, rim[s], rim[sNext])
		} else {
			sm.AddTri(cIdx, rim[sNext], rim[s])
		}
	}
}

func mtreOrientOutward(pos []mtreVec3, a, b, c int, center mtreVec3) [3]int {
	p0, p1, p2 := pos[a], pos[b], pos[c]
	fn := p1.Sub(p0).Cross(p2.Sub(p0))
	mid := p0.Add(p1).Add(p2).Scale(1.0 / 3.0)
	outward := mtreVec3{mid.x - center.x, mid.y - center.y, mid.z - center.z}
	if fn.Dot(outward) < 0 {
		return [3]int{a, c, b}
	}
	return [3]int{a, b, c}
}

// mtreAddIcospherePuff emits an organically displaced low-poly icosphere foliage cluster.
func mtreAddIcospherePuff(sm *mtreSubmesh, center mtreVec3, rx, ry, rz float64, subdiv int, noiseAmp float64, rng *mtreRNG) {
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	verts := []mtreVec3{
		mtreVec3{-1, phi, 0}.Norm(),
		mtreVec3{1, phi, 0}.Norm(),
		mtreVec3{-1, -phi, 0}.Norm(),
		mtreVec3{1, -phi, 0}.Norm(),
		mtreVec3{0, -1, phi}.Norm(),
		mtreVec3{0, 1, phi}.Norm(),
		mtreVec3{0, -1, -phi}.Norm(),
		mtreVec3{0, 1, -phi}.Norm(),
		mtreVec3{phi, 0, -1}.Norm(),
		mtreVec3{phi, 0, 1}.Norm(),
		mtreVec3{-phi, 0, -1}.Norm(),
		mtreVec3{-phi, 0, 1}.Norm(),
	}
	tris := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}

	for step := 0; step < subdiv; step++ {
		midCache := make(map[[2]int]int, len(tris)*2)
		getMid := func(a, b int) int {
			if a > b {
				a, b = b, a
			}
			key := [2]int{a, b}
			if idx, ok := midCache[key]; ok {
				return idx
			}
			m := verts[a].Add(verts[b]).Norm()
			idx := len(verts)
			verts = append(verts, m)
			midCache[key] = idx
			return idx
		}
		next := make([][3]int, 0, len(tris)*4)
		for _, t := range tris {
			ab := getMid(t[0], t[1])
			bc := getMid(t[1], t[2])
			ca := getMid(t[2], t[0])
			next = append(next,
				[3]int{t[0], ab, ca},
				[3]int{t[1], bc, ab},
				[3]int{t[2], ca, bc},
				[3]int{ab, bc, ca},
			)
		}
		tris = next
	}

	// Deterministic smooth 3D trig displacement per puff.
	ph1 := rng.Float64() * 2.0 * math.Pi
	ph2 := rng.Float64() * 2.0 * math.Pi
	ph3 := rng.Float64() * 2.0 * math.Pi

	pos := make([]mtreVec3, len(verts))
	uvs := make([][2]float64, len(verts))
	for i, d := range verts {
		n := math.Sin(d.x*3.1+ph1)*math.Cos(d.y*2.7+ph2) + 0.5*math.Sin(d.z*4.3+ph3)
		disp := 1.0 + noiseAmp*n*0.65
		pos[i] = mtreVec3{
			x: center.x + d.x*rx*disp,
			y: center.y + d.y*ry*disp,
			z: center.z + d.z*rz*disp,
		}
		u := math.Atan2(d.z, d.x)/(2.0*math.Pi) + 0.5
		v := math.Asin(mtreClamp(d.y, -1, 1))/math.Pi + 0.5
		uvs[i] = [2]float64{u, v}
	}

	// Ensure outward winding and accumulate smooth vertex normals.
	norms := make([]mtreVec3, len(verts))
	for ti := range tris {
		tris[ti] = mtreOrientOutward(pos, tris[ti][0], tris[ti][1], tris[ti][2], center)
		t := tris[ti]
		fn := pos[t[1]].Sub(pos[t[0]]).Cross(pos[t[2]].Sub(pos[t[0]]))
		norms[t[0]] = norms[t[0]].Add(fn)
		norms[t[1]] = norms[t[1]].Add(fn)
		norms[t[2]] = norms[t[2]].Add(fn)
	}

	baseIdx := uint32(len(sm.positions))
	for i := range pos {
		n := norms[i]
		if n.Len() <= 1e-12 {
			n = verts[i]
		}
		sm.AddVertex(pos[i], n, uvs[i][0], uvs[i][1])
	}
	for _, t := range tris {
		sm.AddTri(baseIdx+uint32(t[0]), baseIdx+uint32(t[1]), baseIdx+uint32(t[2]))
	}
}

// mtreAddPalmFrond emits an arching V-folded palm leaf blade radiating from origin.
func mtreAddPalmFrond(sm *mtreSubmesh, origin mtreVec3, yaw, length, width, arch, droop float64, segs int, rng *mtreRNG) {
	if segs < 2 {
		segs = 2
	}
	dx, dz := math.Cos(yaw), math.Sin(yaw)
	// Right vector perpendicular to frond direction in XZ plane.
	rx, rz := -dz, dx
	roll := (rng.Float64()*2.0 - 1.0) * 0.14

	// Each cross-section has 3 vertices: left edge, raised center rib, right edge.
	nVerts := (segs + 1) * 3
	pos := make([]mtreVec3, nVerts)
	uvs := make([][2]float64, nVerts)
	norms := make([]mtreVec3, nVerts)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		fwd := t * length
		y := math.Sin(t*math.Pi*0.70)*arch - t*t*droop
		halfW := 0.5 * width * math.Sin(math.Pow(t, 0.65)*math.Pi)
		if i == 0 {
			halfW = width * 0.08
		}
		if i == segs {
			halfW = 0.0
		}
		vFold := halfW * 0.24 // V-ridge height for 3D silhouette

		c := mtreVec3{origin.x + dx*fwd, origin.y + y, origin.z + dz*fwd}
		left := mtreVec3{c.x - rx*halfW, c.y - vFold + roll*halfW, c.z - rz*halfW}
		mid := mtreVec3{c.x, c.y + vFold*0.35, c.z}
		right := mtreVec3{c.x + rx*halfW, c.y - vFold - roll*halfW, c.z + rz*halfW}

		row := i * 3
		pos[row+0] = left
		pos[row+1] = mid
		pos[row+2] = right
		uvs[row+0] = [2]float64{0.0, t}
		uvs[row+1] = [2]float64{0.5, t}
		uvs[row+2] = [2]float64{1.0, t}
	}

	var tris [][3]int
	for i := 0; i < segs; i++ {
		r0 := i * 3
		r1 := (i + 1) * 3
		// Left half of V-blade (upward-facing normal).
		tris = append(tris, mtreOrientUp(pos, r0+0, r0+1, r1+1))
		tris = append(tris, mtreOrientUp(pos, r0+0, r1+1, r1+0))
		// Right half of V-blade (upward-facing normal).
		tris = append(tris, mtreOrientUp(pos, r0+1, r0+2, r1+2))
		tris = append(tris, mtreOrientUp(pos, r0+1, r1+2, r1+1))
	}

	for _, t := range tris {
		fn := pos[t[1]].Sub(pos[t[0]]).Cross(pos[t[2]].Sub(pos[t[0]]))
		norms[t[0]] = norms[t[0]].Add(fn)
		norms[t[1]] = norms[t[1]].Add(fn)
		norms[t[2]] = norms[t[2]].Add(fn)
	}

	baseIdx := uint32(len(sm.positions))
	for i := 0; i < nVerts; i++ {
		n := norms[i]
		if n.Len() <= 1e-12 {
			n = mtreVec3{0, 1, 0}
		}
		sm.AddVertex(pos[i], n, uvs[i][0], uvs[i][1])
	}
	for _, t := range tris {
		sm.AddTri(baseIdx+uint32(t[0]), baseIdx+uint32(t[1]), baseIdx+uint32(t[2]))
	}
}

func mtreOrientUp(pos []mtreVec3, a, b, c int) [3]int {
	fn := pos[b].Sub(pos[a]).Cross(pos[c].Sub(pos[a]))
	if fn.y < 0 {
		return [3]int{a, c, b}
	}
	return [3]int{a, b, c}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & utility helpers
// ---------------------------------------------------------------------------

type mtreRNG struct {
	state uint64
}

func mtreNewRNG(seed int64) *mtreRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtreRNG{state: s}
}

func (r *mtreRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtreRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mtreComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(pos[0].X), float64(pos[0].Y), float64(pos[0].Z)}
	bMax := bMin
	for _, p := range pos[1:] {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	return bMin, bMax
}

func mtreClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mtreCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtreCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtreCleanZero(v[0]), mtreCleanZero(v[1]), mtreCleanZero(v[2])}
}

func mtreIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtreParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mtreSRGBToLinear(float64(r) / 255.0),
		mtreSRGBToLinear(float64(g) / 255.0),
		mtreSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtreSRGBToLinear(c float64) float64 {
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

func mtreWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtree-*.tmp")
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
