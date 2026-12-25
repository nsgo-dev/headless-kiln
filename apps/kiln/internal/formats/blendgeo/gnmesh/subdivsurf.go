package gnmesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/subdiv"
)

// The Subdivision Surface node's UV Smooth menu, in its order, as subdiv's face-varying modes, and its Boundary Smooth entry that keeps corners sharp.
var uvSmoothModes = []subdiv.FVarMode{subdiv.FVarLinear, subdiv.FVarCorners, subdiv.FVarCornersJunctions, subdiv.FVarCornersJunctionsConcave, subdiv.FVarBoundaries, subdiv.FVarSmooth}

const boundaryKeepCorners = 1

// subdivideMesh splits every face of the meshes, inside instances too, Level times without smoothing, as subdiv's bilinear scheme does.
func subdivideMesh(x *gn.Exec) error {
	lv, err := x.Single("Level", gn.TInt)
	if err != nil {
		return err
	}
	level := int(lv.Int(0))
	if level <= 0 {
		return passMesh(x)
	}
	o := subdiv.Options{Levels: level, Bilinear: true}
	return meshOp(x, "Mesh", func(m *gn.Mesh) (*gn.Mesh, error) { return subdivided(m, o, nil, nil, subdiv.FVarLinear) })
}

// subdivisionSurface smooths the meshes, inside instances too, by Catmull-Clark subdivision Level times, with the Edge Crease and Vertex Crease fields as creases, onto the limit surface at isolation level Quality when Limit Surface is set, and with the UV Smooth and Boundary Smooth menus' interpolation.
func subdivisionSurface(x *gn.Exec) error {
	singles := map[string]gn.Type{"Level": gn.TInt, "Limit Surface": gn.TBool, "Quality": gn.TInt, "UV Smooth": gn.TMenu, "Boundary Smooth": gn.TMenu}
	v := map[string]*gn.Array{}
	for k, t := range singles {
		a, err := x.Single(k, t)
		if err != nil {
			return err
		}
		v[k] = a
	}
	level := int(v["Level"].Int(0))
	if level <= 0 {
		return passMesh(x)
	}
	uv := subdiv.FVarBoundaries
	if i := int(v["UV Smooth"].Int(0)); i >= 0 && i < len(uvSmoothModes) {
		uv = uvSmoothModes[i]
	}
	o := subdiv.Options{Levels: level, Limit: v["Limit Surface"].Bool(0), Quality: int(v["Quality"].Int(0)), SharpCorners: v["Boundary Smooth"].Int(0) == boundaryKeepCorners}
	ec, err := x.Field("Edge Crease", gn.TFloat)
	if err != nil {
		return err
	}
	vc, err := x.Field("Vertex Crease", gn.TFloat)
	if err != nil {
		return err
	}
	return meshOp(x, "Mesh", func(m *gn.Mesh) (*gn.Mesh, error) {
		es, err := gn.NewContext(m, gn.Edge).EvalFull(ec)
		if err != nil {
			return nil, err
		}
		vs, err := gn.NewContext(m, gn.Point).EvalFull(vc)
		if err != nil {
			return nil, err
		}
		esh, vsh := sharpness(es.Expand(len(m.Edges))), sharpness(vs.Expand(m.Verts()))
		sharpenCorners(m, esh, vsh)
		return subdivided(m, o, esh, vsh, uv)
	})
}

// sharpenCorners makes each corner of m, a vertex of one face and two edges, at least as sharp as the less sharp of its edges, as Blender's creases on a boundary make them.
func sharpenCorners(m *gn.Mesh, es, vs []float64) {
	faces := make([]int, len(vs))
	for _, v := range m.CornerVerts {
		faces[v]++
	}
	edges := make([][]int, len(vs))
	for i, e := range m.Edges {
		edges[e[0]] = append(edges[e[0]], i)
		edges[e[1]] = append(edges[e[1]], i)
	}
	for v := range vs {
		if faces[v] == 1 && len(edges[v]) == 2 {
			vs[v] = max(vs[v], min(es[edges[v][0]], es[edges[v][1]]))
		}
	}
}

// passMesh outputs the Mesh input unchanged.
func passMesh(x *gn.Exec) error {
	g, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	x.Set("Mesh", gn.GeometryValue(g))
	return nil
}

// sharpness is OpenSubdiv's sharpness for each crease c, clamped to [0, 1]: 10c², an infinitely sharp edge or vertex at full crease.
func sharpness(c *gn.Array) []float64 {
	out := make([]float64, c.Len())
	for i := range out {
		x := math.Min(math.Max(float64(c.F[i]), 0), 1)
		out[i] = 10 * x * x
	}
	return out
}

// subdivided is m subdivided by o with edge and vertex sharpness es and vs. Positions follow the subdivision rules; the other point attributes are interpolated bilinearly and corner attributes bilinearly within each face, 2D vectors on corners by face-varying mode uv, integers rounded, booleans true where any source is and byte colours in their sRGB values; edges and faces keep their sources' values, edges inside a face zero.
func subdivided(m *gn.Mesh, o subdiv.Options, es, vs []float64, uv subdiv.FVarMode) (*gn.Mesh, error) {
	nv := m.Verts()
	// Each level cuts every face into one quad per corner, so four of each quad.
	if err := blend.CheckGrown("faces", len(m.CornerVerts), 1<<(2*min(o.Levels-1, 16))); err != nil {
		return nil, err
	}
	s, err := subdiv.Subdivide(subdiv.Mesh{NumVerts: nv, FaceOffsets: m.FaceOffsets, CornerVerts: m.CornerVerts, Edges: m.Edges, EdgeSharpness: es, VertexSharpness: vs}, o)
	if err != nil {
		return nil, err
	}
	out := remeshed(m, s.Edges, s.FaceOffsets, s.CornerVerts, cornerEdgesOf(s.Edges, s.FaceOffsets, s.CornerVerts))
	loose := looseVerts(m, s)
	for _, a := range m.List {
		var data *gn.Array
		switch a.Domain {
		case gn.Point:
			if a.Name == "position" {
				data = subdividedPositions(s, a.Data.Expand(nv))
			} else {
				data = subdividedValues(a.Data.Expand(nv), a.DataType, s.NumVerts, s.VaryingPtex, loose)
			}
		case gn.Corner:
			interp := s.CornerPtex
			if a.DataType == gn.DFloat2 {
				interp = func(in []float64, k int, _ subdiv.Ptex) []float64 { return s.FaceVarying(in, k, uv) }
			}
			data = subdividedValues(a.Data.Expand(len(m.CornerVerts)), a.DataType, len(s.CornerVerts), interp, nil)
		case gn.Edge:
			in := a.Data.Expand(len(m.Edges))
			data = gn.NewArray(in.Type, len(s.Edges))
			for i, src := range s.EdgeSource {
				if src >= 0 && int(src) < len(m.Edges) {
					data.Copy(i, in, int(src))
				}
			}
		case gn.Face:
			in := a.Data.Expand(m.Faces())
			data = gn.NewArray(in.Type, len(s.FaceSource))
			for i, src := range s.FaceSource {
				data.Copy(i, in, int(src))
			}
		default:
			continue
		}
		out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data})
	}
	return out, nil
}

// looseVerts is whether each of s's vertices lies inside a loose edge of m.
func looseVerts(m *gn.Mesh, s *subdiv.Surface) []bool {
	used := make([]bool, len(m.Edges))
	for _, e := range gn.MeshCornerEdges(m) {
		used[e] = true
	}
	out := make([]bool, s.NumVerts)
	nv := m.Verts()
	for i, src := range s.EdgeSource {
		if src >= 0 && int(src) < len(used) && !used[src] {
			for _, v := range s.Edges[i] {
				out[v] = int(v) >= nv
			}
		}
	}
	return out
}

// subdividedPositions is positions p carried to s's vertices by its subdivision rules.
func subdividedPositions(s *subdiv.Surface, p *gn.Array) *gn.Array {
	in := make([][3]float64, p.Len())
	for i := range in {
		in[i] = [3]float64{float64(p.F[3*i]), float64(p.F[3*i+1]), float64(p.F[3*i+2])}
	}
	out := gn.NewArray(p.Type, s.NumVerts)
	for i, x := range s.Positions(in) {
		for k := range 3 {
			out.F[3*i+k] = float32(x[k])
		}
	}
	return out
}

// subdividedValues is a, of data type d, interpolated by interp onto n elements: integers rounded, booleans true where any source is, and byte colours interpolated in their sRGB values and rounded back to a byte. A string array is left at its default.
func subdividedValues(a *gn.Array, d gn.DataType, n int, interp func([]float64, int, subdiv.Ptex) []float64, loose []bool) *gn.Array {
	out := gn.NewArray(a.Type, n)
	k := a.Type.Comps()
	if d == gn.DString || k == 0 {
		return out
	}
	in := make([]float64, 0, k*a.Len())
	for i := range a.Len() {
		in = append(in, numeric(a, i)...)
	}
	var ptex subdiv.Ptex
	var final func([]float64)
	switch {
	case a.Type == gn.TInt || a.Type == gn.TIntVector:
		final = func(v []float64) {
			for i := range v {
				v[i] = math.Round(v[i])
			}
		}
		ptex = subdiv.Ptex{Edge: final, Face: final}
	case a.Type == gn.TBool:
		any := func(v []float64) {
			if v[0] > 0 {
				v[0] = 1
			}
		}
		ptex = subdiv.Ptex{Edge: any, Face: any}
	case d == gn.DByteColor:
		// Byte colours interpolate in their sRGB bytes; Blender rounds the values it stores at the first level and on loose edges, and truncates the others.
		for i := range in {
			if i%4 < 3 {
				in[i] = linearToSRGB(in[i])
			}
			in[i] = math.Round(in[i] * 255)
		}
		ptex.Edge = func(v []float64) {
			for c := range v {
				v[c] = math.Round(v[c])
			}
		}
		final = func(v []float64) {
			for c := range v {
				v[c] = math.Floor(v[c]+1e-6) / 255
				if c < 3 {
					v[c] = srgbToLinear(v[c])
				}
			}
		}
	}
	res := interp(in, k, ptex)
	for i := range n {
		v := res[k*i : k*i+k]
		if d == gn.DByteColor && loose != nil && loose[i] {
			ptex.Edge(v)
		}
		if final != nil {
			final(v)
		}
		setNumeric(out, i, v)
	}
	return out
}

func linearToSRGB(x float64) float64 {
	if x <= 0.0031308 {
		return 12.92 * x
	}
	return 1.055*math.Pow(x, 1/2.4) - 0.055
}

func srgbToLinear(x float64) float64 {
	if x <= 0.04045 {
		return x / 12.92
	}
	return math.Pow((x+0.055)/1.055, 2.4)
}

// cornerEdgesOf is each corner's edge, the one from its vertex to the next corner's, looked up among edges by its vertices.
func cornerEdgesOf(edges [][2]int32, offsets, cornerVerts []int32) []int32 {
	byVerts := make(map[[2]int32]int32, len(edges))
	for i, e := range edges {
		byVerts[[2]int32{min(e[0], e[1]), max(e[0], e[1])}] = int32(i)
	}
	out := make([]int32, len(cornerVerts))
	for f := range len(offsets) - 1 {
		s, e := offsets[f], offsets[f+1]
		for c := s; c < e; c++ {
			next := c + 1
			if next == e {
				next = s
			}
			a, b := cornerVerts[c], cornerVerts[next]
			out[c] = byVerts[[2]int32{min(a, b), max(a, b)}]
		}
	}
	return out
}
