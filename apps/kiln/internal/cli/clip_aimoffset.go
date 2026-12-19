package cli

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

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
)

// clipAimOffset is the clip operation that writes an aim offset's yaw and pitch pose grid.
const clipAimOffset = "aimoffset"

func init() {
	clipFlags[clipAimOffset] = []string{"yaw", "pitch", "chain", "weights", "ref", "engine", "map"}
}

// aimOffsetFlags are clip aimoffset's flags.
type aimOffsetFlags struct {
	yaw, pitch, chain, weights, ref string
}

func (f *aimOffsetFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.yaw, "yaw", "-90:90:45", "aimoffset: the grid's yaw angles, `min:max:step` degrees or one angle, positive turning to the character's left")
	fs.StringVar(&f.pitch, "pitch", "-60:60:30", "aimoffset: the grid's pitch angles, `min:max:step` degrees or one angle, positive looking up")
	fs.StringVar(&f.chain, "chain", "", "aimoffset: comma-separated bone `names` that turn, from the torso to the aim bone, then any followers such as an upper arm holding a weapon, which take the whole turn (default the humanoid's spine, chest, upper chest, neck and head)")
	fs.StringVar(&f.weights, "weights", "", "aimoffset: comma-separated `shares` of the turn for the aim bones, normalised, one per aim bone, the -chain bones after them following (default equal shares for the leading bones each of which descends from the one before)")
	fs.StringVar(&f.ref, "ref", "idle", "aimoffset: reference pose the grid turns and its clips add to, a clip `name` with an optional @seconds, or rest")
}

type aimOffsetReport struct {
	animimport.AimOffsetReport
	Engine string `json:"engine"`
	// GraphMaxErrorDeg is the largest aim error NSGo Game's anim3d plays the written graph with, at the grid's samples.
	GraphMaxErrorDeg *float64 `json:"graphMaxErrorDeg,omitempty"`
}

// run is clip aimoffset: the grid's clips added to the rig at out, and the engine's blend space beside it.
func (f *aimOffsetFlags) run(a *app, fs *flag.FlagSet, in, out, mapFile, engine string, asJSON bool) error {
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return usagef("%q must be a .glb rig", in)
	}
	var bad []string
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "name" || fl.Name == "fps" || fl.Name == "springs" || fl.Name == "spring-loop" || fl.Name == "expressions" {
			bad = append(bad, "-"+fl.Name)
		}
	})
	if len(bad) > 0 {
		return usagef("clip aimoffset names its clips by their angles and keys one pose each, so it does not take %s", strings.Join(bad, ", "))
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	if !strings.EqualFold(filepath.Ext(out), ".glb") {
		return usagef("-o %q must end with .glb", out)
	}
	if engine == "" {
		engine = animimport.EngineNSGo
	}
	engine = strings.ToLower(engine)
	if !slices.Contains(animimport.ImportEngines, engine) {
		return usagef("-engine %q: want one of %s", engine, strings.Join(animimport.ImportEngines, ", "))
	}
	o := animimport.AimOffsetOptions{Engine: engine, Ref: f.ref}
	var err error
	if o.Yaw, err = animimport.ParseAimOffsetRange(f.yaw, 180); err != nil {
		return usagef("-yaw: %v", err)
	}
	if o.Pitch, err = animimport.ParseAimOffsetRange(f.pitch, 89); err != nil {
		return usagef("-pitch: %v", err)
	}
	if name, at, ok := strings.Cut(f.ref, "@"); ok {
		o.Ref = name
		if o.RefTime, err = strconv.ParseFloat(at, 64); err != nil || o.RefTime < 0 || name == animimport.AimOffsetRest {
			return usagef("-ref %q: want a clip name with an optional @seconds, or rest", f.ref)
		}
	}
	for _, w := range splitClipList(f.weights) {
		v, err := strconv.ParseFloat(w, 64)
		if err != nil {
			return usagef("-weights: %q is not a number", w)
		}
		o.Weights = append(o.Weights, v)
	}

	doc := clipResult{result: result{Version: jsonVersion, Command: "clip"}, Op: clipAimOffset, Input: in}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := gltf.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}
	o.Chain = splitClipList(f.chain)
	if len(o.Chain) == 0 {
		bm, d, err := loadBoneMap(mapFile)
		if d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
			return a.finish(asJSON, &doc, &doc.result)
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
	report := &aimOffsetReport{AimOffsetReport: rep, Engine: engine}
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
			return a.finish(asJSON, &doc, &doc.result)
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
		fmt.Fprintf(a.stdout, "%s (%d aim poses on %s from %s, max error %.3g deg)\n%s\n", out, len(rep.Samples), strings.Join(rep.Aim, ","), rep.Ref, rep.MaxErrorDeg, sidecar)
	}
	return a.finish(asJSON, &doc, &doc.result)
}
