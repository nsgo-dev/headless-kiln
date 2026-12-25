package sceneimport

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// The ways BlendOptions.PointCloud draws a point cloud object.
const (
	PointCloudPoints  = "points"
	PointCloudSpheres = "spheres"
)

// ixPoints is a point cloud drawn as glTF points, or curves drawn as glTF lines: each point's position, its colour (nil for none) and its custom attributes, the radius among them, and for curves the pairs of points each line joins and the number of curves.
type ixPoints struct {
	name   string
	pos    [][3]float64
	col    [][4]float64
	custom []ixCustom
	lines  []uint32
	curves int
}

// builtPoints is a point cloud, or curves, the builder placed on node, which ConvertBlend writes as a POINTS, or LINES, primitive of the node's glTF mesh.
type builtPoints struct {
	node *scene3d.Node
	name string
	pts  *ixPoints
}

// pointCloud makes the drawable of point cloud pc of object o, the object's own or one its Geometry Nodes modifier makes. Blender's glTF exporter writes a point cloud as an empty node; kiln writes its points as a POINTS primitive, or, with BlendOptions.PointCloud spheres, each point as a sphere of its radius, a mesh drawn with the object's materials. Either way every point attribute is written as a custom attribute named in upper case with an underscore before it, the radius as _RADIUS, as Blender's exporter writes a mesh's underscore attributes; the points carry as COLOR_0 the colour attribute the object's material reads, else the first, and spheres the colour attribute the material reads. It returns false when no point has a finite position (finitePoints).
func (bi *blendImport) pointCloud(o *blend.Object, pc *blend.PointCloud) (ixDraw, bool) {
	for _, md := range o.Modifiers {
		if md.Viewport && pc == o.PointCloud {
			bi.bd.drop("modifier", o.Name, fmt.Sprintf("the %s modifier %q is not evaluated on a point cloud; the points are read without it", md.Kind, md.Name))
		}
	}
	for _, a := range pc.Attributes {
		if a.Type == "string" {
			bi.bd.drop("attribute", o.Name, fmt.Sprintf("the string attribute %s is left out: glTF has no type for it", a.Name))
		}
	}
	pc = bi.finitePoints(o, pc)
	if len(pc.Positions) == 0 {
		return ixDraw{}, false
	}
	m := pointMesh(pc)
	if bi.spheres {
		return bi.meshDraw(o, sphereMesh(m, pc.Radius)), true
	}
	if slices.ContainsFunc(o.Materials, func(mt *blend.Material) bool { return mt != nil }) {
		// NSGo Game draws glTF points with their material, but kiln writes the points itself (addPointPrimitives) and leaves materials out.
		bi.bd.drop("material", o.Name, "the point cloud's material is left out of its glTF points; -point-cloud spheres draws the points as spheres with it")
	}
	return ixDraw{points: bi.glPoints(o, m)}, true
}

// glPoints returns the vertices of m, the points of object o, as glTF points or lines write them: their positions, the colour attribute o's material reads, else the first, as their colour, and their custom attributes.
func (bi *blendImport) glPoints(o *blend.Object, m *blend.Mesh) *ixPoints {
	ip := &ixPoints{name: m.Name, pos: make([][3]float64, len(m.Positions))}
	for i, p := range m.Positions {
		ip.pos[i] = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
	}
	var col *blend.ColorAttribute
	if len(m.Colors) > 0 {
		col = &m.Colors[0]
		if name, ok := bi.vertexColor(o.Materials); ok && name != "" {
			for i := range m.Colors {
				if m.Colors[i].Name == name {
					col = &m.Colors[i]
				}
			}
		}
	}
	if col != nil {
		ip.col = make([][4]float64, len(col.Data))
		for i, c := range col.Data {
			ip.col[i] = [4]float64{float64(c[0]), float64(c[1]), float64(c[2]), float64(c[3])}
		}
	}
	for _, c := range bi.customAttributes(o, m) {
		ip.custom = append(ip.custom, ixCustom{name: c.name, format: c.format, comps: c.comps, data: c.values})
	}
	return ip
}

// pointMesh returns point cloud pc as a mesh of vertices alone: its positions, its colour attributes per vertex, and its radius and other attributes as point attributes whose names start with an underscore, which customAttributes writes. String attributes, and attributes whose names start with a dot, which are Blender's own, are left out.
func pointMesh(pc *blend.PointCloud) *blend.Mesh {
	m := &blend.Mesh{Name: pc.Name, Positions: pc.Positions, Materials: pc.Materials}
	m.Attributes = append(m.Attributes, blend.Attribute{Name: "_radius", Domain: "point", Type: "float", Components: 1, Values: pc.Radius})
	for _, a := range pc.Attributes {
		if strings.HasPrefix(a.Name, ".") || a.Type == "string" {
			continue
		}
		if (a.Type == "byte_color" || a.Type == "float_color") && len(a.Values) == 4*len(pc.Positions) {
			c := blend.ColorAttribute{Name: a.Name, Data: make([][4]float32, len(pc.Positions))}
			for i := range c.Data {
				c.Data[i] = [4]float32(a.Values[i*4 : i*4+4])
			}
			m.Colors = append(m.Colors, c)
		}
		if !strings.HasPrefix(a.Name, "_") {
			a.Name = "_" + a.Name
		}
		m.Attributes = append(m.Attributes, a)
	}
	return m
}

// sphereMesh returns the mesh of points m with each point made a sphere of its radius, an icosahedron subdivided once into 80 triangles, its vertices carrying the point's colours and attributes: -point-cloud spheres draws points as shaded spheres, as Cycles renders a point cloud, for viewers that draw glTF points flat or at one size.
func sphereMesh(m *blend.Mesh, radius []float32) *blend.Mesh {
	verts, tris := icosphere()
	nv := len(verts)
	out := &blend.Mesh{Name: m.Name, Materials: m.Materials, Positions: make([][3]float32, 0, len(m.Positions)*nv)}
	out.FaceOffsets = make([]int32, 0, len(m.Positions)*len(tris)+1)
	out.CornerVerts = make([]int32, 0, len(m.Positions)*len(tris)*3)
	for i, p := range m.Positions {
		r := radius[i]
		base := int32(len(out.Positions))
		for _, v := range verts {
			out.Positions = append(out.Positions, [3]float32{p[0] + r*v[0], p[1] + r*v[1], p[2] + r*v[2]})
		}
		for _, t := range tris {
			out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
			out.CornerVerts = append(out.CornerVerts, base+t[0], base+t[1], base+t[2])
		}
	}
	out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	for _, a := range m.Attributes {
		b := a
		if a.Components > 0 {
			b.Values = make([]float32, 0, len(a.Values)*nv)
			for i := range m.Positions {
				for range nv {
					b.Values = append(b.Values, a.Values[i*a.Components:(i+1)*a.Components]...)
				}
			}
		}
		out.Attributes = append(out.Attributes, b)
	}
	for _, c := range m.Colors {
		d := blend.ColorAttribute{Name: c.Name, Data: make([][4]float32, 0, len(c.Data)*nv)}
		for _, x := range c.Data {
			for range nv {
				d.Data = append(d.Data, x)
			}
		}
		out.Colors = append(out.Colors, d)
	}
	return out
}

// icosphere returns the unit sphere sphereMesh draws a point as: a regular icosahedron subdivided once, its triangles counter-clockwise seen from outside.
func icosphere() ([][3]float32, [][3]int32) {
	g := float32((1 + math.Sqrt(5)) / 2)
	verts := [][3]float32{{-1, g, 0}, {1, g, 0}, {-1, -g, 0}, {1, -g, 0}, {0, -1, g}, {0, 1, g}, {0, -1, -g}, {0, 1, -g}, {g, 0, -1}, {g, 0, 1}, {-g, 0, -1}, {-g, 0, 1}}
	tris := [][3]int32{{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11}, {1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8}, {3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9}, {4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1}}
	unit := func(v [3]float32) [3]float32 {
		l := float32(math.Sqrt(float64(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])))
		return [3]float32{v[0] / l, v[1] / l, v[2] / l}
	}
	for i := range verts {
		verts[i] = unit(verts[i])
	}
	mids := map[[2]int32]int32{}
	mid := func(a, b int32) int32 {
		k := [2]int32{min(a, b), max(a, b)}
		if i, ok := mids[k]; ok {
			return i
		}
		va, vb := verts[a], verts[b]
		verts = append(verts, unit([3]float32{va[0] + vb[0], va[1] + vb[1], va[2] + vb[2]}))
		mids[k] = int32(len(verts) - 1)
		return mids[k]
	}
	var out [][3]int32
	for _, t := range tris {
		ab, bc, ca := mid(t[0], t[1]), mid(t[1], t[2]), mid(t[2], t[0])
		out = append(out, [3]int32{t[0], ab, ca}, [3]int32{t[1], bc, ab}, [3]int32{t[2], ca, bc}, [3]int32{ab, bc, ca})
	}
	return verts, out
}

// addPointPrimitives works around ExportGLB's point clouds and lines: ExportGLB writes them from nsgo-game#4867 on (https://github.com/nsgo-dev/nsgo-game/issues/4867), but a scenemodel.PointCloudDrawable or LineDrawable built outside scenemodel cannot carry a material ID, so ExportGLB gives each its own copy of a material (scenemodel.PointCloudDrawable's hasMaterialID and materialID are unexported, pkg/scenemodel/point_cloud.go:50, and LineDrawable's, lines.go:39), and, every cloud then having a material of its own, copies of one cloud no longer share a mesh (exportExtraPrimitivesMesh, export_glb_points_lines.go:31). Drop it, writing the points and lines through Built.PointClouds and Built.Lines with their materials, once a built drawable can name a material ID.
//
// addPointPrimitives gives each node of pts, in a GLB scenemodel.ExportGLB wrote, a mesh of one POINTS primitive (mode 0) holding its points, or for curves one LINES primitive (mode 1) joining them by its indices: POSITION in glTF's frame, which point turns them to, COLOR_0 when they have colours, and their custom attributes. The exporter writes a node by its name, so each point cloud's nodes are found as the nodes of their name without a mesh; a point cloud whose name another such node shares is reported and left out. Copies of one point cloud share one mesh. In a GLB of several glTF scenes, the nodes are looked for among scope, those of the scene pts was built for.
func addPointPrimitives(glb []byte, pts []builtPoints, point func([3]float64) math3d.Vec3, scope map[int]bool) ([]byte, []Drop, error) {
	if len(pts) == 0 {
		return glb, nil, nil
	}
	g, err := splitGLB(glb)
	if err != nil {
		return nil, nil, err
	}
	var nodes, buffers []map[string]json.RawMessage
	var meshes, accessors, views []json.RawMessage
	for key, dst := range map[string]any{"nodes": &nodes, "buffers": &buffers, "meshes": &meshes, "accessors": &accessors, "bufferViews": &views} {
		if raw, ok := g.doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, nil, fmt.Errorf("GLB %s: %w", key, err)
			}
		}
	}
	free := map[string][]int{}
	for i, n := range nodes {
		var name string
		if _, ok := n["mesh"]; ok || scope != nil && !scope[i] || json.Unmarshal(n["name"], &name) != nil {
			continue
		}
		free[name] = append(free[name], i)
	}
	var names []string
	byName := map[string][]builtPoints{}
	for _, p := range pts {
		if byName[p.name] == nil {
			names = append(names, p.name)
		}
		byName[p.name] = append(byName[p.name], p)
	}
	bin := g.bin
	// failed is the first error of marshalling a part of the document, such as a bound that is not finite.
	var failed error
	marshal := func(v any) json.RawMessage {
		raw, err := json.Marshal(v)
		if err != nil && failed == nil {
			failed = err
		}
		return raw
	}
	addView := func(data []byte, target int) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		views = append(views, marshal(map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(data), "target": target}))
		bin = append(bin, data...)
		return len(views) - 1
	}
	// accessorTypes holds the glTF type of each width customAttributes gives an attribute: one to four components, or 16 for a 4x4 matrix, which ExportGLB writes on a mesh as a MAT4 too.
	accessorTypes := map[int]string{1: "SCALAR", 2: "VEC2", 3: "VEC3", 4: "VEC4", 16: "MAT4"}
	addFloats := func(vals []float32, comps int, bounds bool) int {
		data := make([]byte, 0, 4*len(vals))
		for _, v := range vals {
			data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
		}
		a := map[string]any{"bufferView": addView(data, 34962), "componentType": 5126, "count": len(vals) / comps, "type": accessorTypes[comps]}
		if bounds {
			lo, hi := slices.Clone(vals[:comps]), slices.Clone(vals[:comps])
			for i, v := range vals {
				lo[i%comps], hi[i%comps] = min(lo[i%comps], v), max(hi[i%comps], v)
			}
			a["min"], a["max"] = lo, hi
		}
		accessors = append(accessors, marshal(a))
		return len(accessors) - 1
	}
	addUnorm16 := func(vals []float32, comps int) int {
		data := make([]byte, 0, 2*len(vals))
		for _, v := range vals {
			data = binary.LittleEndian.AppendUint16(data, uint16(math.Round(float64(max(0, min(1, v)))*65535)))
		}
		accessors = append(accessors, marshal(map[string]any{"bufferView": addView(data, 34962), "componentType": 5123, "normalized": true, "count": len(vals) / comps, "type": accessorTypes[comps]}))
		return len(accessors) - 1
	}
	meshOf := map[*ixPoints]int{}
	mesh := func(p *ixPoints) int {
		if i, ok := meshOf[p]; ok {
			return i
		}
		pos := make([]float32, 0, 3*len(p.pos))
		for _, q := range p.pos {
			v := point(q)
			pos = append(pos, v.X, v.Y, v.Z)
		}
		attrs := map[string]int{"POSITION": addFloats(pos, 3, true)}
		if p.col != nil {
			col := make([]float32, 0, 4*len(p.col))
			for _, c := range p.col {
				col = append(col, float32(c[0]), float32(c[1]), float32(c[2]), float32(c[3]))
			}
			attrs["COLOR_0"] = addFloats(col, 4, false)
		}
		for _, c := range p.custom {
			if c.format == render3d.VertexAttributeUnorm16 {
				attrs[c.name] = addUnorm16(c.data, c.comps)
			} else {
				attrs[c.name] = addFloats(c.data, c.comps, false)
			}
		}
		prim := map[string]any{"attributes": attrs, "mode": 0}
		if p.lines != nil {
			data := make([]byte, 0, 4*len(p.lines))
			for _, i := range p.lines {
				data = binary.LittleEndian.AppendUint32(data, i)
			}
			accessors = append(accessors, marshal(map[string]any{"bufferView": addView(data, 34963), "componentType": 5125, "count": len(p.lines), "type": "SCALAR"}))
			prim["indices"], prim["mode"] = len(accessors)-1, 1
		}
		meshes = append(meshes, marshal(map[string]any{"name": p.name, "primitives": []any{prim}}))
		meshOf[p] = len(meshes) - 1
		return meshOf[p]
	}
	var drops []Drop
	for _, name := range names {
		want, got := byName[name], free[name]
		if len(got) != len(want) {
			kind, what := "point_cloud", "the point cloud is"
			if want[0].pts.lines != nil {
				kind, what = "curves", "the curves are"
			}
			drops = append(drops, Drop{Kind: kind, Target: name, Detail: what + " left out of the GLB: another node there has its name"})
			continue
		}
		for k, p := range want {
			i := mesh(p.pts)
			if failed != nil {
				return nil, nil, fmt.Errorf("the points or curves of %s: %w", name, failed)
			}
			nodes[got[k]]["mesh"] = marshal(i)
		}
	}
	if len(meshOf) == 0 {
		return glb, drops, nil
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	if len(buffers) == 0 {
		buffers = []map[string]json.RawMessage{{}}
	}
	buffers[0]["byteLength"] = marshal(len(bin))
	for key, v := range map[string]any{"nodes": nodes, "buffers": buffers, "meshes": meshes, "accessors": accessors, "bufferViews": views} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, nil, err
		}
		g.doc[key] = raw
	}
	g.bin = bin
	out, err := g.join()
	return out, drops, err
}

// glbChunks is a GLB split into its JSON document, its binary chunk (nil for none) and any chunks after them.
type glbChunks struct {
	doc  map[string]json.RawMessage
	bin  []byte
	rest []glbChunk
}

type glbChunk struct {
	typ  uint32
	data []byte
}

const (
	glbMagic     = 0x46546C67
	glbChunkJSON = 0x4E4F534A
	glbChunkBIN  = 0x004E4942
)

func splitGLB(glb []byte) (*glbChunks, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb) != glbMagic {
		return nil, errors.New("not a GLB")
	}
	g := &glbChunks{}
	for i, off := 0, 12; off+8 <= len(glb); i++ {
		n, typ := int(binary.LittleEndian.Uint32(glb[off:])), binary.LittleEndian.Uint32(glb[off+4:])
		if off+8+n > len(glb) {
			return nil, errors.New("truncated GLB chunk")
		}
		data := glb[off+8 : off+8+n]
		off += 8 + n
		switch {
		case i == 0 && typ == glbChunkJSON:
			if err := json.Unmarshal(data, &g.doc); err != nil {
				return nil, err
			}
		case i == 0:
			return nil, errors.New("GLB has no JSON chunk first")
		case i == 1 && typ == glbChunkBIN:
			g.bin = slices.Clone(data)
		default:
			g.rest = append(g.rest, glbChunk{typ, data})
		}
	}
	if g.doc == nil {
		return nil, errors.New("GLB has no JSON chunk")
	}
	return g, nil
}

func (g *glbChunks) join() ([]byte, error) {
	js, err := json.Marshal(g.doc)
	if err != nil {
		return nil, err
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	out := binary.LittleEndian.AppendUint32(nil, glbMagic)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, 0)
	chunk := func(typ uint32, data []byte) {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(data)))
		out = binary.LittleEndian.AppendUint32(out, typ)
		out = append(out, data...)
	}
	chunk(glbChunkJSON, js)
	if g.bin != nil {
		chunk(glbChunkBIN, g.bin)
	}
	for _, c := range g.rest {
		chunk(c.typ, c.data)
	}
	binary.LittleEndian.PutUint32(out[8:], uint32(len(out)))
	return out, nil
}
