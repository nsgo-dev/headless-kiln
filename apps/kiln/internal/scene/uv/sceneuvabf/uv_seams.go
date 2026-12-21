package sceneuvabf

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// uvSeamPart is one part ProjectBuiltUVs unwraps: its index in the drawable, the mesh it lays out (posed at rest when skinned) and that mesh's world matrix.
type uvSeamPart struct {
	pi  int
	src render3d.Mesh
	wm  math3d.Mat4
}

// partUnwrap is one part's per-corner UVs, per-triangle chart ids and, for follow-quads, how many of the leading chart ids are quad grids.
type partUnwrap struct {
	cornerUV    [][2]float64
	triChart    []int
	quadRegions int
}

// uvSeamTally collects, over every mesh a -seams list cuts, how many edges it cut, which vertex groups some part had and which edges file entries found their edges.
type uvSeamTally struct {
	spec   sceneuvlscm.UVSeamSpec
	edges  int
	groups []bool
	found  [][]bool
}

func newUVSeamTally(spec sceneuvlscm.UVSeamSpec) *uvSeamTally {
	t := &uvSeamTally{spec: spec, groups: make([]bool, len(spec.VGroups)), found: make([][]bool, len(spec.Edges))}
	for i, l := range spec.Edges {
		t.found[i] = make([]bool, len(l.Edges))
	}
	return t
}

// mark returns the welded edges the explicit sources cut on m and adds them to the tally.
func (t *uvSeamTally) mark(m render3d.Mesh, world math3d.Mat4, in sceneuvlscm.UVSeamInputs) map[[2]int]bool {
	seams, found := sceneuvlscm.MarkUVSeams(m, world, t.spec, in)
	t.edges += len(seams)
	for i := range found {
		for j, ok := range found[i] {
			t.found[i][j] = t.found[i][j] || ok
		}
	}
	return seams
}

// err reports a vertex group no unwrapped part has and an edges file entry that matched no edge, so a mistyped seam is not silently dropped.
func (t *uvSeamTally) err() error {
	for i, ok := range t.groups {
		if !ok {
			return fmt.Errorf("seams: no unwrapped part has vertex group %q (want a joint name, joint:<name>, color:r|g|b|a or a _CUSTOM vertex attribute)", t.spec.VGroups[i])
		}
	}
	for i, l := range t.spec.Edges {
		for j, ok := range t.found[i] {
			if !ok {
				return fmt.Errorf("seams: edges file %s: edge %d matches no connected pair of vertices of an unwrapped part", l.File, j+1)
			}
		}
	}
	return nil
}

// partSeamInputs reads what the explicit sources of spec need from one part.
func partSeamInputs(d *scenemodel.Drawable, p *scenemodel.Part, spec sceneuvlscm.UVSeamSpec, tally *uvSeamTally) sceneuvlscm.UVSeamInputs {
	var in sceneuvlscm.UVSeamInputs
	for i, name := range spec.VGroups {
		w := VertexGroupWeights(d, p, name)
		if w != nil {
			tally.groups[i] = true
		}
		in.GroupWeights = append(in.GroupWeights, w)
	}
	if spec.Keep {
		in.UVs = seamInputUVs(p.Mesh)
	}
	return in
}

// seamInputUVs is m's UVs, NaN for every vertex when it has none.
func seamInputUVs(m render3d.Mesh) [][2]float64 {
	uvs := make([][2]float64, len(m.Positions))
	for v := range uvs {
		if len(m.UVs) == len(m.Positions) {
			uvs[v] = [2]float64{float64(m.UVs[v].X), float64(m.UVs[v].Y)}
		} else {
			uvs[v] = [2]float64{math.NaN(), math.NaN()}
		}
	}
	return uvs
}

// meshTriCount is how many triangles m draws, as sceneuvproject.ApplyProjectedUV counts them.
func meshTriCount(m render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

// joinSeamParts joins the parts of one drawable into one indexed mesh in world space for material seams, returning it with its seam inputs (each triangle's material, the parts' vertex groups and UVs) and the first triangle of each part, plus a final entry for the total.
func joinSeamParts(d *scenemodel.Drawable, srcs []uvSeamPart, spec sceneuvlscm.UVSeamSpec, tally *uvSeamTally) (render3d.Mesh, sceneuvlscm.UVSeamInputs, []int) {
	var jm render3d.Mesh
	in := sceneuvlscm.UVSeamInputs{GroupWeights: make([][]float64, len(spec.VGroups))}
	triOff := make([]int, 0, len(srcs)+1)
	for _, sp := range srcs {
		p := &d.Parts[sp.pi]
		start := len(jm.Positions)
		in.PartStarts = append(in.PartStarts, start)
		triOff = append(triOff, len(jm.Indices)/3)
		for _, q := range sp.src.Positions {
			jm.Positions = append(jm.Positions, sp.wm.TransformPoint(q))
		}
		nt := meshTriCount(sp.src)
		indexed := len(sp.src.Indices) >= 3
		for c := range nt * 3 {
			vi := uint32(c)
			if indexed {
				vi = sp.src.Indices[c]
			}
			jm.Indices = append(jm.Indices, uint32(start)+vi)
		}
		for range nt {
			in.TriMaterial = append(in.TriMaterial, int(p.MaterialID))
		}
		for i, name := range spec.VGroups {
			w := VertexGroupWeights(d, p, name)
			if w != nil {
				tally.groups[i] = true
			} else {
				w = make([]float64, len(sp.src.Positions))
			}
			in.GroupWeights[i] = append(in.GroupWeights[i], w...)
		}
		if spec.Keep {
			in.UVs = append(in.UVs, seamInputUVs(p.Mesh)...)
		}
	}
	triOff = append(triOff, len(jm.Indices)/3)
	return jm, in, triOff
}

// VertexGroupWeights is each vertex's weight in vertex group name of part p of d: name is color:r|g|b|a (a COLOR_0 channel), a vertex attribute starting with an underscore (its first component), or a joint's skin weights as joint:<name> or the bare joint name. It is nil when the part lacks the group.
func VertexGroupWeights(d *scenemodel.Drawable, p *scenemodel.Part, name string) []float64 {
	n := len(p.Mesh.Positions)
	if ch, ok := strings.CutPrefix(name, "color:"); ok {
		comp := strings.Index("rgba", strings.ToLower(ch))
		if len(ch) != 1 || comp < 0 {
			return nil
		}
		out := make([]float64, n)
		cols := p.VertexColors
		if len(cols) != n {
			cols = p.Mesh.LinearColors
		}
		switch {
		case len(cols) == n:
			for v, c := range cols {
				out[v] = float64([4]float32{c.X, c.Y, c.Z, c.W}[comp])
			}
		case len(p.Mesh.Colors) == n:
			shift := uint(24 - 8*comp)
			for v, c := range p.Mesh.Colors {
				out[v] = float64((uint32(c)>>shift)&0xFF) / 255
			}
		default:
			return nil
		}
		return out
	}
	if strings.HasPrefix(name, "_") {
		a, ok := p.Mesh.Custom[name]
		if !ok || a.Components < 1 || len(a.Data) != a.Components*n {
			return nil
		}
		out := make([]float64, n)
		for v := range n {
			out[v] = float64(a.Data[v*a.Components])
		}
		return out
	}
	joint := strings.TrimPrefix(name, "joint:")
	if d.Skin == nil || p.Skin == nil || len(p.Skin.Joints) != n || len(p.Skin.Weights) != n {
		return nil
	}
	ji := -1
	for i, j := range d.Skin.Joints {
		if j != nil && j.Name == joint {
			ji = i
			break
		}
	}
	if ji < 0 {
		return nil
	}
	out := make([]float64, n)
	for v := range n {
		ws := p.Skin.Weights[v]
		wv := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
		for k := range 4 {
			if int(p.Skin.Joints[v][k]) == ji && wv[k] > 0 {
				out[v] += float64(wv[k])
			}
		}
	}
	return out
}
