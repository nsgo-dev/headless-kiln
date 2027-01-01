package scenemesh

import (
	"context"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// OrganicDeformOptions configures symmetry, Taubin smoothing, and simple-deform modifiers (taper, twist, bend) in ApplyMeshModifiers.
type OrganicDeformOptions struct {
	MirrorAxis       string  // "", "x", "y", or "z"
	SmoothIterations int     // 0 disables; >=1 runs Taubin volume-preserving Laplacian smoothing
	TaperAxis        string  // "", "x", "y", or "z"
	TaperFactor      float32 // e.g. -0.5 narrows top to 50%, +0.5 flares top to 150%
	TwistAxis        string  // "", "x", "y", or "z"
	TwistDeg         float32 // total twist angle in degrees across axis span
	BendAxis         string  // "", "x", "y", or "z"
	BendDeg          float32 // total bend arc angle in degrees across axis span
	// KeepCreases makes smoothing keep the creases a sharp sculpt's mesh carries as split normals: a position holding two or more normals does not move, and normals are recomputed per group of vertices sharing a position and a normal. kiln sculpt sets it for a sculpt with a sharp primitive; it has no flag, so kiln mesh -smooth rounds imported hard edges as before.
	KeepCreases bool
}

func (o OrganicDeformOptions) Active() bool {
	return o.MirrorAxis != "" || o.SmoothIterations > 0 ||
		(o.TaperAxis != "" && o.TaperFactor != 0) ||
		(o.TwistAxis != "" && o.TwistDeg != 0) ||
		(o.BendAxis != "" && o.BendDeg != 0)
}

// label names the first organic modifier o runs, for errors.
func (o OrganicDeformOptions) Label() string {
	switch {
	case o.MirrorAxis != "":
		return "-mirror"
	case o.SmoothIterations > 0:
		return "-smooth"
	case o.TaperAxis != "" && o.TaperFactor != 0:
		return "-taper"
	case o.TwistAxis != "" && o.TwistDeg != 0:
		return "-twist"
	}
	return "-bend"
}

// applyOrganicModifiers runs the organic modifiers in world space: rigid parts are baked through their node's world matrix and skinned parts are mapped to their rest pose through their joints, and afterwards skinned parts go back into their skin's bind space and the joints get their rest transforms back.
func ApplyOrganicModifiers(b *scenemodel.Built, opts OrganicDeformOptions, mm *MeshMutator) error {
	return ApplyOrganicModifiersCtx(context.Background(), b, opts, mm)
}

func ApplyOrganicModifiersCtx(ctx context.Context, b *scenemodel.Built, opts OrganicDeformOptions, mm *MeshMutator) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if b == nil || !opts.Active() {
		return nil
	}
	label := opts.Label()
	// Move every part into world space first so mirror planes and deform axes operate cleanly there.
	ws, err := EnterWorldSpace(b, mm, label)
	if err != nil {
		return err
	}

	if opts.MirrorAxis != "" {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				m, ex := mirrorMesh(p.Mesh, opts.MirrorAxis, VertexExtras{Colors: p.VertexColors})
				if err := mm.Set(d, pi, m, ex.Colors, p.Skin, "-mirror"); err != nil {
					return err
				}
			}
		}
	}

	if opts.SmoothIterations > 0 {
		var parts []SmoothPart
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				parts = append(parts, SmoothPart{Mesh: p.Mesh, HoldTexture: ReadsTexture(p)})
			}
		}
		if err := smoothParts(ctx, parts, opts.SmoothIterations, opts.KeepCreases); err != nil {
			return err
		}
		i := 0
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if err := mm.Set(d, pi, parts[i].Mesh, p.VertexColors, p.Skin, "-smooth"); err != nil {
					return err
				}
				i++
			}
		}
	}

	if opts.TaperAxis != "" && opts.TaperFactor != 0 {
		if bounds, ok := WorkingBounds(b); ok {
			if err := deformScenePositions(b, mm, "-taper", func(p math3d.Vec3) math3d.Vec3 {
				return ApplyTaper(p, bounds, opts.TaperAxis, opts.TaperFactor)
			}); err != nil {
				return err
			}
		}
	}

	if opts.TwistAxis != "" && opts.TwistDeg != 0 {
		if bounds, ok := WorkingBounds(b); ok {
			if err := deformScenePositions(b, mm, "-twist", func(p math3d.Vec3) math3d.Vec3 {
				return ApplyTwist(p, bounds, opts.TwistAxis, opts.TwistDeg)
			}); err != nil {
				return err
			}
		}
	}

	if opts.BendAxis != "" && opts.BendDeg != 0 {
		if bounds, ok := WorkingBounds(b); ok {
			if err := deformScenePositions(b, mm, "-bend", func(p math3d.Vec3) math3d.Vec3 {
				return ApplyBend(p, bounds, opts.BendAxis, opts.BendDeg)
			}); err != nil {
				return err
			}
		}
	}
	return ws.Leave(b, mm, label)
}

// mirrorPlaneEps is how close to the mirror plane (metres) a vertex must be to count as on it: it is snapped to the plane and shared by both halves.
const mirrorPlaneEps = 1e-5

func vecAxis(v math3d.Vec3, ax int) float32 {
	switch ax {
	case 0:
		return v.X
	case 1:
		return v.Y
	}
	return v.Z
}

func setVecAxis(v math3d.Vec3, ax int, c float32) math3d.Vec3 {
	switch ax {
	case 0:
		v.X = c
	case 1:
		v.Y = c
	default:
		v.Z = c
	}
	return v
}

// mirrorMesh makes m symmetric about the plane through the origin normal to axis, as Blender's mirror modifier with bisect and merge does: it keeps the side holding most of the geometry, cuts every triangle that crosses the plane, drops triangles lying in the plane (an authored seam face would become an internal wall), snaps vertices on the plane onto it and shares them between the halves so the seam closes with continuous normals, and then adds the reflected half with flipped winding. Every per-vertex attribute, of m and of ex, is interpolated at a cut and copied to the reflected half.
func mirrorMesh(m render3d.Mesh, axis string, ex VertexExtras) (render3d.Mesh, VertexExtras) {
	nV := len(m.Positions)
	if nV < 3 {
		return m, ex
	}
	ax := scenesculpt.AxisIdx(axis)
	srcIdx := m.Indices
	if len(srcIdx) < 3 {
		srcIdx = make([]uint32, nV)
		for i := range nV {
			srcIdx[i] = uint32(i)
		}
	}
	hasN, hasUV, hasUV2 := len(m.Normals) == nV, len(m.UVs) == nV, len(m.UV2s) == nV
	hasT, hasC := len(m.Tangents) == nV, len(m.Colors) == nV
	hasVC := len(ex.Colors) == nV

	// Keep the side the bulk of the vertices is on; a mesh centred on the plane keeps the positive side.
	var sum float64
	for _, p := range m.Positions {
		sum += float64(vecAxis(p, ax))
	}
	side := float32(1)
	if sum < 0 {
		side = -1
	}
	dist := func(p math3d.Vec3) float32 { return side * vecAxis(p, ax) }

	var out render3d.Mesh
	var outEx VertexExtras
	remap := make([]int32, nV)
	for i := range remap {
		remap[i] = -1
	}
	addVertex := func(p, n math3d.Vec3, uv, uv2 math3d.Vec2, t math3d.Vec4, c core.Color, vc math3d.Vec4) uint32 {
		if d := dist(p); d <= mirrorPlaneEps && d >= -mirrorPlaneEps {
			p = setVecAxis(p, ax, 0)
		}
		out.Positions = append(out.Positions, p)
		if hasN {
			out.Normals = append(out.Normals, n)
		}
		if hasUV {
			out.UVs = append(out.UVs, uv)
		}
		if hasUV2 {
			out.UV2s = append(out.UV2s, uv2)
		}
		if hasT {
			out.Tangents = append(out.Tangents, t)
		}
		if hasC {
			out.Colors = append(out.Colors, c)
		}
		if hasVC {
			outEx.Colors = append(outEx.Colors, vc)
		}
		return uint32(len(out.Positions) - 1)
	}
	attr := func(i int) (math3d.Vec3, math3d.Vec2, math3d.Vec2, math3d.Vec4, core.Color, math3d.Vec4) {
		var n math3d.Vec3
		var uv, uv2 math3d.Vec2
		var t, vc math3d.Vec4
		var c core.Color
		if hasN {
			n = m.Normals[i]
		}
		if hasUV {
			uv = m.UVs[i]
		}
		if hasUV2 {
			uv2 = m.UV2s[i]
		}
		if hasT {
			t = m.Tangents[i]
		}
		if hasC {
			c = m.Colors[i]
		}
		if hasVC {
			vc = ex.Colors[i]
		}
		return n, uv, uv2, t, c, vc
	}
	keepVertex := func(i int) uint32 {
		if remap[i] < 0 {
			n, uv, uv2, t, c, vc := attr(i)
			remap[i] = int32(addVertex(m.Positions[i], n, uv, uv2, t, c, vc))
		}
		return uint32(remap[i])
	}
	// cut returns the vertex where edge a-b (a kept, b dropped) crosses the plane, shared by both triangles of the edge.
	cuts := make(map[[2]int]uint32)
	cut := func(a, b int) uint32 {
		key := [2]int{min(a, b), max(a, b)}
		if idx, ok := cuts[key]; ok {
			return idx
		}
		da, db := dist(m.Positions[a]), dist(m.Positions[b])
		f := da / (da - db)
		lerp3 := func(x, y math3d.Vec3) math3d.Vec3 { return x.Add(y.Sub(x).Scale(f)) }
		lerp2 := func(x, y math3d.Vec2) math3d.Vec2 {
			return math3d.Vec2{X: x.X + (y.X-x.X)*f, Y: x.Y + (y.Y-x.Y)*f}
		}
		na, uva, uv2a, ta, ca, vca := attr(a)
		nb, uvb, uv2b, tb, cb, vcb := attr(b)
		n := lerp3(na, nb)
		if n.LenSq() > 1e-12 {
			n = n.Norm()
		}
		t3 := lerp3(math3d.Vec3{X: ta.X, Y: ta.Y, Z: ta.Z}, math3d.Vec3{X: tb.X, Y: tb.Y, Z: tb.Z})
		if t3.LenSq() > 1e-12 {
			t3 = t3.Norm()
		}
		p := setVecAxis(lerp3(m.Positions[a], m.Positions[b]), ax, 0)
		idx := addVertex(p, n, lerp2(uva, uvb), lerp2(uv2a, uv2b), math3d.Vec4{X: t3.X, Y: t3.Y, Z: t3.Z, W: ta.W}, lerpColor(ca, cb, f), LerpVec4(vca, vcb, f))
		cuts[key] = idx
		return idx
	}

	var kept []uint32
	var pieces []meshfaces.Cut
	faceOf := meshfaces.Of(m.Faces, len(srcIdx)/3)
	for ti := 0; ti+2 < len(srcIdx); ti += 3 {
		tri := [3]int{int(srcIdx[ti]), int(srcIdx[ti+1]), int(srcIdx[ti+2])}
		if tri[0] >= nV || tri[1] >= nV || tri[2] >= nV {
			continue
		}
		var d [3]float32
		in, on := 0, 0
		for k, vi := range tri {
			d[k] = dist(m.Positions[vi])
			switch {
			case d[k] > mirrorPlaneEps:
				in++
			case d[k] >= -mirrorPlaneEps:
				on++
			}
		}
		if in == 0 {
			// Entirely on the dropped side, or lying in the plane.
			continue
		}
		// Clip the triangle to the kept side (Sutherland-Hodgman), which preserves its winding.
		var poly []uint32
		for k := range 3 {
			a, b := tri[k], tri[(k+1)%3]
			da, db := d[k], d[(k+1)%3]
			if da >= -mirrorPlaneEps {
				poly = append(poly, keepVertex(a))
			}
			switch {
			case da > mirrorPlaneEps && db < -mirrorPlaneEps:
				poly = append(poly, cut(a, b))
			case da < -mirrorPlaneEps && db > mirrorPlaneEps:
				poly = append(poly, cut(b, a))
			}
		}
		for k := 1; k+1 < len(poly); k++ {
			kept = append(kept, poly[0], poly[k], poly[k+1])
			if faceOf != nil {
				pieces = append(pieces, meshfaces.Cut{Tri: [3]uint32{poly[0], poly[k], poly[k+1]}, Face: faceOf[ti/3], Piece: ti})
			}
		}
	}
	if faceOf != nil {
		tris := make([][3]uint32, len(srcIdx)/3)
		for i := range tris {
			tris[i] = [3]uint32(srcIdx[3*i:])
		}
		onDiagonal := map[uint32]bool{}
		diagonals := meshfaces.Diagonals(m.Positions, tris, m.Faces)
		for e, v := range cuts {
			if diagonals[[2]uint32{uint32(min(e[0], e[1])), uint32(max(e[0], e[1]))}] {
				onDiagonal[v] = true
			}
		}
		var counts []uint32
		tris, counts, _ = meshfaces.Rejoin(pieces, out.Positions, func(v uint32) bool { return onDiagonal[v] })
		kept = kept[:0]
		for _, t := range tris {
			kept = append(kept, t[:]...)
		}
		out.Faces = meshfaces.Repeat(counts, 2)
	}

	// Reflect the kept half: vertices on the plane are shared, so their normals lose the axis component and match across the seam.
	half := len(out.Positions)
	mirrorIdx := make([]uint32, half)
	for i := range half {
		p := out.Positions[i]
		if vecAxis(p, ax) == 0 {
			if hasN {
				if n := setVecAxis(out.Normals[i], ax, 0); n.LenSq() > 1e-6 {
					out.Normals[i] = n.Norm()
				}
			}
			mirrorIdx[i] = uint32(i)
			continue
		}
		var n math3d.Vec3
		var uv, uv2 math3d.Vec2
		var t math3d.Vec4
		if hasN {
			n = setVecAxis(out.Normals[i], ax, -vecAxis(out.Normals[i], ax))
		}
		if hasUV {
			uv = out.UVs[i]
		}
		if hasUV2 {
			uv2 = out.UV2s[i]
		}
		if hasT {
			// A reflection negates the tangent's axis component and the bitangent's handedness.
			t3 := math3d.Vec3{X: out.Tangents[i].X, Y: out.Tangents[i].Y, Z: out.Tangents[i].Z}
			t3 = setVecAxis(t3, ax, -vecAxis(t3, ax))
			t = math3d.Vec4{X: t3.X, Y: t3.Y, Z: t3.Z, W: -out.Tangents[i].W}
		}
		out.Positions = append(out.Positions, setVecAxis(p, ax, -vecAxis(p, ax)))
		if hasN {
			out.Normals = append(out.Normals, n)
		}
		if hasUV {
			out.UVs = append(out.UVs, uv)
		}
		if hasUV2 {
			out.UV2s = append(out.UV2s, uv2)
		}
		if hasT {
			out.Tangents = append(out.Tangents, t)
		}
		if hasC {
			out.Colors = append(out.Colors, out.Colors[i])
		}
		if hasVC {
			outEx.Colors = append(outEx.Colors, outEx.Colors[i])
		}
		mirrorIdx[i] = uint32(len(out.Positions) - 1)
	}
	out.Indices = make([]uint32, 0, len(kept)*2)
	out.Indices = append(out.Indices, kept...)
	for k := 0; k+2 < len(kept); k += 3 {
		out.Indices = append(out.Indices, mirrorIdx[kept[k]], mirrorIdx[kept[k+2]], mirrorIdx[kept[k+1]])
	}
	return out, outEx
}

// taubinSmoothMesh runs iters Taubin steps over m welded by position and recomputes its normals. With keepCreases a welded position whose vertices carry two or more distinct normals (a crease or corner) stays put, and the normals are recomputed per group of vertices sharing a position and a normal (smoothGroups), so the split normals along a crease stay split.
func TaubinSmoothMesh(m render3d.Mesh, iters int, keepCreases bool) render3d.Mesh {
	return taubinSmooth(m, nil, nil, iters, keepCreases)
}

// taubinSmooth is TaubinSmoothMesh for a mesh joined from several surfaces, home naming the one each vertex is of, so that vertices of two surfaces at one place stay apart. A vertex hold is set for moves only across the surface: its texture would slide with it along the surface, which bends a painted eye that has no bump to smooth.
func taubinSmooth(m render3d.Mesh, home []int, hold []bool, iters int, keepCreases bool) render3d.Mesh {
	if len(m.Positions) < 3 || iters <= 0 {
		return m
	}
	out := scenecore2.CloneMesh(m)
	nV := len(out.Positions)
	indexed := len(out.Indices) >= 3
	triCount := nV / 3
	if indexed {
		triCount = len(out.Indices) / 3
	}

	// Weld vertices by quantized position so flat-shaded faces smooth continuously across shared corners.
	type weldKey struct {
		at   scenecore3.QuantVert
		home int
	}
	keyToWeld := make(map[weldKey]int, nV)
	vertToWeld := make([]int, nV)
	var weldPos []math3d.Vec3
	for i, p := range out.Positions {
		k := weldKey{at: scenecore5.QuantizeWorld(p)}
		if home != nil {
			k.home = home[i]
		}
		wi, ok := keyToWeld[k]
		if !ok {
			wi = len(weldPos)
			keyToWeld[k] = wi
			weldPos = append(weldPos, p)
		}
		vertToWeld[i] = wi
	}
	nW := len(weldPos)
	adjSet := make([]map[int]struct{}, nW)
	edgeCnt := make(map[scenecore3.TopoEdge]int, triCount*3)
	for ti := range triCount {
		var i0, i1, i2 int
		if indexed {
			i0, i1, i2 = int(out.Indices[ti*3]), int(out.Indices[ti*3+1]), int(out.Indices[ti*3+2])
		} else {
			i0, i1, i2 = ti*3, ti*3+1, ti*3+2
		}
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		w0, w1, w2 := vertToWeld[i0], vertToWeld[i1], vertToWeld[i2]
		if w0 == w1 || w1 == w2 || w2 == w0 {
			continue
		}
		for _, pair := range [3][2]int{{w0, w1}, {w1, w2}, {w2, w0}} {
			a, b := pair[0], pair[1]
			if adjSet[a] == nil {
				adjSet[a] = make(map[int]struct{}, 6)
			}
			if adjSet[b] == nil {
				adjSet[b] = make(map[int]struct{}, 6)
			}
			adjSet[a][b] = struct{}{}
			adjSet[b][a] = struct{}{}
			edgeCnt[scenecore5.MakeTopoEdge(a, b)]++
		}
	}
	adj := make([][]int, nW)
	boundary := make([]bool, nW)
	for e, cnt := range edgeCnt {
		if cnt == 1 {
			boundary[e.A] = true
			boundary[e.B] = true
		}
	}
	for i := range nW {
		for nb := range adjSet[i] {
			adj[i] = append(adj[i], nb)
		}
		// Map iteration order is random; sort so the float sums in step add neighbours in an order fixed by the topology, keeping the output byte-identical run to run.
		slices.Sort(adj[i])
	}

	step := func(src, dst []math3d.Vec3, factor float32) {
		for i := range nW {
			nbs := adj[i]
			if len(nbs) == 0 {
				dst[i] = src[i]
				continue
			}
			var avg math3d.Vec3
			cnt := 0
			if boundary[i] {
				for _, nb := range nbs {
					if boundary[nb] {
						avg = avg.Add(src[nb])
						cnt++
					}
				}
			}
			if cnt == 0 {
				for _, nb := range nbs {
					avg = avg.Add(src[nb])
				}
				cnt = len(nbs)
			}
			avg = avg.Scale(1 / float32(cnt))
			delta := avg.Sub(src[i])
			f := factor
			if boundary[i] {
				f *= 0.5
			}
			dst[i] = src[i].Add(delta.Scale(f))
		}
	}

	var pinned []bool
	var groupOf []int
	var origPos []math3d.Vec3
	nG := 0
	if keepCreases || slices.Contains(hold, true) {
		origPos = slices.Clone(weldPos)
	}
	if keepCreases {
		groupOf, nG = smoothGroupsIn(out, home)
		// A welded position is pinned when its vertices fall in two or more normal groups.
		first := make([]int, nW)
		for i := range first {
			first[i] = -1
		}
		pinned = make([]bool, nW)
		for i := range nV {
			w := vertToWeld[i]
			switch {
			case first[w] < 0:
				first[w] = groupOf[i]
			case first[w] != groupOf[i]:
				pinned[w] = true
			}
		}
	}

	tmp := make([]math3d.Vec3, nW)
	const lambda = float32(0.50)
	const mu = float32(-0.53)
	for range iters {
		step(weldPos, tmp, lambda)
		step(tmp, weldPos, mu)
		for i, p := range pinned {
			if p {
				weldPos[i] = origPos[i]
			}
		}
	}
	if slices.Contains(hold, true) {
		// Along the normals of the smooth surface each vertex comes to lie on it without leaving its place in the texture.
		m := render3d.Mesh{Positions: weldPos, Indices: make([]uint32, 0, triCount*3)}
		for c := range triCount * 3 {
			if indexed {
				c = int(out.Indices[c])
			}
			m.Indices = append(m.Indices, uint32(vertToWeld[c]))
		}
		self := make([]int, nW)
		for i := range self {
			self[i] = i
		}
		RecomputeSmoothNormals(&m, self, nW)
		held := make([]bool, nW)
		for i, h := range hold {
			held[vertToWeld[i]] = held[vertToWeld[i]] || h
		}
		for i, h := range held {
			if h && len(adj[i]) > 0 {
				weldPos[i] = origPos[i].Add(m.Normals[i].Scale(weldPos[i].Sub(origPos[i]).Dot(m.Normals[i])))
			}
		}
	}
	for i := range nV {
		out.Positions[i] = weldPos[vertToWeld[i]]
	}
	if keepCreases {
		RecomputeSmoothNormals(&out, groupOf, nG)
	} else {
		RecomputeSmoothNormals(&out, vertToWeld, nW)
	}
	return out
}

// smoothGroups groups m's vertices by quantised position and quantised normal, as the deform modifiers do, so normals recomputed per group stay split along hard edges and stay shared where they were smooth. It returns each vertex's group and the number of groups, numbered in vertex order.
func SmoothGroups(m render3d.Mesh) ([]int, int) {
	return smoothGroupsIn(m, nil)
}

// smoothGroupsIn is SmoothGroups for a mesh of several surfaces, home naming the one each vertex is of: vertices of two surfaces share no group.
func smoothGroupsIn(m render3d.Mesh, home []int) ([]int, int) {
	nV := len(m.Positions)
	hasN := len(m.Normals) == nV
	type weldKey struct {
		p, n scenecore3.QuantVert
		home int
	}
	keyToWeld := make(map[weldKey]int, nV)
	vertToWeld := make([]int, nV)
	nW := 0
	for i, pos := range m.Positions {
		k := weldKey{p: scenecore5.QuantizeWorld(pos)}
		if home != nil {
			k.home = home[i]
		}
		if hasN {
			n := m.Normals[i]
			k.n = scenecore3.QuantVert{X: int64(math.Round(float64(n.X) * 1e3)), Y: int64(math.Round(float64(n.Y) * 1e3)), Z: int64(math.Round(float64(n.Z) * 1e3))}
		}
		wi, ok := keyToWeld[k]
		if !ok {
			wi = nW
			keyToWeld[k] = wi
			nW++
		}
		vertToWeld[i] = wi
	}
	return vertToWeld, nW
}

func RecomputeSmoothNormals(m *render3d.Mesh, vertToWeld []int, nW int) {
	nV := len(m.Positions)
	indexed := len(m.Indices) >= 3
	triCount := nV / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	accum := make([]math3d.Vec3, nW)
	for ti := range triCount {
		var i0, i1, i2 int
		if indexed {
			i0, i1, i2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
		} else {
			i0, i1, i2 = ti*3, ti*3+1, ti*3+2
		}
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		fn := m.Positions[i1].Sub(m.Positions[i0]).Cross(m.Positions[i2].Sub(m.Positions[i0]))
		accum[vertToWeld[i0]] = accum[vertToWeld[i0]].Add(fn)
		accum[vertToWeld[i1]] = accum[vertToWeld[i1]].Add(fn)
		accum[vertToWeld[i2]] = accum[vertToWeld[i2]].Add(fn)
	}
	m.Normals = make([]math3d.Vec3, nV)
	for i := range nV {
		n := accum[vertToWeld[i]]
		if n.LenSq() > 1e-12 {
			m.Normals[i] = n.Norm()
		} else {
			m.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
}

func deformScenePositions(b *scenemodel.Built, mm *MeshMutator, modifier string, fn func(math3d.Vec3) math3d.Vec3) error {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := scenecore2.CloneMesh(p.Mesh)
			// Group vertices that share a position and an original normal, before deforming, so normals are recomputed per smoothing group: split vertices along hard edges stay split (a deformed box keeps flat faces) while shared smooth normals stay smooth.
			vertToWeld, nW := SmoothGroups(m)
			for i, pos := range m.Positions {
				m.Positions[i] = fn(pos)
			}
			RecomputeSmoothNormals(&m, vertToWeld, nW)
			if err := mm.Set(d, pi, m, p.VertexColors, p.Skin, modifier); err != nil {
				return err
			}
		}
	}
	return nil
}

func ApplyTaper(p math3d.Vec3, b math3d.AABB, axis string, factor float32) math3d.Vec3 {
	c := b.Center()
	sz := b.Size()
	switch axis {
	case "x":
		if sz.X < 1e-6 {
			return p
		}
		t := (p.X - b.Min.X) / sz.X
		s := max(float32(0.05), 1+factor*t)
		return math3d.Vec3{X: p.X, Y: c.Y + (p.Y-c.Y)*s, Z: c.Z + (p.Z-c.Z)*s}
	case "z":
		if sz.Z < 1e-6 {
			return p
		}
		t := (p.Z - b.Min.Z) / sz.Z
		s := max(float32(0.05), 1+factor*t)
		return math3d.Vec3{X: c.X + (p.X-c.X)*s, Y: c.Y + (p.Y-c.Y)*s, Z: p.Z}
	default: // "y"
		if sz.Y < 1e-6 {
			return p
		}
		t := (p.Y - b.Min.Y) / sz.Y
		s := max(float32(0.05), 1+factor*t)
		return math3d.Vec3{X: c.X + (p.X-c.X)*s, Y: p.Y, Z: c.Z + (p.Z-c.Z)*s}
	}
}

func ApplyTwist(p math3d.Vec3, b math3d.AABB, axis string, deg float32) math3d.Vec3 {
	c := b.Center()
	sz := b.Size()
	rad := float64(math3d.DegToRad(deg))
	switch axis {
	case "x":
		if sz.X < 1e-6 {
			return p
		}
		ang := rad * float64((p.X-b.Min.X)/sz.X-0.5)
		cs, sn := float32(math.Cos(ang)), float32(math.Sin(ang))
		dy, dz := p.Y-c.Y, p.Z-c.Z
		return math3d.Vec3{X: p.X, Y: c.Y + dy*cs - dz*sn, Z: c.Z + dy*sn + dz*cs}
	case "z":
		if sz.Z < 1e-6 {
			return p
		}
		ang := rad * float64((p.Z-b.Min.Z)/sz.Z-0.5)
		cs, sn := float32(math.Cos(ang)), float32(math.Sin(ang))
		dx, dy := p.X-c.X, p.Y-c.Y
		return math3d.Vec3{X: c.X + dx*cs - dy*sn, Y: c.Y + dx*sn + dy*cs, Z: p.Z}
	default: // "y"
		if sz.Y < 1e-6 {
			return p
		}
		ang := rad * float64((p.Y-b.Min.Y)/sz.Y-0.5)
		cs, sn := float32(math.Cos(ang)), float32(math.Sin(ang))
		dx, dz := p.X-c.X, p.Z-c.Z
		return math3d.Vec3{X: c.X + dx*cs + dz*sn, Y: p.Y, Z: c.Z - dx*sn + dz*cs}
	}
}

func ApplyBend(p math3d.Vec3, b math3d.AABB, axis string, deg float32) math3d.Vec3 {
	c := b.Center()
	sz := b.Size()
	angTotal := float64(math3d.DegToRad(deg))
	if math.Abs(angTotal) < 1e-4 {
		return p
	}
	switch axis {
	case "x":
		if sz.X < 1e-6 {
			return p
		}
		R := float64(sz.X) / angTotal
		u := float64(p.X - c.X)
		phi := u / R
		r := R - float64(p.Y-c.Y)
		return math3d.Vec3{
			X: c.X + float32(r*math.Sin(phi)),
			Y: c.Y + float32(R-r*math.Cos(phi)),
			Z: p.Z,
		}
	case "z":
		if sz.Z < 1e-6 {
			return p
		}
		R := float64(sz.Z) / angTotal
		u := float64(p.Z - c.Z)
		phi := u / R
		r := R - float64(p.Y-c.Y)
		return math3d.Vec3{
			X: p.X,
			Y: c.Y + float32(R-r*math.Cos(phi)),
			Z: c.Z + float32(r*math.Sin(phi)),
		}
	default: // "y"
		if sz.Y < 1e-6 {
			return p
		}
		R := float64(sz.Y) / angTotal
		u := float64(p.Y - c.Y)
		phi := u / R
		r := R - float64(p.X-c.X)
		return math3d.Vec3{
			X: c.X + float32(R-r*math.Cos(phi)),
			Y: c.Y + float32(r*math.Sin(phi)),
			Z: p.Z,
		}
	}
}
