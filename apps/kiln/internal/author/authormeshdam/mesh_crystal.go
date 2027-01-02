package authormeshdam

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mcryStyleCluster  = "cluster"
	mcryStyleSpire    = "spire"
	mcryStyleGeode    = "geode"
	mcryStyleOre      = "ore"
	mcryStyleFloating = "floating"

	mcryDefaultHeight       = 1.4
	mcryDefaultShards       = 7
	mcryDefaultSides        = 6
	mcryDefaultCrystalColor = "#4fd4ff"
	mcryDefaultBaseColor    = "#3b3e47"
	mcryDefaultSeed         = int64(1)

	mcryMinShards = 1
	mcryMaxShards = 24
	mcryMinSides  = 4
	mcryMaxSides  = 8
)

// MeshCrystalOptions configures procedural cave crystal, spire, geode, ore node,
// and floating arcane shard mesh generation.
type MeshCrystalOptions struct {
	Style  string
	Height float64
	Shards int
	Sides  int
	Glow   bool
	Base   bool
	// Small grows small crystals about the large ones of a cluster, a spire or a geode with a base.
	Small        bool
	CrystalColor string
	BaseColor    string
	Seed         int64
}

// MeshCrystalReport summarizes a generated crystal GLB asset.
type MeshCrystalReport struct {
	Output       string     `json:"output,omitempty"`
	Style        string     `json:"style"`
	Height       float64    `json:"height"`
	Shards       int        `json:"shards"`
	Sides        int        `json:"sides"`
	Glow         bool       `json:"glow"`
	Base         bool       `json:"base"`
	Small        int        `json:"small"`
	CrystalColor string     `json:"crystalColor"`
	BaseColor    string     `json:"baseColor"`
	Seed         int64      `json:"seed"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	Materials    []string   `json:"materials"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
	Bytes        int        `json:"bytes"`
}

// DefaultMeshCrystalOptions returns the default options for kiln meshcrystal.
func DefaultMeshCrystalOptions() MeshCrystalOptions {
	return MeshCrystalOptions{
		Style:        mcryStyleCluster,
		Height:       mcryDefaultHeight,
		Shards:       mcryDefaultShards,
		Sides:        mcryDefaultSides,
		Glow:         true,
		Base:         true,
		Small:        true,
		CrystalColor: mcryDefaultCrystalColor,
		BaseColor:    mcryDefaultBaseColor,
		Seed:         mcryDefaultSeed,
	}
}

// MeshCrystalStyles returns the supported crystal styles in canonical order.
func MeshCrystalStyles() []string {
	return []string{
		mcryStyleCluster,
		mcryStyleSpire,
		mcryStyleGeode,
		mcryStyleOre,
		mcryStyleFloating,
	}
}

// GenerateMeshCrystalGLB builds a procedural crystal GLB and writes it to outPath.
func GenerateMeshCrystalGLB(outPath string, opts MeshCrystalOptions) (MeshCrystalReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshCrystalReport{}, fmt.Errorf("gen mesh crystal: output path is required")
	}
	glb, rep, err := BuildMeshCrystalGLB(opts)
	if err != nil {
		return MeshCrystalReport{}, err
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return MeshCrystalReport{}, fmt.Errorf("gen mesh crystal: create output dir: %w", err)
		}
	}
	if err := os.WriteFile(outPath, glb, 0o644); err != nil {
		return MeshCrystalReport{}, fmt.Errorf("gen mesh crystal: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// BuildMeshCrystalGLB generates an in-memory multi-material GLB and report.
func BuildMeshCrystalGLB(opts MeshCrystalOptions) ([]byte, MeshCrystalReport, error) {
	norm, cryLin, baseLin, err := mcryValidateOptions(opts)
	if err != nil {
		return nil, MeshCrystalReport{}, err
	}

	rng := rand.New(rand.NewSource(norm.Seed))
	crystalBuf := &mcryBuilder{}
	baseBuf := &mcryBuilder{}

	switch norm.Style {
	case mcryStyleCluster:
		mcryBuildCluster(crystalBuf, baseBuf, norm, rng)
	case mcryStyleSpire:
		mcryBuildSpire(crystalBuf, baseBuf, norm, rng)
	case mcryStyleGeode:
		mcryBuildGeode(crystalBuf, baseBuf, norm, rng)
	case mcryStyleOre:
		mcryBuildOre(crystalBuf, baseBuf, norm, rng)
	case mcryStyleFloating:
		mcryBuildFloating(crystalBuf, baseBuf, norm, rng)
	}

	small := 0
	if norm.Small {
		small = mcryAddSmall(crystalBuf, baseBuf, norm)
	}

	builders := []*mcryBuilder{crystalBuf}
	if norm.Base && len(baseBuf.pos) > 0 {
		builders = append(builders, baseBuf)
	}

	bmin, bmax := mcryNormalizeAndGround(builders, norm.Height)

	crystalMat := scenemodel.Material{
		Name:      "Crystal_Facet",
		BaseColor: cryLin,
		Metallic:  0.15,
		Roughness: 0.14,
	}
	if norm.Style == mcryStyleOre {
		crystalMat.Metallic = 0.72
		crystalMat.Roughness = 0.24
	}
	if norm.Glow {
		const glowScale float32 = 0.65
		crystalMat.Emissive = math3d.Vec3{
			X: cryLin.X * glowScale,
			Y: cryLin.Y * glowScale,
			Z: cryLin.Z * glowScale,
		}
	}

	parts := []scenemodel.Part{
		{
			Mesh:       crystalBuf.ToMesh(),
			MeshID:     0,
			MaterialID: 0,
			Material:   crystalMat,
		},
	}
	matNames := []string{crystalMat.Name}

	if norm.Base && len(baseBuf.pos) > 0 {
		baseMat := scenemodel.Material{
			Name:      "Bedrock_Stone",
			BaseColor: baseLin,
			Metallic:  0.04,
			Roughness: 0.88,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       baseBuf.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   baseMat,
		})
		matNames = append(matNames, baseMat.Name)
	}

	root := scene3d.NewNode("root")
	nodeName := "crystal_" + norm.Style
	node := scene3d.NewNode(nodeName)
	_ = root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return nil, MeshCrystalReport{}, fmt.Errorf("gen mesh crystal: export glb: %w", err)
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}

	rep := MeshCrystalReport{
		Style:        norm.Style,
		Height:       norm.Height,
		Shards:       norm.Shards,
		Sides:        norm.Sides,
		Glow:         norm.Glow,
		Base:         norm.Base,
		Small:        small,
		CrystalColor: norm.CrystalColor,
		BaseColor:    norm.BaseColor,
		Seed:         norm.Seed,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		Materials:    matNames,
		BoundsMin:    bmin,
		BoundsMax:    bmax,
		Bytes:        len(glb),
	}
	return glb, rep, nil
}

func mcryValidateOptions(opts MeshCrystalOptions) (MeshCrystalOptions, math3d.Vec4, math3d.Vec4, error) {
	norm := opts
	norm.Style = strings.ToLower(strings.TrimSpace(norm.Style))
	if norm.Style == "" {
		norm.Style = mcryStyleCluster
	}
	switch norm.Style {
	case mcryStyleCluster, mcryStyleSpire, mcryStyleGeode, mcryStyleOre, mcryStyleFloating:
	default:
		return norm, math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crystal: invalid style %q (expected cluster, spire, geode, ore or floating)", opts.Style)
	}

	if math.IsNaN(norm.Height) || math.IsInf(norm.Height, 0) || norm.Height <= 0 {
		return norm, math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crystal: height must be finite and > 0, got %v", opts.Height)
	}
	if norm.Shards < mcryMinShards || norm.Shards > mcryMaxShards {
		return norm, math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crystal: shards must be in [%d, %d], got %d", mcryMinShards, mcryMaxShards, opts.Shards)
	}
	if norm.Sides < mcryMinSides || norm.Sides > mcryMaxSides {
		return norm, math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh crystal: sides must be in [%d, %d], got %d", mcryMinSides, mcryMaxSides, opts.Sides)
	}

	norm.CrystalColor = strings.TrimSpace(norm.CrystalColor)
	if norm.CrystalColor == "" {
		norm.CrystalColor = mcryDefaultCrystalColor
	}
	cryLin, cryHex, err := mcryParseHexColor(norm.CrystalColor)
	if err != nil {
		return norm, math3d.Vec4{}, math3d.Vec4{}, diag.Usagef("-crystal-color: %v", err)
	}
	norm.CrystalColor = cryHex

	norm.BaseColor = strings.TrimSpace(norm.BaseColor)
	if norm.BaseColor == "" {
		norm.BaseColor = mcryDefaultBaseColor
	}
	baseLin, baseHex, err := mcryParseHexColor(norm.BaseColor)
	if err != nil {
		return norm, math3d.Vec4{}, math3d.Vec4{}, diag.Usagef("-base-color: %v", err)
	}
	norm.BaseColor = baseHex

	return norm, cryLin, baseLin, nil
}

func mcryParseHexColor(s string) (math3d.Vec4, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return math3d.Vec4{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return math3d.Vec4{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	r := mcrySRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mcrySRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mcrySRGBToLinear(float64(v&0xff) / 255.0)
	return math3d.Vec4{X: float32(r), Y: float32(g), Z: float32(b), W: 1}, "#" + strings.ToLower(raw), nil
}

func mcrySRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// mcryBuilder accumulates flat-shaded triangles with crisp per-face outward normals and UVs.
type mcryBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
	// prisms are the crystals added.
	prisms []mcryPrismSpec
}

func (b *mcryBuilder) AddTri(p0, p1, p2 mcryVec3, uv0, uv1, uv2 [2]float32) {
	e1 := mcrySub(p1, p0)
	e2 := mcrySub(p2, p0)
	n := mcryCross(e1, e2)
	nl := mcryLen(n)
	if nl < 1e-9 {
		return
	}
	n = mcryScale(n, 1.0/nl)
	base := uint32(len(b.pos))
	nv := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	b.pos = append(b.pos,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
	)
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		math3d.Vec2{X: uv0[0], Y: uv0[1]},
		math3d.Vec2{X: uv1[0], Y: uv1[1]},
		math3d.Vec2{X: uv2[0], Y: uv2[1]},
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mcryBuilder) AddQuad(p0, p1, p2, p3 mcryVec3, uv0, uv1, uv2, uv3 [2]float32) {
	b.AddTri(p0, p1, p2, uv0, uv1, uv2)
	b.AddTri(p0, p2, p3, uv0, uv2, uv3)
}

func (b *mcryBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

type mcryVec3 struct {
	x, y, z float64
}

func mcryAdd(a, b mcryVec3) mcryVec3 { return mcryVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcrySub(a, b mcryVec3) mcryVec3 { return mcryVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcryScale(a mcryVec3, s float64) mcryVec3 {
	return mcryVec3{a.x * s, a.y * s, a.z * s}
}

func mcryDot(a, b mcryVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mcryCross(a, b mcryVec3) mcryVec3 {
	return mcryVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mcryLen(a mcryVec3) float64 { return math.Sqrt(mcryDot(a, a)) }

func mcryNorm(a mcryVec3) mcryVec3 {
	l := mcryLen(a)
	if l < 1e-12 {
		return mcryVec3{0, 1, 0}
	}
	return mcryScale(a, 1.0/l)
}

type mcryFrame struct {
	origin  mcryVec3
	right   mcryVec3
	axis    mcryVec3
	forward mcryVec3
}

// mcryMakeFrame builds a right-handed orthonormal frame where right x axis = forward.
func mcryMakeFrame(origin, dir mcryVec3, twist float64) mcryFrame {
	axis := mcryNorm(dir)
	ref := mcryVec3{0, 1, 0}
	if math.Abs(axis.y) > 0.94 {
		ref = mcryVec3{1, 0, 0}
	}
	r0 := mcryNorm(mcryCross(axis, ref))
	f0 := mcryCross(r0, axis)
	ct, st := math.Cos(twist), math.Sin(twist)
	right := mcryAdd(mcryScale(r0, ct), mcryScale(f0, st))
	forward := mcryAdd(mcryScale(r0, -st), mcryScale(f0, ct))
	return mcryFrame{
		origin:  origin,
		right:   right,
		axis:    axis,
		forward: forward,
	}
}

func (f mcryFrame) toWorld(x, y, z float64) mcryVec3 {
	return mcryVec3{
		x: f.origin.x + f.right.x*x + f.axis.x*y + f.forward.x*z,
		y: f.origin.y + f.right.y*x + f.axis.y*y + f.forward.y*z,
		z: f.origin.z + f.right.z*x + f.axis.z*y + f.forward.z*z,
	}
}

type mcryPrismSpec struct {
	origin       mcryVec3
	dir          mcryVec3
	twist        float64
	sides        int
	baseRadius   float64
	topRadius    float64
	shaftLen     float64
	tipLen       float64
	botTipLen    float64 // > 0 produces a double-terminated crystal
	asymmetry    float64 // 0..0.35 fractional shoulder height variation + tip offset
	irregularity float64 // 0..0.2 radial facet jitter
}

// mcryAddPrism emits a flat-shaded faceted crystal prism with outward normals and clean UVs.
func mcryAddPrism(b *mcryBuilder, spec mcryPrismSpec, rng *rand.Rand) {
	b.prisms = append(b.prisms, spec)
	n := spec.sides
	f := mcryMakeFrame(spec.origin, spec.dir, spec.twist)

	radJitter := make([]float64, n)
	hJitter := make([]float64, n)
	for i := range n {
		radJitter[i] = 1.0 + (rng.Float64()*2-1)*spec.irregularity
		hJitter[i] = (rng.Float64()*2 - 1) * spec.asymmetry * spec.tipLen * 0.45
	}

	botRing := make([]mcryVec3, n)
	topRing := make([]mcryVec3, n)
	for i := range n {
		ang := 2.0 * math.Pi * float64(i) / float64(n)
		ca, sa := math.Cos(ang), -math.Sin(ang) // CCW from +Y so side normals point outward
		rb := spec.baseRadius * radJitter[i]
		rt := spec.topRadius * radJitter[i]
		botRing[i] = f.toWorld(rb*ca, 0, rb*sa)
		topRing[i] = f.toWorld(rt*ca, spec.shaftLen+hJitter[i], rt*sa)
	}

	tipOffX := (rng.Float64()*2 - 1) * spec.asymmetry * spec.topRadius * 0.45
	tipOffZ := (rng.Float64()*2 - 1) * spec.asymmetry * spec.topRadius * 0.45
	topApex := f.toWorld(tipOffX, spec.shaftLen+spec.tipLen, tipOffZ)

	var botApex mcryVec3
	if spec.botTipLen > 0 {
		botApex = f.toWorld(-tipOffX*0.5, -spec.botTipLen, -tipOffZ*0.5)
	} else {
		botApex = f.toWorld(0, 0, 0)
	}

	for i := range n {
		j := (i + 1) % n
		u0 := float32(i) / float32(n)
		u1 := float32(i+1) / float32(n)
		uMid := (u0 + u1) * 0.5

		// Shaft facet quad.
		b.AddQuad(
			botRing[i], botRing[j], topRing[j], topRing[i],
			[2]float32{u0, 0.2}, [2]float32{u1, 0.2}, [2]float32{u1, 0.78}, [2]float32{u0, 0.78},
		)

		// Top pyramidal termination facet.
		b.AddTri(
			topRing[i], topRing[j], topApex,
			[2]float32{u0, 0.78}, [2]float32{u1, 0.78}, [2]float32{uMid, 1.0},
		)

		// Bottom cap or lower pyramidal termination.
		b.AddTri(
			botRing[j], botRing[i], botApex,
			[2]float32{u1, 0.2}, [2]float32{u0, 0.2}, [2]float32{uMid, 0.0},
		)
	}
}

// mcryAddRock emits a flat-shaded angular faceted rock chunk derived from a subdivided icosahedron.
func mcryAddRock(b *mcryBuilder, center mcryVec3, scale mcryVec3, roughness float64, flatBottomFrac float64, subdiv bool, rng *rand.Rand) {
	verts, faces := mcryIcosphere(subdiv)
	// Deterministic trig noise phases for organic faceted rock faces.
	p1, p2, p3 := rng.Float64()*6.28, rng.Float64()*6.28, rng.Float64()*6.28
	p4, p5, p6 := rng.Float64()*6.28, rng.Float64()*6.28, rng.Float64()*6.28

	world := make([]mcryVec3, len(verts))
	for i, v := range verts {
		n1 := math.Sin(v.x*2.7+p1)*math.Cos(v.y*2.3+p2) + 0.5*math.Sin(v.z*3.1+p3)
		n2 := math.Sin(v.x*5.1+v.z*4.3+p4) * math.Cos(v.y*4.7+p5)
		jitter := 1.0 + roughness*(0.35*n1+0.20*n2+0.15*math.Sin(float64(i)*1.7+p6))
		if jitter < 0.55 {
			jitter = 0.55
		}
		x := v.x * scale.x * jitter
		y := v.y * scale.y * jitter
		z := v.z * scale.z * jitter
		if flatBottomFrac > 0 {
			floorY := -scale.y * flatBottomFrac
			if y < floorY {
				y = floorY
			}
		}
		world[i] = mcryAdd(center, mcryVec3{x, y, z})
	}

	for _, f := range faces {
		a, c0, d := world[f[0]], world[f[1]], world[f[2]]
		// Guarantee outward winding relative to rock center.
		triCenter := mcryScale(mcryAdd(mcryAdd(a, c0), d), 1.0/3.0)
		n := mcryCross(mcrySub(c0, a), mcrySub(d, a))
		if mcryDot(n, mcrySub(triCenter, center)) < 0 {
			c0, d = d, c0
		}
		b.AddTri(a, c0, d, mcrySphereUV(verts[f[0]]), mcrySphereUV(verts[f[1]]), mcrySphereUV(verts[f[2]]))
	}
}

func mcrySphereUV(v mcryVec3) [2]float32 {
	u := 0.5 + math.Atan2(v.z, v.x)/(2.0*math.Pi)
	w := 0.5 - math.Asin(math.Max(-1, math.Min(1, v.y)))/math.Pi
	return [2]float32{float32(u), float32(w)}
}

func mcryIcosphere(subdiv bool) ([]mcryVec3, [][3]int) {
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	raw := []mcryVec3{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	verts := make([]mcryVec3, len(raw))
	for i, v := range raw {
		verts[i] = mcryNorm(v)
	}
	faces := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	if !subdiv {
		return verts, faces
	}

	midCache := make(map[[2]int]int, 60)
	mid := func(a, b int) int {
		if a > b {
			a, b = b, a
		}
		key := [2]int{a, b}
		if idx, ok := midCache[key]; ok {
			return idx
		}
		m := mcryNorm(mcryAdd(verts[a], verts[b]))
		idx := len(verts)
		verts = append(verts, m)
		midCache[key] = idx
		return idx
	}

	next := make([][3]int, 0, len(faces)*4)
	for _, f := range faces {
		ab := mid(f[0], f[1])
		bc := mid(f[1], f[2])
		ca := mid(f[2], f[0])
		next = append(next,
			[3]int{f[0], ab, ca},
			[3]int{f[1], bc, ab},
			[3]int{f[2], ca, bc},
			[3]int{ab, bc, ca},
		)
	}
	return verts, next
}

// mcryBuildCluster builds a classic radiating quartz crystal cluster bursting out of a bedrock mound.
func mcryBuildCluster(cry, base *mcryBuilder, opts MeshCrystalOptions, rng *rand.Rand) {
	if opts.Base {
		mcryAddRock(base, mcryVec3{0, 0.14, 0}, mcryVec3{0.52, 0.24, 0.48}, 0.34, 0.55, true, rng)
	}

	// Dominant central spire.
	tilt := (0.04 + rng.Float64()*0.08)
	az := rng.Float64() * 2 * math.Pi
	mcryAddPrism(cry, mcryPrismSpec{
		origin:       mcryVec3{0, 0.06, 0},
		dir:          mcryVec3{math.Sin(tilt) * math.Cos(az), math.Cos(tilt), math.Sin(tilt) * math.Sin(az)},
		twist:        rng.Float64() * 2 * math.Pi,
		sides:        opts.Sides,
		baseRadius:   0.18,
		topRadius:    0.155,
		shaftLen:     0.88,
		tipLen:       0.36,
		asymmetry:    0.22,
		irregularity: 0.11,
	}, rng)

	// Radiating secondary and tertiary shards using golden-angle spacing.
	const golden = 2.399963229728653
	for i := 1; i < opts.Shards; i++ {
		t := float64(i) / float64(opts.Shards)
		angle := az + float64(i)*golden + (rng.Float64()*2-1)*0.18
		ringR := 0.10 + 0.24*math.Sqrt(t)
		tiltAngle := 0.28 + 0.68*t + (rng.Float64()*2-1)*0.08
		length := 0.85*(1.0-0.52*t) + rng.Float64()*0.14
		radius := 0.135*(1.0-0.46*t) + rng.Float64()*0.02

		origin := mcryVec3{
			x: ringR * math.Cos(angle) * 0.72,
			y: 0.05 + 0.08*(1.0-t),
			z: ringR * math.Sin(angle) * 0.72,
		}
		dir := mcryVec3{
			x: math.Sin(tiltAngle) * math.Cos(angle),
			y: math.Cos(tiltAngle),
			z: math.Sin(tiltAngle) * math.Sin(angle),
		}
		mcryAddPrism(cry, mcryPrismSpec{
			origin:       origin,
			dir:          dir,
			twist:        rng.Float64() * 2 * math.Pi,
			sides:        opts.Sides,
			baseRadius:   radius,
			topRadius:    radius * (0.84 + rng.Float64()*0.12),
			shaftLen:     length * 0.70,
			tipLen:       length * 0.30,
			asymmetry:    0.24,
			irregularity: 0.12,
		}, rng)
	}
}

// mcryBuildSpire builds a tall dramatic cathedral crystal monolith with stepped side-prisms.
func mcryBuildSpire(cry, base *mcryBuilder, opts MeshCrystalOptions, rng *rand.Rand) {
	if opts.Base {
		mcryAddRock(base, mcryVec3{0, 0.12, 0}, mcryVec3{0.42, 0.22, 0.40}, 0.38, 0.55, true, rng)
	}

	// Primary monolith.
	mcryAddPrism(cry, mcryPrismSpec{
		origin:       mcryVec3{0, 0.05, 0},
		dir:          mcryVec3{(rng.Float64()*2 - 1) * 0.03, 1, (rng.Float64()*2 - 1) * 0.03},
		twist:        rng.Float64() * 2 * math.Pi,
		sides:        opts.Sides,
		baseRadius:   0.20,
		topRadius:    0.16,
		shaftLen:     1.12,
		tipLen:       0.46,
		asymmetry:    0.30,
		irregularity: 0.10,
	}, rng)

	if opts.Shards == 1 {
		return
	}

	// Secondary twin monolith slightly offset and leaning gently.
	twinAz := rng.Float64() * 2 * math.Pi
	mcryAddPrism(cry, mcryPrismSpec{
		origin:       mcryVec3{0.15 * math.Cos(twinAz), 0.05, 0.15 * math.Sin(twinAz)},
		dir:          mcryVec3{0.09 * math.Cos(twinAz), 1.0, 0.09 * math.Sin(twinAz)},
		twist:        rng.Float64() * 2 * math.Pi,
		sides:        opts.Sides,
		baseRadius:   0.145,
		topRadius:    0.12,
		shaftLen:     0.86,
		tipLen:       0.36,
		asymmetry:    0.28,
		irregularity: 0.11,
	}, rng)

	// Stepped cathedral side-prisms tightly hugging the monolith at staggered heights.
	const golden = 2.399963229728653
	for i := 2; i < opts.Shards; i++ {
		t := float64(i-1) / float64(opts.Shards)
		az := twinAz + float64(i)*golden
		offsetR := 0.16 + 0.12*t
		lean := 0.04 + 0.12*t
		shaft := 0.78*(1.0-0.55*t) + rng.Float64()*0.10
		tip := 0.24*(1.0-0.40*t) + 0.06
		rad := 0.105*(1.0-0.42*t) + 0.02

		mcryAddPrism(cry, mcryPrismSpec{
			origin:       mcryVec3{offsetR * math.Cos(az), 0.04, offsetR * math.Sin(az)},
			dir:          mcryVec3{lean * math.Cos(az), 1.0, lean * math.Sin(az)},
			twist:        rng.Float64() * 2 * math.Pi,
			sides:        opts.Sides,
			baseRadius:   rad,
			topRadius:    rad * 0.88,
			shaftLen:     shaft,
			tipLen:       tip,
			asymmetry:    0.25,
			irregularity: 0.10,
		}, rng)
	}
}

// The hollow of a geode is a bowl of radius mcryGeodeHollow about a point mcryGeodeMiddle above the ground, which opens along mcryGeodeAxis.
const (
	mcryGeodeHollow = 0.40
	mcryGeodeMiddle = 0.44
)

func mcryGeodeAxis() mcryVec3 { return mcryNorm(mcryVec3{0, 0.76, 0.65}) }

// mcryBuildGeode builds a split-open hollow rocky boulder shell lined inside with dense crystal teeth.
func mcryBuildGeode(cry, base *mcryBuilder, opts MeshCrystalOptions, rng *rand.Rand) {
	outerR := 0.56
	innerR := mcryGeodeHollow
	// Tilt the open cavity forward-upward so the crystal teeth face the viewer.
	cavityFrame := mcryMakeFrame(mcryVec3{0, mcryGeodeMiddle, 0}, mcryGeodeAxis(), 0)

	if opts.Base {
		mcryAddGeodeShell(base, cavityFrame, outerR, innerR, rng)
	}

	// Dense miniature faceted crystal teeth anchored on the inner hemisphere pointing inward.
	const golden = 2.399963229728653
	for i := range opts.Shards {
		// Distribute points evenly across the concave inner bowl (polar angle from bottom pole up to rim).
		frac := (float64(i) + 0.5) / float64(opts.Shards)
		// Polar angle from -axis (bowl floor) toward rim (0 .. 0.42*pi).
		phi := math.Acos(1.0 - 0.82*frac)
		theta := float64(i)*golden + rng.Float64()*0.25

		// Point on inner hemisphere (y <= 0 in cavityFrame, opening faces +y).
		lx := innerR * math.Sin(phi) * math.Cos(theta)
		ly := -innerR * math.Cos(phi)
		lz := innerR * math.Sin(phi) * math.Sin(theta)
		anchor := cavityFrame.toWorld(lx*0.95, ly*0.95, lz*0.95)

		// Point inward toward cavity center with slight organic jitter.
		inward := mcryNorm(mcrySub(cavityFrame.origin, anchor))
		jitter := mcryVec3{
			(rng.Float64()*2 - 1) * 0.16,
			(rng.Float64()*2 - 1) * 0.16,
			(rng.Float64()*2 - 1) * 0.16,
		}
		dir := mcryNorm(mcryAdd(inward, jitter))

		toothLen := 0.16 + rng.Float64()*0.11
		toothRad := 0.055 + rng.Float64()*0.025
		mcryAddPrism(cry, mcryPrismSpec{
			origin:       anchor,
			dir:          dir,
			twist:        rng.Float64() * 2 * math.Pi,
			sides:        opts.Sides,
			baseRadius:   toothRad,
			topRadius:    toothRad * 0.82,
			shaftLen:     toothLen * 0.58,
			tipLen:       toothLen * 0.42,
			asymmetry:    0.18,
			irregularity: 0.10,
		}, rng)
	}
}

// mcryAddGeodeShell constructs a thick hollow hemispherical boulder bowl with jagged rim.
func mcryAddGeodeShell(b *mcryBuilder, f mcryFrame, outerR, innerR float64, rng *rand.Rand) {
	const segs = 14
	const rings = 4
	p1, p2 := rng.Float64()*6.28, rng.Float64()*6.28

	outer := make([][]mcryVec3, rings+1)
	inner := make([][]mcryVec3, rings+1)
	for r := 0; r <= rings; r++ {
		// Latitude from -pi/2 (bowl back/bottom) to 0 (open rim).
		lat := -0.5*math.Pi + 0.5*math.Pi*float64(r)/float64(rings)
		clat, slat := math.Cos(lat), math.Sin(lat)
		outer[r] = make([]mcryVec3, segs)
		inner[r] = make([]mcryVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), -math.Sin(ang)
			rockNoise := 1.0 + 0.11*math.Sin(ang*3+p1)*clat + 0.07*math.Cos(ang*5+p2)
			rimWave := 0.0
			if r == rings {
				rimWave = 0.045 * math.Sin(ang*4+p1)
			}
			ro := outerR * rockNoise
			ri := innerR * (0.96 + 0.05*math.Sin(ang*3+p2))
			ow := f.toWorld(ro*clat*ca, ro*slat+rimWave, ro*clat*sa)
			iw := f.toWorld(ri*clat*ca, ri*slat+rimWave, ri*clat*sa)
			// Flatten underside of outer boulder for stable grounding.
			if ow.y < 0.0 {
				ow.y = 0.0
			}
			outer[r][s] = ow
			inner[r][s] = iw
		}
	}

	// Outer hemisphere shell (outward normals).
	for r := 0; r < rings; r++ {
		v0 := float32(r) / float32(rings)
		v1 := float32(r+1) / float32(rings)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			if r == 0 {
				b.AddTri(
					outer[0][0], outer[1][sn], outer[1][s],
					[2]float32{0.5, 0}, [2]float32{u1, v1}, [2]float32{u0, v1},
				)
			} else {
				b.AddQuad(
					outer[r][s], outer[r][sn], outer[r+1][sn], outer[r+1][s],
					[2]float32{u0, v0}, [2]float32{u1, v0}, [2]float32{u1, v1}, [2]float32{u0, v1},
				)
			}
		}
	}

	// Inner cavity hemisphere (inward-facing normals into the hollow bowl).
	for r := 0; r < rings; r++ {
		v0 := float32(r) / float32(rings)
		v1 := float32(r+1) / float32(rings)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			if r == 0 {
				b.AddTri(
					inner[0][0], inner[1][s], inner[1][sn],
					[2]float32{0.5, 0}, [2]float32{u0, v1}, [2]float32{u1, v1},
				)
			} else {
				b.AddQuad(
					inner[r][sn], inner[r][s], inner[r+1][s], inner[r+1][sn],
					[2]float32{u1, v0}, [2]float32{u0, v0}, [2]float32{u0, v1}, [2]float32{u1, v1},
				)
			}
		}
	}

	// Rim bevel ring bridging outer rim to inner rim.
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		u0 := float32(s) / float32(segs)
		u1 := float32(s+1) / float32(segs)
		b.AddQuad(
			outer[rings][s], outer[rings][sn], inner[rings][sn], inner[rings][s],
			[2]float32{u0, 0.85}, [2]float32{u1, 0.85}, [2]float32{u1, 1.0}, [2]float32{u0, 1.0},
		)
	}
}

// mcryBuildOre builds a rough angular rock outcrop studded with protruding metallic/crystalline ore nuggets.
func mcryBuildOre(cry, base *mcryBuilder, opts MeshCrystalOptions, rng *rand.Rand) {
	rockCenter := mcryVec3{0, 0.36, 0}
	rockScale := mcryVec3{0.62, 0.44, 0.56}
	if opts.Base {
		mcryAddRock(base, rockCenter, rockScale, 0.42, 0.72, true, rng)
		// Secondary angular crag merged into the outcrop.
		mcryAddRock(base, mcryVec3{0.28, 0.24, -0.18}, mcryVec3{0.34, 0.28, 0.32}, 0.40, 0.70, false, rng)
	}

	// Protruding chunky ore nuggets across the upper dome and flanks of the rock.
	const golden = 2.399963229728653
	for i := range opts.Shards {
		frac := (float64(i) + 0.5) / float64(opts.Shards)
		// Upper hemisphere polar angle (0.12*pi .. 0.46*pi).
		phi := 0.10*math.Pi + 0.36*math.Pi*math.Sqrt(frac)
		theta := float64(i)*golden + (rng.Float64()*2-1)*0.22

		nx := math.Sin(phi) * math.Cos(theta)
		ny := math.Cos(phi)
		nz := math.Sin(phi) * math.Sin(theta)

		// Anchor slightly inside rock surface so nuggets burst convincingly out of the vein.
		anchor := mcryVec3{
			x: rockCenter.x + nx*rockScale.x*0.72,
			y: rockCenter.y + ny*rockScale.y*0.72,
			z: rockCenter.z + nz*rockScale.z*0.72,
		}
		dir := mcryNorm(mcryVec3{
			x: nx + (rng.Float64()*2-1)*0.18,
			y: ny + 0.15 + (rng.Float64()*2-1)*0.12,
			z: nz + (rng.Float64()*2-1)*0.18,
		})

		nuggetRad := 0.11 + rng.Float64()*0.06
		nuggetLen := 0.20 + rng.Float64()*0.14
		mcryAddPrism(cry, mcryPrismSpec{
			origin:       anchor,
			dir:          dir,
			twist:        rng.Float64() * 2 * math.Pi,
			sides:        opts.Sides,
			baseRadius:   nuggetRad,
			topRadius:    nuggetRad * (0.78 + rng.Float64()*0.18),
			shaftLen:     nuggetLen * 0.52,
			tipLen:       nuggetLen * 0.48,
			asymmetry:    0.26,
			irregularity: 0.15,
		}, rng)
	}
}

// mcryBuildFloating builds a double-terminated arcane crystal obelisk hovering over a fractured stone base
// with orbiting miniature crystal splinters.
func mcryBuildFloating(cry, base *mcryBuilder, opts MeshCrystalOptions, rng *rand.Rand) {
	if opts.Base {
		// Central cracked stone pedestal.
		mcryAddRock(base, mcryVec3{0, 0.10, 0}, mcryVec3{0.42, 0.16, 0.42}, 0.35, 0.55, true, rng)
		// Fractured stone fragments scattered around the base.
		for k := range 4 {
			ang := float64(k)*math.Pi*0.5 + 0.35 + rng.Float64()*0.3
			dist := 0.38 + rng.Float64()*0.12
			mcryAddRock(base,
				mcryVec3{dist * math.Cos(ang), 0.06, dist * math.Sin(ang)},
				mcryVec3{0.13, 0.08, 0.11},
				0.42, 0.65, false, rng,
			)
		}
	}

	// Hero double-terminated arcane crystal obelisk hovering above the fractured base.
	mcryAddPrism(cry, mcryPrismSpec{
		origin:       mcryVec3{0, 0.62, 0},
		dir:          mcryVec3{(rng.Float64()*2 - 1) * 0.03, 1.0, (rng.Float64()*2 - 1) * 0.03},
		twist:        rng.Float64() * 2 * math.Pi,
		sides:        opts.Sides,
		baseRadius:   0.20,
		topRadius:    0.20,
		shaftLen:     0.44,
		tipLen:       0.38,
		botTipLen:    0.34,
		asymmetry:    0.10,
		irregularity: 0.06,
	}, rng)

	// Orbiting miniature double-terminated crystal splinters.
	if opts.Shards <= 1 {
		return
	}
	orbitCount := opts.Shards - 1
	for i := range orbitCount {
		t := float64(i) / float64(orbitCount)
		ang := t*2.0*math.Pi + rng.Float64()*0.25
		orbitR := 0.36 + 0.14*math.Sin(float64(i)*1.9+0.5)
		orbitY := 0.68 + 0.28*math.Sin(ang+0.6) + (rng.Float64()*2-1)*0.06

		// Tangent + slight outward lean for dynamic arcane orbit feel.
		dir := mcryNorm(mcryVec3{
			x: -math.Sin(ang)*0.32 + math.Cos(ang)*0.18,
			y: 0.90,
			z: math.Cos(ang)*0.32 + math.Sin(ang)*0.18,
		})
		sRad := 0.045 + rng.Float64()*0.025
		sLen := 0.13 + rng.Float64()*0.09
		mcryAddPrism(cry, mcryPrismSpec{
			origin:       mcryVec3{orbitR * math.Cos(ang), orbitY, orbitR * math.Sin(ang)},
			dir:          dir,
			twist:        rng.Float64() * 2 * math.Pi,
			sides:        opts.Sides,
			baseRadius:   sRad,
			topRadius:    sRad * 0.92,
			shaftLen:     sLen * 0.45,
			tipLen:       sLen * 0.45,
			botTipLen:    sLen * 0.38,
			asymmetry:    0.12,
			irregularity: 0.08,
		}, rng)
	}
}

// mcryNormalizeAndGround centers the combined mesh in XZ, grounds minY at 0,
// and uniformly scales it so maxY equals targetHeight.
func mcryNormalizeAndGround(builders []*mcryBuilder, targetHeight float64) ([3]float64, [3]float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)

	for _, b := range builders {
		for _, p := range b.pos {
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

	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5
	spanY := maxY - minY
	scale := 1.0
	if spanY > 1e-9 {
		scale = targetHeight / spanY
	}

	outMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	outMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, b := range builders {
		for i, p := range b.pos {
			nx := (float64(p.X) - cx) * scale
			ny := (float64(p.Y) - minY) * scale
			nz := (float64(p.Z) - cz) * scale
			b.pos[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			fx, fy, fz := float64(b.pos[i].X), float64(b.pos[i].Y), float64(b.pos[i].Z)
			if fx < outMin[0] {
				outMin[0] = fx
			}
			if fy < outMin[1] {
				outMin[1] = fy
			}
			if fz < outMin[2] {
				outMin[2] = fz
			}
			if fx > outMax[0] {
				outMax[0] = fx
			}
			if fy > outMax[1] {
				outMax[1] = fy
			}
			if fz > outMax[2] {
				outMax[2] = fz
			}
		}
	}
	return outMin, outMax
}
