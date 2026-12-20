package dismember

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// weldStep is the grid positions are welded on, in model units: vertices split for UV or material seams sit on one point, so the surface's loops run across them.
const weldStep = 1e-5

// smoothPasses is how many times at most a triangle with two neighbours in another region joins it, which files the sawtooth a boundary along whole triangles leaves down to a smoother loop.
const smoothPasses = 4

// clearWeight is the mean weight a piece's triangles must carry on its joints for its boundary to count as clear.
const clearWeight = 0.75

// source is one skinned drawable being cut.
type source struct {
	d *scenemodel.Drawable
	// tris are the drawable's triangles over all its parts, and partTris the indices into tris of each part's, in its triangle order.
	tris     []tri
	partTris [][]int
	// edges maps each welded edge to the triangles that use it.
	edges map[[2]int32][]int32
	weld  []math3d.Vec3
	caps  []capMesh
}

type tri struct {
	part  int
	v     [3]int
	w     [3]int32
	label int
	conf  float32
}

// vref is one vertex of a source's part.
type vref struct{ part, v int }

// infl is a vertex's joint influences.
type infl struct {
	j [4]uint16
	w math3d.Vec4
}

type capMesh struct {
	cut   int
	outer bool
	mesh  render3d.Mesh
	skin  *scenemodel.PartSkin
}

// cutStats gathers what one cut's seams found.
type cutStats struct {
	tris, loops, capTris int
	confSum              float64
	nonManifold, open    int
	folded, degenerate   int
	normal               math3d.Vec3
	normalW              float32
}

func (st cutStats) diagnostics(joint, file string) []diag.Diagnostic {
	var out []diag.Diagnostic
	add := func(sev, code, msg, fix string) {
		out = append(out, diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageMesh, File: file, Object: joint, Message: msg, Fix: fix})
	}
	switch {
	case st.tris == 0:
		add(diag.Error, diag.CodeDismemberWeakBoundary, fmt.Sprintf("no triangle weighs most on %s or the joints under it, so the cut has no piece", joint), "cut at a joint the skin is weighted to, or reweight the limb with kiln rig or kiln vweight")
	case st.confSum/float64(st.tris) < clearWeight:
		add(diag.Warning, diag.CodeDismemberWeakBoundary, fmt.Sprintf("the piece cut at %s weighs only %.2f on its joints on average, so its weights blend far past the joint and the cut line is a guess", joint, st.confSum/float64(st.tris)), "cut at a joint with a sharper weight falloff, or tighten the weights around it")
	case st.loops == 0 && st.open == 0:
		add(diag.Warning, diag.CodeDismemberWeakBoundary, fmt.Sprintf("the piece cut at %s touches no other part of the skin, so it has no boundary to cap", joint), "check that the limb is part of the same skinned surface as the body")
	}
	if st.nonManifold > 0 {
		add(diag.Warning, diag.CodeDismemberNonManifold, fmt.Sprintf("the cut at %s crosses %d non-manifold edges or vertices, where more than two faces meet", joint, st.nonManifold), "repair the mesh (kiln mesh -repair) before cutting")
	}
	if st.open > 0 || st.degenerate > 0 {
		add(diag.Warning, diag.CodeDismemberCapOpen, fmt.Sprintf("%d of the boundaries cut at %s do not close into a loop and %d close around no area, so they are left uncapped", st.open+st.degenerate, joint, st.degenerate), "close the holes along the cut (kiln mesh -repair) or cut at another joint")
	}
	if st.folded > 0 {
		add(diag.Warning, diag.CodeDismemberCapOpen, fmt.Sprintf("%d caps at %s fold over themselves, as a loop that winds around the cut does", st.folded, joint), "cut where the limb's cross-section is round, or lower -dome")
	}
	return out
}

func weldKey(p math3d.Vec3) [3]int64 {
	return [3]int64{int64(math.Round(float64(p.X) / weldStep)), int64(math.Round(float64(p.Y) / weldStep)), int64(math.Round(float64(p.Z) / weldStep))}
}

// label gives every triangle of s the region whose joints weigh most on its three corners, then smooths the boundary.
func (s *source) label(g *skinGroup, cs *cutSet) {
	nl := len(cs.names) + 1
	welds := map[[3]int64]int32{}
	s.partTris = make([][]int, len(s.d.Parts))
	for pi := range s.d.Parts {
		p := &s.d.Parts[pi]
		n := len(p.Mesh.Positions)
		wid := make([]int32, n)
		for v, pos := range p.Mesh.Positions {
			k := weldKey(pos)
			id, ok := welds[k]
			if !ok {
				id = int32(len(s.weld))
				welds[k] = id
				s.weld = append(s.weld, pos)
			}
			wid[v] = id
		}
		var vl []float32
		if scenecore2.PartSkinned(s.d, p) && scenecore2.SkinLengthsMatch(p) {
			vl = make([]float32, n*nl)
			for v := range n {
				js, ws := p.Skin.Joints[v], p.Skin.Weights[v]
				for i, w := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
					if j := int(js[i]); w > 0 && j < len(g.jointLabel) {
						vl[v*nl+g.jointLabel[j]] += w
					}
				}
			}
		}
		scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
			t := tri{part: pi, v: [3]int{i0, i1, i2}, w: [3]int32{wid[i0], wid[i1], wid[i2]}, conf: 1}
			if vl != nil {
				best, bw := 0, float32(-1)
				for l := range nl {
					sum := vl[i0*nl+l] + vl[i1*nl+l] + vl[i2*nl+l]
					if sum > bw {
						best, bw = l, sum
					}
				}
				t.label, t.conf = best, bw/3
			}
			s.partTris[pi] = append(s.partTris[pi], len(s.tris))
			s.tris = append(s.tris, t)
		})
	}
	s.edges = map[[2]int32][]int32{}
	for ti, t := range s.tris {
		for e := range 3 {
			a, b := t.w[e], t.w[(e+1)%3]
			if a == b {
				continue
			}
			s.edges[[2]int32{min(a, b), max(a, b)}] = append(s.edges[[2]int32{min(a, b), max(a, b)}], int32(ti))
		}
	}
	for range smoothPasses {
		next := make([]int, len(s.tris))
		changed := false
		for ti, t := range s.tris {
			next[ti] = t.label
			var nbs [3]int
			count := 0
			for e := range 3 {
				a, b := t.w[e], t.w[(e+1)%3]
				ts := s.edges[[2]int32{min(a, b), max(a, b)}]
				if len(ts) != 2 {
					continue
				}
				nb := ts[0]
				if int(nb) == ti {
					nb = ts[1]
				}
				nbs[count] = s.tris[nb].label
				count++
			}
			for i := range count {
				for j := i + 1; j < count; j++ {
					if nbs[i] == nbs[j] && nbs[i] != t.label {
						next[ti] = nbs[i]
						changed = true
					}
				}
			}
		}
		for ti := range s.tris {
			s.tris[ti].label = next[ti]
		}
		if !changed {
			break
		}
	}
}

type seamEdge struct {
	u, v       int32
	piece, out vref
}

// seams finds the boundary loops between regions and caps them, both sides, recording what it found in stats.
func (s *source) seams(cs *cutSet, opts Options, stats *[]cutStats) {
	depth := func(l int) int {
		if l == 0 {
			return 0
		}
		return cs.depth(l - 1)
	}
	for _, t := range s.tris {
		if t.label > 0 {
			(*stats)[t.label-1].tris++
			(*stats)[t.label-1].confSum += float64(t.conf)
		}
	}
	type pair struct{ outer, piece int }
	bySeam := map[pair][]seamEdge{}
	keys := make([][2]int32, 0, len(s.edges))
	for k := range s.edges {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b [2]int32) int {
		if a[0] != b[0] {
			return int(a[0] - b[0])
		}
		return int(a[1] - b[1])
	})
	for _, key := range keys {
		ts := s.edges[key]
		if len(ts) > 2 {
			deep := 0
			for _, ti := range ts {
				if l := s.tris[ti].label; depth(l) > depth(deep) {
					deep = l
				}
			}
			mixed := false
			for _, ti := range ts {
				if s.tris[ti].label != s.tris[ts[0]].label {
					mixed = true
				}
			}
			if mixed && deep > 0 {
				(*stats)[deep-1].nonManifold++
			}
			continue
		}
		if len(ts) != 2 {
			continue
		}
		a, b := s.tris[ts[0]], s.tris[ts[1]]
		if a.label == b.label {
			continue
		}
		pt, ot := a, b
		if depth(b.label) > depth(a.label) || (depth(b.label) == depth(a.label) && b.label > a.label) {
			pt, ot = b, a
		}
		var e seamEdge
		found := false
		for i := range 3 {
			u, v := pt.w[i], pt.w[(i+1)%3]
			if (u == key[0] && v == key[1]) || (u == key[1] && v == key[0]) {
				e = seamEdge{u: u, v: v, piece: vref{pt.part, pt.v[i]}}
				found = true
				break
			}
		}
		if !found {
			continue
		}
		for i := range 3 {
			if ot.w[i] == e.u {
				e.out = vref{ot.part, ot.v[i]}
			}
		}
		pk := pair{ot.label, pt.label}
		bySeam[pk] = append(bySeam[pk], e)
	}
	pairs := make([]pair, 0, len(bySeam))
	for p := range bySeam {
		pairs = append(pairs, p)
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		if a.piece != b.piece {
			return a.piece - b.piece
		}
		return a.outer - b.outer
	})
	for _, pk := range pairs {
		st := &(*stats)[pk.piece-1]
		edges := bySeam[pk]
		next := map[int32]int{}
		for i, e := range edges {
			if _, dup := next[e.u]; dup {
				st.nonManifold++
				continue
			}
			next[e.u] = i
		}
		// Chains that start where no edge ends go first, so an open boundary counts once.
		ends := map[int32]bool{}
		for _, e := range edges {
			ends[e.v] = true
		}
		starts := make([]int, 0, len(edges))
		for i, e := range edges {
			if !ends[e.u] {
				starts = append(starts, i)
			}
		}
		for i := range edges {
			starts = append(starts, i)
		}
		used := make([]bool, len(edges))
		for _, i := range starts {
			if used[i] {
				continue
			}
			var loop []int
			closed := false
			for cur := i; ; {
				if used[cur] {
					closed = cur == i
					break
				}
				used[cur] = true
				loop = append(loop, cur)
				nx, ok := next[edges[cur].v]
				if !ok {
					break
				}
				cur = nx
			}
			if !closed {
				st.open++
				continue
			}
			if len(loop) < 3 {
				st.degenerate++
				continue
			}
			rim := make([]math3d.Vec3, len(loop))
			pieceSkin := make([]infl, len(loop))
			outerSkin := make([]infl, len(loop))
			for k, ei := range loop {
				e := edges[ei]
				rim[k] = s.weld[e.u]
				pieceSkin[k] = s.influence(e.piece)
				outerSkin[k] = s.influence(e.out)
			}
			om, osk, n, area, foldO, ok := buildCap(rim, outerSkin, opts.Dome)
			if !ok {
				st.degenerate++
				continue
			}
			pm, psk, _, _, foldP, _ := buildCap(reversed(rim), reversed(pieceSkin), opts.Dome)
			s.caps = append(s.caps, capMesh{cut: pk.piece - 1, outer: true, mesh: om, skin: osk}, capMesh{cut: pk.piece - 1, outer: false, mesh: pm, skin: psk})
			st.loops++
			st.capTris += len(om.Indices) / 3
			st.normal = st.normal.Add(n.Scale(area))
			st.normalW += area
			if foldO || foldP {
				st.folded++
			}
		}
	}
}

func reversed[T any](s []T) []T {
	out := slices.Clone(s)
	slices.Reverse(out)
	return out
}

// influence returns the joint influences of vertex r, all on joint 0 for a rigid part.
func (s *source) influence(r vref) infl {
	p := &s.d.Parts[r.part]
	if p.Skin == nil || r.v >= len(p.Skin.Joints) || r.v >= len(p.Skin.Weights) {
		return infl{w: math3d.Vec4{X: 1}}
	}
	return infl{j: p.Skin.Joints[r.v], w: p.Skin.Weights[r.v]}
}

// keepParts returns, for part pi, the mesh, colours and skin of the triangles keep picks, the old index of each kept vertex and whether any is kept.
func (s *source) keepParts(pi int, keep func(label int) bool) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin, []int, bool) {
	p := &s.d.Parts[pi]
	drop := make([]bool, len(s.partTris[pi]))
	any := false
	for i, ti := range s.partTris[pi] {
		drop[i] = !keep(s.tris[ti].label)
		any = any || !drop[i]
	}
	if !any {
		return render3d.Mesh{}, nil, nil, nil, false
	}
	m, vc, skin, ok := scenemesh.KeepTriangles(p.Mesh, p.VertexColors, p.Skin, drop)
	return m, vc, skin, keptVertices(p.Mesh, drop), ok
}

// keptVertices returns, in KeepTriangles' new vertex order, the old index of each vertex the kept triangles use.
func keptVertices(m render3d.Mesh, drop []bool) []int {
	seen := make([]bool, len(m.Positions))
	var src []int
	t := 0
	scenecore2.ForEachTriangle(m, func(i0, i1, i2 int) {
		if t < len(drop) && drop[t] {
			t++
			return
		}
		t++
		for _, v := range [3]int{i0, i1, i2} {
			if !seen[v] {
				seen[v] = true
				src = append(src, v)
			}
		}
	})
	return src
}

// appendPiece adds to piece the triangles of s labelled label, a part per source part, with their morph targets.
func (s *source) appendPiece(piece *scenemodel.Drawable, label int, mm *scenemesh.MeshMutator) error {
	weights := s.d.MorphWeights()
	for pi := range s.d.Parts {
		m, vc, skin, src, ok := s.keepParts(pi, func(l int) bool { return l == label })
		if !ok {
			continue
		}
		p := &s.d.Parts[pi]
		mat := p.Material
		if mat.Name == "" {
			mat.Name = p.MaterialExportName()
		}
		piece.Parts = append(piece.Parts, scenemodel.Part{Mesh: m, VertexColors: vc, MeshID: mm.Next, Material: mat, MaterialID: p.MaterialID, Skin: skin})
		mm.Next++
		if targets := s.d.MorphTargets(pi); targets != nil {
			n := len(p.Mesh.Positions)
			for ti := range targets {
				targets[ti].Positions = scenemesh.Pick(targets[ti].Positions, src, n)
				targets[ti].Normals = scenemesh.Pick(targets[ti].Normals, src, n)
			}
			// A part whose targets differ from the piece's other parts' keeps its shape without them.
			_ = piece.SetMorphTargets(len(piece.Parts)-1, targets)
		}
	}
	if len(piece.MorphTargetNames()) > 0 && weights != nil {
		_ = piece.SetMorphWeights(weights)
	}
	return nil
}

// keepBody leaves s's drawable only the triangles no cut took, as kiln mask removes faces, and returns how many it kept.
func (s *source) keepBody(mm *scenemesh.MeshMutator) (int, error) {
	d := s.d
	weights := d.MorphWeights()
	kept := 0
	changed := false
	var emptied []int
	for pi := range d.Parts {
		all := true
		count := 0
		for _, ti := range s.partTris[pi] {
			if s.tris[ti].label == 0 {
				count++
			} else {
				all = false
			}
		}
		kept += count
		if all {
			continue
		}
		changed = true
		p := &d.Parts[pi]
		n := len(p.Mesh.Positions)
		targets := d.MorphTargets(pi)
		m, vc, skin, src, ok := s.keepParts(pi, func(l int) bool { return l == 0 })
		if !ok {
			emptied = append(emptied, pi)
			if targets != nil {
				if err := d.SetMorphTargets(pi, nil); err != nil {
					return 0, fmt.Errorf("%s part %d morph targets: %w", d.Object, pi, err)
				}
			}
			continue
		}
		if err := mm.Set(d, pi, m, vc, skin, "dismember"); err != nil {
			return 0, err
		}
		if targets != nil {
			for ti := range targets {
				targets[ti].Positions = scenemesh.Pick(targets[ti].Positions, src, n)
				targets[ti].Normals = scenemesh.Pick(targets[ti].Normals, src, n)
			}
			if err := d.SetMorphTargets(pi, targets); err != nil {
				return 0, fmt.Errorf("%s part %d morph targets: %w", d.Object, pi, err)
			}
		}
	}
	for i := len(emptied) - 1; i >= 0; i-- {
		d.Parts = slices.Delete(d.Parts, emptied[i], emptied[i]+1)
	}
	if changed && len(d.MorphTargetNames()) > 0 {
		if err := d.SetMorphWeights(weights); err != nil {
			return 0, fmt.Errorf("%s morph weights: %w", d.Object, err)
		}
	}
	if changed {
		bounds := math3d.AABBEmpty()
		for _, p := range d.Parts {
			for _, pos := range p.Mesh.Positions {
				bounds = bounds.ExpandPoint(pos)
			}
		}
		d.Node.SetLocalBounds(bounds)
	}
	return kept, nil
}
