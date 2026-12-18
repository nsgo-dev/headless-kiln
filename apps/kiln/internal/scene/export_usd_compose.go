package scene

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// USDVariant is one variant of the materialVariant set EncodeUSDA writes (SolidOptions.USDVariants): Built is the scene exported again with the variant's materials, as a model's KHR_materials_variants variant selects them, so its drawables and parts pair one to one with the exported scene's.
type USDVariant struct {
	Name  string
	Built *scenemodel.Built
}

// The parts of a USD stage SolidOptions.USDLayers splits into sublayers, in the order the root layer lists them.
const (
	USDLayerGeometry  = "geometry"
	USDLayerMaterials = "materials"
)

// USDLayerParts lists the parts SolidOptions.USDLayers takes.
var USDLayerParts = []string{USDLayerGeometry, USDLayerMaterials}

// usdComposition is what the variant sets of a layer need: the drawables' indices, which pair them with each variant's scene; the variant names, the default first; the materials interned from the variants' scenes; the bindings a variant switches; and the LOD chain the lod variant set writes.
type usdComposition struct {
	drawIdx   map[*scenemodel.Drawable]int
	varNames  []string
	varMats   map[usdVarMatKey]int
	binds     []usdVarBind
	bindSeen  map[string]bool
	lodLevels int
	lodGeoms  []usdLODGeom
}

type usdVarMatKey struct {
	variant int
	id      uint32
}

// usdVarBind is a material binding a variant switches: the prim's path below the root, and its binding key (bindKey).
type usdVarBind struct {
	segs []string
	key  []int
}

// usdLODGeom is a mesh whose levels the lod variant set writes as the prim name under parent.
type usdLODGeom struct {
	g            usdGeom
	parent, name string
}

// usdSections are where the parts of a layer end in usdStage.buf: the metadata, the root prim's opening, its geometry and variant sets, and its Materials scope.
type usdSections struct {
	header, body, geometry, materials int
}

// prepareComposition checks the composition options and finds what the root prim's variant sets hold, before it is opened with them: the longest LOD chain among tops' rigid meshes and the variants of opts.USDVariants, which must pair with b.
func (s *usdStage) prepareComposition(tops []*usdXform) error {
	for _, l := range s.opts.USDLayers {
		if !slices.Contains(USDLayerParts, l) {
			return fmt.Errorf("scene: USD layer %q must be one of %s", l, strings.Join(USDLayerParts, ", "))
		}
	}
	c := &s.comp
	if s.opts.USDLODs {
		var walk func(x *usdXform)
		walk = func(x *usdXform) {
			for _, g := range x.meshes {
				c.lodLevels = max(c.lodLevels, usdLODLevels(g))
			}
			for _, k := range x.children {
				walk(k)
			}
		}
		for _, x := range tops {
			walk(x)
		}
	}
	if len(s.opts.USDVariants) == 0 {
		return nil
	}
	b := s.b
	switches := false
	for _, v := range s.opts.USDVariants {
		vb := v.Built
		if vb == nil || len(vb.Drawables) != len(b.Drawables) {
			n := 0
			if vb != nil {
				n = len(vb.Drawables)
			}
			return fmt.Errorf("scene: USD variant %q draws %d drawables, the exported scene %d", v.Name, n, len(b.Drawables))
		}
		for i, d := range b.Drawables {
			vd := vb.Drawables[i]
			if d == nil || vd == nil {
				if (d == nil) != (vd == nil) {
					return fmt.Errorf("scene: USD variant %q does not pair with the exported scene at drawable %d", v.Name, i)
				}
				continue
			}
			if len(vd.Parts) != len(d.Parts) {
				return fmt.Errorf("scene: USD variant %q: %s has %d parts, the exported scene's %d", v.Name, d.Object, len(vd.Parts), len(d.Parts))
			}
			if d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				switches = switches || usdSwitches(&d.Parts[pi], &vd.Parts[pi])
			}
		}
	}
	if !switches {
		return nil
	}
	c.drawIdx = map[*scenemodel.Drawable]int{}
	for i, d := range b.Drawables {
		c.drawIdx[d] = i
	}
	used := map[string]bool{}
	names := make([]string, len(s.opts.USDVariants))
	for i, v := range s.opts.USDVariants {
		names[i] = uniqueName(used, usdIdent(v.Name), "variant")
	}
	c.varNames = append([]string{uniqueName(used, "default", "default")}, names...)
	c.varMats = map[usdVarMatKey]int{}
	c.bindSeen = map[string]bool{}
	return nil
}

// usdSwitches reports whether variant part vp draws another material than p, which it pairs with. Materials are told apart by the name the exporter gives them.
func usdSwitches(p, vp *scenemodel.Part) bool {
	return p.MaterialExportName() != vp.MaterialExportName()
}

// variantSetMeta is the root prim's metadata selecting and listing its variant sets.
func (s *usdStage) variantSetMeta() []string {
	c := &s.comp
	var sets, sel []string
	if c.lodLevels > 1 {
		sets = append(sets, `"lod"`)
		sel = append(sel, `    string lod = "LOD0"`)
	}
	if len(c.varNames) > 0 {
		sets = append(sets, `"materialVariant"`)
		sel = append(sel, fmt.Sprintf("    string materialVariant = %q", c.varNames[0]))
	}
	if len(sets) == 0 {
		return nil
	}
	meta := append([]string{"variants = {"}, sel...)
	return append(meta, "}", "prepend variantSets = ["+strings.Join(sets, ", ")+"]")
}

// bindKey is what the faces of part pi of d bind to: its material mi and, under the variants, the material each variant switches it to, mi where it leaves it.
func (s *usdStage) bindKey(d *scenemodel.Drawable, pi, mi int) []int {
	c := &s.comp
	key := []int{mi}
	if len(c.varNames) == 0 {
		return key
	}
	di, ok := c.drawIdx[d]
	for v, vr := range s.opts.USDVariants {
		t := mi
		if ok {
			if vp := &vr.Built.Drawables[di].Parts[pi]; usdSwitches(&d.Parts[pi], vp) {
				t = s.variantMaterial(v, vp)
			}
		}
		key = append(key, t)
	}
	return key
}

// variantMaterial interns the material of part vp of variant v's scene and returns its index.
func (s *usdStage) variantMaterial(v int, vp *scenemodel.Part) int {
	c := &s.comp
	k := usdVarMatKey{v, vp.MaterialID}
	if i, ok := c.varMats[k]; ok {
		return i
	}
	name := vp.Material.Name
	if name == "" {
		name = vp.MaterialExportName()
	}
	name = uniqueName(s.matUsed, usdIdent(name), "material_"+strconv.Itoa(len(s.mats)+1))
	c.varMats[k] = len(s.mats)
	s.mats = append(s.mats, usdMaterial{id: vp.MaterialID, name: name, mat: &vp.Material})
	return len(s.mats) - 1
}

// switched reports whether some variant binds another material than key's own.
func (s *usdStage) switched(key []int) bool {
	return slices.ContainsFunc(key[1:], func(t int) bool { return t != key[0] })
}

// addVariantBinding records that the materialVariant set binds prim, once whatever LOD level wrote it.
func (s *usdStage) addVariantBinding(prim string, key []int) {
	c := &s.comp
	if c.bindSeen[prim] {
		return
	}
	c.bindSeen[prim] = true
	c.binds = append(c.binds, usdVarBind{segs: s.relSegs(prim), key: key})
}

// relSegs is the names of the prims from below the root down to path.
func (s *usdStage) relSegs(path string) []string {
	rel := strings.TrimPrefix(strings.TrimPrefix(path, "/"+s.root), "/")
	if rel == "" {
		return nil
	}
	return strings.Split(rel, "/")
}

// usdLODLevels is the length of the longest LOD chain among g's parts, 1 when it has none or morph targets, whose levels carry none.
func usdLODLevels(g usdGeom) int {
	if g.d.MorphTargetNames() != nil {
		return 1
	}
	n := 1
	for _, pi := range g.parts {
		n = max(n, len(g.d.Parts[pi].LODs))
	}
	return n
}

// lodLevel is g drawing level k of its parts' LOD chains, the coarsest level of a shorter chain and the part itself without one.
func (s *usdStage) lodLevel(g usdGeom, k int) usdGeom {
	d := *g.d
	d.Parts = slices.Clone(g.d.Parts)
	for _, pi := range g.parts {
		p := &d.Parts[pi]
		if n := len(p.LODs); n > 0 {
			lv := p.LODs[min(k, n-1)]
			p.Mesh, p.VertexColors = lv.Mesh, lv.VertexColors
		}
		p.LODs = nil
	}
	if i, ok := s.comp.drawIdx[g.d]; ok {
		s.comp.drawIdx[&d] = i
	}
	return usdGeom{d: &d, parts: g.parts}
}

// usdOver is a prim a variant writes over, by name below its parent, with what the variant writes in it.
type usdOver struct {
	name   string
	kids   []*usdOver
	writes []func()
}

// at returns the prim segs names below o, adding the prims it lacks.
func (o *usdOver) at(segs []string) *usdOver {
	for _, seg := range segs {
		i := slices.IndexFunc(o.kids, func(k *usdOver) bool { return k.name == seg })
		if i < 0 {
			i = len(o.kids)
			o.kids = append(o.kids, &usdOver{name: seg})
		}
		o = o.kids[i]
	}
	return o
}

func (s *usdStage) writeOverBody(o *usdOver) {
	for _, w := range o.writes {
		w()
	}
	for _, k := range o.kids {
		s.open("over", k.name)
		s.writeOverBody(k)
		s.close()
	}
}

// writeVariantSet writes the variant set name with the variants names, what variant k writes added to its root by fill.
func (s *usdStage) writeVariantSet(name string, names []string, fill func(k int, root *usdOver)) {
	s.buf.WriteByte('\n')
	s.line("variantSet %q = {", name)
	s.depth++
	for k, n := range names {
		root := &usdOver{}
		fill(k, root)
		s.line("%q {", n)
		s.depth++
		s.writeOverBody(root)
		s.depth--
		s.line("}")
	}
	s.depth--
	s.line("}")
}

// writeVariantSets writes the root prim's variant sets: lod, each level defining the LOD meshes writeXform left out, and materialVariant, binding the materials each variant switches, the default variant the scene's own.
func (s *usdStage) writeVariantSets() {
	c := &s.comp
	if c.lodLevels > 1 {
		names := make([]string, c.lodLevels)
		for k := range names {
			names[k] = "LOD" + strconv.Itoa(k)
		}
		s.writeVariantSet("lod", names, func(k int, root *usdOver) {
			for _, lg := range c.lodGeoms {
				g := lg.g
				if k > 0 {
					g = s.lodLevel(lg.g, k)
				}
				o := root.at(s.relSegs(lg.parent))
				o.writes = append(o.writes, func() {
					// The finest level counts the triangles the layer draws.
					tris := s.tris
					s.writeMesh(g, lg.parent, lg.name, nil, "")
					if k > 0 {
						s.tris = tris
					}
				})
			}
		})
	}
	if len(c.varNames) > 0 {
		s.writeVariantSet("materialVariant", c.varNames, func(k int, root *usdOver) {
			for _, b := range c.binds {
				mi := b.key[k]
				o := root.at(b.segs)
				o.writes = append(o.writes, func() {
					s.line("rel material:binding = </%s/Materials/%s>", s.root, s.mats[mi].name)
				})
			}
		})
	}
}

// splitLayers splits the layer in buf, whose parts end at sec, into a root layer and a sublayer per part opts.USDLayers names, each writing over the root prim the root layer defines. It returns the root layer and the sublayers to write beside it.
func (s *usdStage) splitLayers(sec usdSections) ([]byte, []MeshFile) {
	stem := s.opts.Sidecar
	if stem == "" {
		stem = "scene"
	}
	data := s.buf.Bytes()
	parts := map[string][]byte{
		USDLayerGeometry:  data[sec.body:sec.geometry],
		USDLayerMaterials: data[sec.geometry:sec.materials],
	}
	var kept []byte
	var subs []string
	var files []MeshFile
	for _, part := range USDLayerParts {
		if !slices.Contains(s.opts.USDLayers, part) {
			kept = append(kept, parts[part]...)
			continue
		}
		name := stem + "." + part + ".usda"
		subs = append(subs, "./"+name)
		var l bytes.Buffer
		s.writeHeader(&l, nil)
		fmt.Fprintf(&l, "\nover %q\n{\n", s.root)
		l.Write(parts[part])
		l.WriteString("}\n")
		files = append(files, MeshFile{Name: name, Data: l.Bytes()})
	}
	var root bytes.Buffer
	s.writeHeader(&root, subs)
	root.Write(data[sec.header:sec.body])
	root.Write(kept)
	root.WriteString("}\n")
	return root.Bytes(), files
}
