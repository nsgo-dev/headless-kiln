package authormeshislands

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// booleanNormals returns the unit normal of every face of m and the normal of every corner, face by face: with opts.RecalcNormals the area-weighted mean over the faces around the vertex that are reached across edges neither sharp nor bent by more than opts.HardAngleDeg, and otherwise the face's.
func booleanNormals(m *cadcore.PolyMesh, opts MeshBooleanOptions) (faces, corners []cadcore.Vec3) {
	area := make([]cadcore.Vec3, len(m.Faces))
	faces = make([]cadcore.Vec3, len(m.Faces))
	first := make([]int32, len(m.Faces)+1) // where each face's corners start
	for fi := range m.Faces {
		first[fi+1] = first[fi] + int32(len(m.Faces[fi].Verts))
	}
	corners = make([]cadcore.Vec3, first[len(m.Faces)])
	inRanges(len(m.Faces), func(start, end int) {
		for fi := start; fi < end; fi++ {
			fn := polyFaceNormalArea(m, m.Faces[fi].Verts)
			area[fi] = fn
			un := fn.Norm()
			if un.LenSq() == 0 {
				un = cadcore.Vec3{Y: 1}
			}
			faces[fi] = un
			if !opts.RecalcNormals {
				for c := first[fi]; c < first[fi+1]; c++ {
					corners[c] = un
				}
			}
		}
	})
	if !opts.RecalcNormals {
		return faces, corners
	}

	// around lists the faces at each vertex in order, those of vertex v from start[v] on.
	start := make([]int32, len(m.Verts)+1)
	for _, f := range m.Faces {
		for _, v := range f.Verts {
			start[v+1]++
		}
	}
	for v := range m.Verts {
		start[v+1] += start[v]
	}
	around := make([]int32, len(corners))
	fill := slices.Clone(start[:len(m.Verts)])
	for fi, f := range m.Faces {
		for _, v := range f.Verts {
			around[fill[v]] = int32(fi)
			fill[v]++
		}
	}

	cosThresh := math.Cos(opts.HardAngleDeg * math.Pi / 180.0)
	inRanges(len(m.Verts), func(from, to int) {
		// spoke is an edge at the vertex: the vertex it leads to and one of the faces along it, by its place in at.
		type spoke struct{ to, face int32 }
		var spokes []spoke
		var at []int32
		var visited []bool
		var group []int32
		for v := from; v < to; v++ {
			at, spokes = at[:0], spokes[:0]
			for _, fi := range around[start[v]:start[v+1]] {
				if len(at) > 0 && at[len(at)-1] == fi {
					continue
				}
				fv := m.Faces[fi].Verts
				for i, w := range fv {
					if w == v {
						k := int32(len(at))
						spokes = append(spokes, spoke{int32(fv[(i+len(fv)-1)%len(fv)]), k}, spoke{int32(fv[(i+1)%len(fv)]), k})
					}
				}
				at = append(at, fi)
			}
			// In order, the faces along an edge are found at once where there are many.
			sorted := len(spokes) > 32
			if sorted {
				slices.SortStableFunc(spokes, func(a, b spoke) int { return cmp.Compare(a.to, b.to) })
			}
			visited = append(visited[:0], make([]bool, len(at))...)
			for k := range at {
				if visited[k] {
					continue
				}
				visited[k] = true
				group = append(group[:0], int32(k))
				for q := 0; q < len(group); q++ {
					cf := at[group[q]]
					fv := m.Faces[cf].Verts
					for i, w := range fv {
						if w != v {
							continue
						}
						for _, nb := range [2]int{fv[(i+len(fv)-1)%len(fv)], fv[(i+1)%len(fv)]} {
							if len(m.SharpEdges) > 0 && m.IsEdgeSharp(v, nb) {
								continue
							}
							along := spokes
							if sorted {
								i, _ := slices.BinarySearchFunc(spokes, int32(nb), func(s spoke, to int32) int { return cmp.Compare(s.to, to) })
								along = spokes[i:]
							}
							for _, s := range along {
								if s.to != int32(nb) {
									if sorted {
										break
									}
									continue
								}
								if visited[s.face] || faces[cf].Dot(faces[at[s.face]]) < cosThresh {
									continue
								}
								visited[s.face] = true
								group = append(group, s.face)
							}
						}
					}
				}
				var sum cadcore.Vec3
				for _, g := range group {
					sum = sum.Add(area[at[g]])
				}
				avg := sum.Norm()
				if avg.LenSq() == 0 {
					avg = faces[at[k]]
				}
				for _, g := range group {
					fi := at[g]
					for i, w := range m.Faces[fi].Verts {
						if w == v {
							corners[first[fi]+int32(i)] = avg
						}
					}
				}
			}
		}
	})
	return faces, corners
}

// inRanges calls fn for consecutive ranges that make up [0, n), several at once when there are enough of them to be worth it.
func inRanges(n int, fn func(start, end int)) {
	workers := min(runtime.GOMAXPROCS(0), n>>12)
	if workers <= 1 {
		fn(0, n)
		return
	}
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() { fn(i*n/workers, (i+1)*n/workers) })
	}
	wg.Wait()
}
