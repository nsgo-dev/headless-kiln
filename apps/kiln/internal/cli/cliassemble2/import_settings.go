package cliassemble2

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
)

// runClipImportSettings is clip import-settings: the model's import settings for each -engine, beside it.
func runClipImportSettings(a *App, fs *flag.FlagSet, in, engineList, ikTarget string, asJSON bool) error {
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return clicore.Usagef("%q must be a .glb model", in)
	}
	var bad []string
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "o" || f.Name == "name" || f.Name == "fps" {
			bad = append(bad, "-"+f.Name)
		}
	})
	if len(bad) > 0 {
		return clicore.Usagef("clip import-settings writes beside the model at its own key rate, so it does not take %s", strings.Join(bad, ", "))
	}
	engines, err := clibakemaps.ParseImportEngines("engine", engineList)
	if err != nil {
		return err
	}
	if ikTarget != "" && !slices.Contains(engines, animimport.EngineUnreal) {
		return clicore.Usagef("-ikrig-target names the target of the Unreal IK Retargeter, so it needs -engine unreal")
	}
	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: clibakemaps.ClipImportSettings, Input: in}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	files, rep, err := clibakemaps.WriteImportSettings(engines, glb, in, 0, ikTarget)
	if err != nil {
		var ue *clicore.UsageError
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
		ik := ""
		if r := rep.IKRig; r != nil {
			ik = fmt.Sprintf(", %s IK Rig of %d chains", r.Profile, r.Chains)
		}
		fmt.Fprintf(a.Stdout, "%s (%d clips, %d looping, %d humanoid bones%s)\n", strings.Join(files, ", "), len(rep.Clips), loops, rep.HumanBones, ik)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
