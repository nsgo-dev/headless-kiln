package cliassemble2

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type clipEventsFlags struct {
	list          bool
	add           string
	remove        string
	clear         bool
	shift         float64
	autoFootsteps bool
	feet          string
	export        string
	curves        string
	syncMarkers   bool
	syncGroup     string
}

func (f *clipEventsFlags) Register(fs *flag.FlagSet) {
	fs.BoolVar(&f.list, "list", false, "events: inspect existing clip events without writing an output .glb")
	fs.StringVar(&f.add, "add", "", "events: comma-separated `t:name[:payload]` events to insert, t in seconds or frames at -fps with an f suffix, e.g. 0.25:hit_start,12f:hit_end:heavy")
	fs.StringVar(&f.remove, "remove", "", "events: comma-separated event `names` to remove")
	fs.BoolVar(&f.clear, "clear", false, "events: remove all existing events before applying -add or -auto-footsteps")
	fs.Float64Var(&f.shift, "shift", 0, "events: shift existing event timestamps by `seconds`, clamped to [0, duration]")
	fs.BoolVar(&f.autoFootsteps, "auto-footsteps", false, "events: detect left/right foot plant onsets and insert footstep_l and footstep_r events")
	fs.StringVar(&f.export, "export", "", "events: write the clips' events for an engine's importer to -o instead of editing them: `unity` (a ModelImporter clipAnimations fragment for the model's .meta), unreal (a sidecar JSON and the editor Python script that applies it) or godot (an AnimationLibrary .tres); every clip, or the -clip one")
	fs.StringVar(&f.curves, "curves", "", "events -export: comma-separated rootmotion -curve `files` whose velocity, speed and yaw-rate curves go with their clips as float curves")
	fs.BoolVar(&f.syncMarkers, "sync-markers", false, "events -export: detect each clip's foot plants as -auto-footsteps does and write them as foot_plant_l and foot_plant_r sync markers with their phase in the gait cycle, the left plant at 0: Unreal AnimSequence sync markers, Unity AnimationEvents carrying the phase as the float parameter, Godot Animation metadata")
	fs.StringVar(&f.syncGroup, "sync-group", "", "events -export -sync-markers: the sync group `name` the clips blend in phase in, such as locomotion")
	fs.StringVar(&f.feet, "feet", "", "events: comma-separated foot `joints` -auto-footsteps tracks, any nodes, marking each where it is lowest and nearly still horizontally (default: the rig's left and right feet)")
}

func (f *clipEventsFlags) Run(a *App, fs *flag.FlagSet, op, in, out, name, src, clips, mapFile string, fps int, dur float64, durSet, asJSON bool) error {
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return clicore.Usagef("%q must be a .glb rig file", in)
	}
	if fps < 1 || fps > 240 {
		return clicore.Usagef("-fps must be 1 to 240, got %d", fps)
	}

	var shiftSet, clipsSet, outSet bool
	fs.Visit(func(fl *flag.Flag) {
		switch fl.Name {
		case "shift":
			shiftSet = true
		case "clips":
			clipsSet = true
		case "o":
			outSet = true
		}
	})

	if op == animimport.ClipEvents {
		return f.runEvents(a, in, out, name, src, mapFile, fps, shiftSet, outSet, asJSON)
	}
	return f.runBlend2D(a, in, out, name, clips, clipsSet, fps, dur, durSet, asJSON)
}

func (f *clipEventsFlags) runEvents(a *App, in, out, name, src, mapFile string, fps int, shiftSet, outSet, asJSON bool) error {
	if f.export != "" {
		return f.runExport(a, in, out, src, mapFile, fps, shiftSet, asJSON)
	}
	if f.curves != "" {
		return clicore.Usagef("clip events: -curves needs -export")
	}
	if f.syncMarkers || f.syncGroup != "" {
		return clicore.Usagef("clip events: -sync-markers and -sync-group need -export")
	}
	if strings.TrimSpace(src) == "" {
		return clicore.Usagef("clip events needs -clip, the clip to inspect or edit")
	}
	mutating := strings.TrimSpace(f.add) != "" || strings.TrimSpace(f.remove) != "" || f.clear || shiftSet || f.autoFootsteps
	if f.list && mutating {
		return clicore.Usagef("clip events: -list cannot be combined with -add, -remove, -clear, -shift or -auto-footsteps")
	}
	if f.list && outSet {
		return clicore.Usagef("clip events: -list is read-only and does not take -o")
	}
	if math.IsNaN(f.shift) || math.IsInf(f.shift, 0) {
		return clicore.Usagef("clip events: -shift must be finite, got %g", f.shift)
	}

	var addSpecs []animimport.ClipEventSpec
	if strings.TrimSpace(f.add) != "" {
		var err error
		addSpecs, err = animimport.ParseEventSpecs(f.add, fps)
		if err != nil {
			return clicore.Usagef("clip events: %v", err)
		}
	}
	feet := clicore.SplitClipList(f.feet)
	if len(feet) > 0 && !f.autoFootsteps {
		return clicore.Usagef("clip events: -feet needs -auto-footsteps")
	}
	var removeNames []string
	if strings.TrimSpace(f.remove) != "" {
		removeNames = clicore.SplitClipList(f.remove)
	}
	if mutating {
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if name == "" {
			name = src
		}
	}

	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: animimport.ClipEvents, Input: in}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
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
	model, err := gltf.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}

	an, rep, err := animimport.EditClipEvents(model, animimport.ClipEventsOptions{
		Clip:          src,
		Add:           addSpecs,
		Remove:        removeNames,
		Clear:         f.clear,
		Shift:         f.shift,
		AutoFootsteps: f.autoFootsteps,
		Map:           bm,
		Feet:          feet,
		FPS:           fps,
		ReadOnly:      !mutating,
		// Editing a clip's events in place only rewrites its extras; a copy under another -name is resampled into a new clip.
		KeepKeys: name == src,
	})
	if err != nil {
		return fail(err)
	}

	doc.Events = &rep
	if !mutating {
		doc.Clip = src
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s: %.4g s, %d events)\n", in, src, rep.Duration, len(rep.Events))
			for _, ev := range rep.Events {
				if ev.Payload != "" {
					fmt.Fprintf(a.Stdout, "  %.4fs  %s  (%s)\n", ev.Time, ev.Name, ev.Payload)
				} else {
					fmt.Fprintf(a.Stdout, "  %.4fs  %s\n", ev.Time, ev.Name)
				}
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}

	var outBytes []byte
	var replaced []string
	if name == src {
		outBytes, err = animimport.SetClipEventsGLB(glb, slices.IndexFunc(model.Animations, func(c gltf.Animation) bool { return c.Name == src }), an.Events)
	} else {
		an.Name = name
		outBytes, replaced, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
	}
	if err != nil {
		return fail(err)
	}
	if err := mediaexr.WriteFile(out, outBytes); err != nil {
		return fail(err)
	}
	doc.Output, doc.Clip, doc.Replaced = out, name, replaced
	if !asJSON {
		summary := fmt.Sprintf("events %d -> %d, %.4g s", rep.BeforeCount, rep.AfterCount, rep.Duration)
		for _, ev := range rep.Events {
			summary += fmt.Sprintf(", %s at %.4g s", ev.Name, ev.Time)
		}
		fmt.Fprintf(a.Stdout, "%s (%s: %s)\n", out, name, summary)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// runExport writes the clip events of in for an engine's importer.
func (f *clipEventsFlags) runExport(a *App, in, out, src, mapFile string, fps int, shiftSet, asJSON bool) error {
	if err := clicore.CheckEngine("export", f.export); err != nil {
		return err
	}
	if f.list || strings.TrimSpace(f.add) != "" || strings.TrimSpace(f.remove) != "" || f.clear || shiftSet || f.autoFootsteps {
		return clicore.Usagef("clip events: -export reads the events as they are, so it cannot be combined with -list, -add, -remove, -clear, -shift or -auto-footsteps")
	}
	feet := clicore.SplitClipList(f.feet)
	if !f.syncMarkers && len(feet) > 0 {
		return clicore.Usagef("clip events: -export takes -feet only with -sync-markers")
	}
	if !f.syncMarkers && f.syncGroup != "" {
		return clicore.Usagef("clip events: -sync-group needs -sync-markers")
	}
	group := strings.TrimSpace(f.syncGroup)
	if out == "" {
		out = clicore.EngineEventsPath(in, f.export)
	}
	if want := animimport.EngineEventsExt(f.export); !strings.EqualFold(filepath.Ext(out), want) {
		return clicore.Usagef("-o %q must end with %s for -export %s", out, want, f.export)
	}

	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: animimport.ClipEvents, Input: in, Clip: src}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	curves, err := clispatial.LoadRootMotionCurves("curves", f.curves)
	if err != nil {
		return fail(err)
	}
	var bm *anim3d.BoneMap
	if f.syncMarkers {
		var d *diag.Diagnostic
		if bm, d, err = clispatial.LoadBoneMap(mapFile); d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err != nil {
			return fail(err)
		}
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := gltf.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}
	clips, err := animimport.EngineClipsFromGLTF(model)
	if err != nil {
		return fail(err)
	}
	if err := animimport.AttachRootMotionCurves(clips, curves); err != nil {
		return fail(err)
	}
	rate := animimport.GLTFFrameRate(model)
	if rate == 0 {
		rate = float64(fps)
	}
	markers := 0
	if f.syncMarkers {
		// EngineClipsFromGLTF keeps the file's order, so clip i is animation i.
		for i := range clips {
			if src != "" && clips[i].Name != src {
				continue
			}
			s, err := animimport.DetectSyncMarkers(model, i, int(min(240, max(1, rate))), bm, feet)
			if err != nil {
				return fail(fmt.Errorf("clip %q: sync markers: %w", clips[i].Name, err))
			}
			if s != nil {
				s.Group = group
				markers += len(s.Markers)
			}
			clips[i].Sync = s
		}
		doc.SyncMarkers = &markers
	}
	if src != "" {
		i := slices.IndexFunc(clips, func(c animimport.EngineClip) bool { return c.Name == src })
		if i < 0 {
			return fail(fmt.Errorf("the model has no clip %q", src))
		}
		clips = clips[i : i+1]
	}
	files, err := clicore.WriteEngineEvents(f.export, clips, animimport.EngineEventsOptions{Model: filepath.Base(in), FPS: rate}, out)
	if err != nil {
		return fail(err)
	}
	doc.Output, doc.Sidecars = out, files[1:]
	events := 0
	for _, c := range clips {
		events += len(c.Events)
	}
	if !asJSON {
		summary := fmt.Sprintf("%d clips, %d events", len(clips), events)
		if f.syncMarkers {
			summary += fmt.Sprintf(", %d sync markers", markers)
		}
		fmt.Fprintf(a.Stdout, "%s (%s: %s)\n", strings.Join(files, ", "), f.export, summary)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

func (f *clipEventsFlags) runBlend2D(a *App, in, out, name, clips string, clipsSet bool, fps int, dur float64, durSet, asJSON bool) error {
	if !clipsSet || strings.TrimSpace(clips) == "" {
		return clicore.Usagef(`clip blend2d needs -clips, e.g. -clips "walk_fwd:0.5,walk_left:0.5"`)
	}
	inputs, err := animimport.ParseBlend2DInputs(clips)
	if err != nil {
		return clicore.Usagef("clip blend2d: %v", err)
	}
	if !durSet {
		dur = 0
	} else if dur <= 0 || math.IsNaN(dur) || math.IsInf(dur, 0) {
		return clicore.Usagef("clip blend2d: -duration must be positive and finite, got %g", dur)
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	if !strings.EqualFold(filepath.Ext(out), ".glb") {
		return clicore.Usagef("-o %q must end with .glb", out)
	}
	if name == "" {
		parts := make([]string, len(inputs))
		for i, item := range inputs {
			parts[i] = item.Clip
		}
		name = strings.Join(parts, "_")
	}

	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: animimport.ClipBlend2D, Input: in}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}

	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := gltf.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}

	an, rep, err := animimport.BlendClips2D(model, animimport.Blend2DOptions{
		Inputs:   inputs,
		FPS:      fps,
		Duration: dur,
	})
	if err != nil {
		return fail(err)
	}

	an.Name = name
	outBytes, replaced, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
	if err != nil {
		return fail(err)
	}
	if err := mediaexr.WriteFile(out, outBytes); err != nil {
		return fail(err)
	}

	doc.Output, doc.Clip, doc.Replaced, doc.Blend2D = out, name, replaced, &rep
	if !asJSON {
		terms := make([]string, len(rep.Inputs))
		for i, item := range rep.Inputs {
			terms[i] = fmt.Sprintf("%s:%.3g", item.Clip, item.Weight)
		}
		summary := fmt.Sprintf("blend2d [%s], %.4g s, %d frames", strings.Join(terms, ", "), rep.Duration, rep.Frames)
		for _, ev := range rep.Events {
			summary += fmt.Sprintf(", %s at %.4g s", ev.Name, ev.Time)
		}
		fmt.Fprintf(a.Stdout, "%s (%s: %s)\n", out, name, summary)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
