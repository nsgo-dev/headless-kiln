package climatops

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MatopsCommand = &cliassemble2.Command{
	Name:    "matops",
	Args:    "list <model.glb> | merge <model.glb> | edit <model.glb> | assign <model.glb>",
	Summary: "Audit, deduplicate, edit and assign GLB material slots and join rigid parts sharing a material to reduce draw calls",
	Define:  defineMatOps,
}

var matopsFlags = map[string][]string{
	"list":   {},
	"merge":  {"o", "tolerance", "join-parts"},
	"edit":   {"o", "match", "color", "roughness", "metallic", "emissive", "emissive-intensity", "double-sided", "alpha", "rename", "basecolor-tex", "normal-tex", "orm-tex"},
	"assign": {"o", "part", "material"},
}

type MatopsListResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	scenelod.MaterialListReport
}

type MatopsMergeResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	scenelod.MaterialMergeReport
}

type MatopsEditResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	scenelod.MaterialEditReport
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
		out               string
		tol               float64
		joinParts         bool
		matchPattern      string
		colorHex          string
		roughness         float64
		metallic          float64
		emissiveHex       string
		emissiveIntensity float64
		doubleSidedStr    string
		alphaStr          string
		rename            string
		baseColorTex      string
		normalTex         string
		ormTex            string
		partPattern       string
		materialRef       string
		asJSON            bool
	)
	fs.StringVar(&out, "o", "", "output GLB `file` for merge, edit or assign")
	fs.Float64Var(&tol, "tolerance", scenelod.DefaultMaterialMergeTolerance, "merge: per-channel PBR parameter `tolerance` (>= 0)")
	fs.BoolVar(&joinParts, "join-parts", false, "merge: concatenate compatible static rigid parts sharing a material to reduce draw calls")
	fs.StringVar(&matchPattern, "match", "", "edit: material slot `name` or glob pattern (such as \"*\" or \"Steel_*\")")
	fs.StringVar(&colorHex, "color", "", "edit: sRGB base color override `#rrggbb` or #rrggbbaa")
	fs.Float64Var(&roughness, "roughness", -1, "edit: perceptual roughness override in `[0, 1]`")
	fs.Float64Var(&metallic, "metallic", -1, "edit: metalness override in `[0, 1]`")
	fs.StringVar(&emissiveHex, "emissive", "", "edit: sRGB emissive color override `#rrggbb`")
	fs.Float64Var(&emissiveIntensity, "emissive-intensity", -1, "edit: emissive intensity `multiplier` (>= 0)")
	fs.StringVar(&doubleSidedStr, "double-sided", "", "edit: double-sided shading `flag`: true or false")
	fs.StringVar(&alphaStr, "alpha", "", "edit: alpha `mode`: opaque, mask or blend")
	fs.StringVar(&rename, "rename", "", "edit: new `name` for matched material slot")
	fs.StringVar(&baseColorTex, "basecolor-tex", "", "edit: PNG or JPEG base color texture `file` to embed")
	fs.StringVar(&normalTex, "normal-tex", "", "edit: PNG or JPEG tangent-space normal map `file` to embed")
	fs.StringVar(&ormTex, "orm-tex", "", "edit: PNG or JPEG ORM (occlusion/roughness/metallic) texture `file` to embed")
	fs.StringVar(&partPattern, "part", "", "assign: part or node `name` or glob pattern (such as \"Armor_*\")")
	fs.StringVar(&materialRef, "material", "", "assign: `*.material.yaml` file or existing material slot name")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 1 {
			return clicore.Usagef("matops requires a subcommand: list, merge, edit or assign")
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		allowed, ok := matopsFlags[op]
		if !ok {
			return clicore.Usagef("unknown matops subcommand %q (want list, merge, edit or assign)", args[0])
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

		if op != "list" && out != "" && strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		switch op {
		case "list":
			sc, ds, err := climesh.LoadMeshInput(modelPath)
			if err != nil && sc == nil {
				return err
			}
			doc := MatopsListResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "matops", Diagnostics: ds},
				Operation:  op,
				Model:      modelPath,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.MaterialListReport = scenelod.ListMaterials(sc.Built)
			if !asJSON {
				printMaterialList(a, doc.MaterialListReport)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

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

		case "edit":
			if strings.TrimSpace(matchPattern) == "" {
				return clicore.Usagef("matops edit requires -match <name|glob|*>")
			}
			opts := scenelod.MaterialEditOptions{
				Match:  matchPattern,
				Rename: rename,
			}
			hasEdit := rename != ""
			if set["color"] {
				r, g, b, al, hasA, err := scenelod.ParseHexColorRGBA(colorHex)
				if err != nil {
					return clicore.Usagef("-color: %v", err)
				}
				c := [3]float64{r, g, b}
				opts.BaseColor = &c
				if hasA {
					opts.BaseAlpha = &al
				}
				hasEdit = true
			}
			if set["roughness"] {
				if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
					return clicore.Usagef("-roughness must be in [0, 1], got %v", roughness)
				}
				v := roughness
				opts.Roughness = &v
				hasEdit = true
			}
			if set["metallic"] {
				if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
					return clicore.Usagef("-metallic must be in [0, 1], got %v", metallic)
				}
				v := metallic
				opts.Metallic = &v
				hasEdit = true
			}
			if set["emissive"] {
				c, err := sceneproctex.ParseHexColorRGB(emissiveHex)
				if err != nil {
					return clicore.Usagef("-emissive: %v", err)
				}
				opts.Emissive = &c
				hasEdit = true
			}
			if set["emissive-intensity"] {
				if math.IsNaN(emissiveIntensity) || math.IsInf(emissiveIntensity, 0) || emissiveIntensity < 0 {
					return clicore.Usagef("-emissive-intensity must be >= 0, got %v", emissiveIntensity)
				}
				v := emissiveIntensity
				opts.EmissiveIntensity = &v
				hasEdit = true
			}
			if set["double-sided"] {
				switch strings.ToLower(strings.TrimSpace(doubleSidedStr)) {
				case "true":
					v := true
					opts.DoubleSided = &v
				case "false":
					v := false
					opts.DoubleSided = &v
				default:
					return clicore.Usagef("-double-sided must be true or false, got %q", doubleSidedStr)
				}
				hasEdit = true
			}
			if set["alpha"] {
				am, err := scenelod.ParseAlphaMode(alphaStr)
				if err != nil {
					return clicore.Usagef("-alpha: %v", err)
				}
				opts.AlphaMode = &am
				hasEdit = true
			}
			if set["basecolor-tex"] {
				tex, err := scenelod.LoadTextureFile(baseColorTex)
				if err != nil {
					return err
				}
				opts.BaseColorTex = tex
				hasEdit = true
			}
			if set["normal-tex"] {
				tex, err := scenelod.LoadTextureFile(normalTex)
				if err != nil {
					return err
				}
				opts.NormalTex = tex
				hasEdit = true
			}
			if set["orm-tex"] {
				tex, err := scenelod.LoadTextureFile(ormTex)
				if err != nil {
					return err
				}
				opts.ORMTex = tex
				hasEdit = true
			}
			if !hasEdit {
				return clicore.Usagef("matops edit requires at least one parameter or texture flag to modify")
			}
			if out == "" {
				out = filepath.Join("out", clicore.SceneBase(modelPath)+"-edited.glb")
			}
			sc, ds, err := climesh.LoadMeshInput(modelPath)
			if err != nil && sc == nil {
				return err
			}
			doc := MatopsEditResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "matops", Diagnostics: ds},
				Operation:  op,
				Model:      modelPath,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			rep, err := scenelod.EditMaterials(sc.Built, opts)
			if err != nil {
				return err
			}
			n, err := exportMatOpsGLB(sc.Built, out)
			if err != nil {
				return err
			}
			doc.MaterialEditReport = rep
			doc.File = out
			doc.Bytes = n
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (matched %d slot(s), modified %d part(s))\n",
					out, len(rep.MatchedSlots), rep.ModifiedParts)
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

func printMaterialList(a *cliassemble2.App, rep scenelod.MaterialListReport) {
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SLOT\tNAME\tCOLOR\tROUGH\tMETAL\tEMISSIVE\tALPHA\t2SIDE\tTEXTURES\tTRIS\tPARTS\tSTATUS")
	for _, s := range rep.Slots {
		em := s.Emissive
		if s.EmissiveIntensity > 1 {
			em = fmt.Sprintf("%s*%.2g", s.Emissive, s.EmissiveIntensity)
		}
		tex := "-"
		if len(s.Textures) > 0 {
			tex = strings.Join(s.Textures, ",")
		}
		status := "active"
		if s.Unused {
			status = "unused"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%.2f\t%.2f\t%s\t%s\t%t\t%s\t%d\t%d\t%s\n",
			s.Index, s.Name, s.BaseColor, s.Roughness, s.Metallic, em, s.AlphaMode, s.DoubleSided, tex, s.Triangles, s.Parts, status)
	}
	_ = tw.Flush()
	fmt.Fprintf(a.Stdout, "materials: %d (%d active, %d unused, %d duplicate), draw calls: %d, triangles: %d\n",
		rep.MaterialCount, rep.ActiveCount, rep.UnusedCount, rep.DuplicateCount, rep.DrawCalls, rep.Triangles)
	for _, w := range rep.Warnings {
		fmt.Fprintf(a.Stdout, "warning: %s\n", w)
	}
}
