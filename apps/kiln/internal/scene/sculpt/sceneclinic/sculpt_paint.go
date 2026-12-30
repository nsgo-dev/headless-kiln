package sceneclinic

import (
	"context"
	"errors"
	"math"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PaintSculpt colours and splits the single part of sc, a sculpt wrapped by WrapSculptAsScene whose mesh modifiers have already run, and toWorld the transform those modifiers applied from sculpt space (MeshProcessReport.Transform). It runs after the modifiers because smoothing, decimation and unwrapping move and re-create vertices. When the primitives' colours differ, every vertex gets the colours blended by SculptField.Blend at its sculpt-space position and the material's base colour becomes white. When the primitives use more than one material, each triangle goes to the material with the most blend weight at its centroid (ties to the earlier material), from the same colorBlend weights as the colours, so a material boundary follows triangle edges, and with split the part is split into one part per used material, in material list order. Without split (for formats such as .obj and .stl that carry no materials, where splitting would write every seam vertex once per part and leave the file open along the seams) the part stays one mesh with the first used material, and Materials still reports each material's triangle count. A sculpt with one colour and one material is left as it is. A sculpt with separate shells must come from BuildSculptShellScene: PaintSculpt takes the surface tags out of its vertex colours, and colours each vertex, and assigns each triangle its material, on the field of the surface it came from.
func PaintSculpt(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, split bool) (scenesculpt.SculptPaint, error) {
	return PaintSculptCtx(context.Background(), sc, f, toWorld, split)
}

// NameSculptMaterials gives sc's parts, as PaintSculpt split them, the material names kiln sculpt writes.
func NameSculptMaterials(sc *sceneclothedit1.Scene, paint scenesculpt.SculptPaint) {
	parts := sc.Built.Drawables[0].Parts
	if len(paint.GLBMaterialNames) != len(parts) {
		return
	}
	sc.MaterialNames = make(map[uint32]string, len(parts))
	for i, n := range paint.GLBMaterialNames {
		sc.MaterialNames[parts[i].MaterialID] = n
	}
}

// PaintSculptCtx is PaintSculpt that stops promptly when ctx is cancelled.
func PaintSculptCtx(ctx context.Context, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, split bool) (scenesculpt.SculptPaint, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return scenesculpt.SculptPaint{}, err
	}
	var out scenesculpt.SculptPaint
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != 1 {
		return out, errors.New("sculpt paint: expected one drawable with one part")
	}
	if err := scenefloristry.TakeShellTags(sc, f); err != nil {
		return out, err
	}
	b := sc.Built
	d := b.Drawables[0]
	p := &d.Parts[0]
	inv, invertible := toWorld.Inverse()
	if f.HasPaint() && !f.Draft {
		if !invertible {
			return out, errors.New("sculpt paint: the mesh transform is not invertible")
		}
		var err error
		if out.Paints, err = f.PaintCoverage(ctx, p.Mesh.Positions, inv); err != nil {
			return out, err
		}
	}
	// The part starts with BaseMaterial, whose base colour is already the shared colour or white.
	used := f.UsedMaterials()
	_, uniform := f.UniformColor()
	tris := len(p.Mesh.Indices) / 3
	declared := len(f.Materials) > 1
	finish := func(mats []int, counts []int) (scenesculpt.SculptPaint, error) {
		for k, m := range mats {
			out.Materials = append(out.Materials, scenesculpt.SculptMaterialUse{Name: f.Materials[m].Name, Triangles: counts[k]})
			if declared {
				out.GLBMaterialNames = append(out.GLBMaterialNames, d.Object+"_"+f.Materials[m].Name)
			}
		}
		return out, nil
	}
	if uniform && len(used) == 1 {
		return finish(used, []int{tris})
	}

	if !invertible {
		return out, errors.New("sculpt paint: the mesh transform is not invertible")
	}

	// A keep lists the primitives, and of each tube the sub-segments, that can change the colours in a brick, so blending over it gives exactly what blending over every primitive does.
	var keeps sync.Map
	keepAt := func(key [4]int64) *scenesculpt.SculptKeep {
		if k, ok := keeps.Load(key); ok {
			return k.(*scenesculpt.SculptKeep)
		}
		sf := f.SurfaceField(int32(key[3]))
		brickSide := scenesculpt.SculptBrick * sf.InternalVoxel
		reach := (scenesculpt.SculptBrickReach*math.Sqrt(3) + 0.01) * sf.InternalVoxel
		var c [3]float64
		for a := range 3 {
			c[a] = sf.MinB[a] + (float64(key[a])+0.5)*brickSide
		}
		k := &scenesculpt.SculptKeep{}
		sf.ColorBound(c[0], c[1], c[2], reach, k)
		actual, _ := keeps.LoadOrStore(key, k)
		return actual.(*scenesculpt.SculptKeep)
	}
	keyAt := func(sf *sceneclothedit2.SculptField, tag int32, x, y, z float64) [4]int64 {
		brickSide := scenesculpt.SculptBrick * sf.InternalVoxel
		return [4]int64{
			int64(math.Floor((x - sf.MinB[0]) / brickSide)),
			int64(math.Floor((y - sf.MinB[1]) / brickSide)),
			int64(math.Floor((z - sf.MinB[2]) / brickSide)),
			int64(tag),
		}
	}

	var triMat []int
	if f.Draft {
		// Draft painting evaluates each vertex once and takes each triangle's material from its three vertices' best ones, so it needs no look at the field at the centroids.
		var vc []math3d.Vec4
		if !uniform {
			vc = make([]math3d.Vec4, len(p.Mesh.Positions))
		}
		var vertMat []int
		if len(used) > 1 {
			vertMat = make([]int, len(p.Mesh.Positions))
		}
		if err := scenesculpt.ParallelChunksCtx(ctx, len(p.Mesh.Positions), func(lo, hi int) {
			w := make([]float64, len(f.Prims))
			var matW []float64
			if len(used) > 1 {
				matW = make([]float64, len(f.Materials))
			}
			var lastKey [4]int64
			var keep *scenesculpt.SculptKeep
			for vi := lo; vi < hi; vi++ {
				if (vi&63) == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(p.Mesh.Positions[vi])
				sx, sy, sz := float64(q.X), float64(q.Y), float64(q.Z)
				tag := sc.ShellTag(0, vi)
				sf := f.SurfaceField(tag)
				key := keyAt(sf, tag, sx, sy, sz)
				if keep == nil || key != lastKey {
					keep, lastKey = keepAt(key), key
				}
				sf.BlendOf(keep, sx, sy, sz, 0, w, nil, scenesculpt.BlendColour)
				if !uniform {
					c := f.BlendColorAt(w, sx, sy, sz)
					vc[vi] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
				}
				if len(used) > 1 {
					clear(matW)
					for _, pi := range keep.Prims {
						matW[f.Prims[pi].Mat] += w[pi]
					}
					best := used[0]
					for _, m := range used[1:] {
						if matW[m] > matW[best] {
							best = m
						}
					}
					vertMat[vi] = best
				}
			}
		}); err != nil {
			return out, err
		}
		if !uniform {
			p.VertexColors = vc
			p.Material.BaseColor = scenesculpt.WithAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, p.Material.BaseColor)
			out.VertexColors = true
		}
		if len(used) == 1 {
			return finish(used, []int{tris})
		}
		triMat = make([]int, tris)
		idx := p.Mesh.Indices
		for t := range tris {
			m0, m1, m2 := vertMat[idx[3*t]], vertMat[idx[3*t+1]], vertMat[idx[3*t+2]]
			switch {
			case m0 == m1 || m0 == m2:
				triMat[t] = m0
			case m1 == m2:
				triMat[t] = m1
			default:
				triMat[t] = min(m0, min(m1, m2))
			}
		}
	} else {
		// Each vertex blends on the field of the surface it came from: the main solid, or its separate shell.
		blendAt := func(vi uint32, v math3d.Vec3, w []float64) math3d.Vec3 {
			q := inv.TransformPoint(v)
			x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
			tag := sc.ShellTag(0, int(vi))
			sf := f.SurfaceField(tag)
			sf.BlendOf(keepAt(keyAt(sf, tag, x, y, z)), x, y, z, 0, w, nil, scenesculpt.BlendColour)
			return q
		}
		if !uniform {
			vc := make([]math3d.Vec4, len(p.Mesh.Positions))
			if err := scenesculpt.ParallelChunksCtx(ctx, len(vc), func(lo, hi int) {
				w := make([]float64, len(f.Prims))
				for vi := lo; vi < hi; vi++ {
					if (vi&63) == 0 && ctx.Err() != nil {
						return
					}
					q := blendAt(uint32(vi), p.Mesh.Positions[vi], w)
					c := f.BlendColorAt(w, float64(q.X), float64(q.Y), float64(q.Z))
					vc[vi] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
				}
			}); err != nil {
				return out, err
			}
			p.VertexColors = vc
			p.Material.BaseColor = scenesculpt.WithAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, p.Material.BaseColor)
			out.VertexColors = true
		}
		if len(used) == 1 {
			return finish(used, []int{tris})
		}

		// Assign each triangle the material with the most summed primitive weight at its centroid; the strict comparison in list order sends ties to the earlier material.
		triMat = make([]int, tris)
		idx := p.Mesh.Indices
		pos := p.Mesh.Positions
		if err := scenesculpt.ParallelChunksCtx(ctx, tris, func(lo, hi int) {
			w := make([]float64, len(f.Prims))
			matW := make([]float64, len(f.Materials))
			for t := lo; t < hi; t++ {
				if (t&63) == 0 && ctx.Err() != nil {
					return
				}
				c := pos[idx[3*t]].Add(pos[idx[3*t+1]]).Add(pos[idx[3*t+2]]).Scale(1.0 / 3)
				blendAt(idx[3*t], c, w)
				clear(matW)
				for i, wi := range w {
					matW[f.Prims[i].Mat] += wi
				}
				best := used[0]
				for _, m := range used[1:] {
					if matW[m] > matW[best] {
						best = m
					}
				}
				triMat[t] = best
			}
		}); err != nil {
			return out, err
		}
	}
	counts := make([]int, len(f.Materials))
	for _, m := range triMat {
		counts[m]++
	}
	if !split {
		var mats, partCounts []int
		for _, m := range used {
			if counts[m] > 0 {
				mats = append(mats, m)
				partCounts = append(partCounts, counts[m])
			}
		}
		// The whole part keeps BaseMaterial and there is no per-material glTF primitive to name.
		res, err := finish(mats, partCounts)
		res.GLBMaterialNames = nil
		return res, err
	}
	var parts []scenemodel.Part
	var mats, partCounts []int
	var tags [][]int32
	for _, m := range used {
		if counts[m] == 0 {
			continue
		}
		np := *p
		np.Material = f.Materials[m].Mat
		np.Material.BaseColor = scenesculpt.WithAlpha(p.Material.BaseColor, f.Materials[m].Mat.BaseColor)
		np.Mesh, np.VertexColors = scenesculpt.SubMesh(p.Mesh, p.VertexColors, triMat, m)
		if sc.SculptShellTags != nil {
			tags = append(tags, scenesculpt.SubTags(sc.SculptShellTags[0], p.Mesh.Indices, triMat, m))
		}
		parts = append(parts, np)
		mats = append(mats, m)
		partCounts = append(partCounts, counts[m])
	}
	if len(parts) > 1 {
		scenesculpt.SetSculptParts(b, d, parts)
		if sc.SculptShellTags != nil {
			sc.SculptShellTags = tags
		}
	} else {
		// Every triangle went to one material, so the part stays whole and only takes that material.
		bc := p.Material.BaseColor
		p.Material = f.Materials[mats[0]].Mat
		p.Material.BaseColor = scenesculpt.WithAlpha(bc, p.Material.BaseColor)
	}
	return finish(mats, partCounts)
}
