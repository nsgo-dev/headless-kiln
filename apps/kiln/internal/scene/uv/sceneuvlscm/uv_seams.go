package sceneuvlscm

import (
	"bufio"
	"bytes"
	"cmp"
	"container/heap"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// UVSeamGroupThreshold is the vertex group weight from which a vertex belongs to a vgroup seam source.
const UVSeamGroupThreshold = 0.5

// UVSeamSpec is a parsed -seams list: at most one angle mode beside any explicit seam sources.
type UVSeamSpec struct {
	// Mode is auto, sharp or symmetry, or empty when the list names only explicit sources, which then cut alone.
	Mode scenecore.UVSeamMode
	// Material cuts where triangles of different materials meet, unwrapping the parts of one object as one surface.
	Material bool
	// VGroups cuts around each named vertex group.
	VGroups []string
	// Edges cuts the edges each listed file names.
	Edges []UVSeamEdgeList
	// Keep cuts where the input already splits vertices with differing UVs.
	Keep bool
}

// Explicit reports whether s names any source beyond its angle mode.
func (s UVSeamSpec) Explicit() bool {
	return s.Material || s.Keep || len(s.VGroups) > 0 || len(s.Edges) > 0
}

// UVSeamEdgeList is the edges of one edges:<file> source.
type UVSeamEdgeList struct {
	File  string
	Edges []UVSeamEdge
}

// UVSeamEdge is one entry of an edges file: two vertex indices of a part, or two world-space positions in metres.
type UVSeamEdge struct {
	ByPos bool
	Index [2]int
	Pos   [2][3]float64
}

// ParseUVSeams parses a comma-separated -seams list of auto, sharp, symmetry, material, vgroup:<name>, edges:<file> and keep, reading each edges file with read. An empty list is auto.
func ParseUVSeams(list string, read func(string) ([]byte, error)) (UVSeamSpec, error) {
	var spec UVSeamSpec
	list = strings.TrimSpace(list)
	if list == "" {
		spec.Mode = UVSeamAuto
		return spec, nil
	}
	for tok := range strings.SplitSeq(list, ",") {
		tok = strings.TrimSpace(tok)
		key, arg, hasArg := strings.Cut(tok, ":")
		key = strings.ToLower(key)
		switch {
		case !hasArg && (key == string(UVSeamAuto) || key == string(UVSeamSharp) || key == string(UVSeamSymmetry)):
			if spec.Mode != "" && spec.Mode != scenecore.UVSeamMode(key) {
				return UVSeamSpec{}, fmt.Errorf("seams: %s and %s are both angle modes; list one", spec.Mode, key)
			}
			spec.Mode = scenecore.UVSeamMode(key)
		case !hasArg && key == "material":
			spec.Material = true
		case !hasArg && key == "keep":
			spec.Keep = true
		case hasArg && key == "vgroup":
			arg = strings.TrimSpace(arg)
			if arg == "" {
				return UVSeamSpec{}, errors.New("seams: vgroup needs a name: vgroup:<joint>, vgroup:joint:<name>, vgroup:color:r|g|b|a or vgroup:_ATTR")
			}
			if !slices.Contains(spec.VGroups, arg) {
				spec.VGroups = append(spec.VGroups, arg)
			}
		case hasArg && key == "edges":
			arg = strings.TrimSpace(arg)
			if arg == "" {
				return UVSeamSpec{}, errors.New("seams: edges needs a file: edges:<file>")
			}
			if read == nil {
				return UVSeamSpec{}, fmt.Errorf("seams: cannot read edges file %s", arg)
			}
			data, err := read(arg)
			if err != nil {
				return UVSeamSpec{}, fmt.Errorf("seams: edges file: %w", err)
			}
			edges, err := ParseUVSeamEdges(data)
			if err != nil {
				return UVSeamSpec{}, fmt.Errorf("seams: edges file %s: %w", arg, err)
			}
			spec.Edges = append(spec.Edges, UVSeamEdgeList{File: arg, Edges: edges})
		default:
			return UVSeamSpec{}, fmt.Errorf("unknown UV seam source %q (want auto, sharp, symmetry, material, vgroup:<name>, edges:<file> or keep)", tok)
		}
	}
	return spec, nil
}

// ParseUVSeamEdges reads an edges file: JSON, an array of edges or an object with an "edges" array, each edge two vertex indices [i, j] or two positions [[x, y, z], [x, y, z]]; or text, one edge per line as "i j" or "x1 y1 z1 x2 y2 z2" separated by spaces or commas, with # starting a comment.
func ParseUVSeamEdges(data []byte) ([]UVSeamEdge, error) {
	trimmed := bytes.TrimSpace(data)
	var edges []UVSeamEdge
	if len(trimmed) > 0 && (trimmed[0] == '[' || trimmed[0] == '{') {
		var raw []json.RawMessage
		if trimmed[0] == '{' {
			var doc struct {
				Edges []json.RawMessage `json:"edges"`
			}
			if err := json.Unmarshal(trimmed, &doc); err != nil {
				return nil, err
			}
			raw = doc.Edges
		} else if err := json.Unmarshal(trimmed, &raw); err != nil {
			return nil, err
		}
		for i, r := range raw {
			e, err := parseJSONSeamEdge(r)
			if err != nil {
				return nil, fmt.Errorf("edge %d: %w", i+1, err)
			}
			edges = append(edges, e)
		}
	} else {
		sc := bufio.NewScanner(bytes.NewReader(trimmed))
		line := 0
		for sc.Scan() {
			line++
			text, _, _ := strings.Cut(sc.Text(), "#")
			fields := strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' || r == ',' })
			if len(fields) == 0 {
				continue
			}
			e, err := parseTextSeamEdge(fields)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", line, err)
			}
			edges = append(edges, e)
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	if len(edges) == 0 {
		return nil, errors.New("no edges")
	}
	return edges, nil
}

func parseJSONSeamEdge(r json.RawMessage) (UVSeamEdge, error) {
	var ends []json.RawMessage
	if err := json.Unmarshal(r, &ends); err != nil || len(ends) != 2 {
		return UVSeamEdge{}, errors.New("want two endpoints")
	}
	var idx [2]int
	var pos [2][3]float64
	nIdx := 0
	for k, end := range ends {
		var f float64
		if json.Unmarshal(end, &f) == nil {
			i, err := seamVertexIndex(f)
			if err != nil {
				return UVSeamEdge{}, err
			}
			idx[k] = i
			nIdx++
			continue
		}
		var p []float64
		if err := json.Unmarshal(end, &p); err != nil || len(p) != 3 {
			return UVSeamEdge{}, errors.New("an endpoint must be a vertex index or an [x, y, z] position")
		}
		for a := range 3 {
			if math.IsNaN(p[a]) || math.IsInf(p[a], 0) {
				return UVSeamEdge{}, errors.New("positions must be finite")
			}
		}
		pos[k] = [3]float64{p[0], p[1], p[2]}
	}
	switch nIdx {
	case 2:
		return UVSeamEdge{Index: idx}, nil
	case 0:
		return UVSeamEdge{ByPos: true, Pos: pos}, nil
	}
	return UVSeamEdge{}, errors.New("both endpoints must be indices or both positions")
}

func parseTextSeamEdge(fields []string) (UVSeamEdge, error) {
	vals := make([]float64, len(fields))
	for i, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return UVSeamEdge{}, fmt.Errorf("%q is not a finite number", f)
		}
		vals[i] = v
	}
	switch len(vals) {
	case 2:
		var e UVSeamEdge
		for k := range 2 {
			i, err := seamVertexIndex(vals[k])
			if err != nil {
				return UVSeamEdge{}, err
			}
			e.Index[k] = i
		}
		return e, nil
	case 6:
		return UVSeamEdge{ByPos: true, Pos: [2][3]float64{{vals[0], vals[1], vals[2]}, {vals[3], vals[4], vals[5]}}}, nil
	}
	return UVSeamEdge{}, fmt.Errorf("want 2 vertex indices or 6 coordinates, got %d numbers", len(vals))
}

func seamVertexIndex(f float64) (int, error) {
	if f < 0 || f != math.Trunc(f) || f > math.MaxInt32 {
		return 0, fmt.Errorf("vertex index %v must be a whole number >= 0", f)
	}
	return int(f), nil
}

// UVSeamInputs is the per-triangle and per-vertex data the explicit sources of a UVSeamSpec read from the mesh they cut.
type UVSeamInputs struct {
	// TriMaterial is each triangle's material, read by material; nil leaves material out.
	TriMaterial []int
	// GroupWeights holds, per entry of UVSeamSpec.VGroups, each source vertex's weight, or nil when the mesh lacks that group.
	GroupWeights [][]float64
	// UVs holds each source vertex's input UV, NaN where it has none, read by keep.
	UVs [][2]float64
	// PartStarts is the first source vertex of each part when the mesh joins several, so the vertex indices of an edges file apply to every part; nil means one part.
	PartStarts []int
}

// MarkUVSeams returns the edges between welded vertices (ids as sceneuvproject.ExtractWeldedMesh(m, world) numbers them) that the explicit sources of spec cut, and, per edges file and entry, whether the entry found its edges on m.
func MarkUVSeams(m render3d.Mesh, world math3d.Mat4, spec UVSeamSpec, in UVSeamInputs) (map[[2]int]bool, [][]bool) {
	found := make([][]bool, len(spec.Edges))
	for i, l := range spec.Edges {
		found[i] = make([]bool, len(l.Edges))
	}
	if !spec.Explicit() {
		return nil, found
	}
	pos, tri, _, _, edges := sceneuvproject.ExtractWeldedMesh(m, world)
	nt := len(tri)
	seams := make(map[[2]int]bool)
	if nt == 0 {
		return seams, found
	}
	indexed := len(m.Indices) >= 3
	srcOf := func(t, k int) int {
		if indexed {
			return int(m.Indices[t*3+k])
		}
		return t*3 + k
	}
	cornerOf := func(t, w int) int {
		for k := range 3 {
			if tri[t][k] == w {
				return srcOf(t, k)
			}
		}
		return -1
	}
	keys := make([][2]int, 0, len(edges))
	for e := range edges {
		keys = append(keys, e)
	}
	slices.SortFunc(keys, func(a, b [2]int) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})

	if spec.Material && len(in.TriMaterial) == nt {
		for _, e := range keys {
			if inc := edges[e]; len(inc) == 2 && in.TriMaterial[inc[0]] != in.TriMaterial[inc[1]] {
				seams[e] = true
			}
		}
	}
	for _, w := range in.GroupWeights {
		if len(w) != len(m.Positions) {
			continue
		}
		inGroup := make([]bool, nt)
		for t := range nt {
			inGroup[t] = true
			for k := range 3 {
				if s := srcOf(t, k); s >= len(w) || w[s] < UVSeamGroupThreshold {
					inGroup[t] = false
				}
			}
		}
		for _, e := range keys {
			if inc := edges[e]; len(inc) == 2 && inGroup[inc[0]] != inGroup[inc[1]] {
				seams[e] = true
			}
		}
	}
	if spec.Keep && len(in.UVs) == len(m.Positions) {
		const eps = 1e-6
		differ := func(a, b int) bool {
			if a < 0 || b < 0 {
				return false
			}
			ua, ub := in.UVs[a], in.UVs[b]
			if math.IsNaN(ua[0]) || math.IsNaN(ub[0]) {
				return false
			}
			return math.Abs(ua[0]-ub[0]) > eps || math.Abs(ua[1]-ub[1]) > eps
		}
		for _, e := range keys {
			inc := edges[e]
			if len(inc) != 2 {
				continue
			}
			t0, t1 := inc[0], inc[1]
			if differ(cornerOf(t0, e[0]), cornerOf(t1, e[0])) || differ(cornerOf(t0, e[1]), cornerOf(t1, e[1])) {
				seams[e] = true
			}
		}
	}
	if len(spec.Edges) > 0 {
		wpos := BuildWeldedPositions(m, pos, tri)
		weldOf := make([]int, len(m.Positions))
		for i := range weldOf {
			weldOf[i] = -1
		}
		for t := range nt {
			for k := range 3 {
				if s := srcOf(t, k); s < len(weldOf) {
					weldOf[s] = tri[t][k]
				}
			}
		}
		g := newSeamGraph(wpos, keys)
		starts := in.PartStarts
		if len(starts) == 0 {
			starts = []int{0}
		}
		tol := seamPosTolerance(wpos)
		for li, l := range spec.Edges {
			for ei, se := range l.Edges {
				var pairs [][2]int
				if se.ByPos {
					a, b := nearestWelded(wpos, se.Pos[0], tol), nearestWelded(wpos, se.Pos[1], tol)
					if a >= 0 && b >= 0 {
						pairs = append(pairs, [2]int{a, b})
					}
				} else {
					for pi, s := range starts {
						end := len(m.Positions)
						if pi+1 < len(starts) {
							end = starts[pi+1]
						}
						i, j := s+se.Index[0], s+se.Index[1]
						if i < end && j < end && weldOf[i] >= 0 && weldOf[j] >= 0 {
							pairs = append(pairs, [2]int{weldOf[i], weldOf[j]})
						}
					}
				}
				for _, p := range pairs {
					path := g.shortestPath(p[0], p[1])
					for k := 0; k+1 < len(path); k++ {
						a, b := path[k], path[k+1]
						seams[[2]int{min(a, b), max(a, b)}] = true
					}
					if len(path) > 1 {
						found[li][ei] = true
					}
				}
			}
		}
	}
	return seams, found
}

// seamPosTolerance is how far an edges file position may lie from the vertex it names: 0.1% of the mesh's diagonal, at least 0.1 mm.
func seamPosTolerance(wpos [][3]float64) float64 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range wpos {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
		}
	}
	return max(scenesculpt.Norm3(scenecore3.Sub3(hi, lo))*1e-3, 1e-4)
}

// nearestWelded is the lowest-numbered welded vertex closest to p within tol, or -1.
func nearestWelded(wpos [][3]float64, p [3]float64, tol float64) int {
	best, bestD := -1, tol*tol
	for i, q := range wpos {
		d := scenecore3.Sub3(q, p)
		if dd := d[0]*d[0] + d[1]*d[1] + d[2]*d[2]; dd <= bestD && (best < 0 || dd < bestD) {
			best, bestD = i, dd
		}
	}
	return best
}

type seamGraph struct {
	wpos [][3]float64
	adj  [][]int
}

func newSeamGraph(wpos [][3]float64, keys [][2]int) *seamGraph {
	g := &seamGraph{wpos: wpos, adj: make([][]int, len(wpos))}
	for _, e := range keys {
		if e[0] == e[1] || e[0] >= len(wpos) || e[1] >= len(wpos) {
			continue
		}
		g.adj[e[0]] = append(g.adj[e[0]], e[1])
		g.adj[e[1]] = append(g.adj[e[1]], e[0])
	}
	return g
}

// shortestPath is the shortest chain of mesh edges from a to b by length, ties going to lower vertex ids, or nil when b cannot be reached.
func (g *seamGraph) shortestPath(a, b int) []int {
	if a == b {
		return nil
	}
	dist := make([]float64, len(g.wpos))
	prev := make([]int, len(g.wpos))
	for i := range dist {
		dist[i], prev[i] = math.Inf(1), -1
	}
	dist[a] = 0
	pq := &seamQueue{{v: a}}
	for pq.Len() > 0 {
		cur := heap.Pop(pq).(seamItem)
		if cur.d > dist[cur.v] {
			continue
		}
		if cur.v == b {
			break
		}
		for _, nb := range g.adj[cur.v] {
			nd := cur.d + scenesculpt.Norm3(scenecore3.Sub3(g.wpos[nb], g.wpos[cur.v]))
			if nd < dist[nb] || (nd == dist[nb] && cur.v < prev[nb]) {
				dist[nb], prev[nb] = nd, cur.v
				heap.Push(pq, seamItem{v: nb, d: nd})
			}
		}
	}
	if prev[b] < 0 {
		return nil
	}
	var path []int
	for v := b; v >= 0; v = prev[v] {
		path = append(path, v)
		if v == a {
			break
		}
	}
	slices.Reverse(path)
	return path
}

type seamItem struct {
	v int
	d float64
}

type seamQueue []seamItem

func (q seamQueue) Len() int { return len(q) }
func (q seamQueue) Less(i, j int) bool {
	if q[i].d != q[j].d {
		return q[i].d < q[j].d
	}
	return q[i].v < q[j].v
}
func (q seamQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *seamQueue) Push(x any)   { *q = append(*q, x.(seamItem)) }
func (q *seamQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}
