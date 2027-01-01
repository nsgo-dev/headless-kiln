package cliassemble2

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// aimOffsetFlags are clip aimoffset's flags.
type aimOffsetFlags struct {
	yaw, pitch, chain, weights, ref string
}

func (f *aimOffsetFlags) Register(fs *flag.FlagSet) {
	fs.StringVar(&f.yaw, "yaw", "-90:90:45", "aimoffset: the grid's yaw angles, `min:max:step` degrees or one angle, positive turning to the character's left")
	fs.StringVar(&f.pitch, "pitch", "-60:60:30", "aimoffset: the grid's pitch angles, `min:max:step` degrees or one angle, positive looking up")
	fs.StringVar(&f.chain, "chain", "", "aimoffset: comma-separated bone `names` that turn, from the torso to the aim bone, then any followers such as an upper arm holding a weapon, which take the whole turn (default the humanoid's spine, chest, upper chest, neck and head)")
	fs.StringVar(&f.weights, "weights", "", "aimoffset: comma-separated `shares` of the turn for the aim bones, normalised, one per aim bone, the -chain bones after them following (default equal shares for the leading bones each of which descends from the one before)")
	fs.StringVar(&f.ref, "ref", "idle", "aimoffset: reference pose the grid turns and its clips add to, a clip `name` or 0-based index with an optional @seconds, or rest")
}

// run is clip aimoffset: the grid's clips added to the rig at out, and the engine's blend space beside it.
func (f *aimOffsetFlags) Run(a *App, fs *flag.FlagSet, in, out, mapFile, engine string, asJSON bool) error {
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return clicore.Usagef("%q must be a .glb rig", in)
	}
	var bad []string
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "name" || fl.Name == "fps" || fl.Name == "springs" || fl.Name == "spring-loop" || fl.Name == "expressions" {
			bad = append(bad, "-"+fl.Name)
		}
	})
	if len(bad) > 0 {
		return clicore.Usagef("clip aimoffset names its clips by their angles and keys one pose each, so it does not take %s", strings.Join(bad, ", "))
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	if !strings.EqualFold(filepath.Ext(out), ".glb") {
		return clicore.Usagef("-o %q must end with .glb", out)
	}
	if engine == "" {
		engine = animimport.EngineNSGo
	}
	engine = strings.ToLower(engine)
	if !slices.Contains(animimport.ImportEngines, engine) {
		return clicore.Usagef("-engine %q: want one of %s", engine, strings.Join(animimport.ImportEngines, ", "))
	}
	o := animimport.AimOffsetOptions{Engine: engine, Ref: f.ref}
	var err error
	if o.Yaw, err = animimport.ParseAimOffsetRange(f.yaw, 180); err != nil {
		return clicore.Usagef("-yaw: %v", err)
	}
	if o.Pitch, err = animimport.ParseAimOffsetRange(f.pitch, 89); err != nil {
		return clicore.Usagef("-pitch: %v", err)
	}
	if name, at, ok := strings.Cut(f.ref, "@"); ok {
		o.Ref = name
		if o.RefTime, err = strconv.ParseFloat(at, 64); err != nil || o.RefTime < 0 || name == animimport.AimOffsetRest {
			return clicore.Usagef("-ref %q: want a clip name with an optional @seconds, or rest", f.ref)
		}
	}
	for _, w := range clicore.SplitClipList(f.weights) {
		v, err := strconv.ParseFloat(w, 64)
		if err != nil {
			return clicore.Usagef("-weights: %q is not a number", w)
		}
		o.Weights = append(o.Weights, v)
	}

	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: clispatial.ClipAimOffset, Input: in}
	fail := func(err error) error {
		return a.Fail(asJSON, &doc, &doc.JSONResult, err)
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := modelfile.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}
	o.Chain = clicore.SplitClipList(f.chain)
	if len(o.Chain) == 0 {
		bm, d, err := clispatial.LoadBoneMap(mapFile)
		if d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err != nil {
			return fail(err)
		}
		if o.Chain, err = animimport.DefaultAimOffsetChain(model, bm); err != nil {
			return fail(err)
		}
	}
	clips, rep, err := animimport.AimOffsetClips(model, o)
	if err != nil {
		return fail(err)
	}
	outBytes, replaced, err := scenecore6.AppendGLBAnimations(glb, clips)
	if err != nil {
		return fail(err)
	}
	if err := mediaexr.WriteFile(out, outBytes); err != nil {
		return fail(err)
	}
	doc.Output, doc.Replaced = out, replaced
	report := &clispatial.AimOffsetReport{AimOffsetReport: rep, Engine: engine}
	doc.AimOffset = report

	stem := strings.TrimSuffix(out, filepath.Ext(out)) + ".aimoffset"
	var sidecar string
	var data []byte
	switch engine {
	case animimport.EngineNSGo:
		sidecar, data = stem+".animgraph.yaml", animimport.AimOffsetGraph(filepath.Base(out), rep)
	case animimport.EngineUnreal:
		sidecar, data = stem+".py", animimport.AimOffsetUnreal(rep)
	case animimport.EngineUnity:
		meta, err := os.ReadFile(out + ".meta")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail(err)
		}
		guid, ids := animimport.UnityMetaClipIDs(meta)
		sidecar, data = stem+".unity.yaml", animimport.AimOffsetUnity(rep, guid, ids)
	case animimport.EngineGodot:
		sidecar, data = stem+".tres", animimport.AimOffsetGodot(rep)
	}
	if err := mediaexr.WriteFile(sidecar, data); err != nil {
		return fail(err)
	}
	doc.Sidecars = []string{sidecar}
	if engine == animimport.EngineNSGo {
		g, gdoc, ds := animclipedit.CheckGraph(sidecar, data, out)
		if g == nil {
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		var worst float64
		for _, s := range rep.Samples {
			e, err := animimport.AimOffsetGraphError(g, gdoc, rep, s.Yaw, s.Pitch)
			if err != nil {
				return fail(err)
			}
			worst = max(worst, e)
		}
		worst = math.Round(worst*1e6) / 1e6
		report.GraphMaxErrorDeg = &worst
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%d aim poses on %s from %s, max error %.3g deg)\n%s\n", out, len(rep.Samples), strings.Join(rep.Aim, ","), rep.Ref, rep.MaxErrorDeg, sidecar)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
