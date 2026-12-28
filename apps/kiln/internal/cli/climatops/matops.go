package climatops

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MatopsCommand = &cliassemble2.Command{
	Name:    "matops",
	Args:    "merge|assign <model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Merge duplicate GLB material slots, or assign parts another material; to join parts that share a material into fewer draw calls use kiln glbopt, and to bake different materials into one use kiln swatch for flat colors or kiln atlas for textures",
	Define:  defineMatOps,
}

var matopsFlags = map[string][]string{
	"merge":  {"o", "tolerance", "join-parts"},
	"assign": {"o", "part", "material"},
}

type MatopsMergeResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	scenelod.MaterialMergeReport
}

type MatopsAssignResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	scenelod.MaterialAssignReport
}

func defineMatOps(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out         string
		tol         float64
		joinParts   bool
		partPattern string
		materialRef string
		asJSON      bool
	)
	fs.StringVar(&out, "o", "", "output GLB `file` for merge or assign")
	fs.Float64Var(&tol, "tolerance", scenelod.DefaultMaterialMergeTolerance, "merge: per-channel PBR parameter `tolerance` (>= 0)")
	fs.BoolVar(&joinParts, "join-parts", false, "merge: concatenate compatible static rigid parts sharing a material to reduce draw calls (kiln glbopt does this along with its other optimizations)")
	fs.StringVar(&partPattern, "part", "", "assign: part or node `name` or glob pattern (such as \"Armor_*\")")
	fs.StringVar(&materialRef, "material", "", "assign: `*.material.yaml` file or existing material slot name")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 1 {
			return clicore.Usagef("matops requires a subcommand: merge or assign")
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		allowed, ok := matopsFlags[op]
		if !ok {
			return clicore.Usagef("unknown matops subcommand %q (want merge or assign)", args[0])
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		for name := range set {
			if name == "json" {
				continue
			}
			if !slices.Contains(allowed, name) {
				return clicore.Usagef("-%s is not used by matops %s", name, op)
			}
		}

		if len(args) != 2 {
			return clicore.Usagef("matops %s takes one model file, got %d arguments", op, len(args)-1)
		}
		modelPath := args[1]

		if out != "" && strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		switch op {
		case "merge":
			if math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 {
				return clicore.Usagef("-tolerance must be >= 0, got %v", tol)
			}
			if out == "" {
				out = filepath.Join("out", clicore.SceneBase(modelPath)+"-merged.glb")
			}
			sc, ds, err := climesh.LoadMeshInput(modelPath)
			if err != nil && sc == nil {
				return err
			}
			doc := MatopsMergeResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "matops", Diagnostics: ds},
				Operation:  op,
				Model:      modelPath,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			rep, err := scenelod.MergeMaterials(sc.Built, scenelod.MaterialMergeOptions{
				Tolerance: tol,
				JoinParts: joinParts,
			})
			if err != nil {
				return err
			}
			n, err := exportMatOpsGLB(sc.Built, out)
			if err != nil {
				return err
			}
			doc.MaterialMergeReport = rep
			doc.File = out
			doc.Bytes = n
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (materials: %d -> %d, draw calls: %d -> %d)\n",
					out, rep.MaterialsBefore, rep.MaterialsAfter, rep.DrawCallsBefore, rep.DrawCallsAfter)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case "assign":
			if strings.TrimSpace(partPattern) == "" {
				return clicore.Usagef("matops assign requires -part <part-glob>")
			}
			if strings.TrimSpace(materialRef) == "" {
				return clicore.Usagef("matops assign requires -material <file.material.yaml|slot-name>")
			}
			if out == "" {
				out = filepath.Join("out", clicore.SceneBase(modelPath)+"-assigned.glb")
			}
			sc, ds, err := climesh.LoadMeshInput(modelPath)
			if err != nil && sc == nil {
				return err
			}
			doc := MatopsAssignResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "matops", Diagnostics: ds},
				Operation:  op,
				Model:      modelPath,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			assignOpts := scenelod.MaterialAssignOptions{
				PartPattern: partPattern,
			}
			if isMaterialYAMLRef(materialRef) {
				mat, stem, mds, merr := scenewaterbody.LoadMaterialFile(materialRef)
				doc.Diagnostics = append(doc.Diagnostics, mds...)
				if merr != nil {
					if diag.HasErrors(mds) {
						return a.Finish(asJSON, &doc, &doc.JSONResult)
					}
					return merr
				}
				assignOpts.Material = &mat
				assignOpts.MaterialName = stem
			} else {
				assignOpts.SlotName = materialRef
			}
			rep, err := scenelod.AssignMaterial(sc.Built, assignOpts)
			if err != nil {
				return err
			}
			n, err := exportMatOpsGLB(sc.Built, out)
			if err != nil {
				return err
			}
			doc.MaterialAssignReport = rep
			doc.File = out
			doc.Bytes = n
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (assigned %q to %d part(s))\n",
					out, rep.AssignedMaterial, rep.ModifiedParts)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		return nil
	}
}

func isMaterialYAMLRef(ref string) bool {
	low := strings.ToLower(strings.TrimSpace(ref))
	if strings.HasSuffix(low, ".material.yaml") || strings.HasSuffix(low, ".material.yml") {
		return true
	}
	if strings.HasSuffix(low, ".yaml") || strings.HasSuffix(low, ".yml") {
		if info, err := os.Stat(ref); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func exportMatOpsGLB(b *scenemodel.Built, out string) (int, error) {
	glbBytes, err := matOpsGLB(b)
	if err != nil {
		return 0, err
	}
	if err := cliuv.WriteBytesAtomic(out, glbBytes); err != nil {
		return 0, err
	}
	return len(glbBytes), nil
}

// matOpsGLB is b as a .glb with the model's clips.
func matOpsGLB(b *scenemodel.Built) ([]byte, error) {
	var modelAnims []scenemodel.GLBAnimation
	modelClips, _ := scenefbx.ModelClips(b, 30)
	for _, mc := range modelClips {
		modelAnims = append(modelAnims, mc.Animation)
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(b, modelAnims)
	if err != nil {
		return nil, fmt.Errorf("matops export: %w", err)
	}
	return glbBytes, nil
}
