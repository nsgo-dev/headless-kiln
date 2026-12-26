package scenemeshops

import (
	"context"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildLODChain generates a calibrated, GPU-optimized LOD chain from b.
// Each level is simplified from the original base mesh using Kiln's QEM simplifier
// (preserving UV seams, vertex colors, skins and morph targets), then reordered with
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

	restore := scenemesh.SnapshotDrawableMeshes(b)
	defer restore()

	baseSurface := scenemesh.CaptureSurface(b)
	if baseSurface.Triangles() == 0 {
		return nil, fmt.Errorf("lodgen: model has no visible triangles")
	}

	// A level counts the parts of every drawable, and the hidden ones among them keep all their triangles.
	baseTriangles := 0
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

	hiddenTriangles := baseTriangles - baseSurface.Triangles()

	levels := make([]scenelod.LODGenLevel, len(ratios))
	reports := make([]scenelod.LODGenLevelReport, len(ratios))

	var lod0Surface *scenemesh.RestSurface
	var sphereRadius, bboxDiag float64

	for i, ratio := range ratios {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		restore()

		keep := ratio
		if opts.MinTriangles > 0 {
			keep = max(keep, float64(opts.MinTriangles)/float64(baseSurface.Triangles()))
		}
		if keep < 1.0 {
			_, err := ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{
				DecimateRatio: float32(keep),
				MaxError:      opts.MaxError,
				Simplify:      opts.Simplify,
			})
			if err != nil {
				return nil, fmt.Errorf("lod %d (ratio %g): %w", i, ratio, err)
			}
		}

		optRep := scenemesh.OptimizeBuilt(b, scenemesh.OptimizeOptions{CacheSize: cacheSize})

		var maxErr, meanErr float64
		if i == 0 {
			lod0Surface = scenemesh.CaptureSurface(b)
			sphereRadius, bboxDiag = scenelod.BoundingSphereMetrics(lod0Surface.Tris)
			if keep < 1.0 {
				dev := baseSurface.Deviation(b, math3d.Mat4Identity())
				maxErr, meanErr = dev.Max, dev.Mean
			}
		} else {
			dev := lod0Surface.Deviation(b, math3d.Mat4Identity())
			maxErr, meanErr = dev.Max, dev.Mean
		}

		rep := scenelod.LODGenLevelReport{
			Level:           i,
			Ratio:           ratio,
			TargetTriangles: hiddenTriangles + int(math.Round(min(keep, 1)*float64(baseSurface.Triangles()))),
			RatioReached:    scenelod.RoundTo(float64(optRep.After.Triangles)/float64(baseTriangles), 4),
			Triangles:       optRep.After.Triangles,
			Vertices:        optRep.After.Vertices,
			ACMR:            scenelod.RoundTo(optRep.After.ACMR, 4),
			ATVR:            scenelod.RoundTo(optRep.After.ATVR, 4),
			MaxError:        scenelod.RoundTo(maxErr, 6),
			MeanError:       scenelod.RoundTo(meanErr, 6),
		}
		reports[i] = rep
		levels[i] = scenelod.LODGenLevel{
			Report: rep,
			Parts:  scenelod.CaptureLODParts(b),
		}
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
