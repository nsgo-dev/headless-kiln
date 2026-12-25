package scenelodgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ExportLODLevelGLB exports a single LOD level from chain as a standalone binary glTF (.glb), restoring b to its original geometry before returning. A level whose skins bind fewer joints (ApplyBoneLOD) still carries its finest level's whole skeleton and every animation channel, so every level file of a character shares one skeleton; only its skins' joints are the subset.
func ExportLODLevelGLB(b *scenemodel.Built, level scenelod.LODGenLevel, anims []scenemodel.GLBAnimation) ([]byte, error) {
	if b == nil {
		return nil, fmt.Errorf("lodgen: built scene is nil")
	}
	restore := scenemesh.SnapshotDrawableMeshes(b)
	defer restore()

	scenelod.RestoreLODParts(level.Parts)
	defer scenelod.SwapLODSkins(level.Skins)()
	// KeepSkeleton writes the joints a reduced skin drops as nodes of the skeleton, which the clips still key.
	data, _, err := sceneexportglb.ExportGLBWith(b, scenemodel.ExportOptions{Animations: anims, Cameras: true, KeepSkeleton: true})
	return data, err
}

// ExportCombinedLODGLB exports all levels of chain into a single multi-LOD binary glTF (.glb)
// with sibling nodes named <base>_LOD0, <base>_LOD1, ..., restoring b before returning.
func ExportCombinedLODGLB(b *scenemodel.Built, chain *scenelod.LODGenChain, anims []scenemodel.GLBAnimation) ([]byte, scenelod.LODAttachment, error) {
	if b == nil {
		return nil, scenelod.LODAttachment{}, fmt.Errorf("lodgen: built scene is nil")
	}
	if chain == nil || len(chain.Levels) == 0 {
		return nil, scenelod.LODAttachment{}, fmt.Errorf("lodgen: empty LOD chain")
	}

	restore := scenemesh.SnapshotDrawableMeshes(b)
	defer restore()

	scenelod.RestoreLODParts(chain.Levels[0].Parts)

	// Ensure every visible finest-level node carries an explicit _LOD0 suffix so the
	// combined GLB contains <base>_LOD0, <base>_LOD1, ... consistently.
	type savedName struct {
		drawable       *scenemodel.Drawable
		name, meshName string
	}
	var saved []savedName
	defer func() {
		for _, s := range saved {
			s.drawable.Node.Name, s.drawable.MeshName = s.name, s.meshName
		}
	}()

	meshIdx := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || len(d.Parts) == 0 || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		orig := d.Node.Name
		if _, lv, ok := gltf.ParseLODNodeName(orig); ok && lv == 0 {
			continue
		}
		base := orig
		if base == "" {
			base = fmt.Sprintf("mesh_%d", meshIdx)
		}
		meshIdx++
		saved = append(saved, savedName{drawable: d, name: orig, meshName: d.MeshName})
		d.Node.Name = scenelod.LodName(base, 0)
		if d.MeshName != "" {
			d.MeshName = scenelod.LodName(strings.TrimSuffix(d.MeshName, "_LOD0"), 0)
		}
	}

	var att scenelod.LODAttachment
	if len(chain.Levels) > 1 {
		coarse := make([]scenelod.LODParts, len(chain.Levels)-1)
		skins := make([]map[*scenemodel.Drawable]*scenemodel.Skin, len(coarse))
		for i := range coarse {
			coarse[i], skins[i] = chain.Levels[i+1].Parts, chain.Levels[i+1].Skins
		}
		var detach func()
		var err error
		if att, detach, err = scenelod.AttachLODLevels(b, coarse, scenelod.LODAttachOptions{Skins: skins}); err != nil {
			return nil, att, err
		}
		defer detach()
	}
	if chain.Card != nil {
		removeCard, err := addLODCard(b, chain.Card.Drawable, len(chain.Levels))
		if err != nil {
			return nil, att, err
		}
		defer removeCard()
	}

	data, _, err := sceneexportglb.ExportGLBWith(b, scenemodel.ExportOptions{Animations: anims, Cameras: true, LODs: len(chain.Levels) > 1})
	if err != nil {
		return nil, att, err
	}
	return data, att, nil
}

// addLODCard adds card, a drawable in world space, to b as level of the first visible drawable whose node ExportCombinedLODGLB named <base>_LOD0: a sibling node named <base>_LOD<level>, the only node at that level, so engines that group a file's <name>_LOD<n> nodes by level, as Unity and Unreal do, draw the card alone there. The card keeps its own material, under a MaterialID and MeshID of its own. The returned function removes it again.
func addLODCard(b *scenemodel.Built, card *scenemodel.Drawable, level int) (func(), error) {
	var anchor *scenemodel.Drawable
	var base string
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || len(d.Parts) == 0 || !scenecore4.NodeChainVisible(d.Node) || d.Node.Parent() == nil {
			continue
		}
		if lb, lv, ok := gltf.ParseLODNodeName(d.Node.Name); ok && lv == 0 {
			anchor, base = d, lb
			break
		}
	}
	if anchor == nil {
		return nil, fmt.Errorf("lodgen: no named node to hold the far card")
	}
	parent := anchor.Node.Parent()
	name := scenelod.LodName(base, level)
	for _, ch := range parent.Children() {
		if ch.Name == name {
			return nil, fmt.Errorf("lodgen: a node is already named %q", name)
		}
	}
	// The card was built in world space; its node sits under parent, so its vertices move into parent's space.
	toLocal, ok := parent.WorldMatrix().Inverse()
	if !ok {
		return nil, fmt.Errorf("lodgen: node %q has a singular transform", parent.Name)
	}
	normalTo := parent.WorldMatrix().Transpose()
	var nextMesh, nextMat uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			nextMesh = max(nextMesh, p.MeshID+1)
			nextMat = max(nextMat, p.MaterialID+1)
			for _, lv := range p.LODs {
				nextMesh = max(nextMesh, lv.MeshID+1)
				if lv.Material != nil {
					nextMat = max(nextMat, lv.MaterialID+1)
				}
			}
		}
	}
	parts := make([]scenemodel.Part, len(card.Parts))
	for i, p := range card.Parts {
		m := p.Mesh
		m.Positions = make([]math3d.Vec3, len(p.Mesh.Positions))
		for j, v := range p.Mesh.Positions {
			m.Positions[j] = toLocal.TransformPoint(v)
		}
		if len(p.Mesh.Normals) > 0 {
			m.Normals = make([]math3d.Vec3, len(p.Mesh.Normals))
			for j, n := range p.Mesh.Normals {
				m.Normals[j] = normalTo.TransformDir(n).Norm()
			}
		}
		m.Tangents = nil
		if err := sceneuvpack.RegeneratePartTangents(&m); err != nil {
			return nil, fmt.Errorf("lodgen: far card tangents: %w", err)
		}
		p.Mesh = m
		p.MeshID = nextMesh + uint32(i)
		p.MaterialID = nextMat + uint32(i)
		p.LODs = nil
		parts[i] = p
	}
	node := scene3d.NewNode(name)
	node.Layer = anchor.Node.Layer
	if err := parent.AddChild(node); err != nil {
		return nil, err
	}
	nd := &scenemodel.Drawable{Node: node, Object: name, Parts: parts}
	b.Drawables = append(b.Drawables, nd)
	return func() {
		parent.RemoveChild(node)
		if i := slices.Index(b.Drawables, nd); i >= 0 {
			b.Drawables = slices.Delete(b.Drawables, i, i+1)
		}
	}, nil
}
