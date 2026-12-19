package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
)

// clipDepenetrate is the clip operation that moves limbs out of the body.
const clipDepenetrate = "depenetrate"

func init() {
	clipFlags[clipDepenetrate] = []string{"clips", "map", "margin", "blend"}
}

// runDepenetrate is kiln clip depenetrate: it writes in to out with every clip of clips whose forearms, hands or shins pass into the body corrected, and the rest as they were.
func runDepenetrate(a *app, fs *flag.FlagSet, in, out, mapFile, clips string, margin, blend float64, fps int, asJSON bool) error {
	var wrong []string
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "name" || f.Name == "springs" || f.Name == "spring-loop" || f.Name == "expressions" {
			wrong = append(wrong, "-"+f.Name)
		}
	})
	if len(wrong) > 0 {
		return usagef("clip depenetrate does not take %s: it corrects the clips in place, by name", strings.Join(wrong, ", "))
	}
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return usagef("%q must be a .glb rig file", in)
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	if !strings.EqualFold(filepath.Ext(out), ".glb") {
		return usagef("-o %q must end with .glb", out)
	}
	if fps < 1 || fps > 240 {
		return usagef("-fps must be 1 to 240, got %d", fps)
	}
	if !(margin >= 0) || math.IsInf(margin, 0) {
		return usagef("-margin must be finite and nonnegative, got %g", margin)
	}
	if !flagSet(fs, "blend") {
		blend = animconstraints.DefaultDepenetrateBlend
	}
	if blend < 0 || blend != math.Trunc(blend) || blend > 1000 {
		return usagef("clip depenetrate: -blend must be a whole number of frames from 0 to 1000, got %g", blend)
	}
	doc := clipResult{result: result{Version: jsonVersion, Command: "clip"}, Op: clipDepenetrate, Input: in}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	bm, d, err := loadBoneMap(mapFile)
	if d != nil {
		doc.Diagnostics = append(doc.Diagnostics, *d)
		return a.finish(asJSON, &doc, &doc.result)
	}
	if err != nil {
		return fail(err)
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := gltf.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}
	fixed, rep, err := animconstraints.Depenetrate(model, animconstraints.PenetrationOptions{Clips: splitClipList(clips), Margin: margin, Blend: int(blend), Map: bm, FPS: fps})
	if err != nil {
		return fail(err)
	}
	if len(fixed) > 0 {
		var replaced []string
		if glb, replaced, err = scenecore6.AppendGLBAnimations(glb, fixed); err != nil {
			return fail(err)
		}
		doc.Replaced = replaced
	}
	if err := mediaexr.WriteFile(out, glb); err != nil {
		return fail(err)
	}
	doc.Output, doc.Depenetrate = out, &rep
	for _, c := range rep.Clips {
		for _, h := range c.Remaining {
			doc.Diagnostics = append(doc.Diagnostics, penetrationDiagnostic(in, c.Name, h, margin,
				"the limb cannot reach clear of the body there; key it out by hand, or lower -margin"))
		}
	}
	if !asJSON {
		fmt.Fprintf(a.stdout, "%s (depenetrate: %d of %d clips corrected, margin %.4g m, blend %d frames)\n", out, len(fixed), len(rep.Clips), margin, int(blend))
		for _, c := range rep.Clips {
			for _, k := range c.Corrections {
				fmt.Fprintf(a.stdout, "  %s: %s frames %s, moved up to %.4g m\n", c.Name, k.Limb, frameRanges(k.Frames), k.Offset)
			}
		}
	}
	return a.finish(asJSON, &doc, &doc.result)
}

// frameRanges writes 1-based inclusive frame ranges as 3-7,12.
func frameRanges(rs [][2]int) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = fmt.Sprint(r[0])
		if r[1] != r[0] {
			parts[i] += fmt.Sprintf("-%d", r[1])
		}
	}
	return strings.Join(parts, ",")
}

// penetrationDiagnostic is the anim-penetration warning for hit h in clip of the rig at path.
func penetrationDiagnostic(path, clip string, h animconstraints.PenetrationHit, margin float64, fix string) diag.Diagnostic {
	how := fmt.Sprintf("%s m into", num(-h.Clearance))
	if h.Clearance >= 0 {
		how = fmt.Sprintf("within %s m of", num(h.Clearance))
	}
	frames := 0
	for _, r := range h.Frames {
		frames += r[1] - r[0] + 1
	}
	return diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeAnimPenetration, Stage: diag.StageSweep, File: path, Object: h.Limb, Frames: h.Frames,
		Message: fmt.Sprintf("clip %q: %s comes within the %s m margin of %s in %d frames (%s), %s it at frame %d", clip, h.Limb, num(margin), h.Body, frames, frameRanges(h.Frames), how, h.Deepest),
		Fix:     fix}
}
