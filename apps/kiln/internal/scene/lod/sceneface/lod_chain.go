package sceneface

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// CaptureFaceDecalParts records the parts of b's visible face decals, for RestoreLODParts to put back after a decimation. Face decals are never decimated: their lids and lash lines lie folded to nothing at rest, which a decimation removes, and their mouth opening and line are a few quads a decimation bends out of shape, so a coarser level would no longer blink or open its mouth. At a few thousand triangles they cost little, and every level drawing them whole lets AddLODSiblings share one mesh among the levels, as NSGo Game draws the finest decals at every distance.
func CaptureFaceDecalParts(b *scenemodel.Built) scenelod.LODParts {
	out := scenelod.LODParts{}
	for d, parts := range scenelod.CaptureLODParts(b) {
		if keepsLODShapes(d) {
			out[d] = parts
		}
	}
	return out
}

// DropLODMorphs takes the morph targets off the drawables among siblings, as AddLODSiblings added them, that draw level keep or coarser, so only the keep finest levels carry the face's shapes, which show up close. Face decals keep every shape on every level: a few thousand triangles drawing a painted face's lids and mouth, so the face still blinks and speaks at a distance, where the body's jaw, whose shapes move much of the hair too, stays still. The decals are a mesh of their own, so the body's coarser levels list no targets at all rather than zeroed ones. The siblings share no parts with their finest level, so that level keeps its targets.
func DropLODMorphs(siblings []*scenemodel.Drawable, keep int) error {
	for _, d := range siblings {
		if d == nil || d.Node == nil || len(d.MorphTargetNames()) == 0 {
			continue
		}
		base, level, ok := gltf.ParseLODNodeName(d.Node.Name)
		if !ok || level < keep || isCodeFaceName(base) {
			continue
		}
		for pi := range d.Parts {
			if err := d.SetMorphTargets(pi, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// keepsLODShapes reports whether DropLODMorphs leaves d its morph targets on every level: d is face decals.
func keepsLODShapes(d *scenemodel.Drawable) bool {
	base := d.Node.Name
	if b, _, ok := gltf.ParseLODNodeName(base); ok {
		base = b
	}
	return isCodeFaceName(base)
}
