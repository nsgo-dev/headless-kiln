package blendgpmod

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendmod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// weighted are the modifiers that weigh each point by the vertex group their influence names; the others note that they leave it out.
var weighted = map[string]bool{
	"greasepencillattice":         true,
	"greasepencilhook":            true,
	"greasepencilarmature":        true,
	"greasepencilshrinkwrap":      true,
	"greasepencilweightproximity": true,
	"greasepencilweightangle":     true,
}

// invertVertexGroup is the influence flag that inverts the vertex group's weights.
const invertVertexGroup = 1 << 6

// weights returns each point of stroke s's weight in the vertex group md's influence names, nil when it names none and every point takes the modifier fully. A point outside the group, or every point when the drawing has no such group, weighs 0; inverting the group weighs each point one less its weight.
func (e *Eval) weights(md blend.Modifier, s *blend.Stroke) []float64 {
	inf := md.Value.Sub("influence")
	name := inf.String("vertex_group_name")
	if name == "" {
		return nil
	}
	g := slices.Index(e.Drawing.VertexGroups, name)
	out := make([]float64, len(s.Positions))
	for p := range out {
		if g >= 0 && p < len(s.Weights) {
			for _, w := range s.Weights[p] {
				if w.Group == g {
					out[p] = float64(w.Weight)
				}
			}
		}
		if inf.Int("flag")&invertVertexGroup != 0 {
			out[p] = 1 - out[p]
		}
	}
	return out
}

// deformed moves the points of every stroke md lets in by fn, applied to the stroke's positions as a mesh's in the object's space, and blends each point back towards where it was by its vertex group weight.
func deformed(e *Eval, md blend.Modifier, fn func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error)) error {
	for _, i := range e.Strokes(md) {
		s := &e.Drawing.Strokes[i]
		out, err := fn(e.Object, &blend.Mesh{Name: e.Object.Name, Positions: s.Positions}, md)
		if err != nil {
			return err
		}
		w := e.weights(md, s)
		ps := make([][3]float32, len(s.Positions))
		for p, q := range out.Positions {
			ps[p] = q
			if w != nil {
				for k := range 3 {
					ps[p][k] = s.Positions[p][k] + (q[k]-s.Positions[p][k])*float32(w[p])
				}
			}
		}
		s.Positions = ps
	}
	return nil
}

// lattice is the Lattice modifier, as blendmod.Lattice deforms a mesh, by the strength and the vertex group weight.
func lattice(e *Eval, md blend.Modifier) error {
	return deformed(e, md, blendmod.Lattice)
}

// hook is the Hook modifier, as blendmod.Hook moves a mesh's vertices, every point hooked, by the strength, the falloff and the vertex group weight.
func hook(e *Eval, md blend.Modifier) error {
	if md.Value.Int("flag")&1 != 0 {
		e.Note("the Hook modifier %s measures its falloff in the object's space; Blender's Uniform Falloff measures it in the hook's", md.Name)
	}
	return deformed(e, md, blendmod.Hook)
}

// Armature deform flags (GreasePencilArmatureModifierData.deformflag).
const (
	armatureGroups   = 1 << 0
	armatureEnvelope = 1 << 1
	armatureVolume   = 1 << 2
)

// armature is the Armature modifier with vertex groups: every point moves by the weighted mean of how the deforming bones it is weighted to have moved from rest to pose (each bone's pose matrix after the inverse of its rest one, in the armature's space), its weights over those bones' groups normalised, a point weighted to none staying put; then the influence's vertex group blends it back by its weight.
func armature(e *Eval, md blend.Modifier) error {
	v := md.Value
	flag := v.Int("deformflag")
	if flag&armatureEnvelope != 0 {
		return unsupported("deforming by bone envelopes")
	}
	if flag&armatureVolume != 0 {
		return unsupported("preserving volume")
	}
	ob := md.Objects["object"]
	if ob == nil || ob.Armature == nil || flag&armatureGroups == 0 {
		return nil
	}
	inv, ok := e.Object.World.Inverse()
	if !ok {
		return errors.New("the object's transform cannot be inverted")
	}
	armInv, ok := ob.World.Inverse()
	if !ok {
		return errors.New("the armature's transform cannot be inverted")
	}
	pose := map[string]polymesh.Mat4{}
	for _, pc := range ob.Value.Get("pose").List("chanbase") {
		var m polymesh.Mat4
		copy(m[:], pc.Floats("pose_mat"))
		pose[pc.String("name")] = m
	}
	// bones holds, for each vertex group of the drawing that names a deforming bone, how the bone moves points in the object's space.
	bones := map[int]polymesh.Mat4{}
	for _, b := range ob.Armature.Bones {
		g := slices.Index(e.Drawing.VertexGroups, b.Name)
		if !b.Deform || g < 0 {
			continue
		}
		p, ok := pose[b.Name]
		if !ok {
			return fmt.Errorf("the bone %q is not in %s's pose", b.Name, ob.Name)
		}
		rest, ok := b.Rest.Inverse()
		if !ok {
			return fmt.Errorf("the rest transform of bone %q cannot be inverted", b.Name)
		}
		bones[g] = inv.Mul(ob.World).Mul(p).Mul(rest).Mul(armInv).Mul(e.Object.World)
	}
	for _, i := range e.Strokes(md) {
		s := &e.Drawing.Strokes[i]
		mask := e.weights(md, s)
		for p, x := range s.Positions {
			if p >= len(s.Weights) {
				break
			}
			var sum [3]float64
			total := 0.0
			for _, w := range s.Weights[p] {
				m, ok := bones[w.Group]
				if !ok || w.Weight <= 0 {
					continue
				}
				q := m.Point([3]float64{float64(x[0]), float64(x[1]), float64(x[2])})
				for k := range 3 {
					sum[k] += float64(w.Weight) * q[k]
				}
				total += float64(w.Weight)
			}
			if total == 0 {
				continue
			}
			f := 1.0
			if mask != nil {
				f = mask[p]
			}
			for k := range 3 {
				s.Positions[p][k] = float32(float64(x[k]) + (sum[k]/total-float64(x[k]))*f)
			}
		}
	}
	return nil
}

// shrinkwrap is the Shrinkwrap modifier, as blendmod.Wrap moves a mesh's vertices, the points of each stroke moved as the vertices of a mesh with no faces, so a projection along the normals leaves them put. Blender then smooths the wrapped strokes by the smooth factor, 0.05 by default, in a way kiln does not match, which is noted and left out.
func shrinkwrap(e *Eval, md blend.Modifier) error {
	v := md.Value
	set := blendmod.ShrinkwrapSettings{
		Target: md.Objects["target"], Aux: md.Objects["aux_target"], Read: md.ReadMesh,
		Kind: v.Int("shrink_type"), Opts: v.Int("shrink_opts"), Mode: v.Int("shrink_mode"), Axis: v.Int("proj_axis"), Subsurf: v.Int("subsurf_levels"),
		Offset: v.Float("keep_dist"), Limit: v.Float("proj_limit"),
	}
	err := deformed(e, md, func(o *blend.Object, m *blend.Mesh, _ blend.Modifier) (*blend.Mesh, error) {
		return blendmod.Wrap(o, m, set)
	})
	if err != nil {
		return err
	}
	if v.Float("smooth_factor") > 0 && v.Int("smooth_step") > 0 {
		e.Note("the Shrinkwrap modifier %s leaves out its smoothing after wrapping", md.Name)
	}
	return nil
}
