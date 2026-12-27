package meshsu

import (
	"flag"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsubmeshCommand = &clikit.Command{
	Name:    "meshsubmesh",
	Args:    "<input.glb>",
	Summary: "Inspect, filter, prune, and draw-order sort GLB submeshes by material, glob, index, or triangle count",
	Define:  msbmDefine,
}

type msbmResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshtelevision.MeshSubmeshReport
}

func msbmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshSubmeshOptions()
	var (
		outPath string
		keepStr string
		dropStr string
		sortStr string
		minTris int
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (omit for inspect-only mode)")
	fs.StringVar(&keepStr, "keep", "", "comma-separated submesh indices, material names, or glob `patterns` to keep (mutually exclusive with -drop)")
	fs.StringVar(&dropStr, "drop", "", "comma-separated submesh indices, material names, or glob `patterns` to drop (mutually exclusive with -keep)")
	fs.StringVar(&sortStr, "sort", defaults.Sort, "submesh sort `order`: none, draw-order, tris-desc, or material")
	fs.IntVar(&minTris, "min-tris", defaults.MinTris, "drop submeshes with fewer than `N` triangles (>= 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshsubmesh takes one input GLB file, got %d arguments", len(args))
		}
		sortMode, err := authormeshtelevision.ParseMeshSubmeshSort(sortStr)
		if err != nil {
			return clikit.Usagef("-sort: %v", err)
		}
		if minTris < 0 {
			return clikit.Usagef("-min-tris must be >= 0, got %d", minTris)
		}
		keep := msbmSplitCSV(keepStr)
		drop := msbmSplitCSV(dropStr)
		if len(keep) > 0 && len(drop) > 0 {
			return clikit.Usagef("-keep and -drop are mutually exclusive")
		}

		opts := authormeshtelevision.MeshSubmeshOptions{
			Keep:    keep,
			Drop:    drop,
			Sort:    sortMode,
			MinTris: minTris,
		}

		model, err := a.ModelOut(strings.TrimSpace(outPath))
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshtelevision.FilterMeshSubmeshesGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := msbmResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshsubmesh"},
			MeshSubmeshReport: rep,
		}
		doc.Diagnostics = append(doc.Diagnostics, rep.Lost.Dropped(args[0], "meshsubmesh", "kiln split -by material keeps skins and clips")...)
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			msbmPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msbmSplitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for _, tok := range strings.Split(raw, ",") {
		if t := strings.TrimSpace(tok); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func msbmPrintReport(a *clikit.IO, rep authormeshtelevision.MeshSubmeshReport) {
	if rep.Output != "" {
		fmt.Fprintf(a.Stdout, "%s (%d/%d submeshes, %d/%d tris, sort=%s)\n",
			rep.Output, rep.OutputSubmeshes, rep.InputSubmeshes, rep.OutputTriangles, rep.InputTriangles, rep.Sort)
	} else {
		fmt.Fprintf(a.Stdout, "%s (%d/%d submeshes, %d/%d tris, sort=%s)\n",
			rep.Input, rep.OutputSubmeshes, rep.InputSubmeshes, rep.OutputTriangles, rep.InputTriangles, rep.Sort)
	}
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  #\tMATERIAL\tALPHA\tVERTS\tTRIS\tBOUNDS\tSTATUS")
	for _, s := range rep.Submeshes {
		status := "keep"
		if !s.Kept {
			status = "drop"
		}
		fmt.Fprintf(tw, "  %d\t%s\t%s\t%d\t%d\t[%.3g %.3g %.3g]..[%.3g %.3g %.3g]\t%s\n",
			s.Index, s.Material, s.AlphaMode, s.Vertices, s.Triangles,
			s.BoundsMin[0], s.BoundsMin[1], s.BoundsMin[2],
			s.BoundsMax[0], s.BoundsMax[1], s.BoundsMax[2],
			status)
	}
	_ = tw.Flush()
}
