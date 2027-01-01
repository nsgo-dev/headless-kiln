package clitintmask

import (
	"errors"
	"fmt"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairrig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneskinweights"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// hairWrapper is the scene rigHair loads the file with the hair's chains in again.
const hairWrapper = "_kiln_rig_hair.scene.yaml"

// rigHair lays guides down the long loose hair of the rigged figure data holds and adds what they became to doc. It returns the file with them and its scene, or nil where there is no such hair, which is a warning when it was asked for and not when o.Long has it looked for.
func rigHair(data []byte, id, in string, doc *RigResult, o hairrig.Options) ([]byte, *sceneclothedit1.Scene, error) {
	out, hr, err := hairrig.Add(data, o)
	switch {
	case errors.Is(err, hairrig.ErrNoHair), errors.Is(err, hairrig.ErrHasJoints):
		if !o.Long {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: in, Field: "chains", Message: "the hair gets no chains: " + err.Error(), Fix: "model the locks as solids of their own over a cap on the skull, or name the hair's node or material hair"})
		}
		return nil, nil, nil
	case err != nil:
		return nil, nil, err
	}
	sc, _, err := sceneclothedit1.LoadBytes(hairWrapper, scenecore8.WrapModelYAML(id, id, "hair.glb"), scenecore2.LoadOptions{FS: fstest.MapFS{"hair.glb": &fstest.MapFile{Data: out}}})
	if err != nil || sc == nil || sc.Built == nil {
		return nil, nil, fmt.Errorf("hair: the rigged model does not load again: %v", err)
	}
	doc.SpringBones = hr.Setup
	doc.MaxInfluences = max(doc.MaxInfluences, hr.Influences)
	count := map[string]int{}
	for _, b := range sceneskinweights.SkinBonesSummary(sc.Built) {
		count[b.Name] = b.Vertices
	}
	for _, ch := range hr.Chains {
		parent := hr.Head
		for k, name := range ch.Joints {
			b := sceneautorig.AutoRigBone{Name: name, Parent: parent, Head: scenescatter.InternalVec(scenesculpt.Vec3f(ch.At[k]))}
			if b.Tail = b.Head; k+1 < len(ch.At) {
				b.Tail = scenescatter.InternalVec(scenesculpt.Vec3f(ch.At[k+1]))
			}
			doc.Bones = append(doc.Bones, b)
			parent = name
		}
		doc.Chains = append(doc.Chains, sceneautorig.AutoRigChain{Kind: autorig.ChainHair, Joints: ch.Joints})
	}
	for i := range doc.Bones {
		doc.Bones[i].Vertices = count[doc.Bones[i].Name]
	}
	return out, sc, nil
}
