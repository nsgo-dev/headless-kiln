package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mcolDefaultShape    = "hull"
	mcolDefaultAxis     = "y"
	mcolDefaultSegments = 16
	mcolMinSegments     = 6
	mcolMaxSegments     = 64
	mcolDefaultName     = "UCX_collider"

	mcolEps    = 1e-12
	mcolMinPad = 1e-5
	mcolTwoPi  = 2.0 * math.Pi
	mcolHalfPi = 0.5 * math.Pi
)

// MeshColliderOptions configures ColliderMeshBuilt and ColliderMeshGLB.
type MeshColliderOptions struct {
	// Shape is the collision proxy shape: hull, box, sphere, capsule, or cylinder (default hull).
	Shape string
	// Margin is an optional uniform outward collision padding margin in meters (>= 0, default 0.0).
	Margin float64
	// Segments is the tessellation segment count for sphere, capsule, and cylinder (6..64, default 16).
	Segments int
	// Axis is the primary axis (x, y, z) for capsule and cylinder (default y).
	Axis string
	// Name is the node and mesh name inside the exported GLB (default UCX_collider).
	Name string
}

// DefaultMeshColliderOptions returns the default physics collision proxy options.
func DefaultMeshColliderOptions() MeshColliderOptions {
	return MeshColliderOptions{
		Shape:    mcolDefaultShape,
		Margin:   0.0,
		Segments: mcolDefaultSegments,
		Axis:     mcolDefaultAxis,
		Name:     mcolDefaultName,
	}
}

// MeshColliderReport summarizes a ColliderMeshBuilt or ColliderMeshGLB run.
type MeshColliderReport struct {
	Input           string     `json:"input,omitempty"`
	Output          string     `json:"output,omitempty"`
	Shape           string     `json:"shape"`
	Margin          float64    `json:"margin"`
	VerticesBefore  int        `json:"verticesBefore"`
	VerticesAfter   int        `json:"verticesAfter"`
	TrianglesBefore int        `json:"trianglesBefore"`
	TrianglesAfter  int        `json:"trianglesAfter"`
	Volume          float64    `json:"volume"`
	BoundsMin       [3]float64 `json:"boundsMin"`
	BoundsMax       [3]float64 `json:"boundsMax"`
	Center          [3]float64 `json:"center"`
	Radius          float64    `json:"radius"`
	Height          float64    `json:"height"`
}

func mcolValidateOptions(o *MeshColliderOptions) error {
	o.Shape = strings.ToLower(strings.TrimSpace(o.Shape))
	if o.Shape == "" {
		o.Shape = mcolDefaultShape
	}
	switch o.Shape {
	case "hull", "box", "sphere", "capsule", "cylinder":
	default:
		return fmt.Errorf("meshcollider: unsupported shape %q (want hull, box, sphere, capsule, or cylinder)", o.Shape)
	}
	if !mcolIsFinite(o.Margin) || o.Margin < 0 {
		return fmt.Errorf("meshcollider: margin must be finite and >= 0, got %v", o.Margin)
	}
	if o.Segments < mcolMinSegments || o.Segments > mcolMaxSegments {
		return fmt.Errorf("meshcollider: segments must be in [%d, %d], got %d", mcolMinSegments, mcolMaxSegments, o.Segments)
	}
	o.Axis = strings.ToLower(strings.TrimSpace(o.Axis))
	if o.Axis == "" {
		o.Axis = mcolDefaultAxis
	}
	switch o.Axis {
	case "x", "y", "z":
	default:
		return fmt.Errorf("meshcollider: unsupported axis %q (want x, y, or z)", o.Axis)
	}
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" {
		o.Name = mcolDefaultName
	}
	return nil
}

type mcolMeshData struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	center    [3]float64
	radius    float64
	height    float64
	shape     string
}

// ColliderMeshBuilt generates a watertight, outward-facing physics collision
// proxy mesh from all visible drawables in b and replaces b's geometry with
// the named collider mesh.
func ColliderMeshBuilt(b *scenemodel.Built, opts MeshColliderOptions) (MeshColliderReport, error) {
	if b == nil {
		return MeshColliderReport{}, errors.New("meshcollider: nil built scene")
	}
	if err := mcolValidateOptions(&opts); err != nil {
		return MeshColliderReport{}, err
	}

	pts, vertsBefore, trisBefore, bbMin, bbMax, hasBounds := mcolExtractWorldPoints(b)
	if len(pts) == 0 || !hasBounds {
		return MeshColliderReport{}, errors.New("meshcollider: input mesh has no vertices")
	}

	var md mcolMeshData
	switch opts.Shape {
	case "box":
		md = mcolBuildBox(bbMin, bbMax, opts.Margin)
	case "sphere":
		md = mcolBuildSphere(pts, opts.Margin, opts.Segments)
	case "capsule":
		md = mcolBuildCapsule(pts, opts.Axis, opts.Margin, opts.Segments)
	case "cylinder":
		md = mcolBuildCylinder(pts, opts.Axis, opts.Margin, opts.Segments)
	case "hull":
		var ok bool
		md, ok = mcolBuildHull(pts, opts.Margin)
		if !ok {
			// Coplanar or degenerate point cloud: fall back cleanly to tight AABB.
			md = mcolBuildBox(bbMin, bbMax, opts.Margin)
			md.shape = "box"
		}
	}

	if len(md.positions) == 0 || len(md.indices) < 3 {
		return MeshColliderReport{}, errors.New("meshcollider: failed to generate collider geometry")
	}

	outMin, outMax := mcolComputeMeshBounds(md.positions)
	vol := mcolSignedVolume(md.positions, md.indices)

	mat := scenemodel.Material{
		Name:      opts.Name + "_material",
		BaseColor: math3d.Vec4{X: 0.2, Y: 0.85, Z: 0.35, W: 1.0},
		Roughness: 0.8,
		Metallic:  0.0,
	}
	part := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: md.positions,
			Normals:   md.normals,
			UVs:       md.uvs,
			Indices:   md.indices,
		},
		MeshID:     0,
		MaterialID: 0,
		Material:   mat,
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode(opts.Name)
	if err := root.AddChild(node); err != nil {
		return MeshColliderReport{}, fmt.Errorf("meshcollider: build scene graph: %w", err)
	}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{opts.Name: node}
	b.Drawables = []*scenemodel.Drawable{{
		Node:   node,
		Object: opts.Name,
		Parts:  []scenemodel.Part{part},
	}}
	b.Meshes = 1
	b.Materials = 1

	return MeshColliderReport{
		Shape:           md.shape,
		Margin:          mcolCleanZero64(opts.Margin),
		VerticesBefore:  vertsBefore,
		VerticesAfter:   len(md.positions),
		TrianglesBefore: trisBefore,
		TrianglesAfter:  len(md.indices) / 3,
		Volume:          mcolCleanZero64(vol),
		BoundsMin:       mcolCleanVec3_64(outMin),
		BoundsMax:       mcolCleanVec3_64(outMax),
		Center:          mcolCleanVec3_64(md.center),
		Radius:          mcolCleanZero64(md.radius),
		Height:          mcolCleanZero64(md.height),
	}, nil
}

// ColliderMeshGLB loads inPath, generates the requested physics collision proxy
// mesh, and writes the resulting GLB atomically to outPath.
func ColliderMeshGLB(inPath, outPath string, opts MeshColliderOptions) (MeshColliderReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshColliderReport{}, errors.New("meshcollider: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshColliderReport{}, errors.New("meshcollider: output path is required")
	}
	if err := mcolValidateOptions(&opts); err != nil {
		return MeshColliderReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshColliderReport{}, fmt.Errorf("meshcollider: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshColliderReport{}, fmt.Errorf("meshcollider: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshColliderReport{}, fmt.Errorf("meshcollider: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshColliderReport{}, fmt.Errorf("meshcollider: load %s: %s", inPath, d.Message)
			}
		}
		return MeshColliderReport{}, fmt.Errorf("meshcollider: load %s: empty scene", inPath)
	}

	rep, err := ColliderMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshColliderReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return MeshColliderReport{}, fmt.Errorf("meshcollider: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshColliderReport{}, fmt.Errorf("meshcollider: mkdir: %w", err)
	}
	if err := mcolWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshColliderReport{}, fmt.Errorf("meshcollider: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Geometry extraction ---

func mcolExtractWorldPoints(b *scenemodel.Built) ([][3]float64, int, int, [3]float64, [3]float64, bool) {
	ident := math3d.Mat4Identity()
	var pts [][3]float64
	vertsBefore := 0
	trisBefore := 0
	var bbMin, bbMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mcolNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			vertsBefore += n
			if len(p.Mesh.Indices) >= 3 {
				trisBefore += len(p.Mesh.Indices) / 3
			} else {
				trisBefore += n / 3
			}
			for _, pos := range p.Mesh.Positions {
				if !isIdent {
					pos = wm.TransformPoint(pos)
				}
				v := [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
				if !mcolIsFiniteVec3(v) {
					continue
				}
				mcolIncludeBounds(v, &bbMin, &bbMax, &hasBounds)
				pts = append(pts, v)
			}
		}
	}

	return pts, vertsBefore, trisBefore, bbMin, bbMax, hasBounds
}

// --- Box collider (tight AABB: 24 vertices, 12 triangles) ---

func mcolBuildBox(bbMin, bbMax [3]float64, margin float64) mcolMeshData {
	minP := [3]float64{bbMin[0] - margin, bbMin[1] - margin, bbMin[2] - margin}
	maxP := [3]float64{bbMax[0] + margin, bbMax[1] + margin, bbMax[2] + margin}
	for a := range 3 {
		if maxP[a]-minP[a] < mcolEps {
			mid := 0.5 * (minP[a] + maxP[a])
			minP[a] = mid - mcolMinPad
			maxP[a] = mid + mcolMinPad
		}
	}

	x0, y0, z0 := minP[0], minP[1], minP[2]
	x1, y1, z1 := maxP[0], maxP[1], maxP[2]

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)

	addQuad := func(p0, p1, p2, p3, n [3]float64) {
		base := uint32(len(positions))
		positions = append(positions, mcolToVec3(p0), mcolToVec3(p1), mcolToVec3(p2), mcolToVec3(p3))
		nv := mcolToVec3(n)
		normals = append(normals, nv, nv, nv, nv)
		uvs = append(uvs,
			math3d.Vec2{X: 0, Y: 0},
			math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1},
			math3d.Vec2{X: 0, Y: 1},
		)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	// +X
	addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// -X
	addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	// +Y
	addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// -Y
	addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	// +Z
	addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// -Z
	addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})

	center := [3]float64{0.5 * (x0 + x1), 0.5 * (y0 + y1), 0.5 * (z0 + z1)}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	radius := 0.5 * math.Sqrt(dx*dx+dy*dy+dz*dz)

	return mcolMeshData{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		indices:   indices,
		center:    center,
		radius:    radius,
		height:    dy,
		shape:     "box",
	}
}

// --- Sphere collider (Ritter's bounding sphere + exact max-distance verification) ---

func mcolRitterSphere(pts [][3]float64) ([3]float64, float64) {
	minIdx := [3]int{0, 0, 0}
	maxIdx := [3]int{0, 0, 0}
	for i := 1; i < len(pts); i++ {
		for a := range 3 {
			if pts[i][a] < pts[minIdx[a]][a] {
				minIdx[a] = i
			}
			if pts[i][a] > pts[maxIdx[a]][a] {
				maxIdx[a] = i
			}
		}
	}

	bestA, bestB := minIdx[0], maxIdx[0]
	bestD2 := mcolDist2(pts[bestA], pts[bestB])
	for a := 1; a < 3; a++ {
		d2 := mcolDist2(pts[minIdx[a]], pts[maxIdx[a]])
		if d2 > bestD2 {
			bestD2 = d2
			bestA, bestB = minIdx[a], maxIdx[a]
		}
	}

	center := mcolScale(mcolAdd(pts[bestA], pts[bestB]), 0.5)
	radius := 0.5 * math.Sqrt(bestD2)

	// Ritter's growth pass.
	for _, p := range pts {
		d2 := mcolDist2(p, center)
		if d2 > radius*radius {
			d := math.Sqrt(d2)
			newR := 0.5 * (radius + d)
			shift := (d - radius) / (2.0 * d)
			center = mcolAdd(center, mcolScale(mcolSub(p, center), shift))
			radius = newR
		}
	}

	// Exact max-distance verification pass so 100% of vertices lie inside.
	maxD2 := 0.0
	for _, p := range pts {
		if d2 := mcolDist2(p, center); d2 > maxD2 {
			maxD2 = d2
		}
	}
	if maxD := math.Sqrt(maxD2); maxD > radius {
		radius = maxD
	}
	return center, radius
}

func mcolBuildSphere(pts [][3]float64, margin float64, segments int) mcolMeshData {
	center, radius := mcolRitterSphere(pts)
	radius += margin
	if radius < mcolMinPad {
		radius = mcolMinPad
	}

	rings := max(4, segments/2)
	// Top pole + (rings-1)*segments ring vertices + bottom pole.
	vertCount := 2 + (rings-1)*segments
	positions := make([]math3d.Vec3, 0, vertCount)
	normals := make([]math3d.Vec3, 0, vertCount)
	uvs := make([]math3d.Vec2, 0, vertCount)
	indices := make([]uint32, 0, segments*6*(rings-1))

	// Top pole (index 0).
	topN := [3]float64{0, 1, 0}
	positions = append(positions, mcolToVec3(mcolAdd(center, mcolScale(topN, radius))))
	normals = append(normals, mcolToVec3(topN))
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0})

	// Interior latitude rings.
	for r := 1; r < rings; r++ {
		theta := math.Pi * float64(r) / float64(rings)
		sinT := math.Sin(theta)
		cosT := math.Cos(theta)
		vCoord := float32(r) / float32(rings)
		for s := range segments {
			phi := mcolTwoPi * float64(s) / float64(segments)
			n := [3]float64{sinT * math.Cos(phi), cosT, sinT * math.Sin(phi)}
			positions = append(positions, mcolToVec3(mcolAdd(center, mcolScale(n, radius))))
			normals = append(normals, mcolToVec3(n))
			uvs = append(uvs, math3d.Vec2{X: float32(s) / float32(segments), Y: vCoord})
		}
	}

	// Bottom pole (last index).
	botIdx := uint32(len(positions))
	botN := [3]float64{0, -1, 0}
	positions = append(positions, mcolToVec3(mcolAdd(center, mcolScale(botN, radius))))
	normals = append(normals, mcolToVec3(botN))
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 1})

	// Top cap fan (outward CCW: pole -> next -> cur because +phi x +theta is outward).
	for s := range segments {
		cur := uint32(1 + s)
		next := uint32(1 + (s+1)%segments)
		indices = append(indices, 0, next, cur)
	}

	// Middle bands.
	for r := 0; r < rings-2; r++ {
		row0 := uint32(1 + r*segments)
		row1 := uint32(1 + (r+1)*segments)
		for s := range segments {
			sn := uint32((s + 1) % segments)
			a := row0 + uint32(s)
			b := row0 + sn
			c := row1 + sn
			d := row1 + uint32(s)
			indices = append(indices, a, b, c, a, c, d)
		}
	}

	// Bottom cap fan.
	lastRow := uint32(1 + (rings-2)*segments)
	for s := range segments {
		cur := lastRow + uint32(s)
		next := lastRow + uint32((s+1)%segments)
		indices = append(indices, cur, next, botIdx)
	}

	return mcolMeshData{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		indices:   indices,
		center:    center,
		radius:    radius,
		height:    2.0 * radius,
		shape:     "sphere",
	}
}

// --- Axis frame and 2D Ritter circle for capsule & cylinder ---

func mcolAxisFrame(axis string) (uVec, vVec, aVec [3]float64, uIdx, vIdx, aIdx int) {
	// Right-handed basis: u x v = a.
	switch axis {
	case "x":
		return [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, 1, 2, 0
	case "z":
		return [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0, 1, 2
	default: // "y"
		return [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, 2, 0, 1
	}
}

func mcolRitterCircle2D(pts [][3]float64, uIdx, vIdx int) (cu, cv, r float64) {
	minU, maxU := 0, 0
	minV, maxV := 0, 0
	for i := 1; i < len(pts); i++ {
		if pts[i][uIdx] < pts[minU][uIdx] {
			minU = i
		}
		if pts[i][uIdx] > pts[maxU][uIdx] {
			maxU = i
		}
		if pts[i][vIdx] < pts[minV][vIdx] {
			minV = i
		}
		if pts[i][vIdx] > pts[maxV][vIdx] {
			maxV = i
		}
	}

	d2U := mcolDist2D2(pts[minU][uIdx], pts[minU][vIdx], pts[maxU][uIdx], pts[maxU][vIdx])
	d2V := mcolDist2D2(pts[minV][uIdx], pts[minV][vIdx], pts[maxV][uIdx], pts[maxV][vIdx])
	a, b := minU, maxU
	bestD2 := d2U
	if d2V > bestD2 {
		bestD2 = d2V
		a, b = minV, maxV
	}

	cu = 0.5 * (pts[a][uIdx] + pts[b][uIdx])
	cv = 0.5 * (pts[a][vIdx] + pts[b][vIdx])
	r = 0.5 * math.Sqrt(bestD2)

	for _, p := range pts {
		du := p[uIdx] - cu
		dv := p[vIdx] - cv
		d2 := du*du + dv*dv
		if d2 > r*r {
			d := math.Sqrt(d2)
			newR := 0.5 * (r + d)
			shift := (d - r) / (2.0 * d)
			cu += shift * du
			cv += shift * dv
			r = newR
		}
	}

	maxD2 := 0.0
	for _, p := range pts {
		du := p[uIdx] - cu
		dv := p[vIdx] - cv
		if d2 := du*du + dv*dv; d2 > maxD2 {
			maxD2 = d2
		}
	}
	if maxD := math.Sqrt(maxD2); maxD > r {
		r = maxD
	}
	return cu, cv, r
}

func mcolDist2D2(u0, v0, u1, v1 float64) float64 {
	du, dv := u1-u0, v1-v0
	return du*du + dv*dv
}

// --- Capsule collider (axis-aligned hemisphere-capped physics capsule) ---

func mcolBuildCapsule(pts [][3]float64, axis string, margin float64, segments int) mcolMeshData {
	uVec, vVec, aVec, uIdx, vIdx, aIdx := mcolAxisFrame(axis)
	cu, cv, r0 := mcolRitterCircle2D(pts, uIdx, vIdx)

	// Fit cylinder spine [aMin, aMax] tightly so hemispheres enclose all vertices.
	r0Sq := r0 * r0
	aMin := math.Inf(1)
	aMax := math.Inf(-1)
	for _, p := range pts {
		du := p[uIdx] - cu
		dv := p[vIdx] - cv
		rem := r0Sq - (du*du + dv*dv)
		if rem < 0 {
			rem = 0
		}
		dz := math.Sqrt(rem)
		pa := p[aIdx]
		if hi := pa - dz; hi > aMax {
			aMax = hi
		}
		if lo := pa + dz; lo < aMin {
			aMin = lo
		}
	}
	if aMin > aMax {
		mid := 0.5 * (aMin + aMax)
		aMin, aMax = mid, mid
	}

	radius := r0 + margin
	if radius < mcolMinPad {
		radius = mcolMinPad
	}

	var center [3]float64
	center[uIdx] = cu
	center[vIdx] = cv
	center[aIdx] = 0.5 * (aMin + aMax)

	halfCyl := 0.5 * (aMax - aMin)
	totalHeight := 2.0*halfCyl + 2.0*radius

	hemiRings := max(2, segments/4)
	// Build latitude rings from top pole to bottom pole.
	// Top hemisphere: r = 1..hemiRings (ring hemiRings is top equator at +halfCyl).
	// Bottom hemisphere: r = 0..hemiRings-1 (ring 0 is bottom equator at -halfCyl, only added if halfCyl > mcolEps).
	type mcolCapRing struct {
		axial  float64
		rad    float64
		nAxial float64
		nRad   float64
		vCoord float32
	}
	var ringList []mcolCapRing
	totalSteps := 2*hemiRings + 1
	if halfCyl <= mcolEps {
		totalSteps = 2 * hemiRings
	}

	stepIdx := 0
	for r := 1; r <= hemiRings; r++ {
		stepIdx++
		theta := mcolHalfPi * float64(r) / float64(hemiRings)
		sinT := math.Sin(theta)
		cosT := math.Cos(theta)
		ringList = append(ringList, mcolCapRing{
			axial:  halfCyl + radius*cosT,
			rad:    radius * sinT,
			nAxial: cosT,
			nRad:   sinT,
			vCoord: float32(stepIdx) / float32(totalSteps),
		})
	}
	startBot := 0
	if halfCyl <= mcolEps {
		startBot = 1
	}
	for r := startBot; r < hemiRings; r++ {
		stepIdx++
		theta := mcolHalfPi + mcolHalfPi*float64(r)/float64(hemiRings)
		sinT := math.Sin(theta)
		cosT := math.Cos(theta)
		ringList = append(ringList, mcolCapRing{
			axial:  -halfCyl + radius*cosT,
			rad:    radius * sinT,
			nAxial: cosT,
			nRad:   sinT,
			vCoord: float32(stepIdx) / float32(totalSteps),
		})
	}

	positions := make([]math3d.Vec3, 0, 2+len(ringList)*segments)
	normals := make([]math3d.Vec3, 0, 2+len(ringList)*segments)
	uvs := make([]math3d.Vec2, 0, 2+len(ringList)*segments)
	indices := make([]uint32, 0, segments*6*len(ringList))

	// Top pole (index 0).
	topPos := mcolAdd(center, mcolScale(aVec, halfCyl+radius))
	positions = append(positions, mcolToVec3(topPos))
	normals = append(normals, mcolToVec3(aVec))
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0})

	// Ring vertices: using u*cos(phi) + v*sin(phi) where u x v = +aVec.
	// Note: for (u*cos + v*sin), dp/dphi = -u*sin + v*cos, and going down (-aVec):
	// dp/dphi x (-aVec) = (-u*sin + v*cos) x (-u x v) = +radial (OUTWARD!).
	// Wait: let's verify: at phi=0, radial = u, dp/dphi = v, going down = -a.
	// v x (-a) = -(v x a) = -u (INWARD!). So going (-a) x (dp/dphi) = (-a) x v = +u (OUTWARD!).
	for _, rg := range ringList {
		for s := range segments {
			phi := mcolTwoPi * float64(s) / float64(segments)
			cosP := math.Cos(phi)
			sinP := math.Sin(phi)
			radDir := mcolAdd(mcolScale(uVec, cosP), mcolScale(vVec, sinP))
			pos := mcolAdd(center, mcolAdd(mcolScale(radDir, rg.rad), mcolScale(aVec, rg.axial)))
			n := mcolNormalize(mcolAdd(mcolScale(radDir, rg.nRad), mcolScale(aVec, rg.nAxial)))
			positions = append(positions, mcolToVec3(pos))
			normals = append(normals, mcolToVec3(n))
			uvs = append(uvs, math3d.Vec2{X: float32(s) / float32(segments), Y: rg.vCoord})
		}
	}

	// Bottom pole.
	botIdx := uint32(len(positions))
	botPos := mcolAdd(center, mcolScale(aVec, -(halfCyl+radius)))
	negA := mcolScale(aVec, -1)
	positions = append(positions, mcolToVec3(botPos))
	normals = append(normals, mcolToVec3(negA))
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 1})

	// Top cap fan: (pole, cur, next) -> (cur - pole) x (next - pole) points outward.
	// Verify at phi=0 -> phi=dphi: cur - pole ≈ u - a, next - cur ≈ +v*dphi.
	// (u - a) x v = u x v - a x v = +a + u (OUTWARD!).
	for s := range segments {
		cur := uint32(1 + s)
		next := uint32(1 + (s+1)%segments)
		indices = append(indices, 0, cur, next)
	}

	// Band quads between consecutive rings: (a, d, c) and (a, c, b) where a=row0[s], b=row0[s+1], c=row1[s+1], d=row1[s].
	// (d - a) x (c - a) ≈ (-aVec) x (+v) = +u (OUTWARD!).
	for r := 0; r < len(ringList)-1; r++ {
		row0 := uint32(1 + r*segments)
		row1 := uint32(1 + (r+1)*segments)
		for s := range segments {
			sn := uint32((s + 1) % segments)
			a := row0 + uint32(s)
			b := row0 + sn
			c := row1 + sn
			d := row1 + uint32(s)
			indices = append(indices, a, d, c, a, c, b)
		}
	}

	// Bottom cap fan: (botIdx, next, cur).
	lastRow := uint32(1 + (len(ringList)-1)*segments)
	for s := range segments {
		cur := lastRow + uint32(s)
		next := lastRow + uint32((s+1)%segments)
		indices = append(indices, botIdx, next, cur)
	}

	return mcolMeshData{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		indices:   indices,
		center:    center,
		radius:    radius,
		height:    totalHeight,
		shape:     "capsule",
	}
}

// --- Cylinder collider (axis-aligned bounding cylinder) ---

func mcolBuildCylinder(pts [][3]float64, axis string, margin float64, segments int) mcolMeshData {
	uVec, vVec, aVec, uIdx, vIdx, aIdx := mcolAxisFrame(axis)
	cu, cv, r0 := mcolRitterCircle2D(pts, uIdx, vIdx)

	aMin := math.Inf(1)
	aMax := math.Inf(-1)
	for _, p := range pts {
		if p[aIdx] < aMin {
			aMin = p[aIdx]
		}
		if p[aIdx] > aMax {
			aMax = p[aIdx]
		}
	}

	radius := r0 + margin
	if radius < mcolMinPad {
		radius = mcolMinPad
	}
	aMin -= margin
	aMax += margin
	if aMax-aMin < mcolEps {
		mid := 0.5 * (aMin + aMax)
		aMin = mid - mcolMinPad
		aMax = mid + mcolMinPad
	}

	var center [3]float64
	center[uIdx] = cu
	center[vIdx] = cv
	center[aIdx] = 0.5 * (aMin + aMax)
	halfH := 0.5 * (aMax - aMin)
	height := aMax - aMin

	positions := make([]math3d.Vec3, 0, 4*segments+2)
	normals := make([]math3d.Vec3, 0, 4*segments+2)
	uvs := make([]math3d.Vec2, 0, 4*segments+2)
	indices := make([]uint32, 0, 12*segments)

	// Side wall: top ring (0..seg-1) and bottom ring (seg..2*seg-1).
	for s := range segments {
		phi := mcolTwoPi * float64(s) / float64(segments)
		radDir := mcolAdd(mcolScale(uVec, math.Cos(phi)), mcolScale(vVec, math.Sin(phi)))
		topP := mcolAdd(center, mcolAdd(mcolScale(radDir, radius), mcolScale(aVec, halfH)))
		positions = append(positions, mcolToVec3(topP))
		normals = append(normals, mcolToVec3(radDir))
		uvs = append(uvs, math3d.Vec2{X: float32(s) / float32(segments), Y: 0})
	}
	for s := range segments {
		phi := mcolTwoPi * float64(s) / float64(segments)
		radDir := mcolAdd(mcolScale(uVec, math.Cos(phi)), mcolScale(vVec, math.Sin(phi)))
		botP := mcolAdd(center, mcolAdd(mcolScale(radDir, radius), mcolScale(aVec, -halfH)))
		positions = append(positions, mcolToVec3(botP))
		normals = append(normals, mcolToVec3(radDir))
		uvs = append(uvs, math3d.Vec2{X: float32(s) / float32(segments), Y: 1})
	}
	for s := range segments {
		sn := uint32((s + 1) % segments)
		a := uint32(s)
		b := sn
		c := uint32(segments) + sn
		d := uint32(segments) + uint32(s)
		indices = append(indices, a, d, c, a, c, b)
	}

	// Top cap (+aVec).
	topCenterIdx := uint32(len(positions))
	topCenterPos := mcolAdd(center, mcolScale(aVec, halfH))
	positions = append(positions, mcolToVec3(topCenterPos))
	normals = append(normals, mcolToVec3(aVec))
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	topRimBase := uint32(len(positions))
	for s := range segments {
		phi := mcolTwoPi * float64(s) / float64(segments)
		cosP, sinP := math.Cos(phi), math.Sin(phi)
		radDir := mcolAdd(mcolScale(uVec, cosP), mcolScale(vVec, sinP))
		p := mcolAdd(topCenterPos, mcolScale(radDir, radius))
		positions = append(positions, mcolToVec3(p))
		normals = append(normals, mcolToVec3(aVec))
		uvs = append(uvs, math3d.Vec2{X: float32(0.5 + 0.5*cosP), Y: float32(0.5 + 0.5*sinP)})
	}
	for s := range segments {
		cur := topRimBase + uint32(s)
		next := topRimBase + uint32((s+1)%segments)
		// (cur - center) x (next - center) ≈ u x v = +aVec (OUTWARD!).
		indices = append(indices, topCenterIdx, cur, next)
	}

	// Bottom cap (-aVec).
	negA := mcolScale(aVec, -1)
	botCenterIdx := uint32(len(positions))
	botCenterPos := mcolAdd(center, mcolScale(aVec, -halfH))
	positions = append(positions, mcolToVec3(botCenterPos))
	normals = append(normals, mcolToVec3(negA))
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	botRimBase := uint32(len(positions))
	for s := range segments {
		phi := mcolTwoPi * float64(s) / float64(segments)
		cosP, sinP := math.Cos(phi), math.Sin(phi)
		radDir := mcolAdd(mcolScale(uVec, cosP), mcolScale(vVec, sinP))
		p := mcolAdd(botCenterPos, mcolScale(radDir, radius))
		positions = append(positions, mcolToVec3(p))
		normals = append(normals, mcolToVec3(negA))
		uvs = append(uvs, math3d.Vec2{X: float32(0.5 + 0.5*cosP), Y: float32(0.5 + 0.5*sinP)})
	}
	for s := range segments {
		cur := botRimBase + uint32(s)
		next := botRimBase + uint32((s+1)%segments)
		// (next - center) x (cur - center) ≈ v x u = -aVec (OUTWARD!).
		indices = append(indices, botCenterIdx, next, cur)
	}

	return mcolMeshData{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		indices:   indices,
		center:    center,
		radius:    radius,
		height:    height,
		shape:     "cylinder",
	}
}

// --- Deterministic 3D Incremental Convex Hull (Quickhull) ---

type mcolHullFace struct {
	v       [3]int
	n       [3]float64
	d       float64
	outside []int
	alive   bool
}

type mcolEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

func mcolDedupSortPoints(pts [][3]float64) [][3]float64 {
	sorted := make([][3]float64, len(pts))
	copy(sorted, pts)
	slices.SortFunc(sorted, func(a, b [3]float64) int {
		for k := range 3 {
			if a[k] < b[k] {
				return -1
			}
			if a[k] > b[k] {
				return 1
			}
		}
		return 0
	})
	out := make([][3]float64, 0, len(sorted))
	for _, p := range sorted {
		if len(out) > 0 && mcolDist2(out[len(out)-1], p) <= mcolEps*mcolEps {
			continue
		}
		out = append(out, p)
	}
	return out
}

func mcolQuickhull3D(rawPts [][3]float64) ([][3]float64, [][3]int, bool) {
	pts := mcolDedupSortPoints(rawPts)
	if len(pts) < 4 {
		return nil, nil, false
	}

	// Bounding box scale for tolerance.
	bmin, bmax := pts[0], pts[0]
	minIdx := [3]int{0, 0, 0}
	maxIdx := [3]int{0, 0, 0}
	for i := 1; i < len(pts); i++ {
		for a := range 3 {
			if pts[i][a] < bmin[a] {
				bmin[a] = pts[i][a]
				minIdx[a] = i
			}
			if pts[i][a] > bmax[a] {
				bmax[a] = pts[i][a]
				maxIdx[a] = i
			}
		}
	}
	diag := math.Sqrt(mcolDist2(bmin, bmax))
	if !(diag > mcolEps) {
		return nil, nil, false
	}
	planeEps := 1e-7 * max(1.0, diag)
	visEps := 1e-10 * max(1.0, diag)

	// Step 1: Pick the two farthest extreme points.
	extremes := [6]int{minIdx[0], maxIdx[0], minIdx[1], maxIdx[1], minIdx[2], maxIdx[2]}
	i0, i1 := -1, -1
	bestD2 := -1.0
	for a := range 6 {
		for b := a + 1; b < 6; b++ {
			pa, pb := extremes[a], extremes[b]
			if pa == pb {
				continue
			}
			d2 := mcolDist2(pts[pa], pts[pb])
			if d2 > bestD2 {
				bestD2 = d2
				i0, i1 = pa, pb
			}
		}
	}
	if i0 < 0 || i1 < 0 || bestD2 <= mcolEps*mcolEps {
		return nil, nil, false
	}

	// Step 2: Pick i2 maximizing distance to line (i0, i1).
	dir01 := mcolSub(pts[i1], pts[i0])
	i2 := -1
	bestCross2 := -1.0
	for i := range pts {
		if i == i0 || i == i1 {
			continue
		}
		cr := mcolCross(mcolSub(pts[i], pts[i0]), dir01)
		c2 := mcolDot(cr, cr)
		if c2 > bestCross2 {
			bestCross2 = c2
			i2 = i
		}
	}
	if i2 < 0 || math.Sqrt(bestCross2) <= planeEps*math.Sqrt(bestD2) {
		return nil, nil, false
	}

	// Step 3: Pick i3 maximizing distance to plane (i0, i1, i2).
	baseN := mcolNormalize(mcolCross(mcolSub(pts[i1], pts[i0]), mcolSub(pts[i2], pts[i0])))
	baseD := mcolDot(baseN, pts[i0])
	i3 := -1
	bestPlaneDist := -1.0
	for i := range pts {
		if i == i0 || i == i1 || i == i2 {
			continue
		}
		dist := math.Abs(mcolDot(baseN, pts[i]) - baseD)
		if dist > bestPlaneDist {
			bestPlaneDist = dist
			i3 = i
		}
	}
	if i3 < 0 || bestPlaneDist <= planeEps {
		return nil, nil, false
	}

	// Interior centroid of the initial tetrahedron; stays strictly inside the hull.
	interior := mcolScale(mcolAdd(mcolAdd(pts[i0], pts[i1]), mcolAdd(pts[i2], pts[i3])), 0.25)

	makeFace := func(a, b, c int) (mcolHullFace, bool) {
		cr := mcolCross(mcolSub(pts[b], pts[a]), mcolSub(pts[c], pts[a]))
		ln := math.Sqrt(mcolDot(cr, cr))
		if ln <= mcolEps {
			return mcolHullFace{}, false
		}
		n := mcolScale(cr, 1.0/ln)
		if mcolDot(n, mcolSub(interior, pts[a])) > 0 {
			b, c = c, b
			n = mcolScale(n, -1.0)
		}
		return mcolHullFace{
			v:     [3]int{a, b, c},
			n:     n,
			d:     mcolDot(n, pts[a]),
			alive: true,
		}, true
	}

	initTris := [4][3]int{
		{i0, i1, i2},
		{i0, i3, i1},
		{i1, i3, i2},
		{i2, i3, i0},
	}
	faces := make([]mcolHullFace, 0, 64)
	for _, t := range initTris {
		f, ok := makeFace(t[0], t[1], t[2])
		if !ok {
			return nil, nil, false
		}
		faces = append(faces, f)
	}

	// Assign every non-simplex point to the face with maximum positive distance > planeEps.
	for i := range pts {
		if i == i0 || i == i1 || i == i2 || i == i3 {
			continue
		}
		bestF := -1
		bestDist := planeEps
		for fi := range faces {
			dist := mcolDot(faces[fi].n, pts[i]) - faces[fi].d
			if dist > bestDist {
				bestDist = dist
				bestF = fi
			}
		}
		if bestF >= 0 {
			faces[bestF].outside = append(faces[bestF].outside, i)
		}
	}

	// Incremental hull expansion.
	maxIters := len(pts) + 16
	for iter := 0; iter < maxIters; iter++ {
		// Find the alive face with the furthest outside point (deterministic tie-break).
		seedFace := -1
		apex := -1
		bestDist := planeEps
		for fi := range faces {
			if !faces[fi].alive || len(faces[fi].outside) == 0 {
				continue
			}
			for _, pi := range faces[fi].outside {
				dist := mcolDot(faces[fi].n, pts[pi]) - faces[fi].d
				if dist > bestDist {
					bestDist = dist
					seedFace = fi
					apex = pi
				}
			}
		}
		if seedFace < 0 || apex < 0 {
			break
		}

		// Mark all alive faces visible from apex (dist > -visEps merges coplanar faces cleanly).
		visible := make([]int, 0, 16)
		for fi := range faces {
			if !faces[fi].alive {
				continue
			}
			dist := mcolDot(faces[fi].n, pts[apex]) - faces[fi].d
			if fi == seedFace || dist > -visEps {
				faces[fi].alive = false
				visible = append(visible, fi)
			}
		}

		// Collect directed edges of visible faces; horizon edges are those whose
		// opposite directed edge is not in the visible set.
		edgeSet := make(map[mcolEdgeKey]struct{}, len(visible)*3)
		for _, fi := range visible {
			v := faces[fi].v
			edgeSet[mcolEdgeKey{v[0], v[1]}] = struct{}{}
			edgeSet[mcolEdgeKey{v[1], v[2]}] = struct{}{}
			edgeSet[mcolEdgeKey{v[2], v[0]}] = struct{}{}
		}

		horizon := make([]mcolEdgeKey, 0, len(visible)+2)
		for _, fi := range visible {
			v := faces[fi].v
			edges := [3]mcolEdgeKey{{v[0], v[1]}, {v[1], v[2]}, {v[2], v[0]}}
			for _, e := range edges {
				if _, shared := edgeSet[mcolEdgeKey{e.B, e.A}]; !shared {
					horizon = append(horizon, e)
				}
			}
		}
		if len(horizon) < 3 {
			// Numerical degeneracy; abort hull and let caller fall back to box.
			return nil, nil, false
		}

		// Create new faces connecting each horizon edge to apex.
		newStart := len(faces)
		for _, e := range horizon {
			f, ok := makeFace(e.A, e.B, apex)
			if !ok {
				return nil, nil, false
			}
			faces = append(faces, f)
		}

		// Reassign orphaned outside points from removed faces.
		for _, fi := range visible {
			orphans := faces[fi].outside
			faces[fi].outside = nil
			for _, pi := range orphans {
				if pi == apex {
					continue
				}
				bestF := -1
				bestD := planeEps
				// Check newly added faces first.
				for nfi := newStart; nfi < len(faces); nfi++ {
					dist := mcolDot(faces[nfi].n, pts[pi]) - faces[nfi].d
					if dist > bestD {
						bestD = dist
						bestF = nfi
					}
				}
				// Also check surviving alive faces in case the point was outside multiple faces.
				if bestF < 0 {
					for sfi := 0; sfi < newStart; sfi++ {
						if !faces[sfi].alive {
							continue
						}
						dist := mcolDot(faces[sfi].n, pts[pi]) - faces[sfi].d
						if dist > bestD {
							bestD = dist
							bestF = sfi
						}
					}
				}
				if bestF >= 0 {
					faces[bestF].outside = append(faces[bestF].outside, pi)
				}
			}
		}
	}

	// Collect alive faces and compact vertex indices so zero internal vertices remain.
	remap := make(map[int]int, 64)
	hullVerts := make([][3]float64, 0, 64)
	hullTris := make([][3]int, 0, len(faces))

	getVert := func(oldIdx int) int {
		if idx, ok := remap[oldIdx]; ok {
			return idx
		}
		idx := len(hullVerts)
		remap[oldIdx] = idx
		hullVerts = append(hullVerts, pts[oldIdx])
		return idx
	}

	for fi := range faces {
		if !faces[fi].alive {
			continue
		}
		v := faces[fi].v
		a, b, c := getVert(v[0]), getVert(v[1]), getVert(v[2])
		hullTris = append(hullTris, [3]int{a, b, c})
	}
	if len(hullVerts) < 4 || len(hullTris) < 4 {
		return nil, nil, false
	}
	return hullVerts, hullTris, true
}

func mcolBuildHull(pts [][3]float64, margin float64) (mcolMeshData, bool) {
	hullVerts, hullTris, ok := mcolQuickhull3D(pts)
	if !ok {
		return mcolMeshData{}, false
	}

	// If margin > 0, push each hull vertex outward so every face plane moves out
	// by at least margin, then re-hull the inflated vertices to guarantee strict
	// convexity and outward orientation.
	if margin > 0 {
		inflated := mcolInflateHullVertices(hullVerts, hullTris, margin)
		h2Verts, h2Tris, ok2 := mcolQuickhull3D(inflated)
		if !ok2 {
			return mcolMeshData{}, false
		}
		hullVerts, hullTris = h2Verts, h2Tris
	}

	// Compute smooth outward vertex normals as normalized sum of incident face normals.
	vNorms := make([][3]float64, len(hullVerts))
	for _, t := range hullTris {
		fn := mcolNormalize(mcolCross(
			mcolSub(hullVerts[t[1]], hullVerts[t[0]]),
			mcolSub(hullVerts[t[2]], hullVerts[t[0]]),
		))
		vNorms[t[0]] = mcolAdd(vNorms[t[0]], fn)
		vNorms[t[1]] = mcolAdd(vNorms[t[1]], fn)
		vNorms[t[2]] = mcolAdd(vNorms[t[2]], fn)
	}

	// Compute bounds and center for UVs and report metrics.
	bmin, bmax := hullVerts[0], hullVerts[0]
	for _, v := range hullVerts[1:] {
		for a := range 3 {
			if v[a] < bmin[a] {
				bmin[a] = v[a]
			}
			if v[a] > bmax[a] {
				bmax[a] = v[a]
			}
		}
	}
	center := [3]float64{
		0.5 * (bmin[0] + bmax[0]),
		0.5 * (bmin[1] + bmax[1]),
		0.5 * (bmin[2] + bmax[2]),
	}
	maxR2 := 0.0
	positions := make([]math3d.Vec3, len(hullVerts))
	normals := make([]math3d.Vec3, len(hullVerts))
	uvs := make([]math3d.Vec2, len(hullVerts))
	for i, v := range hullVerts {
		positions[i] = mcolToVec3(v)
		n := mcolNormalize(vNorms[i])
		if mcolDot(n, n) < 0.5 {
			n = mcolNormalize(mcolSub(v, center))
		}
		normals[i] = mcolToVec3(n)
		// Spherical UV projection from center.
		rel := mcolNormalize(mcolSub(v, center))
		u := float32(0.5 + math.Atan2(rel[2], rel[0])/mcolTwoPi)
		vv := float32(0.5 - math.Asin(mcolClamp64(rel[1], -1, 1))/math.Pi)
		uvs[i] = math3d.Vec2{X: u, Y: vv}
		if d2 := mcolDist2(v, center); d2 > maxR2 {
			maxR2 = d2
		}
	}

	indices := make([]uint32, 0, len(hullTris)*3)
	for _, t := range hullTris {
		indices = append(indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
	}

	// Verify closed outward orientation (positive signed volume).
	if mcolSignedVolume(positions, indices) <= 0 {
		return mcolMeshData{}, false
	}

	return mcolMeshData{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		indices:   indices,
		center:    center,
		radius:    math.Sqrt(maxR2),
		height:    bmax[1] - bmin[1],
		shape:     "hull",
	}, true
}

func mcolInflateHullVertices(verts [][3]float64, tris [][3]int, margin float64) [][3]float64 {
	// Collect incident face normals per vertex.
	inc := make([][][3]float64, len(verts))
	for _, t := range tris {
		fn := mcolNormalize(mcolCross(
			mcolSub(verts[t[1]], verts[t[0]]),
			mcolSub(verts[t[2]], verts[t[0]]),
		))
		inc[t[0]] = append(inc[t[0]], fn)
		inc[t[1]] = append(inc[t[1]], fn)
		inc[t[2]] = append(inc[t[2]], fn)
	}

	out := make([][3]float64, len(verts))
	for i, v := range verts {
		var sum [3]float64
		for _, fn := range inc[i] {
			sum = mcolAdd(sum, fn)
		}
		dir := mcolNormalize(sum)
		minCos := 1.0
		for _, fn := range inc[i] {
			if c := mcolDot(dir, fn); c < minCos {
				minCos = c
			}
		}
		if minCos < 0.25 {
			minCos = 0.25
		}
		out[i] = mcolAdd(v, mcolScale(dir, margin/minCos))
	}
	return out
}

// --- Math & utility helpers ---

func mcolComputeMeshBounds(positions []math3d.Vec3) ([3]float64, [3]float64) {
	bmin := [3]float64{float64(positions[0].X), float64(positions[0].Y), float64(positions[0].Z)}
	bmax := bmin
	for _, p := range positions[1:] {
		v := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		for a := range 3 {
			if v[a] < bmin[a] {
				bmin[a] = v[a]
			}
			if v[a] > bmax[a] {
				bmax[a] = v[a]
			}
		}
	}
	return bmin, bmax
}

func mcolSignedVolume(positions []math3d.Vec3, indices []uint32) float64 {
	sum := 0.0
	for i := 0; i+2 < len(indices); i += 3 {
		p0 := positions[indices[i]]
		p1 := positions[indices[i+1]]
		p2 := positions[indices[i+2]]
		v0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
		v1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
		v2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
		sum += mcolDot(v0, mcolCross(v1, v2))
	}
	return sum / 6.0
}

func mcolToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{
		X: mcolCleanZero32(float32(v[0])),
		Y: mcolCleanZero32(float32(v[1])),
		Z: mcolCleanZero32(float32(v[2])),
	}
}

func mcolAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mcolSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcolScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mcolDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcolCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcolDist2(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func mcolNormalize(v [3]float64) [3]float64 {
	ln := math.Sqrt(mcolDot(v, v))
	if ln <= mcolEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / ln, v[1] / ln, v[2] / ln}
}

func mcolClamp64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mcolNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mcolIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcolIsFiniteVec3(v [3]float64) bool {
	return mcolIsFinite(v[0]) && mcolIsFinite(v[1]) && mcolIsFinite(v[2])
}

func mcolIncludeBounds(p [3]float64, bmin, bmax *[3]float64, has *bool) {
	if !*has {
		*bmin = p
		*bmax = p
		*has = true
		return
	}
	for a := range 3 {
		if p[a] < bmin[a] {
			bmin[a] = p[a]
		}
		if p[a] > bmax[a] {
			bmax[a] = p[a]
		}
	}
}

func mcolCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mcolCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mcolCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{mcolCleanZero64(v[0]), mcolCleanZero64(v[1]), mcolCleanZero64(v[2])}
}

func mcolWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshcollider-*.tmp")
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
