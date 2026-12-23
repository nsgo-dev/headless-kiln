package gnmesh

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// clusterByDistance gives each selected element the index of the element it is clustered with: in index order, each selected element not yet in a cluster starts one and takes in every later such element of its group that lies within its Distance of it, measured from it rather than from what the cluster has taken in, so clusters do not chain. Unselected elements are their own clusters.
func clusterByDistance(x *gn.Exec) error {
	fs, err := fields(x, []string{"Selection", "Group ID", "Position", "Distance"}, []gn.Type{gn.TBool, gn.TInt, gn.TVector, gn.TFloat})
	if err != nil {
		return err
	}
	x.SetField("Cluster ID", gn.FromInput(gn.TInt, input{t: gn.TInt, fn: func(c *gn.Context) (*gn.Array, error) {
		vs := make([]*gn.Array, len(fs))
		for k, f := range fs {
			a, err := c.EvalFull(f)
			if err != nil {
				return nil, err
			}
			vs[k] = a
		}
		on := make([]bool, c.N)
		group := make([]int32, c.N)
		limit := make([]float64, c.N)
		for i := range c.N {
			on[i], group[i], limit[i] = vs[0].Bool(i), vs[1].Int(i), float64(vs[3].Float(i))
		}
		out := nearClusters(points64(vs[2]), on, group, limit)
		return ints(out), nil
	}}))
	return nil
}

// clusterByConnected joins the clusters at the two ends of each selected edge, in edge order, when their centroids lie within the edge's Distance of each other; a cluster's ID is the vertex at the root of a union by rank whose ties go to the edge's first vertex. Vertices start as clusters of their own.
func clusterByConnected(x *gn.Exec) error {
	fs, err := fields(x, []string{"Selection", "Position", "Distance"}, []gn.Type{gn.TBool, gn.TVector, gn.TFloat})
	if err != nil {
		return err
	}
	x.SetField("Cluster ID", gn.FromInput(gn.TInt, meshInput{t: gn.TInt, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		ec := gn.NewContext(t.m, gn.Edge)
		sel, err := ec.EvalFull(fs[0])
		if err != nil {
			return nil, err
		}
		limit, err := ec.EvalFull(fs[2])
		if err != nil {
			return nil, err
		}
		pos, err := gn.NewContext(t.m, gn.Point).EvalFull(fs[1])
		if err != nil {
			return nil, err
		}
		on := make([]bool, len(t.m.Edges))
		lim := make([]float64, len(t.m.Edges))
		for e := range on {
			on[e], lim[e] = sel.Bool(e), float64(limit.Float(e))
		}
		out := connectedClusters(t.m.Edges, points64(pos), on, lim)
		if c.Domain == gn.Point {
			return ints(out), nil
		}
		return t.m.Adapt(ints(out), gn.Point, c.Domain)
	}}))
	return nil
}

// connectedClusters joins the clusters at the two ends of each edge that is on, in edge order, when their centroids lie within the edge's limit of each other, giving each point the point at the root of a union by rank whose ties go to the edge's first point. Points start as clusters of their own.
func connectedClusters(edges [][2]int32, ps [][3]float64, on []bool, limit []float64) []int32 {
	n := len(ps)
	parent, rank, count := make([]int32, n), make([]int, n), make([]float64, n)
	sum := make([][3]float64, n)
	for i := range n {
		parent[i], count[i] = int32(i), 1
		sum[i] = ps[i]
	}
	root := func(i int32) int32 {
		for parent[i] != i {
			i = parent[i]
		}
		return i
	}
	for e, ev := range edges {
		if !on[e] {
			continue
		}
		a, b := root(ev[0]), root(ev[1])
		if a == b {
			continue
		}
		var ca, cb [3]float64
		for k := range 3 {
			ca[k], cb[k] = sum[a][k]/count[a], sum[b][k]/count[b]
		}
		if dist(ca, cb) > limit[e] {
			continue
		}
		if rank[b] > rank[a] {
			a, b = b, a
		} else if rank[a] == rank[b] {
			rank[a]++
		}
		parent[b] = a
		count[a] += count[b]
		for k := range 3 {
			sum[a][k] += sum[b][k]
		}
	}
	out := make([]int32, n)
	for i := range out {
		out[i] = root(int32(i))
	}
	return out
}

// nearClusters gives each point the first point of its cluster: in index order, each selected point not yet in a cluster starts one and takes in every later such point of its group within its limit of it, measured from it rather than from what the cluster has taken in. Unselected points are clusters of their own.
func nearClusters(ps [][3]float64, on []bool, group []int32, limit []float64) []int32 {
	n := len(ps)
	out := make([]int32, n)
	for i := range out {
		out[i] = -1
	}
	// Candidates are found among the points sorted along x, within the limit of the seed there.
	byX := make([]int32, n)
	for i := range byX {
		byX[i] = int32(i)
	}
	slices.SortStableFunc(byX, func(a, b int32) int { return cmp.Compare(ps[a][0], ps[b][0]) })
	for i := range n {
		if out[i] >= 0 {
			continue
		}
		out[i] = int32(i)
		if !on[i] {
			continue
		}
		d := limit[i]
		lo, _ := slices.BinarySearchFunc(byX, ps[i][0]-d, func(e int32, x float64) int { return cmp.Compare(ps[e][0], x) })
		for _, j := range byX[lo:] {
			if ps[j][0] > ps[i][0]+d {
				break
			}
			if int(j) > i && out[j] < 0 && on[j] && group[j] == group[i] && dist(ps[i], ps[j]) <= d {
				out[j] = int32(i)
			}
		}
	}
	return out
}

func dist(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}
