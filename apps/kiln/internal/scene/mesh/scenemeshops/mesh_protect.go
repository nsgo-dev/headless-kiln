package scenemeshops

import (
	"context"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyMeshModifiersProtected is ApplyMeshModifiersCtx with its decimation weighted toward regions: the modifiers before decimation run first, then the decimation runs on positions warped by the regions and the result is warped back, then the modifiers after it run. Regions are in the rest world coordinates the decimation sees, before -center, -ground and -normalize-size. With opts.Share that decimation shares its triangles among the parts as it says. A coat of fur keeps whole shells, as many of them as its share of the triangles, and the other parts share the rest. Without regions, opts.Share and fur, or without decimation, it is ApplyMeshModifiersCtx.
func ApplyMeshModifiersProtected(ctx context.Context, b *scenemodel.Built, opts scenemesh.MeshProcessOptions, regions []scenemesh.ProtectRegion) (scenemesh.MeshProcessReport, error) {
	decimates := opts.TargetTriangles > 0 || (opts.DecimateRatio > 0 && opts.DecimateRatio < 1)
	if opts.JoinParts || !decimates {
		opts.Share = nil
	}
	if !decimates || len(regions) == 0 && opts.Share == nil && furcoat.LevelsOf(b).Shells == 0 {
		return ApplyMeshModifiersCtx(ctx, b, opts)
	}
	pre, post := opts.SplitAtDecimation()
	mid := scenemesh.MeshProcessOptions{DecimateRatio: opts.DecimateRatio, TargetTriangles: opts.TargetTriangles, WholeModel: opts.WholeModel, MaxError: opts.MaxError, FreeSeams: opts.FreeSeams, JoinParts: opts.JoinParts, JoinMeeting: opts.JoinMeeting, LockBorder: opts.LockBorder, Simplify: opts.Simplify, KeepHidden: opts.KeepHidden}
	post.DecimateRatio, post.TargetTriangles, post.MaxError, post.FreeSeams = 0, 0, 0, false
	post.WholeModel, post.Share = false, nil

	rep, err := ApplyMeshModifiersCtx(ctx, b, pre)
	if err != nil {
		return rep, err
	}
	decimate := ApplyMeshModifiersCtx
	if mid.Share = opts.Share; mid.Share != nil {
		decimate = decimateByShare
	}
	fur := furcoat.LevelsOf(b)
	furShare := 1.0
	if fur.Shells > 0 {
		furShare = furLeft(b, fur, &mid)
		fur.Off()
	}
	finish := func(midRep scenemesh.MeshProcessReport) (scenemesh.MeshProcessReport, error) {
		if fur.Shells > 0 {
			if err := redress(b, fur, furShare, midRep.Decimation); err != nil {
				return rep, err
			}
		}
		postRep, err := ApplyMeshModifiersCtx(ctx, b, post)
		if err != nil {
			return rep, err
		}
		postRep.BeforeTriangles, postRep.BeforeVertices = rep.BeforeTriangles, rep.BeforeVertices
		postRep.Repair, postRep.Cleanup = rep.Repair, rep.Cleanup
		postRep.Decimation = midRep.Decimation
		return postRep, nil
	}
	if len(regions) == 0 {
		midRep, err := decimate(ctx, b, mid)
		if err != nil {
			fur.Reset()
			return rep, err
		}
		return finish(midRep)
	}
	resolved, err := scenemesh.ResolveProtectRegions(b, regions)
	if err != nil {
		fur.Reset()
		return rep, err
	}
	warp := scenemesh.NewImportanceWarp(resolved)
	warped := scenemesh.WarpParts(b, warp.Forward)
	needTangents := map[*scenemodel.Part]bool{}
	for p := range warped {
		needTangents[p] = len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil
	}
	midRep, err := decimate(ctx, b, mid)
	// A part the decimation left alone still holds the warped slice: give it back its original positions exactly. Every other part gets new vertices, which go back through the inverse warp.
	for p, s := range warped {
		if len(s[1]) > 0 && len(p.Mesh.Positions) == len(s[1]) && &p.Mesh.Positions[0] == &s[1][0] {
			p.Mesh.Positions = s[0]
		}
	}
	unwarped := map[*scenemodel.Part]bool{}
	for p, s := range warped {
		unwarped[p] = len(s[0]) > 0 && len(p.Mesh.Positions) > 0 && &p.Mesh.Positions[0] == &s[0][0]
	}
	scenemesh.WarpPartsExcept(b, warp.Inverse, unwarped)
	if err != nil {
		return rep, fmt.Errorf("protected decimation: %w", err)
	}
	// The decimation generated tangents from the warped positions, which the warp's tangential stretch rotates; generate them again from the positions the part ends with.
	for p, skip := range unwarped {
		n := len(p.Mesh.Positions)
		if skip || !needTangents[p] || n == 0 || len(p.Mesh.UVs) != n {
			continue
		}
		m := p.Mesh
		hadNormals := len(m.Normals) == n
		if err := scenemesh.GltfTangents(&m); err != nil {
			return rep, fmt.Errorf("protected decimation tangents: %w", err)
		}
		if !hadNormals {
			m.Normals = nil
		}
		p.Mesh = m
	}
	postRep, err := finish(midRep)
	if err != nil {
		return rep, err
	}
	postRep.Protected = resolved
	return postRep, nil
}

// furMost is the most of a decimated model's triangles the fewest shells that look like fur may take; a smaller model goes bare.
const furMost = 0.45

// furLeft is the share of its shells fur keeps in the decimation mid of b, whose budget it leaves to the other parts.
func furLeft(b *scenemodel.Built, fur *furcoat.Levels, mid *scenemesh.MeshProcessOptions) float64 {
	all := 0
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			all += partTriangles(&d.Parts[pi])
		}
	}
	whole := mid.TargetTriangles > 0 && (mid.WholeModel || mid.JoinParts)
	share := float64(mid.DecimateRatio)
	if whole {
		share = min(float64(mid.TargetTriangles)/float64(max(all, 1)), 1)
	}
	left, _ := fur.Left(share)
	if left == 0 && share > 0 {
		if least, _ := fur.Left(fur.Least()); float64(least) <= furMost*share*float64(all) {
			share, left = fur.Least(), least
		}
	}
	if !whole {
		return share
	}
	mid.TargetTriangles = max(mid.TargetTriangles-left, 1)
	return share
}

// redress puts share of the shells of fur back on b and counts them in dec.
func redress(b *scenemodel.Built, fur *furcoat.Levels, share float64, dec *scenemesh.DecimationReport) error {
	tris, _, err := fur.On(share)
	if err != nil {
		return err
	}
	furcoat.Shed(b)
	if dec == nil {
		return nil
	}
	_, shells := fur.Left(share)
	dec.Fur = &scenemesh.FurReport{SourceShells: fur.Shells, Shells: shells}
	dec.SourceTriangles, dec.TargetTriangles, dec.Triangles = dec.SourceTriangles+fur.Triangles, dec.TargetTriangles+tris, dec.Triangles+tris
	dec.RatioReached = scenecore3.Round4Topo(float64(dec.Triangles) / float64(dec.SourceTriangles))
	return nil
}
