package sceneimport

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// rootVisibility is what a root object of the model takes of the Cycles visibility of the Blender objects it draws: whether it is a holdout or a shadow catcher, the kinds of ray that do not see it and whether it casts shadows.
type rootVisibility struct {
	holdout, shadowCatcher bool
	rays                   *sceneformat.RayVisibilityDoc
	castShadow             sceneformat.CastShadowMode
}

// apply sets v on the object doc of a root of the model.
func (v *rootVisibility) apply(doc *sceneformat.ObjectDoc) {
	if v == nil {
		return
	}
	doc.Holdout, doc.ShadowCatcher, doc.RayVisibility, doc.CastShadow = v.holdout, v.shadowCatcher, v.rays, v.castShadow
}

// shownToAll is how Cycles shows an object with Blender's default settings: every kind of ray sees it, and it is neither a holdout nor a shadow catcher.
var shownToAll = blend.RayVisibility{Camera: true, Diffuse: true, Glossy: true, Transmission: true, VolumeScatter: true, Shadow: true}

// splitRoots draws each root node of the GLB that draws anything as an object of its own, unless the stage does already.
func (bi *blendImport) splitRoots(s *BlendStage) {
	if len(s.roots) > 0 {
		return
	}
	for _, root := range bi.ix.roots {
		if drawsBelow(root) {
			s.roots = append(s.roots, stagedRoot{node: root.name, ix: root, m: conj(root.m)})
		}
	}
}

// stageVisibility reports the render settings NSGo Game has no counterpart for, and stages the Cycles visibility of the objects that draw the model: a holdout, its own or its collection's in the view layer, a shadow catcher and the kinds of ray that do not see an object are set on the root object that draws it, the model then drawn as an object per root node, as rigid bodies draw it; in an animated scene the model is split only when rigid bodies split it, as a split model plays no cutscene, and the visibility is reported otherwise. The objects below a root that Cycles shows otherwise than the root's are reported, as are the settings scene objects cannot take: volume scatter rays, a holdout that is also a shadow catcher, a light's visibility and Indirect Only collections.
func (bi *blendImport) stageVisibility(s *BlendStage, st blend.Staging, animated bool) {
	name := bi.sc.Name
	if st.MotionBlur {
		s.drop("render", name, "motion blur, the shutter open for %.6g frames, is left out, as NSGo Game draws each frame at one instant", st.Shutter)
	}
	if st.Freestyle {
		s.drop("render", name, "Freestyle lines are left out, as NSGo Game has no Freestyle")
	}
	if st.Compositor != "" {
		s.drop("render", st.Compositor, "the compositor's node group is left out: the scene renders as Blender's renders look before compositing")
	}
	if st.Strips > 0 {
		s.drop("render", name, "the video sequencer's %d strips, which make Blender's renders in place of the 3D scene, are left out: the scene renders the 3D scene", st.Strips)
	}
	holdouts, indirect, repeated := bi.sc.LayerCollections()
	for _, c := range repeated {
		s.drop("collection", c, "the view layer lists the collection twice, as only a damaged file does, and it is read once")
	}
	for _, c := range indirect {
		s.drop("object_visibility", c, "the collection is Indirect Only in the view layer, which NSGo Game has no counterpart for: its objects show to the camera")
	}
	vis := func(o *blend.Object) blend.RayVisibility {
		v := o.RayVisibility()
		v.Holdout = v.Holdout || holdouts[o]
		return v
	}
	// The objects that draw the model, in scene order, by the root node they are drawn below.
	rootOf := map[*ixNode]*ixNode{}
	var walk func(n, root *ixNode)
	walk = func(n, root *ixNode) {
		rootOf[n] = root
		for _, k := range n.kids {
			walk(k, root)
		}
	}
	for _, r := range bi.ix.roots {
		walk(r, r)
	}
	drawn := map[*ixNode][]*blend.Object{}
	owner := map[*ixNode]*blend.Object{}
	shown := true
	for _, o := range bi.sc.Objects {
		n := bi.nodes[o]
		if n == nil {
			continue
		}
		v := vis(o)
		if o.Light != nil && !o.Hidden && v != shownToAll {
			s.drop("object_visibility", o.Name, "the light's ray visibility is left out, as NSGo Game's lights reach every kind of ray")
		}
		if rootOf[n] == n {
			owner[n] = o
		}
		if len(n.draws) == 0 {
			continue
		}
		drawn[rootOf[n]] = append(drawn[rootOf[n]], o)
		shown = shown && v == shownToAll
	}
	if shown {
		return
	}
	if animated && (bi.rigid == nil || bi.rigid.Cache != nil) {
		for _, o := range bi.sc.Objects {
			if n := bi.nodes[o]; n != nil && len(n.draws) > 0 && vis(o) != shownToAll {
				s.drop("object_visibility", o.Name, "the object's holdout, shadow catcher or ray visibility is left out: NSGo Game sets them for a whole scene object, and drawing the model as an object per root node would stop its animation playing in the cutscene")
			}
		}
		return
	}
	bi.splitRoots(s)
	for i := range s.roots {
		r := &s.roots[i]
		objs := drawn[r.ix]
		if len(objs) == 0 {
			continue
		}
		// The root takes the visibility its objects share, or its own object's when they differ, or that of the first it draws.
		lead := objs[0]
		if o := owner[r.ix]; o != nil && len(bi.nodes[o].draws) > 0 {
			lead = o
		}
		v := vis(lead)
		for _, o := range objs {
			if o != lead && vis(o) != v {
				s.drop("object_visibility", o.Name, "the object's holdout, shadow catcher or ray visibility differ from %s's, which the scene object that draws them both takes, as NSGo Game sets them for a whole object", lead.Name)
			}
		}
		if v == shownToAll {
			continue
		}
		rv := &rootVisibility{holdout: v.Holdout, shadowCatcher: v.ShadowCatcher && !v.Holdout}
		if v.Holdout && v.ShadowCatcher {
			s.drop("object_visibility", lead.Name, "the object is both a holdout and a shadow catcher, which NSGo Game cannot combine; it is staged as a holdout")
		}
		if !v.VolumeScatter {
			s.drop("object_visibility", lead.Name, "the object's hiding from volume scatter rays is left out, as NSGo Game's path tracer has no such rays")
		}
		if !v.Camera || !v.Diffuse || !v.Glossy || !v.Transmission {
			rays := &sceneformat.RayVisibilityDoc{}
			for _, k := range []struct {
				seen bool
				doc  **bool
			}{{v.Camera, &rays.Camera}, {v.Diffuse, &rays.Diffuse}, {v.Glossy, &rays.Glossy}, {v.Transmission, &rays.Transmission}} {
				if !k.seen {
					*k.doc = ptr(false)
				}
			}
			rv.rays = rays
		}
		if !v.Shadow {
			// A shadow ray that does not see the object is a shadow it does not cast, which castShadow off turns off for the path tracer and the shadow maps alike.
			rv.castShadow = sceneformat.CastShadowOff
		}
		r.vis = rv
	}
}
