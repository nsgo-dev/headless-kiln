package cliassemble2

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// runDepenetrate is kiln clip depenetrate: it writes in to out with every clip of clips whose forearms, hands or shins pass into the body corrected, and the rest as they were.
func runDepenetrate(a *App, fs *flag.FlagSet, in, out, mapFile, clips string, margin, blend float64, fps int, asJSON bool) error {
	var wrong []string
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "name" || f.Name == "springs" || f.Name == "spring-loop" || f.Name == "expressions" {
			wrong = append(wrong, "-"+f.Name)
		}
	})
	if len(wrong) > 0 {
		return clicore.Usagef("clip depenetrate does not take %s: it corrects the clips in place, by name", strings.Join(wrong, ", "))
	}
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return clicore.Usagef("%q must be a .glb rig file", in)
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	if !strings.EqualFold(filepath.Ext(out), ".glb") {
		return clicore.Usagef("-o %q must end with .glb", out)
	}
	if fps < 1 || fps > 240 {
		return clicore.Usagef("-fps must be 1 to 240, got %d", fps)
	}
	if !(margin >= 0) || math.IsInf(margin, 0) {
		return clicore.Usagef("-margin must be finite and nonnegative, got %g", margin)
	}
	if !clicore.FlagSet(fs, "blend") {
		blend = animconstraints.DefaultDepenetrateBlend
	}
	if blend < 0 || blend != math.Trunc(blend) || blend > 1000 {
		return clicore.Usagef("clip depenetrate: -blend must be a whole number of frames from 0 to 1000, got %g", blend)
	}
	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: clispatial.ClipDepenetrate, Input: in}
	fail := func(err error) error {
		return a.Fail(asJSON, &doc, &doc.JSONResult, err)
	}
	bm, d, err := clispatial.LoadBoneMap(mapFile)
	if d != nil {
		doc.Diagnostics = append(doc.Diagnostics, *d)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	if err != nil {
		return fail(err)
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := modelfile.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}
	fixed, rep, err := animconstraints.Depenetrate(model, animconstraints.PenetrationOptions{Clips: clicore.SplitClipList(clips), Margin: margin, Blend: int(blend), Map: bm, FPS: fps})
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
			doc.Diagnostics = append(doc.Diagnostics, clispatial.PenetrationDiagnostic(in, c.Name, h, margin,
				"the limb cannot reach clear of the body there; key it out by hand, or lower -margin"))
		}
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (depenetrate: %d of %d clips corrected, margin %.4g m, blend %d frames)\n", out, len(fixed), len(rep.Clips), margin, int(blend))
		for _, c := range rep.Clips {
			for _, k := range c.Corrections {
				fmt.Fprintf(a.Stdout, "  %s: %s frames %s, moved up to %.4g m\n", c.Name, k.Limb, clispatial.FrameRanges(k.Frames), k.Offset)
			}
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
