package cliuv

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var PartsCommand = &cliassemble2.Command{
	Name:    "parts",
	Args:    "[list|filter] <model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "List the parts of a model and keep or drop them by part name, material, index or triangle count; kiln split separates a model into its parts, kiln merge joins models",
	Define:  defineParts,
}

var partsFlags = map[string][]string{
	"list":   {},
	"filter": {"o", "keep", "drop", "min-tris", "one-mesh", "sort"},
}

type PartsListResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	scenescatter.PartsListReport
}

type PartsFilterResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	// Sidecars are the files written next to File, such as an .obj's .mtl.
	Sidecars []string `json:"sidecars,omitempty"`
	scenescatter.PartsFilterReport
}

func defineParts(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out     string
		keepStr string
		dropStr string
		minTris int
		oneMesh bool
		sortStr string
		asJSON  bool
	)
	fs.StringVar(&out, "o", "", "filter: output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-filtered.glb)")
	fs.StringVar(&keepStr, "keep", "", "filter: comma-separated `globs` of part names or material names, or part numbers as kiln parts list prints them, to keep (such as \"Head*,Torso*\" or \"0,2\")")
	fs.StringVar(&dropStr, "drop", "", "filter: comma-separated `globs` of part names or material names, or part numbers, to drop (such as \"*_Collider,*_Helper\")")
	fs.IntVar(&minTris, "min-tris", 0, "filter: drop the parts with fewer than `N` triangles")
	fs.BoolVar(&oneMesh, "one-mesh", false, "filter: write the kept parts as the primitives of one static mesh, their transforms baked in; without -keep, -drop and -min-tris it takes every part")
	fs.StringVar(&sortStr, "sort", "none", "filter: `order` of the primitives of -one-mesh: none, draw-order (opaque, then masked, then blended, each by triangle count from most to least), tris-desc or material (by name)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 1 {
			return clicore.Usagef("parts requires a subcommand: list or filter")
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		if len(args) == 1 && partsFlags[op] == nil && op != "split" && filepath.Ext(op) != "" {
			// A model alone is a question about its parts; with -keep and the like it is one to filter.
			op = "list"
			fs.Visit(func(f *flag.Flag) {
				if f.Name != "json" {
					op = "filter"
				}
			})
			args = []string{op, args[0]}
		}
		if op == "split" {
			return clicore.Usagef("parts split is now kiln split: -by part, no longer the default, and material keep their names, -by island is -by loose, which joins shells that touch across parts, -out-dir keeps its name with the default out/<name>-split instead of out/<name>-parts, and -center-pivot is -recenter")
		}
		allowed, ok := partsFlags[op]
		if !ok {
			return clicore.Usagef("unknown parts subcommand %q (want list or filter)", args[0])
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
			if minTris < 0 {
				return clicore.Usagef("-min-tris must be >= 0, got %d", minTris)
			}
			if len(keepGlobs) == 0 && len(dropGlobs) == 0 && minTris == 0 && !oneMesh {
				return clicore.Usagef("parts filter requires at least one of -keep, -drop, -min-tris or -one-mesh")
			}
			sortMode, err := authormeshtelevision.ParseMeshSubmeshSort(sortStr)
			if err != nil {
				return clicore.Usagef("-sort: %v", err)
			}
			if set["sort"] && !oneMesh {
				return clicore.Usagef("-sort orders the primitives of -one-mesh: add -one-mesh")
			}
			if _, ok := clibakemaps.MeshFormat(out); out != "" && !ok {
				return clicore.Usagef("-o must end in %s, got %q", clibakemaps.MeshFormatExts, out)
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
				Keep:    keepGlobs,
				Drop:    dropGlobs,
				MinTris: minTris,
				All:     oneMesh,
			})
			if err != nil {
				return err
			}
			for _, pat := range rep.Unmatched {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning,
					Code:     diag.CodePartsUnmatched,
					Stage:    diag.StageExport,
					File:     modelPath,
					Message:  fmt.Sprintf("the pattern %q matches no part name, material name or part number", pat),
					Fix:      patternFix(sc.Built, pat, modelPath),
				})
			}
			rig := scenefbx.ModelRig(sc.Built)
			doc.Diagnostics = append(doc.Diagnostics, clibakemaps.HiddenDropped(sc, modelPath, "parts filter")...)
			if oneMesh {
				filtered, err = authormeshtelevision.OneMesh(sc.Built, clicore.SceneBase(modelPath), sortMode, func(p *scenemodel.Part) bool { return rep.KeptParts[p] })
				if err != nil {
					return fmt.Errorf("parts filter: %w", err)
				}
				doc.Diagnostics = append(doc.Diagnostics, rig.Dropped(modelPath, "parts filter -one-mesh", "leave out -one-mesh to keep skins")...)
			} else {
				doc.Diagnostics = append(doc.Diagnostics, scenefbx.Rig{Clips: rig.Clips}.Dropped(modelPath, "parts filter", "")...)
			}
			n, sidecars, ds, err := exportParts(filtered, out)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			doc.PartsFilterReport = rep
			doc.File = out
			doc.Bytes = n
			doc.Sidecars = sidecars
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (kept %d/%d part(s), dropped %d, %d tris, %d bytes)\n",
					out, rep.PartsAfter, rep.PartsBefore, len(rep.Dropped), rep.TotalTriangles, n)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		return nil
	}
}

// patternFix is what to do about a pattern that no part of b, read from path, goes by.
func patternFix(b *scenemodel.Built, pattern, path string) string {
	for _, p := range scenescatter.ListParts(b).Parts {
		for _, in := range p.Inside {
			if ok, _ := filepath.Match(pattern, in.Name); ok {
				return in.Name + " is one with the rest of " + p.Drawable + " here: build the .cad.yaml file with kiln cad -parts, which keeps them apart"
			}
		}
	}
	return "run kiln parts list " + path + " to see them"
}

// exportParts writes b to out in the format its name ends in and returns the file's size, the files written next to it and what the format cannot carry.
func exportParts(b *scenemodel.Built, out string) (int, []string, []diag.Diagnostic, error) {
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("parts export: %w", err)
	}
	if strings.EqualFold(filepath.Ext(out), ".glb") {
		return len(data), nil, nil, WriteBytesAtomic(out, data)
	}
	dir, err := os.MkdirTemp("", "kiln-parts-")
	if err != nil {
		return 0, nil, nil, err
	}
	defer os.RemoveAll(dir)
	glb := filepath.Join(dir, "parts.glb")
	if err := os.WriteFile(glb, data, 0o600); err != nil {
		return 0, nil, nil, err
	}
	sidecars, ds, err := clibakemaps.ExportModelGLB(glb, out)
	if err != nil {
		return 0, nil, nil, err
	}
	st, err := os.Stat(out)
	if err != nil {
		return 0, nil, nil, err
	}
	return int(st.Size()), sidecars, ds, nil
}

func printPartsList(a *cliassemble2.App, rep scenescatter.PartsListReport) {
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "IDX\tNAME\tMATERIAL\tALPHA\tVERTS\tTRIS\tISLANDS\tSKINNED\tBOUNDS")
	box := func(b *scenecore4.Box) string {
		if b == nil {
			return "-"
		}
		return fmt.Sprintf("[%.2f,%.2f,%.2f]..[%.2f,%.2f,%.2f]", b.Min[0], b.Min[1], b.Min[2], b.Max[0], b.Max[1], b.Max[2])
	}
	for _, p := range rep.Parts {
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%d\t%d\t%d\t%t\t%s\n",
			p.Index, p.Name, p.Material, p.Alpha, p.Vertices, p.Triangles, p.Islands, p.Skinned, box(p.Bounds))
		for _, in := range p.Inside {
			fmt.Fprintf(tw, "\t  in it: %s\t\t\t\t\t\t\t%s\n", in.Name, box(in.Bounds))
		}
	}
	_ = tw.Flush()
	fmt.Fprintf(a.Stdout, "parts: %d (%d drawables), vertices: %d, triangles: %d, islands: %d\n",
		rep.PartCount, rep.DrawableCount, rep.TotalVertices, rep.TotalTriangles, rep.TotalIslands)
}
