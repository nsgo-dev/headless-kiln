package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenepreflight"
)

var preflightCommand = &command{
	name:    "preflight",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Validate a 3D model against game-engine budgets and optionally auto-fix issues",
	define:  definePreflight,
}

type preflightResult struct {
	result
	Input string `json:"input"`
	*scenepreflight.PreflightReport
}

type preflightFixResult struct {
	result
	Input        string                          `json:"input"`
	File         string                          `json:"file,omitempty"`
	Bytes        int                             `json:"bytes,omitempty"`
	Profile      scenepreflight.PreflightProfile `json:"profile"`
	Passed       bool                            `json:"passed"`
	Score        int                             `json:"score"`
	Before       scenepreflight.PreflightReport  `json:"before"`
	After        scenepreflight.PreflightReport  `json:"after"`
	FixedChecks  []string                        `json:"fixedChecks,omitempty"`
	AppliedFixes []string                        `json:"appliedFixes,omitempty"`
}

func definePreflight(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		profileStr string
		fix        bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&profileStr, "profile", string(scenepreflight.PreflightProfileNSGo), "target engine budget `profile`: "+scenepreflight.PlatformProfileNames())
	fs.BoolVar(&fix, "fix", false, "repair auto-fixable issues (transforms, duplicate materials, skin weights, missing UV0) and write the fixed model to -o")
	fs.StringVar(&out, "o", "", "output GLB `file` when -fix is set (default out/<name>-preflight.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("preflight takes one model or scene file, got %d arguments", len(args))
		}
		profile, err := scenepreflight.ParsePreflightProfile(profileStr)
		if err != nil {
			return usagef("-profile: %v", err)
		}
		if !fix && out != "" {
			return usagef("-o requires -fix")
		}
		if fix && out != "" && strings.ToLower(filepath.Ext(out)) != ".glb" {
			return usagef("-o must end in .glb, got %q", out)
		}

		inPath := args[0]
		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}

		if !fix {
			doc := preflightResult{
				result: result{Version: jsonVersion, Command: "preflight", Diagnostics: ds},
				Input:  inPath,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			rep, err := scenepreflight.RunPreflight(sc.Built, profile)
			if err != nil {
				return err
			}
			doc.PreflightReport = &rep
			if !asJSON {
				printPreflightReport(a, rep)
			}
			return a.finish(asJSON, &doc, &doc.result)
		}

		if out == "" {
			stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
			if !isMeshModel(inPath) {
				stem = sceneBase(inPath)
			}
			out = filepath.Join("out", stem+"-preflight.glb")
		}

		doc := preflightFixResult{
			result:  result{Version: jsonVersion, Command: "preflight", Diagnostics: ds},
			Input:   inPath,
			Profile: profile,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		fixRep, err := scenepreflight.PreflightFix(sc.Built, profile)
		if err != nil {
			return err
		}

		// Preserve model animations unless rigid transforms were baked.
		transformsBaked := false
		for _, msg := range fixRep.AppliedFixes {
			if strings.Contains(msg, "transforms") {
				transformsBaked = true
				break
			}
		}
		var modelAnims []scenemodel.GLBAnimation
		if !transformsBaked {
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
		}
		glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return fmt.Errorf("preflight export: %w", err)
		}
		if err := writeBytesAtomic(out, glbBytes); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(glbBytes)
		doc.Before = fixRep.Before
		doc.After = fixRep.After
		doc.Passed = fixRep.After.Passed
		doc.Score = fixRep.After.Score
		doc.FixedChecks = fixRep.FixedChecks
		doc.AppliedFixes = fixRep.AppliedFixes

		if !asJSON {
			printPreflightReport(a, fixRep.After)
			fmt.Fprintf(a.stdout, "fixed: %s (score: %d -> %d, fixed checks: %d, %d bytes)\n",
				out, fixRep.Before.Score, fixRep.After.Score, len(fixRep.FixedChecks), doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func printPreflightReport(a *app, rep scenepreflight.PreflightReport) {
	tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "CHECK\tSTATUS\tVALUE\tBUDGET\tFIXABLE\tMESSAGE")
	for _, c := range rep.Checks {
		fixStr := "-"
		if c.Fixable {
			fixStr = "yes"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			c.ID, strings.ToUpper(string(c.Status)), c.Value, c.Budget, fixStr, c.Message)
	}
	_ = tw.Flush()
	verdict := "FAIL"
	if rep.Passed {
		verdict = "PASS"
	}
	fmt.Fprintf(a.stdout, "preflight (%s): %s (score %d/100)\n", rep.Profile, verdict, rep.Score)
}
