package animclipedit

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// MirrorNodePairs returns doc's left and right joints, each mapped to the other, by the humanoid roles m gives them, or those inferred for a nil m, and then by their names' side markers.
func MirrorNodePairs(doc *gltf.Document, m *anim3d.BoneMap) (map[int]int, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, err
	}
	if m, err = animcore.BoneMap(doc, rig, m, "rig"); err != nil {
		return nil, err
	}
	partner, _ := mirrorPartners(rig, m)
	pairs := map[int]int{}
	for j, k := range partner {
		if j != k {
			pairs[j] = k
		}
	}
	return pairs, nil
}

// MirrorClipsFromRest mirrors the clips o selects as MirrorGLBAnimation does, except that every bone takes its counterpart's turn from the rest pose in model space instead of its counterpart's keys, sampled at fps. Rigs whose left and right bones' local axes are not mirror images of each other need it; it takes a rig standing symmetric about X = 0 and always mirrors across X.
func MirrorClipsFromRest(glb []byte, o animslice.AnimMirrorOptions, m *anim3d.BoneMap, fps int) ([]byte, animslice.AnimMirrorReport, error) {
	rep := animslice.AnimMirrorReport{Axis: "x", FromRest: true}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animmirror: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animmirror: input GLB contains no animations")
	}
	var targets []int
	if sel := strings.TrimSpace(o.Clip); sel != "" {
		ai := animcore.FindClipIndex(doc, sel)
		if ai < 0 {
			return nil, rep, diag.Usagef("animmirror: clip %q not found (available: %v)", o.Clip, animcore.AvailableClipNames(doc))
		}
		targets = []int{ai}
	} else {
		for ai := range doc.Animations {
			targets = append(targets, ai)
		}
	}
	name := strings.TrimSpace(o.Name)
	if name != "" && len(targets) > 1 {
		return nil, rep, diag.Usagef("animmirror: -name %q cannot be used when mirroring %d clips; specify -clip", name, len(targets))
	}
	var anims []scenecore4.GLBNodeAnimation
	written := map[string]bool{}
	for _, ai := range targets {
		src := doc.Animations[ai]
		an, er, err := EditClip(doc, EditOptions{Op: EditMirror, Clip: animcore.ClipSelectorName(doc, strconv.Itoa(ai)), Map: m, FPS: fps})
		if err != nil {
			return nil, rep, err
		}
		an.Name = animslice.MirrorClipName(src.Name, ai, name, strings.TrimSpace(o.Suffix), o.KeepOriginal)
		anims = append(anims, an)
		written[an.Name] = true
		rep.ClipsMirrored++
		rep.ChannelsMirrored += len(an.Channels)
		rep.BonePairsSwapped = len(er.Pairs)
		rep.Clips = append(rep.Clips, animslice.AnimMirrorClipInfo{SourceName: src.Name, OutputName: an.Name, Duration: er.Duration, Channels: len(an.Channels)})
	}
	// The new clips follow the old ones, less those whose name a new one takes.
	out, _, err := scenecore6.AppendGLBAnimations(glb, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("animmirror: %w", err)
	}
	if !o.KeepOriginal {
		var entries []animcore.AsliceAnimEntry
		at, dropped := 0, false
		for ai, a := range doc.Animations {
			if a.Name != "" && written[a.Name] {
				continue
			}
			if slices.Contains(targets, ai) {
				dropped = true
			} else {
				entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: at, ExtrasFrom: -1})
			}
			at++
		}
		for range anims {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: at, ExtrasFrom: -1})
			at++
		}
		if dropped {
			if out, err = animslice.AsliceRepackGLB(out, entries); err != nil {
				return nil, rep, fmt.Errorf("animmirror: repack glb: %w", err)
			}
		}
	}
	return out, rep, nil
}
