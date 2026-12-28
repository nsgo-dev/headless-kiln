package authorglb

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// OptimizeBuiltGLBLevels is OptimizeBuiltGLB for a scene with LOD chains, which its drawables hold as Part.LODs. Each level is optimized on its own, never joined into another drawable, so every level keeps its material, skin and morph targets and -max-verts splits it within its node, while the rest are merged as OptimizeBuiltGLB merges them. -max-joints splits a chain as one, every level into the palettes of its finest level (splitGLBChainSkinsByJoints), each palette a chain of its own. Levels that shared a mesh before, such as face decals every level draws whole, share it again when they come out the same. Without chains it is OptimizeBuiltGLB.
func OptimizeBuiltGLBLevels(b *scenemodel.Built, opts GLBOptOptions) (GLBOptReport, error) {
	if b == nil {
		return GLBOptReport{}, errors.New("glbopt: nil built scene")
	}
	// The passes work on whole drawables, so the levels of Part.LODs are drawables until they are put back below.
	ratiosOf := map[*scenemodel.Drawable][]float32{}
	for _, d := range b.Drawables {
		if d != nil {
			ratiosOf[d] = scenelod.LODRatios(d)
		}
	}
	chains := scenelod.TakeLODLevels(b)
	if len(chains) == 0 {
		return OptimizeBuiltGLB(b, opts)
	}
	for _, c := range chains {
		for _, d := range c[1:] {
			if d != nil {
				b.Drawables = append(b.Drawables, d)
			}
		}
	}
	if err := opts.Normalize(); err != nil {
		return GLBOptReport{}, err
	}

	rep := GLBOptReport{Passed: true}
	rep.DrawCallsBefore, rep.MaterialsBefore, rep.VerticesBefore, rep.TrianglesBefore, rep.ACMRBefore = measureGLBOptScene(b, opts.CacheSize)
	// Identical materials become one across every level first, since each pass below sees only its own drawables.
	if opts.MergeByMaterial {
		mergeRep, err := scenelod.MergeMaterials(b, scenelod.MaterialMergeOptions{Tolerance: opts.MaterialTolerance})
		if err != nil {
			return GLBOptReport{}, fmt.Errorf("glbopt merge materials: %w", err)
		}
		rep.MaterialsBefore = max(rep.MaterialsBefore, mergeRep.MaterialsBefore)
	}
	// Skins split before the passes below, which see one level at a time, so every level of a chain takes the same palettes.
	if opts.MaxJoints > 0 {
		var err error
		if rep.SkinsSplit, rep.JointPalettes, rep.UnboundJoints, chains, err = splitGLBChainSkinsByJoints(b, opts.MaxJoints, chains); err != nil {
			return GLBOptReport{}, err
		}
	}

	parents := make([]*scene3d.Node, len(chains))
	ratios := make([][]float32, len(chains))
	for ci, c := range chains {
		parents[ci] = c[0].Node.Parent()
		var ok bool
		if ratios[ci], ok = ratiosOf[c[0]]; !ok && ci > 0 {
			// A palette split off a chain, which follows the chain's first.
			ratios[ci] = ratios[ci-1]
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
	grouped := scenelod.LODGroupDrawables(b)
	for _, d := range all {
		if d != nil && (member[d] || grouped[d]) {
			ids := make([]uint32, len(d.Parts))
			for pi := range d.Parts {
				ids[pi] = d.Parts[pi].MeshID
			}
			shared[d] = ids
		}
		if member[d] {
			groups = append(groups, []*scenemodel.Drawable{d})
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
			return GLBOptReport{}, err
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
	return rep, putLevels(b, chains, ratios, parents, kept)
}

// putLevels puts the levels OptimizeBuiltGLBLevels took out of Part.LODs back under the finest drawable of each of chains, whose levels are drawn down to ratios and whose nodes stood under parents, without those the passes emptied, which kept does not list. A level whose finest drawable the passes emptied stays a drawable, on a node of its own where the finest one stood.
func putLevels(b *scenemodel.Built, chains [][]*scenemodel.Drawable, ratios [][]float32, parents []*scene3d.Node, kept map[*scenemodel.Drawable]bool) error {
	put := map[*scenemodel.Drawable]bool{}
	for ci, c := range chains {
		for k, d := range c[1:] {
			switch {
			case d == nil:
			case !kept[d]:
				c[k+1] = nil
			case kept[c[0]]:
				put[d] = true
			case d.Node.Parent() == nil:
				if err := parents[ci].AddChild(d.Node); err != nil {
					return err
				}
			}
		}
		if kept[c[0]] {
			if err := scenelod.PutLODLevels(b, c, ratios[ci]); err != nil {
				return fmt.Errorf("glbopt: %w", err)
			}
		}
	}
	b.Drawables = slices.DeleteFunc(b.Drawables, func(d *scenemodel.Drawable) bool { return put[d] })
	return nil
}

// sameGeometry reports whether parts a and b draw the same vertices, so the exporter can write one set of accessors for both.
func sameGeometry(a, b *scenemodel.Part) bool {
	return reflect.DeepEqual(a.Mesh, b.Mesh) && reflect.DeepEqual(a.VertexColors, b.VertexColors) && reflect.DeepEqual(a.Skin, b.Skin)
}
