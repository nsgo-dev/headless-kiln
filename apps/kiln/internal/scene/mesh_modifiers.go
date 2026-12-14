package scene

import (
	"context"
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// WeightedNormalMode selects how face normals are weighted at each vertex.
type WeightedNormalMode string

const (
	WeightedNormalArea      WeightedNormalMode = "area"
	WeightedNormalAngle     WeightedNormalMode = "angle"
	WeightedNormalAreaAngle WeightedNormalMode = "area-angle"
)

// DisplaceKind selects the procedural noise function for displacement.
type DisplaceKind string

const (
	DisplaceFBM     DisplaceKind = "fbm"
	DisplaceVoronoi DisplaceKind = "voronoi"
	DisplaceWave    DisplaceKind = "wave"
)

// MeshModifiersOptions configures Blender-style game mesh modifiers in ApplyMeshModifiers.
type MeshModifiersOptions struct {
	// WeldDistance merges vertices within this Euclidean distance (> 0), remapping indices and dropping degenerate triangles.
	WeldDistance float64

	// LatticePath loads a YAML 3D FFD lattice grid mapped onto the mesh's world bounds.
	// Lattice lets Go callers supply a LatticeSpec directly instead of loading a file.
	LatticePath string
	Lattice     *LatticeSpec

	// CastShape morphs vertices toward a sphere, cylinder, or cuboid of CastRadius (<= 0 auto-computed from bounds) with blend CastFactor in [-1, 2].
	CastShape  CastShape
	CastFactor float64
	CastRadius float64

	// WaveHeight, WaveWidth (> 0), WaveSpeed, WaveOffset and WaveAxis apply radial or directional sine-wave displacement along +Y.
	WaveHeight   float64
	WaveWidth    float64
	WaveSpeed    float64
	WaveSpeedSet bool
	WaveOffset   float64
	WaveAxis     WaveAxis

	// ShearAxis, ShearDir and ShearAmount linearly shear vertices along ShearDir proportional to normalized position along ShearAxis.
	ShearAxis   string
	ShearDir    string
	ShearAmount float64

	// StretchAxis and StretchFactor apply volume-preserving squash-and-stretch along StretchAxis.
	StretchAxis   string
	StretchFactor float64

	// DisplaceType, DisplaceStrength and DisplaceScale apply deterministic procedural displacement along smoothed vertex normals.
	DisplaceType     DisplaceKind
	DisplaceStrength float64
	DisplaceScale    float64 // defaults to 1 when <= 0

	// ShrinkwrapTarget loads a target mesh (.glb/.gltf/.obj/.stl) and projects vertices onto its nearest surface point plus ShrinkwrapOffset along the target surface normal.
	// ShrinkwrapTris lets Go callers supply world-space target triangles directly instead of loading a file.
	ShrinkwrapTarget string
	ShrinkwrapOffset float64
	ShrinkwrapTris   [][3][3]float64

	// SolidifyThickness adds shell thickness (> 0) along smoothed vertex normals with a reversed inner shell and stitched rim quads.
	// SolidifyOffset in [-1, 1] places the shell (-1 inward, 0 centered, +1 outward).
	SolidifyThickness float64
	SolidifyOffset    float64

	// ArrayCount (> 1) instances each visible part linearly (ArrayOffset) or radially (ArrayRadialAxis, ArrayRadialDeg).
	ArrayCount      int
	ArrayOffset     math3d.Vec3
	ArrayOffsetSet  bool
	ArrayRadialAxis string  // "", "x", "y", or "z"
	ArrayRadialDeg  float64 // rotation step in degrees per copy

	// EdgeSplit splits vertices along sharp edges whose dihedral angle exceeds EdgeSplitAngle (0..180) and recomputes per-group normals.
	EdgeSplit      bool
	EdgeSplitAngle float64

	// WeightedNormal recomputes vertex normals weighted by face area and/or corner angle within each smoothing group.
	WeightedNormal     bool
	WeightedNormalMode WeightedNormalMode
}

func (o MeshModifiersOptions) hasWeld() bool {
	return o.WeldDistance > 0
}

func (o MeshModifiersOptions) hasLattice() bool {
	return o.LatticePath != "" || o.Lattice != nil
}

func (o MeshModifiersOptions) hasCast() bool {
	return o.CastShape != "" && o.CastFactor != 0
}

func (o MeshModifiersOptions) hasWave() bool {
	return o.WaveHeight != 0 && o.WaveWidth > 0
}

func (o MeshModifiersOptions) hasShear() bool {
	return o.ShearAxis != "" && o.ShearDir != "" && o.ShearAxis != o.ShearDir && o.ShearAmount != 0
}

func (o MeshModifiersOptions) hasStretch() bool {
	return o.StretchAxis != "" && o.StretchFactor != 0
}

func (o MeshModifiersOptions) hasExtraDeformers() bool {
	return o.hasLattice() || o.hasCast() || o.hasWave() || o.hasShear() || o.hasStretch()
}

func (o MeshModifiersOptions) hasDisplace() bool {
	return o.DisplaceType != "" && o.DisplaceStrength != 0
}

func (o MeshModifiersOptions) hasShrinkwrap() bool {
	return o.ShrinkwrapTarget != "" || len(o.ShrinkwrapTris) > 0
}

func (o MeshModifiersOptions) hasSolidify() bool {
	return o.SolidifyThickness > 0
}

func (o MeshModifiersOptions) hasArray() bool {
	return o.ArrayCount > 1
}

func (o MeshModifiersOptions) hasDeformOrTopology() bool {
	return o.hasExtraDeformers() || o.hasDisplace() || o.hasShrinkwrap() || o.hasSolidify() || o.hasArray()
}

func (o MeshModifiersOptions) hasShading() bool {
	return o.EdgeSplit || o.WeightedNormal
}

// morphRefused returns the first modifier flag that cannot carry morph targets, or "".
func (o MeshModifiersOptions) morphRefused() string {
	switch {
	case o.hasWeld():
		return "-weld"
	case o.hasLattice():
		return "-lattice"
	case o.hasCast():
		return "-cast"
	case o.hasWave():
		return "-wave"
	case o.hasShear():
		return "-shear"
	case o.hasStretch():
		return "-stretch"
	case o.hasDisplace():
		return "-displace"
	case o.hasShrinkwrap():
		return "-shrinkwrap"
	case o.hasSolidify():
		return "-solidify"
	case o.hasArray():
		return "-array"
	case o.EdgeSplit:
		return "-edge-split"
	}
	return ""
}

// firstLabel returns the first active modifier flag name, or "".
func (o MeshModifiersOptions) firstLabel() string {
	switch {
	case o.hasWeld():
		return "-weld"
	case o.hasLattice():
		return "-lattice"
	case o.hasCast():
		return "-cast"
	case o.hasWave():
		return "-wave"
	case o.hasShear():
		return "-shear"
	case o.hasStretch():
		return "-stretch"
	case o.hasDisplace():
		return "-displace"
	case o.hasShrinkwrap():
		return "-shrinkwrap"
	case o.hasSolidify():
		return "-solidify"
	case o.hasArray():
		return "-array"
	case o.EdgeSplit:
		return "-edge-split"
	case o.WeightedNormal:
		return "-weighted-normal"
	}
	return ""
}

// modifierTriIndices returns m's triangle indices, synthesizing sequential indices for unindexed meshes.
func modifierTriIndices(m render3d.Mesh) []uint32 {
	if len(m.Indices) >= 3 {
		return m.Indices
	}
	n := (len(m.Positions) / 3) * 3
	idx := make([]uint32, n)
	for i := range n {
		idx[i] = uint32(i)
	}
	return idx
}

// applyInRigidWorld transforms a rigid part's mesh into world space when wm is non-identity and invertible, runs fn, and maps the result back into local space.
func applyInRigidWorld(m render3d.Mesh, vc []math3d.Vec4, wm math3d.Mat4, fn func(render3d.Mesh, []math3d.Vec4) (render3d.Mesh, []math3d.Vec4)) (render3d.Mesh, []math3d.Vec4) {
	if wm == math3d.Mat4Identity() {
		return fn(m, vc)
	}
	inv, ok := wm.Inverse()
	if !ok {
		return fn(m, vc)
	}
	flip := mat3Det(wm) < 0
	in := cloneMesh(m)
	nMat := normalMatrix3(wm)
	for i, p := range in.Positions {
		in.Positions[i] = wm.TransformPoint(p)
	}
	for i, n := range in.Normals {
		wn := mulMat3Vec3(nMat, n)
		if wn.LenSq() > 1e-12 {
			wn = wn.Norm()
		}
		in.Normals[i] = wn
	}
	inVC := vc
	if flip {
		inVC = flipMeshWinding(&in, inVC)
	}
	out, outVC := fn(in, inVC)
	invNMat := normalMatrix3(inv)
	for i, p := range out.Positions {
		out.Positions[i] = inv.TransformPoint(p)
	}
	for i, n := range out.Normals {
		ln := mulMat3Vec3(invNMat, n)
		if ln.LenSq() > 1e-12 {
			ln = ln.Norm()
		}
		out.Normals[i] = ln
	}
	if flip {
		outVC = flipMeshWinding(&out, outVC)
	}
	return out, outVC
}

// applyWeldModifier welds vertices within opts.WeldDistance on every visible part.
func applyWeldModifier(ctx context.Context, b *scenemodel.Built, dist float64, mm *meshMutator) error {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			if err := ctx.Err(); err != nil {
				return err
			}
			p := &d.Parts[pi]
			var (
				out  render3d.Mesh
				vc   []math3d.Vec4
				skin *scenemodel.PartSkin
			)
			if partSkinned(d, p) {
				out, vc, skin = weldMeshByDistance(p.Mesh, dist, vertexExtras{Colors: p.VertexColors}, p.Skin)
			} else {
				out, vc = applyInRigidWorld(p.Mesh, p.VertexColors, wm, func(m render3d.Mesh, c []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) {
					wmOut, wmVC, _ := weldMeshByDistance(m, dist, vertexExtras{Colors: c}, nil)
					return wmOut, wmVC
				})
			}
			if err := mm.set(d, pi, out, vc, skin, "-weld"); err != nil {
				return err
			}
		}
	}
	return nil
}

// weldMeshByDistance merges vertices within Euclidean distance dist using a deterministic spatial hash grid and union-find, remaps triangle indices, drops degenerate triangles, and compacts unreferenced vertices.
func weldMeshByDistance(m render3d.Mesh, dist float64, ex vertexExtras, skin *scenemodel.PartSkin) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	nV := len(m.Positions)
	if nV == 0 || dist <= 0 {
		return cloneMesh(m), ex.Colors, skin
	}
	type cellKey struct{ x, y, z int64 }
	cellOf := func(p math3d.Vec3) cellKey {
		return cellKey{
			x: int64(math.Floor(float64(p.X) / dist)),
			y: int64(math.Floor(float64(p.Y) / dist)),
			z: int64(math.Floor(float64(p.Z) / dist)),
		}
	}

	parent := make([]int, nV)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		// Always attach larger root under smaller root for deterministic cluster roots.
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}

	distSq := dist * dist
	grid := make(map[cellKey][]int, nV)
	for i, p := range m.Positions {
		ck := cellOf(p)
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					nk := cellKey{ck.x + dx, ck.y + dy, ck.z + dz}
					for _, j := range grid[nk] {
						q := m.Positions[j]
						ddx := px - float64(q.X)
						ddy := py - float64(q.Y)
						ddz := pz - float64(q.Z)
						if ddx*ddx+ddy*ddy+ddz*ddz <= distSq {
							union(i, j)
						}
					}
				}
			}
		}
		grid[ck] = append(grid[ck], i)
	}

	// Collect members per canonical root in deterministic vertex order.
	members := make([][]int, nV)
	for i := range nV {
		r := find(i)
		members[r] = append(members[r], i)
	}

	srcIdx := modifierTriIndices(m)
	hasN := len(m.Normals) == nV
	hasUV := len(m.UVs) == nV
	hasUV2 := len(m.UV2s) == nV
	hasC := len(m.Colors) == nV
	hasVC := len(ex.Colors) == nV
	hasSkin := skin != nil && len(skin.Joints) == nV && len(skin.Weights) == nV

	// Remap triangles and keep only non-degenerate ones, tracking used roots.
	rootToOut := make([]int32, nV)
	for i := range rootToOut {
		rootToOut[i] = -1
	}
	var outRoots []int
	getOut := func(r int) uint32 {
		if rootToOut[r] < 0 {
			rootToOut[r] = int32(len(outRoots))
			outRoots = append(outRoots, r)
		}
		return uint32(rootToOut[r])
	}

	outIndices := make([]uint32, 0, len(srcIdx))
	for ti := 0; ti+2 < len(srcIdx); ti += 3 {
		i0, i1, i2 := int(srcIdx[ti]), int(srcIdx[ti+1]), int(srcIdx[ti+2])
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		r0, r1, r2 := find(i0), find(i1), find(i2)
		if r0 == r1 || r1 == r2 || r2 == r0 {
			continue
		}
		outIndices = append(outIndices, getOut(r0), getOut(r1), getOut(r2))
	}

	nOut := len(outRoots)
	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, nOut),
		Indices:   outIndices,
	}
	if hasN {
		out.Normals = make([]math3d.Vec3, nOut)
	}
	if hasUV {
		out.UVs = make([]math3d.Vec2, nOut)
	}
	if hasUV2 {
		out.UV2s = make([]math3d.Vec2, nOut)
	}
	if hasC {
		out.Colors = make([]core.Color, nOut)
	}
	var outVC []math3d.Vec4
	if hasVC {
		outVC = make([]math3d.Vec4, nOut)
	}
	var outSkin *scenemodel.PartSkin
	if hasSkin {
		outSkin = &scenemodel.PartSkin{
			Joints:  make([][4]uint16, nOut),
			Weights: make([]math3d.Vec4, nOut),
		}
	}

	for oi, r := range outRoots {
		ms := members[r]
		inv := 1.0 / float64(len(ms))
		var px, py, pz float64
		var nx, ny, nz float64
		var ux, uy, u2x, u2y float64
		var c0, c1, c2, c3 float64
		var vcx, vcy, vcz, vcw float64
		for _, vi := range ms {
			p := m.Positions[vi]
			px += float64(p.X)
			py += float64(p.Y)
			pz += float64(p.Z)
			if hasN {
				n := m.Normals[vi]
				nx += float64(n.X)
				ny += float64(n.Y)
				nz += float64(n.Z)
			}
			if hasUV {
				u := m.UVs[vi]
				ux += float64(u.X)
				uy += float64(u.Y)
			}
			if hasUV2 {
				u2 := m.UV2s[vi]
				u2x += float64(u2.X)
				u2y += float64(u2.Y)
			}
			if hasC {
				c := m.Colors[vi]
				c0 += float64(c & 0xFF)
				c1 += float64((c >> 8) & 0xFF)
				c2 += float64((c >> 16) & 0xFF)
				c3 += float64((c >> 24) & 0xFF)
			}
			if hasVC {
				v := ex.Colors[vi]
				vcx += float64(v.X)
				vcy += float64(v.Y)
				vcz += float64(v.Z)
				vcw += float64(v.W)
			}
		}
		out.Positions[oi] = math3d.Vec3{X: float32(px * inv), Y: float32(py * inv), Z: float32(pz * inv)}
		if hasN {
			nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if nLen > 1e-12 {
				out.Normals[oi] = math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
			} else {
				out.Normals[oi] = math3d.Vec3{Y: 1}
			}
		}
		if hasUV {
			out.UVs[oi] = math3d.Vec2{X: float32(ux * inv), Y: float32(uy * inv)}
		}
		if hasUV2 {
			out.UV2s[oi] = math3d.Vec2{X: float32(u2x * inv), Y: float32(u2y * inv)}
		}
		if hasC {
			b0 := core.Color(min(max(math.Round(c0*inv), 0), 255))
			b1 := core.Color(min(max(math.Round(c1*inv), 0), 255))
			b2 := core.Color(min(max(math.Round(c2*inv), 0), 255))
			b3 := core.Color(min(max(math.Round(c3*inv), 0), 255))
			out.Colors[oi] = b0 | (b1 << 8) | (b2 << 16) | (b3 << 24)
		}
		if hasVC {
			outVC[oi] = math3d.Vec4{X: float32(vcx * inv), Y: float32(vcy * inv), Z: float32(vcz * inv), W: float32(vcw * inv)}
		}
		if hasSkin {
			outSkin.Joints[oi] = skin.Joints[r]
			outSkin.Weights[oi] = skin.Weights[r]
		}
	}
	return out, outVC, outSkin
}

// applyDeformAndTopologyModifiers runs displace, shrinkwrap, solidify, and array in order.
func applyDeformAndTopologyModifiers(ctx context.Context, b *scenemodel.Built, opts MeshModifiersOptions, mm *meshMutator) error {
	if !opts.hasDeformOrTopology() {
		return nil
	}
	// Vertex-count-preserving deformers (lattice, cast, wave, shear, stretch, displace, shrinkwrap) run together in a single world-space pass that supports skinned parts cleanly.
	if opts.hasExtraDeformers() || opts.hasDisplace() || opts.hasShrinkwrap() {
		label := opts.firstLabel()
		if label == "" || label == "-weld" {
			switch {
			case opts.hasLattice():
				label = "-lattice"
			case opts.hasCast():
				label = "-cast"
			case opts.hasWave():
				label = "-wave"
			case opts.hasShear():
				label = "-shear"
			case opts.hasStretch():
				label = "-stretch"
			case opts.hasDisplace():
				label = "-displace"
			default:
				label = "-shrinkwrap"
			}
		}
		cl, err := resolveLattice(opts)
		if err != nil {
			return err
		}
		var bvh *surfaceBVH
		if opts.hasShrinkwrap() {
			tris := opts.ShrinkwrapTris
			if len(tris) == 0 {
				verts, idx, err := LoadMeshTriangles(opts.ShrinkwrapTarget)
				if err != nil {
					return fmt.Errorf("-shrinkwrap %s: %w", opts.ShrinkwrapTarget, err)
				}
				tris = make([][3][3]float64, len(idx))
				for i, t := range idx {
					tris[i] = [3][3]float64{verts[t[0]], verts[t[1]], verts[t[2]]}
				}
			}
			if len(tris) == 0 {
				return fmt.Errorf("-shrinkwrap: target mesh has no triangles")
			}
			bvh = newSurfaceBVH(tris)
		}

		ws, err := enterWorldSpace(b, mm, label)
		if err != nil {
			return err
		}
		if opts.hasExtraDeformers() {
			if err := applyExtraDeformers(ctx, b, opts, cl, mm); err != nil {
				return err
			}
		}
		if opts.hasDisplace() {
			scale := opts.DisplaceScale
			if scale <= 0 {
				scale = 1
			}
			for _, d := range b.Drawables {
				if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
					continue
				}
				for pi := range d.Parts {
					if err := ctx.Err(); err != nil {
						return err
					}
					p := &d.Parts[pi]
					dm := displaceMesh(p.Mesh, opts.DisplaceType, opts.DisplaceStrength, scale)
					if err := mm.set(d, pi, dm, p.VertexColors, p.Skin, "-displace"); err != nil {
						return err
					}
				}
			}
		}
		if bvh != nil {
			for _, d := range b.Drawables {
				if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
					continue
				}
				for pi := range d.Parts {
					if err := ctx.Err(); err != nil {
						return err
					}
					p := &d.Parts[pi]
					sm := shrinkwrapMesh(p.Mesh, bvh, opts.ShrinkwrapOffset)
					if err := mm.set(d, pi, sm, p.VertexColors, p.Skin, "-shrinkwrap"); err != nil {
						return err
					}
				}
			}
		}
		if err := ws.leave(b, mm, label); err != nil {
			return err
		}
	}

	if opts.hasSolidify() {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			wm := d.Node.WorldMatrix()
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return err
				}
				p := &d.Parts[pi]
				var (
					out  render3d.Mesh
					vc   []math3d.Vec4
					skin *scenemodel.PartSkin
				)
				if partSkinned(d, p) {
					out, vc, skin = solidifyMesh(p.Mesh, opts.SolidifyThickness, opts.SolidifyOffset, vertexExtras{Colors: p.VertexColors}, p.Skin)
				} else {
					out, vc = applyInRigidWorld(p.Mesh, p.VertexColors, wm, func(m render3d.Mesh, c []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) {
						sm, svc, _ := solidifyMesh(m, opts.SolidifyThickness, opts.SolidifyOffset, vertexExtras{Colors: c}, nil)
						return sm, svc
					})
				}
				if err := mm.set(d, pi, out, vc, skin, "-solidify"); err != nil {
					return err
				}
			}
		}
	}

	if opts.hasArray() {
		ws, err := enterWorldSpace(b, mm, "-array")
		if err != nil {
			return err
		}
		offset := opts.ArrayOffset
		if !opts.ArrayOffsetSet && opts.ArrayRadialAxis == "" {
			if bounds, ok := workingBounds(b); ok && bounds.Size().X > 1e-6 {
				offset = math3d.Vec3{X: bounds.Size().X}
			} else {
				offset = math3d.Vec3{X: 1}
			}
		}
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return err
				}
				p := &d.Parts[pi]
				am, vc := arrayMesh(p.Mesh, vertexExtras{Colors: p.VertexColors}, opts.ArrayCount, offset, opts.ArrayRadialAxis, opts.ArrayRadialDeg)
				if err := mm.set(d, pi, am, vc, nil, "-array"); err != nil {
					return err
				}
			}
		}
		if err := ws.leave(b, mm, "-array"); err != nil {
			return err
		}
	}

	return nil
}

// smoothedPositionNormals computes area-weighted unit normals welded by quantized position, so displacement and solidify never tear split seams apart.
func smoothedPositionNormals(m render3d.Mesh) ([]math3d.Vec3, []int) {
	nV := len(m.Positions)
	keyToWeld := make(map[quantVert]int, nV)
	vertToWeld := make([]int, nV)
	nW := 0
	for i, p := range m.Positions {
		k := quantizeWorld(p)
		wi, ok := keyToWeld[k]
		if !ok {
			wi = nW
			keyToWeld[k] = wi
			nW++
		}
		vertToWeld[i] = wi
	}
	accum := make([][3]float64, nW)
	idx := modifierTriIndices(m)
	for ti := 0; ti+2 < len(idx); ti += 3 {
		i0, i1, i2 := int(idx[ti]), int(idx[ti+1]), int(idx[ti+2])
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		fn := cross3(e1, e2)
		for _, vi := range [3]int{i0, i1, i2} {
			w := vertToWeld[vi]
			accum[w][0] += fn[0]
			accum[w][1] += fn[1]
			accum[w][2] += fn[2]
		}
	}
	norms := make([]math3d.Vec3, nW)
	for w, a := range accum {
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > 1e-12 {
			norms[w] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
		} else {
			norms[w] = math3d.Vec3{Y: 1}
		}
	}
	return norms, vertToWeld
}

// displaceNoise evaluates deterministic procedural noise in [-1, 1] at world position p scaled by scale.
func displaceNoise(kind DisplaceKind, p math3d.Vec3, scale float64) float64 {
	x := float64(p.X) * scale
	y := float64(p.Y) * scale
	z := float64(p.Z) * scale
	const seed uint64 = 0x6b696c6e64697370 // "kilndisp"
	switch kind {
	case DisplaceVoronoi:
		f1, _ := voronoi3(x, y, z, seed)
		if f1 > 1 {
			f1 = 1
		}
		return 1.0 - 2.0*f1
	case DisplaceWave:
		return math.Sin(2.0 * math.Pi * (x + 0.7*y + 0.5*z))
	default: // DisplaceFBM
		var sum, norm float64
		amp, freq := 1.0, 1.0
		for oct := range 4 {
			sum += amp * perlin3(x*freq, y*freq, z*freq, seed+uint64(oct)*0x9e3779b97f4a7c15)
			norm += amp
			amp *= 0.5
			freq *= 2.0
		}
		return sum / norm
	}
}

// displaceMesh displaces vertices along smoothed position normals using deterministic procedural noise, then recomputes normals per smoothing group.
func displaceMesh(m render3d.Mesh, kind DisplaceKind, strength, scale float64) render3d.Mesh {
	if len(m.Positions) < 3 || strength == 0 {
		return cloneMesh(m)
	}
	out := cloneMesh(m)
	groups, nG := smoothGroups(out)
	weldNorms, vertToWeld := smoothedPositionNormals(out)
	for i, p := range out.Positions {
		n := weldNorms[vertToWeld[i]]
		d := float32(strength * displaceNoise(kind, p, scale))
		out.Positions[i] = p.Add(n.Scale(d))
	}
	recomputeSmoothNormals(&out, groups, nG)
	return out
}

// shrinkwrapMesh projects every vertex of m onto the closest surface point of bvh, shifted by offset along the target triangle's unit normal, and recomputes normals per smoothing group.
func shrinkwrapMesh(m render3d.Mesh, bvh *surfaceBVH, offset float64) render3d.Mesh {
	if len(m.Positions) == 0 || bvh == nil || len(bvh.tris) == 0 {
		return cloneMesh(m)
	}
	out := cloneMesh(m)
	groups, nG := smoothGroups(out)
	hasN := len(out.Normals) == len(out.Positions)
	for i, p := range out.Positions {
		p64 := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		ti, _ := bvh.closest(p64, nil)
		if ti < 0 {
			continue
		}
		t := &bvh.tris[ti]
		q, _, _ := closestPointOnTri(p64, t[0], t[1], t[2])
		if offset != 0 {
			fn := cross3(sub3(t[1], t[0]), sub3(t[2], t[0]))
			l := math.Sqrt(dot3(fn, fn))
			var dir [3]float64
			if l > 1e-12 {
				dir = [3]float64{fn[0] / l, fn[1] / l, fn[2] / l}
			} else if hasN {
				n := out.Normals[i]
				dir = [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
			}
			q[0] += dir[0] * offset
			q[1] += dir[1] * offset
			q[2] += dir[2] * offset
		}
		out.Positions[i] = math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])}
	}
	recomputeSmoothNormals(&out, groups, nG)
	return out
}

// solidifyMesh adds shell thickness along smoothed vertex normals with a reversed inner shell and stitched rim quads (2 triangles per boundary edge).
func solidifyMesh(m render3d.Mesh, thickness, offset float64, ex vertexExtras, skin *scenemodel.PartSkin) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	nV := len(m.Positions)
	if nV < 3 || thickness <= 0 {
		return cloneMesh(m), ex.Colors, skin
	}
	offset = min(max(offset, -1), 1)
	outerShift := float32(thickness * (offset + 1) * 0.5)
	innerShift := float32(thickness * (offset - 1) * 0.5)

	srcIdx := modifierTriIndices(m)
	triCount := len(srcIdx) / 3
	if triCount == 0 {
		return cloneMesh(m), ex.Colors, skin
	}

	weldNorms, vertToWeld := smoothedPositionNormals(m)
	hasN := len(m.Normals) == nV
	hasUV := len(m.UVs) == nV
	hasUV2 := len(m.UV2s) == nV
	hasC := len(m.Colors) == nV
	hasVC := len(ex.Colors) == nV

	// Count undirected geometric edges to identify boundary half-edges.
	edgeCnt := make(map[topoEdge]int, triCount*3)
	type boundaryHalfEdge struct{ a, b int }
	var allEdges []boundaryHalfEdge
	for ti := range triCount {
		i0, i1, i2 := int(srcIdx[ti*3]), int(srcIdx[ti*3+1]), int(srcIdx[ti*3+2])
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		w0, w1, w2 := vertToWeld[i0], vertToWeld[i1], vertToWeld[i2]
		if w0 == w1 || w1 == w2 || w2 == w0 {
			continue
		}
		edgeCnt[makeTopoEdge(w0, w1)]++
		edgeCnt[makeTopoEdge(w1, w2)]++
		edgeCnt[makeTopoEdge(w2, w0)]++
		allEdges = append(allEdges, boundaryHalfEdge{i0, i1}, boundaryHalfEdge{i1, i2}, boundaryHalfEdge{i2, i0})
	}
	var boundaryEdges []boundaryHalfEdge
	for _, he := range allEdges {
		if edgeCnt[makeTopoEdge(vertToWeld[he.a], vertToWeld[he.b])] == 1 {
			boundaryEdges = append(boundaryEdges, he)
		}
	}

	rimVerts := len(boundaryEdges) * 4
	totalVerts := nV*2 + rimVerts
	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, totalVerts),
		Normals:   make([]math3d.Vec3, 0, totalVerts),
		Indices:   make([]uint32, 0, triCount*6+len(boundaryEdges)*6),
	}
	if hasUV {
		out.UVs = make([]math3d.Vec2, 0, totalVerts)
	}
	if hasUV2 {
		out.UV2s = make([]math3d.Vec2, 0, totalVerts)
	}
	if hasC {
		out.Colors = make([]core.Color, 0, totalVerts)
	}
	var outVC []math3d.Vec4
	if hasVC {
		outVC = make([]math3d.Vec4, 0, totalVerts)
	}
	srcVerts := make([]int, 0, totalVerts)

	appendVert := func(src int, pos, norm math3d.Vec3) uint32 {
		out.Positions = append(out.Positions, pos)
		out.Normals = append(out.Normals, norm)
		if hasUV {
			out.UVs = append(out.UVs, m.UVs[src])
		}
		if hasUV2 {
			out.UV2s = append(out.UV2s, m.UV2s[src])
		}
		if hasC {
			out.Colors = append(out.Colors, m.Colors[src])
		}
		if hasVC {
			outVC = append(outVC, ex.Colors[src])
		}
		srcVerts = append(srcVerts, src)
		return uint32(len(out.Positions) - 1)
	}

	// Outer shell vertices [0 .. nV-1].
	for i := range nV {
		wn := weldNorms[vertToWeld[i]]
		n := wn
		if hasN {
			n = m.Normals[i]
		}
		appendVert(i, m.Positions[i].Add(wn.Scale(outerShift)), n)
	}
	// Inner shell vertices [nV .. 2*nV-1] with inverted normals.
	for i := range nV {
		wn := weldNorms[vertToWeld[i]]
		n := wn.Scale(-1)
		if hasN {
			n = m.Normals[i].Scale(-1)
		}
		appendVert(i, m.Positions[i].Add(wn.Scale(innerShift)), n)
	}

	// Outer shell triangles (original winding) and inner shell triangles (reversed winding).
	for ti := range triCount {
		i0, i1, i2 := srcIdx[ti*3], srcIdx[ti*3+1], srcIdx[ti*3+2]
		if int(i0) >= nV || int(i1) >= nV || int(i2) >= nV {
			continue
		}
		out.Indices = append(out.Indices, i0, i1, i2)
		out.Indices = append(out.Indices, i0+uint32(nV), i2+uint32(nV), i1+uint32(nV))
	}

	// Stitch rim quads along boundary half-edges (a -> b) with flat outward rim normals.
	for _, he := range boundaryEdges {
		pa := out.Positions[he.a]
		pb := out.Positions[he.b]
		paIn := out.Positions[he.a+nV]
		pbIn := out.Positions[he.b+nV]
		rn := paIn.Sub(pa).Cross(pbIn.Sub(pa))
		if rn.LenSq() > 1e-12 {
			rn = rn.Norm()
		} else {
			rn = weldNorms[vertToWeld[he.a]]
		}
		va := appendVert(he.a, pa, rn)
		vb := appendVert(he.b, pb, rn)
		vaIn := appendVert(he.a, paIn, rn)
		vbIn := appendVert(he.b, pbIn, rn)
		out.Indices = append(out.Indices, va, vaIn, vbIn, va, vbIn, vb)
	}

	var outSkin *scenemodel.PartSkin
	if skin != nil && len(skin.Joints) == nV && len(skin.Weights) == nV {
		outSkin = expandSkin(skin, srcVerts)
	}
	return out, outVC, outSkin
}

// arrayMesh instances m count times, linearly by offset or radially around radialAxis by radialDeg per copy, merged into one mesh.
func arrayMesh(m render3d.Mesh, ex vertexExtras, count int, offset math3d.Vec3, radialAxis string, radialDeg float64) (render3d.Mesh, []math3d.Vec4) {
	nV := len(m.Positions)
	if count <= 1 || nV == 0 {
		return cloneMesh(m), ex.Colors
	}
	srcIdx := modifierTriIndices(m)
	hasN := len(m.Normals) == nV
	hasUV := len(m.UVs) == nV
	hasUV2 := len(m.UV2s) == nV
	hasT := len(m.Tangents) == nV
	hasC := len(m.Colors) == nV
	hasVC := len(ex.Colors) == nV

	totalV := nV * count
	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, totalV),
		Indices:   make([]uint32, 0, len(srcIdx)*count),
	}
	if hasN {
		out.Normals = make([]math3d.Vec3, 0, totalV)
	}
	if hasUV {
		out.UVs = make([]math3d.Vec2, 0, totalV)
	}
	if hasUV2 {
		out.UV2s = make([]math3d.Vec2, 0, totalV)
	}
	if hasT {
		out.Tangents = make([]math3d.Vec4, 0, totalV)
	}
	if hasC {
		out.Colors = make([]core.Color, 0, totalV)
	}
	var outVC []math3d.Vec4
	if hasVC {
		outVC = make([]math3d.Vec4, 0, totalV)
	}

	rotateVec := func(v math3d.Vec3, axis string, ang float64) math3d.Vec3 {
		cs, sn := float32(math.Cos(ang)), float32(math.Sin(ang))
		switch axis {
		case "x":
			return math3d.Vec3{X: v.X, Y: v.Y*cs - v.Z*sn, Z: v.Y*sn + v.Z*cs}
		case "z":
			return math3d.Vec3{X: v.X*cs - v.Y*sn, Y: v.X*sn + v.Y*cs, Z: v.Z}
		default: // "y"
			return math3d.Vec3{X: v.X*cs + v.Z*sn, Y: v.Y, Z: -v.X*sn + v.Z*cs}
		}
	}

	for k := range count {
		base := uint32(k * nV)
		if radialAxis != "" {
			ang := float64(k) * radialDeg * math.Pi / 180.0
			for _, p := range m.Positions {
				out.Positions = append(out.Positions, rotateVec(p, radialAxis, ang))
			}
			if hasN {
				for _, n := range m.Normals {
					rn := rotateVec(n, radialAxis, ang)
					if rn.LenSq() > 1e-12 {
						rn = rn.Norm()
					}
					out.Normals = append(out.Normals, rn)
				}
			}
			if hasT {
				for _, t := range m.Tangents {
					rt := rotateVec(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}, radialAxis, ang)
					if rt.LenSq() > 1e-12 {
						rt = rt.Norm()
					}
					out.Tangents = append(out.Tangents, math3d.Vec4{X: rt.X, Y: rt.Y, Z: rt.Z, W: t.W})
				}
			}
		} else {
			shift := offset.Scale(float32(k))
			for _, p := range m.Positions {
				out.Positions = append(out.Positions, p.Add(shift))
			}
			if hasN {
				out.Normals = append(out.Normals, m.Normals...)
			}
			if hasT {
				out.Tangents = append(out.Tangents, m.Tangents...)
			}
		}
		if hasUV {
			out.UVs = append(out.UVs, m.UVs...)
		}
		if hasUV2 {
			out.UV2s = append(out.UV2s, m.UV2s...)
		}
		if hasC {
			out.Colors = append(out.Colors, m.Colors...)
		}
		if hasVC {
			outVC = append(outVC, ex.Colors...)
		}
		for _, vi := range srcIdx {
			out.Indices = append(out.Indices, vi+base)
		}
	}
	return out, outVC
}

// applyShadingModifiers runs edge-split and weighted-normal after decimation/transforms/unwrap and before tangent regeneration.
func applyShadingModifiers(ctx context.Context, b *scenemodel.Built, opts MeshModifiersOptions, mm *meshMutator) error {
	if !opts.hasShading() {
		return nil
	}
	if opts.EdgeSplit {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			wm := d.Node.WorldMatrix()
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return err
				}
				p := &d.Parts[pi]
				var (
					out  render3d.Mesh
					vc   []math3d.Vec4
					skin *scenemodel.PartSkin
				)
				if partSkinned(d, p) {
					out, vc, skin = edgeSplitMesh(p.Mesh, opts.EdgeSplitAngle, vertexExtras{Colors: p.VertexColors}, p.Skin)
				} else {
					out, vc = applyInRigidWorld(p.Mesh, p.VertexColors, wm, func(m render3d.Mesh, c []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) {
						em, evc, _ := edgeSplitMesh(m, opts.EdgeSplitAngle, vertexExtras{Colors: c}, nil)
						return em, evc
					})
				}
				if err := mm.set(d, pi, out, vc, skin, "-edge-split"); err != nil {
					return err
				}
			}
		}
	}

	if opts.WeightedNormal {
		mode := opts.WeightedNormalMode
		if mode == "" {
			mode = WeightedNormalArea
		}
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			wm := d.Node.WorldMatrix()
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return err
				}
				p := &d.Parts[pi]
				var out render3d.Mesh
				if partSkinned(d, p) {
					out = weightedNormalsMesh(p.Mesh, mode)
				} else {
					out, _ = applyInRigidWorld(p.Mesh, nil, wm, func(m render3d.Mesh, c []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) {
						return weightedNormalsMesh(m, mode), c
					})
				}
				if err := mm.set(d, pi, out, p.VertexColors, p.Skin, "-weighted-normal"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// edgeSplitMesh splits vertices along edges whose dihedral angle exceeds angleDeg (0..180) and recomputes per-group smooth normals.
func edgeSplitMesh(m render3d.Mesh, angleDeg float64, ex vertexExtras, skin *scenemodel.PartSkin) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	nV := len(m.Positions)
	if nV < 3 {
		return cloneMesh(m), ex.Colors, skin
	}
	srcIdx := modifierTriIndices(m)
	triCount := len(srcIdx) / 3
	if triCount == 0 {
		return cloneMesh(m), ex.Colors, skin
	}

	// Weld geometric positions so adjacency works even on split-vertex inputs.
	keyToWeld := make(map[quantVert]int, nV)
	vertToWeld := make([]int, nV)
	nW := 0
	for i, p := range m.Positions {
		k := quantizeWorld(p)
		wi, ok := keyToWeld[k]
		if !ok {
			wi = nW
			keyToWeld[k] = wi
			nW++
		}
		vertToWeld[i] = wi
	}

	// Collect valid triangles, their area-weighted and unit face normals, and edge incidence.
	type triInfo struct {
		v     [3]int
		w     [3]int
		cross [3]float64
		unit  [3]float64
	}
	tris := make([]triInfo, 0, triCount)
	edgeTris := make(map[topoEdge][]int, triCount*3)
	weldTris := make([][]int, nW)
	for ti := range triCount {
		i0, i1, i2 := int(srcIdx[ti*3]), int(srcIdx[ti*3+1]), int(srcIdx[ti*3+2])
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		cr := cross3(e1, e2)
		l := math.Sqrt(dot3(cr, cr))
		var un [3]float64
		if l > 1e-12 {
			un = [3]float64{cr[0] / l, cr[1] / l, cr[2] / l}
		} else {
			un = [3]float64{0, 1, 0}
		}
		w0, w1, w2 := vertToWeld[i0], vertToWeld[i1], vertToWeld[i2]
		idx := len(tris)
		tris = append(tris, triInfo{
			v:     [3]int{i0, i1, i2},
			w:     [3]int{w0, w1, w2},
			cross: cr,
			unit:  un,
		})
		for _, e := range [3]topoEdge{makeTopoEdge(w0, w1), makeTopoEdge(w1, w2), makeTopoEdge(w2, w0)} {
			if e.a != e.b {
				edgeTris[e] = append(edgeTris[e], idx)
			}
		}
		weldTris[w0] = append(weldTris[w0], idx)
		if w1 != w0 {
			weldTris[w1] = append(weldTris[w1], idx)
		}
		if w2 != w0 && w2 != w1 {
			weldTris[w2] = append(weldTris[w2], idx)
		}
	}
	if len(tris) == 0 {
		return cloneMesh(m), ex.Colors, skin
	}

	angleDeg = min(max(angleDeg, 0), 180)
	cosThresh := math.Cos(angleDeg * math.Pi / 180.0)

	// Mark smooth edges: manifold (exactly 2 triangles) with dihedral angle <= angleDeg.
	smoothEdge := make(map[topoEdge]bool, len(edgeTris))
	if angleDeg > 0 {
		for e, ts := range edgeTris {
			if len(ts) != 2 {
				continue
			}
			if angleDeg >= 180 {
				smoothEdge[e] = true
				continue
			}
			d := dot3(tris[ts[0]].unit, tris[ts[1]].unit)
			if d >= cosThresh-1e-9 {
				smoothEdge[e] = true
			}
		}
	}

	// Build smoothing fans around each welded vertex by flooding across incident smooth edges.
	cornerFan := make([][3]int, len(tris))
	var fanNormals []math3d.Vec3
	for w := range nW {
		inc := weldTris[w]
		if len(inc) == 0 {
			continue
		}
		visited := make([]bool, len(inc))
		// Map triangle index to its local position in inc for O(1) lookup.
		localPos := make(map[int]int, len(inc))
		for li, ti := range inc {
			localPos[ti] = li
		}
		for li := range inc {
			if visited[li] {
				continue
			}
			fanID := len(fanNormals)
			var accum [3]float64
			queue := []int{li}
			visited[li] = true
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				ti := inc[cur]
				tr := &tris[ti]
				accum[0] += tr.cross[0]
				accum[1] += tr.cross[1]
				accum[2] += tr.cross[2]
				for k := range 3 {
					if tr.w[k] == w {
						cornerFan[ti][k] = fanID
					}
				}
				// Check the two edges of tr incident to w.
				for k := range 3 {
					a, b := tr.w[k], tr.w[(k+1)%3]
					if a != w && b != w {
						continue
					}
					e := makeTopoEdge(a, b)
					if !smoothEdge[e] {
						continue
					}
					for _, nbTi := range edgeTris[e] {
						if nbTi == ti {
							continue
						}
						if nbLi, ok := localPos[nbTi]; ok && !visited[nbLi] {
							visited[nbLi] = true
							queue = append(queue, nbLi)
						}
					}
				}
			}
			l := math.Sqrt(dot3(accum, accum))
			if l > 1e-12 {
				fanNormals = append(fanNormals, math3d.Vec3{X: float32(accum[0] / l), Y: float32(accum[1] / l), Z: float32(accum[2] / l)})
			} else {
				fanNormals = append(fanNormals, math3d.Vec3{Y: 1})
			}
		}
	}

	hasUV := len(m.UVs) == nV
	hasUV2 := len(m.UV2s) == nV
	hasC := len(m.Colors) == nV
	hasVC := len(ex.Colors) == nV
	hasSkin := skin != nil && len(skin.Joints) == nV && len(skin.Weights) == nV

	type splitKey struct {
		fan int
		uv  math3d.Vec2
		uv2 math3d.Vec2
		c   core.Color
		vc  math3d.Vec4
		j   [4]uint16
		w   math3d.Vec4
	}
	keyToOut := make(map[splitKey]uint32, nV)
	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, nV),
		Normals:   make([]math3d.Vec3, 0, nV),
		Indices:   make([]uint32, 0, len(tris)*3),
	}
	if hasUV {
		out.UVs = make([]math3d.Vec2, 0, nV)
	}
	if hasUV2 {
		out.UV2s = make([]math3d.Vec2, 0, nV)
	}
	if hasC {
		out.Colors = make([]core.Color, 0, nV)
	}
	var outVC []math3d.Vec4
	if hasVC {
		outVC = make([]math3d.Vec4, 0, nV)
	}
	srcVerts := make([]int, 0, nV)

	for ti, tr := range tris {
		for k := range 3 {
			orig := tr.v[k]
			fan := cornerFan[ti][k]
			sk := splitKey{fan: fan}
			if hasUV {
				sk.uv = m.UVs[orig]
			}
			if hasUV2 {
				sk.uv2 = m.UV2s[orig]
			}
			if hasC {
				sk.c = m.Colors[orig]
			}
			if hasVC {
				sk.vc = ex.Colors[orig]
			}
			if hasSkin {
				sk.j = skin.Joints[orig]
				sk.w = skin.Weights[orig]
			}
			oi, ok := keyToOut[sk]
			if !ok {
				oi = uint32(len(out.Positions))
				keyToOut[sk] = oi
				out.Positions = append(out.Positions, m.Positions[orig])
				out.Normals = append(out.Normals, fanNormals[fan])
				if hasUV {
					out.UVs = append(out.UVs, m.UVs[orig])
				}
				if hasUV2 {
					out.UV2s = append(out.UV2s, m.UV2s[orig])
				}
				if hasC {
					out.Colors = append(out.Colors, m.Colors[orig])
				}
				if hasVC {
					outVC = append(outVC, ex.Colors[orig])
				}
				srcVerts = append(srcVerts, orig)
			}
			out.Indices = append(out.Indices, oi)
		}
	}

	var outSkin *scenemodel.PartSkin
	if skin != nil && len(skin.Joints) == nV && len(skin.Weights) == nV {
		outSkin = expandSkin(skin, srcVerts)
	}
	return out, outVC, outSkin
}

// weightedNormalsMesh recomputes vertex normals weighted by face area, corner angle, or area*angle within each smoothing group.
func weightedNormalsMesh(m render3d.Mesh, mode WeightedNormalMode) render3d.Mesh {
	nV := len(m.Positions)
	if nV < 3 {
		return cloneMesh(m)
	}
	out := cloneMesh(m)
	groups, nG := smoothGroups(out)
	accum := make([][3]float64, nG)
	idx := modifierTriIndices(out)

	cornerAngle := func(u, v [3]float64) float64 {
		lu := math.Sqrt(dot3(u, u))
		lv := math.Sqrt(dot3(v, v))
		if lu <= 1e-12 || lv <= 1e-12 {
			return 0
		}
		c := dot3(u, v) / (lu * lv)
		c = min(max(c, -1), 1)
		return math.Acos(c)
	}

	for ti := 0; ti+2 < len(idx); ti += 3 {
		i0, i1, i2 := int(idx[ti]), int(idx[ti+1]), int(idx[ti+2])
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		p0, p1, p2 := out.Positions[i0], out.Positions[i1], out.Positions[i2]
		v0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
		v1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
		v2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
		e01, e02 := sub3(v1, v0), sub3(v2, v0)
		cr := cross3(e01, e02)
		area2 := math.Sqrt(dot3(cr, cr))
		if area2 <= 1e-12 {
			continue
		}
		fn := [3]float64{cr[0] / area2, cr[1] / area2, cr[2] / area2}
		area := 0.5 * area2

		var weights [3]float64
		switch mode {
		case WeightedNormalAngle:
			weights = [3]float64{
				cornerAngle(sub3(v1, v0), sub3(v2, v0)),
				cornerAngle(sub3(v2, v1), sub3(v0, v1)),
				cornerAngle(sub3(v0, v2), sub3(v1, v2)),
			}
		case WeightedNormalAreaAngle:
			weights = [3]float64{
				area * cornerAngle(sub3(v1, v0), sub3(v2, v0)),
				area * cornerAngle(sub3(v2, v1), sub3(v0, v1)),
				area * cornerAngle(sub3(v0, v2), sub3(v1, v2)),
			}
		default: // WeightedNormalArea
			weights = [3]float64{area, area, area}
		}

		verts := [3]int{i0, i1, i2}
		for k, vi := range verts {
			g := groups[vi]
			w := weights[k]
			accum[g][0] += fn[0] * w
			accum[g][1] += fn[1] * w
			accum[g][2] += fn[2] * w
		}
	}

	out.Normals = make([]math3d.Vec3, nV)
	for i := range nV {
		a := accum[groups[i]]
		l := math.Sqrt(dot3(a, a))
		if l > 1e-12 {
			out.Normals[i] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
		} else {
			out.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
	return out
}
