package sceneobject

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

const (
	// DefaultDecalSubdiv is the default grid subdivision count (N x N quads).
	DefaultDecalSubdiv = 16
	// MaxDecalSubdiv caps grid subdivision to keep memory and raycasts bounded.
	MaxDecalSubdiv = 256
	// DefaultDecalOffset is the default surface lift in metres to prevent Z-fighting.
	DefaultDecalOffset = 0.002
	// DefaultDecalSize is the default decal width and height in metres.
	DefaultDecalSize = 0.5
)

// DecalOptions controls Blender-style curved-surface mesh decal projection.
type DecalOptions struct {
	// Name is the node and material name for the decal part (default "decal").
	Name string
	// Pos is the projector origin in world metres.
	Pos [3]float64
	// HasPos reports whether Pos was explicitly provided; when false, the projector
	// is placed in front of the target bounding box along +Z.
	HasPos bool
	// Dir is the projection direction vector.
	Dir [3]float64
	// HasDir reports whether Dir was explicitly provided; when false, the projector
	// aims from Pos toward the target bounding box center.
	HasDir bool
	// AlignNormal aligns the projection direction to the negated target surface
	// normal at the center hit point (or closest surface point if the probe misses).
	AlignNormal bool
	// Size is the decal width and height in metres (default 0.5 x 0.5).
	Size [2]float64
	// RotDeg rolls the decal counter-clockwise in degrees around the projection axis.
	RotDeg float64
	// Subdiv is the N x N quad grid subdivision count (default 16, range 1..256).
	Subdiv int
	// Offset lifts each projected vertex outward along the interpolated target
	// surface normal in metres (default 0.002 when OffsetSet is false).
	Offset    float64
	OffsetSet bool
	// Depth is the maximum distance in metres from the hit plane before clipping
	// overhang triangles. Zero defaults to max(width, height).
	Depth float64
	// TexturePath loads a PNG or JPEG decal sticker texture (with alpha blend).
	TexturePath string
	// Texture optionally supplies an in-memory decal texture directly (takes precedence over TexturePath).
	Texture *scenemodel.Texture
	// ColorHex sets an optional sRGB base color (#rrggbb or #rrggbbaa).
	ColorHex string
	// DecalOnly exports only the conformed decal mesh without the target mesh.
	DecalOnly bool
	// MaxAngle drops grid hits whose surface normal turns more than MaxAngle degrees from the reversed projection direction, so the decal does not smear over steep or back-facing faces; zero keeps every hit.
	MaxAngle float64
}

// DecalBounds is the world-space axis-aligned bounding box of the generated decal mesh.
type DecalBounds struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// DecalReport summarizes the projected decal geometry and placement.
type DecalReport struct {
	Name          string      `json:"name"`
	HitVertices   int         `json:"hitVertices"`
	AngleRejected int         `json:"angleRejected,omitempty"`
	TotalVertices int         `json:"totalVertices"`
	Vertices      int         `json:"vertices"`
	Triangles     int         `json:"triangles"`
	Coverage      float64     `json:"coverage"`
	Origin        [3]float64  `json:"origin"`
	Direction     [3]float64  `json:"direction"`
	Size          [2]float64  `json:"size"`
	Offset        float64     `json:"offset"`
	Depth         float64     `json:"depth"`
	Subdiv        int         `json:"subdiv"`
	HasTangents   bool        `json:"hasTangents"`
	Bounds        DecalBounds `json:"bounds"`
}

type decalTargetSurface struct {
	bvh         *scenecore7.SurfaceBVH
	tris        [][3][3]float64
	triNormals  [][3][3]float64
	faceNormals [][3]float64
	lo, hi      [3]float64
}

type decalRayHit struct {
	ok     bool
	t      float64
	pos    [3]float64
	normal [3]float64
}

// ProjectMeshDecal projects a subdivided UV0 quad grid onto target's surface via
// surfaceBVH raycasting, clips overhang outside opts.Depth, offsets along the
// interpolated smooth surface normals by opts.Offset, regenerates glTF tangents,
// and returns either a decal-only scene or the target scene merged with the new
// named decal part.
func ProjectMeshDecal(target *sceneclothedit1.Scene, opts DecalOptions) (*sceneclothedit1.Scene, DecalReport, error) {
	if target == nil || target.Built == nil {
		return nil, DecalReport{}, errors.New("scene: decal target has no built scene")
	}
	if err := validateDecalOptions(&opts); err != nil {
		return nil, DecalReport{}, err
	}

	surf, err := buildDecalTargetSurface(target.Built)
	if err != nil {
		return nil, DecalReport{}, err
	}

	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = "decal"
	}
	width, height := opts.Size[0], opts.Size[1]
	subdiv := opts.Subdiv
	offset := opts.Offset
	effDepth := opts.Depth
	if effDepth == 0 {
		effDepth = max(width, height)
	}

	center := [3]float64{
		0.5 * (surf.lo[0] + surf.hi[0]),
		0.5 * (surf.lo[1] + surf.hi[1]),
		0.5 * (surf.lo[2] + surf.hi[2]),
	}
	diagLen := scenesculpt.Dist3(surf.lo, surf.hi)
	if diagLen < 1e-6 {
		diagLen = 1
	}

	origin := opts.Pos
	if !opts.HasPos {
		origin = [3]float64{center[0], center[1], surf.hi[2] + max(diagLen, 0.5)}
	}

	var dir [3]float64
	if opts.HasDir {
		dir = scenesculpt.Unit3(opts.Dir)
	} else {
		toCenter := scenecore3.Sub3(center, origin)
		if scenesculpt.Norm3(toCenter) < 1e-12 {
			dir = [3]float64{0, 0, -1}
		} else {
			dir = scenesculpt.Unit3(toCenter)
		}
	}

	// Optional surface-normal alignment at the center hit point (or closest point).
	if opts.AlignNormal {
		probe := surf.raycast(origin, dir, -1e-6)
		if !probe.ok {
			probe = surf.closestSurface(origin)
		}
		if !probe.ok {
			return nil, DecalReport{}, errors.New("scene: decal normal alignment found no surface point")
		}
		hitN := probe.normal
		if scenecore3.Dot3(hitN, scenecore3.Sub3(origin, probe.pos)) < 0 {
			hitN = scenesculpt.Scale3(hitN, -1)
		}
		standoff := max(scenesculpt.Dist3(origin, probe.pos), max(width, height)*0.5+0.1)
		dir = scenesculpt.Scale3(hitN, -1)
		origin = scenecore1.Add3(probe.pos, scenesculpt.Scale3(hitN, standoff))
	}

	right, up := decalTangentFrame(dir, opts.RotDeg)

	cols := subdiv + 1
	rows := subdiv + 1
	totalVerts := cols * rows
	hits := make([]decalRayHit, totalVerts)
	allHitTs := make([]float64, 0, totalVerts)

	for iy := range rows {
		v := float64(iy) / float64(subdiv)
		localY := (0.5 - v) * height
		for ix := range cols {
			u := float64(ix) / float64(subdiv)
			localX := (u - 0.5) * width
			rayO := scenecore1.Add3(origin, scenecore1.Add3(scenesculpt.Scale3(right, localX), scenesculpt.Scale3(up, localY)))
			h := surf.raycast(rayO, dir, -1e-6)
			hits[iy*cols+ix] = h
			if h.ok {
				allHitTs = append(allHitTs, h.t)
			}
		}
	}

	if len(allHitTs) == 0 {
		return nil, DecalReport{}, errors.New("scene: decal projection missed target mesh (0 hits)")
	}

	// Determine reference hit plane distance refT: prefer the center ray hit,
	// falling back to the median hit distance across all hitting grid vertices.
	centerHit := surf.raycast(origin, dir, -1e-6)
	var refT float64
	if centerHit.ok {
		refT = centerHit.t
	} else {
		slices.Sort(allHitTs)
		refT = allHitTs[len(allHitTs)/2]
	}

	// Filter hits by distance from the reference hit plane, and by surface angle when MaxAngle is set.
	valid := make([]bool, totalVerts)
	hitCount, angleRejected := 0, 0
	minCos := math.Cos(opts.MaxAngle * math.Pi / 180)
	for i, h := range hits {
		if !h.ok || math.Abs(h.t-refT) > effDepth+1e-9 {
			continue
		}
		if opts.MaxAngle > 0 && -scenecore3.Dot3(h.normal, dir) < minCos {
			angleRejected++
			continue
		}
		valid[i] = true
		hitCount++
	}

	// Emit triangles whose three vertices all lie within depth, compacting vertex indices.
	remap := make([]int32, totalVerts)
	for i := range remap {
		remap[i] = -1
	}
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	emitVert := func(idx int) uint32 {
		if r := remap[idx]; r >= 0 {
			return uint32(r)
		}
		iy := idx / cols
		ix := idx % cols
		u := float32(float64(ix) / float64(subdiv))
		v := float32(float64(iy) / float64(subdiv))
		h := hits[idx]
		p := scenecore1.Add3(h.pos, scenesculpt.Scale3(h.normal, offset))
		outIdx := uint32(len(positions))
		remap[idx] = int32(outIdx)
		positions = append(positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		normals = append(normals, math3d.Vec3{X: float32(h.normal[0]), Y: float32(h.normal[1]), Z: float32(h.normal[2])})
		uvs = append(uvs, math3d.Vec2{X: u, Y: v})
		return outIdx
	}

	for iy := range subdiv {
		for ix := range subdiv {
			v00 := iy*cols + ix
			v10 := iy*cols + (ix + 1)
			v01 := (iy+1)*cols + ix
			v11 := (iy+1)*cols + (ix + 1)
			if valid[v00] && valid[v01] && valid[v10] {
				indices = append(indices, emitVert(v00), emitVert(v01), emitVert(v10))
			}
			if valid[v10] && valid[v01] && valid[v11] {
				indices = append(indices, emitVert(v10), emitVert(v01), emitVert(v11))
			}
		}
	}

	triCount := len(indices) / 3
	if triCount == 0 {
		return nil, DecalReport{}, errors.New("scene: decal projection produced 0 triangles within depth")
	}

	decalMesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if err := sceneuvpack.RegeneratePartTangents(&decalMesh); err != nil {
		return nil, DecalReport{}, fmt.Errorf("scene: decal tangents: %w", err)
	}
	hasTangents := len(decalMesh.Tangents) == len(decalMesh.Positions)

	decalMat, err := buildDecalMaterial(name, opts)
	if err != nil {
		return nil, DecalReport{}, err
	}

	outScene, err := assembleDecalScene(target, name, decalMesh, decalMat, opts.DecalOnly)
	if err != nil {
		return nil, DecalReport{}, err
	}

	bounds := computeDecalBounds(positions)
	totalGridTris := 2 * subdiv * subdiv
	report := DecalReport{
		Name:          name,
		HitVertices:   hitCount,
		AngleRejected: angleRejected,
		TotalVertices: totalVerts,
		Vertices:      len(positions),
		Triangles:     triCount,
		Coverage:      scenescatter.Round6(float64(triCount) / float64(totalGridTris)),
		Origin:        [3]float64{scenescatter.Round6(origin[0]), scenescatter.Round6(origin[1]), scenescatter.Round6(origin[2])},
		Direction:     [3]float64{scenescatter.Round6(dir[0]), scenescatter.Round6(dir[1]), scenescatter.Round6(dir[2])},
		Size:          [2]float64{scenescatter.Round6(width), scenescatter.Round6(height)},
		Offset:        scenescatter.Round6(offset),
		Depth:         scenescatter.Round6(effDepth),
		Subdiv:        subdiv,
		HasTangents:   hasTangents,
		Bounds:        bounds,
	}
	return outScene, report, nil
}

func validateDecalOptions(opts *DecalOptions) error {
	for i, v := range opts.Pos {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("scene: decal pos[%d] must be finite", i)
		}
	}
	if opts.HasDir {
		for i, v := range opts.Dir {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("scene: decal dir[%d] must be finite", i)
			}
		}
		if scenesculpt.Norm3(opts.Dir) < 1e-12 {
			return errors.New("scene: decal direction must be non-zero")
		}
	}
	if opts.Size[0] == 0 && opts.Size[1] == 0 {
		opts.Size = [2]float64{DefaultDecalSize, DefaultDecalSize}
	}
	if math.IsNaN(opts.Size[0]) || math.IsInf(opts.Size[0], 0) || opts.Size[0] <= 0 ||
		math.IsNaN(opts.Size[1]) || math.IsInf(opts.Size[1], 0) || opts.Size[1] <= 0 {
		return fmt.Errorf("scene: decal size must be positive and finite, got %v", opts.Size)
	}
	if math.IsNaN(opts.RotDeg) || math.IsInf(opts.RotDeg, 0) {
		return fmt.Errorf("scene: decal rot must be finite, got %v", opts.RotDeg)
	}
	if opts.Subdiv == 0 {
		opts.Subdiv = DefaultDecalSubdiv
	}
	if opts.Subdiv < 1 || opts.Subdiv > MaxDecalSubdiv {
		return fmt.Errorf("scene: decal subdiv must be between 1 and %d, got %d", MaxDecalSubdiv, opts.Subdiv)
	}
	if !opts.OffsetSet {
		opts.Offset = DefaultDecalOffset
	}
	if math.IsNaN(opts.Offset) || math.IsInf(opts.Offset, 0) {
		return fmt.Errorf("scene: decal offset must be finite, got %v", opts.Offset)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return fmt.Errorf("scene: decal depth must be finite and >= 0, got %v", opts.Depth)
	}
	if math.IsNaN(opts.MaxAngle) || opts.MaxAngle < 0 || opts.MaxAngle > 180 {
		return fmt.Errorf("scene: decal max-angle must be in [0, 180], got %v", opts.MaxAngle)
	}
	return nil
}

func buildDecalTargetSurface(b *scenemodel.Built) (*decalTargetSurface, error) {
	var tris [][3][3]float64
	var triNormals [][3][3]float64
	var faceNormals [][3]float64
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		var jm []math3d.Mat4
		worldMat := d.Node.WorldMatrix()
		nMat := scenecore1.NormalMatrix3(worldMat)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			worldPos := scenecore6.PartWorldPositions(d, pi, &jm)
			if len(worldPos) < 3 {
				continue
			}
			isSkinned := scenecore5.SkinnedPart(d, pi)
			hasVertNormals := !isSkinned && len(p.Mesh.Normals) == len(worldPos)
			var worldNorm [][3]float64
			if hasVertNormals {
				worldNorm = make([][3]float64, len(worldPos))
				for i, n := range p.Mesh.Normals {
					wn := scenecore1.MulMat3Vec3(nMat, n)
					v := vec3ToArr(wn)
					if scenesculpt.Norm3(v) > 1e-12 {
						worldNorm[i] = scenesculpt.Unit3(v)
					}
				}
			}

			nTris := len(worldPos) / 3
			indexed := len(p.Mesh.Indices) >= 3
			if indexed {
				nTris = len(p.Mesh.Indices) / 3
			}
			for t := range nTris {
				i0, i1, i2 := t*3, t*3+1, t*3+2
				if indexed {
					i0 = int(p.Mesh.Indices[t*3])
					i1 = int(p.Mesh.Indices[t*3+1])
					i2 = int(p.Mesh.Indices[t*3+2])
				}
				if i0 >= len(worldPos) || i1 >= len(worldPos) || i2 >= len(worldPos) {
					continue
				}
				p0 := vec3ToArr(worldPos[i0])
				p1 := vec3ToArr(worldPos[i1])
				p2 := vec3ToArr(worldPos[i2])
				cr := scenecore3.Cross3(scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0))
				crLen := scenesculpt.Norm3(cr)
				if crLen <= 1e-18 {
					continue
				}
				fn := scenesculpt.Scale3(cr, 1/crLen)
				n0, n1, n2 := fn, fn, fn
				if hasVertNormals {
					if scenesculpt.Norm3(worldNorm[i0]) > 1e-12 {
						n0 = worldNorm[i0]
					}
					if scenesculpt.Norm3(worldNorm[i1]) > 1e-12 {
						n1 = worldNorm[i1]
					}
					if scenesculpt.Norm3(worldNorm[i2]) > 1e-12 {
						n2 = worldNorm[i2]
					}
				}
				tris = append(tris, [3][3]float64{p0, p1, p2})
				triNormals = append(triNormals, [3][3]float64{n0, n1, n2})
				faceNormals = append(faceNormals, fn)
				for _, v := range [3][3]float64{p0, p1, p2} {
					for a := range 3 {
						lo[a] = min(lo[a], v[a])
						hi[a] = max(hi[a], v[a])
					}
				}
			}
		}
	}
	if len(tris) == 0 {
		return nil, errors.New("scene: decal target has no visible triangles")
	}
	return &decalTargetSurface{
		bvh:         scenecore8.NewSurfaceBVH(tris),
		tris:        tris,
		triNormals:  triNormals,
		faceNormals: faceNormals,
		lo:          lo,
		hi:          hi,
	}, nil
}

func (s *decalTargetSurface) raycast(o, d [3]float64, tmin float64) decalRayHit {
	bestT := math.Inf(1)
	bestTri := int32(-1)
	var bestU, bestV float64

	s.bvh.Walk(o, d, tmin, math.Inf(1), func(ti int32) bool {
		t, u, v, ok := rayTriBary(o, d, &s.tris[ti])
		if !ok || t < tmin {
			return true
		}
		if t < bestT || (t == bestT && (bestTri < 0 || ti < bestTri)) {
			bestT = t
			bestTri = ti
			bestU = u
			bestV = v
		}
		return true
	})

	if bestTri < 0 {
		return decalRayHit{}
	}
	w := 1 - bestU - bestV
	tri := &s.tris[bestTri]
	pos := [3]float64{
		w*tri[0][0] + bestU*tri[1][0] + bestV*tri[2][0],
		w*tri[0][1] + bestU*tri[1][1] + bestV*tri[2][1],
		w*tri[0][2] + bestU*tri[1][2] + bestV*tri[2][2],
	}
	ns := &s.triNormals[bestTri]
	n := [3]float64{
		w*ns[0][0] + bestU*ns[1][0] + bestV*ns[2][0],
		w*ns[0][1] + bestU*ns[1][1] + bestV*ns[2][1],
		w*ns[0][2] + bestU*ns[1][2] + bestV*ns[2][2],
	}
	if scenesculpt.Norm3(n) < 1e-12 {
		n = s.faceNormals[bestTri]
	} else {
		n = scenesculpt.Unit3(n)
	}
	// Orient outward toward the projector so decals lift off the visible side.
	if scenecore3.Dot3(n, d) > 0 {
		n = scenesculpt.Scale3(n, -1)
	}
	return decalRayHit{ok: true, t: bestT, pos: pos, normal: n}
}

func (s *decalTargetSurface) closestSurface(p [3]float64) decalRayHit {
	ti, dist := s.bvh.Closest(p, nil)
	if ti < 0 {
		return decalRayHit{}
	}
	tri := &s.tris[ti]
	q, u, v := scenecore4.ClosestPointOnTri(p, tri[0], tri[1], tri[2])
	w := 1 - u - v
	ns := &s.triNormals[ti]
	n := [3]float64{
		w*ns[0][0] + u*ns[1][0] + v*ns[2][0],
		w*ns[0][1] + u*ns[1][1] + v*ns[2][1],
		w*ns[0][2] + u*ns[1][2] + v*ns[2][2],
	}
	if scenesculpt.Norm3(n) < 1e-12 {
		n = s.faceNormals[ti]
	} else {
		n = scenesculpt.Unit3(n)
	}
	return decalRayHit{ok: true, t: dist, pos: q, normal: n}
}

// rayTriBary returns the intersection distance t and barycentric coordinates (u, v)
// where ray o + t*d meets triangle tri (Möller-Trumbore, two-sided).
func rayTriBary(o, d [3]float64, tri *[3][3]float64) (float64, float64, float64, bool) {
	e1 := scenecore3.Sub3(tri[1], tri[0])
	e2 := scenecore3.Sub3(tri[2], tri[0])
	p := scenecore3.Cross3(d, e2)
	det := scenecore3.Dot3(e1, p)
	if math.Abs(det) < 1e-18 {
		return 0, 0, 0, false
	}
	inv := 1 / det
	s := scenecore3.Sub3(o, tri[0])
	u := scenecore3.Dot3(s, p) * inv
	if u < -1e-9 || u > 1+1e-9 {
		return 0, 0, 0, false
	}
	q := scenecore3.Cross3(s, e1)
	v := scenecore3.Dot3(d, q) * inv
	if v < -1e-9 || u+v > 1+1e-9 {
		return 0, 0, 0, false
	}
	t := scenecore3.Dot3(e2, q) * inv
	return t, scenecore1.Clamp01(u), scenecore1.Clamp01(v), true
}

// decalTangentFrame builds an orthonormal (right, up) basis around projection
// direction forward, rolled counter-clockwise by rotDeg when viewed from the projector.
func decalTangentFrame(forward [3]float64, rotDeg float64) (right, up [3]float64) {
	refUp := [3]float64{0, 1, 0}
	if math.Abs(forward[1]) >= 0.999 {
		refUp = [3]float64{0, 0, -1}
	}
	r0 := scenesculpt.Unit3(scenecore3.Cross3(forward, refUp))
	u0 := scenesculpt.Unit3(scenecore3.Cross3(r0, forward))
	if rotDeg == 0 {
		return r0, u0
	}
	rad := rotDeg * math.Pi / 180
	c, s := math.Cos(rad), math.Sin(rad)
	right = scenesculpt.Unit3(scenecore1.Add3(scenesculpt.Scale3(r0, c), scenesculpt.Scale3(u0, s)))
	up = scenesculpt.Unit3(scenecore1.Add3(scenesculpt.Scale3(r0, -s), scenesculpt.Scale3(u0, c)))
	return right, up
}

func buildDecalMaterial(name string, opts DecalOptions) (scenemodel.Material, error) {
	mat := scenemodel.Material{
		Name:      name,
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: 0.5,
		Metallic:  0,
		AlphaMode: render3d.AlphaOpaque,
	}

	if strings.TrimSpace(opts.ColorHex) != "" {
		r, g, b, a, hasAlpha, err := scenelod.ParseHexColorRGBA(opts.ColorHex)
		if err != nil {
			return scenemodel.Material{}, err
		}
		mat.BaseColor = math3d.Vec4{
			X: float32(scenecore1.SrgbToLinear(r)),
			Y: float32(scenecore1.SrgbToLinear(g)),
			Z: float32(scenecore1.SrgbToLinear(b)),
			W: float32(a),
		}
		if hasAlpha && a < 1 {
			mat.AlphaMode = render3d.AlphaBlend
		}
	}

	tex := opts.Texture
	if tex == nil && strings.TrimSpace(opts.TexturePath) != "" {
		loaded, err := scenelod.LoadTextureFile(opts.TexturePath)
		if err != nil {
			return scenemodel.Material{}, err
		}
		tex = loaded
	}
	if tex != nil {
		texCopy := *tex
		texCopy.Sampler = decalClampSampler()
		mat.BaseColorTexture = &texCopy
		mat.AlphaMode = render3d.AlphaBlend
	}

	return mat, nil
}

func decalClampSampler() render3d.SamplerOptions {
	return render3d.SamplerOptions{
		MinFilter:    gpu.FilterLinear,
		MagFilter:    gpu.FilterLinear,
		MipmapFilter: gpu.FilterLinear,
		AddressU:     gpu.AddressClampToEdge,
		AddressV:     gpu.AddressClampToEdge,
	}
}

func assembleDecalScene(target *sceneclothedit1.Scene, decalName string, decalMesh render3d.Mesh, decalMat scenemodel.Material, decalOnly bool) (*sceneclothedit1.Scene, error) {
	root := scene3d.NewNode("main")
	merged := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node),
	}
	matNames := make(map[uint32]string)

	var nextMeshID uint32 = 1
	var nextMatID uint32 = 1

	if !decalOnly && target != nil && target.Built != nil {
		scenelod.HydrateMaterialNames(target.Built)
		matIDMap := make(map[uint32]uint32)
		nodeMap := make(map[*scene3d.Node]*scene3d.Node)
		scenescatter.CloneSceneLayersInto(target.Built, root, nodeMap)

		for _, d := range target.Built.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			cloned := nodeMap[d.Node]
			if cloned == nil {
				continue
			}
			parts := make([]scenemodel.Part, len(d.Parts))
			for pi := range d.Parts {
				p := d.Parts[pi]
				p.MeshID = nextMeshID
				nextMeshID++
				oldMatID := p.MaterialID
				newMatID, ok := matIDMap[oldMatID]
				if !ok {
					newMatID = nextMatID
					nextMatID++
					matIDMap[oldMatID] = newMatID
					if target.MaterialNames != nil && target.MaterialNames[oldMatID] != "" {
						matNames[newMatID] = target.MaterialNames[oldMatID]
					} else if p.Material.Name != "" {
						matNames[newMatID] = p.Material.Name
					}
				}
				p.MaterialID = newMatID
				parts[pi] = p
			}
			objName := d.Object
			if objName == "" {
				objName = cloned.Name
			}
			if objName != "" {
				if _, exists := merged.Objects[objName]; !exists {
					merged.Objects[objName] = cloned
				}
			}
			merged.Drawables = append(merged.Drawables, &scenemodel.Drawable{
				Node:            cloned,
				Object:          objName,
				Parts:           parts,
				Shadow:          d.Shadow,
				VisibilityRange: d.VisibilityRange,
				ExtraCullMargin: d.ExtraCullMargin,
				SkipOcclusion:   d.SkipOcclusion,
			})
		}
	}

	decalNode := scene3d.NewNode(decalName)
	if err := root.AddChild(decalNode); err != nil {
		return nil, err
	}
	decalMatID := nextMatID
	nextMatID++
	decalMeshID := nextMeshID
	nextMeshID++
	matNames[decalMatID] = decalName

	merged.Objects[decalName] = decalNode
	merged.Drawables = append(merged.Drawables, &scenemodel.Drawable{
		Node:   decalNode,
		Object: decalName,
		Parts: []scenemodel.Part{{
			Mesh:       decalMesh,
			MeshID:     decalMeshID,
			MaterialID: decalMatID,
			Material:   decalMat,
		}},
	})
	merged.Meshes = int(nextMeshID - 1)
	merged.Materials = int(nextMatID - 1)

	return &sceneclothedit1.Scene{
		Path:          decalName + ".decal.glb",
		Built:         merged,
		MaterialNames: matNames,
	}, nil
}

func computeDecalBounds(positions []math3d.Vec3) DecalBounds {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range positions {
		lo[0], hi[0] = min(lo[0], float64(p.X)), max(hi[0], float64(p.X))
		lo[1], hi[1] = min(lo[1], float64(p.Y)), max(hi[1], float64(p.Y))
		lo[2], hi[2] = min(lo[2], float64(p.Z)), max(hi[2], float64(p.Z))
	}
	return DecalBounds{
		Min: [3]float64{scenescatter.Round6(lo[0]), scenescatter.Round6(lo[1]), scenescatter.Round6(lo[2])},
		Max: [3]float64{scenescatter.Round6(hi[0]), scenescatter.Round6(hi[1]), scenescatter.Round6(hi[2])},
	}
}

func vec3ToArr(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}
