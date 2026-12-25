package sceneface

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// CaptureFaceDecalParts records the parts of b's visible face decals, for RestoreLODParts to put back after a decimation. Face decals are never decimated: their lids and lash lines lie folded to nothing at rest, which a decimation removes, and their mouth opening and line are a few quads a decimation bends out of shape, so a coarser level would no longer blink or open its mouth. At a few thousand triangles they cost little, and every level drawing them whole lets AttachLODLevels share one mesh among the levels, as NSGo Game draws the finest decals at every distance.
func CaptureFaceDecalParts(b *scenemodel.Built) scenelod.LODParts {
	out := scenelod.LODParts{}
	for d, parts := range scenelod.CaptureLODParts(b) {
		if keepsLODShapes(d) {
			out[d] = parts
		}
	}
	return out
}

// KeepLODShapes returns the scenelod.LODAttachOptions.KeepShapes that leaves morph targets on the keep finest levels alone, which show up close, or nil, which keeps every level's, for a keep of 0. Face decals keep every shape on every level: a few thousand triangles drawing a painted face's lids and mouth, so the face still blinks and speaks at a distance, where the body's jaw, whose shapes move much of the hair too, stays still. The decals are a mesh of their own, so the body's levels still go without targets.
func KeepLODShapes(keep int) func(d *scenemodel.Drawable, n int) bool {
	if keep <= 0 {
		return nil
	}
	return func(d *scenemodel.Drawable, n int) bool { return n < keep || keepsLODShapes(d) }
}

// keepsLODShapes reports whether KeepLODShapes leaves d its morph targets on every level: d is face decals.
func keepsLODShapes(d *scenemodel.Drawable) bool {
	base := d.Node.Name
	if b, _, ok := gltf.ParseLODNodeName(base); ok {
		base = b
	}
	return isCodeFaceName(base)
}
