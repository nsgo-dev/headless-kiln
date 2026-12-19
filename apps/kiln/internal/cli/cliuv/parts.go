package cliuv

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var PartsCommand = &cliassemble2.Command{
	Name:    "parts",
	Args:    "list <model.glb> | split <model.glb> | merge <a.glb> <b.glb> [...] | filter <model.glb>",
	Summary: "List, split by part/material/island, merge and filter GLB model parts",
	Define:  defineParts,
}

var partsFlags = map[string][]string{
	"list":   {},
	"split":  {"by", "out-dir", "center-pivot"},
	"merge":  {"o", "join-same-material"},
	"filter": {"o", "keep", "drop"},
}

type PartsListResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	scenescatter.PartsListReport
}

type PartsSplitResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	OutDir    string `json:"outDir,omitempty"`
	scenescatter.PartsSplitReport
}

type PartsMergeResult struct {
	clicore.JSONResult
	Operation string   `json:"operation"`
	Models    []string `json:"models"`
	File      string   `json:"file,omitempty"`
	Bytes     int      `json:"bytes,omitempty"`
	scenescatter.PartsMergeReport
}

type PartsFilterResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	scenescatter.PartsFilterReport
}

func defineParts(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		byStr            string
		outDir           string
		centerPivotStr   string
		out              string
		joinSameMaterial bool
		keepStr          string
		dropStr          string
		asJSON           bool
	)
	fs.StringVar(&byStr, "by", "part", "split: separation `mode`: part, material or island")
	fs.StringVar(&outDir, "out-dir", "", "split: output `directory` for separated .glb files (default out/<name>-parts)")
	fs.StringVar(&centerPivotStr, "center-pivot", "none", "split: recenter each split piece's origin (`mode`: none, bottom or center)")
	fs.StringVar(&out, "o", "", "merge, filter: output GLB `file`")
	fs.BoolVar(&joinSameMaterial, "join-same-material", false, "merge: deduplicate identical materials and join compatible rigid parts sharing a material")
	fs.StringVar(&keepStr, "keep", "", "filter: comma-separated part name `globs` to keep (such as \"Head*,Torso*\")")
	fs.StringVar(&dropStr, "drop", "", "filter: comma-separated part name `globs` to drop (such as \"*_Collider,*_Helper\")")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 1 {
			return clicore.Usagef("parts requires a subcommand: list, split, merge or filter")
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		allowed, ok := partsFlags[op]
		if !ok {
			return clicore.Usagef("unknown parts subcommand %q (want list, split, merge or filter)", args[0])
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		for name := range set {
			if name == "json" {
				continue
			}
			if !slices.Contains(allowed, name) {
				return clicore.Usagef("-%s is not used by parts %s", name, op)
			}
		}

		switch op {
		case "list":
			if len(args) != 2 {
				return clicore.Usagef("parts list takes one model file, got %d arguments", len(args)-1)
			}
			modelPath := args[1]
			sc, ds, err := climesh.LoadMeshInput(modelPath)
			if err != nil && sc == nil {
				return err
			}
			doc := PartsListResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "parts", Diagnostics: ds},
				Operation:  op,
				Model:      modelPath,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.PartsListReport = scenescatter.ListParts(sc.Built)
			if !asJSON {
				printPartsList(a, doc.PartsListReport)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case "split":
			if len(args) != 2 {
				return clicore.Usagef("parts split takes one model file, got %d arguments", len(args)-1)
			}
			modelPath := args[1]
			mode, err := scenescatter.ParsePartsSplitMode(byStr)
			if err != nil {
				return clicore.Usagef("-by: %v", err)
			}
			pivotMode, err := scenescatter.ParsePartsSplitPivot(centerPivotStr)
			if err != nil {
				return clicore.Usagef("-center-pivot: %v", err)
			}
			if strings.TrimSpace(outDir) == "" {
				outDir = filepath.Join("out", clicore.SceneBase(modelPath)+"-parts")
			}

			sc, ds, err := climesh.LoadMeshInput(modelPath)
			if err != nil && sc == nil {
				return err
			}
			doc := PartsSplitResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "parts", Diagnostics: ds},
				Operation:  op,
				Model:      modelPath,
				OutDir:     outDir,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}

			pieces, rep, err := scenemesh.SplitParts(sc.Built, scenescatter.PartsSplitOptions{
				By:          mode,
				CenterPivot: pivotMode,
			})
			if err != nil {
				return err
			}

			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			for i, piece := range pieces {
				dest := filepath.Join(outDir, piece.Info.File)
				n, err := exportPartsGLB(piece.Built, dest)
				if err != nil {
					return err
				}
				rep.Pieces[i].File = dest
				rep.Pieces[i].Bytes = n
			}
			doc.PartsSplitReport = rep
			if !asJSON {
				for _, p := range rep.Pieces {
					fmt.Fprintf(a.Stdout, "%s (%s: %d verts, %d tris, %d bytes)\n",
						p.File, p.Name, p.Vertices, p.Triangles, p.Bytes)
				}
				fmt.Fprintf(a.Stdout, "split %d piece(s) by %s into %s\n", rep.PieceCount, rep.By, outDir)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case "merge":
			if len(args) < 3 {
				return clicore.Usagef("parts merge takes at least 2 model files, got %d arguments", len(args)-1)
			}
			modelPaths := args[1:]
			if out != "" && strings.ToLower(filepath.Ext(out)) != ".glb" {
				return clicore.Usagef("-o must end in .glb, got %q", out)
			}
			if out == "" {
				out = filepath.Join("out", clicore.SceneBase(modelPaths[0])+"-merged.glb")
			}

			doc := PartsMergeResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "parts"},
				Operation:  op,
				Models:     modelPaths,
			}
			inputs := make([]scenescatter.MergePartInput, 0, len(modelPaths))
			for _, mp := range modelPaths {
				sc, ds, err := climesh.LoadMeshInput(mp)
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				if err != nil && sc == nil {
					return err
				}
				if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
					diag.Sort(doc.Diagnostics)
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				inputs = append(inputs, scenescatter.MergePartInput{
					Name:  clicore.SceneBase(mp),
					Built: sc.Built,
				})
			}
			diag.Sort(doc.Diagnostics)

			merged, rep, err := scenemesh.MergeParts(inputs, scenescatter.PartsMergeOptions{
				JoinSameMaterial: joinSameMaterial,
			})
			if err != nil {
				return err
			}
			n, err := exportPartsGLB(merged, out)
			if err != nil {
				return err
			}
			doc.PartsMergeReport = rep
			doc.File = out
			doc.Bytes = n
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (inputs: %d, parts: %d -> %d, materials: %d -> %d, %d tris, %d bytes)\n",
					out, rep.Inputs, rep.PartsBefore, rep.PartsAfter, rep.MaterialsBefore, rep.MaterialsAfter, rep.TotalTriangles, n)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case "filter":
			if len(args) != 2 {
				return clicore.Usagef("parts filter takes one model file, got %d arguments", len(args)-1)
			}
			modelPath := args[1]
			keepGlobs, err := scenescatter.ParseGlobList(keepStr)
			if err != nil {
				return clicore.Usagef("-keep: %v", err)
			}
			dropGlobs, err := scenescatter.ParseGlobList(dropStr)
			if err != nil {
				return clicore.Usagef("-drop: %v", err)
			}
			if len(keepGlobs) == 0 && len(dropGlobs) == 0 {
				return clicore.Usagef("parts filter requires at least one of -keep or -drop")
			}
			if out != "" && strings.ToLower(filepath.Ext(out)) != ".glb" {
				return clicore.Usagef("-o must end in .glb, got %q", out)
			}
			if out == "" {
				out = filepath.Join("out", clicore.SceneBase(modelPath)+"-filtered.glb")
			}

			sc, ds, err := climesh.LoadMeshInput(modelPath)
			if err != nil && sc == nil {
				return err
			}
			doc := PartsFilterResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "parts", Diagnostics: ds},
				Operation:  op,
				Model:      modelPath,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}

			filtered, rep, err := scenemesh.FilterParts(sc.Built, scenescatter.PartsFilterOptions{
				Keep: keepGlobs,
				Drop: dropGlobs,
			})
			if err != nil {
				return err
			}
			n, err := exportPartsGLB(filtered, out)
			if err != nil {
				return err
			}
			doc.PartsFilterReport = rep
			doc.File = out
			doc.Bytes = n
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (kept %d/%d part(s), dropped %d, %d tris, %d bytes)\n",
					out, rep.PartsAfter, rep.PartsBefore, len(rep.Dropped), rep.TotalTriangles, n)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		return nil
	}
}

func exportPartsGLB(b *scenemodel.Built, out string) (int, error) {
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return 0, fmt.Errorf("parts export: %w", err)
	}
	if err := WriteBytesAtomic(out, glbBytes); err != nil {
		return 0, err
	}
	return len(glbBytes), nil
}

func printPartsList(a *cliassemble2.App, rep scenescatter.PartsListReport) {
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "IDX\tNAME\tMATERIAL\tVERTS\tTRIS\tISLANDS\tSKINNED\tBOUNDS")
	for _, p := range rep.Parts {
		bStr := "-"
		if p.Bounds != nil {
			bStr = fmt.Sprintf("[%.2f,%.2f,%.2f]..[%.2f,%.2f,%.2f]",
				p.Bounds.Min[0], p.Bounds.Min[1], p.Bounds.Min[2],
				p.Bounds.Max[0], p.Bounds.Max[1], p.Bounds.Max[2])
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%d\t%d\t%d\t%t\t%s\n",
			p.Index, p.Name, p.Material, p.Vertices, p.Triangles, p.Islands, p.Skinned, bStr)
	}
	_ = tw.Flush()
	fmt.Fprintf(a.Stdout, "parts: %d (%d drawables), vertices: %d, triangles: %d, islands: %d\n",
		rep.PartCount, rep.DrawableCount, rep.TotalVertices, rep.TotalTriangles, rep.TotalIslands)
}
