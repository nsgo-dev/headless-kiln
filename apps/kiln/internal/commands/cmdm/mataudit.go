package cmdm

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var MatauditCommand = &clikit.Command{
	Name:    "mataudit",
	Args:    "<input.glb>",
	Summary: "Audit GLB materials for real-time game issues and optionally auto-fix",
	Define:  maudDefine,
}

type maudResult struct {
	clikit.Result
	authorbuild.MatAuditReport
}

func maudDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		maxMaterials   int
		dedupe         bool
		pruneUnused    bool
		clampRoughness float64
		fixOpaqueBlend bool
		out            string
		strict         bool
		asJSON         bool
	)

	fs.IntVar(&maxMaterials, "max-materials", 16, "maximum material slot `count` before warning")
	fs.BoolVar(&dedupe, "dedupe", false, "merge identical materials and remap primitive indices when writing -o (for near-identical ones use kiln matops merge -tolerance)")
	fs.BoolVar(&pruneUnused, "prune-unused", false, "remove unreferenced materials and remap indices when writing -o")
	fs.Float64Var(&clampRoughness, "clamp-roughness", 0, "minimum roughness `floor` in [0, 1] (e.g. 0.04) applied when writing -o")
	fs.BoolVar(&fixOpaqueBlend, "fix-opaque-blend", false, "convert BLEND materials with alpha >= 0.999 and no baseColorTexture to OPAQUE when writing -o")
	fs.StringVar(&out, "o", "", "optional output GLB `file`; when set, writes the fixed GLB")
	fs.BoolVar(&strict, "strict", false, "exit non-zero if any warning or error issue is reported")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("mataudit takes one input GLB file, got %d arguments", len(args))
		}
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		if maxMaterials < 1 {
			return clikit.Usagef("-max-materials must be >= 1, got %d", maxMaterials)
		}
		if math.IsNaN(clampRoughness) || math.IsInf(clampRoughness, 0) || clampRoughness < 0 || clampRoughness > 1 {
			return clikit.Usagef("-clamp-roughness must be in [0, 1], got %v", clampRoughness)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		outPath := strings.TrimSpace(out)
		if outPath != "" {
			if strings.ToLower(filepath.Ext(outPath)) != ".glb" {
				return clikit.Usagef("-o must end in .glb, got %q", outPath)
			}
		} else {
			for _, name := range []string{"dedupe", "prune-unused", "clamp-roughness", "fix-opaque-blend"} {
				if set[name] {
					return clikit.Usagef("-%s requires -o <output.glb>", name)
				}
			}
		}

		rep, err := authorbuild.AuditMaterialsGLB(args[0], outPath, authorbuild.MatAuditOptions{
			MaxMaterials:   maxMaterials,
			Dedupe:         dedupe,
			PruneUnused:    pruneUnused,
			ClampRoughness: clampRoughness,
			FixOpaqueBlend: fixOpaqueBlend,
		})
		if err != nil {
			return err
		}

		doc := maudResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "mataudit",
				Diagnostics: []diag.Diagnostic{},
			},
			MatAuditReport: rep,
		}
		if strict && !rep.Pass {
			doc.Error = fmt.Sprintf("material audit failed with %d issue(s)", len(rep.Issues))
		}
		stdout := a.Stdout
		if err := report.Write(stdout, maudRun(args[0], rep)); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			maudPrintReport(w, rep)
		})
	}
}

// maudRun returns the audit's issues as a -report run; a material's issue names the material.
func maudRun(path string, rep authorbuild.MatAuditReport) *clireport.Run {
	run := &clireport.Run{Command: "mataudit", Inputs: []string{path}, Describe: describeMatAudit}
	for _, iss := range rep.Issues {
		f := clireport.Finding{Rule: iss.Code, Severity: iss.Severity, Message: iss.Message, File: path, Category: "material"}
		if iss.MaterialIndex >= 0 {
			f.Logical = []clireport.Logical{{Name: iss.MaterialName, FullyQualifiedName: fmt.Sprintf("/materials/%d", iss.MaterialIndex), Kind: "object"}}
		}
		run.Findings = append(run.Findings, f)
	}
	return run
}

func describeMatAudit(code string) clireport.Rule {
	return clireport.Rule{Short: clireport.Humanize(code), Full: "kiln mataudit issue " + code + ": " + strings.ToLower(clireport.Humanize(code)) + ", a material setting that costs or looks wrong in a real-time engine."}
}

func maudPrintReport(w io.Writer, rep authorbuild.MatAuditReport) {
	if len(rep.Materials) > 0 {
		tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "INDEX\tNAME\tUSES\tALPHA\t2-SIDED\tMETALLIC\tROUGHNESS\tISSUES")
		for _, m := range rep.Materials {
			issueStr := "-"
			if len(m.Issues) > 0 {
				issueStr = strings.Join(m.Issues, ",")
			}
			fmt.Fprintf(tw, "%d\t%s\t%d\t%s\t%t\t%.2f\t%.2f\t%s\n",
				m.Index, m.Name, m.UsedByPrimitives, m.AlphaMode, m.DoubleSided, m.Metallic, m.Roughness, issueStr)
		}
		_ = tw.Flush()
	}
	for _, iss := range rep.Issues {
		fmt.Fprintf(w, "  [%s] %s: %s\n", iss.Severity, iss.Code, iss.Message)
	}
	verdict := "PASS"
	if !rep.Pass {
		verdict = "WARN"
	}
	if rep.Output != "" {
		fmt.Fprintf(w, "mataudit -> %s (%s): %d material(s) (%d used, %d unused, %d dup groups, %d fixed, %d issue(s))\n",
			rep.Output, verdict, rep.MaterialCount, rep.UsedCount, rep.UnusedCount, rep.DuplicateGroups, rep.FixedCount, len(rep.Issues))
	} else {
		fmt.Fprintf(w, "mataudit (%s): %d material(s) (%d used, %d unused, %d dup groups, %d double-sided, %d blend, %d issue(s))\n",
			verdict, rep.MaterialCount, rep.UsedCount, rep.UnusedCount, rep.DuplicateGroups, rep.DoubleSidedCount, rep.BlendCount, len(rep.Issues))
	}
}
