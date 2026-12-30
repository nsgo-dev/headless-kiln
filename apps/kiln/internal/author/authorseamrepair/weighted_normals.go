package authorseamrepair

import (
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// ComputeWeightedNormals computes Blender-style face-weighted vertex normals with sharp-edge splitting above hardAngleDeg, taking vertices at one place as one.
func ComputeWeightedNormals(sm *authormeshchair.SeamMesh, hardAngleDeg float64, mode authormeshchair.SeamWeightMode, power float64) (hardEdgesSplit int) {
	if len(sm.Tris) == 0 {
		return 0
	}
	return ComputeWeightedNormalsAt(sm, authormeshchair.BuildPositionIDs(sm.Positions), hardAngleDeg, mode, power)
}

// ComputeWeightedNormalsAt is ComputeWeightedNormals for a caller that knows the place of every vertex, posID. The faces around each place are grouped by the edges there that do not split them, and each group gets the normal its faces' weights give; a vertex in several groups is cloned for all but the first. Splitting keeps posID's meaning for the vertices it had.
func ComputeWeightedNormalsAt(sm *authormeshchair.SeamMesh, posID []uint32, hardAngleDeg float64, mode authormeshchair.SeamWeightMode, power float64) (hardEdgesSplit int) {
	nt := len(sm.Tris)
	if nt == 0 {
		return 0
	}
	places := 0
	for _, p := range posID {
		places = max(places, int(p)+1)
	}
	// corners lists the corners at each place, triangle by triangle.
	first := make([]int32, places+1)
	for _, t := range sm.Tris {
		for _, v := range t {
			first[posID[v]+1]++
		}
	}
	for i := range places {
		first[i+1] += first[i]
	}
	corners := make([]int32, 3*nt)
	fill := slices.Clone(first[:places])
	for ti, t := range sm.Tris {
		for k, v := range t {
			p := posID[v]
			corners[fill[p]] = int32(3*ti + k)
			fill[p]++
		}
	}

	g := &normalGroups{
		sm: sm, posID: posID, mode: mode, power: power,
		// The cosine's tolerance keeps an edge at exactly the threshold smooth.
		cos:    math.Cos(hardAngleDeg*math.Pi/180.0) - 1e-6,
		group:  make([]int32, 3*nt),
		normal: make([]math3d.Vec3, 3*nt),
	}
	workers := min(runtime.GOMAXPROCS(0), places/1024+1)
	hard := make([]int, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			s := &normalScratch{}
			for p := places * w / workers; p < places*(w+1)/workers; p++ {
				hard[w] += g.place(uint32(p), corners[first[p]:first[p+1]], s)
			}
		})
	}
	wg.Wait()
	for _, n := range hard {
		hardEdgesSplit += n
	}

	if len(sm.Normals) != len(sm.Positions) {
		sm.Normals = make([]math3d.Vec3, len(sm.Positions))
		for i := range sm.Normals {
			sm.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
	// Split any original vertex several smoothing groups meet at.
	held := make([]int32, len(sm.Positions))
	splits := map[[2]int32]uint32{}
	for ti := range sm.Tris {
		for k := range 3 {
			v, gid, n := sm.Tris[ti][k], g.group[3*ti+k], g.normal[3*ti+k]
			switch {
			case gid == 0 || held[v] == gid:
			case held[v] == 0:
				held[v] = gid
				sm.Normals[v] = n
			default:
				key := [2]int32{int32(v), gid}
				nv, ok := splits[key]
				if !ok {
					nv = sm.CloneVertex(v)
					sm.Normals[nv] = n
					splits[key] = nv
				}
				sm.Tris[ti][k] = nv
			}
		}
	}
	return hardEdgesSplit
}

// normalGroups gives every triangle corner its smoothing group, 0 for none, and that group's normal.
type normalGroups struct {
	sm     *authormeshchair.SeamMesh
	posID  []uint32
	mode   authormeshchair.SeamWeightMode
	power  float64
	cos    float64
	group  []int32
	normal []math3d.Vec3
}

// normalFace is one triangle around a place: its corner there, its normal and weight, and the places its edges there lead to with the triangle's side of each, in the order of its edges.
type normalFace struct {
	tri    int32
	corner int32
	n      [3]float64
	w      float64
	ends   [3]uint32
	edges  int
	seen   bool
}

// normalSide is a triangle's side of the edge from a place to another.
type normalSide struct {
	end  uint32
	face int32
}

type normalScratch struct {
	faces       []normalFace
	sides       []normalSide
	queue, held []int32
}

// place groups the corners at place p, in ascending order, and returns how many hard edges it leads to a later place.
func (g *normalGroups) place(p uint32, corners []int32, s *normalScratch) (hard int) {
	s.faces, s.sides = s.faces[:0], s.sides[:0]
	for _, c := range corners {
		ti := c / 3
		// A triangle with two corners here counts once, at the first.
		if n := len(s.faces); n > 0 && s.faces[n-1].tri == ti {
			continue
		}
		t := g.sm.Tris[ti]
		a, b, d := g.sm.Positions[t[0]], g.sm.Positions[t[1]], g.sm.Positions[t[2]]
		f := normalFace{tri: ti, corner: c % 3}
		var area float64
		f.n, area = authormeshchair.TriNormal64(a, b, d)
		switch g.mode {
		case authormeshchair.SeamWeightArea:
			f.w = area
		case authormeshchair.SeamWeightAngle:
			f.w = authormeshchair.TriCornerAngles64(a, b, d)[f.corner]
		case authormeshchair.SeamWeightCombined:
			f.w = area * authormeshchair.TriCornerAngles64(a, b, d)[f.corner]
		}
		if f.w <= 0 || math.IsNaN(f.w) || math.IsInf(f.w, 0) {
			f.w = 1e-12
		}
		if g.power != 1.0 {
			f.w = math.Pow(f.w, g.power)
		}
		for k := range 3 {
			pa, pb := g.posID[t[k]], g.posID[t[(k+1)%3]]
			if pa == pb || pa != p && pb != p {
				continue
			}
			end := pa ^ pb ^ p
			f.ends[f.edges] = end
			f.edges++
			s.sides = append(s.sides, normalSide{end, int32(len(s.faces))})
		}
		s.faces = append(s.faces, f)
	}
	if len(s.sides) > 64 {
		slices.SortStableFunc(s.sides, func(a, b normalSide) int { return int(int64(a.end) - int64(b.end)) })
	} else {
		// Insertion sort keeps equal ends in order and beats the general sort on the handful of sides most places have.
		for i := 1; i < len(s.sides); i++ {
			x, j := s.sides[i], i
			for ; j > 0 && s.sides[j-1].end > x.end; j-- {
				s.sides[j] = s.sides[j-1]
			}
			s.sides[j] = x
		}
	}
	// smooth keeps the edges two faces meet at within the angle.
	smooth := s.sides[:0]
	for i := 0; i < len(s.sides); {
		j := i + 1
		for j < len(s.sides) && s.sides[j].end == s.sides[i].end {
			j++
		}
		if j == i+2 {
			a, b := s.sides[i], s.sides[i+1]
			if authormeshchair.Dot64(s.faces[a.face].n, s.faces[b.face].n) < g.cos {
				if p < a.end {
					hard++
				}
			} else {
				smooth = append(smooth, a, b)
			}
		}
		i = j
	}
	for seed := range s.faces {
		if s.faces[seed].seen {
			continue
		}
		s.faces[seed].seen = true
		s.queue = append(s.queue[:0], int32(seed))
		var acc [3]float64
		for at := 0; at < len(s.queue); at++ {
			f := &s.faces[s.queue[at]]
			acc[0] += f.w * f.n[0]
			acc[1] += f.w * f.n[1]
			acc[2] += f.w * f.n[2]
			for _, end := range f.ends[:f.edges] {
				i, ok := slices.BinarySearchFunc(smooth, end, func(x normalSide, e uint32) int { return int(int64(x.end) - int64(e)) })
				if !ok {
					continue
				}
				for _, x := range smooth[i : i+2] {
					if o := &s.faces[x.face]; !o.seen {
						o.seen = true
						s.queue = append(s.queue, x.face)
					}
				}
			}
		}
		var n math3d.Vec3
		if l := math.Sqrt(acc[0]*acc[0] + acc[1]*acc[1] + acc[2]*acc[2]); l > 1e-12 {
			n = math3d.Vec3{X: float32(acc[0] / l), Y: float32(acc[1] / l), Z: float32(acc[2] / l)}
		} else {
			fn := s.faces[seed].n
			n = math3d.Vec3{X: float32(fn[0]), Y: float32(fn[1]), Z: float32(fn[2])}
			if n.X*n.X+n.Y*n.Y+n.Z*n.Z < 1e-12 {
				n = math3d.Vec3{Y: 1}
			}
		}
		gid := 3*s.faces[seed].tri + s.faces[seed].corner + 1
		for _, i := range s.queue {
			c := 3*s.faces[i].tri + s.faces[i].corner
			g.group[c], g.normal[c] = gid, n
		}
	}
	return hard
}
