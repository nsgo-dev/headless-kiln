package clidraw

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var SplitCommand = &cliassemble2.Command{
	Name:    "split",
	Args:    "<input.glb>",
	Summary: "Separate a GLB mesh into individual GLB parts by loose shells, material slots, primitives, or face sets grown from normals",
	Define:  defineSplit,
}

type SplitResult struct {
	clicore.JSONResult
	OutDir   string `json:"outDir,omitempty"`
	Manifest string `json:"manifest,omitempty"`
	authormeshsplit.MeshSplitReport
}

func defineSplit(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		byStr    string
		recenter bool
		minTris  int
		angleDeg float64
		prefix   string
		asJSON   bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for split GLB files and manifest.json (default out/<name>-split)")
	fs.StringVar(&byStr, "by", string(authormeshsplit.MeshSplitLoose), "separation `mode`: loose, material, primitive, or normals (face sets bounded by creases sharper than -angle)")
	fs.BoolVar(&recenter, "recenter", false, "shift each part pivot to its own bottom-center (X/Z=0, minY=0) and record originalOffset")
	fs.IntVar(&minTris, "min-tris", authormeshsplit.DefaultMeshSplitMinTris, "minimum triangle `count` to keep a split part")
	fs.Float64Var(&angleDeg, "angle", authormeshsplit.DefaultMeshSplitAngleDeg, "largest dihedral angle in `degrees` (0-180) between faces of one face set, for -by normals")
	fs.StringVar(&prefix, "prefix", "", "filename `prefix` for emitted GLB parts (default input basename)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("split takes one input model file, got %d arguments", len(args))
		}
		mode, err := authormeshsplit.ParseMeshSplitMode(byStr)
		if err != nil {
			return clicore.Usagef("-by: %v", err)
		}
		if minTris < 1 {
			return clicore.Usagef("-min-tris must be >= 1, got %d", minTris)
		}
		if math.IsNaN(angleDeg) || angleDeg < 0 || angleDeg > 180 {
			return clicore.Usagef("-angle must be in [0, 180], got %v", angleDeg)
		}
		if mode != authormeshsplit.MeshSplitNormals && clicore.FlagSet(fs, "angle") {
			return clicore.Usagef("-angle applies only to -by normals")
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if strings.TrimSpace(outDir) == "" {
			outDir = filepath.Join("out", stem+"-split")
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}

		doc := SplitResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "split", Diagnostics: ds},
			OutDir:     outDir,
			MeshSplitReport: authormeshsplit.MeshSplitReport{
				Mode:  mode,
				Input: inPath,
			},
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := authormeshsplit.SplitBuiltMeshToDir(sc.Built, outDir, authormeshsplit.MeshSplitOptions{
			Mode:     mode,
			Recenter: recenter,
			MinTris:  minTris,
			AngleDeg: angleDeg,
			Prefix:   prefix,
			Input:    inPath,
		})
		if err != nil {
			return err
		}

		manifestPath := filepath.Join(outDir, "manifest.json")
		doc.Manifest = manifestPath
		doc.MeshSplitReport = rep

		if !asJSON {
			for _, p := range rep.Parts {
				fmt.Fprintf(a.Stdout, "%s (%d tris, %d verts, material=%s)\n",
					filepath.Join(outDir, p.File), p.Triangles, p.Vertices, p.Material)
			}
			fmt.Fprintf(a.Stdout, "split %d part(s) (by=%s, skipped=%d) -> %s\n",
				rep.PartsCount, rep.Mode, rep.SkippedParts, manifestPath)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
