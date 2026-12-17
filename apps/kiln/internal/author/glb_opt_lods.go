package author

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// OptimizeBuiltGLBLevels is OptimizeBuiltGLB for a scene whose LOD levels are drawables of their own, as AddLODSiblings and UnpackGLBLODs leave them: each drawable level says belongs to a chain is optimized on its own, never joined into another drawable, so every level keeps its node, material, skin and morph targets, while the rest are merged as OptimizeBuiltGLB merges them. Levels that shared a mesh before, such as face decals every level draws whole, share it again when they come out the same. With no such drawable it is OptimizeBuiltGLB.
func OptimizeBuiltGLBLevels(b *scenemodel.Built, opts GLBOptOptions, level func(*scenemodel.Drawable) bool) (GLBOptReport, error) {
	if b == nil {
		return GLBOptReport{}, errors.New("glbopt: nil built scene")
	}
	all := b.Drawables
	var rest []*scenemodel.Drawable
	groups := [][]*scenemodel.Drawable{nil}
	shared := map[*scenemodel.Drawable][]uint32{}
	for _, d := range all {
		if d != nil && level != nil && level(d) {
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
	if len(groups) == 1 {
		return OptimizeBuiltGLB(b, opts)
	}
	groups[0] = rest
	if err := opts.normalize(); err != nil {
		return GLBOptReport{}, err
	}

	rep := GLBOptReport{Passed: true}
	rep.DrawCallsBefore, rep.MaterialsBefore, rep.VerticesBefore, rep.TrianglesBefore, rep.ACMRBefore = measureGLBOptScene(b, opts.CacheSize)
	// Identical materials become one across every level first, since each pass below sees only its own drawables.
	if opts.MergeByMaterial {
		mergeRep, err := scene.MergeMaterials(b, scene.MaterialMergeOptions{Tolerance: opts.MaterialTolerance})
		if err != nil {
			return GLBOptReport{}, fmt.Errorf("glbopt merge materials: %w", err)
		}
		rep.MaterialsBefore = max(rep.MaterialsBefore, mergeRep.MaterialsBefore)
	}
	kept := map[*scenemodel.Drawable]bool{}
	for _, g := range groups {
		b.Drawables = g
		_, err := OptimizeBuiltGLB(b, opts)
		for _, d := range b.Drawables {
			kept[d] = true
		}
		if err != nil {
			b.Drawables = all
			return GLBOptReport{}, err
		}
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
	return rep, nil
}

// sameGeometry reports whether parts a and b draw the same vertices, so the exporter can write one set of accessors for both.
func sameGeometry(a, b *scenemodel.Part) bool {
	return reflect.DeepEqual(a.Mesh, b.Mesh) && reflect.DeepEqual(a.VertexColors, b.VertexColors) && reflect.DeepEqual(a.Skin, b.Skin)
}
