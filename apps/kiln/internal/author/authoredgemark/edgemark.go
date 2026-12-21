// Package authoredgemark is the engine of `kiln edgemark`: it selects edges of a built model by edge list, material boundary, vertex group boundary, UV seam or dihedral angle range and sets their crease, bevel weight and sharp marks, which the edge marks sidecar (package edgemarks) carries to `kiln subdiv`, `kiln bevel` and `kiln edgesplit`.
package authoredgemark

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Selection is a parsed -select list: the union of the edges its sources pick.
type Selection struct {
	// Sources holds the material, vgroup:<name>, edges:<file> and seam sources, read as `kiln uv -seams` reads material, vgroup, edges and keep.
	Sources sceneuvlscm.UVSeamSpec
	// Angles holds the angle:<min>[-<max>] sources: manifold edges whose faces meet at a dihedral angle in [min, max] degrees, 0 flat and 90 a cube's edge.
	Angles [][2]float64
}

// ParseSelection parses a comma-separated -select list of edges:<file>, material, vgroup:<name>, seam and angle:<min>[-<max>], reading each edges file with read.
func ParseSelection(list string, read func(string) ([]byte, error)) (Selection, error) {
	var sel Selection
	list = strings.TrimSpace(list)
	if list == "" {
		return sel, errors.New("select: list at least one source: edges:<file>, material, vgroup:<name>, seam or angle:<min>[-<max>]")
	}
	for tok := range strings.SplitSeq(list, ",") {
		tok = strings.TrimSpace(tok)
		key, arg, hasArg := strings.Cut(tok, ":")
		arg = strings.TrimSpace(arg)
		switch k := strings.ToLower(key); {
		case !hasArg && k == "material":
			sel.Sources.Material = true
		case !hasArg && k == "seam":
			sel.Sources.Keep = true
		case hasArg && k == "vgroup":
			if arg == "" {
				return Selection{}, errors.New("select: vgroup needs a name: vgroup:<joint>, vgroup:joint:<name>, vgroup:color:r|g|b|a or vgroup:_ATTR")
			}
			if !slices.Contains(sel.Sources.VGroups, arg) {
				sel.Sources.VGroups = append(sel.Sources.VGroups, arg)
			}
		case hasArg && k == "edges":
			if arg == "" {
				return Selection{}, errors.New("select: edges needs a file: edges:<file>")
			}
			data, err := read(arg)
			if err != nil {
				return Selection{}, fmt.Errorf("select: edges file: %w", err)
			}
			edges, err := sceneuvlscm.ParseUVSeamEdges(data)
			if err != nil {
				return Selection{}, fmt.Errorf("select: edges file %s: %w", arg, err)
			}
			sel.Sources.Edges = append(sel.Sources.Edges, sceneuvlscm.UVSeamEdgeList{File: arg, Edges: edges})
		case hasArg && k == "angle":
			r, err := parseAngleRange(arg)
			if err != nil {
				return Selection{}, fmt.Errorf("select: %s: %w", tok, err)
			}
			sel.Angles = append(sel.Angles, r)
		default:
			return Selection{}, fmt.Errorf("unknown edge source %q (want edges:<file>, material, vgroup:<name>, seam or angle:<min>[-<max>])", tok)
		}
	}
	return sel, nil
}

// parseAngleRange reads <min> (up to 180) or <min>-<max>, in degrees.
func parseAngleRange(s string) ([2]float64, error) {
	lo, hi, isRange := strings.Cut(s, "-")
	r := [2]float64{0, 180}
	var err error
	if r[0], err = strconv.ParseFloat(strings.TrimSpace(lo), 64); err != nil {
		return r, fmt.Errorf("want angle:<min> or angle:<min>-<max> in degrees")
	}
	if isRange {
		if r[1], err = strconv.ParseFloat(strings.TrimSpace(hi), 64); err != nil {
			return r, fmt.Errorf("want angle:<min> or angle:<min>-<max> in degrees")
		}
	}
	if math.IsNaN(r[0]) || math.IsNaN(r[1]) || r[0] < 0 || r[1] > 180 || r[0] > r[1] {
		return r, fmt.Errorf("angles must satisfy 0 <= min <= max <= 180, got %v-%v", r[0], r[1])
	}
	return r, nil
}

// Values are the marks to set on the selected edges; a nil field leaves that mark as it was.
type Values struct {
	Crease      *float64
	BevelWeight *float64
	Sharp       *bool
}

func (v Values) apply(m edgemarks.Mark) edgemarks.Mark {
	if v.Crease != nil {
		m.Crease = *v.Crease
	}
	if v.BevelWeight != nil {
		m.BevelWeight = *v.BevelWeight
	}
	if v.Sharp != nil {
		m.Sharp = *v.Sharp
	}
	return m
}

// Report summarizes a marking pass.
type Report struct {
	// Parts counts the visible drawables whose parts were searched, each searched as one surface so material boundaries between its parts are edges.
	Parts int `json:"parts"`
	// SelectedEdges counts the edges -select picked.
	SelectedEdges int `json:"selectedEdges"`
	// CreaseEdges, BevelEdges and SharpEdges count the edges carrying each mark afterwards, kept marks included.
	CreaseEdges int `json:"creaseEdges"`
	BevelEdges  int `json:"bevelEdges"`
	SharpEdges  int `json:"sharpEdges"`
}

// MarkBuilt sets v on the edges of b's visible parts that sel selects, keeping the other marks of existing, those of hidden parts included, and returns every mark in world space. A vertex group no part has, an edges file entry that matches no connected pair of vertices and a selection that picks no edge are errors, so a mistyped source never goes missing silently.
func MarkBuilt(b *scenemodel.Built, sel Selection, v Values, existing []edgemarks.Edge) (Report, []edgemarks.Edge, error) {
	var rep Report
	if b == nil {
		return rep, nil, errors.New("edgemark: nil built scene")
	}
	groupFound := make([]bool, len(sel.Sources.VGroups))
	edgeFound := make([][]bool, len(sel.Sources.Edges))
	for i, l := range sel.Sources.Edges {
		edgeFound[i] = make([]bool, len(l.Edges))
	}
	hit := make([]bool, len(existing))
	var out []edgemarks.Edge
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		jm, in := joinParts(d, d.Node.WorldMatrix(), sel.Sources, groupFound)
		if len(jm.Positions) == 0 {
			continue
		}
		rep.Parts++
		seams, found := sceneuvlscm.MarkUVSeams(jm, math3d.Mat4Identity(), sel.Sources, in)
		for i := range found {
			for j, ok := range found[i] {
				edgeFound[i][j] = edgeFound[i][j] || ok
			}
		}
		pos, tri, normals, _, edges := sceneuvproject.ExtractWeldedMesh(jm, math3d.Mat4Identity())
		wpos := sceneuvlscm.BuildWeldedPositions(jm, pos, tri)
		keys := make([][2]uint32, 0, len(edges))
		for e := range edges {
			keys = append(keys, [2]uint32{uint32(e[0]), uint32(e[1])})
		}
		slices.SortFunc(keys, func(a, b [2]uint32) int {
			if c := cmp.Compare(a[0], b[0]); c != 0 {
				return c
			}
			return cmp.Compare(a[1], b[1])
		})

		marks := edgemarks.MatchHits(existing, wpos, keys, hit)
		for _, k := range keys {
			e := [2]int{int(k[0]), int(k[1])}
			picked := seams[e]
			if inc := edges[e]; !picked && len(inc) == 2 && len(sel.Angles) > 0 {
				deg := dihedralDeg(normals[inc[0]], normals[inc[1]])
				for _, r := range sel.Angles {
					if deg >= r[0]-1e-9 && deg <= r[1]+1e-9 {
						picked = true
						break
					}
				}
			}
			if !picked {
				continue
			}
			rep.SelectedEdges++
			marks[k] = v.apply(marks[k])
		}
		out = append(out, edgemarks.Edges(wpos, marks)...)
	}
	for i, ok := range groupFound {
		if !ok {
			return rep, nil, fmt.Errorf("select: no part has vertex group %q (want a joint name, joint:<name>, color:r|g|b|a or a _CUSTOM vertex attribute)", sel.Sources.VGroups[i])
		}
	}
	for i, l := range sel.Sources.Edges {
		for j, ok := range edgeFound[i] {
			if !ok {
				return rep, nil, fmt.Errorf("select: edges file %s: edge %d matches no connected pair of vertices of a visible part", l.File, j+1)
			}
		}
	}
	if rep.SelectedEdges == 0 {
		return rep, nil, errors.New("select: the sources pick no edge of a visible part")
	}
	// Marks no visible part has, such as a hidden part's, are kept as they are.
	out = edgemarks.Canonical(append(out, edgemarks.Unhit(existing, hit)...))
	for _, e := range out {
		if e.Crease > 0 {
			rep.CreaseEdges++
		}
		if e.BevelWeight > 0 {
			rep.BevelEdges++
		}
		if e.Sharp {
			rep.SharpEdges++
		}
	}
	return rep, out, nil
}

// dihedralDeg is the angle between two face normals in degrees, 0 for coplanar faces.
func dihedralDeg(a, b [3]float64) float64 {
	d := max(-1, min(1, a[0]*b[0]+a[1]*b[1]+a[2]*b[2]))
	return math.Acos(d) * 180 / math.Pi
}

// joinParts joins the parts of d into one indexed mesh in world space, as `kiln subdiv`, `kiln bevel` and `kiln edgesplit` place them, with the inputs the sources read: each triangle's material, the vertex groups (marking found ones in groupFound), the UVs and where each part starts.
func joinParts(d *scenemodel.Drawable, wm math3d.Mat4, spec sceneuvlscm.UVSeamSpec, groupFound []bool) (render3d.Mesh, sceneuvlscm.UVSeamInputs) {
	var jm render3d.Mesh
	in := sceneuvlscm.UVSeamInputs{GroupWeights: make([][]float64, len(spec.VGroups))}
	for pi := range d.Parts {
		p := &d.Parts[pi]
		src := p.Mesh
		if len(src.Positions) == 0 {
			continue
		}
		start := len(jm.Positions)
		in.PartStarts = append(in.PartStarts, start)
		for _, q := range src.Positions {
			jm.Positions = append(jm.Positions, wm.TransformPoint(q))
		}
		indexed := len(src.Indices) >= 3
		nt := len(src.Positions) / 3
		if indexed {
			nt = len(src.Indices) / 3
		}
		for c := range nt * 3 {
			vi := uint32(c)
			if indexed {
				vi = src.Indices[c]
			}
			jm.Indices = append(jm.Indices, uint32(start)+vi)
		}
		for range nt {
			in.TriMaterial = append(in.TriMaterial, int(p.MaterialID))
		}
		for i, name := range spec.VGroups {
			w := sceneuvabf.VertexGroupWeights(d, p, name)
			if w != nil {
				groupFound[i] = true
			} else {
				w = make([]float64, len(src.Positions))
			}
			in.GroupWeights[i] = append(in.GroupWeights[i], w...)
		}
		if spec.Keep {
			for v := range src.Positions {
				uv := [2]float64{math.NaN(), math.NaN()}
				if len(src.UVs) == len(src.Positions) {
					uv = [2]float64{float64(src.UVs[v].X), float64(src.UVs[v].Y)}
				}
				in.UVs = append(in.UVs, uv)
			}
		}
	}
	return jm, in
}
