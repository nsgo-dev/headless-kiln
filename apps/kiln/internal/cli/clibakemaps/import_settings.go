package clibakemaps

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
)

// clipImportSettings is the clip operation that writes engine import settings for a model's clips.
const ClipImportSettings = "import-settings"

// importEnginesUsage describes the files each engine's import settings are, for -engine and -import-sidecar.
const ImportEnginesUsage = "comma-separated `engines`: unity (<stem>.import.unity.yaml, a ModelImporter fragment for the model's .meta), unreal (<stem>.import.unreal.json and the editor .py that applies it, and for a humanoid or quadruped rig <stem>.ikrig.unreal.json and the editor .py that builds its IK Rig and IK Retargeter), godot (the model's .import, and <stem>.import.gd when a ground root bone carries travel) or nsgo (the model's NSGo Game import sidecar)"

// importSettingsReport is what import settings found in the model.
type ImportSettingsReport struct {
	Engines []string           `json:"engines"`
	Clips   []importClipReport `json:"clips"`
	// HumanBones counts the humanoid bones the Unity avatar maps, 0 when the model is not a humanoid Unity accepts.
	HumanBones int    `json:"humanBones"`
	RootBone   string `json:"rootBone,omitempty"`
	// IKRig is the Unreal IK Rig written for a humanoid or quadruped, nil without unreal among the engines or for another rig.
	IKRig *IKRigReport `json:"ikRig,omitempty"`
}

// IKRigReport is what the Unreal IK Rig sidecar holds: the rig profile, its retarget chains and IK goals, and a humanoid's rest pose, t-pose or a-pose.
type IKRigReport struct {
	Profile  string `json:"profile"`
	Chains   int    `json:"chains"`
	Goals    int    `json:"goals"`
	RestPose string `json:"restPose,omitempty"`
}

type importClipReport struct {
	Name string `json:"name"`
	animcore.ClipImport
}

// parseImportEngines splits list into engines, each once, in the order given.
func ParseImportEngines(flagName, list string) ([]string, error) {
	var out []string
	for _, e := range clicore.SplitClipList(list) {
		e = strings.ToLower(e)
		if !slices.Contains(animimport.ImportEngines, e) {
			return nil, clicore.Usagef("-%s %q: want %s", flagName, e, strings.Join(animimport.ImportEngines, ", "))
		}
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil, clicore.Usagef("-%s needs at least one of %s", flagName, strings.Join(animimport.ImportEngines, ", "))
	}
	return out, nil
}

// godotResPath is p as a res:// path of the Godot project holding it, found by its project.godot; outside one, p is taken to sit at the project's root.
func GodotResPath(p string) string {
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

// writeImportSettings analyses glb, the model as it is or as the .glb of a model exported as .fbx, and writes its import settings for each engine beside model, the file an engine imports, returning the files written and the report. ikTarget is the IK Rig asset the Unreal IK Retargeter maps a humanoid or quadruped onto, empty for the UE5 mannequin's (a quadruped then gets no retargeter).
func WriteImportSettings(engines []string, glb []byte, model string, fps float64, ikTarget string) ([]string, *ImportSettingsReport, error) {
	s, err := animimport.AnalyzeImportSettings(glb, filepath.Base(model))
	if err != nil {
		return nil, nil, err
	}
	if fps <= 0 {
		doc, err := modelfile.Load(glb, nil)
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
				rig, err := animimport.EncodeUnrealIKRig(s, filepath.Base(model), ikTarget)
				if err != nil {
					return nil, nil, err
				}
				if rig != nil {
					ik := strings.TrimSuffix(model, filepath.Ext(model)) + ".ikrig.unreal"
					if err := write(ik+".json", rig); err != nil {
						return nil, nil, err
					}
					if err := write(ik+".py", animimport.UnrealIKRigScript()); err != nil {
						return nil, nil, err
					}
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
				go2.GodotScript = GodotResPath(gd)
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
				return nil, nil, clicore.Usagef("nsgo import settings need a .glb model, which NSGo Game imports, not %s", filepath.Ext(model))
			}
			p, err := importsidecar.Update(model, func(f *importsettings.File) { animimport.ApplyNSGoImportSettings(f, s) })
			if err != nil {
				return nil, nil, err
			}
			files = append(files, p)
		}
	}
	rep := &ImportSettingsReport{Engines: engines, Clips: []importClipReport{}, HumanBones: len(s.Humanoid), RootBone: s.RootBone}
	if s.IKRig != nil && slices.Contains(engines, animimport.EngineUnreal) {
		rep.IKRig = &IKRigReport{Profile: s.IKRig.Profile, Chains: len(s.IKRig.Chains), Goals: len(s.IKRig.Goals)}
		if s.IKRig.Profile == animimport.IKRigHumanoid {
			rep.IKRig.RestPose = s.IKRig.RestPose()
		}
	}
	for _, c := range s.Clips {
		if c.Import != nil {
			rep.Clips = append(rep.Clips, importClipReport{Name: c.Name, ClipImport: *c.Import})
		}
	}
	return files, rep, nil
}
