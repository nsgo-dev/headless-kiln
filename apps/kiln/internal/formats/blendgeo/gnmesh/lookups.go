package gnmesh

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The topology lookups. Corners of Vertex, Face and Edge and Edges of Vertex list the corners or edges of an element in index order, sort them stably by their weights, lowest first, and give the one at the sort index, wrapped to the list's length, and the list's length; an element index out of range, or an empty list, gives 0. The weights are evaluated on the corners or edges, everything else on the context's domain.

// sortedLookup sets outputs index and total of a node of the Corners of and Edges of kind: the items of domain target that lists gives each element of the element index input key.
func sortedLookup(x *gn.Exec, key string, target gn.Domain, lists func(t *topo) [][]int32, index, total string) error {
	keys, err := x.Field(key, gn.TInt)
	if err != nil {
		return err
	}
	weights, err := x.Field("Weights", gn.TFloat)
	if err != nil {
		return err
	}
	sorts, err := x.Field("Sort Index", gn.TInt)
	if err != nil {
		return err
	}
	field := func(count bool) *gn.Field {
		return gn.FromInput(gn.TInt, meshInput{t: gn.TInt, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
			ks, err := c.Eval(keys)
			if err != nil {
				return nil, err
			}
			ss, err := c.Eval(sorts)
			if err != nil {
				return nil, err
			}
			var ws *gn.Array
			if !weights.IsSingle() {
				if ws, err = c.On(target).Eval(weights); err != nil {
					return nil, err
				}
			}
			ls := lists(t)
			sorted := map[int32][]int32{}
			out := gn.NewArray(gn.TInt, c.N)
			for i := range c.N {
				k := ks.Int(i)
				if k < 0 || int(k) >= len(ls) {
					continue
				}
				l := ls[k]
				if count {
					out.I[i] = int32(len(l))
					continue
				}
				if len(l) == 0 {
					continue
				}
				if ws != nil {
					s, ok := sorted[k]
					if !ok {
						s = slices.Clone(l)
						slices.SortStableFunc(s, func(a, b int32) int {
							wa, wb := ws.Float(int(a)), ws.Float(int(b))
							switch {
							case wa < wb:
								return -1
							case wa > wb:
								return 1
							}
							return 0
						})
						sorted[k] = s
					}
					l = s
				}
				out.I[i] = l[wrap(ss.Int(i), int32(len(l)))]
			}
			return out, nil
		}})
	}
	x.SetField(index, field(false))
	x.SetField(total, field(true))
	return nil
}

func cornersOfVertex(x *gn.Exec) error {
	return sortedLookup(x, "Vertex Index", gn.Corner, func(t *topo) [][]int32 { return t.vertCorners }, "Corner Index", "Total")
}

func cornersOfEdge(x *gn.Exec) error {
	return sortedLookup(x, "Edge Index", gn.Corner, func(t *topo) [][]int32 { return t.edgeCorners }, "Corner Index", "Total")
}

func edgesOfVertex(x *gn.Exec) error {
	return sortedLookup(x, "Vertex Index", gn.Edge, func(t *topo) [][]int32 { return t.vertEdges }, "Edge Index", "Total")
}

func cornersOfFace(x *gn.Exec) error {
	return sortedLookup(x, "Face Index", gn.Corner, func(t *topo) [][]int32 {
		out := make([][]int32, t.m.Faces())
		for f := range out {
			s, n := t.faceCorners(int32(f))
			out[f] = make([]int32, n)
			for k := range n {
				out[f][k] = s + k
			}
		}
		return out
	}, "Corner Index", "Total")
}

// cornerLookup sets output out to what fn gives each corner of the Corner Index input, and the other inputs keys; a corner index out of range gives 0.
func cornerLookup(x *gn.Exec, out string, keys []string, fn func(t *topo, c int32, in []*gn.Array, i int) int32) error {
	fs := make([]*gn.Field, len(keys)+1)
	var err error
	if fs[0], err = x.Field("Corner Index", gn.TInt); err != nil {
		return err
	}
	for k, key := range keys {
		if fs[k+1], err = x.Field(key, gn.TInt); err != nil {
			return err
		}
	}
	x.SetField(out, gn.FromInput(gn.TInt, meshInput{t: gn.TInt, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		in := make([]*gn.Array, len(fs))
		for k, f := range fs {
			var err error
			if in[k], err = c.Eval(f); err != nil {
				return nil, err
			}
		}
		a := gn.NewArray(gn.TInt, c.N)
		for i := range c.N {
			if cn := in[0].Int(i); cn >= 0 && int(cn) < len(t.cornerFace) {
				a.I[i] = fn(t, cn, in[1:], i)
			}
		}
		return a, nil
	}}))
	return nil
}

// offsetCorner is the corner offset places after corner c around its face.
func offsetCorner(t *topo, c, offset int32) int32 {
	s, n := t.faceCorners(t.cornerFace[c])
	return s + wrap(c-s+offset, n)
}

func edgesOfCorner(x *gn.Exec) error {
	if err := cornerLookup(x, "Next Edge Index", nil, func(t *topo, c int32, _ []*gn.Array, _ int) int32 { return t.cornerEdges[c] }); err != nil {
		return err
	}
	return cornerLookup(x, "Previous Edge Index", nil, func(t *topo, c int32, _ []*gn.Array, _ int) int32 { return t.cornerEdges[offsetCorner(t, c, -1)] })
}

func faceOfCorner(x *gn.Exec) error {
	if err := cornerLookup(x, "Face Index", nil, func(t *topo, c int32, _ []*gn.Array, _ int) int32 { return t.cornerFace[c] }); err != nil {
		return err
	}
	return cornerLookup(x, "Index in Face", nil, func(t *topo, c int32, _ []*gn.Array, _ int) int32 { return c - t.m.FaceOffsets[t.cornerFace[c]] })
}

func vertexOfCorner(x *gn.Exec) error {
	return cornerLookup(x, "Vertex Index", nil, func(t *topo, c int32, _ []*gn.Array, _ int) int32 { return t.m.CornerVerts[c] })
}

func offsetCornerInFace(x *gn.Exec) error {
	return cornerLookup(x, "Corner Index", []string{"Offset"}, func(t *topo, c int32, in []*gn.Array, i int) int32 { return offsetCorner(t, c, in[0].Int(i)) })
}
