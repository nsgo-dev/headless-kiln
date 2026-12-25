package authorglb

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// OptimizeBuiltGLBLevels is OptimizeBuiltGLB for a scene whose LOD levels are drawables of their own, as UnpackGLBLODs and UnpackPartLODs leave them, listed in chains as scene.LODChainDrawables lists them: each drawable of a chain is optimized on its own, never joined into another drawable, so every level keeps its node, material, skin and morph targets and -max-verts splits it within its node, while the rest are merged as OptimizeBuiltGLB merges them. -max-joints splits a chain as one, every level into the palettes of its finest level (splitGLBChainSkinsByJoints), and returns each palette as a chain of its own in place of it. Levels that shared a mesh before, such as face decals every level draws whole, share it again when they come out the same. Without chains it is OptimizeBuiltGLB. The levels stay drawables rather than Part.LODs, which cannot hold a level with a skin of fewer joints, as kiln lodgen's bone LOD writes one (https://github.com/nsgo-dev/nsgo-game/issues/5098).
func OptimizeBuiltGLBLevels(b *scenemodel.Built, opts GLBOptOptions, chains [][]*scenemodel.Drawable) (GLBOptReport, [][]*scenemodel.Drawable, error) {
	if b == nil {
		return GLBOptReport{}, nil, errors.New("glbopt: nil built scene")
	}
	if len(chains) == 0 {
		rep, err := OptimizeBuiltGLB(b, opts)
		return rep, nil, err
	}
	if err := opts.Normalize(); err != nil {
		return GLBOptReport{}, nil, err
	}

	rep := GLBOptReport{Passed: true}
	rep.DrawCallsBefore, rep.MaterialsBefore, rep.VerticesBefore, rep.TrianglesBefore, rep.ACMRBefore = measureGLBOptScene(b, opts.CacheSize)
	// Identical materials become one across every level first, since each pass below sees only its own drawables.
	if opts.MergeByMaterial {
		mergeRep, err := scenelod.MergeMaterials(b, scenelod.MaterialMergeOptions{Tolerance: opts.MaterialTolerance})
		if err != nil {
			return GLBOptReport{}, nil, fmt.Errorf("glbopt merge materials: %w", err)
		}
		rep.MaterialsBefore = max(rep.MaterialsBefore, mergeRep.MaterialsBefore)
	}
	// Skins split before the passes below, which see one level at a time, so every level of a chain takes the same palettes.
	if opts.MaxJoints > 0 {
		var err error
		if rep.SkinsSplit, rep.JointPalettes, rep.UnboundJoints, chains, err = splitGLBChainSkinsByJoints(b, opts.MaxJoints, chains); err != nil {
			return GLBOptReport{}, nil, err
		}
	}

	all := b.Drawables
	member := map[*scenemodel.Drawable]bool{}
	for _, c := range chains {
		for _, d := range c {
			if d != nil {
				member[d] = true
			}
		}
	}
	var rest []*scenemodel.Drawable
	groups := [][]*scenemodel.Drawable{nil}
	shared := map[*scenemodel.Drawable][]uint32{}
	for _, d := range all {
		if d != nil && member[d] {
			groups = append(groups, []*scenemodel.Drawable{d})
			ids := make([]uint32, len(d.Parts))
			for pi := range d.Parts {
				ids[pi] = d.Parts[pi].MeshID
			}
			shared[d] = ids
			continue
		}
		rest = append(rest, d)
	}
	groups[0] = rest
	kept := map[*scenemodel.Drawable]bool{}
	for _, g := range groups {
		b.Drawables = g
		grep, err := OptimizeBuiltGLB(b, opts)
		for _, d := range b.Drawables {
			kept[d] = true
		}
		if err != nil {
			b.Drawables = all
			return GLBOptReport{}, nil, err
		}
		rep.SplitPrimitives += grep.SplitPrimitives
		rep.SkinsSplit += grep.SkinsSplit
		rep.JointPalettes += grep.JointPalettes
		rep.UnboundJoints = append(rep.UnboundJoints, grep.UnboundJoints...)
	}
	out := make([]*scenemodel.Drawable, 0, len(all))
	for _, d := range all {
		if kept[d] {
			out = append(out, d)
		}
	}
	b.Drawables = out

	// Each pass numbered its meshes from 1, so the scene's are numbered again, a level sharing the mesh of an earlier part it shared one with before when the two still match.
	type holder struct {
		d  *scenemodel.Drawable
		pi int
	}
	first := map[uint32]holder{}
	finalMats := map[uint32]bool{}
	var nextMesh uint32 = 1
	for _, d := range b.Drawables {
		ids := shared[d]
		if len(ids) != len(d.Parts) {
			ids = nil
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			finalMats[p.MaterialID] = true
			if ids != nil {
				if h, ok := first[ids[pi]]; ok && sameGeometry(&h.d.Parts[h.pi], p) {
					p.MeshID = h.d.Parts[h.pi].MeshID
					continue
				}
			}
			p.MeshID = nextMesh
			nextMesh++
			if ids != nil {
				if _, ok := first[ids[pi]]; !ok {
					first[ids[pi]] = holder{d, pi}
				}
			}
		}
	}
	b.Meshes = int(nextMesh - 1)
	b.Materials = len(finalMats)
	rep.DrawCallsAfter, rep.MaterialsAfter, rep.VerticesAfter, rep.TrianglesAfter, rep.ACMRAfter = measureGLBOptScene(b, opts.CacheSize)
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			rep.MaxPrimitiveVerts = max(rep.MaxPrimitiveVerts, len(d.Parts[pi].Mesh.Positions))
		}
	}
	return rep, chains, nil
}

// sameGeometry reports whether parts a and b draw the same vertices, so the exporter can write one set of accessors for both.
func sameGeometry(a, b *scenemodel.Part) bool {
	return reflect.DeepEqual(a.Mesh, b.Mesh) && reflect.DeepEqual(a.VertexColors, b.VertexColors) && reflect.DeepEqual(a.Skin, b.Skin)
}
