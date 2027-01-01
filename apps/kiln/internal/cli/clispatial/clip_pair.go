package clispatial

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// ClipPair is the clip operation that generates a paired animation of two characters, its kind given in place of the rig.
const ClipPair = "pair"

func init() {
	ClipFlags[ClipPair] = []string{"rig-a", "rig-b", "o-b", "map", "map-b", "duration"}
}

// PairSidecarVersion is the version of the sidecar clip pair writes beside its output.
const PairSidecarVersion = 1

// PairFlags are the flags only clip pair takes.
type PairFlags struct {
	rigA, rigB, outB, mapB string
}

func (f *PairFlags) Register(fs *flag.FlagSet) {
	fs.StringVar(&f.rigA, "rig-a", "", "pair: character A's rig `file` (.glb), which stands at the origin facing +Z")
	fs.StringVar(&f.rigB, "rig-b", "", "pair: character B's rig `file` (.glb), which faces A from the distance the pair needs (default -rig-a)")
	fs.StringVar(&f.outB, "o-b", "", "pair: output `file` (.glb) for B's clip when -rig-b is another rig (default <rig-b stem>.clips.glb; with one rig both clips go to -o)")
	fs.StringVar(&f.mapB, "map-b", "", "pair: the boneMap YAML `file` for -rig-b (default -map)")
}

// Run is clip pair: kind generated on -rig-a and -rig-b, each clip added to its rig's output and the pair's alignment and shared events written to <-o stem>.pair.json. A usage error comes back as the error; any other failure is in the result.
func (f *PairFlags) Run(fs *flag.FlagSet, kind, out, name, mapFile string, fps int, duration float64, durationSet bool, springs, springLoop string) (*ClipResult, string, error) {
	if !slices.Contains(animbvh.PairKinds, kind) {
		return nil, "", clicore.Usagef("clip pair takes a kind, %s, got %q", strings.Join(animbvh.PairKinds, ", "), kind)
	}
	if clicore.FlagSet(fs, "expressions") {
		return nil, "", clicore.Usagef("clip pair does not take -expressions")
	}
	if f.rigA == "" {
		return nil, "", clicore.Usagef("clip pair needs -rig-a, character A's rig")
	}
	if f.rigB == "" {
		f.rigB = f.rigA
	}
	for _, v := range []struct{ flag, path string }{{"rig-a", f.rigA}, {"rig-b", f.rigB}} {
		if !strings.EqualFold(filepath.Ext(v.path), ".glb") {
			return nil, "", clicore.Usagef("-%s %q must be a .glb, which clip adds the clip to", v.flag, v.path)
		}
	}
	same := filepath.Clean(f.rigA) == filepath.Clean(f.rigB)
	if out == "" {
		out = strings.TrimSuffix(f.rigA, filepath.Ext(f.rigA)) + ".clips.glb"
	}
	outB := f.outB
	if outB == "" {
		outB = out
		if !same {
			outB = strings.TrimSuffix(f.rigB, filepath.Ext(f.rigB)) + ".clips.glb"
		}
	}
	for _, v := range []struct{ flag, path string }{{"o", out}, {"o-b", outB}} {
		if !strings.EqualFold(filepath.Ext(v.path), ".glb") {
			return nil, "", clicore.Usagef("-%s %q must end with .glb", v.flag, v.path)
		}
	}
	if filepath.Clean(out) == filepath.Clean(outB) && !same {
		return nil, "", clicore.Usagef("-o-b must name another file than -o when -rig-b is another rig")
	}
	if fps < 1 || fps > 240 {
		return nil, "", clicore.Usagef("-fps must be 1 to 240, got %d", fps)
	}
	if springs != animbvh.SpringsBake && springs != animbvh.SpringsLive && springs != animbvh.SpringsOff {
		return nil, "", clicore.Usagef("-springs must be bake, live or off, got %q", springs)
	}
	if springLoop != "auto" && springLoop != "yes" && springLoop != "no" {
		return nil, "", clicore.Usagef("-spring-loop must be auto, yes or no, got %q", springLoop)
	}
	if !durationSet {
		duration = 0
	}
	if durationSet && !(duration > 0 && duration <= 60) {
		return nil, "", clicore.Usagef("clip pair -duration must be above 0 and at most 60 seconds, got %g", duration)
	}
	if f.mapB == "" {
		f.mapB = mapFile
	}
	if name == "" {
		name = kind
	}
	doc := &ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: ClipPair, Input: f.rigA}
	fail := func(err error) (*ClipResult, string, error) {
		doc.Error = err.Error()
		return doc, "", nil
	}
	o := animbvh.PairOptions{Kind: kind, FPS: fps, Duration: duration}
	var glbs [2][]byte
	var models [2]*gltf.Document
	for i, v := range []struct{ rig, bm string }{{f.rigA, mapFile}, {f.rigB, f.mapB}} {
		bm, d, err := LoadBoneMap(v.bm)
		if d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
			return doc, "", nil
		}
		if err != nil {
			return fail(err)
		}
		if i == 0 {
			o.MapA = bm
		} else {
			o.MapB = bm
		}
		if glbs[i], err = os.ReadFile(v.rig); err != nil {
			return fail(err)
		}
		if models[i], err = modelfile.Load(glbs[i], nil); err != nil {
			return fail(fmt.Errorf("load %s: %w", v.rig, err))
		}
	}
	anims, rep, err := animbvh.Pair(models[0], models[1], o)
	if err != nil {
		return fail(err)
	}
	for i := range anims {
		anims[i].Name = name + "_" + rep.Roles[i].Role
		if springs != animbvh.SpringsOff {
			// A pair is a one-shot, its springs settling from rest unless -spring-loop yes.
			bm := o.MapA
			if i == 1 {
				bm = o.MapB
			}
			var sp *animbvh.SpringReport
			var ds []diag.Diagnostic
			anims[i], sp, ds, err = BakeClipSprings(models[i], anims[i], springLoop == "yes", bm, springs, []string{f.rigA, f.rigB}[i], false)
			if i == 0 || !same {
				doc.Diagnostics = append(doc.Diagnostics, ds...)
			}
			if err != nil {
				return fail(err)
			}
			if sp != nil {
				doc.Springs = sp
			}
		}
	}
	writes := []struct {
		glb   []byte
		path  string
		anims []scenecore4.GLBNodeAnimation
	}{{glbs[0], out, anims[:1]}, {glbs[1], outB, anims[1:]}}
	if filepath.Clean(out) == filepath.Clean(outB) {
		writes = writes[:1]
		writes[0].anims = anims[:]
	}
	for _, w := range writes {
		data, replaced, err := scenecore6.AppendGLBAnimations(w.glb, w.anims)
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(w.path, data); err != nil {
			return fail(err)
		}
		doc.Replaced = append(doc.Replaced, replaced...)
	}
	for i, v := range [2][2]string{{f.rigA, out}, {f.rigB, outB}} {
		rep.Roles[i].Clip, rep.Roles[i].Rig, rep.Roles[i].Output = anims[i].Name, v[0], v[1]
	}
	sidecar := strings.TrimSuffix(out, filepath.Ext(out)) + ".pair.json"
	js, err := json.MarshalIndent(struct {
		Version int `json:"version"`
		animbvh.PairReport
	}{PairSidecarVersion, rep}, "", "  ")
	if err != nil {
		return fail(err)
	}
	if err := mediaexr.WriteFile(sidecar, append(js, '\n')); err != nil {
		return fail(err)
	}
	doc.Output, doc.Clip, doc.Pair = out, anims[0].Name, &rep
	if outB != out {
		doc.Sidecars = append(doc.Sidecars, outB)
	}
	doc.Sidecars = append(doc.Sidecars, sidecar)
	summary := fmt.Sprintf("%s (%s and %s: %.4g s, %d frames, B %.4g m along +Z facing A", out, anims[0].Name, anims[1].Name, rep.Duration, rep.Frames, rep.Distance)
	for _, e := range rep.Events {
		summary += fmt.Sprintf(", %s at %.4g s", e.Name, e.Time)
	}
	summary += fmt.Sprintf(", contact error %.2g m)", rep.ContactError)
	if outB != out {
		summary += ", " + outB
	}
	return doc, summary + ", " + sidecar, nil
}
