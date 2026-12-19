package cli

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/importsettings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/importsidecar"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

// clipImportSettings is the clip operation that writes engine import settings for a model's clips.
const clipImportSettings = "import-settings"

func init() {
	clipFlags[clipImportSettings] = []string{"engine"}
}

// importEnginesUsage describes the files each engine's import settings are, for -engine and -import-sidecar.
const importEnginesUsage = "comma-separated `engines`: unity (<stem>.import.unity.yaml, a ModelImporter fragment for the model's .meta), unreal (<stem>.import.unreal.json and the editor .py that applies it), godot (the model's .import, and <stem>.import.gd when a ground root bone carries travel) or nsgo (the model's NSGo Game import sidecar)"

// importSettingsReport is what import settings found in the model.
type importSettingsReport struct {
	Engines []string           `json:"engines"`
	Clips   []importClipReport `json:"clips"`
	// HumanBones counts the humanoid bones the Unity avatar maps, 0 when the model is not a humanoid Unity accepts.
	HumanBones int    `json:"humanBones"`
	RootBone   string `json:"rootBone,omitempty"`
}

type importClipReport struct {
	Name string `json:"name"`
	animcore.ClipImport
}

// parseImportEngines splits list into engines, each once, in the order given.
func parseImportEngines(flagName, list string) ([]string, error) {
	var out []string
	for _, e := range splitClipList(list) {
		e = strings.ToLower(e)
		if !slices.Contains(animimport.ImportEngines, e) {
			return nil, usagef("-%s %q: want %s", flagName, e, strings.Join(animimport.ImportEngines, ", "))
		}
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil, usagef("-%s needs at least one of %s", flagName, strings.Join(animimport.ImportEngines, ", "))
	}
	return out, nil
}

// godotResPath is p as a res:// path of the Godot project holding it, found by its project.godot; outside one, p is taken to sit at the project's root.
func godotResPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "res://" + filepath.Base(p)
	}
	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "project.godot")); err == nil {
			rel, err := filepath.Rel(dir, abs)
			if err == nil {
				return "res://" + filepath.ToSlash(rel)
			}
			break
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return "res://" + filepath.Base(abs)
}

// writeImportSettings analyses glb, the model as it is or as the .glb of a model exported as .fbx, and writes its import settings for each engine beside model, the file an engine imports, returning the files written and the report.
func writeImportSettings(engines []string, glb []byte, model string, fps float64) ([]string, *importSettingsReport, error) {
	s, err := animimport.AnalyzeImportSettings(glb, filepath.Base(model))
	if err != nil {
		return nil, nil, err
	}
	if fps <= 0 {
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			return nil, nil, err
		}
		fps = animimport.GLTFFrameRate(doc)
	}
	stem := strings.TrimSuffix(model, filepath.Ext(model)) + ".import"
	o := animimport.ImportSettingsOptions{EngineEventsOptions: animimport.EngineEventsOptions{Model: filepath.Base(model), FPS: fps}}
	var files []string
	write := func(p string, data []byte) error {
		if err := mediaexr.WriteFile(p, data); err != nil {
			return err
		}
		files = append(files, p)
		return nil
	}
	for _, engine := range engines {
		switch engine {
		case animimport.EngineUnity, animimport.EngineUnreal:
			raw, err := animimport.EncodeImportSettings(engine, s, o)
			if err != nil {
				return nil, nil, err
			}
			ext := ".yaml"
			if engine == animimport.EngineUnreal {
				ext = ".json"
			}
			p := stem + "." + engine + ext
			if err := write(p, raw); err != nil {
				return nil, nil, err
			}
			if engine == animimport.EngineUnreal {
				if err := write(strings.TrimSuffix(p, ext)+".py", animimport.UnrealImportScript()); err != nil {
					return nil, nil, err
				}
			}
		case animimport.EngineGodot:
			go2 := o
			script := animimport.GodotRootMotionScript(s)
			if script != nil {
				gd := stem + ".gd"
				if err := write(gd, script); err != nil {
					return nil, nil, err
				}
				go2.GodotScript = godotResPath(gd)
			}
			p := model + ".import"
			old, err := os.ReadFile(p)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, nil, err
			}
			raw, err := animimport.EncodeGodotImport(old, s, go2.GodotScript)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", p, err)
			}
			if err := write(p, raw); err != nil {
				return nil, nil, err
			}
		case animimport.EngineNSGo:
			if !strings.EqualFold(filepath.Ext(model), ".glb") {
				return nil, nil, usagef("nsgo import settings need a .glb model, which NSGo Game imports, not %s", filepath.Ext(model))
			}
			p, err := importsidecar.Update(model, func(f *importsettings.File) { animimport.ApplyNSGoImportSettings(f, s) })
			if err != nil {
				return nil, nil, err
			}
			files = append(files, p)
		}
	}
	rep := &importSettingsReport{Engines: engines, Clips: []importClipReport{}, HumanBones: len(s.Humanoid), RootBone: s.RootBone}
	for _, c := range s.Clips {
		if c.Import != nil {
			rep.Clips = append(rep.Clips, importClipReport{Name: c.Name, ClipImport: *c.Import})
		}
	}
	return files, rep, nil
}

// runClipImportSettings is clip import-settings: the model's import settings for each -engine, beside it.
func runClipImportSettings(a *app, fs *flag.FlagSet, in, engineList string, asJSON bool) error {
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return usagef("%q must be a .glb model", in)
	}
	var bad []string
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "o" || f.Name == "name" || f.Name == "fps" {
			bad = append(bad, "-"+f.Name)
		}
	})
	if len(bad) > 0 {
		return usagef("clip import-settings writes beside the model at its own key rate, so it does not take %s", strings.Join(bad, ", "))
	}
	engines, err := parseImportEngines("engine", engineList)
	if err != nil {
		return err
	}
	doc := clipResult{result: result{Version: jsonVersion, Command: "clip"}, Op: clipImportSettings, Input: in}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	files, rep, err := writeImportSettings(engines, glb, in, 0)
	if err != nil {
		var ue *usageError
		if errors.As(err, &ue) {
			return err
		}
		return fail(err)
	}
	doc.Sidecars, doc.Import = files, rep
	if !asJSON {
		loops := 0
		for _, c := range rep.Clips {
			if c.Loop {
				loops++
			}
		}
		fmt.Fprintf(a.stdout, "%s (%d clips, %d looping, %d humanoid bones)\n", strings.Join(files, ", "), len(rep.Clips), loops, rep.HumanBones)
	}
	return a.finish(asJSON, &doc, &doc.result)
}
