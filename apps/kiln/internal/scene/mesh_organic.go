package scene

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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
}

func (o OrganicDeformOptions) active() bool {
	return o.MirrorAxis != "" || o.SmoothIterations > 0 ||
		(o.TaperAxis != "" && o.TaperFactor != 0) ||
		(o.TwistAxis != "" && o.TwistDeg != 0) ||
		(o.BendAxis != "" && o.BendDeg != 0)
}

func applyOrganicModifiers(b *scenemodel.Built, opts OrganicDeformOptions, nextMeshID *uint32) {
	if b == nil || !opts.active() {
		return
	}
	// Bake world transforms into vertices first so mirror planes and deform axes operate cleanly in world space.
	bakeWorldTransforms(b, nextMeshID)

	if opts.MirrorAxis != "" {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				p.Mesh = mirrorMesh(p.Mesh, opts.MirrorAxis)
				p.MeshID = *nextMeshID
				*nextMeshID++
				p.LODs = nil
				p.VertexColors = nil
			}
		}
	}

	if opts.SmoothIterations > 0 {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				p.Mesh = taubinSmoothMesh(p.Mesh, opts.SmoothIterations)
				p.MeshID = *nextMeshID
				*nextMeshID++
				p.LODs = nil
			}
		}
	}

	if opts.TaperAxis != "" && opts.TaperFactor != 0 {
		if bounds, ok, _ := TargetBounds(b, ""); ok {
			deformScenePositions(b, nextMeshID, func(p math3d.Vec3) math3d.Vec3 {
				return applyTaper(p, bounds, opts.TaperAxis, opts.TaperFactor)
			})
		}
	}

	if opts.TwistAxis != "" && opts.TwistDeg != 0 {
		if bounds, ok, _ := TargetBounds(b, ""); ok {
			deformScenePositions(b, nextMeshID, func(p math3d.Vec3) math3d.Vec3 {
				return applyTwist(p, bounds, opts.TwistAxis, opts.TwistDeg)
			})
		}
	}

	if opts.BendAxis != "" && opts.BendDeg != 0 {
		if bounds, ok, _ := TargetBounds(b, ""); ok {
			deformScenePositions(b, nextMeshID, func(p math3d.Vec3) math3d.Vec3 {
				return applyBend(p, bounds, opts.BendAxis, opts.BendDeg)
			})
		}
	}
}

func bakeWorldTransforms(b *scenemodel.Built, nextMeshID *uint32) {
	origWMs := make([]math3d.Mat4, len(b.Drawables))
	for i, d := range b.Drawables {
		if d != nil && d.Node != nil && nodeChainVisible(d.Node) {
			origWMs[i] = d.Node.WorldMatrix()
		}
	}
	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := origWMs[i]
		if wm == math3d.Mat4Identity() {
			continue
		}
		nMat := normalMatrix3(wm)
		flip := mat3Det(wm) < 0
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := cloneMesh(p.Mesh)
			for vi, pos := range m.Positions {
				m.Positions[vi] = wm.TransformPoint(pos)
			}
			for vi, n := range m.Normals {
				wn := mulMat3Vec3(nMat, n)
				if wn.LenSq() > 1e-12 {
					wn = wn.Norm()
				}
				m.Normals[vi] = wn
			}
			if flip {
				flipMeshWinding(&m)
			}
			p.Mesh = m
			p.MeshID = *nextMeshID
			*nextMeshID++
			p.LODs = nil
		}
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for cur := d.Node; cur != nil; cur = cur.Parent() {
			cur.SetLocal(math3d.TransformIdentity())
		}
	}
}

func mirrorMesh(m render3d.Mesh, axis string) render3d.Mesh {
	origV := len(m.Positions)
	if origV < 3 {
		return m
	}
	// Ensure indexed representation so mirroring shares cleanly and flips winding per triangle.
	var srcIdx []uint32
	if len(m.Indices) >= 3 {
		srcIdx = m.Indices
	} else {
		srcIdx = make([]uint32, origV)
		for i := range origV {
			srcIdx[i] = uint32(i)
		}
	}

	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, origV*2),
		Indices:   make([]uint32, 0, len(srcIdx)*2),
	}
	copy(out.Positions, m.Positions)
	for i, p := range m.Positions {
		mp := p
		switch axis {
		case "x":
			mp.X = -mp.X
		case "y":
			mp.Y = -mp.Y
		case "z":
			mp.Z = -mp.Z
		}
		out.Positions[origV+i] = mp
	}
	if len(m.Normals) == origV {
		out.Normals = make([]math3d.Vec3, origV*2)
		copy(out.Normals, m.Normals)
		for i, n := range m.Normals {
			mn := n
			switch axis {
			case "x":
				mn.X = -mn.X
			case "y":
				mn.Y = -mn.Y
			case "z":
				mn.Z = -mn.Z
			}
			out.Normals[origV+i] = mn
		}
	}
	if len(m.UVs) == origV {
		out.UVs = make([]math3d.Vec2, origV*2)
		copy(out.UVs, m.UVs)
		copy(out.UVs[origV:], m.UVs)
	}
	if len(m.UV2s) == origV {
		out.UV2s = make([]math3d.Vec2, origV*2)
		copy(out.UV2s, m.UV2s)
		copy(out.UV2s[origV:], m.UV2s)
	}
	out.Indices = append(out.Indices, srcIdx...)
	// Flip winding on mirrored half so face normals stay outward.
	for i := 0; i+2 < len(srcIdx); i += 3 {
		out.Indices = append(out.Indices, srcIdx[i]+uint32(origV), srcIdx[i+2]+uint32(origV), srcIdx[i+1]+uint32(origV))
	}
	return out
}

func taubinSmoothMesh(m render3d.Mesh, iters int) render3d.Mesh {
	if len(m.Positions) < 3 || iters <= 0 {
		return m
	}
	out := cloneMesh(m)
	nV := len(out.Positions)
	indexed := len(out.Indices) >= 3
	triCount := nV / 3
	if indexed {
		triCount = len(out.Indices) / 3
	}

	// Weld vertices by quantized position so flat-shaded faces smooth continuously across shared corners.
	keyToWeld := make(map[quantVert]int, nV)
	vertToWeld := make([]int, nV)
	var weldPos []math3d.Vec3
	for i, p := range out.Positions {
		k := quantizeWorld(p)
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
	edgeCnt := make(map[topoEdge]int, triCount*3)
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
			edgeCnt[makeTopoEdge(a, b)]++
		}
	}
	adj := make([][]int, nW)
	boundary := make([]bool, nW)
	for e, cnt := range edgeCnt {
		if cnt == 1 {
			boundary[e.a] = true
			boundary[e.b] = true
		}
	}
	for i := range nW {
		for nb := range adjSet[i] {
			adj[i] = append(adj[i], nb)
		}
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

	tmp := make([]math3d.Vec3, nW)
	const lambda = float32(0.50)
	const mu = float32(-0.53)
	for range iters {
		step(weldPos, tmp, lambda)
		step(tmp, weldPos, mu)
	}
	for i := range nV {
		out.Positions[i] = weldPos[vertToWeld[i]]
	}
	recomputeSmoothNormals(&out, vertToWeld, nW)
	return out
}

func recomputeSmoothNormals(m *render3d.Mesh, vertToWeld []int, nW int) {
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

func deformScenePositions(b *scenemodel.Built, nextMeshID *uint32, fn func(math3d.Vec3) math3d.Vec3) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := cloneMesh(p.Mesh)
			nV := len(m.Positions)
			// Capture welded connectivity before deformation for smooth normal regeneration.
			keyToWeld := make(map[quantVert]int, nV)
			vertToWeld := make([]int, nV)
			nW := 0
			for i, pos := range m.Positions {
				k := quantizeWorld(pos)
				wi, ok := keyToWeld[k]
				if !ok {
					wi = nW
					keyToWeld[k] = wi
					nW++
				}
				vertToWeld[i] = wi
				m.Positions[i] = fn(pos)
			}
			recomputeSmoothNormals(&m, vertToWeld, nW)
			p.Mesh = m
			p.MeshID = *nextMeshID
			*nextMeshID++
			p.LODs = nil
		}
	}
}

func applyTaper(p math3d.Vec3, b math3d.AABB, axis string, factor float32) math3d.Vec3 {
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

func applyTwist(p math3d.Vec3, b math3d.AABB, axis string, deg float32) math3d.Vec3 {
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

func applyBend(p math3d.Vec3, b math3d.AABB, axis string, deg float32) math3d.Vec3 {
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
