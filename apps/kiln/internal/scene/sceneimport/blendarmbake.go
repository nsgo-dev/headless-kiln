package sceneimport

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendmod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// armatureBake is a mesh object whose deform modifiers come after the Armature modifier that skins it: pre is its mesh as the modifiers before the Armature modifier leave it, mods the modifiers after it, armature the Armature modifier's name and deform the deform modifiers' names.
type armatureBake struct {
	pre      *blend.Mesh
	mods     []blend.Modifier
	armature string
	deform   []string
}

// deformsAfterArmature says whether a modifier of kind moves the vertices of the mesh it is given, which Blender does to the posed mesh when it comes after the Armature modifier: the deform modifiers of blendmod.Modifiers and the Displace modifier.
func deformsAfterArmature(kind string) bool {
	_, ok := blendmod.Modifiers[kind]
	return ok || kind == "displace"
}

// skinningArmature is the index in mods of the first Armature modifier on in the viewport that names an armature with joints, which skins the mesh, or -1 for none.
func (bi *blendImport) skinningArmature(mods []blend.Modifier) int {
	for i, md := range mods {
		a := md.Objects["object"]
		if md.Viewport && md.Kind == "armature" && a != nil && a.Armature != nil && bi.joints[a] != nil {
			return i
		}
	}
	return -1
}

// afterArmature handles the deform modifiers that come after mesh object o's Armature modifier mods[0], pre being the mesh the modifiers before it leave: Blender deforms the posed mesh with them, where the skin kiln writes is the rest mesh deformed by them, as Blender's glTF exporter writes it. With -pose current bakeArmatures poses the mesh as Blender does; otherwise each is reported.
func (bi *blendImport) afterArmature(o *blend.Object, pre *blend.Mesh, mods []blend.Modifier) {
	b := armatureBake{pre: pre, mods: mods[1:], armature: mods[0].Name}
	for _, md := range b.mods {
		if md.Viewport && md.Kind != "armature" && deformsAfterArmature(md.Kind) && blendModifiers[md.Kind] != nil {
			b.deform = append(b.deform, md.Name)
		}
	}
	if len(b.deform) == 0 {
		return
	}
	if bi.current {
		bi.armatureBakes[o] = b
		return
	}
	for _, name := range b.deform {
		bi.bd.drop("modifier", o.Name, fmt.Sprintf("the modifier %q comes after the Armature modifier %q, so Blender deforms the posed mesh with it; the skin is the rest mesh deformed by it, as Blender's glTF exporter writes it, and -pose current bakes the posed mesh as Blender shows it", name, b.armature))
	}
}

// bakeArmatures draws each mesh object of armatureBakes as Blender shows it at the frame read: the mesh the modifiers before its Armature modifier leave, skinned by the joints as the pose places them, then run through the modifiers after it in the object's space, written unskinned; this is reported, as clips no longer move it. A mesh with shape keys, which the bake does not mix in, or whose modifiers change over time, keeps its skin and is reported.
func (bi *blendImport) bakeArmatures() {
	if len(bi.armatureBakes) == 0 {
		return
	}
	worlds := ixWorlds(bi.ix.roots)
	for _, o := range bi.sc.Objects {
		b, ok := bi.armatureBakes[o]
		n, old := bi.nodes[o], bi.draws[o]
		if !ok || n == nil || old.skin == nil {
			continue
		}
		list := `"` + strings.Join(b.deform, `", "`) + `"`
		why := ""
		switch {
		case len(b.pre.ShapeKeys) > 1:
			why = "its shape keys, which the bake does not mix in"
		case slices.ContainsFunc(bi.sims, func(s simAnim) bool { return s.o == o }):
			why = "modifiers that change over time"
		}
		if why != "" {
			bi.bd.drop("modifier", o.Name, fmt.Sprintf("the modifiers %s come after the Armature modifier %q, so Blender deforms the posed mesh with them; the mesh has %s, so it is not baked posed, and its skin is the rest mesh deformed by them", list, b.armature, why))
			continue
		}
		sk := bi.skin(o, b.pre)
		if sk == nil {
			continue
		}
		at := slices.IndexFunc(n.draws, func(d ixDraw) bool { return d.mesh == old.mesh })
		if at < 0 {
			continue
		}
		toNode, ok := worlds[n].Inverse()
		if !ok {
			continue
		}
		posed := *b.pre
		posed.Positions = make([][3]float32, len(b.pre.Positions))
		for v, p := range b.pre.Positions {
			posed.Positions[v] = p
			if v >= len(sk.weights) || len(sk.weights[v]) == 0 {
				continue
			}
			q := sk.bind.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
			var acc [3]float64
			total := 0.0
			for _, x := range sk.weights[v] {
				r := worlds[sk.joints[x.joint]].Mul(sk.ibm[x.joint]).Point(q)
				for k := range 3 {
					acc[k] += x.weight * r[k]
				}
				total += x.weight
			}
			for k := range 3 {
				acc[k] /= total
			}
			l := toNode.Point(acc)
			posed.Positions[v] = [3]float32{float32(l[0]), float32(l[1]), float32(l[2])}
		}
		baked := bi.modifiedFrom(o, bi.at, reportNothing, false, &posed, b.mods)
		bi.unskinned[o] = true
		d := bi.meshDraw(o, baked)
		n.draws[at] = d
		bi.draws[o] = d
		bi.bd.drop("modifier", o.Name, fmt.Sprintf("the modifiers %s come after the Armature modifier %q, so Blender deforms the posed mesh with them; the mesh is baked as Blender shows it at the frame read and written unskinned, so clips do not move it", list, b.armature))
	}
}

// ixWorlds is the world matrix of every node below roots.
func ixWorlds(roots []*ixNode) map[*ixNode]polymesh.Mat4 {
	out := map[*ixNode]polymesh.Mat4{}
	var walk func(n *ixNode, parent polymesh.Mat4)
	walk = func(n *ixNode, parent polymesh.Mat4) {
		w := parent.Mul(n.m)
		out[n] = w
		for _, k := range n.kids {
			walk(k, w)
		}
	}
	for _, r := range roots {
		walk(r, polymesh.Identity())
	}
	return out
}
