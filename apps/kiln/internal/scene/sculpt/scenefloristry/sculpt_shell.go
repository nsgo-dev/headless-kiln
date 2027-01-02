package scenefloristry

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildSculptShellScene extracts the main solid and every shell of f, a sculpt with separate shells, smooths and decimates each on its own with opts so no two surfaces ever weld, and wraps them, appended in order, as the one part of a scene that kiln sculpt's other steps then take as they take WrapSculptAsScene's: ApplyMeshModifiers without smoothing or decimation, then PaintSculpt, BakeSculptColors and SkinSculpt, which evaluate each vertex on the field of the surface it came from.
func BuildSculptShellScene(name string, f *sceneclothedit2.SculptField, opts scenesculpt.SculptSurfaceOptions) (*sceneclothedit1.Scene, scenesculpt.SculptSurfaces, error) {
	return BuildSculptShellSceneCtx(context.Background(), name, f, opts)
}

// featherShare is how many of 100 triangles of a budget feathers may take.
const featherShare = 60

// BuildSculptShellSceneCtx is BuildSculptShellScene that stops promptly when ctx is cancelled.
func BuildSculptShellSceneCtx(ctx context.Context, name string, f *sceneclothedit2.SculptField, opts scenesculpt.SculptSurfaceOptions) (*sceneclothedit1.Scene, scenesculpt.SculptSurfaces, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, scenesculpt.SculptSurfaces{}, err
	}
	var rep scenesculpt.SculptSurfaces
	// Feathers are not decimated: they are laid of as many triangles as they may take, up to most of the budget, and the other surfaces share what is left.
	feathers, err := f.FitFeathers(featherShare*opts.TargetTriangles/100, float64(opts.DecimateRatio))
	if err != nil {
		return nil, rep, err
	}
	pieces, ext, err := f.PolygonizeFittedShellsCtx(ctx, scenesculpt.SculptMaxSampledTriangles)
	rep.Extraction = ext
	if err != nil {
		return nil, rep, err
	}
	for k := range pieces {
		pieces[k].Mesh = FillPockets(f.SurfaceField(pieces[k].Tag), pieces[k].Mesh)
	}
	tris := make([]int, len(pieces))
	areas, weights := make([]float64, len(pieces)), make([]float64, len(pieces))
	if err := scenesculpt.ParallelCtx(ctx, len(pieces), func(k int) {
		m := pieces[k].Mesh
		tris[k], areas[k], weights[k] = max(len(m.Indices)/3, pieces[k].Gridded), scenesculpt.MeshArea(m), ShareWeight(m)
		if tag := pieces[k].Tag; tag > 0 && f.Groups[f.Shells[tag-1].Group].Hand != nil {
			weights[k] *= scenesculpt.HandShare
		}
	}); err != nil {
		return nil, rep, err
	}
	// A tube the grid was too coarse for is swept instead, in the triangles it has here.
	swept, err := f.BrokenTubesCtx(ctx, pieces)
	if err != nil {
		return nil, rep, err
	}
	// The triangles of the surfaces that ship as they are come off the budget the others share.
	shared, budget := slices.Clone(tris), opts.TargetTriangles
	if budget > 0 {
		budget = max(budget-feathers, budget/8)
	}
	for k := range pieces {
		if pieces[k].Fixed {
			if f.Vanes(pieces[k].Tag) == nil {
				most := budget / 8
				if feathers > 0 {
					// What the feathers left is little, and the whole is to stay within it.
					most = budget / 2
				}
				budget -= min(shared[k], most)
			}
			shared[k] = 0
		}
	}
	targets := scenesculpt.ShareTriangles(budget, shared, weights)
	// Smoothing and decimating take most of the time here, and no surface's depends on another's.
	errs, strays := make([]error, len(pieces)), make([]scenemeshops.Stray, len(pieces))
	if err := scenesculpt.ParallelCtx(ctx, len(pieces), func(k int) {
		pc := &pieces[k]
		iters, target := opts.Smooth, targets[k]
		if pc.Tag > 0 {
			iters = f.Shells[pc.Tag-1].Smooth
		}
		if swept[k] {
			if target <= 0 {
				target = tris[k]
				if opts.DecimateRatio > 0 {
					target = int(float64(opts.DecimateRatio) * float64(target))
				}
			}
			pc.Mesh = f.SweepTube(pc, target)
			return
		}
		ratio := opts.DecimateRatio
		if pc.Gridded > 0 {
			// There are no steps of a grid to smooth, and a share of the triangles is one of those the grid would have taken.
			iters = 0
			if target <= 0 && ratio > 0 {
				target = max(int(ratio*float32(pc.Gridded)), scenesculpt.SculptMinShellTriangles)
			}
			if ratio, tris[k] = 0, len(pc.Mesh.Indices)/3; target >= tris[k] {
				target = 0
			}
		}
		if tris[k] == 0 || pc.Fixed || iters <= 0 && target <= 0 && ratio <= 0 {
			return
		}
		if pc.Gridded > 0 {
			pc.Mesh, errs[k] = ThinSkin(ctx, f, pc, target, &strays[k])
			return
		}
		ws := sceneclothedit2.WrapSculptAsScene(name, []scenemodel.Part{{Mesh: pc.Mesh}})
		// A surface with a sharp primitive in its fold carries split normals along its creases, which smoothing keeps, as kiln sculpt's smoothing of a sculpt without shells does.
		organic := scenemesh.OrganicDeformOptions{SmoothIterations: iters, KeepCreases: f.SurfaceField(pc.Tag).HasSharp()}
		if _, errs[k] = scenemeshops.ApplyMeshModifiersCtx(ctx, ws.Built, scenemesh.MeshProcessOptions{DecimateRatio: ratio, TargetTriangles: target, Organic: organic, Simplify: scenemeshops.KeepParts(&strays[k])}); errs[k] == nil {
			pc.Mesh = ws.Built.Drawables[0].Parts[0].Mesh
		}
	}); err != nil {
		return nil, rep, err
	}
	for k := range pieces {
		pc := &pieces[k]
		tris := tris[k]
		rep.SampledTriangles += tris
		area := scenesculpt.RoundSig(areas[k])
		if pc.Tag == 0 {
			rep.Main = &scenesculpt.SculptSurfaceInfo{SampledTriangles: tris, Area: area}
		} else {
			sh := &f.Shells[pc.Tag-1]
			info := scenesculpt.SculptShellInfo{Group: f.Groups[sh.Group].Name, Resolution: sh.Field.Res, SampledTriangles: tris, Area: area, Field: sh.Path}
			if sh.Member >= 0 {
				info.Member = f.Label(f.Paths[sh.Member])
			}
			// Six significant digits, as kiln sculpt reports the main voxel.
			info.Voxel, _ = strconv.ParseFloat(strconv.FormatFloat(sh.Field.InternalVoxel, 'g', 6, 64), 64)
			rep.Shells = append(rep.Shells, info)
		}
		if tris == 0 {
			continue
		}
		if errs[k] != nil {
			return nil, rep, errs[k]
		}
		AddStray(&rep, pc.Tag, strays[k])
		if pc.Tag > 0 {
			rep.Shells[len(rep.Shells)-1].Triangles = len(pc.Mesh.Indices) / 3
		} else {
			rep.Main.Triangles = len(pc.Mesh.Indices) / 3
		}
	}
	mesh, tags := scenesculpt.MergePieces(pieces)
	// The tags ride through ApplyMeshModifiers in the vertex colours, which every modifier carries with its vertex (unwrapping copies a seam vertex's to each copy, and the similarity leaves them alone); PaintSculpt takes them back out before it colours anything.
	carrier := make([]math3d.Vec4, len(tags))
	for v, t := range tags {
		carrier[v] = math3d.Vec4{X: float32(t)}
	}
	sc := sceneclothedit2.WrapSculptAsScene(name, []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial(), VertexColors: carrier}})
	sc.SculptShellCarrier = true
	return sc, rep, nil
}

// ThinSkin is pc, a tube laid without a grid, in target triangles, or more where those would lose a part of it, which stray tells. Where it curls tighter than it is thick, decimating may turn one over, which is turned back, and a corner it leaves at a thin end gets a normal that both sides have in front of them.
func ThinSkin(ctx context.Context, f *sceneclothedit2.SculptField, pc *scenesculpt.SculptPiece, target int, stray *scenemeshops.Stray) (render3d.Mesh, error) {
	ws := sceneclothedit2.WrapSculptAsScene("", []scenemodel.Part{{Mesh: pc.Mesh}})
	if _, err := scenemeshops.ApplyMeshModifiersCtx(ctx, ws.Built, scenemesh.MeshProcessOptions{TargetTriangles: target, Simplify: scenemeshops.KeepParts(stray)}); err != nil {
		return pc.Mesh, err
	}
	m := ws.Built.Drawables[0].Parts[0].Mesh
	f.TurnBack(pc.Tag, m)
	scenesculpt.RightNormals(m)
	return m, nil
}

// takeShellTags moves the surface tags BuildSculptShellScene put in the vertex colours of sc's one part into sc.sculptShellTags. A sculpt with shells must come from BuildSculptShellScene.
func TakeShellTags(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField) error {
	if !f.HasShells() {
		return nil
	}
	if sc.SculptShellTags != nil {
		return nil
	}
	if !sc.SculptShellCarrier {
		return errors.New("sculpt paint: a sculpt with separate shells must be built by BuildSculptShellScene")
	}
	p := &sc.Built.Drawables[0].Parts[0]
	if len(p.VertexColors) != len(p.Mesh.Positions) {
		return errors.New("sculpt paint: the shell tags did not survive the mesh modifiers")
	}
	tags := make([]int32, len(p.VertexColors))
	for v, c := range p.VertexColors {
		tags[v] = int32(c.X)
	}
	p.VertexColors = nil
	sc.SculptShellTags, sc.SculptShellCarrier = [][]int32{tags}, false
	return nil
}

// ShareWeight is the weight a surface takes its share of a triangles budget by: over its separate pieces, the sum of each one's area to the power 2/3. By area alone every piece gets triangles of one size, so a ring or a rivet comes out a polygon; the same number for every piece would starve the large ones. In between, a piece a tenth of another's size gets about a twentieth of its triangles rather than a hundredth.
func ShareWeight(m render3d.Mesh) float64 {
	var w float64
	for _, tris := range scenescatter.MeshLooseIslands(m) {
		piece := render3d.Mesh{Positions: m.Positions, Indices: make([]uint32, 0, 3*len(tris))}
		for _, t := range tris {
			piece.Indices = append(piece.Indices, m.Indices[3*t:3*t+3]...)
		}
		w += math.Pow(scenesculpt.MeshArea(piece), 2.0/3)
	}
	return w
}
