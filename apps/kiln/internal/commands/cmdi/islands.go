package cmdi

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var IslandsCommand = &clikit.Command{
	Name:    "islands",
	Args:    "<input.glb>",
	Summary: "Decompose a GLB into connected geometric shells, filter debris, or export loose parts",
	Define:  mislDefine,
}

type mislResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshislands.IslandsReport
}

func mislDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		weldTol     float64
		minTris     int
		minSize     float64
		largestOnly bool
		centerEach  bool
		outPath     string
		outDir      string
		asJSON      bool
	)

	fs.Float64Var(&weldTol, "weld-tol", authormeshislands.DefaultIslandsWeldTol, "spatial vertex welding tolerance in `meters` to keep split UV/normal seams connected")
	fs.IntVar(&minTris, "min-tris", authormeshislands.DefaultIslandsMinTris, "drop shells with fewer than `N` triangles")
	fs.Float64Var(&minSize, "min-size", 0.0, "drop shells whose bounding-box diagonal is less than `meters`")
	fs.BoolVar(&largestOnly, "largest-only", false, "keep only the single largest passing shell by triangle count")
	fs.BoolVar(&centerEach, "center-each", false, "recenter XZ to 0 and ground minY=0 for each shell exported to -out-dir")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+", containing all kept shells merged together")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for individual island_XX.glb files and islands.json")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("islands takes one input GLB file, got %d arguments", len(args))
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol <= 0 {
			return clikit.Usagef("-weld-tol must be > 0, got %v", weldTol)
		}
		if minTris < 1 {
			return clikit.Usagef("-min-tris must be >= 1, got %d", minTris)
		}
		if math.IsNaN(minSize) || math.IsInf(minSize, 0) || minSize < 0 {
			return clikit.Usagef("-min-size must be >= 0, got %v", minSize)
		}

		opts := authormeshislands.IslandsOptions{
			WeldTol:     weldTol,
			MinTris:     minTris,
			MinSize:     minSize,
			LargestOnly: largestOnly,
			CenterEach:  centerEach,
		}

		model, err := a.ModelOut(strings.TrimSpace(outPath))
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshislands.SplitIslandsGLB(args[0], model.GLB, strings.TrimSpace(outDir), opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mislResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "islands"},
			IslandsReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			for _, isl := range rep.Islands {
				status := "kept"
				if !isl.Kept {
					status = "dropped"
				}
				if isl.File != "" {
					fmt.Fprintf(a.Stdout, "island %02d: %d tris, %d verts, diag=%.4fm (%s) -> %s\n",
						isl.Index, isl.Triangles, isl.Vertices, isl.Diagonal, status, filepath.Join(rep.OutDir, isl.File))
				} else {
					fmt.Fprintf(a.Stdout, "island %02d: %d tris, %d verts, diag=%.4fm (%s)\n",
						isl.Index, isl.Triangles, isl.Vertices, isl.Diagonal, status)
				}
			}
			fmt.Fprintf(a.Stdout, "islands: %d total, %d kept, %d dropped (%d -> %d tris)\n",
				rep.TotalIslands, rep.KeptIslands, rep.DroppedIslands, rep.TrianglesBefore, rep.TrianglesAfter)
			if rep.Output != "" {
				fmt.Fprintf(a.Stdout, "wrote %s\n", rep.Output)
			}
			if rep.OutDir != "" {
				fmt.Fprintf(a.Stdout, "wrote %s\n", filepath.Join(rep.OutDir, "islands.json"))
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
