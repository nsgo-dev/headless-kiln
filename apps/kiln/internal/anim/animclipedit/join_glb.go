package animclipedit

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// JoinAnchors are the anchors JoinClipsGLB lines two clips of a humanoid rig up by: the hips at the middle of the overlap, a foot planted through it, the support foot detected in it or the hips' velocities.
var JoinAnchors = []string{"hips", "left", "right", "auto", "velocity"}

// JoinClipsGLB chains o.Clips into the clip o.OutName as ConcatAnimGLB does, lining each up with what comes before it at one of JoinAnchors, given in o.Anchor, on the whole skeleton sampled at o.FPS. match searches that many seconds into each next clip for its closest pose and starts it there. A zero o.BlendSec overlaps a quarter of the shorter clip. A clip of o.OutName is replaced, and needs o.Replace.
func JoinClipsGLB(glb []byte, o animslice.AnimConcatOptions, m *anim3d.BoneMap, match float64) ([]byte, animslice.AnimConcatReport, error) {
	rep := animslice.AnimConcatReport{OutName: o.OutName, FPS: o.FPS, BlendSec: animcore.R6(o.BlendSec), Anchor: o.Anchor}
	if len(o.Clips) < 2 {
		return nil, rep, fmt.Errorf("animconcat: at least 2 clips are required, got %d", len(o.Clips))
	}
	if fps := int(o.FPS); fps < 1 || float64(fps) != o.FPS {
		return nil, rep, diag.Usagef("animconcat: -anchor %s takes a whole number of frames per second, got %g", o.Anchor, o.FPS)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animconcat: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animconcat: input GLB contains no animations")
	}
	for _, c := range o.Clips {
		if animcore.FindClipIndex(doc, c) < 0 {
			return nil, rep, diag.Usagef("animconcat: clip %q not found (available: %v)", c, animcore.AvailableClipNames(doc))
		}
	}
	if !o.Replace && animcore.FindAnimationIndex(doc, o.OutName) >= 0 {
		return nil, rep, diag.Usagef("animconcat: the model already has a clip %q; pass -replace to put the new one in its place, or another -name", o.OutName)
	}
	label := func(sel string) string {
		ai := animcore.FindClipIndex(doc, sel)
		return animslice.ClipOrIndexName(doc.Animations[ai].Name, ai)
	}

	// What has been joined so far plays as a clip of its own beside the source clips, under a name none of them has.
	joined := o.OutName + "~joined"
	for animcore.FindClipIndex(doc, joined) >= 0 {
		joined += "~"
	}
	first := o.Clips[0]
	var an scenecore4.GLBNodeAnimation
	stage := doc
	for i, next := range o.Clips[1:] {
		var er EditReport
		if an, er, err = EditClip(stage, EditOptions{Op: EditJoin, Clip: first, Next: next, Anchor: o.Anchor, Match: match, Map: m, FPS: int(o.FPS), Blend: o.BlendSec}); err != nil {
			return nil, rep, err
		}
		if i == 0 {
			rep.Segments = append(rep.Segments, animslice.AnimConcatSegment{Clip: label(first), End: er.SourceDuration, Duration: er.SourceDuration})
		}
		start := er.SourceDuration - er.Overlap
		rep.Segments = append(rep.Segments, animslice.AnimConcatSegment{Clip: label(next), Start: animcore.R6(start), End: er.Duration, Duration: animcore.R6(er.Duration - start), BlendIn: er.Overlap, From: er.NextStart, Anchor: er.Anchor})
		rep.Duration, rep.Frames, rep.Channels = er.Duration, er.Frames, len(an.Channels)
		if i == len(o.Clips)-2 {
			break
		}
		an.Name = joined
		staged, _, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
		if err != nil {
			return nil, rep, fmt.Errorf("animconcat: %w", err)
		}
		if stage, err = modelfile.Load(staged, nil); err != nil {
			return nil, rep, fmt.Errorf("animconcat: %w", err)
		}
		first = joined
	}
	an.Name = strings.TrimSpace(o.OutName)
	out, replaced, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
	if err != nil {
		return nil, rep, fmt.Errorf("animconcat: %w", err)
	}
	rep.TotalAnimations = len(doc.Animations) - len(replaced) + 1
	if o.Only {
		if out, err = animslice.AsliceRepackGLB(out, []animcore.AsliceAnimEntry{{KeepIndex: rep.TotalAnimations - 1, ExtrasFrom: -1}}); err != nil {
			return nil, rep, fmt.Errorf("animconcat: repack glb: %w", err)
		}
		rep.TotalAnimations = 1
	}
	return out, rep, nil
}
