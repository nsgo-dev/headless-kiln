package cli

import (
	"flag"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshsubmeshCommand = &command{
	name:    "meshsubmesh",
	args:    "<input.glb>",
	summary: "Inspect, filter, prune, and draw-order sort GLB submeshes by material, glob, index, or triangle count",
	define:  msbmDefine,
}

type msbmResult struct {
	result
	author.MeshSubmeshReport
}

func msbmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSubmeshOptions()
	var (
		outPath  string
		keepStr  string
		dropStr  string
		sortStr  string
		minTris  int
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (omit for inspect-only mode)")
	fs.StringVar(&keepStr, "keep", "", "comma-separated submesh indices, material names, or glob `patterns` to keep (mutually exclusive with -drop)")
	fs.StringVar(&dropStr, "drop", "", "comma-separated submesh indices, material names, or glob `patterns` to drop (mutually exclusive with -keep)")
	fs.StringVar(&sortStr, "sort", defaults.Sort, "submesh sort `order`: none, draw-order, tris-desc, or material")
	fs.IntVar(&minTris, "min-tris", defaults.MinTris, "drop submeshes with fewer than `N` triangles (>= 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshsubmesh takes one input GLB file, got %d arguments", len(args))
		}
		sortMode, err := author.ParseMeshSubmeshSort(sortStr)
		if err != nil {
			return usagef("-sort: %v", err)
		}
		if minTris < 0 {
			return usagef("-min-tris must be >= 0, got %d", minTris)
		}
		keep := msbmSplitCSV(keepStr)
		drop := msbmSplitCSV(dropStr)
		if len(keep) > 0 && len(drop) > 0 {
			return usagef("-keep and -drop are mutually exclusive")
		}

		opts := author.MeshSubmeshOptions{
			Keep:    keep,
			Drop:    drop,
			Sort:    sortMode,
			MinTris: minTris,
		}

		rep, err := author.FilterMeshSubmeshesGLB(args[0], strings.TrimSpace(outPath), opts)
		if err != nil {
			return err
		}

		doc := msbmResult{
			result:            result{Version: jsonVersion, Command: "meshsubmesh"},
			MeshSubmeshReport: rep,
		}
		if !asJSON {
			msbmPrintReport(a, rep)
		}
		return a.finish(asJSON, &doc, &doc.result)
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

func msbmPrintReport(a *app, rep author.MeshSubmeshReport) {
	if rep.Output != "" {
		fmt.Fprintf(a.stdout, "%s (%d/%d submeshes, %d/%d tris, sort=%s)\n",
			rep.Output, rep.OutputSubmeshes, rep.InputSubmeshes, rep.OutputTriangles, rep.InputTriangles, rep.Sort)
	} else {
		fmt.Fprintf(a.stdout, "%s (%d/%d submeshes, %d/%d tris, sort=%s)\n",
			rep.Input, rep.OutputSubmeshes, rep.InputSubmeshes, rep.OutputTriangles, rep.InputTriangles, rep.Sort)
	}
	tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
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
