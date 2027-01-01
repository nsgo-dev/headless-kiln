package scenemesh

import (
	"context"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

func (o MeshModifiersOptions) HasWeld() bool {
	return o.WeldDistance > 0
}

func (o MeshModifiersOptions) HasLattice() bool {
	return o.LatticePath != "" || o.Lattice != nil
}

func (o MeshModifiersOptions) HasCast() bool {
	return o.CastShape != "" && o.CastFactor != 0
}

func (o MeshModifiersOptions) HasWave() bool {
	return o.WaveHeight != 0 && o.WaveWidth > 0
}

func (o MeshModifiersOptions) HasShear() bool {
	return o.ShearAxis != "" && o.ShearDir != "" && o.ShearAxis != o.ShearDir && o.ShearAmount != 0
}

func (o MeshModifiersOptions) HasStretch() bool {
	return o.StretchAxis != "" && o.StretchFactor != 0
}

func (o MeshModifiersOptions) HasExtraDeformers() bool {
	return o.HasLattice() || o.HasCast() || o.HasWave() || o.HasShear() || o.HasStretch()
}

func (o MeshModifiersOptions) HasDisplace() bool {
	return o.DisplaceType != "" && o.DisplaceStrength != 0
}

func (o MeshModifiersOptions) HasShrinkwrap() bool {
	return o.ShrinkwrapTarget != "" || len(o.ShrinkwrapTris) > 0
}

func (o MeshModifiersOptions) HasSolidify() bool {
	return o.SolidifyThickness > 0
}

func (o MeshModifiersOptions) HasArray() bool {
	return o.ArrayCount > 1
}

func (o MeshModifiersOptions) HasDeformOrTopology() bool {
	return o.HasExtraDeformers() || o.HasDisplace() || o.HasShrinkwrap() || o.HasSolidify() || o.HasArray()
}

func (o MeshModifiersOptions) HasShading() bool {
	return o.EdgeSplit || o.WeightedNormal
}

// morphRefused returns the first modifier flag that cannot carry morph targets, or "".
func (o MeshModifiersOptions) morphRefused() string {
	switch {
	case o.HasWeld():
		return "-weld"
	case o.HasLattice():
		return "-lattice"
	case o.HasCast():
		return "-cast"
	case o.HasWave():
		return "-wave"
	case o.HasShear():
		return "-shear"
	case o.HasStretch():
		return "-stretch"
	case o.HasDisplace():
		return "-displace"
	case o.HasShrinkwrap():
		return "-shrinkwrap"
	case o.HasSolidify():
		return "-solidify"
	case o.HasArray():
		return "-array"
	case o.EdgeSplit:
		return "-edge-split"
	}
	return ""
}

// firstLabel returns the first active modifier flag name, or "".
func (o MeshModifiersOptions) FirstLabel() string {
	switch {
	case o.HasWeld():
		return "-weld"
	case o.HasLattice():
		return "-lattice"
	case o.HasCast():
		return "-cast"
	case o.HasWave():
		return "-wave"
	case o.HasShear():
		return "-shear"
	case o.HasStretch():
		return "-stretch"
	case o.HasDisplace():
		return "-displace"
	case o.HasShrinkwrap():
		return "-shrinkwrap"
	case o.HasSolidify():
		return "-solidify"
	case o.HasArray():
		return "-array"
	case o.EdgeSplit:
		return "-edge-split"
	case o.WeightedNormal:
		return "-weighted-normal"
	}
	return ""
}

// modifierTriIndices returns m's triangle indices, synthesizing sequential indices for unindexed meshes.
func ModifierTriIndices(m render3d.Mesh) []uint32 {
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

// ApplyInRigidWorld transforms a rigid part's mesh into world space when wm is non-identity and invertible, runs fn, and maps the result back into local space.
func ApplyInRigidWorld(m render3d.Mesh, vc []math3d.Vec4, wm math3d.Mat4, fn func(render3d.Mesh, []math3d.Vec4) (render3d.Mesh, []math3d.Vec4)) (render3d.Mesh, []math3d.Vec4) {
	in, inVC, back := ToRigidWorld(m, vc, wm)
	return back(fn(in, inVC))
}

// ToRigidWorld is the first half of ApplyInRigidWorld: a rigid part's mesh and vertex colours in world space, and back, which maps what an edit makes of them into local space again.
func ToRigidWorld(m render3d.Mesh, vc []math3d.Vec4, wm math3d.Mat4) (in render3d.Mesh, inVC []math3d.Vec4, back func(render3d.Mesh, []math3d.Vec4) (render3d.Mesh, []math3d.Vec4)) {
	same := func(out render3d.Mesh, outVC []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) { return out, outVC }
	if wm == math3d.Mat4Identity() {
		return m, vc, same
	}
	inv, ok := wm.Inverse()
	if !ok {
		return m, vc, same
	}
	flip := scenecore1.Mat3Det(wm) < 0
	in = scenecore2.CloneMesh(m)
	nMat := scenecore1.NormalMatrix3(wm)
	for i, p := range in.Positions {
		in.Positions[i] = wm.TransformPoint(p)
	}
	for i, n := range in.Normals {
		wn := scenecore1.MulMat3Vec3(nMat, n)
		if wn.LenSq() > 1e-12 {
			wn = wn.Norm()
		}
		in.Normals[i] = wn
	}
	inVC = vc
	if flip {
		inVC = scenecore2.FlipMeshWinding(&in, inVC)
	}
	return in, inVC, func(out render3d.Mesh, outVC []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) {
		invNMat := scenecore1.NormalMatrix3(inv)
		for i, p := range out.Positions {
			out.Positions[i] = inv.TransformPoint(p)
		}
		for i, n := range out.Normals {
			ln := scenecore1.MulMat3Vec3(invNMat, n)
			if ln.LenSq() > 1e-12 {
				ln = ln.Norm()
			}
			out.Normals[i] = ln
		}
		if flip {
			outVC = scenecore2.FlipMeshWinding(&out, outVC)
		}
		return out, outVC
	}
}

// applyWeldModifier welds vertices within opts.WeldDistance on every visible part.
func ApplyWeldModifier(ctx context.Context, b *scenemodel.Built, dist float64, mm *MeshMutator) error {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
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
			if scenecore2.PartSkinned(d, p) {
				out, vc, skin = WeldMeshByDistance(p.Mesh, dist, VertexExtras{Colors: p.VertexColors}, p.Skin)
			} else {
				out, vc = ApplyInRigidWorld(p.Mesh, p.VertexColors, wm, func(m render3d.Mesh, c []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) {
					wmOut, wmVC, _ := WeldMeshByDistance(m, dist, VertexExtras{Colors: c}, nil)
					return wmOut, wmVC
				})
			}
			if err := mm.Set(d, pi, out, vc, skin, "-weld"); err != nil {
				return err
			}
		}
	}
	return nil
}

// weldMeshByDistance merges vertices within Euclidean distance dist using a deterministic spatial hash grid and union-find, remaps triangle indices, drops degenerate triangles, and compacts unreferenced vertices.
func WeldMeshByDistance(m render3d.Mesh, dist float64, ex VertexExtras, skin *scenemodel.PartSkin) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	nV := len(m.Positions)
	if nV == 0 || dist <= 0 {
		return scenecore2.CloneMesh(m), ex.Colors, skin
	}
	type cellKey struct {
		X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
	}
	cellOf := func(p math3d.Vec3) cellKey {
		return cellKey{
			X: int64(math.Floor(float64(p.X) / dist)),
			Y: int64(math.Floor(float64(p.Y) / dist)),
			Z: int64(math.Floor(float64(p.Z) / dist)),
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
					nk := cellKey{ck.X + dx, ck.Y + dy, ck.Z + dz}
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

	srcIdx := ModifierTriIndices(m)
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
	picked := make([]int, 0, len(srcIdx)/3)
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
		picked = append(picked, ti/3)
	}

	nOut := len(outRoots)
	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, nOut),
		Indices:   outIndices,
		Faces:     meshfaces.Pick(m.Faces, len(srcIdx)/3, picked),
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

// smoothedPositionNormals computes area-weighted unit normals welded by quantized position, so displacement and solidify never tear split seams apart.
func SmoothedPositionNormals(m render3d.Mesh) ([]math3d.Vec3, []int) {
	nV := len(m.Positions)
	keyToWeld := make(map[scenecore3.QuantVert]int, nV)
	vertToWeld := make([]int, nV)
	nW := 0
	for i, p := range m.Positions {
		k := scenecore5.QuantizeWorld(p)
		wi, ok := keyToWeld[k]
		if !ok {
			wi = nW
			keyToWeld[k] = wi
			nW++
		}
		vertToWeld[i] = wi
	}
	accum := make([][3]float64, nW)
	idx := ModifierTriIndices(m)
	for ti := 0; ti+2 < len(idx); ti += 3 {
		i0, i1, i2 := int(idx[ti]), int(idx[ti+1]), int(idx[ti+2])
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		fn := scenecore3.Cross3(e1, e2)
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
		f1, _ := scenesculpt.InternalVoronoi3(x, y, z, seed)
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
			sum += amp * scenesculpt.InternalPerlin3(x*freq, y*freq, z*freq, seed+uint64(oct)*0x9e3779b97f4a7c15)
			norm += amp
			amp *= 0.5
			freq *= 2.0
		}
		return sum / norm
	}
}

// displaceMesh displaces vertices along smoothed position normals using deterministic procedural noise, then recomputes normals per smoothing group.
func DisplaceMesh(m render3d.Mesh, kind DisplaceKind, strength, scale float64) render3d.Mesh {
	if len(m.Positions) < 3 || strength == 0 {
		return scenecore2.CloneMesh(m)
	}
	out := scenecore2.CloneMesh(m)
	groups, nG := SmoothGroups(out)
	weldNorms, vertToWeld := SmoothedPositionNormals(out)
	for i, p := range out.Positions {
		n := weldNorms[vertToWeld[i]]
		d := float32(strength * displaceNoise(kind, p, scale))
		out.Positions[i] = p.Add(n.Scale(d))
	}
	RecomputeSmoothNormals(&out, groups, nG)
	return out
}

// shrinkwrapMesh projects every vertex of m onto the closest surface point of bvh, shifted by offset along the target triangle's unit normal, and recomputes normals per smoothing group.
func ShrinkwrapMesh(m render3d.Mesh, bvh *scenecore7.SurfaceBVH, offset float64) render3d.Mesh {
	if len(m.Positions) == 0 || bvh == nil || len(bvh.Tris) == 0 {
		return scenecore2.CloneMesh(m)
	}
	out := scenecore2.CloneMesh(m)
	groups, nG := SmoothGroups(out)
	hasN := len(out.Normals) == len(out.Positions)
	for i, p := range out.Positions {
		p64 := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		ti, _ := bvh.Closest(p64, nil)
		if ti < 0 {
			continue
		}
		t := &bvh.Tris[ti]
		q, _, _ := scenecore4.ClosestPointOnTri(p64, t[0], t[1], t[2])
		if offset != 0 {
			fn := scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
			l := math.Sqrt(scenecore3.Dot3(fn, fn))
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
	RecomputeSmoothNormals(&out, groups, nG)
	return out
}

// arrayMesh instances m count times, linearly by offset or radially around radialAxis by radialDeg per copy, merged into one mesh.
func ArrayMesh(m render3d.Mesh, ex VertexExtras, count int, offset math3d.Vec3, radialAxis string, radialDeg float64) (render3d.Mesh, []math3d.Vec4) {
	nV := len(m.Positions)
	if count <= 1 || nV == 0 {
		return scenecore2.CloneMesh(m), ex.Colors
	}
	srcIdx := ModifierTriIndices(m)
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
		Faces:     meshfaces.Repeat(m.Faces, count),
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
func ApplyShadingModifiers(ctx context.Context, b *scenemodel.Built, opts MeshModifiersOptions, mm *MeshMutator) error {
	if !opts.HasShading() {
		return nil
	}
	if opts.EdgeSplit {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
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
				if scenecore2.PartSkinned(d, p) {
					out, vc, skin = EdgeSplitMesh(p.Mesh, opts.EdgeSplitAngle, VertexExtras{Colors: p.VertexColors}, p.Skin)
				} else {
					out, vc = ApplyInRigidWorld(p.Mesh, p.VertexColors, wm, func(m render3d.Mesh, c []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) {
						em, evc, _ := EdgeSplitMesh(m, opts.EdgeSplitAngle, VertexExtras{Colors: c}, nil)
						return em, evc
					})
				}
				if err := mm.Set(d, pi, out, vc, skin, "-edge-split"); err != nil {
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
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			wm := d.Node.WorldMatrix()
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return err
				}
				p := &d.Parts[pi]
				var out render3d.Mesh
				if scenecore2.PartSkinned(d, p) {
					out = WeightedNormalsMesh(p.Mesh, mode)
				} else {
					out, _ = ApplyInRigidWorld(p.Mesh, nil, wm, func(m render3d.Mesh, c []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) {
						return WeightedNormalsMesh(m, mode), c
					})
				}
				if err := mm.Set(d, pi, out, p.VertexColors, p.Skin, "-weighted-normal"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// edgeSplitMesh splits vertices along edges whose dihedral angle exceeds angleDeg (0..180) and recomputes per-group smooth normals.
func EdgeSplitMesh(m render3d.Mesh, angleDeg float64, ex VertexExtras, skin *scenemodel.PartSkin) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	nV := len(m.Positions)
	if nV < 3 {
		return scenecore2.CloneMesh(m), ex.Colors, skin
	}
	srcIdx := ModifierTriIndices(m)
	triCount := len(srcIdx) / 3
	if triCount == 0 {
		return scenecore2.CloneMesh(m), ex.Colors, skin
	}

	// Weld geometric positions so adjacency works even on split-vertex inputs.
	keyToWeld := make(map[scenecore3.QuantVert]int, nV)
	vertToWeld := make([]int, nV)
	nW := 0
	for i, p := range m.Positions {
		k := scenecore5.QuantizeWorld(p)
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
	edgeTris := make(map[scenecore3.TopoEdge][]int, triCount*3)
	weldTris := make([][]int, nW)
	for ti := range triCount {
		i0, i1, i2 := int(srcIdx[ti*3]), int(srcIdx[ti*3+1]), int(srcIdx[ti*3+2])
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		cr := scenecore3.Cross3(e1, e2)
		l := math.Sqrt(scenecore3.Dot3(cr, cr))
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
		for _, e := range [3]scenecore3.TopoEdge{scenecore5.MakeTopoEdge(w0, w1), scenecore5.MakeTopoEdge(w1, w2), scenecore5.MakeTopoEdge(w2, w0)} {
			if e.A != e.B {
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
		return scenecore2.CloneMesh(m), ex.Colors, skin
	}

	angleDeg = min(max(angleDeg, 0), 180)
	cosThresh := math.Cos(angleDeg * math.Pi / 180.0)

	// Mark smooth edges: manifold (exactly 2 triangles) with dihedral angle <= angleDeg.
	smoothEdge := make(map[scenecore3.TopoEdge]bool, len(edgeTris))
	if angleDeg > 0 {
		for e, ts := range edgeTris {
			if len(ts) != 2 {
				continue
			}
			if angleDeg >= 180 {
				smoothEdge[e] = true
				continue
			}
			d := scenecore3.Dot3(tris[ts[0]].unit, tris[ts[1]].unit)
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
					e := scenecore5.MakeTopoEdge(a, b)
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
			l := math.Sqrt(scenecore3.Dot3(accum, accum))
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
		outSkin = ExpandSkin(skin, srcVerts)
	}
	meshfaces.Carry(&out, &m)
	return out, outVC, outSkin
}

// weightedNormalsMesh recomputes vertex normals weighted by face area, corner angle, or area*angle within each smoothing group.
func WeightedNormalsMesh(m render3d.Mesh, mode WeightedNormalMode) render3d.Mesh {
	nV := len(m.Positions)
	if nV < 3 {
		return scenecore2.CloneMesh(m)
	}
	out := scenecore2.CloneMesh(m)
	groups, nG := SmoothGroups(out)
	accum := make([][3]float64, nG)
	idx := ModifierTriIndices(out)

	cornerAngle := func(u, v [3]float64) float64 {
		lu := math.Sqrt(scenecore3.Dot3(u, u))
		lv := math.Sqrt(scenecore3.Dot3(v, v))
		if lu <= 1e-12 || lv <= 1e-12 {
			return 0
		}
		c := scenecore3.Dot3(u, v) / (lu * lv)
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
		e01, e02 := scenecore3.Sub3(v1, v0), scenecore3.Sub3(v2, v0)
		cr := scenecore3.Cross3(e01, e02)
		area2 := math.Sqrt(scenecore3.Dot3(cr, cr))
		if area2 <= 1e-12 {
			continue
		}
		fn := [3]float64{cr[0] / area2, cr[1] / area2, cr[2] / area2}
		area := 0.5 * area2

		var weights [3]float64
		switch mode {
		case WeightedNormalAngle:
			weights = [3]float64{
				cornerAngle(scenecore3.Sub3(v1, v0), scenecore3.Sub3(v2, v0)),
				cornerAngle(scenecore3.Sub3(v2, v1), scenecore3.Sub3(v0, v1)),
				cornerAngle(scenecore3.Sub3(v0, v2), scenecore3.Sub3(v1, v2)),
			}
		case WeightedNormalAreaAngle:
			weights = [3]float64{
				area * cornerAngle(scenecore3.Sub3(v1, v0), scenecore3.Sub3(v2, v0)),
				area * cornerAngle(scenecore3.Sub3(v2, v1), scenecore3.Sub3(v0, v1)),
				area * cornerAngle(scenecore3.Sub3(v0, v2), scenecore3.Sub3(v1, v2)),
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
		l := math.Sqrt(scenecore3.Dot3(a, a))
		if l > 1e-12 {
			out.Normals[i] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
		} else {
			out.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
	return out
}
