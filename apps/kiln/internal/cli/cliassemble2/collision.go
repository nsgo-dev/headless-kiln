package cliassemble2

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"go.yaml.in/yaml/v3"
)

var CollisionCommand = &Command{
	Name:    "collision",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Fit physics colliders or a ragdoll rig (per-bone colliders, mass distribution and anatomical joint limits) to a model and write them into a copy of it; kiln hull writes colliders without the model, and kiln navcollide makes one collision mesh of a whole level",
	Define:  defineCollision,
}

func defineCollision(a *App, fs *flag.FlagSet) func(args []string) error {
	ragdoll := fs.Bool("ragdoll", false, "generate per-bone ragdoll colliders, mass distribution and anatomical joint limits for a rigged character")
	out := fs.String("o", "", "output `file`: *.ragdoll.yaml with -ragdoll, or with -mode the .glb model with its colliders added as collision-only nodes")
	mass := fs.Float64("mass", collision.DefaultRagdollMass, "total character mass in `kg` for -ragdoll segment mass distribution")
	glbOut := fs.String("glb", "", "optional .glb `file` for a .glb model with the fitted ragdoll bone colliders added as collision-only nodes")
	modeStr := fs.String("mode", "", "collider `mode` for .glb export of a .glb model: hull, box, capsule, decompose[:N] or bones[:capsule|box]")
	jsonOut := fs.Bool("json", false, "write a JSON report to stdout")
	export := fs.String("engine", "", "write physics assets of the -ragdoll fit for the `engines` "+strings.Join(authormeshislands.RagdollExportEngines, ", ")+" (comma-separated): a sidecar and script building the engine's ragdoll for Unreal, Unity and Godot, an NSGo Game scene of bodies and joints for nsgo")
	outDir := fs.String("out-dir", "", "output `directory` for -engine")
	var unity clikit.UnityPackage
	unity.Define(fs, "-engine unity: also pack the Unity sidecar and its editor script, in an Editor folder, into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<model name>)")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("collision takes one model file")
		}
		inPath := args[0]
		if *ragdoll && *modeStr != "" {
			return clicore.Usagef("-ragdoll and -mode cannot be combined")
		}
		if !*ragdoll && *modeStr == "" {
			return clicore.Usagef("collision needs -ragdoll or -mode <hull|box|capsule|decompose[:N]|bones[:capsule|box]>")
		}
		engines, err := clicore.ParseExportEngines(*export, authormeshislands.RagdollExportEngines)
		if err != nil {
			return err
		}
		if len(engines) > 0 && !*ragdoll {
			return clicore.Usagef("-engine needs -ragdoll")
		}
		if (len(engines) > 0) != (*outDir != "") {
			return clicore.Usagef("-engine and -out-dir go together")
		}
		if err := unity.Check(slices.Contains(engines, "unity"), "-engine unity", "Assets/Kiln/"+ragdollStem(inPath)); err != nil {
			return err
		}
		if *ragdoll {
			return runCollisionRagdoll(a, inPath, *out, *glbOut, *mass, *jsonOut, engines, *outDir, &unity)
		}
		return runCollisionMode(a, inPath, *modeStr, *out, *jsonOut)
	}
}

// ragdollStem names the -engine files after the input model.
func ragdollStem(inPath string) string {
	return clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))
}

func runCollisionRagdoll(a *App, inPath, outPath, glbOutPath string, mass float64, jsonOut bool, engines []string, outDir string, unity *clikit.UnityPackage) error {
	if mass <= 0 || math.IsNaN(mass) || math.IsInf(mass, 0) {
		return clicore.Usagef("-mass must be finite and positive")
	}
	if outPath == "" && glbOutPath == "" && !jsonOut && len(engines) == 0 {
		return clicore.Usagef("collision -ragdoll needs -o <file.ragdoll.yaml>, -glb <file.glb>, -engine <engines> or -json")
	}
	if glbOutPath != "" && !strings.EqualFold(filepath.Ext(glbOutPath), ".glb") {
		return clicore.Usagef("-glb needs a .glb output path")
	}
	if glbOutPath != "" && !strings.EqualFold(filepath.Ext(inPath), ".glb") {
		return clicore.Usagef("-glb needs a .glb input model")
	}

	sc, ds, _, err := LoadModelGLB(inPath, clicore.ModelVars{})
	if err != nil {
		return err
	}
	rep := clicore.CollisionCommandResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "collision", Diagnostics: ds},
		Input:      inPath,
		Output:     outPath,
		GLB:        glbOutPath,
	}
	if diag.HasErrors(ds) {
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
	}

	rag, err := clicore.FitRagdoll(sc, mass)
	if err != nil {
		return err
	}

	colOut := clicore.RagdollCollisionOutput(rag, clicore.VisualTriangles(sc))

	if outPath != "" {
		yamlBytes, err := yaml.Marshal(rag)
		if err != nil {
			return fmt.Errorf("encode ragdoll yaml: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, yamlBytes); err != nil {
			return err
		}
	}
	if glbOutPath != "" {
		srcGLB, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}
		outGLB, err := colOut.Apply(srcGLB)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(glbOutPath, outGLB); err != nil {
			return err
		}
	}

	if len(engines) > 0 {
		stem := ragdollStem(inPath)
		pairs, err := animrootmotion.RagdollTouchingPairs(clicore.RagdollAnimRig(rag).Bodies)
		if err != nil {
			return err
		}
		touching := make([][2]string, len(pairs))
		for i, p := range pairs {
			touching[i] = [2]string{rag.Bodies[p[0]].Bone, rag.Bodies[p[1]].Bone}
		}
		files, err := authormeshislands.ExportRagdoll(stem, rag, clicore.RagdollBoneRest(sc), touching, engines)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		var sources []unitypackage.Source
		for _, f := range files {
			p := filepath.Join(outDir, f.Name)
			if err := mediaexr.WriteFile(p, f.Data); err != nil {
				return err
			}
			rep.ExportFiles = append(rep.ExportFiles, p)
			switch f.Name {
			case stem + ".ragdoll.unity.json":
				sources = append(sources, unitypackage.Source{File: p, Path: f.Name})
			case authormeshislands.RagdollUnityScriptName:
				// The editor script keeps the Editor folder earlier packages put it in, since its guid derives from its path; its #if UNITY_EDITOR guard already keeps it out of player builds.
				sources = append(sources, unitypackage.Source{File: p, Path: "Editor/" + f.Name})
			}
		}
		if unity.File != "" {
			if err := unity.PackFiles(sources); err != nil {
				return fmt.Errorf("collision -engine: %w", err)
			}
			rep.UnityPackage = unity.File
		}
	}

	rep.Ragdoll = rag
	rep.Collision = &colOut.Report
	return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
		fmt.Fprintf(w, "ragdoll: %d bodies (%.1f kg), %d joints, %d ignore pairs\n", len(rag.Bodies), rag.TotalMass, len(rag.Joints), len(rag.IgnorePairs))
		colOut.Summary(w)
		if outPath != "" {
			fmt.Fprintf(w, "wrote %s\n", outPath)
		}
		if glbOutPath != "" {
			fmt.Fprintf(w, "wrote %s\n", glbOutPath)
		}
		for _, p := range rep.ExportFiles {
			fmt.Fprintf(w, "wrote %s\n", p)
		}
		if rep.UnityPackage != "" {
			fmt.Fprintf(w, "wrote %s\n", rep.UnityPackage)
		}
	})
}

func runCollisionMode(a *App, inPath, modeStr, outPath string, jsonOut bool) error {
	mode, err := clicore.ParseCollisionFlag("mode", modeStr)
	if err != nil {
		return err
	}
	if outPath == "" || !strings.EqualFold(filepath.Ext(outPath), ".glb") {
		return clicore.Usagef("collision -mode needs -o <file.glb>")
	}
	if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
		return clicore.Usagef("collision -mode needs a .glb input model")
	}
	sc, ds, _, err := LoadModelGLB(inPath, clicore.ModelVars{})
	if err != nil {
		return err
	}
	rep := clicore.CollisionCommandResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "collision", Diagnostics: ds},
		Input:      inPath,
		Output:     outPath,
	}
	if diag.HasErrors(ds) {
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
	}
	colOut, err := clicore.FitCollision(sc, *mode, clicore.SceneBase(inPath))
	if err != nil {
		return err
	}
	srcGLB, err := os.ReadFile(inPath)
	if err != nil {
		return err
	}
	outGLB, err := colOut.Apply(srcGLB)
	if err != nil {
		return err
	}
	if err := mediaexr.WriteFile(outPath, outGLB); err != nil {
		return err
	}
	rep.Collision = &colOut.Report
	return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
		colOut.Summary(w)
		fmt.Fprintf(w, "wrote %s\n", outPath)
	})
}
