package gnmesh

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The Merge by Distance node's modes, as files saved from Blender 5.2 number them.
const (
	mergeAll       = 0
	mergeConnected = 1
)

// mergeByDistance merges the selected mesh vertices within the distance of each other. In All mode, each selected vertex in index order not yet merged takes in every later such vertex within the distance of it, as Cluster by Distance groups them; in Connected mode, the clusters at the ends of the edges between selected vertices join as Cluster by Connected joins them. Point clouds are reported: Blender 5.2 groups their points in a spatial order of its own, whatever their indices.
func mergeByDistance(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	d, err := x.Single("Distance", gn.TFloat)
	if err != nil {
		return err
	}
	if mode.I[0] != mergeAll && mode.I[0] != mergeConnected {
		return fmt.Errorf("its mode %d is not known", mode.I[0])
	}
	dist := float64(d.F[0])
	return mergeOp(x, func(c gn.Component, on []bool) ([]int32, error) {
		if _, ok := c.(*gn.PointCloud); ok {
			return nil, fmt.Errorf("it merges point cloud points in an order kiln does not evaluate")
		}
		pos, _, err := gn.Read(c, "position", gn.Point)
		if err != nil {
			return nil, err
		}
		ps := points64(pos)
		if m, ok := c.(*gn.Mesh); ok && mode.I[0] == mergeConnected {
			return connectedGroups(m, ps, on, dist), nil
		}
		group := make([]int32, len(ps))
		limit := make([]float64, len(ps))
		for i := range limit {
			limit[i] = dist
		}
		return nearClusters(ps, on, group, limit), nil
	}, sel)
}

// mergePoints merges the selected mesh vertices and point cloud points of each merge ID into the first of them. An unlinked Merge ID reads the index, as in Blender 5.2, so it merges nothing.
func mergePoints(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	id, err := x.Field("Merge ID", gn.TInt)
	if err != nil {
		return err
	}
	return mergeOp(x, func(c gn.Component, on []bool) ([]int32, error) {
		ids, err := gn.NewContext(c, gn.Point).EvalFull(id)
		if err != nil {
			return nil, err
		}
		into := make([]int32, len(on))
		first := map[int32]int32{}
		for i := range into {
			into[i] = int32(i)
			if !on[i] {
				continue
			}
			k := ids.Int(i)
			if f, ok := first[k]; ok {
				into[i] = f
			} else {
				first[k] = int32(i)
			}
		}
		return into, nil
	}, sel)
}

// mergeOp merges the points of the meshes and point clouds of the node's Geometry input, and of every geometry its instances place: groups gives each point the first point of the group it merges into, from the selection.
func mergeOp(x *gn.Exec, groups func(c gn.Component, on []bool) ([]int32, error), sel *gn.Field) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	pick := func(c gn.Component) ([]int32, []bool, error) {
		a, err := gn.NewContext(c, gn.Point).EvalFull(sel)
		if err != nil {
			return nil, nil, err
		}
		on := make([]bool, c.Size(gn.Point))
		for i := range on {
			on[i] = a.Bool(i)
		}
		into, err := groups(c, on)
		return into, on, err
	}
	out, err := gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
		if g.Mesh != nil && g.Mesh.Verts() > 0 {
			into, _, err := pick(g.Mesh)
			if err != nil {
				return nil, err
			}
			g = g.Replace(mergeMesh(g.Mesh, into))
		}
		if g.Points != nil && g.Points.Size(gn.Point) > 0 {
			into, on, err := pick(g.Points)
			if err != nil {
				return nil, err
			}
			g = g.Replace(mergeCloud(g.Points, into, on))
		}
		return g, nil
	})
	if err != nil {
		return err
	}
	x.Set("Geometry", gn.GeometryValue(out))
	return nil
}

func points64(a *gn.Array) [][3]float64 {
	ps := make([][3]float64, a.Len())
	for i := range ps {
		v := a.Vec(i)
		ps[i] = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
	}
	return ps
}

// connectedGroups gives each vertex the first vertex of its cluster, the clusters joined along the edges between selected vertices as Cluster by Connected joins them, within dist.
func connectedGroups(m *gn.Mesh, ps [][3]float64, on []bool, d float64) []int32 {
	edgeOn := make([]bool, len(m.Edges))
	limit := make([]float64, len(m.Edges))
	for e, ev := range m.Edges {
		edgeOn[e], limit[e] = on[ev[0]] && on[ev[1]], d
	}
	return firstOfGroups(connectedClusters(m.Edges, ps, edgeOn, limit))
}

// firstOfGroups gives each point the first point with its cluster ID.
func firstOfGroups(ids []int32) []int32 {
	first := map[int32]int32{}
	out := make([]int32, len(ids))
	for i, id := range ids {
		f, ok := first[id]
		if !ok {
			f = int32(i)
			first[id] = f
		}
		out[i] = f
	}
	return out
}

// vertexGroups numbers the points that are the first of their group in order, giving each point its merged point's index and each merged point the points merged into it.
func vertexGroups(into []int32) ([]int32, [][]int32) {
	index := make([]int32, len(into))
	var groups [][]int32
	for v, r := range into {
		if r == int32(v) {
			index[v] = int32(len(groups))
			groups = append(groups, nil)
		}
	}
	for v, r := range into {
		index[v] = index[r]
		groups[index[v]] = append(groups[index[v]], int32(v))
	}
	return index, groups
}

// mergeCloud merges the points of pc as into says, each merged point mixing the values of the points merged into it: the unselected points come first, in their order, and then the merged points of the selected ones.
func mergeCloud(pc *gn.PointCloud, into []int32, on []bool) *gn.PointCloud {
	_, groups := vertexGroups(into)
	if len(groups) == len(into) {
		return pc
	}
	var unselected, selected [][]int32
	for _, g := range groups {
		if on[g[0]] {
			selected = append(selected, g)
		} else {
			unselected = append(unselected, g)
		}
	}
	ordered := append(unselected, selected...)
	out := &gn.PointCloud{}
	for _, a := range pc.List {
		data := gn.MixGroups(a.Data, ordered, false)
		// The unselected points keep their values as they are, where the selected ones, merged or not, are mixed: a rotation mixed alone can come out as its opposite quaternion.
		for i, g := range unselected {
			data.Copy(i, a.Data, int(g[0]))
		}
		out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data})
	}
	return out
}

// mergeMesh merges the vertices of m as into says, each merged vertex mixing the values of the vertices merged into it. An edge whose ends merge is removed, and edges that come to join the same vertices become the first of them, mixing their values. A face loses the corners that come to repeat the vertex before them, its run of corners on one vertex becoming one corner that mixes their values; a face left with fewer than three corners, or with the vertices of a face before it, is removed.
func mergeMesh(m *gn.Mesh, into []int32) *gn.Mesh {
	index, groups := vertexGroups(into)
	if len(groups) == len(into) {
		return m
	}
	var edges [][2]int32
	var edgeGroups [][]int32
	at := map[[2]int32]int{}
	for e, ev := range m.Edges {
		a, b := index[ev[0]], index[ev[1]]
		if a == b {
			continue
		}
		k := [2]int32{min(a, b), max(a, b)}
		if i, ok := at[k]; ok {
			edgeGroups[i] = append(edgeGroups[i], int32(e))
			continue
		}
		at[k] = len(edges)
		edges = append(edges, [2]int32{a, b})
		edgeGroups = append(edgeGroups, []int32{int32(e)})
	}
	var offsets, corners []int32
	var faceKeep []int32
	var cornerGroups [][]int32
	seen := map[string]bool{}
	for f := range m.Faces() {
		s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
		var runs [][]int32
		for c := s; c < e; c++ {
			if last := len(runs) - 1; last >= 0 && index[m.CornerVerts[runs[last][0]]] == index[m.CornerVerts[c]] {
				runs[last] = append(runs[last], c)
				continue
			}
			runs = append(runs, []int32{c})
		}
		if last := len(runs) - 1; last > 0 && index[m.CornerVerts[runs[last][0]]] == index[m.CornerVerts[runs[0][0]]] {
			runs[0] = append(runs[last], runs[0]...)
			runs = runs[:last]
		}
		if len(runs) < 3 {
			continue
		}
		vs := make([]int32, len(runs))
		for i, r := range runs {
			vs[i] = index[m.CornerVerts[r[0]]]
		}
		key := slices.Clone(vs)
		slices.Sort(key)
		if k := fmt.Sprint(key); seen[k] {
			continue
		} else {
			seen[k] = true
		}
		offsets = append(offsets, int32(len(corners)))
		corners = append(corners, vs...)
		cornerGroups = append(cornerGroups, runs...)
		faceKeep = append(faceKeep, int32(f))
	}
	offsets = append(offsets, int32(len(corners)))
	cornerEdges := make([]int32, len(corners))
	for f := 0; f+1 < len(offsets); f++ {
		s, e := offsets[f], offsets[f+1]
		for c := s; c < e; c++ {
			n := c + 1
			if n == e {
				n = s
			}
			a, b := corners[c], corners[n]
			cornerEdges[c] = int32(at[[2]int32{min(a, b), max(a, b)}])
		}
	}
	out := remeshed(m, edges, offsets, corners, cornerEdges)
	faceGroups := make([][]int32, len(faceKeep))
	for i, f := range faceKeep {
		faceGroups[i] = []int32{f}
	}
	byDomain := map[gn.Domain][][]int32{gn.Point: groups, gn.Edge: edgeGroups, gn.Face: faceGroups, gn.Corner: cornerGroups}
	for _, a := range m.List {
		g, ok := byDomain[a.Domain]
		if !ok {
			out.Set(a)
			continue
		}
		out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: gn.MixGroups(a.Data, g, false)})
	}
	return out
}
