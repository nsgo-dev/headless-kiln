package authorsolidify

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorpartjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultWireThickness is the default 3D wireframe strut radius in metres.
	DefaultWireThickness = 0.015
	// DefaultWireSides is the default cross-section side count (4 = square, 6 = hexagonal, 8 = cylindrical).
	DefaultWireSides = 6
	// MinWireSides is the minimum allowed cross-section side count.
	MinWireSides = 3
	// MaxWireSides is the maximum allowed cross-section side count.
	MaxWireSides = 32
	// DefaultWireColor is the default wireframe material sRGB hex colour.
	DefaultWireColor = "#b8c4d0"
	// DefaultWireMetallic is the default wireframe material metallic factor.
	DefaultWireMetallic = 0.6
	// DefaultWireRoughness is the default wireframe material roughness factor.
	DefaultWireRoughness = 0.35
	// DefaultWireEmissive is the default wireframe emissive intensity multiplier.
	DefaultWireEmissive = 0.0
	// DefaultWireJointScale is the default joint hub radius as a multiple of the strut thickness.
	DefaultWireJointScale = 1.18
	// MinWireJointScale and MaxWireJointScale bound the joint hub radius multiple.
	MinWireJointScale = 0.5
	MaxWireJointScale = 3.0

	wireMinArea    = 1e-12
	wireMinEdgeLen = 1e-7
)

// WireframeOptions configures WireframeMesh and WireframeBuilt.
type WireframeOptions struct {
	// Thickness is the strut cross-section radius in metres (must be > 0).
	Thickness float64
	// Sides is the number of sides around each strut cross-section (3..32).
	Sides int
	// SkipDiagonals reconstructs coplanar polygons and skips internal coplanar quad/ngon diagonals.
	SkipDiagonals bool
	// MinAngleDeg filters out internal edges whose dihedral angle is strictly less than MinAngleDeg (0 disables).
	MinAngleDeg float64
	// Joints places spherical joint hubs at every vertex where struts meet to eliminate corner gaps.
	Joints bool
	// Replace replaces the original surface with the wireframe; false keeps the surface and appends a wireframe part.
	Replace bool
	// Color is the sRGB hex colour (#RRGGBB) of the wireframe material.
	Color string
	// Metallic is the PBR metallic factor in [0, 1].
	Metallic float64
	// Roughness is the PBR roughness factor in [0, 1].
	Roughness float64
	// Emissive is the emissive strength multiplier (>= 0) scaled by Color in linear space.
	Emissive float64
	// BoundaryOnly keeps only the open boundary edges, those with one face.
	BoundaryOnly bool
	// JointScale is the joint hub radius as a multiple of Thickness (0 means DefaultWireJointScale).
	JointScale float64
}

// WireframeMetrics holds mesh counts and axis-aligned bounds measured before and after wireframe generation.
type WireframeMetrics struct {
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

// WireframeReport summarizes before/after geometry and wireframe strut/joint counts.
type WireframeReport struct {
	Parts            int              `json:"parts"`
	Before           WireframeMetrics `json:"before"`
	After            WireframeMetrics `json:"after"`
	SourceEdges      int              `json:"sourceEdges"`
	SkippedDiagonals int              `json:"skippedDiagonals"`
	FilteredEdges    int              `json:"filteredEdges"`
	Struts           int              `json:"struts"`
	Joints           int              `json:"joints"`
}

// ParseWireframeColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseWireframeColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("wire: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("wire: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

func (o *WireframeOptions) Normalize() ([3]float32, error) {
	if math.IsNaN(o.Thickness) || math.IsInf(o.Thickness, 0) || o.Thickness < 0 {
		return [3]float32{}, fmt.Errorf("wire: thickness must be > 0, got %v", o.Thickness)
	}
	if o.Thickness == 0 {
		o.Thickness = DefaultWireThickness
	}
	if o.Sides == 0 {
		o.Sides = DefaultWireSides
	}
	if o.Sides < MinWireSides || o.Sides > MaxWireSides {
		return [3]float32{}, fmt.Errorf("wire: sides must be between %d and %d, got %d", MinWireSides, MaxWireSides, o.Sides)
	}
	if math.IsNaN(o.MinAngleDeg) || math.IsInf(o.MinAngleDeg, 0) || o.MinAngleDeg < 0 || o.MinAngleDeg > 180 {
		return [3]float32{}, fmt.Errorf("wire: min-angle must be in [0, 180], got %v", o.MinAngleDeg)
	}
	if math.IsNaN(o.Metallic) || math.IsInf(o.Metallic, 0) || o.Metallic < 0 || o.Metallic > 1 {
		return [3]float32{}, fmt.Errorf("wire: metallic must be in [0, 1], got %v", o.Metallic)
	}
	if math.IsNaN(o.Roughness) || math.IsInf(o.Roughness, 0) || o.Roughness < 0 || o.Roughness > 1 {
		return [3]float32{}, fmt.Errorf("wire: roughness must be in [0, 1], got %v", o.Roughness)
	}
	if math.IsNaN(o.Emissive) || math.IsInf(o.Emissive, 0) || o.Emissive < 0 {
		return [3]float32{}, fmt.Errorf("wire: emissive must be >= 0, got %v", o.Emissive)
	}
	if o.JointScale == 0 {
		o.JointScale = DefaultWireJointScale
	}
	if math.IsNaN(o.JointScale) || o.JointScale < MinWireJointScale || o.JointScale > MaxWireJointScale {
		return [3]float32{}, fmt.Errorf("wire: joint-scale must be in [%g, %g], got %v", MinWireJointScale, MaxWireJointScale, o.JointScale)
	}
	if strings.TrimSpace(o.Color) == "" {
		o.Color = DefaultWireColor
	}
	lin, err := ParseWireframeColor(o.Color)
	if err != nil {
		return [3]float32{}, err
	}
	return lin, nil
}

func makeWireframeMaterial(lin [3]float32, opts WireframeOptions) scenemodel.Material {
	mat := scenemodel.Material{
		Name:      "wireframe",
		BaseColor: math3d.Vec4{X: lin[0], Y: lin[1], Z: lin[2], W: 1},
		Metallic:  float32(opts.Metallic),
		Roughness: float32(opts.Roughness),
	}
	if opts.Emissive > 0 {
		e := float32(opts.Emissive)
		mat.Emissive = math3d.Vec3{X: lin[0] * e, Y: lin[1] * e, Z: lin[2] * e}
	}
	return mat
}

func measureWireframeMesh(m render3d.Mesh) WireframeMetrics {
	tris := len(m.Indices) / 3
	if len(m.Indices) == 0 && len(m.Positions) >= 3 {
		tris = len(m.Positions) / 3
	}
	out := WireframeMetrics{
		Vertices:  len(m.Positions),
		Triangles: tris,
	}
	if len(m.Positions) == 0 {
		return out
	}
	p0 := m.Positions[0]
	mn := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
	mx := mn
	for _, p := range m.Positions[1:] {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		mn[0], mn[1], mn[2] = min(mn[0], x), min(mn[1], y), min(mn[2], z)
		mx[0], mx[1], mx[2] = max(mx[0], x), max(mx[1], y), max(mx[2], z)
	}
	out.BoundsMin = mn
	out.BoundsMax = mx
	return out
}

// WireframeMesh converts a triangle mesh's structural edges into 3D strut and joint-hub geometry.
func WireframeMesh(m render3d.Mesh, opts WireframeOptions) (render3d.Mesh, WireframeReport, error) {
	if _, err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, WireframeReport{}, err
	}
	sm := authorseamrepair.NewSeamMesh(m, nil, nil)
	out, rep := buildWireframeMesh(&sm, []*authormeshchair.SeamMesh{&sm}, opts)
	rep.Parts = 1
	return out, rep, nil
}

// WireframeBuilt applies the 3D wireframe modifier to every visible drawable part of b in place. The parts of an object get one wireframe, which takes the place of them all with opts.Replace.
func WireframeBuilt(b *scenemodel.Built, opts WireframeOptions) (WireframeReport, error) {
	if b == nil {
		return WireframeReport{}, errors.New("wire: nil built scene")
	}
	lin, err := opts.Normalize()
	if err != nil {
		return WireframeReport{}, err
	}

	var maxMeshID, maxMatID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			if p.MeshID > maxMeshID {
				maxMeshID = p.MeshID
			}
			if p.MaterialID > maxMatID {
				maxMatID = p.MaterialID
			}
		}
	}

	wireMat := makeWireframeMaterial(lin, opts)
	wireMatID := maxMatID + 1
	addedMat := false

	var total WireframeReport
	firstBefore := true
	firstAfter := true

	addBefore := func(m WireframeMetrics) {
		total.Before.Vertices += m.Vertices
		total.Before.Triangles += m.Triangles
		if m.Vertices > 0 {
			if firstBefore {
				total.Before.BoundsMin = m.BoundsMin
				total.Before.BoundsMax = m.BoundsMax
				firstBefore = false
			} else {
				total.Before.BoundsMin, total.Before.BoundsMax = unionBounds(total.Before.BoundsMin, total.Before.BoundsMax, m.BoundsMin, m.BoundsMax)
			}
		}
	}
	addAfter := func(m WireframeMetrics) {
		total.After.Vertices += m.Vertices
		total.After.Triangles += m.Triangles
		if m.Vertices > 0 {
			if firstAfter {
				total.After.BoundsMin = m.BoundsMin
				total.After.BoundsMax = m.BoundsMax
				firstAfter = false
			} else {
				total.After.BoundsMin, total.After.BoundsMax = unionBounds(total.After.BoundsMin, total.After.BoundsMax, m.BoundsMin, m.BoundsMax)
			}
		}
	}

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		var pis []int
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) > 0 {
				pis = append(pis, pi)
			}
		}
		if len(pis) == 0 {
			continue
		}
		// The parts of an object are its materials, and an edge where two meet is one edge, so they get one wireframe together.
		sm, surfaces := wireSurfaces(d, pis)
		wireMesh, rep := buildWireframeMesh(sm, surfaces, opts)
		total.Parts += len(pis)
		addBefore(rep.Before)
		total.SourceEdges += rep.SourceEdges
		total.SkippedDiagonals += rep.SkippedDiagonals
		total.FilteredEdges += rep.FilteredEdges
		total.Struts += rep.Struts
		total.Joints += rep.Joints

		if opts.Replace {
			p := &d.Parts[pis[0]]
			p.Mesh = wireMesh
			p.VertexColors = nil
			p.Skin = nil
			p.Material = wireMat
			p.MaterialID = wireMatID
			addedMat = true
			addAfter(rep.After)
			for _, pi := range slices.Backward(pis[1:]) {
				d.Parts = slices.Delete(d.Parts, pi, pi+1)
			}
		} else {
			addAfter(rep.Before)
			if len(wireMesh.Positions) > 0 {
				maxMeshID++
				d.Parts = append(d.Parts, scenemodel.Part{
					Mesh:       wireMesh,
					MeshID:     maxMeshID,
					Material:   wireMat,
					MaterialID: wireMatID,
				})
				addedMat = true
				addAfter(rep.After)
			}
		}
	}

	if opts.Replace {
		if total.Struts == 0 {
			if opts.BoundaryOnly {
				return WireframeReport{}, errors.New("wire: the surface is closed, so it has no boundary edge to turn into a strut")
			}
			return WireframeReport{}, errors.New("wire: no edge is left to turn into a strut")
		}
		// An object whose edges are all left out has no wireframe.
		dropEmptyParts(b)
	}

	if addedMat {
		if int(maxMeshID) > b.Meshes {
			b.Meshes = int(maxMeshID)
		}
		if int(wireMatID) > b.Materials {
			b.Materials = int(wireMatID)
		}
	}
	return total, nil
}

// wireSurfaces joins the parts pis of d into one mesh and gives the surfaces they make up, each with the vertices of the whole and its own triangles.
func wireSurfaces(d *scenemodel.Drawable, pis []int) (*authormeshchair.SeamMesh, []*authormeshchair.SeamMesh) {
	groups := authorpartjoin.Groups(d, pis)
	j := authorpartjoin.Join(d, pis)
	parts := j.TriangleParts()
	sm := &j.Mesh
	sm.Parts = nil
	if len(groups) == 1 {
		return sm, []*authormeshchair.SeamMesh{sm}
	}
	surfaces := make([]*authormeshchair.SeamMesh, len(groups))
	for g, group := range groups {
		sub := *sm
		sub.Tris = nil
		var picked []int
		for ti, t := range sm.Tris {
			if slices.Contains(group, pis[parts[ti]]) {
				sub.Tris = append(sub.Tris, t)
				picked = append(picked, ti)
			}
		}
		sub.Faces = meshfaces.Pick(sm.Faces, len(sm.Tris), picked)
		surfaces[g] = &sub
	}
	return sm, surfaces
}

// buildWireframeMesh makes the struts of sm's edges, each once, leaving out the diagonals of the flat faces of each of surfaces: the faces of two solids that stand on each other share their diagonals, which would pass for edges between them if the two were read as one.
func buildWireframeMesh(sm *authormeshchair.SeamMesh, surfaces []*authormeshchair.SeamMesh, opts WireframeOptions) (render3d.Mesh, WireframeReport) {
	var rep WireframeReport
	rep.Before = WireframeMetrics(measureBevelMetrics(sm))

	if len(sm.Positions) == 0 || len(sm.Tris) == 0 {
		return render3d.Mesh{}, rep
	}

	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	var maxPID uint32
	for _, pid := range posID {
		if pid > maxPID {
			maxPID = pid
		}
	}
	numPos := int(maxPID) + 1
	posP := make([][3]float64, numPos)
	posSeen := make([]bool, numPos)
	for vi, p := range sm.Positions {
		pid := posID[vi]
		if !posSeen[pid] {
			posP[pid] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			posSeen[pid] = true
		}
	}

	// Count all unique undirected triangle edges for reporting.
	rawEdges := make(map[[2]uint32]struct{}, len(sm.Tris)*3/2)
	for _, t := range sm.Tris {
		if _, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]]); area <= wireMinArea {
			continue
		}
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa != pb {
				rawEdges[authormeshchair.U32EdgeKey(pa, pb)] = struct{}{}
			}
		}
	}
	rep.SourceEdges = len(rawEdges)

	// Extract candidate edges and their adjacent face normals.
	edgeNormals := make(map[[2]uint32][][3]float64, len(rawEdges))
	if opts.SkipDiagonals {
		for _, surface := range surfaces {
			faces := reconstructPolygons(surface, posID, posP, nil, nil, false)
			for _, f := range faces {
				n := len(f.pids)
				for k := range n {
					pa, pb := f.pids[k], f.pids[(k+1)%n]
					if pa == pb {
						continue
					}
					e := authormeshchair.U32EdgeKey(pa, pb)
					edgeNormals[e] = append(edgeNormals[e], f.normal)
				}
			}
		}
		if len(rawEdges) > len(edgeNormals) {
			rep.SkippedDiagonals = len(rawEdges) - len(edgeNormals)
		}
	} else {
		for _, t := range sm.Tris {
			fn, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
			if area <= wireMinArea {
				continue
			}
			for k := range 3 {
				pa, pb := posID[t[k]], posID[t[(k+1)%3]]
				if pa == pb {
					continue
				}
				e := authormeshchair.U32EdgeKey(pa, pb)
				edgeNormals[e] = append(edgeNormals[e], fn)
			}
		}
	}

	// Collect candidate edges in deterministic order and apply dihedral min-angle filter.
	candidates := make([][2]uint32, 0, len(edgeNormals))
	for e := range edgeNormals {
		candidates = append(candidates, e)
	}
	slices.SortFunc(candidates, func(a, b [2]uint32) int {
		if a[0] != b[0] {
			if a[0] < b[0] {
				return -1
			}
			return 1
		}
		if a[1] < b[1] {
			return -1
		}
		if a[1] > b[1] {
			return 1
		}
		return 0
	})

	struts := make([][2]uint32, 0, len(candidates))
	vertDeg := make([]int, numPos)
	for _, e := range candidates {
		if vec3Len64(vec3Sub64(posP[e[1]], posP[e[0]])) <= wireMinEdgeLen {
			continue
		}
		if opts.BoundaryOnly && len(edgeNormals[e]) != 1 {
			rep.FilteredEdges++
			continue
		}
		if opts.MinAngleDeg > 0 {
			norms := edgeNormals[e]
			if len(norms) >= 2 {
				maxDeg := maxDihedralAngleDeg(norms)
				if maxDeg+1e-6 < opts.MinAngleDeg {
					rep.FilteredEdges++
					continue
				}
			}
		}
		struts = append(struts, e)
		vertDeg[e[0]]++
		vertDeg[e[1]]++
	}

	if len(struts) == 0 {
		return render3d.Mesh{}, rep
	}

	var wb wireBuilder
	radius := opts.Thickness
	sides := opts.Sides

	for _, e := range struts {
		capA := !opts.Joints || vertDeg[e[0]] <= 1
		capB := !opts.Joints || vertDeg[e[1]] <= 1
		wb.AddStrut(posP[e[0]], posP[e[1]], radius, sides, capA, capB)
	}
	rep.Struts = len(struts)

	if opts.Joints {
		hubR := radius * opts.JointScale
		segLon := min(max(sides, 8), 16)
		segLat := min(max(segLon/2, 4), 8)
		for pid := range numPos {
			if vertDeg[pid] > 0 {
				wb.addJointSphere(posP[pid], hubR, segLon, segLat)
				rep.Joints++
			}
		}
	}

	out := wb.ToMesh()
	if err := authorcore.GenerateGLTFAwareTangents(&out); err != nil {
		out.Tangents = nil
	}
	rep.After = measureWireframeMesh(out)
	return out, rep
}

func maxDihedralAngleDeg(norms [][3]float64) float64 {
	best := 0.0
	for i := range norms {
		for j := i + 1; j < len(norms); j++ {
			d := authormeshchair.Dot64(norms[i], norms[j])
			if d > 1 {
				d = 1
			} else if d < -1 {
				d = -1
			}
			deg := math.Acos(d) * (180.0 / math.Pi)
			if deg > best {
				best = deg
			}
		}
	}
	return best
}

type wireBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *wireBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.normals = append(b.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *wireBuilder) AddTri(i0, i1, i2 uint32) {
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *wireBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

func wireOrthonormalBasis(dir [3]float64) (right, up [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	r := authormeshchair.Cross64(ref, dir)
	rl := vec3Len64(r)
	if rl > 1e-12 {
		right = vec3Scale64(r, 1.0/rl)
	} else {
		right = [3]float64{1, 0, 0}
	}
	u := authormeshchair.Cross64(dir, right)
	ul := vec3Len64(u)
	if ul > 1e-12 {
		up = vec3Scale64(u, 1.0/ul)
	} else {
		up = [3]float64{0, 0, 1}
	}
	return right, up
}

func (b *wireBuilder) AddStrut(pA, pB [3]float64, radius float64, sides int, capA, capB bool) {
	delta := vec3Sub64(pB, pA)
	length := vec3Len64(delta)
	if length <= wireMinEdgeLen {
		return
	}
	dir := vec3Scale64(delta, 1.0/length)
	right, up := wireOrthonormalBasis(dir)

	// Align 4-sided square beams to the cardinal basis planes rather than diamond-rotated.
	baseAngle := 0.0
	if sides == 4 {
		baseAngle = math.Pi / 4.0
	}
	step := 2.0 * math.Pi / float64(sides)
	vLen := length / (2.0 * math.Pi * radius)
	flatShaded := sides <= 6

	ringA := make([][3]float64, sides)
	ringB := make([][3]float64, sides)
	radDir := make([][3]float64, sides)
	for i := range sides {
		ang := baseAngle + float64(i)*step
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := vec3Add64(vec3Scale64(right, ca), vec3Scale64(up, sa))
		radDir[i] = rad
		off := vec3Scale64(rad, radius)
		ringA[i] = vec3Add64(pA, off)
		ringB[i] = vec3Add64(pB, off)
	}

	if flatShaded {
		for i := range sides {
			next := (i + 1) % sides
			u0 := float64(i) / float64(sides)
			u1 := float64(i+1) / float64(sides)

			// Outward flat face normal perpendicular to the side quad.
			midAngle := baseAngle + (float64(i)+0.5)*step
			fn := vec3Add64(vec3Scale64(right, math.Cos(midAngle)), vec3Scale64(up, math.Sin(midAngle)))

			a0 := b.AddVertex(ringA[i], fn, u0, 0)
			a1 := b.AddVertex(ringA[next], fn, u1, 0)
			b1 := b.AddVertex(ringB[next], fn, u1, vLen)
			b0 := b.AddVertex(ringB[i], fn, u0, vLen)
			b.AddTri(a0, a1, b1)
			b.AddTri(a0, b1, b0)
		}
	} else {
		// Smooth cylindrical shading with an explicit seam vertex at i == sides so UVs wrap cleanly.
		idxA := make([]uint32, sides+1)
		idxB := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			k := i % sides
			u := float64(i) / float64(sides)
			idxA[i] = b.AddVertex(ringA[k], radDir[k], u, 0)
			idxB[i] = b.AddVertex(ringB[k], radDir[k], u, vLen)
		}
		for i := range sides {
			b.AddTri(idxA[i], idxA[i+1], idxB[i+1])
			b.AddTri(idxA[i], idxB[i+1], idxB[i])
		}
	}

	if capA {
		nA := vec3Scale64(dir, -1)
		cA := b.AddVertex(pA, nA, 0.5, 0.5)
		capVerts := make([]uint32, sides)
		for i := range sides {
			ang := baseAngle + float64(i)*step
			capVerts[i] = b.AddVertex(ringA[i], nA, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range sides {
			next := (i + 1) % sides
			b.AddTri(cA, capVerts[next], capVerts[i])
		}
	}
	if capB {
		cB := b.AddVertex(pB, dir, 0.5, 0.5)
		capVerts := make([]uint32, sides)
		for i := range sides {
			ang := baseAngle + float64(i)*step
			capVerts[i] = b.AddVertex(ringB[i], dir, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range sides {
			next := (i + 1) % sides
			b.AddTri(cB, capVerts[i], capVerts[next])
		}
	}
}

func (b *wireBuilder) addJointSphere(center [3]float64, radius float64, segLon, segLat int) {
	cols := segLon + 1
	grid := make([]uint32, (segLat+1)*cols)
	for lat := 0; lat <= segLat; lat++ {
		v := float64(lat) / float64(segLat)
		phi := math.Pi * v
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		for lon := 0; lon <= segLon; lon++ {
			u := float64(lon) / float64(segLon)
			theta := 2.0 * math.Pi * u
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			n := [3]float64{nx, ny, nz}
			p := [3]float64{
				center[0] + radius*nx,
				center[1] + radius*ny,
				center[2] + radius*nz,
			}
			grid[lat*cols+lon] = b.AddVertex(p, n, u, v)
		}
	}

	for lat := 0; lat < segLat; lat++ {
		for lon := 0; lon < segLon; lon++ {
			p00 := grid[lat*cols+lon]
			p01 := grid[lat*cols+(lon+1)]
			p10 := grid[(lat+1)*cols+lon]
			p11 := grid[(lat+1)*cols+(lon+1)]
			if lat > 0 {
				b.AddTri(p00, p01, p11)
			}
			if lat < segLat-1 {
				b.AddTri(p00, p11, p10)
			}
		}
	}
}
