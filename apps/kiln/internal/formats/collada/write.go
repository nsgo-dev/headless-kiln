package collada

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Write writes s as a Collada 1.4.1 document that Read reads back to the same scene: s.Meter and s.UpAxis as asset/unit and up_axis, s.Tool as the authoring tool, every node with its local matrix (type JOINT when Node.Joint is set), each instance's mesh as a geometry of one triangles element per group, or a polylist where Group.Faces has quads or n-gons, with per-vertex positions, normals, every set of texture coordinates and colours, its materials bound by symbol, a skin as a skin controller of identity bind shape, a morph as a NORMALIZED morph controller of absolute target geometries (the skin deforming the morph when an instance has both), each material as a common-profile effect (see writeEffect) with its maps as images named by Texture.File, and each clip as an animation_clip of the nodes' matrices and the morphs' weights at its times, linearly interpolated. Ids are made from names; the same scene always gives the same bytes.
func Write(s *Scene) ([]byte, error) {
	if s == nil {
		return nil, errors.New("collada: nil scene")
	}
	w := &writer{
		sc:        s,
		b:         &bytes.Buffer{},
		used:      map[string]bool{},
		nodeIDs:   map[*Node]string{},
		meshIDs:   map[*Mesh]string{},
		images:    map[string]string{},
		morphSrcs: map[*Morph][]string{},
	}
	return w.write()
}

type writer struct {
	sc   *Scene
	b    *bytes.Buffer
	used map[string]bool
	// nodeIDs, meshIDs and matIDs are the ids given to the scene's nodes, meshes and materials.
	nodeIDs map[*Node]string
	meshIDs map[*Mesh]string
	matIDs  []string
	// images maps an image file to the id of its image element.
	images map[string]string
	// morphSrcs lists, per morph, the MORPH_WEIGHT sources of the controllers written for it, which its weight channels key.
	morphSrcs map[*Morph][]string
	// ctrls holds the controller each instance is drawn through, "" for a plain geometry.
	ctrls map[*Instance]string
	// skeleton maps each instance with a skin to its skeleton roots' ids.
	skeleton map[*Instance][]string
	// targetIDs lists, per morphed instance, the geometry of each of its morph targets.
	targetIDs map[*Instance][]string
}

// id returns a unique NCName id made from base. Ids it makes never hold a dot, so the ids of an element's sources and arrays, its id and a dotted suffix (partID), cannot meet another element's.
func (w *writer) id(base string) string {
	var sb strings.Builder
	for i, r := range base {
		ok := r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f && r != 0xfffd
		if i > 0 {
			ok = ok || r == '-' || r >= '0' && r <= '9'
		}
		if ok {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('_')
		}
	}
	s := sb.String()
	if s == "" {
		s = "id"
	}
	out := s
	for n := 2; w.used[out]; n++ {
		out = s + "-" + strconv.Itoa(n)
	}
	w.used[out] = true
	return out
}

// partID returns the id of a part of the element id, such as its positions source.
func partID(id, part string) string { return id + "." + part }

func (w *writer) line(depth int, format string, args ...any) {
	for range depth {
		w.b.WriteString("  ")
	}
	fmt.Fprintf(w.b, format, args...)
	w.b.WriteByte('\n')
}

// esc escapes s for an attribute value or element text.
func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// num formats v as the shortest decimal that reads back to it, as float32 when v is one, so values that came from float32 data stay short.
func num(v float64) string {
	if v == 0 {
		return "0"
	}
	if float64(float32(v)) == v {
		return strconv.FormatFloat(v, 'g', -1, 32)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func nums(vs ...float64) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = num(v)
	}
	return strings.Join(parts, " ")
}

// rows lists m row by row, as Collada's matrix and float4x4 values are written.
func rows(m polymesh.Mat4) string {
	var r [16]float64
	for row := range 4 {
		for col := range 4 {
			r[row*4+col] = m[col*4+row]
		}
	}
	return nums(r[:]...)
}

func (w *writer) write() ([]byte, error) {
	sc := w.sc
	nodes, err := w.collect()
	if err != nil {
		return nil, err
	}
	w.line(0, `<?xml version="1.0" encoding="utf-8"?>`)
	w.line(0, `<COLLADA xmlns="http://www.collada.org/2005/11/COLLADASchema" version="1.4.1">`)
	w.line(1, `<asset>`)
	tool := sc.Tool
	if tool == "" {
		tool = "kiln"
	}
	w.line(2, `<contributor><authoring_tool>%s</authoring_tool></contributor>`, esc(tool))
	// The schema requires both dates; a fixed one keeps the document the same from run to run.
	w.line(2, `<created>1970-01-01T00:00:00Z</created>`)
	w.line(2, `<modified>1970-01-01T00:00:00Z</modified>`)
	meter := sc.Meter
	if meter <= 0 || math.IsNaN(meter) || math.IsInf(meter, 0) {
		meter = 1
	}
	w.line(2, `<unit name="%s" meter="%s"/>`, unitName(meter), num(meter))
	up := strings.ToUpper(sc.UpAxis)
	if up != "X" && up != "Z" {
		up = "Y"
	}
	w.line(2, `<up_axis>%s_UP</up_axis>`, up)
	w.line(1, `</asset>`)
	w.writeImages()
	w.writeEffects()
	w.writeGeometries(nodes)
	w.writeControllers(nodes)
	w.writeAnimations()
	w.line(1, `<library_visual_scenes>`)
	vs := w.id("Scene")
	w.line(2, `<visual_scene id="%s" name="Scene">`, vs)
	for _, n := range sc.Roots {
		w.writeNode(n, 3)
	}
	w.line(2, `</visual_scene>`)
	w.line(1, `</library_visual_scenes>`)
	w.line(1, `<scene><instance_visual_scene url="#%s"/></scene>`, vs)
	w.line(0, `</COLLADA>`)
	return w.b.Bytes(), nil
}

func unitName(meter float64) string {
	switch meter {
	case 1:
		return "meter"
	case 0.01:
		return "centimeter"
	case 0.001:
		return "millimeter"
	case 0.0254:
		return "inch"
	}
	return "unit"
}

// collect gives every node, mesh and material its id, in document order, and returns the nodes depth first; it refuses a scene whose instances bind a material past Scene.Materials or whose skin names a joint that is not one of its nodes.
func (w *writer) collect() ([]*Node, error) {
	var nodes []*Node
	var walk func(n *Node, depth int) error
	walk = func(n *Node, depth int) error {
		if n == nil {
			return errors.New("collada: nil node")
		}
		if depth > maxDepth {
			return fmt.Errorf("collada: the node hierarchy is deeper than %d", maxDepth)
		}
		if _, dup := w.nodeIDs[n]; dup {
			return fmt.Errorf("collada: node %s is in the scene twice", n.Name)
		}
		name := n.Name
		if name == "" {
			name = "node"
		}
		w.nodeIDs[n] = w.id(name)
		nodes = append(nodes, n)
		for _, c := range n.Children {
			if err := walk(c, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	for _, n := range w.sc.Roots {
		if err := walk(n, 0); err != nil {
			return nil, err
		}
	}
	for _, m := range w.sc.Materials {
		if m == nil {
			return nil, errors.New("collada: nil material")
		}
		name := m.Name
		if name == "" {
			name = "material"
		}
		w.matIDs = append(w.matIDs, w.id(name))
	}
	for _, n := range nodes {
		for _, in := range n.Instances {
			if in == nil || in.Mesh == nil {
				return nil, fmt.Errorf("collada: node %s instances no mesh", n.Name)
			}
			for _, mi := range in.Materials {
				if mi >= len(w.sc.Materials) {
					return nil, fmt.Errorf("collada: node %s binds material %d of %d", n.Name, mi, len(w.sc.Materials))
				}
			}
			if in.Skin != nil {
				for _, j := range in.Skin.Joints {
					if _, ok := w.nodeIDs[j]; !ok {
						return nil, fmt.Errorf("collada: skin %s names a joint that is not a node of the scene", in.Skin.Name)
					}
				}
				if len(in.Skin.InverseBind) != len(in.Skin.Joints) {
					return nil, fmt.Errorf("collada: skin %s has %d inverse bind matrices for %d joints", in.Skin.Name, len(in.Skin.InverseBind), len(in.Skin.Joints))
				}
			}
			if _, ok := w.meshIDs[in.Mesh]; !ok {
				name := in.Mesh.Name
				if name == "" {
					name = n.Name
				}
				w.meshIDs[in.Mesh] = w.id(name + "-mesh")
			}
		}
	}
	return nodes, nil
}

// image returns the id of the image element of file, adding it the first time.
func (w *writer) image(file string) string {
	if id, ok := w.images[file]; ok {
		return id
	}
	base := file
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	id := w.id(base)
	w.images[file] = id
	return id
}

// fileURI escapes each segment of a slash-separated path for an init_from URI, which Read unescapes.
func fileURI(file string) string {
	seg := strings.Split(file, "/")
	for i, s := range seg {
		seg[i] = url.PathEscape(s)
	}
	return strings.Join(seg, "/")
}

func (w *writer) writeImages() {
	var files []string
	seen := map[string]bool{}
	for _, m := range w.sc.Materials {
		for _, t := range []*Texture{m.BaseColorMap, m.EmissiveMap, m.NormalMap} {
			if t != nil && t.File != "" && !seen[t.File] {
				seen[t.File] = true
				files = append(files, t.File)
			}
		}
	}
	if len(files) == 0 {
		return
	}
	w.line(1, `<library_images>`)
	for _, f := range files {
		id := w.image(f)
		w.line(2, `<image id="%s" name="%s"><init_from>%s</init_from></image>`, id, id, esc(fileURI(f)))
	}
	w.line(1, `</library_images>`)
}

// shininessFor returns the Blinn-Phong exponent Read maps back to roughness r, (2/n+2)^¼ = r, written as the 0 to 1 glossiness Read scales by 128 when the exponent is at most 1. It keeps 12 significant digits, so writing the roughness Read gives back yields the same exponent: math.Pow rounds the last bits differently on amd64 and arm64, and the round trip through it is not exact at full precision.
func shininessFor(r float64) float64 {
	r = math.Max(r, 0.01)
	n := 2/math.Pow(r, 4) - 2
	if n <= 1 {
		n /= 128
	}
	n, _ = strconv.ParseFloat(strconv.FormatFloat(n, 'g', 12, 64), 64)
	return n
}

// writeEffects writes an effect and a material for each of the scene's materials: a constant (emission) effect for an unlit one, else a lambert for roughness 1 and a blinn with a white specular and the shininess shininessFor gives for any other; the base colour or map as diffuse, the emissive colour or map as emission, opacity below 1 as transparency, the base colour map's alpha as the transparent texture with AlphaFromMap, and the normal map and double-sidedness in extra techniques (OpenCOLLADA's bump, Google Earth's double_sided) as Read reads them. Metallic has no common-profile slot and is left out.
func (w *writer) writeEffects() {
	if len(w.sc.Materials) == 0 {
		return
	}
	fxIDs := make([]string, len(w.sc.Materials))
	w.line(1, `<library_effects>`)
	for i, m := range w.sc.Materials {
		fxIDs[i] = partID(w.matIDs[i], "effect")
		w.writeEffect(fxIDs[i], m)
	}
	w.line(1, `</library_effects>`)
	w.line(1, `<library_materials>`)
	for i, m := range w.sc.Materials {
		w.line(2, `<material id="%s" name="%s"><instance_effect url="#%s"/></material>`, w.matIDs[i], esc(m.Name), fxIDs[i])
	}
	w.line(1, `</library_materials>`)
}

func (w *writer) writeEffect(id string, m *Material) {
	w.line(2, `<effect id="%s">`, id)
	w.line(3, `<profile_COMMON>`)
	samplers := map[string]string{}
	for _, t := range []*Texture{m.BaseColorMap, m.EmissiveMap, m.NormalMap} {
		if t == nil || t.File == "" {
			continue
		}
		if _, ok := samplers[t.File]; ok {
			continue
		}
		img := w.image(t.File)
		surf, smp := partID(img, "surface"), partID(img, "sampler")
		w.line(4, `<newparam sid="%s"><surface type="2D"><init_from>%s</init_from></surface></newparam>`, surf, img)
		w.line(4, `<newparam sid="%s"><sampler2D><source>%s</source></sampler2D></newparam>`, smp, surf)
		samplers[t.File] = smp
	}
	tex := func(t *Texture) string {
		uv := t.UVSet
		if uv == "" {
			uv = "UVMap"
		}
		p := t.Placement
		if p == nil {
			return fmt.Sprintf(`<texture texture="%s" texcoord="%s"/>`, samplers[t.File], esc(uv))
		}
		// The common profile has no transform of texture coordinates; Maya's, which other tools read too, turns about the middle of the image.
		off, turn := p.Offset, ""
		if p.Rotation != 0 {
			by := p.pivot()
			for i := range off {
				off[i] = math.Round((off[i]-by[i])*1e6) / 1e6
			}
			turn = fmt.Sprintf("<rotateUV>%s</rotateUV>", num(p.Rotation))
		}
		return fmt.Sprintf(`<texture texture="%s" texcoord="%s"><extra><technique profile="MAYA"><wrapU>TRUE</wrapU><wrapV>TRUE</wrapV><repeatU>%s</repeatU><repeatV>%s</repeatV><offsetU>%s</offsetU><offsetV>%s</offsetV>%s</technique></extra></texture>`,
			samplers[t.File], esc(uv), num(p.Scale[0]), num(p.Scale[1]), num(off[0]), num(off[1]), turn)
	}
	has := func(t *Texture) bool { return t != nil && t.File != "" }
	rgb := func(c [3]float64) string { return fmt.Sprintf(`<color>%s 1</color>`, nums(c[0], c[1], c[2])) }
	w.line(4, `<technique sid="common">`)
	shading := "lambert"
	switch {
	case m.Unlit:
		shading = "constant"
	case m.Roughness < 1:
		shading = "blinn"
	}
	w.line(5, `<%s>`, shading)
	if m.Unlit {
		if has(m.BaseColorMap) {
			w.line(6, `<emission>%s</emission>`, tex(m.BaseColorMap))
		} else {
			w.line(6, `<emission>%s</emission>`, rgb([3]float64{m.BaseColor[0], m.BaseColor[1], m.BaseColor[2]}))
		}
	} else {
		switch {
		case has(m.EmissiveMap):
			w.line(6, `<emission>%s</emission>`, tex(m.EmissiveMap))
		case m.Emissive != [3]float64{}:
			w.line(6, `<emission>%s</emission>`, rgb(m.Emissive))
		}
		if has(m.BaseColorMap) {
			w.line(6, `<diffuse>%s</diffuse>`, tex(m.BaseColorMap))
		} else {
			w.line(6, `<diffuse>%s</diffuse>`, rgb([3]float64{m.BaseColor[0], m.BaseColor[1], m.BaseColor[2]}))
		}
		if shading == "blinn" {
			w.line(6, `<specular><color>1 1 1 1</color></specular>`)
			w.line(6, `<shininess><float>%s</float></shininess>`, num(shininessFor(m.Roughness)))
		}
	}
	switch {
	case m.AlphaFromMap && has(m.BaseColorMap):
		w.line(6, `<transparent opaque="A_ONE">%s</transparent>`, tex(m.BaseColorMap))
	case m.BaseColor[3] < 1:
		w.line(6, `<transparent opaque="A_ONE"><color>1 1 1 1</color></transparent>`)
		w.line(6, `<transparency><float>%s</float></transparency>`, num(math.Max(m.BaseColor[3], 0)))
	}
	w.line(5, `</%s>`, shading)
	if has(m.NormalMap) || m.DoubleSided {
		w.line(5, `<extra>`)
		if has(m.NormalMap) {
			w.line(6, `<technique profile="OpenCOLLADA3dsMax"><bump bumptype="NORMALMAP">%s</bump></technique>`, tex(m.NormalMap))
		}
		if m.DoubleSided {
			w.line(6, `<technique profile="GOOGLEEARTH"><double_sided>1</double_sided></technique>`)
		}
		w.line(5, `</extra>`)
	}
	w.line(4, `</technique>`)
	w.line(3, `</profile_COMMON>`)
	w.line(2, `</effect>`)
}

// floatSource writes a source of count elements of the named params, one value each, read from vals.
func (w *writer) floatSource(depth int, id string, vals []float64, params ...string) {
	stride := len(params)
	arr := partID(id, "array")
	w.line(depth, `<source id="%s">`, id)
	w.line(depth+1, `<float_array id="%s" count="%d">%s</float_array>`, arr, len(vals), nums(vals...))
	w.line(depth+1, `<technique_common>`)
	w.line(depth+2, `<accessor source="#%s" count="%d" stride="%d">`, arr, len(vals)/stride, stride)
	for _, p := range params {
		w.line(depth+3, `<param name="%s" type="float"/>`, p)
	}
	w.line(depth+2, `</accessor>`)
	w.line(depth+1, `</technique_common>`)
	w.line(depth, `</source>`)
}

// matrixSource writes a source of float4x4 matrices.
func (w *writer) matrixSource(depth int, id string, ms []polymesh.Mat4) {
	var vals []string
	for _, m := range ms {
		vals = append(vals, rows(m))
	}
	arr := partID(id, "array")
	w.line(depth, `<source id="%s">`, id)
	w.line(depth+1, `<float_array id="%s" count="%d">%s</float_array>`, arr, 16*len(ms), strings.Join(vals, " "))
	w.line(depth+1, `<technique_common><accessor source="#%s" count="%d" stride="16"><param name="TRANSFORM" type="float4x4"/></accessor></technique_common>`, arr, len(ms))
	w.line(depth, `</source>`)
}

// nameSource writes a source of names of the given array kind (Name_array or IDREF_array) and param.
func (w *writer) nameSource(depth int, id, kind, param, typ string, names []string) {
	arr := partID(id, "array")
	w.line(depth, `<source id="%s">`, id)
	w.line(depth+1, `<%s id="%s" count="%d">%s</%s>`, kind, arr, len(names), strings.Join(names, " "), kind)
	w.line(depth+1, `<technique_common><accessor source="#%s" count="%d" stride="1"><param name="%s" type="%s"/></accessor></technique_common>`, arr, len(names), param, typ)
	w.line(depth, `</source>`)
}

// meshOrder lists the scene's meshes, and the morph target geometries each instance needs, in the order their nodes and instances come.
func (w *writer) meshOrder(nodes []*Node) []*Mesh {
	var out []*Mesh
	seen := map[*Mesh]bool{}
	for _, n := range nodes {
		for _, in := range n.Instances {
			if !seen[in.Mesh] {
				seen[in.Mesh] = true
				out = append(out, in.Mesh)
			}
		}
	}
	return out
}

func (w *writer) writeGeometries(nodes []*Node) {
	meshes := w.meshOrder(nodes)
	if len(meshes) == 0 {
		return
	}
	w.line(1, `<library_geometries>`)
	for _, m := range meshes {
		w.writeMesh(w.meshIDs[m], m.Name, m, nil, true)
	}
	// A morphed instance's targets are geometries of their own, which its morph controller names; writeControllers gives them their ids.
	w.targetIDs = map[*Instance][]string{}
	for _, n := range nodes {
		for _, in := range n.Instances {
			if in.Morph == nil {
				continue
			}
			var ids []string
			for ti, name := range in.Morph.Targets {
				id := w.id(w.meshIDs[in.Mesh] + "-" + name)
				var t *Target
				if ti < len(in.Mesh.Targets) {
					t = &in.Mesh.Targets[ti]
				}
				w.writeMesh(id, name, in.Mesh, t, false)
				ids = append(ids, id)
			}
			w.targetIDs[in] = ids
		}
	}
	w.line(1, `</library_geometries>`)
}

// writeMesh writes m as geometry id named name, one position per vertex; with t set, the positions and normals are m's moved by the target's offsets, as a NORMALIZED morph target's are, and the triangles are written without materials or other attributes.
func (w *writer) writeMesh(id, name string, m *Mesh, t *Target, full bool) {
	if name == "" {
		name = id
	}
	n := len(m.Positions)
	w.line(2, `<geometry id="%s" name="%s">`, id, esc(name))
	w.line(3, `<mesh>`)
	pos := make([]float64, 0, 3*n)
	for i, p := range m.Positions {
		if t != nil && i < len(t.Positions) {
			p = [3]float64{p[0] + t.Positions[i][0], p[1] + t.Positions[i][1], p[2] + t.Positions[i][2]}
		}
		pos = append(pos, p[:]...)
	}
	w.floatSource(4, partID(id, "positions"), pos, "X", "Y", "Z")
	hasN := len(m.Normals) == n && n > 0
	if t != nil && t.Normals == nil {
		hasN = false
	}
	if hasN {
		nrm := make([]float64, 0, 3*n)
		for i, v := range m.Normals {
			if t != nil && i < len(t.Normals) {
				v = [3]float64{v[0] + t.Normals[i][0], v[1] + t.Normals[i][1], v[2] + t.Normals[i][2]}
			}
			nrm = append(nrm, v[:]...)
		}
		w.floatSource(4, partID(id, "normals"), nrm, "X", "Y", "Z")
	}
	hasUV := full && len(m.UVs) == n && n > 0
	if hasUV {
		uv := make([]float64, 0, 2*n)
		for _, v := range m.UVs {
			uv = append(uv, v[:]...)
		}
		w.floatSource(4, partID(id, "map-0"), uv, "S", "T")
	}
	var more []UVSet
	for _, set := range m.MoreUVs {
		if !hasUV || len(set.UVs) != n {
			continue
		}
		more = append(more, set)
		uv := make([]float64, 0, 2*n)
		for _, v := range set.UVs {
			uv = append(uv, v[:]...)
		}
		w.floatSource(4, partID(id, "map-"+strconv.Itoa(len(more))), uv, "S", "T")
	}
	hasC := full && len(m.Colors) == n && n > 0
	if hasC {
		col := make([]float64, 0, 4*n)
		for _, v := range m.Colors {
			col = append(col, v[:]...)
		}
		w.floatSource(4, partID(id, "colors-0"), col, "R", "G", "B", "A")
	}
	w.line(4, `<vertices id="%s"><input semantic="POSITION" source="#%s"/></vertices>`, partID(id, "vertices"), partID(id, "positions"))
	at := make([]math3d.Vec3, n)
	for i, p := range m.Positions {
		at[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	prim := func(symbol string, g Group) {
		if len(g.Indices) < 3 {
			return
		}
		mesh := render3d.Mesh{Positions: at, Indices: g.Indices[:len(g.Indices)/3*3], Faces: g.Faces}
		if symbol != "" {
			symbol = ` material="` + symbol + `"`
		}
		// Quads and n-gons are written as a polylist, which has a corner count for each.
		element := "triangles"
		var p, vcount strings.Builder
		faces := 0
		meshfaces.Each(&mesh, func(corners []uint32) {
			if faces > 0 {
				vcount.WriteByte(' ')
			}
			vcount.WriteString(strconv.Itoa(len(corners)))
			faces++
			if len(corners) > 3 {
				element = "polylist"
			}
			for _, v := range corners {
				if p.Len() > 0 {
					p.WriteByte(' ')
				}
				p.WriteString(strconv.FormatUint(uint64(v), 10))
			}
		})
		w.line(4, `<%s%s count="%d">`, element, symbol, faces)
		w.line(5, `<input semantic="VERTEX" source="#%s" offset="0"/>`, partID(id, "vertices"))
		if hasN {
			w.line(5, `<input semantic="NORMAL" source="#%s" offset="0"/>`, partID(id, "normals"))
		}
		if hasUV {
			w.line(5, `<input semantic="TEXCOORD" source="#%s" offset="0" set="%d"/>`, partID(id, "map-0"), m.UVSet)
		}
		for i, set := range more {
			w.line(5, `<input semantic="TEXCOORD" source="#%s" offset="0" set="%d"/>`, partID(id, "map-"+strconv.Itoa(i+1)), set.Set)
		}
		if hasC {
			w.line(5, `<input semantic="COLOR" source="#%s" offset="0" set="0"/>`, partID(id, "colors-0"))
		}
		if element == "polylist" {
			w.line(5, `<vcount>%s</vcount>`, vcount.String())
		}
		w.line(5, `<p>%s</p>`, p.String())
		w.line(4, `</%s>`, element)
	}
	if full {
		for gi, g := range m.Groups {
			prim(groupSymbol(gi), g)
		}
	} else {
		// A target's own faces are not drawn, so its triangles do for them.
		var all Group
		for _, g := range m.Groups {
			all.Indices = append(all.Indices, g.Indices[:len(g.Indices)/3*3]...)
		}
		prim("", all)
	}
	w.line(3, `</mesh>`)
	w.line(2, `</geometry>`)
}

// groupSymbol is the material symbol of a mesh's group gi, which an instance binds.
func groupSymbol(gi int) string { return "material-" + strconv.Itoa(gi) }

func (w *writer) writeControllers(nodes []*Node) {
	w.ctrls = map[*Instance]string{}
	w.skeleton = map[*Instance][]string{}
	deformed := false
	for _, n := range nodes {
		for _, in := range n.Instances {
			deformed = deformed || in.Skin != nil || in.Morph != nil
		}
	}
	if !deformed {
		return
	}
	root := map[*Node]*Node{}
	var mark func(n, top *Node)
	mark = func(n, top *Node) {
		root[n] = top
		for _, c := range n.Children {
			mark(c, top)
		}
	}
	for _, r := range w.sc.Roots {
		mark(r, r)
	}
	w.line(1, `<library_controllers>`)
	for _, n := range nodes {
		for _, in := range n.Instances {
			src := w.meshIDs[in.Mesh]
			if in.Morph != nil {
				src = w.writeMorph(in, src)
				w.ctrls[in] = src
			}
			if in.Skin != nil {
				w.ctrls[in] = w.writeSkin(in, src)
				var tops []string
				for _, j := range in.Skin.Joints {
					id := w.nodeIDs[root[j]]
					if !contains(tops, id) {
						tops = append(tops, id)
					}
				}
				w.skeleton[in] = tops
			}
		}
	}
	w.line(1, `</library_controllers>`)
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// writeMorph writes the morph controller of in over source src and returns its id.
func (w *writer) writeMorph(in *Instance, src string) string {
	mo := in.Morph
	name := mo.Name
	if name == "" {
		name = w.meshIDs[in.Mesh] + "-morph"
	}
	id := w.id(name)
	w.line(2, `<controller id="%s" name="%s">`, id, esc(name))
	w.line(3, `<morph source="#%s" method="NORMALIZED">`, src)
	ts, ws := partID(id, "targets"), partID(id, "weights")
	w.nameSource(4, ts, "IDREF_array", "IDREF", "IDREF", w.targetIDs[in])
	weights := make([]float64, len(mo.Targets))
	copy(weights, mo.Weights)
	w.floatSource(4, ws, weights, "MORPH_WEIGHT")
	w.line(4, `<targets><input semantic="MORPH_TARGET" source="#%s"/><input semantic="MORPH_WEIGHT" source="#%s"/></targets>`, ts, ws)
	w.line(3, `</morph>`)
	w.line(2, `</controller>`)
	w.morphSrcs[mo] = append(w.morphSrcs[mo], ws)
	return id
}

// writeSkin writes the skin controller of in over source src, of identity bind shape, its joints named by their nodes' sids, and returns its id.
func (w *writer) writeSkin(in *Instance, src string) string {
	sk := in.Skin
	name := sk.Name
	if name == "" {
		name = w.meshIDs[in.Mesh] + "-skin"
	}
	id := w.id(name)
	w.line(2, `<controller id="%s" name="%s">`, id, esc(name))
	w.line(3, `<skin source="#%s">`, src)
	w.line(4, `<bind_shape_matrix>%s</bind_shape_matrix>`, rows(polymesh.Identity()))
	joints := make([]string, len(sk.Joints))
	for i, j := range sk.Joints {
		joints[i] = w.nodeIDs[j]
	}
	js, bs, ws := partID(id, "joints"), partID(id, "bind_poses"), partID(id, "weights")
	w.nameSource(4, js, "Name_array", "JOINT", "name", joints)
	w.matrixSource(4, bs, sk.InverseBind)
	var weights []float64
	var vcount, v []string
	m := in.Mesh
	for i := range m.Positions {
		p := i
		if i < len(m.Points) {
			p = m.Points[i]
		}
		var inf []Influence
		if p >= 0 && p < len(sk.Weights) {
			inf = sk.Weights[p]
		}
		vcount = append(vcount, strconv.Itoa(len(inf)))
		for _, x := range inf {
			v = append(v, strconv.Itoa(x.Joint), strconv.Itoa(len(weights)))
			weights = append(weights, x.Weight)
		}
	}
	w.floatSource(4, ws, weights, "WEIGHT")
	w.line(4, `<joints><input semantic="JOINT" source="#%s"/><input semantic="INV_BIND_MATRIX" source="#%s"/></joints>`, js, bs)
	w.line(4, `<vertex_weights count="%d">`, len(m.Positions))
	w.line(5, `<input semantic="JOINT" source="#%s" offset="0"/>`, js)
	w.line(5, `<input semantic="WEIGHT" source="#%s" offset="1"/>`, ws)
	w.line(5, `<vcount>%s</vcount>`, strings.Join(vcount, " "))
	w.line(5, `<v>%s</v>`, strings.Join(v, " "))
	w.line(4, `</vertex_weights>`)
	w.line(3, `</skin>`)
	w.line(2, `</controller>`)
	return id
}

// writeAnimations writes each clip as an animation of one sub-animation per node matrix or morph weight it keys, and an animation_clip instancing it.
func (w *writer) writeAnimations() {
	type written struct {
		id, name   string
		start, end float64
	}
	var clips []written
	outer := w.b
	w.b = &bytes.Buffer{}
	for ci, c := range w.sc.Clips {
		if c == nil || len(c.Times) == 0 {
			continue
		}
		name := c.Name
		if name == "" {
			name = "clip_" + strconv.Itoa(ci+1)
		}
		var body []func(depth int)
		times := c.Times
		interp := make([]string, len(times))
		for i := range interp {
			interp[i] = "LINEAR"
		}
		sampler := func(depth int, id string, out func(id string), target string) {
			in, o, ip, smp := partID(id, "input"), partID(id, "output"), partID(id, "interpolation"), partID(id, "sampler")
			w.floatSource(depth, in, times, "TIME")
			out(o)
			w.nameSource(depth, ip, "Name_array", "INTERPOLATION", "name", interp)
			w.line(depth, `<sampler id="%s">`, smp)
			w.line(depth+1, `<input semantic="INPUT" source="#%s"/>`, in)
			w.line(depth+1, `<input semantic="OUTPUT" source="#%s"/>`, o)
			w.line(depth+1, `<input semantic="INTERPOLATION" source="#%s"/>`, ip)
			w.line(depth, `</sampler>`)
			w.line(depth, `<channel source="#%s" target="%s"/>`, smp, esc(target))
		}
		for _, ch := range c.Channels {
			nid, ok := w.nodeIDs[ch.Node]
			if !ok || len(ch.Matrices) != len(times) {
				continue
			}
			body = append(body, func(depth int) {
				id := w.id(name + "-" + nid)
				w.line(depth, `<animation id="%s">`, id)
				sampler(depth+1, id, func(oid string) { w.matrixSource(depth+1, oid, ch.Matrices) }, nid+"/transform")
				w.line(depth, `</animation>`)
			})
		}
		for _, wc := range c.Weights {
			if len(wc.Values) != len(times) || wc.Morph == nil {
				continue
			}
			for _, src := range w.morphSrcs[wc.Morph] {
				for ti := range wc.Morph.Targets {
					body = append(body, func(depth int) {
						id := w.id(name + "-" + src + "-" + strconv.Itoa(ti))
						vals := make([]float64, len(times))
						for k, vs := range wc.Values {
							if ti < len(vs) {
								vals[k] = vs[ti]
							}
						}
						w.line(depth, `<animation id="%s">`, id)
						sampler(depth+1, id, func(oid string) { w.floatSource(depth+1, oid, vals, "WEIGHT") }, fmt.Sprintf("%s(%d)", src, ti))
						w.line(depth, `</animation>`)
					})
				}
			}
		}
		if len(body) == 0 {
			continue
		}
		id := w.id(name)
		w.line(2, `<animation id="%s" name="%s">`, id, esc(name))
		for _, f := range body {
			f(3)
		}
		w.line(2, `</animation>`)
		clips = append(clips, written{id: id, name: name, start: times[0], end: times[len(times)-1]})
	}
	anims := w.b
	w.b = outer
	if len(clips) == 0 {
		return
	}
	w.line(1, `<library_animations>`)
	w.b.Write(anims.Bytes())
	w.line(1, `</library_animations>`)
	w.line(1, `<library_animation_clips>`)
	for _, c := range clips {
		w.line(2, `<animation_clip id="%s" name="%s" start="%s" end="%s"><instance_animation url="#%s"/></animation_clip>`, partID(c.id, "clip"), esc(c.name), num(c.start), num(c.end), c.id)
	}
	w.line(1, `</library_animation_clips>`)
}

func (w *writer) writeNode(n *Node, depth int) {
	id := w.nodeIDs[n]
	typ := "NODE"
	if n.Joint {
		typ = "JOINT"
	}
	w.line(depth, `<node id="%s" name="%s" sid="%s" type="%s">`, id, esc(n.Name), id, typ)
	w.line(depth+1, `<matrix sid="transform">%s</matrix>`, rows(n.Matrix))
	for _, in := range n.Instances {
		bind := func() {
			var bound []string
			for gi, g := range in.Mesh.Groups {
				if len(g.Indices) < 3 || gi >= len(in.Materials) || in.Materials[gi] < 0 {
					continue
				}
				var sets map[string]int
				if gi < len(in.UVSets) {
					sets = in.UVSets[gi]
				}
				if len(sets) == 0 {
					sets = map[string]int{"UVMap": in.Mesh.UVSet}
				}
				uvs := ""
				for _, name := range slices.Sorted(maps.Keys(sets)) {
					uvs += fmt.Sprintf(`<bind_vertex_input semantic="%s" input_semantic="TEXCOORD" input_set="%d"/>`, esc(name), sets[name])
				}
				bound = append(bound, fmt.Sprintf(`<instance_material symbol="%s" target="#%s">%s</instance_material>`, groupSymbol(gi), w.matIDs[in.Materials[gi]], uvs))
			}
			if len(bound) == 0 {
				return
			}
			w.line(depth+2, `<bind_material><technique_common>`)
			for _, b := range bound {
				w.line(depth+3, `%s`, b)
			}
			w.line(depth+2, `</technique_common></bind_material>`)
		}
		if c := w.ctrls[in]; c != "" {
			w.line(depth+1, `<instance_controller url="#%s">`, c)
			for _, s := range w.skeleton[in] {
				w.line(depth+2, `<skeleton>#%s</skeleton>`, s)
			}
			bind()
			w.line(depth+1, `</instance_controller>`)
			continue
		}
		w.line(depth+1, `<instance_geometry url="#%s">`, w.meshIDs[in.Mesh])
		bind()
		w.line(depth+1, `</instance_geometry>`)
	}
	for _, c := range n.Children {
		w.writeNode(c, depth+1)
	}
	w.line(depth, `</node>`)
}
