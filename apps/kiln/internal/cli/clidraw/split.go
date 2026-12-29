package clidraw

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var SplitCommand = &cliassemble2.Command{
	Name:    "split",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Separate a model into GLB parts by loose shell, part, material, primitive or face set, or filter small shells out of it, keeping skins and clips",
	Define:  defineSplit,
}

type SplitResult struct {
	clicore.JSONResult
	OutDir   string `json:"outDir,omitempty"`
	DryRun   bool   `json:"dryRun,omitempty"`
	Manifest string `json:"manifest,omitempty"`
	// Sidecars are the files written beside -o, such as an .obj's material library.
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshsplit.MeshSplitReport
}

func defineSplit(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out         string
		outDir      string
		byStr       string
		recenterStr string
		minTris     int
		minSize     float64
		largestOnly bool
		weldTol     float64
		angleDeg    float64
		prefix      string
		dryRun      bool
		asJSON      bool
	)
	fs.StringVar(&out, "o", "", "write every kept part, where it is in the model, to this one mesh `file` ending in "+clikit.MeshFormatExts+", such as the model without its debris; without -out-dir, no other model is written")
	fs.StringVar(&outDir, "out-dir", "", "write each part to its own .glb in this `directory`, with a manifest.json (default out/<name>-split without -o)")
	fs.StringVar(&byStr, "by", string(authormeshsplit.MeshSplitLoose), "separation `mode`: loose (connected shells, across parts and materials), part (a node's mesh primitive, as kiln parts list shows, named after the node), material, primitive (as part, but numbered), or normals (face sets bounded by creases sharper than -angle)")
	fs.StringVar(&recenterStr, "recenter", string(authormeshsplit.MeshSplitRecenterNone), "`point` of its bounds each part in -out-dir has at the origin: none (it stays where it is in the model), bottom (bottom centre) or center; originalOffset records the move")
	fs.IntVar(&minTris, "min-tris", authormeshsplit.DefaultMeshSplitMinTris, "leave out parts of fewer than `count` triangles")
	fs.Float64Var(&minSize, "min-size", 0, "leave out parts whose bounding-box diagonal is less than `metres`")
	fs.BoolVar(&largestOnly, "largest-only", false, "keep only the part with the most triangles")
	fs.Float64Var(&weldTol, "weld-tol", authormeshsplit.DefaultMeshSplitWeldTol, "`metres` within which vertices count as one, for -by loose and normals, so UV seams, hard edges and small gaps do not separate parts")
	fs.Float64Var(&angleDeg, "angle", authormeshsplit.DefaultMeshSplitAngleDeg, "largest dihedral angle in `degrees` (0-180) between faces of one face set, for -by normals")
	fs.StringVar(&prefix, "prefix", "", "filename `prefix` for emitted GLB parts (default input basename)")
	fs.BoolVar(&dryRun, "dry-run", false, "report the parts and the ones the filters leave out, writing no file")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		recenter, err := authormeshsplit.ParseMeshSplitRecenter(recenterStr)
		if err != nil {
			return clicore.Usagef("-recenter: %v; -recenter takes a value now, bottom for what it did without one", err)
		}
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

		if math.IsNaN(minSize) || math.IsInf(minSize, 0) || minSize < 0 {
			return clicore.Usagef("-min-size must be finite and >= 0, got %v", minSize)
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol <= 0 {
			return clicore.Usagef("-weld-tol must be finite and > 0, got %v", weldTol)
		}
		if mode != authormeshsplit.MeshSplitLoose && mode != authormeshsplit.MeshSplitNormals && clicore.FlagSet(fs, "weld-tol") {
			return clicore.Usagef("-weld-tol applies only to -by loose and normals")
		}
		out, outDir = strings.TrimSpace(out), strings.TrimSpace(outDir)
		if _, ok := clikit.MeshFormat(out); out != "" && !ok {
			return clicore.Usagef("-o %q must end with %s; -out-dir takes a directory", out, clikit.MeshFormatExts)
		}
		if dryRun && (out != "" || outDir != "") {
			return clicore.Usagef("-dry-run writes no file; drop -o and -out-dir")
		}
		if recenter != authormeshsplit.MeshSplitRecenterNone && out != "" && outDir == "" {
			return clicore.Usagef("-recenter moves the parts in -out-dir, while -o keeps them where they are in the model; move the whole model with kiln pivot")
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" && outDir == "" && !dryRun {
			outDir = filepath.Join("out", stem+"-split")
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}

		doc := SplitResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "split", Diagnostics: ds},
			OutDir:     outDir,
			DryRun:     dryRun,
			MeshSplitReport: authormeshsplit.MeshSplitReport{
				Mode:  mode,
				Input: inPath,
			},
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		doc.Diagnostics = append(doc.Diagnostics, clibakemaps.HiddenDropped(sc, inPath, "split")...)
		clips, drops := scenefbx.ModelClips(sc.Built, 30)
		for _, dr := range drops {
			doc.Diagnostics = append(doc.Diagnostics, clibakemaps.AnimDropped(inPath, dr.Object, dr.Clip, dr.What))
		}
		anims := make([]scenemodel.GLBAnimation, len(clips))
		for i, c := range clips {
			anims[i] = c.Animation
		}
		model, err := a.KitIO().ModelOut(out)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshsplit.SplitBuiltMeshFiles(sc.Built, outDir, model.GLB, authormeshsplit.MeshSplitOptions{
			Mode:        mode,
			Recenter:    recenter,
			MinTris:     minTris,
			MinSize:     minSize,
			LargestOnly: largestOnly,
			WeldTol:     weldTol,
			AngleDeg:    angleDeg,
			Prefix:      prefix,
			Input:       inPath,
			Clips:       anims,
		})
		if err != nil {
			return err
		}

		rep.Output = model.Path
		doc.MeshSplitReport = rep
		if err := model.Save(&doc.JSONResult); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if outDir != "" {
			doc.Manifest = filepath.Join(outDir, "manifest.json")
		}

		if !asJSON {
			for _, p := range rep.Parts {
				name := p.Name
				if p.File != "" {
					name = filepath.Join(outDir, p.File)
				}
				fmt.Fprintf(a.Stdout, "%s (%d tris, %d verts, diagonal=%.4gm, material=%s)\n", name, p.Triangles, p.Vertices, p.Diagonal, p.Material)
			}
			for _, p := range rep.Skipped {
				fmt.Fprintf(a.Stdout, "left out: %d tris, %d verts, diagonal=%.4gm, material=%s\n", p.Triangles, p.Vertices, p.Diagonal, p.Material)
			}
			fmt.Fprintf(a.Stdout, "split %d part(s) (by=%s, skipped=%d, tris %d -> %d)", rep.PartsCount, rep.Mode, rep.SkippedParts, rep.TrianglesBefore, rep.TrianglesAfter)
			for _, f := range []string{rep.Output, doc.Manifest} {
				if f != "" {
					fmt.Fprintf(a.Stdout, " -> %s", f)
				}
			}
			fmt.Fprintln(a.Stdout)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
