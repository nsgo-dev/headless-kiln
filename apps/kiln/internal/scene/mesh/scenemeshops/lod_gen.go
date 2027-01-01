package scenemeshops

import (
	"context"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildLODChain generates a calibrated, GPU-optimized LOD chain from b.
// Each level is simplified from the original base mesh using Kiln's QEM simplifier
// (preserving UV seams, vertex colors, skins and morph targets), its triangles shared
// among the parts by the error each would suffer (lodShares), then reordered with
// OptimizeBuilt (Forsyth vertex cache + vertex-fetch locality), measured against LOD0
// via surfaceBVH closest-point deviation, and assigned monotonically decreasing
// Unreal/Unity screen-height transition thresholds. b is restored to its original
// geometry before returning.
func BuildLODChain(ctx context.Context, b *scenemodel.Built, opts scenelod.LODGenOptions) (*scenelod.LODGenChain, error) {
	if b == nil {
		return nil, fmt.Errorf("lodgen: built scene is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	presetName, ratios, err := scenelod.ResolveLODGenRatios(opts.Preset, opts.Ratios)
	if err != nil {
		return nil, err
	}

	cacheSize := opts.CacheSize
	if cacheSize <= 0 {
		cacheSize = scenemesh.DefaultOptimizeCacheSize
	}
	if cacheSize > scenemesh.MaxOptimizeCacheSize {
		cacheSize = scenemesh.MaxOptimizeCacheSize
	}
	pixelTol := opts.PixelErrorTolerance
	if pixelTol <= 0 || math.IsNaN(pixelTol) || math.IsInf(pixelTol, 0) {
		pixelTol = scenelod.DefaultLODPixelError
	}
	refHeight := opts.ReferenceHeight
	if refHeight <= 0 || math.IsNaN(refHeight) || math.IsInf(refHeight, 0) {
		refHeight = scenelod.DefaultLODReferenceHeight
	}

	// Fur comes off for the levels and is put back on each with fewer shells.
	fur := furcoat.LevelsOf(b)
	fur.Off()
	restore := scenemesh.SnapshotDrawableMeshes(b)
	defer func() {
		restore()
		fur.Reset()
	}()

	baseSurface := scenemesh.CaptureSurface(b)
	if baseSurface.Triangles() == 0 {
		return nil, fmt.Errorf("lodgen: model has no visible triangles")
	}

	// A level counts the parts of every drawable, and the hidden ones among them keep all their triangles.
	baseTriangles := fur.Triangles
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if m := &d.Parts[pi].Mesh; len(m.Indices) > 0 {
				baseTriangles += len(m.Indices) / 3
			} else {
				baseTriangles += len(m.Positions) / 3
			}
		}
	}

	hiddenTriangles := baseTriangles - fur.Triangles - baseSurface.Triangles()

	levels := make([]scenelod.LODGenLevel, len(ratios))
	reports := make([]scenelod.LODGenLevelReport, len(ratios))

	process := scenemesh.MeshProcessOptions{MaxError: opts.MaxError, Simplify: opts.Simplify, KeepHidden: opts.KeepHidden}
	_, sourceDiag := scenelod.BoundingSphereMetrics(baseSurface.Tris)
	plan, err := newShellPlan(ctx, b, process, sourceDiag, nil)
	if err != nil {
		return nil, fmt.Errorf("lodgen: %w", err)
	}
	var shares *lodShares
	if plan == nil {
		shares = newLODShares(b, process, sourceDiag, nil)
	}

	var lod0Surface *scenemesh.RestSurface
	var sphereRadius, bboxDiag float64

	for i, ratio := range ratios {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		restore()

		var left *scenelod.ShellReport
		keep := ratio
		if opts.MinTriangles > 0 {
			keep = max(keep, float64(opts.MinTriangles)/float64(baseSurface.Triangles()))
		}
		if keep < 1.0 {
			target := int(math.Round(keep * float64(baseSurface.Triangles())))
			one := process
			one.DecimateRatio = float32(keep)
			var parts map[*scenemodel.Part]int
			if plan != nil {
				redrawn := process
				redrawn.PartMeshTarget = target
				if redrawn.PartMeshes, left, err = plan.level(ctx, target); err != nil {
					return nil, fmt.Errorf("lod %d (ratio %g): %w", i, ratio, err)
				}
				if _, err := ApplyMeshModifiersCtx(ctx, b, redrawn); err != nil {
					return nil, fmt.Errorf("lod %d (ratio %g): %w", i, ratio, err)
				}
			}
			if shares != nil {
				if parts, err = shares.targets(ctx, target); err != nil {
					return nil, fmt.Errorf("lod %d (ratio %g): %w", i, ratio, err)
				}
			}
			if plan == nil {
				if _, err := decimateShared(ctx, b, process, one, parts, target, baseSurface, restore); err != nil {
					return nil, fmt.Errorf("lod %d (ratio %g): %w", i, ratio, err)
				}
			}
		}

		optRep := scenemesh.OptimizeBuilt(b, scenemesh.OptimizeOptions{CacheSize: cacheSize, Keep: func(p *scenemodel.Part) bool { return furcoat.Shells(p) > 0 }})

		var maxErr, meanErr float64
		if i == 0 {
			lod0Surface = scenemesh.CaptureSurface(b)
			sphereRadius, bboxDiag = scenelod.BoundingSphereMetrics(lod0Surface.Tris)
			if keep < 1.0 {
				if left != nil {
					baseSurface.Seen = left.Seen
				}
				dev := baseSurface.Deviation(b, math3d.Mat4Identity())
				maxErr, meanErr = dev.Max, dev.Mean
			}
		} else {
			if left != nil && ratios[0] >= 1 {
				lod0Surface.Seen = left.Seen
			}
			dev := lod0Surface.Deviation(b, math3d.Mat4Identity())
			maxErr, meanErr = dev.Max, dev.Mean
		}

		furTris, furVerts, err := fur.On(min(keep, 1))
		if err != nil {
			return nil, fmt.Errorf("lod %d (ratio %g): %w", i, ratio, err)
		}
		optRep.After.Triangles, optRep.After.Vertices = optRep.After.Triangles+furTris, optRep.After.Vertices+furVerts
		rep := scenelod.LODGenLevelReport{
			Level:           i,
			Ratio:           ratio,
			TargetTriangles: hiddenTriangles + int(math.Round(min(keep, 1)*float64(baseSurface.Triangles()+fur.Triangles))),
			RatioReached:    scenelod.RoundTo(float64(optRep.After.Triangles)/float64(baseTriangles), 4),
			Triangles:       optRep.After.Triangles,
			Vertices:        optRep.After.Vertices,
			ACMR:            scenelod.RoundTo(optRep.After.ACMR, 4),
			ATVR:            scenelod.RoundTo(optRep.After.ATVR, 4),
			MaxError:        scenelod.RoundTo(maxErr, 6),
			MeanError:       scenelod.RoundTo(meanErr, 6),
			Shells:          left,
		}
		reports[i] = rep
		levels[i] = scenelod.LODGenLevel{
			Report: rep,
			Parts:  scenelod.CaptureLODParts(b),
		}
		fur.Off()
	}

	scenelod.AssignLODScreenSizes(reports, sphereRadius, pixelTol, refHeight)
	for i := range levels {
		levels[i].Report.ScreenSize = reports[i].ScreenSize
	}

	return &scenelod.LODGenChain{
		Preset:               presetName,
		BoundingSphereRadius: scenelod.RoundTo(sphereRadius, 6),
		BoundingDiagonal:     scenelod.RoundTo(bboxDiag, 6),
		Levels:               levels,
		Reports:              reports,
	}, nil
}

// lodRatioWins is how much smaller the largest deviation of a level that keeps one ratio of every part must be than that of one that shares its triangles by error, as a share of it, to be drawn instead.
const lodRatioWins = 0.8

// lodRatioOver is how many times the triangles of the shared level that one may have, since a ratio of each part rounds and stops at seams a little above it.
const lodRatioOver = 1.02

// decimateShared decimates b, which holds the source geometry source captured and restore gives back, to the triangles parts gives each part; where one, a decimation to as many triangles that keeps one ratio of every part, turns out to lie clearly closer to the source, b keeps that. The simplifier bounds the error parts is shared by with averages, which can miss how far a coarse curve bulges from its source.
func decimateShared(ctx context.Context, b *scenemodel.Built, opts, one scenemesh.MeshProcessOptions, parts map[*scenemodel.Part]int, target int, source *scenemesh.RestSurface, restore func()) (scenemesh.MeshProcessReport, error) {
	if parts == nil {
		return ApplyMeshModifiersCtx(ctx, b, one)
	}
	opts.PartTargets = parts
	shared, err := ApplyMeshModifiersCtx(ctx, b, opts)
	if err != nil {
		return shared, err
	}
	sharedMax := source.Deviation(b, math3d.Mat4Identity()).Max
	sharedParts := scenelod.CaptureLODParts(b)
	restore()
	whole, err := ApplyMeshModifiersCtx(ctx, b, one)
	if err != nil {
		return whole, err
	}
	if float64(whole.AfterTriangles) > lodRatioOver*float64(max(target, shared.AfterTriangles)) || source.Deviation(b, math3d.Mat4Identity()).Max >= lodRatioWins*sharedMax {
		scenelod.RestoreLODParts(sharedParts)
		return shared, nil
	}
	return whole, nil
}

// decimateByShare runs opts, which only decimates b, sharing the triangles as opts.Share has it.
func decimateByShare(ctx context.Context, b *scenemodel.Built, opts scenemesh.MeshProcessOptions) (scenemesh.MeshProcessReport, error) {
	share := opts.Share
	opts.Share = nil
	// kept counts the triangles of what stays whole, free those of the rest, which the decimation brings down to target.
	var kept, free int
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			if share.Whole[d] {
				kept += partTriangles(&d.Parts[pi])
			} else {
				free += partTriangles(&d.Parts[pi])
			}
		}
	}
	one := opts
	target := int(math.Round(float64(opts.DecimateRatio) * float64(free)))
	if opts.TargetTriangles > 0 {
		target = max(opts.TargetTriangles-kept, 1)
	}
	if free <= 0 || target >= free {
		return ApplyMeshModifiersCtx(ctx, b, one)
	}
	if kept > 0 {
		one.DecimateRatio, one.TargetTriangles, one.PartTargets = 0, 0, map[*scenemodel.Part]int{}
		for _, d := range b.Drawables {
			if d == nil || share.Whole[d] {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				one.PartTargets[p] = max(int(math.Round(float64(partTriangles(p))*float64(target)/float64(free))), 1)
			}
		}
	}
	each := scenemesh.MeshProcessOptions{MaxError: opts.MaxError, Simplify: opts.Simplify, FreeSeams: opts.FreeSeams, JoinMeeting: opts.JoinMeeting, LockBorder: opts.LockBorder, KeepHidden: opts.KeepHidden}
	if share.Redraw != nil {
		meshes, left, err := share.Redraw(ctx, b, each, target)
		if err != nil {
			return scenemesh.MeshProcessReport{}, err
		}
		if meshes != nil {
			rep, err := ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{PartMeshes: meshes, PartMeshTarget: kept + target})
			if err == nil && rep.Decimation != nil {
				rep.Decimation.Shells = left
			}
			return rep, err
		}
	}
	parts, err := share.Targets(ctx, b, each, target)
	if err != nil {
		return scenemesh.MeshProcessReport{}, err
	}
	if parts == nil {
		return ApplyMeshModifiersCtx(ctx, b, one)
	}
	rep, err := decimateShared(ctx, b, each, one, parts, kept+target, scenemesh.CaptureSurface(b), scenemesh.SnapshotDrawableMeshes(b))
	if err == nil && rep.Decimation != nil {
		rep.Decimation.TargetTriangles = kept + target
	}
	return rep, err
}
