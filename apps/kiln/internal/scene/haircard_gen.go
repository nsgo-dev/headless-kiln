package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Supported modes and hairstyle presets for kiln haircard.
const (
	HairCardModeCards     = "cards"
	HairCardModeFurShells = "fur-shells"

	HairStyleBob      = "bob"
	HairStyleLong     = "long"
	HairStyleSpiky    = "spiky"
	HairStylePonytail = "ponytail"
	HairStyleMohawk   = "mohawk"
)

// Hair-card and fur-shell defaults and bounds.
const (
	DefaultHairCardStrands   = 32
	MaxHairCardStrands       = 1024
	DefaultHairCardSegments  = 8
	MinHairCardSegments      = 2
	MaxHairCardSegments      = 64
	DefaultHairCardSeed      = int64(42)
	DefaultHairCardColor     = "#3b2618"
	DefaultHairCardRoughness = 0.45
	MaxHairCardAtlasTiles    = 16

	DefaultFurShellLayers = 8
	MinFurShellLayers     = 2
	MaxFurShellLayers     = 64
	DefaultFurShellLength = 0.04
)

// HairCardSpec configures procedural real-time game hair-card strip generation.
type HairCardSpec struct {
	Name     string   `json:"name,omitempty"`
	Style    string   `json:"style,omitempty"`
	HeadPath string   `json:"headPath,omitempty"`
	Strands  int      `json:"strands,omitempty"`
	Width    float64  `json:"width,omitempty"`
	Length   float64  `json:"length,omitempty"`
	Segments int      `json:"segments,omitempty"`
	Curl     *float64 `json:"curl,omitempty"`
	Gravity  *float64 `json:"gravity,omitempty"`
	Seed     int64    `json:"seed,omitempty"`
	Color    string   `json:"color,omitempty"`
	// AtlasTiles splits U into that many equal tiles, matching texhaircard -tiles, and gives each strand one of them; 0 or 1 keeps U across the whole texture.
	AtlasTiles int `json:"atlasTiles,omitempty"`
	// AtlasPath is a hair-card atlas PNG or JPEG embedded as the alpha-masked base colour texture.
	AtlasPath string `json:"atlasPath,omitempty"`
}

// HairCardStats summarizes a generated hair-card mesh.
type HairCardStats struct {
	Mode            string  `json:"mode"`
	Style           string  `json:"style"`
	CustomHead      bool    `json:"customHead"`
	Strands         int     `json:"strands"`
	Segments        int     `json:"segments"`
	Width           float64 `json:"width"`
	Length          float64 `json:"length"`
	Curl            float64 `json:"curl"`
	Gravity         float64 `json:"gravity"`
	Seed            int64   `json:"seed"`
	Vertices        int     `json:"vertices"`
	Triangles       int     `json:"triangles"`
	Bounds          Box     `json:"bounds"`
	HasTangents     bool    `json:"hasTangents"`
	HasVertexColors bool    `json:"hasVertexColors"`
	DoubleSided     bool    `json:"doubleSided"`
	AtlasTiles      int     `json:"atlasTiles,omitempty"`
	// TileStrands counts the strands mapped onto each atlas tile.
	TileStrands []int  `json:"tileStrands,omitempty"`
	Atlas       string `json:"atlas,omitempty"`
}

// FurShellSpec configures real-time concentric fur-shell layer generation over an input mesh.
type FurShellSpec struct {
	Name         string  `json:"name,omitempty"`
	Layers       int     `json:"layers,omitempty"`
	Length       float64 `json:"length,omitempty"`
	GravityDroop float64 `json:"gravityDroop,omitempty"`
	Color        string  `json:"color,omitempty"`
}

// FurShellStats summarizes a generated fur-shell mesh.
type FurShellStats struct {
	Mode            string  `json:"mode"`
	Layers          int     `json:"layers"`
	Length          float64 `json:"length"`
	GravityDroop    float64 `json:"gravityDroop"`
	SourceVertices  int     `json:"sourceVertices"`
	SourceTriangles int     `json:"sourceTriangles"`
	Vertices        int     `json:"vertices"`
	Triangles       int     `json:"triangles"`
	Bounds          Box     `json:"bounds"`
	HasTangents     bool    `json:"hasTangents"`
	HasVertexColors bool    `json:"hasVertexColors"`
	DoubleSided     bool    `json:"doubleSided"`
}

// hairRNG is a deterministic splitmix64/xorshift64* PRNG with no global state.
type hairRNG struct {
	state uint64
}

func newHairRNG(seed int64) *hairRNG {
	s := uint64(seed) + 0x9e3779b97f4a7c15
	s = (s ^ (s >> 30)) * 0xbf58476d1ce4e5b9
	s = (s ^ (s >> 27)) * 0x94d049bb133111eb
	s ^= s >> 31
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &hairRNG{state: s}
}

func (r *hairRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

// float64 returns a deterministic value uniformly distributed in [0, 1).
func (r *hairRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

// rangeF returns a deterministic value in [lo, hi).
func (r *hairRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// scalpSurface represents either the default human head ellipsoid or a custom mesh backed by surfaceBVH.
type scalpSurface struct {
	custom     bool
	center     [3]float64
	radii      [3]float64
	meanR      float64
	maxR       float64
	lo, hi     [3]float64
	bvh        *surfaceBVH
	triNormals [][3]float64
}

func newDefaultScalp() *scalpSurface {
	rx, ry, rz := 0.088, 0.112, 0.102
	return &scalpSurface{
		custom: false,
		center: [3]float64{0, 0, 0},
		radii:  [3]float64{rx, ry, rz},
		meanR:  (rx + ry + rz) / 3.0,
		maxR:   max(rx, max(ry, rz)),
		lo:     [3]float64{-rx, -ry, -rz},
		hi:     [3]float64{rx, ry, rz},
	}
}

func newCustomScalp(headPath string) (*scalpSurface, error) {
	verts, tris, err := LoadMeshTriangles(headPath)
	if err != nil {
		return nil, fmt.Errorf("scene: load head mesh %q: %w", headPath, err)
	}
	return newScalpFromTriangles(verts, tris)
}

func newScalpFromTriangles(verts [][3]float64, tris [][3]int32) (*scalpSurface, error) {
	if len(verts) == 0 || len(tris) == 0 {
		return nil, errors.New("scene: head mesh has no triangles")
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range verts {
		for a := range 3 {
			lo[a] = min(lo[a], v[a])
			hi[a] = max(hi[a], v[a])
		}
	}
	center := [3]float64{
		0.5 * (lo[0] + hi[0]),
		0.5 * (lo[1] + hi[1]),
		0.5 * (lo[2] + hi[2]),
	}
	radii := [3]float64{
		max(0.5*(hi[0]-lo[0]), 1e-4),
		max(0.5*(hi[1]-lo[1]), 1e-4),
		max(0.5*(hi[2]-lo[2]), 1e-4),
	}

	bvhTris := make([][3][3]float64, 0, len(tris))
	triNormals := make([][3]float64, 0, len(tris))
	for _, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		n := cross3(sub3(b, a), sub3(c, a))
		l := hcLen(n)
		if l < 1e-12 {
			continue
		}
		n = [3]float64{n[0] / l, n[1] / l, n[2] / l}
		triCent := [3]float64{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3, (a[2] + b[2] + c[2]) / 3}
		if dot3(n, sub3(triCent, center)) < 0 {
			n = [3]float64{-n[0], -n[1], -n[2]}
		}
		bvhTris = append(bvhTris, [3][3]float64{a, b, c})
		triNormals = append(triNormals, n)
	}
	if len(bvhTris) == 0 {
		return nil, errors.New("scene: head mesh has only degenerate triangles")
	}

	return &scalpSurface{
		custom:     true,
		center:     center,
		radii:      radii,
		meanR:      (radii[0] + radii[1] + radii[2]) / 3.0,
		maxR:       max(radii[0], max(radii[1], radii[2])),
		lo:         lo,
		hi:         hi,
		bvh:        newSurfaceBVH(bvhTris),
		triNormals: triNormals,
	}, nil
}

// projectRoot conforms a spherical scalp direction (az, el) onto the head surface with radial offset.
// az = 0 faces +Z (front), az = ±pi faces -Z (back), el = pi/2 is +Y (crown).
func (s *scalpSurface) projectRoot(az, el, offset float64) (pos, normal [3]float64) {
	ce := math.Cos(el)
	dir := [3]float64{ce * math.Sin(az), math.Sin(el), ce * math.Cos(az)}

	if !s.custom {
		p := [3]float64{
			s.center[0] + s.radii[0]*dir[0],
			s.center[1] + s.radii[1]*dir[1],
			s.center[2] + s.radii[2]*dir[2],
		}
		n := hcNormalize([3]float64{
			dir[0] / s.radii[0],
			dir[1] / s.radii[1],
			dir[2] / s.radii[2],
		})
		return hcAddScaled(p, n, offset), n
	}

	// Raycast inward from outside the bounding sphere to find the outermost scalp hit.
	rayOrigin := hcAddScaled(s.center, dir, 3.0*s.maxR)
	rayDir := [3]float64{-dir[0], -dir[1], -dir[2]}
	bestT := math.Inf(1)
	bestTri := int32(-1)
	s.bvh.walk(rayOrigin, rayDir, 0, 6.0*s.maxR, func(ti int32) bool {
		if t, ok := rayTri(rayOrigin, rayDir, &s.bvh.tris[ti]); ok && t > 0 && t < bestT {
			bestT = t
			bestTri = ti
		}
		return true
	})
	if bestTri >= 0 {
		hit := hcAddScaled(rayOrigin, rayDir, bestT)
		n := s.triNormals[bestTri]
		if dot3(n, dir) < 0 {
			n = [3]float64{-n[0], -n[1], -n[2]}
		}
		return hcAddScaled(hit, n, offset), n
	}

	// Fallback: project from the ellipsoid approximation onto the closest BVH triangle.
	probe := [3]float64{
		s.center[0] + s.radii[0]*dir[0],
		s.center[1] + s.radii[1]*dir[1],
		s.center[2] + s.radii[2]*dir[2],
	}
	ti, _ := s.bvh.closest(probe, nil)
	if ti >= 0 {
		t := &s.bvh.tris[ti]
		q, _, _ := closestPointOnTri(probe, t[0], t[1], t[2])
		n := s.triNormals[ti]
		return hcAddScaled(q, n, offset), n
	}
	return hcAddScaled(probe, dir, offset), dir
}

// pushOutside keeps p cleanly outside the scalp surface by at least clearance metres.
func (s *scalpSurface) pushOutside(p [3]float64, clearance float64) ([3]float64, bool) {
	if !s.custom {
		u := [3]float64{
			(p[0] - s.center[0]) / s.radii[0],
			(p[1] - s.center[1]) / s.radii[1],
			(p[2] - s.center[2]) / s.radii[2],
		}
		r := hcLen(u)
		if r < 1e-9 {
			return [3]float64{s.center[0], s.center[1] + s.radii[1] + clearance, s.center[2]}, true
		}
		dir := [3]float64{u[0] / r, u[1] / r, u[2] / r}
		q := [3]float64{
			s.center[0] + s.radii[0]*dir[0],
			s.center[1] + s.radii[1]*dir[1],
			s.center[2] + s.radii[2]*dir[2],
		}
		n := hcNormalize([3]float64{
			dir[0] / s.radii[0],
			dir[1] / s.radii[1],
			dir[2] / s.radii[2],
		})
		signed := dot3(sub3(p, q), n)
		if r < 1.0 || signed < clearance {
			return hcAddScaled(q, n, clearance), true
		}
		return p, false
	}

	ti, dist := s.bvh.closest(p, nil)
	if ti < 0 {
		return p, false
	}
	t := &s.bvh.tris[ti]
	q, _, _ := closestPointOnTri(p, t[0], t[1], t[2])
	n := s.triNormals[ti]
	signed := dot3(sub3(p, q), n)
	if dist < clearance || (signed < 0 && p[1] >= s.lo[1] && dist < 0.75*s.maxR) {
		return hcAddScaled(q, n, clearance), true
	}
	return p, false
}

// isOutside reports whether p lies outside the scalp surface (used in tests and validation).
func (s *scalpSurface) isOutside(p [3]float64, tol float64) bool {
	if !s.custom {
		u := [3]float64{
			(p[0] - s.center[0]) / s.radii[0],
			(p[1] - s.center[1]) / s.radii[1],
			(p[2] - s.center[2]) / s.radii[2],
		}
		return hcLen(u) >= 1.0-tol
	}
	ti, dist := s.bvh.closest(p, nil)
	if ti < 0 {
		return true
	}
	t := &s.bvh.tris[ti]
	q, _, _ := closestPointOnTri(p, t[0], t[1], t[2])
	n := s.triNormals[ti]
	signed := dot3(sub3(p, q), n)
	if signed >= -tol {
		return true
	}
	return p[1] < s.lo[1] || dist >= 0.75*s.maxR
}

type styleDefaults struct {
	widthRatio  float64
	lengthRatio float64
	curl        float64
	gravity     float64
	tipTaper    float64
}

func hairStyleDefaults(style string) (styleDefaults, error) {
	switch style {
	case HairStyleBob:
		return styleDefaults{widthRatio: 0.48, lengthRatio: 2.20, curl: 0.08, gravity: 1.0, tipTaper: 0.14}, nil
	case HairStyleLong:
		return styleDefaults{widthRatio: 0.46, lengthRatio: 4.20, curl: 0.16, gravity: 1.0, tipTaper: 0.10}, nil
	case HairStyleSpiky:
		return styleDefaults{widthRatio: 0.42, lengthRatio: 1.15, curl: 0.0, gravity: 0.12, tipTaper: 0.05}, nil
	case HairStylePonytail:
		return styleDefaults{widthRatio: 0.44, lengthRatio: 3.20, curl: 0.12, gravity: 1.0, tipTaper: 0.09}, nil
	case HairStyleMohawk:
		return styleDefaults{widthRatio: 0.36, lengthRatio: 1.35, curl: 0.0, gravity: 0.08, tipTaper: 0.05}, nil
	default:
		return styleDefaults{}, fmt.Errorf("scene: unsupported hair style %q (want bob, long, spiky, ponytail or mohawk)", style)
	}
}

type strandPlan struct {
	rootPos     [3]float64
	rootNormal  [3]float64
	az          float64
	el          float64
	layer       int
	strandID    float64
	lengthScale float64
	widthScale  float64
	curlPhase   float64
	isTail      bool // ponytail tail strands vs scalp-wrap strands
	tiePoint    [3]float64
}

// BuildHairCards generates layered, curved, tapered game hair-card ribbons draped cleanly over the default head ellipsoid or a custom head mesh (-head) via surfaceBVH. Each vertex colour holds the shader masks (root-to-tip t, strand ID, root AO), not a colour; export with ExportHairGLB, which moves them to HairMaskAttribute.
func BuildHairCards(spec HairCardSpec) (*Scene, HairCardStats, error) {
	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = HairStyleBob
	}
	defs, err := hairStyleDefaults(style)
	if err != nil {
		return nil, HairCardStats{}, err
	}

	strands := spec.Strands
	if strands == 0 {
		strands = DefaultHairCardStrands
	}
	if strands < 1 || strands > MaxHairCardStrands {
		return nil, HairCardStats{}, fmt.Errorf("scene: strands must be between 1 and %d, got %d", MaxHairCardStrands, strands)
	}

	segments := spec.Segments
	if segments == 0 {
		segments = DefaultHairCardSegments
	}
	if segments < MinHairCardSegments || segments > MaxHairCardSegments {
		return nil, HairCardStats{}, fmt.Errorf("scene: segments must be between %d and %d, got %d", MinHairCardSegments, MaxHairCardSegments, segments)
	}

	if math.IsNaN(spec.Width) || math.IsInf(spec.Width, 0) || spec.Width < 0 {
		return nil, HairCardStats{}, fmt.Errorf("scene: width must be finite and >= 0, got %v", spec.Width)
	}
	if math.IsNaN(spec.Length) || math.IsInf(spec.Length, 0) || spec.Length < 0 {
		return nil, HairCardStats{}, fmt.Errorf("scene: length must be finite and >= 0, got %v", spec.Length)
	}

	curl := defs.curl
	if spec.Curl != nil {
		curl = *spec.Curl
	}
	if math.IsNaN(curl) || math.IsInf(curl, 0) || curl < 0 {
		return nil, HairCardStats{}, fmt.Errorf("scene: curl must be finite and >= 0, got %v", curl)
	}

	gravity := defs.gravity
	if spec.Gravity != nil {
		gravity = *spec.Gravity
	}
	if math.IsNaN(gravity) || math.IsInf(gravity, 0) {
		return nil, HairCardStats{}, fmt.Errorf("scene: gravity must be finite, got %v", gravity)
	}

	tiles := spec.AtlasTiles
	if tiles < 0 || tiles > MaxHairCardAtlasTiles {
		return nil, HairCardStats{}, fmt.Errorf("scene: atlas tiles must be between 0 and %d, got %d", MaxHairCardAtlasTiles, tiles)
	}
	atlasPath := strings.TrimSpace(spec.AtlasPath)
	colorStr := spec.Color
	if colorStr == "" {
		colorStr = DefaultHairCardColor
		if atlasPath != "" {
			colorStr = "#ffffff"
		}
	}
	baseColor, err := parseCurveColor(colorStr)
	if err != nil {
		return nil, HairCardStats{}, fmt.Errorf("scene: hair color: %w", err)
	}

	var scalp *scalpSurface
	if strings.TrimSpace(spec.HeadPath) != "" {
		scalp, err = newCustomScalp(spec.HeadPath)
		if err != nil {
			return nil, HairCardStats{}, err
		}
	} else {
		scalp = newDefaultScalp()
	}

	width := spec.Width
	if width == 0 {
		width = scalp.meanR * defs.widthRatio
	}
	length := spec.Length
	if length == 0 {
		length = scalp.meanR * defs.lengthRatio
	}

	rng := newHairRNG(spec.Seed)
	plans := planHairStrands(style, strands, scalp, rng)

	const acrossVerts = 3 // left, arched center, right
	nRings := segments + 1
	totalVerts := len(plans) * nRings * acrossVerts
	totalTris := len(plans) * segments * (acrossVerts - 1) * 2

	positions := make([]math3d.Vec3, 0, totalVerts)
	normals := make([]math3d.Vec3, 0, totalVerts)
	uvs := make([]math3d.Vec2, 0, totalVerts)
	vcolors := make([]math3d.Vec4, 0, totalVerts)
	indices := make([]uint32, 0, totalTris*3)

	boundsMin := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	groom := &HairGroom{Strands: make([]HairStrand, 0, len(plans))}
	for _, plan := range plans {
		spine := traceHairStrand(plan, style, scalp, length*plan.lengthScale, segments, curl, gravity, rng)
		groom.Strands = append(groom.Strands, newHairStrand(spine, width*plan.widthScale, defs.tipTaper, scalp.center))
		emitHairRibbon(
			spine, plan, scalp, width*plan.widthScale, defs.tipTaper,
			&positions, &normals, &uvs, &vcolors, &indices,
			&boundsMin, &boundsMax,
		)
	}

	var tileStrands []int
	if tiles > 1 {
		// Every strand emits nRings*acrossVerts vertices in plan order; its random strandID picks the tile, so the seed decides the layout.
		tileStrands = make([]int, tiles)
		per := nRings * acrossVerts
		for i, plan := range plans {
			tile := min(tiles-1, int(plan.strandID*float64(tiles)))
			tileStrands[tile]++
			for v := i * per; v < (i+1)*per; v++ {
				uvs[v].X = (float32(tile) + uvs[v].X) / float32(tiles)
			}
		}
	}

	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: vcolors,
	}
	if err := regeneratePartTangents(&mesh); err != nil {
		return nil, HairCardStats{}, fmt.Errorf("scene: haircard tangents: %w", err)
	}

	mat := scenemodel.Material{
		BaseColor:   baseColor,
		Roughness:   DefaultHairCardRoughness,
		Metallic:    0,
		DoubleSided: true,
	}
	if atlasPath != "" {
		tex, err := LoadTextureFile(atlasPath)
		if err != nil {
			return nil, HairCardStats{}, fmt.Errorf("scene: hair atlas: %w", err)
		}
		// Clamp, so the outer tiles do not wrap into each other at U 0 and 1.
		tex.Sampler = render3d.SamplerLinearClamp()
		mat.BaseColorTexture = tex
		mat.AlphaMode = render3d.AlphaMask
		mat.AlphaCutoff = 0.5
	}

	nodeName := spec.Name
	if nodeName == "" {
		nodeName = "hair_" + style
	}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, HairCardStats{}, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	sc := &Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: nodeName + "_mat"},
		hairGroom:     groom,
	}
	stats := HairCardStats{
		Mode:            HairCardModeCards,
		Style:           style,
		CustomHead:      scalp.custom,
		Strands:         len(plans),
		Segments:        segments,
		Width:           round6(width),
		Length:          round6(length),
		Curl:            round6(curl),
		Gravity:         round6(gravity),
		Seed:            spec.Seed,
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Bounds:          Box{Min: roundVec(boundsMin), Max: roundVec(boundsMax)},
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(mesh.LinearColors) == len(mesh.Positions),
		DoubleSided:     mat.DoubleSided,
		TileStrands:     tileStrands,
		Atlas:           atlasPath,
	}
	if tiles > 1 {
		stats.AtlasTiles = tiles
	}
	return sc, stats, nil
}

func planHairStrands(style string, count int, scalp *scalpSurface, rng *hairRNG) []strandPlan {
	plans := make([]strandPlan, 0, count)
	const goldenAngle = 2.39996322972865332

	switch style {
	case HairStyleMohawk:
		for i := range count {
			u := 0.5
			if count > 1 {
				u = float64(i) / float64(count-1)
			}
			// Sweep along sagittal arch from forehead hairline (angle ~ 0.35) over crown (pi/2) to nape (pi + 0.12).
			arch := 0.38 + u*(math.Pi-0.25)
			subRow := (i % 3) - 1 // -1, 0, +1
			latOff := float64(subRow) * 0.14 * scalp.radii[0]
			// Direction in YZ plane with slight lateral offset.
			dirY := math.Sin(arch)
			dirZ := math.Cos(arch)
			az := math.Atan2(latOff, dirZ*scalp.radii[2]+1e-6)
			if math.Abs(dirZ) < 1e-4 {
				az = math.Copysign(math.Pi/2, latOff)
			}
			el := math.Asin(max(-0.98, min(0.98, dirY)))
			layer := 0
			if subRow == 0 {
				layer = 2
			} else {
				layer = 1
			}
			offset := (0.008 + float64(layer)*0.012) * scalp.meanR
			pos, nrm := scalp.projectRoot(az, el, offset)
			// Center crest is tallest; front/nape taper slightly for silhouette.
			env := 0.72 + 0.38*math.Sin(u*math.Pi)
			if subRow != 0 {
				env *= 0.78
			}
			plans = append(plans, strandPlan{
				rootPos:     pos,
				rootNormal:  nrm,
				az:          az,
				el:          el,
				layer:       layer,
				strandID:    rng.float64(),
				lengthScale: env * rng.rangeF(0.90, 1.10),
				widthScale:  rng.rangeF(0.85, 1.15),
				curlPhase:   rng.rangeF(0, 2*math.Pi),
			})
		}

	case HairStylePonytail:
		// Tie point positioned behind the upper-back of the head.
		tiePos, tieNrm := scalp.projectRoot(math.Pi, 0.22, 0.10*scalp.meanR)
		tiePoint := hcAddScaled(tiePos, tieNrm, 0.04*scalp.meanR)

		tailCount := max(1, (count*45)/100)
		wrapCount := count - tailCount

		// Scalp wrap strands converging toward the tie point.
		for i := range wrapCount {
			az, el, layer := sampleScalpPoint(i, wrapCount, rng)
			offset := (0.008 + float64(layer)*0.014) * scalp.meanR
			pos, nrm := scalp.projectRoot(az, el, offset)
			plans = append(plans, strandPlan{
				rootPos:     pos,
				rootNormal:  nrm,
				az:          az,
				el:          el,
				layer:       layer,
				strandID:    rng.float64(),
				lengthScale: rng.rangeF(0.95, 1.05),
				widthScale:  rng.rangeF(0.95, 1.20),
				curlPhase:   rng.rangeF(0, 2*math.Pi),
				isTail:      false,
				tiePoint:    tiePoint,
			})
		}

		// Cascading ponytail strands originating from a tight ring around the tie point.
		for i := range tailCount {
			ang := float64(i)*goldenAngle + rng.rangeF(-0.15, 0.15)
			rad := scalp.meanR * (0.06 + 0.10*math.Sqrt((float64(i)+0.5)/float64(tailCount)))
			layer := i % 3
			pos := [3]float64{
				tiePoint[0] + rad*math.Cos(ang),
				tiePoint[1] + rad*math.Sin(ang),
				tiePoint[2] - 0.02*scalp.meanR*float64(layer),
			}
			pos, _ = scalp.pushOutside(pos, 0.02*scalp.meanR)
			nrm := hcNormalize([3]float64{math.Cos(ang) * 0.45, math.Sin(ang)*0.35 + 0.15, -0.85})
			plans = append(plans, strandPlan{
				rootPos:     pos,
				rootNormal:  nrm,
				az:          math.Pi + 0.35*math.Cos(ang),
				el:          0.15 + 0.25*math.Sin(ang),
				layer:       layer,
				strandID:    rng.float64(),
				lengthScale: rng.rangeF(0.82, 1.12),
				widthScale:  rng.rangeF(0.80, 1.10),
				curlPhase:   rng.rangeF(0, 2*math.Pi),
				isTail:      true,
				tiePoint:    tiePoint,
			})
		}

	default:
		// bob, long, spiky: 3-layer Fibonacci-stratified coverage over the scalp dome (excluding face).
		for i := range count {
			az, el, layer := sampleScalpPoint(i, count, rng)
			offset := (0.008 + float64(layer)*0.016) * scalp.meanR
			pos, nrm := scalp.projectRoot(az, el, offset)

			lenScale := rng.rangeF(0.88, 1.12)
			// Shorten front hairline bangs slightly for bob and long so they frame the face.
			if (style == HairStyleBob || style == HairStyleLong) && math.Abs(az) < 0.85 && el < 0.75 {
				lenScale *= 0.62
			}
			// Outer layer strands are slightly narrower and more varied for silhouette breakup.
			wScale := rng.rangeF(0.85, 1.15)
			if layer == 0 {
				wScale *= 1.15
			} else if layer == 2 {
				wScale *= 0.85
			}
			plans = append(plans, strandPlan{
				rootPos:     pos,
				rootNormal:  nrm,
				az:          az,
				el:          el,
				layer:       layer,
				strandID:    rng.float64(),
				lengthScale: lenScale,
				widthScale:  wScale,
				curlPhase:   rng.rangeF(0, 2*math.Pi),
			})
		}
	}
	return plans
}

// sampleScalpPoint deterministically places strand i of count across 3 concentric scalp layers,
// skipping the front face region (|az| < 0.90 && el < 0.48).
func sampleScalpPoint(i, count int, rng *hairRNG) (az, el float64, layer int) {
	const goldenAngle = 2.39996322972865332
	layer = i % 3
	// Stratified elevation from lower nape/sides (el ~ 0.08) up to crown (el ~ 1.46).
	frac := (float64(i) + 0.5) / float64(max(count, 1))
	sinEl := 0.08 + 0.91*frac
	el = math.Asin(max(-0.99, min(0.99, sinEl)))
	az = wrapAnglePi(float64(i)*goldenAngle + rng.rangeF(-0.12, 0.12))

	// Exclude the face zone: remap front-lower roots to the sides/back or higher forehead hairline.
	if math.Abs(az) < 0.92 && el < 0.52 {
		if i%4 == 0 {
			el = 0.54 + rng.rangeF(0.0, 0.25)
		} else {
			sign := 1.0
			if az < 0 {
				sign = -1.0
			}
			az = wrapAnglePi(sign * (0.95 + rng.rangeF(0.0, 1.9)))
		}
	}
	return az, el, layer
}

func traceHairStrand(
	plan strandPlan,
	style string,
	scalp *scalpSurface,
	strandLen float64,
	segments int,
	curl, gravity float64,
	rng *hairRNG,
) [][3]float64 {
	spine := make([][3]float64, segments+1)
	spine[0] = plan.rootPos

	clearance := (0.008 + float64(plan.layer)*0.014) * scalp.meanR

	// Special case: ponytail scalp-wrap strands smoothly hug the scalp from root to tie point.
	if style == HairStylePonytail && !plan.isTail {
		for k := 1; k <= segments; k++ {
			t := float64(k) / float64(segments)
			p := cVecLerp(plan.rootPos, plan.tiePoint, t)
			// Arch slightly outward mid-way before gathering tightly into the tie.
			arch := math.Sin(t*math.Pi) * (0.04 + 0.02*float64(plan.layer)) * scalp.meanR
			p = hcAddScaled(p, hcNormalize(sub3(p, scalp.center)), arch)
			p, _ = scalp.pushOutside(p, clearance)
			spine[k] = p
		}
		return spine
	}

	stepLen := strandLen / float64(segments)
	if stepLen < 1e-6 {
		stepLen = 1e-6
	}

	// Initial tangent direction based on style.
	var dir [3]float64
	switch style {
	case HairStyleSpiky:
		dir = hcNormalize([3]float64{
			plan.rootNormal[0]*0.85 + rng.rangeF(-0.15, 0.15),
			plan.rootNormal[1]*0.85 + 0.35,
			plan.rootNormal[2]*0.85 - 0.18,
		})
	case HairStyleMohawk:
		dir = hcNormalize([3]float64{
			plan.rootNormal[0]*0.35 + rng.rangeF(-0.04, 0.04),
			plan.rootNormal[1]*0.95 + 0.25,
			plan.rootNormal[2] * 0.90,
		})
	case HairStylePonytail:
		// Tail strand: fans out slightly from tie then cascades down and back.
		dir = hcNormalize([3]float64{
			plan.rootNormal[0] * 0.55,
			plan.rootNormal[1]*0.40 + 0.15,
			-0.75,
		})
	default:
		// bob / long: emerge radially + slightly outward/back from face, then drape down.
		sideSweep := 0.0
		if math.Abs(plan.az) < 1.15 {
			sideSweep = math.Copysign(0.32, plan.az)
			if plan.az == 0 {
				sideSweep = 0.32
			}
		}
		dir = hcNormalize([3]float64{
			plan.rootNormal[0]*0.65 + sideSweep,
			plan.rootNormal[1]*0.35 - 0.15,
			plan.rootNormal[2]*0.65 - 0.12,
		})
	}

	gravVec := [3]float64{0, -1, 0}
	curlFreq := 2.0 * math.Pi * rng.rangeF(1.2, 2.2)

	for k := 1; k <= segments; k++ {
		t := float64(k) / float64(segments)

		// Apply gravity pull along -Y.
		gPull := gravity * (0.28 + 0.65*t)
		if style == HairStyleSpiky || style == HairStyleMohawk {
			gPull = gravity * (0.12 * t)
		}
		nextDir := hcAddScaled(dir, gravVec, gPull)

		// Bob curls gently inward near the tips to form a clean chin-length silhouette.
		if style == HairStyleBob && t > 0.65 {
			toCenterXZ := hcNormalize([3]float64{
				scalp.center[0] - spine[k-1][0],
				0,
				scalp.center[2] - spine[k-1][2],
			})
			nextDir = hcAddScaled(nextDir, toCenterXZ, 0.28*(t-0.65)/0.35)
		}

		// Optional helical/S-wave curl orthogonal to the strand direction.
		if curl > 0 {
			lat := cross3(nextDir, [3]float64{0, 1, 0})
			if hcLen(lat) < 1e-5 {
				lat = cross3(nextDir, [3]float64{1, 0, 0})
			}
			lat = hcNormalize(lat)
			out := hcNormalize(cross3(lat, nextDir))
			amp := curl * (0.25 + 0.75*t)
			ang := t*curlFreq + plan.curlPhase
			nextDir = hcAddScaled(nextDir, lat, amp*math.Sin(ang))
			nextDir = hcAddScaled(nextDir, out, amp*0.55*math.Cos(ang))
		}

		nextDir = hcNormalize(nextDir)
		p := hcAddScaled(spine[k-1], nextDir, stepLen)
		p, pushed := scalp.pushOutside(p, clearance)
		spine[k] = p

		// Update tangent from the realized segment so the strand glides smoothly over the scalp.
		seg := sub3(spine[k], spine[k-1])
		if hcLen(seg) > 1e-7 {
			if pushed {
				dir = hcNormalize(seg)
			} else {
				dir = nextDir
			}
		}
	}
	return spine
}

func emitHairRibbon(
	spine [][3]float64,
	plan strandPlan,
	scalp *scalpSurface,
	width, tipTaper float64,
	positions, normals *[]math3d.Vec3,
	uvs *[]math3d.Vec2,
	vcolors *[]math3d.Vec4,
	indices *[]uint32,
	boundsMin, boundsMax *Vec,
) {
	n := len(spine)
	if n < 2 {
		return
	}
	baseVert := uint32(len(*positions))
	const across = 3
	uCoords := [across]float64{0.0, 0.5, 1.0}
	xOffsets := [across]float64{-0.5, 0.0, 0.5}
	archOffsets := [across]float64{0.0, 0.16, 0.0}
	edgeTilts := [across]float64{-0.22, 0.0, 0.22}

	var prevW [3]float64
	hasPrevW := false

	for k := range n {
		t := float64(k) / float64(n-1)

		// Spine tangent T.
		var T [3]float64
		switch {
		case k == 0:
			T = sub3(spine[1], spine[0])
		case k == n-1:
			T = sub3(spine[n-1], spine[n-2])
		default:
			T = sub3(spine[k+1], spine[k-1])
		}
		if hcLen(T) < 1e-9 {
			T = [3]float64{0, -1, 0}
		} else {
			T = hcNormalize(T)
		}

		// Outward canopy direction O from head center.
		O := sub3(spine[k], scalp.center)
		if hcLen(O) < 1e-9 {
			O = plan.rootNormal
		} else {
			O = hcNormalize(O)
		}

		// Ribbon width vector W perpendicular to T and O so the card faces outward.
		W := cross3(T, O)
		if hcLen(W) < 1e-5 {
			if hasPrevW {
				// Gram-Schmidt previous W against T.
				W = hcAddScaled(prevW, T, -dot3(prevW, T))
			}
			if hcLen(W) < 1e-5 {
				ref := [3]float64{1, 0, 0}
				if math.Abs(dot3(T, ref)) > 0.9 {
					ref = [3]float64{0, 0, 1}
				}
				W = cross3(T, ref)
			}
		}
		W = hcNormalize(W)
		if hasPrevW && dot3(W, prevW) < 0 {
			W = [3]float64{-W[0], -W[1], -W[2]}
		}
		prevW = W
		hasPrevW = true

		// Geometric ribbon normal Ngeom = W x T, oriented outward toward O.
		Ngeom := hcNormalize(cross3(W, T))
		if dot3(Ngeom, O) < 0 {
			W = [3]float64{-W[0], -W[1], -W[2]}
			prevW = W
			Ngeom = [3]float64{-Ngeom[0], -Ngeom[1], -Ngeom[2]}
		}

		// Outward canopy-blended smooth normal.
		Ncanopy := hcNormalize([3]float64{
			0.45*Ngeom[0] + 0.55*O[0],
			0.45*Ngeom[1] + 0.55*O[1],
			0.45*Ngeom[2] + 0.55*O[2],
		})

		// Smooth width taper: slightly tucked at root, full at mid, tapered cleanly at tip.
		wFactor := strandWidthProfile(t, tipTaper)
		curWidth := width * wFactor

		// Root AO mask in the third channel: darker at scalp root & inner layer, brighter toward tips.
		aoRoot := 0.25 + 0.75*smoothstep01(0.0, 0.45, t)
		aoLayer := 0.80 + 0.10*float64(plan.layer)
		ao := max(0.0, min(1.0, aoRoot*aoLayer))

		for j := range across {
			px := spine[k][0] + W[0]*(xOffsets[j]*curWidth) + Ngeom[0]*(archOffsets[j]*curWidth)
			py := spine[k][1] + W[1]*(xOffsets[j]*curWidth) + Ngeom[1]*(archOffsets[j]*curWidth)
			pz := spine[k][2] + W[2]*(xOffsets[j]*curWidth) + Ngeom[2]*(archOffsets[j]*curWidth)

			nrm := hcNormalize([3]float64{
				Ncanopy[0] + W[0]*edgeTilts[j],
				Ncanopy[1] + W[1]*edgeTilts[j],
				Ncanopy[2] + W[2]*edgeTilts[j],
			})

			*positions = append(*positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			*normals = append(*normals, math3d.Vec3{X: float32(nrm[0]), Y: float32(nrm[1]), Z: float32(nrm[2])})
			*uvs = append(*uvs, math3d.Vec2{X: float32(uCoords[j]), Y: float32(t)})
			*vcolors = append(*vcolors, math3d.Vec4{
				X: float32(t),
				Y: float32(plan.strandID),
				Z: float32(ao),
				W: 1.0,
			})

			expandBounds(boundsMin, boundsMax, [3]float64{px, py, pz})
		}
	}

	// Stitch quads along the ribbon.
	// With W = T x O and N = W x T, triangles (v00, v01, v11) and (v00, v11, v10) have CCW normal +N.
	for k := 0; k < n-1; k++ {
		row0 := baseVert + uint32(k*across)
		row1 := baseVert + uint32((k+1)*across)
		for j := 0; j < across-1; j++ {
			v00 := row0 + uint32(j)
			v01 := row0 + uint32(j+1)
			v10 := row1 + uint32(j)
			v11 := row1 + uint32(j+1)
			*indices = append(*indices, v00, v01, v11, v00, v11, v10)
		}
	}
}

func strandWidthProfile(t, tipTaper float64) float64 {
	// Root swell from 0.85 -> 1.0 over t in [0, 0.2], then smooth cosine taper to tipTaper at t=1.
	if t < 0.2 {
		u := t / 0.2
		return 0.85 + 0.15*(u*(2-u))
	}
	u := (t - 0.2) / 0.8
	smooth := 0.5 * (1.0 + math.Cos(u*math.Pi))
	return tipTaper + (1.0-tipTaper)*smooth
}

// BuildFurShells generates N concentric offset shell layers over src, pushed outward along
// welded smooth vertex normals by (i/(N-1))*length with optional quadratic -Y gravity droop,
// preserving UV0 and baking the shell masks (R=h, G=1-h, B=root AO, A=1) into the vertex colours for real-time shell fur shaders; export with ExportHairGLB, which moves them to HairMaskAttribute.
func BuildFurShells(src *Scene, spec FurShellSpec) (*Scene, FurShellStats, error) {
	if src == nil || src.Built == nil {
		return nil, FurShellStats{}, errors.New("scene: nil source scene for fur shells")
	}
	layers := spec.Layers
	if layers == 0 {
		layers = DefaultFurShellLayers
	}
	if layers < MinFurShellLayers || layers > MaxFurShellLayers {
		return nil, FurShellStats{}, fmt.Errorf("scene: fur-shell layers must be between %d and %d, got %d", MinFurShellLayers, MaxFurShellLayers, layers)
	}
	length := spec.Length
	if length == 0 {
		length = DefaultFurShellLength
	}
	if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
		return nil, FurShellStats{}, fmt.Errorf("scene: fur-shell length must be positive, got %v", length)
	}
	if math.IsNaN(spec.GravityDroop) || math.IsInf(spec.GravityDroop, 0) {
		return nil, FurShellStats{}, fmt.Errorf("scene: gravity-droop must be finite, got %v", spec.GravityDroop)
	}

	var colorOverride *math3d.Vec4
	if strings.TrimSpace(spec.Color) != "" {
		c, err := parseCurveColor(spec.Color)
		if err != nil {
			return nil, FurShellStats{}, fmt.Errorf("scene: fur color: %w", err)
		}
		colorOverride = &c
	}

	// Pass 1: collect visible parts in world space and accumulate area-weighted smooth normals
	// by quantized world position so UV/hard-edge seams extrude seamlessly without splitting.
	type sourcePart struct {
		worldPos []math3d.Vec3
		uvs      []math3d.Vec2
		indices  []uint32
		mat      scenemodel.Material
		matName  string
	}
	var parts []sourcePart
	smoothAccum := make(map[quantVert][3]float64)
	srcVerts := 0
	srcTris := 0

	var jm []math3d.Mat4
	for _, d := range src.Built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			world := partWorldPositions(d, pi, &jm)
			if len(world) == 0 {
				continue
			}
			idxs := p.Mesh.Indices
			if len(idxs) < 3 {
				nTri := len(world) / 3
				if nTri == 0 {
					continue
				}
				idxs = make([]uint32, nTri*3)
				for i := range idxs {
					idxs[i] = uint32(i)
				}
			}

			for t := 0; t+2 < len(idxs); t += 3 {
				i0, i1, i2 := idxs[t], idxs[t+1], idxs[t+2]
				if int(i0) >= len(world) || int(i1) >= len(world) || int(i2) >= len(world) {
					continue
				}
				p0 := [3]float64{float64(world[i0].X), float64(world[i0].Y), float64(world[i0].Z)}
				p1 := [3]float64{float64(world[i1].X), float64(world[i1].Y), float64(world[i1].Z)}
				p2 := [3]float64{float64(world[i2].X), float64(world[i2].Y), float64(world[i2].Z)}
				fn := cross3(sub3(p1, p0), sub3(p2, p0)) // area-weighted face normal
				for _, idx := range [3]uint32{i0, i1, i2} {
					k := quantizeWorld(world[idx])
					acc := smoothAccum[k]
					acc[0] += fn[0]
					acc[1] += fn[1]
					acc[2] += fn[2]
					smoothAccum[k] = acc
				}
			}

			matName := ""
			if src.MaterialNames != nil {
				matName = src.MaterialNames[p.MaterialID]
			}
			parts = append(parts, sourcePart{
				worldPos: world,
				uvs:      p.Mesh.UVs,
				indices:  idxs,
				mat:      p.Material,
				matName:  matName,
			})
			srcVerts += len(world)
			srcTris += len(idxs) / 3
		}
	}
	if len(parts) == 0 || srcTris == 0 {
		return nil, FurShellStats{}, errors.New("scene: source mesh has no visible triangles for fur shells")
	}

	// Normalize welded smooth vertex normals.
	smoothNorm := make(map[quantVert][3]float64, len(smoothAccum))
	for k, acc := range smoothAccum {
		if hcLen(acc) > 1e-12 {
			smoothNorm[k] = hcNormalize(acc)
		} else {
			smoothNorm[k] = [3]float64{0, 1, 0}
		}
	}

	// Pass 2: extrude N concentric shell layers per source part.
	nodeName := spec.Name
	if nodeName == "" {
		nodeName = "fur_shells"
	}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, FurShellStats{}, err
	}

	outParts := make([]scenemodel.Part, 0, len(parts))
	matNames := make(map[uint32]string, len(parts))
	totalVerts := 0
	totalTris := 0
	allTangents := true
	boundsMin := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for pi, sp := range parts {
		nSrcV := len(sp.worldPos)
		nSrcI := len(sp.indices)
		hasUV := len(sp.uvs) == nSrcV

		positions := make([]math3d.Vec3, 0, nSrcV*layers)
		normals := make([]math3d.Vec3, 0, nSrcV*layers)
		uvs := make([]math3d.Vec2, 0, nSrcV*layers)
		vcolors := make([]math3d.Vec4, 0, nSrcV*layers)
		indices := make([]uint32, 0, nSrcI*layers)

		// Precompute per-vertex smooth normal and fallback UV if source lacks UV0.
		vNorms := make([][3]float64, nSrcV)
		vUVs := make([]math3d.Vec2, nSrcV)
		for vi, wp := range sp.worldPos {
			n, ok := smoothNorm[quantizeWorld(wp)]
			if !ok {
				n = [3]float64{0, 1, 0}
			}
			vNorms[vi] = n
			if hasUV {
				vUVs[vi] = sp.uvs[vi]
			} else {
				u := 0.5 + math.Atan2(n[0], n[2])/(2*math.Pi)
				v := 0.5 - math.Asin(max(-1.0, min(1.0, n[1])))/math.Pi
				vUVs[vi] = math3d.Vec2{X: float32(u), Y: float32(v)}
			}
		}

		for li := range layers {
			h := float64(li) / float64(layers-1)
			offset := h * length
			droopY := -spec.GravityDroop * h * h
			taperMask := 1.0 - h
			rootAO := 0.25 + 0.75*h
			vc := math3d.Vec4{
				X: float32(h),
				Y: float32(taperMask),
				Z: float32(rootAO),
				W: 1.0,
			}

			base := uint32(len(positions))
			for vi, wp := range sp.worldPos {
				n := vNorms[vi]
				px := float64(wp.X) + n[0]*offset
				py := float64(wp.Y) + n[1]*offset + droopY
				pz := float64(wp.Z) + n[2]*offset

				positions = append(positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
				normals = append(normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
				uvs = append(uvs, vUVs[vi])
				vcolors = append(vcolors, vc)
				expandBounds(&boundsMin, &boundsMax, [3]float64{px, py, pz})
			}

			for _, idx := range sp.indices {
				indices = append(indices, base+idx)
			}
		}

		mesh := render3d.Mesh{
			Positions:    positions,
			Normals:      normals,
			UVs:          uvs,
			Indices:      indices,
			LinearColors: vcolors,
		}
		if err := regeneratePartTangents(&mesh); err != nil {
			return nil, FurShellStats{}, fmt.Errorf("scene: fur-shell tangents: %w", err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			allTangents = false
		}

		mat := sp.mat
		mat.DoubleSided = true
		if colorOverride != nil {
			mat.BaseColor = *colorOverride
		}
		matID := uint32(pi + 1)
		mName := sp.matName
		if mName == "" {
			mName = fmt.Sprintf("%s_mat_%d", nodeName, matID)
		}
		matNames[matID] = mName

		outParts = append(outParts, scenemodel.Part{
			Mesh:         mesh,
			MeshID:       matID,
			MaterialID:   matID,
			Material:     mat,
			VertexColors: vcolors,
		})
		totalVerts += len(positions)
		totalTris += len(indices) / 3
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  outParts,
		}},
		Meshes:    len(outParts),
		Materials: len(outParts),
	}
	sc := &Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := FurShellStats{
		Mode:            HairCardModeFurShells,
		Layers:          layers,
		Length:          round6(length),
		GravityDroop:    round6(spec.GravityDroop),
		SourceVertices:  srcVerts,
		SourceTriangles: srcTris,
		Vertices:        totalVerts,
		Triangles:       totalTris,
		Bounds:          Box{Min: roundVec(boundsMin), Max: roundVec(boundsMax)},
		HasTangents:     allTangents,
		HasVertexColors: true,
		DoubleSided:     true,
	}
	return sc, stats, nil
}

func hcLen(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func hcNormalize(v [3]float64) [3]float64 {
	l := hcLen(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func hcAddScaled(a, b [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] + b[0]*s, a[1] + b[1]*s, a[2] + b[2]*s}
}

func wrapAnglePi(a float64) float64 {
	a = math.Mod(a+math.Pi, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a - math.Pi
}

func smoothstep01(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := max(0.0, min(1.0, (x-edge0)/(edge1-edge0)))
	return t * t * (3.0 - 2.0*t)
}

func expandBounds(lo, hi *Vec, p [3]float64) {
	for a := range 3 {
		if p[a] < lo[a] {
			lo[a] = p[a]
		}
		if p[a] > hi[a] {
			hi[a] = p[a]
		}
	}
}

func roundVec(v Vec) Vec {
	return Vec{round6(v[0]), round6(v[1]), round6(v[2])}
}
