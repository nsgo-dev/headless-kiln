package scenetannery

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildSkinMesh converts a branching node/edge graph with per-node radii into a watertight,
// smooth-blended organic triangle mesh wrapped as a *Scene, with optional Taubin smoothing,
// Loop subdivision, and an auto-generated glTF armature + bound skin weights.
func BuildSkinMesh(spec scenelod.SkinMeshSpec) (*sceneclothedit1.Scene, scenescatter.SkinMeshStats, error) {
	if len(spec.Nodes) == 0 {
		return nil, scenescatter.SkinMeshStats{}, errors.New("skin mesh: at least one node is required")
	}

	res := spec.Resolution
	if res == 0 {
		res = scenelod.DefaultSkinMeshResolution
	}
	if res < scenesculpt.SculptMinResolution || res > scenesculpt.SculptMaxResolution {
		return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: resolution must be between %d and %d, got %d", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution, res)
	}

	blend := scenelod.DefaultSkinMeshBlend
	if spec.Blend != nil {
		blend = *spec.Blend
	}
	if math.IsNaN(blend) || math.IsInf(blend, 0) || blend < 0 {
		return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: blend must be finite and >= 0, got %v", blend)
	}
	if spec.Smooth < 0 {
		return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: smooth must be >= 0, got %d", spec.Smooth)
	}
	if spec.Subdivide < 0 || spec.Subdivide > scenelod.MaxSkinMeshSubdivide {
		return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: subdivide must be between 0 and %d, got %d", scenelod.MaxSkinMeshSubdivide, spec.Subdivide)
	}

	colorHex := strings.TrimSpace(spec.Color)
	if colorHex == "" {
		colorHex = scenelod.DefaultSkinMeshColor
	}
	baseColor, err := scenesculpt.ParseSculptColor("color", colorHex)
	if err != nil {
		return nil, scenescatter.SkinMeshStats{}, err
	}
	roughness, err := scenesculpt.SculptUnit("roughness", spec.Roughness, scenelod.DefaultSkinMeshRoughness)
	if err != nil {
		return nil, scenescatter.SkinMeshStats{}, err
	}
	metallic, err := scenesculpt.SculptUnit("metallic", spec.Metallic, 0)
	if err != nil {
		return nil, scenescatter.SkinMeshStats{}, err
	}

	// Validate and compile nodes.
	nodes := make([]scenelod.CompiledSkinNode, len(spec.Nodes))
	nodeByID := make(map[string]int, len(spec.Nodes))
	for i, n := range spec.Nodes {
		id := strings.TrimSpace(n.ID)
		if id == "" {
			return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d]: id is required", i)
		}
		if _, dup := nodeByID[id]; dup {
			return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d]: duplicate node id %q", i, id)
		}
		if spec.Rig {
			if strings.ContainsAny(id, "/#") {
				return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d]: node id %q contains '/' or '#', reserved by glTF node paths", i, id)
			}
			if id == scenesculpt.SculptRootName {
				return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d]: node id %q collides with scene root node name", i, id)
			}
		}
		for c := range 3 {
			if math.IsNaN(n.Pos[c]) || math.IsInf(n.Pos[c], 0) {
				return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d] (%q): pos must be finite", i, id)
			}
		}
		rad := n.Radius
		if !rad.Set {
			if rad.Rx > 0 || rad.Ry > 0 {
				if rad.Ry == 0 {
					rad.Ry = rad.Rx
				}
				if rad.Rx == 0 {
					rad.Rx = rad.Ry
				}
				rad.Set = true
			} else {
				rad = scenelod.NewSkinRadius(scenelod.DefaultSkinMeshRadius)
			}
		}
		if math.IsNaN(rad.Rx) || math.IsInf(rad.Rx, 0) || rad.Rx <= 0 ||
			math.IsNaN(rad.Ry) || math.IsInf(rad.Ry, 0) || rad.Ry <= 0 {
			return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d] (%q): radius must be positive and finite, got [%v, %v]", i, id, rad.Rx, rad.Ry)
		}
		nodeByID[id] = i
		nodes[i] = scenelod.CompiledSkinNode{Id: id, Pos: n.Pos, Rad: rad}
	}

	if spec.Rig && len(nodes) > render3d.MaxSkinJoints {
		return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: %d nodes exceeds maximum %d skin joints", len(nodes), render3d.MaxSkinJoints)
	}

	// Validate and compile edges.
	degree := make([]int, len(nodes))
	edges := make([]scenelod.CompiledSkinEdge, 0, len(spec.Edges))
	maxK := 0.0
	for i, e := range spec.Edges {
		uID, vID := strings.TrimSpace(e[0]), strings.TrimSpace(e[1])
		u, okU := nodeByID[uID]
		if !okU {
			return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: edges[%d]: unknown node %q", i, e[0])
		}
		v, okV := nodeByID[vID]
		if !okV {
			return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: edges[%d]: unknown node %q", i, e[1])
		}
		if u == v {
			return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: edges[%d]: self-loop on node %q", i, uID)
		}
		degree[u]++
		degree[v]++
		ce := scenelod.CompileSkinEdge(u, v, nodes[u], nodes[v], blend)
		if ce.K > maxK {
			maxK = ce.K
		}
		edges = append(edges, ce)
	}

	var isolated []scenelod.CompiledSkinNode
	for i, n := range nodes {
		if degree[i] == 0 {
			isolated = append(isolated, n)
		}
	}

	// Compute padded bounding box covering every node radius plus smooth-union swelling.
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	maxRad := 0.0
	for _, n := range nodes {
		r := n.Rad.Max()
		if r > maxRad {
			maxRad = r
		}
		for c := range 3 {
			if n.Pos[c]-r < lo[c] {
				lo[c] = n.Pos[c] - r
			}
			if n.Pos[c]+r > hi[c] {
				hi[c] = n.Pos[c] + r
			}
		}
	}
	// Polynomial smin swells the union by at most 0.25*k per fold; add generous padding.
	pad := maxK*0.6 + maxRad*0.15 + 1e-3
	for c := range 3 {
		lo[c] -= pad
		hi[c] += pad
	}

	sdf := func(x, y, z float64) float64 {
		p := [3]float64{x, y, z}
		d := math.Inf(1)
		for i := range edges {
			de := scenelod.EvalSkinEdgeSDF(p, &edges[i])
			if i == 0 {
				d = de
			} else {
				d = scenelod.SkinSmin(d, de, edges[i].K)
			}
		}
		for i := range isolated {
			dn := scenelod.EvalSkinNodeSDF(p, &isolated[i])
			if math.IsInf(d, 1) {
				d = dn
			} else {
				d = scenelod.SkinSmin(d, dn, blend*isolated[i].Rad.Avg())
			}
		}
		return d
	}

	mesh, err := scenedistillery.PolygonizeSDF(lo, hi, res, sdf)
	if err != nil {
		return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: polygonize: %w", err)
	}

	if spec.Smooth > 0 {
		mesh = scenemesh.TaubinSmoothMesh(mesh, spec.Smooth, false)
	}
	if spec.Subdivide > 0 {
		sm, err := mesh.Subdivide(spec.Subdivide)
		if err != nil {
			return nil, scenescatter.SkinMeshStats{}, fmt.Errorf("skin mesh: subdivide: %w", err)
		}
		mesh = sm
	}

	boundary, nonManifold := scenesculpt.CountOpenEdges(mesh.Indices)
	watertight := boundary == 0 && nonManifold == 0

	meshName := strings.TrimSpace(spec.Name)
	if meshName == "" {
		meshName = "skinmesh"
	}
	// Ensure the mesh node name never collides with a joint node name when rigged.
	if spec.Rig {
		if _, collides := nodeByID[meshName]; collides || meshName == scenesculpt.SculptRootName {
			meshName = meshName + "_mesh"
			for {
				if _, c2 := nodeByID[meshName]; !c2 && meshName != scenesculpt.SculptRootName {
					break
				}
				meshName += "_mesh"
			}
		}
	}

	mat := scenemodel.Material{
		BaseColor: baseColor,
		Roughness: roughness,
		Metallic:  metallic,
	}
	sc := sceneclothedit2.WrapSculptAsScene(meshName, []scenemodel.Part{{Mesh: mesh, Material: mat}})
	sc.Path = meshName + ".skin.yaml"

	bounds := mesh.Bounds()
	stats := scenescatter.SkinMeshStats{
		Nodes:      len(nodes),
		Edges:      len(edges),
		Resolution: res,
		Blend:      blend,
		Smooth:     spec.Smooth,
		Subdivide:  spec.Subdivide,
		Vertices:   len(mesh.Positions),
		Triangles:  len(mesh.Indices) / 3,
		Watertight: watertight,
		Bounds: scenecore4.Box{
			Min: scenecore2.Vec{float64(bounds.Min.X), float64(bounds.Min.Y), float64(bounds.Min.Z)},
			Max: scenecore2.Vec{float64(bounds.Max.X), float64(bounds.Max.Y), float64(bounds.Max.Z)},
		},
	}

	if spec.Rig {
		rootIdx, err := scenelod.SelectSkinRoot(spec, nodes, nodeByID)
		if err != nil {
			return nil, scenescatter.SkinMeshStats{}, err
		}
		bonesInfo, err := attachSkinMeshRig(sc, nodes, edges, rootIdx)
		if err != nil {
			return nil, scenescatter.SkinMeshStats{}, err
		}
		stats.Rigged = true
		stats.Root = nodes[rootIdx].Id
		stats.Joints = len(bonesInfo)
		stats.Bones = bonesInfo
	}

	return sc, stats, nil
}

// attachSkinMeshRig builds a BFS-ordered glTF armature rooted at rootIdx under sc's root node
// and binds per-vertex skin weights smoothly along every edge of the graph.
func attachSkinMeshRig(sc *sceneclothedit1.Scene, nodes []scenelod.CompiledSkinNode, edges []scenelod.CompiledSkinEdge, rootIdx int) ([]scenesculpt.SculptBoneInfo, error) {
	nNodes := len(nodes)
	adj := make([][]int, nNodes)
	for _, e := range edges {
		adj[e.U] = append(adj[e.U], e.V)
		adj[e.V] = append(adj[e.V], e.U)
	}

	// BFS spanning forest starting at rootIdx, then any remaining disconnected components in declaration order.
	visited := make([]bool, nNodes)
	bfsOrder := make([]int, 0, nNodes)
	nodeToJoint := make([]int, nNodes)
	for i := range nodeToJoint {
		nodeToJoint[i] = -1
	}
	jointParent := make([]int, nNodes)
	children := make([][]int, nNodes) // indexed by joint index

	runBFS := func(start int) {
		queue := []int{start}
		visited[start] = true
		jStart := len(bfsOrder)
		bfsOrder = append(bfsOrder, start)
		nodeToJoint[start] = jStart
		jointParent[jStart] = -1

		for len(queue) > 0 {
			u := queue[0]
			queue = queue[1:]
			ju := nodeToJoint[u]
			for _, v := range adj[u] {
				if visited[v] {
					continue
				}
				visited[v] = true
				jv := len(bfsOrder)
				bfsOrder = append(bfsOrder, v)
				nodeToJoint[v] = jv
				jointParent[jv] = ju
				children[ju] = append(children[ju], jv)
				queue = append(queue, v)
			}
		}
	}

	runBFS(rootIdx)
	for i := range nNodes {
		if !visited[i] {
			runBFS(i)
		}
	}

	b := sc.Built
	d := b.Drawables[0]
	sceneRoot := b.Layers[scenesculpt.SculptRootName]

	joints := make([]*scene3d.Node, nNodes)
	world := make([]math3d.Vec3, nNodes)
	rest := make([]math3d.Quat, nNodes)

	for ji, ni := range bfsOrder {
		world[ji] = scenesculpt.Vec3f(nodes[ni].Pos)
		var dir math3d.Vec3
		if len(children[ji]) > 0 {
			var sum math3d.Vec3
			for _, cj := range children[ji] {
				sum = sum.Add(scenesculpt.Vec3f(nodes[bfsOrder[cj]].Pos))
			}
			avgChild := sum.Scale(1.0 / float32(len(children[ji])))
			dir = avgChild.Sub(world[ji])
		} else if p := jointParent[ji]; p >= 0 {
			dir = world[ji].Sub(world[p])
		}
		if dir.Len() > 1e-5 {
			rest[ji] = scenesculpt.BoneRestRotation(dir)
		} else {
			rest[ji] = math3d.QuatIdentity()
		}

		jn := scene3d.NewNode(nodes[ni].Id)
		parentNode, localPos, localRot := sceneRoot, world[ji], rest[ji]
		if p := jointParent[ji]; p >= 0 {
			inv := rest[p].Conj()
			parentNode = joints[p]
			localPos = inv.RotateVec3(world[ji].Sub(world[p]))
			localRot = inv.Mul(rest[ji]).Norm()
		}
		jn.SetPosition(localPos)
		jn.SetRotation(localRot)
		if err := parentNode.AddChild(jn); err != nil {
			return nil, fmt.Errorf("skin mesh rig: add joint %q: %w", nodes[ni].Id, err)
		}
		joints[ji] = jn
	}

	ibm := make([]math3d.Mat4, nNodes)
	for i, j := range joints {
		m, ok := j.WorldMatrix().Inverse()
		if !ok {
			return nil, fmt.Errorf("skin mesh rig: joint %q rest matrix is not invertible", j.Name)
		}
		ibm[i] = m
	}

	skin := &scenemodel.Skin{Name: d.Object, Joints: joints, InverseBind: ibm}
	d.Skin = skin
	b.Skins = append(b.Skins, skin)

	bonesInfo := make([]scenesculpt.SculptBoneInfo, nNodes)
	for ji, ni := range bfsOrder {
		bonesInfo[ji].Name = nodes[ni].Id
		if p := jointParent[ji]; p >= 0 {
			bonesInfo[ji].Parent = nodes[bfsOrder[p]].Id
		}
	}

	// Precompute isolated node indices for weight fallback.
	var isolatedJoints []int
	for ni := range nodes {
		if len(adj[ni]) == 0 {
			isolatedJoints = append(isolatedJoints, nodeToJoint[ni])
		}
	}

	// Bind per-vertex skin weights smoothly along edges and nodes.
	jointW := make([]float64, nNodes)
	for pi := range d.Parts {
		part := &d.Parts[pi]
		nVerts := len(part.Mesh.Positions)
		ps := &scenemodel.PartSkin{
			Joints:  make([][4]uint16, nVerts),
			Weights: make([]math3d.Vec4, nVerts),
		}
		for vi, vp := range part.Mesh.Positions {
			p := [3]float64{float64(vp.X), float64(vp.Y), float64(vp.Z)}
			clear(jointW)

			for ei := range edges {
				e := &edges[ei]
				ju, jv := nodeToJoint[e.U], nodeToJoint[e.V]
				pa := [3]float64{p[0] - e.A[0], p[1] - e.A[1], p[2] - e.A[2]}
				var frac float64
				if e.Length > 1e-12 {
					y := pa[0]*e.T[0] + pa[1]*e.T[1] + pa[2]*e.T[2]
					frac = scenesculpt.ClampF64(y/e.Length, 0, 1)
				}
				s := frac * e.Length
				dx := pa[0] - s*e.T[0]
				dy := pa[1] - s*e.T[1]
				dz := pa[2] - s*e.T[2]
				dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
				r := e.Ra.Avg() + (e.Rb.Avg()-e.Ra.Avg())*frac
				if r < 1e-4 {
					r = 1e-4
				}
				dn := dist / r
				h := 0.0
				if dn < 2.5 {
					u := dn / 2.5
					h = (1 - u) * (1 - u) * (1 + 2*u)
				}
				wEdge := (h + scenesculpt.EnvelopeFloor) / (dn*dn + 1e-6)
				// Smoothstep blend along the edge from parent/start joint to child/end joint.
				blendT := frac * frac * (3.0 - 2.0*frac)
				jointW[ju] += wEdge * (1.0 - blendT)
				jointW[jv] += wEdge * blendT
			}

			for _, ji := range isolatedJoints {
				ni := bfsOrder[ji]
				dx := p[0] - nodes[ni].Pos[0]
				dy := p[1] - nodes[ni].Pos[1]
				dz := p[2] - nodes[ni].Pos[2]
				dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
				r := max(nodes[ni].Rad.Avg(), 1e-4)
				dn := dist / r
				jointW[ji] += (1.0 + scenesculpt.EnvelopeFloor) / (dn*dn + 1e-6)
			}

			var idx [4]uint16
			var top [4]float64
			for ji, w := range jointW {
				scenesculpt.InsertTop4(&idx, &top, uint16(ji), w)
			}
			if !(top[0] > 0) {
				ps.Joints[vi] = [4]uint16{0, 0, 0, 0}
				ps.Weights[vi] = math3d.Vec4{X: 1}
				bonesInfo[0].InfluencedVertices++
				continue
			}
			scale := 1.0 / top[0]
			nw := render3d.NormalizeSkinWeights(math3d.Vec4{
				X: float32(top[0] * scale),
				Y: float32(top[1] * scale),
				Z: float32(top[2] * scale),
				W: float32(top[3] * scale),
			})
			ps.Joints[vi] = idx
			ps.Weights[vi] = nw
			for k, wk := range [4]float32{nw.X, nw.Y, nw.Z, nw.W} {
				if wk > 0 {
					bonesInfo[idx[k]].InfluencedVertices++
				}
			}
		}
		part.Skin = ps
	}

	return bonesInfo, nil
}
