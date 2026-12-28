package scenemeshops

import (
	"context"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyMeshModifiersProtected is ApplyMeshModifiersCtx with its decimation weighted toward regions: the modifiers before decimation run first, then the decimation runs on positions warped by the regions and the result is warped back, then the modifiers after it run. Regions are in the rest world coordinates the decimation sees, before -center, -ground and -normalize-size. With opts.Share that decimation shares its triangles among the parts as it says. Without regions and opts.Share, or without decimation, it is ApplyMeshModifiersCtx.
func ApplyMeshModifiersProtected(ctx context.Context, b *scenemodel.Built, opts scenemesh.MeshProcessOptions, regions []scenemesh.ProtectRegion) (scenemesh.MeshProcessReport, error) {
	decimates := opts.TargetTriangles > 0 || (opts.DecimateRatio > 0 && opts.DecimateRatio < 1)
	if opts.JoinParts || !decimates {
		opts.Share = nil
	}
	if (len(regions) == 0 && opts.Share == nil) || !decimates {
		return ApplyMeshModifiersCtx(ctx, b, opts)
	}
	pre := scenemesh.MeshProcessOptions{Repair: opts.Repair, Cleanup: opts.Cleanup, SubdivideLevels: opts.SubdivideLevels, Organic: opts.Organic}
	mid := scenemesh.MeshProcessOptions{DecimateRatio: opts.DecimateRatio, TargetTriangles: opts.TargetTriangles, WholeModel: opts.WholeModel, MaxError: opts.MaxError, FreeSeams: opts.FreeSeams, JoinParts: opts.JoinParts, Simplify: opts.Simplify}
	post := opts
	post.Repair, post.Cleanup, post.SubdivideLevels, post.Organic = false, scenemesh.CleanupOptions{}, 0, scenemesh.OrganicDeformOptions{}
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
	finish := func(midRep scenemesh.MeshProcessReport) (scenemesh.MeshProcessReport, error) {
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
			return rep, err
		}
		return finish(midRep)
	}
	resolved, err := scenemesh.ResolveProtectRegions(b, regions)
	if err != nil {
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
