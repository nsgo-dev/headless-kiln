package sceneexportcamera

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportusd"
)

// prepareComposition checks the composition options and finds what the root prim's variant sets hold, before it is opened with them: the longest LOD chain among tops' rigid meshes and the variants of opts.USDVariants, which must pair with b.
func (s *usdStage) prepareComposition(tops []*sceneexportusd.UsdXform) error {
	for _, l := range s.opts.USDLayers {
		if !slices.Contains(sceneexportusd.USDLayerParts, l) {
			return fmt.Errorf("scene: USD layer %q must be one of %s", l, strings.Join(sceneexportusd.USDLayerParts, ", "))
		}
	}
	c := &s.comp
	if s.opts.USDLODs {
		var walk func(x *sceneexportusd.UsdXform)
		walk = func(x *sceneexportusd.UsdXform) {
			for _, g := range x.Meshes {
				c.LodLevels = max(c.LodLevels, sceneexportusd.UsdLODLevels(g))
			}
			for _, k := range x.Children {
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
			if d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				switches = switches || sceneexportusd.UsdSwitches(&d.Parts[pi], &vd.Parts[pi])
			}
		}
	}
	if !switches {
		return nil
	}
	c.DrawIdx = map[*scenemodel.Drawable]int{}
	for i, d := range b.Drawables {
		c.DrawIdx[d] = i
	}
	used := map[string]bool{}
	names := make([]string, len(s.opts.USDVariants))
	for i, v := range s.opts.USDVariants {
		names[i] = scenecore.UniqueName(used, sceneexportusd.UsdIdent(v.Name), "variant")
	}
	c.VarNames = append([]string{scenecore.UniqueName(used, "default", "default")}, names...)
	c.VarMats = map[sceneexportusd.UsdVarMatKey]int{}
	c.BindSeen = map[string]bool{}
	return nil
}

// variantSetMeta is the root prim's metadata selecting and listing its variant sets.
func (s *usdStage) variantSetMeta() []string {
	c := &s.comp
	var sets, sel []string
	if c.LodLevels > 1 {
		sets = append(sets, `"lod"`)
		sel = append(sel, `    string lod = "LOD0"`)
	}
	if len(c.VarNames) > 0 {
		sets = append(sets, `"materialVariant"`)
		sel = append(sel, fmt.Sprintf("    string materialVariant = %q", c.VarNames[0]))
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
	if len(c.VarNames) == 0 {
		return key
	}
	di, ok := c.DrawIdx[d]
	for v, vr := range s.opts.USDVariants {
		t := mi
		if ok {
			if vp := &vr.Built.Drawables[di].Parts[pi]; sceneexportusd.UsdSwitches(&d.Parts[pi], vp) {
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
	k := sceneexportusd.UsdVarMatKey{Variant: v, Id: vp.MaterialID}
	if i, ok := c.VarMats[k]; ok {
		return i
	}
	name := vp.Material.Name
	if name == "" {
		name = vp.MaterialExportName()
	}
	name = scenecore.UniqueName(s.matUsed, sceneexportusd.UsdIdent(name), "material_"+strconv.Itoa(len(s.mats)+1))
	c.VarMats[k] = len(s.mats)
	s.mats = append(s.mats, sceneexportusd.UsdMaterial{Id: vp.MaterialID, Name: name, Mat: &vp.Material})
	return len(s.mats) - 1
}

// switched reports whether some variant binds another material than key's own.
func (s *usdStage) switched(key []int) bool {
	return slices.ContainsFunc(key[1:], func(t int) bool { return t != key[0] })
}

// addVariantBinding records that the materialVariant set binds prim, once whatever LOD level wrote it.
func (s *usdStage) addVariantBinding(prim string, key []int) {
	c := &s.comp
	if c.BindSeen[prim] {
		return
	}
	c.BindSeen[prim] = true
	c.Binds = append(c.Binds, sceneexportusd.UsdVarBind{Segs: s.relSegs(prim), Key: key})
}

// relSegs is the names of the prims from below the root down to path.
func (s *usdStage) relSegs(path string) []string {
	rel := strings.TrimPrefix(strings.TrimPrefix(path, "/"+s.root), "/")
	if rel == "" {
		return nil
	}
	return strings.Split(rel, "/")
}

// lodLevel is g drawing level k of its parts' LOD chains, the coarsest level of a shorter chain and the part itself without one.
func (s *usdStage) lodLevel(g sceneexportusd.UsdGeom, k int) sceneexportusd.UsdGeom {
	d := *g.D
	d.Parts = slices.Clone(g.D.Parts)
	for _, pi := range g.Parts {
		p := &d.Parts[pi]
		if n := len(p.LODs); n > 0 {
			lv := p.LODs[min(k, n-1)]
			p.Mesh, p.VertexColors = lv.Mesh, lv.VertexColors
		}
		p.LODs = nil
	}
	if i, ok := s.comp.DrawIdx[g.D]; ok {
		s.comp.DrawIdx[&d] = i
	}
	return sceneexportusd.UsdGeom{D: &d, Parts: g.Parts}
}

func (s *usdStage) writeOverBody(o *sceneexportusd.UsdOver) {
	for _, w := range o.Writes {
		w()
	}
	for _, k := range o.Kids {
		s.open("over", k.Name)
		s.writeOverBody(k)
		s.close()
	}
}

// writeVariantSet writes the variant set name with the variants names, what variant k writes added to its root by fill.
func (s *usdStage) writeVariantSet(name string, names []string, fill func(k int, root *sceneexportusd.UsdOver)) {
	s.buf.WriteByte('\n')
	s.Line("variantSet %q = {", name)
	s.depth++
	for k, n := range names {
		root := &sceneexportusd.UsdOver{}
		fill(k, root)
		s.Line("%q {", n)
		s.depth++
		s.writeOverBody(root)
		s.depth--
		s.Line("}")
	}
	s.depth--
	s.Line("}")
}

// writeVariantSets writes the root prim's variant sets: lod, each level defining the LOD meshes writeXform left out, and materialVariant, binding the materials each variant switches, the default variant the scene's own.
func (s *usdStage) writeVariantSets() {
	c := &s.comp
	if c.LodLevels > 1 {
		names := make([]string, c.LodLevels)
		for k := range names {
			names[k] = "LOD" + strconv.Itoa(k)
		}
		s.writeVariantSet("lod", names, func(k int, root *sceneexportusd.UsdOver) {
			for _, lg := range c.LodGeoms {
				g := lg.G
				if k > 0 {
					g = s.lodLevel(lg.G, k)
				}
				o := root.At(s.relSegs(lg.Parent))
				o.Writes = append(o.Writes, func() {
					// The finest level counts the triangles the layer draws.
					tris := s.tris
					s.writeMesh(g, lg.Parent, lg.Name, nil, "")
					if k > 0 {
						s.tris = tris
					}
				})
			}
		})
	}
	if len(c.VarNames) > 0 {
		s.writeVariantSet("materialVariant", c.VarNames, func(k int, root *sceneexportusd.UsdOver) {
			for _, b := range c.Binds {
				mi := b.Key[k]
				o := root.At(b.Segs)
				o.Writes = append(o.Writes, func() {
					s.Line("rel material:binding = </%s/Materials/%s>", s.root, s.mats[mi].Name)
				})
			}
		})
	}
}

// splitLayers splits the layer in buf, whose parts end at sec, into a root layer and a sublayer per part opts.USDLayers names, each writing over the root prim the root layer defines. It returns the root layer and the sublayers to write beside it.
func (s *usdStage) splitLayers(sec sceneexportusd.UsdSections) ([]byte, []sceneexportmesh.MeshFile) {
	stem := s.opts.Sidecar
	if stem == "" {
		stem = "scene"
	}
	data := s.buf.Bytes()
	parts := map[string][]byte{
		sceneexportusd.USDLayerGeometry:  data[sec.Body:sec.Geometry],
		sceneexportusd.USDLayerMaterials: data[sec.Geometry:sec.Materials],
	}
	var kept []byte
	var subs []string
	var files []sceneexportmesh.MeshFile
	for _, part := range sceneexportusd.USDLayerParts {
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
		files = append(files, sceneexportmesh.MeshFile{Name: name, Data: l.Bytes()})
	}
	var root bytes.Buffer
	s.writeHeader(&root, subs)
	root.Write(data[sec.Header:sec.Body])
	root.Write(kept)
	root.WriteString("}\n")
	return root.Bytes(), files
}
