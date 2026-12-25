package blendgen

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/subdiv"
)

// SubsurfModifierData flags, as the Python API's settings set them.
const (
	subsurfCreases       = 16
	subsurfCustomNormals = 32
	subsurfNoLimit       = 64
)

// subsurfUVModes maps SubsurfModifierData.uv_smooth (None, Keep Corners, Keep Corners and Junctions, Keep Corners, Junctions and Concave, Keep Boundaries, All) to how subdiv interpolates the UV maps.
var subsurfUVModes = []subdiv.FVarMode{subdiv.FVarLinear, subdiv.FVarCorners, subdiv.FVarCornersJunctions, subdiv.FVarCornersJunctionsConcave, subdiv.FVarBoundaries, subdiv.FVarSmooth}

// Subsurf evaluates the Subdivision Surface modifier at its viewport levels, or its render levels when evaluated for a render (blend.Modifier.ForRender), with OpenSubdiv's Catmull-Clark rules as Blender has them: edge and vertex creases c as sharpness 10c², the boundary smoothing, the UV smoothing, the limit surface at the quality's isolation level, or simple subdivision. Vertex groups (see subsurfWeights), colours and other point attributes are interpolated bilinearly, corner attributes bilinearly within each face (see subsurfValues), edges and faces keep their sources' flags and attributes, and custom normals are carried when the modifier keeps them. A loose edge chain becomes the limit of its curve.
func Subsurf(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	levels := int(v.Int("levels"))
	if md.ForRender() {
		levels = int(v.Int("renderLevels"))
	}
	if levels <= 0 || len(m.Positions) == 0 {
		return m, nil
	}
	if levels > 10 {
		return nil, errors.New("subdivision surface: more than 10 levels")
	}
	if err := checkSubdivision(m, levels); err != nil {
		return nil, fmt.Errorf("subdivision surface: %w", err)
	}
	flags := v.Int("flags")
	version := v.File().Version
	opts := subdiv.Options{
		Levels:       levels,
		Quality:      3,
		Limit:        flags&subsurfNoLimit == 0 && version >= 290,
		Bilinear:     v.Int("subdivType") == 1,
		SharpCorners: v.Int("boundary_smooth") == 1,
	}
	if v.Has("quality") {
		opts.Quality = int(v.Int("quality"))
	}
	uvMode := subdiv.FVarBoundaries
	if v.Has("uv_smooth") {
		if i := int(v.Int("uv_smooth")); i >= 0 && i < len(subsurfUVModes) {
			uvMode = subsurfUVModes[i]
		}
	}
	s, err := subdiv.Subdivide(subdivMesh(m, flags&subsurfCreases != 0), opts)
	if err != nil {
		return nil, err
	}
	pos := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		pos[i] = f64(p)
	}
	positions := make([][3]float32, s.NumVerts)
	for i, p := range s.Positions(pos) {
		positions[i] = f32(p)
	}
	return subdivided(m, s, positions, uvMode, flags&subsurfCustomNormals != 0, version), nil
}

// subdivMesh is m's topology for subdiv, with its edge and vertex creases when creases is set.
func subdivMesh(m *blend.Mesh, creases bool) subdiv.Mesh {
	edges := meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges)
	sm := subdiv.Mesh{NumVerts: len(m.Positions), FaceOffsets: m.FaceOffsets, CornerVerts: m.CornerVerts, Edges: edges}
	if creases {
		sm.EdgeSharpness = sharpness(m.EdgeCrease, len(edges))
		sm.VertexSharpness = sharpness(m.VertexCrease, len(m.Positions))
	}
	return sm
}

// subdivided is m subdivided by s with the subdivided vertices at positions, carrying m's attributes as Subsurf describes; the UV maps smooth by uvMode, and custom normals, decoded as Blender version reads them, are carried when customNormals is set.
func subdivided(m *blend.Mesh, s *subdiv.Surface, positions [][3]float32, uvMode subdiv.FVarMode, customNormals bool, version int) *blend.Mesh {
	verts := make([]int32, s.NumVerts)
	for i := range verts {
		verts[i] = int32(i)
		if i >= len(m.Positions) {
			verts[i] = -1
		}
	}
	edgeSource := slices.Clone(s.EdgeSource)
	for i, e := range edgeSource {
		if m.Edges == nil || int(e) >= len(m.Edges) {
			edgeSource[i] = -1
		}
	}
	corners := make([]int32, len(s.CornerVerts))
	for i := range corners {
		corners[i] = -1
	}
	out := m.Derive(blend.Derived{Verts: verts, Positions: positions, Edges: s.Edges, EdgeSource: edgeSource, FaceOffsets: s.FaceOffsets, FaceSource: s.FaceSource, CornerVerts: s.CornerVerts, CornerSource: corners})

	out.Weights = subsurfWeights(s, m.Weights, len(m.Positions))
	byteColour := map[string]bool{}
	for _, a := range m.Attributes {
		if a.Type == "byte_color" {
			byteColour[a.Name] = true
		}
	}
	for i, c := range m.Colors {
		out.Colors[i].Data = subsurfColours(s, c, byteColour[c.Name])
	}
	uvs := map[string][][2]float32{}
	for i, uv := range m.UVs {
		in := make([]float64, 2*len(uv.Data))
		for c, x := range uv.Data {
			in[2*c], in[2*c+1] = float64(x[0]), float64(x[1])
		}
		res := s.FaceVarying(in, 2, uvMode)
		data := make([][2]float32, len(s.CornerVerts))
		for c := range data {
			data[c] = [2]float32{float32(res[2*c]), float32(res[2*c+1])}
		}
		out.UVs[i].Data = data
		uvs[uv.Name] = data
	}
	for i, a := range m.Attributes {
		out.Attributes[i] = subsurfAttribute(s, a, out.Attributes[i], uvs)
	}
	out.VertexCrease, out.VertexBevelWeight = subsurfFloats(s, m.VertexCrease), subsurfFloats(s, m.VertexBevelWeight)
	if customNormals && (m.CustomNormals != nil || m.CustomNormalData != nil) {
		normals := m.CornerNormals(version)
		in := make([]float64, 3*len(normals))
		for c, n := range normals {
			in[3*c], in[3*c+1], in[3*c+2] = float64(n[0]), float64(n[1]), float64(n[2])
		}
		res := s.Corner(in, 3)
		normals = make([][3]float32, len(s.CornerVerts))
		for c := range normals {
			normals[c] = f32([3]float64{res[3*c], res[3*c+1], res[3*c+2]})
		}
		out.CustomNormals = out.FanAverage(normals)
	}
	return out
}

// sharpness is OpenSubdiv's sharpness for each of n elements of crease c: 10c², an infinitely sharp edge at full crease.
func sharpness(crease []float32, n int) []float64 {
	if crease == nil {
		return nil
	}
	out := make([]float64, n)
	for i := range min(n, len(crease)) {
		c := math.Min(math.Max(float64(crease[i]), 0), 1)
		out[i] = 10 * c * c
	}
	return out
}

// checkSubdivision returns an error when subdividing m levels times makes more faces than blend.MaxGrown: each level cuts a face into one quad per corner.
func checkSubdivision(m *blend.Mesh, levels int) error {
	if err := blend.CheckGrown("faces", len(m.CornerVerts), 1<<(2*(levels-1))); err != nil {
		return fmt.Errorf("%d levels: %w", levels, err)
	}
	return nil
}

// subsurfWeights interpolates each vertex group bilinearly; a new vertex belongs to the groups of the vertices of the faces it lies on or, on a loose edge, of the edge's ends, with a weight of 0 where those it is interpolated from are outside the group.
func subsurfWeights(s *subdiv.Surface, weights [][]blend.Weight, nv int) [][]blend.Weight {
	if weights == nil {
		return nil
	}
	groups := []int{}
	for _, ws := range weights {
		for _, w := range ws {
			if !slices.Contains(groups, w.Group) {
				groups = append(groups, w.Group)
			}
		}
	}
	slices.Sort(groups)
	dim := 2 * len(groups)
	in := make([]float64, nv*dim)
	for v, ws := range weights {
		for _, w := range ws {
			g := slices.Index(groups, w.Group)
			in[v*dim+2*g], in[v*dim+2*g+1] = float64(w.Weight), 1
		}
	}
	res := s.Varying(in, dim)
	member := s.Spread(in, dim)
	out := make([][]blend.Weight, s.NumVerts)
	for v := range out {
		for g, group := range groups {
			if member[v*dim+2*g+1] > 0 {
				out[v] = append(out[v], blend.Weight{Group: group, Weight: float32(res[v*dim+2*g])})
			}
		}
	}
	return out
}

// subsurfColours interpolates a colour attribute as subsurfValues does.
func subsurfColours(s *subdiv.Surface, c blend.ColorAttribute, bytes bool) [][4]float32 {
	in := make([]float64, 4*len(c.Data))
	for i, x := range c.Data {
		for k := range 4 {
			in[4*i+k] = float64(x[k])
		}
	}
	typ := "float_color"
	if bytes {
		typ = "byte_color"
	}
	res := subsurfValues(s, in, 4, c.Corner, typ)
	out := make([][4]float32, len(res)/4)
	for i := range out {
		for k := range 4 {
			out[i][k] = float32(res[4*i+k])
		}
	}
	return out
}

// subsurfAttribute returns attribute a of the subdivided mesh, picked holds as Derive picked it: a UV map's interpolated values, and a point or corner attribute of numbers interpolated as subsurfValues does; the other attributes, and Blender's custom normals in fan space, which CustomNormals carries instead, stay as picked.
func subsurfAttribute(s *subdiv.Surface, a, picked blend.Attribute, uvs map[string][][2]float32) blend.Attribute {
	if a.Domain == "corner" && a.Type == "float2" && uvs[a.Name] != nil {
		picked.Values = make([]float32, 0, 2*len(uvs[a.Name]))
		for _, uv := range uvs[a.Name] {
			picked.Values = append(picked.Values, uv[0], uv[1])
		}
		return picked
	}
	if a.Values == nil || a.Domain != "point" && a.Domain != "corner" || a.Name == "custom_normal" {
		return picked
	}
	switch a.Type {
	case "float", "float2", "float3", "float_color", "byte_color", "int8", "int32", "int16_2d", "int32_2d", "bool":
	default:
		return picked
	}
	in := make([]float64, len(a.Values))
	for i, x := range a.Values {
		in[i] = float64(x)
	}
	res := subsurfValues(s, in, a.Components, a.Domain == "corner", a.Type)
	picked.Values = make([]float32, len(res))
	for i, x := range res {
		picked.Values[i] = float32(x)
	}
	return picked
}

// subsurfValues interpolates per-vertex (or, for corner, per-corner) values of k components of attribute type typ: bilinearly, a byte colour in its sRGB bytes, rounded back to a byte (Blender's float error rounds some exact halves down), integers rounded and booleans true where any of their sources is.
func subsurfValues(s *subdiv.Surface, in []float64, k int, corner bool, typ string) []float64 {
	srgb := typ == "byte_color"
	if srgb {
		for i := range in {
			if i%4 < 3 {
				in[i] = linearToSRGB(in[i])
			}
		}
	}
	var res []float64
	if corner {
		res = s.Corner(in, k)
	} else {
		res = s.Varying(in, k)
	}
	for i, x := range res {
		switch typ {
		case "byte_color":
			x = math.Round(x*255) / 255
			if i%4 < 3 {
				x = srgbToLinear(x)
			}
		case "int8", "int32", "int16_2d", "int32_2d":
			x = math.Round(x)
		case "bool":
			x = boolValue(x)
		}
		res[i] = x
	}
	return res
}

// boolValue is a boolean interpolated to x: true when any value it comes from is.
func boolValue(x float64) float64 {
	if x > 0 {
		return 1
	}
	return 0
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

// subsurfFloats interpolates per-vertex values bilinearly, nil staying nil.
func subsurfFloats(s *subdiv.Surface, in []float32) []float32 {
	if in == nil {
		return nil
	}
	vals := make([]float64, len(in))
	for i, x := range in {
		vals[i] = float64(x)
	}
	res := s.Varying(vals, 1)
	out := make([]float32, len(res))
	for i, x := range res {
		out[i] = float32(x)
	}
	return out
}
