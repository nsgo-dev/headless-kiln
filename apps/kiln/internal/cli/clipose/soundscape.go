package clipose

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/acoustics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/soundscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var SoundscapeCommand = &cliassemble2.Command{
	Name:    "soundscape",
	Args:    "<level.scene.yaml|model" + clicore.ModelArgExts + ">",
	Summary: "Place a level's ambient sound emitters: a looping bed per acoustic room sized to the room, and point emitters on water, fire, lamps, machinery and foliage found by object name, material and surface type, held apart by a minimum spacing; it reports the placement, and -write-scene adds it to a scene file (a model is only reported on)",
	Define:  defineSoundscape,
}

type SoundscapeResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	// Rules is the rules file read, empty for the built-in rules.
	Rules string `json:"rules,omitempty"`
	// Scene is the scene file -write-scene rewrote, and Object the id of the object holding the emitters in it.
	Scene      string             `json:"scene,omitempty"`
	Object     string             `json:"object,omitempty"`
	Soundscape *soundscape.Result `json:"soundscape,omitempty"`
}

func defineSoundscape(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := acoustics.DefaultOptions()
	var (
		rulesPath, assetRoot            string
		writeScene, printRules, jsonOut bool
	)
	fs.StringVar(&rulesPath, "rules", "", "rules YAML `file` mapping object name globs, material name globs and surface types to sounds with their falloff, volume and spacing, and room sizes to beds, in place of the built-in rules -print-rules prints")
	fs.BoolVar(&printRules, "print-rules", false, "print the built-in rules as YAML and exit")
	fs.BoolVar(&writeScene, "write-scene", false, "add the emitters to the scene as NSGo Game sound emitters under one object tagged kiln-soundscape, replacing the ones an earlier run added")
	fs.Float64Var(&opts.Portal.CellSize, "cell-size", opts.Portal.CellSize, "voxel edge in `metres` the rooms are found at, as in kiln acoustics")
	fs.Float64Var(&opts.Portal.MinPortalWidth, "min-portal-width", opts.Portal.MinPortalWidth, "narrowest doorway in `metres`")
	fs.Float64Var(&opts.Portal.MaxPortalWidth, "max-portal-width", opts.Portal.MaxPortalWidth, "widest doorway in `metres`; a wider opening joins two spaces into one room")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if printRules {
			if len(args) != 0 {
				return clicore.Usagef("-print-rules takes no scene")
			}
			_, err := a.Stdout.Write(soundscape.DefaultRulesYAML())
			return err
		}
		if len(args) != 1 {
			return clicore.Usagef("expected one scene or model path, got %d", len(args))
		}
		for _, c := range []struct {
			name string
			v    float64
		}{{"cell-size", opts.Portal.CellSize}, {"min-portal-width", opts.Portal.MinPortalWidth}} {
			if math.IsNaN(c.v) || math.IsInf(c.v, 0) || c.v <= 0 {
				return clicore.Usagef("-%s must be a finite number above 0, got %v", c.name, c.v)
			}
		}
		if math.IsNaN(opts.Portal.MaxPortalWidth) || math.IsInf(opts.Portal.MaxPortalWidth, 0) || opts.Portal.MaxPortalWidth < opts.Portal.MinPortalWidth {
			return clicore.Usagef("-max-portal-width (%v) must be >= -min-portal-width (%v)", opts.Portal.MaxPortalWidth, opts.Portal.MinPortalWidth)
		}
		rules := soundscape.DefaultRules()
		if rulesPath != "" {
			data, err := os.ReadFile(rulesPath)
			if err != nil {
				return err
			}
			if rules, err = soundscape.ParseRules(data); err != nil {
				return clicore.Usagef("-rules %s: %v", rulesPath, err)
			}
		}
		inPath := args[0]
		isModel := clicore.IsMeshModel(inPath)
		switch {
		case isModel && writeScene:
			return clicore.Usagef("-write-scene needs a scene")
		case isModel && assetRoot != "":
			return clicore.Usagef("-asset-root needs a scene")
		}

		var (
			raw []byte
			doc *sceneformat.SceneDoc
		)
		if writeScene {
			var err error
			if raw, err = os.ReadFile(inPath); err != nil {
				return err
			}
			if doc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("parse scene %s: %w", inPath, err)
			}
		}
		var (
			sc  *sceneclothedit1.Scene
			ds  []diag.Diagnostic
			err error
		)
		if isModel {
			sc, ds, err = climesh.LoadMeshInput(inPath)
		} else {
			sc, ds, err = climesh.LoadProjectScene(inPath, "", assetRoot)
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := SoundscapeResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "soundscape", Diagnostics: ds}, Input: inPath, Rules: rulesPath}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			if err != nil && !diag.HasErrors(ds) {
				return err
			}
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		objects, skip := soundscape.ObjectsOf(sc)
		// The rooms come from the geometry kiln acoustics reads, without the emitters an earlier run wrote.
		acSkips := authormeshdecimate.NavCollideSkips(sc.Doc)
		for id := range skip {
			acSkips[id] = "soundscape"
		}
		lv, err := acoustics.Analyze(sc, acSkips, opts)
		if err != nil {
			return err
		}
		mesh, err := sceneobject.NavMeshInputOf(sc)
		if err != nil {
			return err
		}
		res := soundscape.Place(soundscape.Input{Mesh: mesh, Objects: objects, Skip: skip, Level: lv}, rules)
		rep.Soundscape = res

		if writeScene {
			id, err := soundscape.ApplyScene(doc, res.Emitters)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			encoded, err := sceneformat.Encode(doc)
			if err != nil {
				return fmt.Errorf("encode scene: %w", err)
			}
			if _, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("soundscape: the rewritten scene does not validate: %w", err)
			}
			if err := mediaexr.WriteFile(inPath, encoded); err != nil {
				return err
			}
			// The scene must still load; otherwise the original file comes back.
			if err := checkSoundscapeScene(inPath, assetRoot); err != nil {
				if rerr := mediaexr.WriteFile(inPath, raw); rerr != nil {
					return fmt.Errorf("%w; restoring the scene failed: %v", err, rerr)
				}
				return err
			}
			rep.Scene, rep.Object = inPath, id
		}

		for _, r := range res.Rules {
			if r.Dropped > 0 {
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Stage: diag.StageInspect, File: inPath, Code: "soundscape-max",
					Message: fmt.Sprintf("rule %s found %d emitters and kept its max of %d; raise its max or spacing", r.Name, r.Emitters+r.Dropped, r.Emitters)})
			}
		}
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			beds := 0
			for _, e := range res.Emitters {
				if e.Kind != soundscape.KindSource {
					beds++
				}
			}
			fmt.Fprintf(w, "soundscape: %d bed(s) over %d room(s), %d source emitter(s)\n", beds, res.Rooms, len(res.Emitters)-beds)
			if !res.Enclosed {
				fmt.Fprintln(w, "no enclosed air: the level is open, so it has no rooms")
			}
			for _, r := range res.Rules {
				if r.Emitters == 0 {
					continue
				}
				fmt.Fprintf(w, "  %s (%s): %d emitter(s) over %.1f m² and %d point(s) of %d object(s)\n", r.Name, r.Category, r.Emitters, r.Area, r.Points, len(r.Objects))
			}
			if rep.Scene != "" {
				fmt.Fprintf(w, "wrote %s\n", rep.Scene)
			}
		})
	}
}

// checkSoundscapeScene loads the rewritten scene, which must build without errors.
func checkSoundscapeScene(path, assetRoot string) error {
	sc, ds, err := climesh.LoadProjectScene(path, "", assetRoot)
	if err == nil && diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				err = fmt.Errorf("%s", d.Message)
				break
			}
		}
	}
	if err == nil && (sc == nil || sc.Built == nil) {
		err = fmt.Errorf("nothing was built")
	}
	if err != nil {
		return fmt.Errorf("soundscape: the rewritten scene does not load: %w", err)
	}
	return nil
}
