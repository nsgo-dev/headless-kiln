package clispatial

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairrig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// HairAdded is what kiln clip springs gave a rig whose long hair had no joints to swing by.
type HairAdded struct {
	// Chains are the joints of each chain, from the head to the tips, and Vertices how many vertices of the hair they move.
	Chains   [][]string `json:"chains"`
	Vertices int        `json:"vertices"`
}

// BakeAllSprings is kiln clip springs without -clip: it bakes the springs of the rig glb, or keys them live, into every clip that moves its skeleton, and first gives a figure with long loose hair and no joints in it the chains kiln rig gives one (see hairrig). loop is -spring-loop. It fills doc's Clips and Hair and returns the file.
func BakeAllSprings(glb []byte, in string, bm *anim3d.BoneMap, fps int, springs, loop string, doc *ClipResult) ([]byte, error) {
	model, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", in, err)
	}
	if len(model.Skins) == 0 {
		return nil, fmt.Errorf("clip springs: %s has no skeleton; kiln clip walk,run,idle %s rigs it, makes the clips and swings its hair in them", in, in)
	}
	haired, hair, err := hairrig.Add(glb, hairrig.Options{Map: bm, Long: true})
	switch {
	case err == nil:
		doc.Hair = &HairAdded{Vertices: hair.Vertices}
		for _, ch := range hair.Chains {
			doc.Hair.Chains = append(doc.Hair.Chains, ch.Joints)
		}
		glb = haired
		if model, err = modelfile.Load(glb, nil); err != nil {
			return nil, err
		}
	case model.Extensions[gltf.ExtVRMCSpringBone] != nil || errors.Is(err, hairrig.ErrHasJoints):
		// It has springs, or joints that want a setup, which BakeSprings says.
	case errors.Is(err, hairrig.ErrNoHair):
		return nil, fmt.Errorf("clip springs: %s has no VRMC_springBone setup, and its hair cannot be given one: %w; kiln rig -chains hair,skirt fits chains to an unrigged model", in, err)
	default:
		return nil, err
	}
	joint := map[int]bool{}
	for _, sk := range model.Skins {
		for _, j := range sk.Joints {
			joint[j] = true
		}
	}
	var anims []scenecore4.GLBNodeAnimation
	for i := range model.Animations {
		src := &model.Animations[i]
		if !slices.ContainsFunc(src.Channels, func(c gltf.AnimationChannel) bool {
			return c.Path != gltf.PathWeights && joint[c.TargetNode]
		}) {
			continue
		}
		name := animslice.ClipOrIndexName(src.Name, i)
		clip := src.Name
		if clip == "" {
			clip = strconv.Itoa(i)
		}
		an, _, err := animclipedit.EditClip(model, animclipedit.EditOptions{Op: animclipedit.EditResample, Clip: clip, Map: bm, FPS: fps})
		if err != nil {
			return nil, fmt.Errorf("clip %s: %w", name, err)
		}
		an.Name = name
		cycle := loop == "yes"
		if loop == "auto" {
			var said struct {
				Loop *bool `json:"loop"`
			}
			if json.Unmarshal(src.Extras, &said) == nil && said.Loop != nil {
				cycle = *said.Loop
			} else {
				cycle = animbvh.ClipLoops(model, an)
			}
		}
		an, rep, ds, err := BakeClipSprings(model, an, cycle, bm, springs, in, true)
		if err != nil {
			return nil, fmt.Errorf("clip %s: %w", name, err)
		}
		if rep == nil {
			return nil, fmt.Errorf("clip springs: %s has no VRMC_springBone setup, and its hair follows joints of its own; kiln spring %s -joints <bones> swings those", in, in)
		}
		for _, d := range ds {
			if !slices.ContainsFunc(doc.Diagnostics, func(o diag.Diagnostic) bool { return o.Message == d.Message }) {
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
		}
		doc.Clips = append(doc.Clips, ClipResult{Op: ClipSprings, Clip: name, Springs: rep})
		anims = append(anims, an)
	}
	if len(anims) == 0 {
		return nil, fmt.Errorf("clip springs: %s has no clip that moves its skeleton; kiln clip walk,run,idle %s makes some", in, in)
	}
	out, replaced, err := scenecore6.AppendGLBAnimations(glb, anims)
	doc.Replaced = replaced
	return out, err
}

// SpringsLine says in a few words what the spring bake did, for the line of a clip, empty for a nil rep.
func SpringsLine(rep *animbvh.SpringReport, live bool) string {
	switch {
	case rep == nil:
		return ""
	case live:
		return fmt.Sprintf("%d spring chains left live", rep.Chains)
	}
	s := fmt.Sprintf("%d spring chains baked (swing %.3g deg", rep.Chains, rep.Swing)
	if rep.Loop && rep.Seam > 0 {
		s += fmt.Sprintf(", loop seam %.2g deg", rep.Seam)
	}
	if h := rep.Hair; h != nil {
		s += fmt.Sprintf(", hair at most %.2g mm in the body", 1000*h.Inside)
		if rep.Loop {
			s += fmt.Sprintf(", its loop seam %.2g mm against %.2g mm a key", 1000*h.Seam, 1000*h.Step)
		}
	}
	return s + ")"
}
