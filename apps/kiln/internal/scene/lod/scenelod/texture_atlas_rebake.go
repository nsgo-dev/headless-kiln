package scenelod

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rebakeDiagonal returns the diagonal of the bounds of src's vertices, at least 1e-3.
func RebakeDiagonal(src *scenemodel.Built) float64 {
	box := math3d.AABBEmpty()
	for _, d := range src.Drawables {
		for pi := range d.Parts {
			for _, v := range d.Parts[pi].Mesh.Positions {
				box = box.ExpandPoint(v)
			}
		}
	}
	return max(float64(box.Max.Sub(box.Min).Len()), 1e-3)
}

// sameSkeleton reports whether skins a and b move the same joint nodes with the same inverse bind matrices, so a vertex's joint indices mean the same under either.
func sameSkeleton(a, b *scenemodel.Skin) bool {
	if a == b {
		return true
	}
	if len(a.Joints) != len(b.Joints) || len(a.InverseBind) != len(b.InverseBind) {
		return false
	}
	for i := range a.Joints {
		if a.Joints[i] != b.Joints[i] {
			return false
		}
	}
	for i := range a.InverseBind {
		if !a.InverseBind[i].ApproxEqual(b.InverseBind[i], 1e-6) {
			return false
		}
	}
	return true
}

// joinSkinnedParts merges the skinned parts of visible, enabled glTF-skinned drawables that deform with the same skeleton and share a material, attributes and draw settings into one part on the first such drawable. A glTF skinned vertex lands where its joints put it whatever node draws it, so the parts concatenate in bind space untransformed, and the merged part keeps every vertex's joints and weights. Drawables left without parts leave the scene unless their node has children or is a joint.
func JoinSkinnedParts(b *scenemodel.Built) {
	if b == nil {
		return
	}
	type key struct {
		skin     *scenemodel.Skin
		matID    uint32
		attrs    MeshAttrs
		shadow   render3d.ShadowMode
		visRange render3d.VisibilityRange
		margin   float32
		skipOcc  bool
	}
	type partRef struct{ di, pi int }
	var reps []*scenemodel.Skin
	joints := map[*scene3d.Node]bool{}
	groups := map[key][]partRef{}
	var order []key
	grouped := LODGroupDrawables(b)
	for di, d := range b.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		for _, j := range d.Skin.Joints {
			joints[j] = true
		}
		if grouped[d] || d.Node == nil || d.Skin.WorldSpace || d.Skin.Drawable != nil || d.MorphTargetNames() != nil || !d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled() {
			continue
		}
		rep := d.Skin
		for _, r := range reps {
			if sameSkeleton(r, d.Skin) {
				rep = r
				break
			}
		}
		if rep == d.Skin {
			reps = append(reps, rep)
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin == nil || len(p.LODs) > 0 || p.Lightmap != nil || !scenecore2.SkinLengthsMatch(p) {
				continue
			}
			k := key{rep, p.MaterialID, PartAttrs(p), d.Shadow, d.VisibilityRange, d.ExtraCullMargin, d.SkipOcclusion}
			if _, ok := groups[k]; !ok {
				order = append(order, k)
			}
			groups[k] = append(groups[k], partRef{di, pi})
		}
	}

	removed := map[partRef]bool{}
	dirty := map[int]bool{}
	for _, k := range order {
		refs := groups[k]
		if len(refs) < 2 {
			continue
		}
		parts := make([]scenemodel.Part, len(refs))
		skin := &scenemodel.PartSkin{}
		for i, r := range refs {
			p := b.Drawables[r.di].Parts[r.pi]
			parts[i] = p
			skin.Joints = append(skin.Joints, p.Skin.Joints...)
			skin.Weights = append(skin.Weights, p.Skin.Weights...)
			if i > 0 {
				removed[r] = true
			}
		}
		merged := ConcatParts(parts)
		merged.Skin = skin
		dst := refs[0]
		b.Drawables[dst.di].Parts[dst.pi] = merged
		dirty[dst.di] = true
	}
	if len(dirty) == 0 {
		return
	}

	out := b.Drawables[:0]
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		kept := d.Parts[:0]
		for pi := range d.Parts {
			if !removed[partRef{di, pi}] {
				kept = append(kept, d.Parts[pi])
			}
		}
		if len(kept) == 0 {
			if d.Node != nil && len(d.Node.Children()) == 0 && !joints[d.Node] {
				for name, n := range b.Objects {
					if n == d.Node {
						delete(b.Objects, name)
					}
				}
				d.Node.Detach(false)
			}
			continue
		}
		d.Parts = kept
		if dirty[di] && d.Node != nil {
			bounds := math3d.AABBEmpty()
			for pi := range d.Parts {
				for _, pos := range d.Parts[pi].Mesh.Positions {
					bounds = bounds.ExpandPoint(pos)
				}
			}
			d.Node.SetLocalBounds(bounds)
		}
		out = append(out, d)
	}
	b.Drawables = out
}
