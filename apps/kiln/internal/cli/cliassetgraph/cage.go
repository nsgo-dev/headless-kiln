package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var cageCommand = &cliassemble2.Command{
	Name:    "cage",
	Args:    "<low-poly-file>",
	Summary: "Generate a topology-exact smooth-normal baking cage mesh (optionally auto-fitted to enclose a high-poly mesh) for kiln bakemaps -cage",
	Define:  defineCage,
}

type CageResult struct {
	clicore.JSONResult
	Input     string   `json:"input"`
	HighInput string   `json:"highInput,omitempty"`
	File      string   `json:"file,omitempty"`
	Sidecars  []string `json:"sidecars,omitempty"`
	Format    string   `json:"format,omitempty"`
	Bytes     int      `json:"bytes,omitempty"`
	sceneassembly.BakeCageReport
}

func defineCage(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out     string
		offset  float64
		highIn  string
		padding float64
		smooth  int
		rel     bool
		maxOff  float64
		asJSON  bool
	)
	fs.StringVar(&out, "o", "", "output cage mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-cage.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.Float64Var(&offset, "offset", 0, "base outward extrusion distance along averaged smooth normals in `metres` (0 defaults to 2% of diagonal without -high, or local auto-fit with -high)")
	fs.StringVar(&highIn, "high", "", "optional high-poly mesh `file` ("+clicore.ModelArgExts+", *.scene.yaml, *.cad.yaml or *.sculpt.yaml) to auto-fit the cage envelope around")
	fs.Float64Var(&padding, "padding", sceneassembly.DefaultBakeCagePadding, "extra outward safety margin in `metres` added when auto-fitting to -high")
	fs.BoolVar(&rel, "relative", false, "read -offset as a fraction of the low-poly bounding-box diagonal instead of metres")
	fs.Float64Var(&maxOff, "max-offset", 0, "cap every vertex's extrusion distance at `metres` after auto-fitting and smoothing (0 leaves it unlimited)")
	fs.IntVar(&smooth, "smooth", sceneassembly.DefaultBakeCageSmooth, "envelope-preserving Laplacian smoothing `passes` on the per-vertex offset field (0 disables)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("cage takes one low-poly input file, got %d arguments", len(args))
		}
		inPath := args[0]

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < 0 {
			return clicore.Usagef("-offset must be finite and non-negative, got %v", offset)
		}
		if math.IsNaN(padding) || math.IsInf(padding, 0) || padding < 0 {
			return clicore.Usagef("-padding must be finite and non-negative, got %v", padding)
		}
		if smooth < 0 {
			return clicore.Usagef("-smooth must be non-negative, got %d", smooth)
		}
		if math.IsNaN(maxOff) || math.IsInf(maxOff, 0) || maxOff < 0 {
			return clicore.Usagef("-max-offset must be finite and non-negative, got %v", maxOff)
		}
		if out != "" {
			if _, ok := clibakemaps.MeshFormat(out); !ok {
				return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
			}
		}

		lowSc, lowDS, stem, err := clibakemaps.LoadBakeInput(inPath)
		if err != nil && lowSc == nil {
			return err
		}

		if out == "" {
			out = filepath.Join("out", stem+"-cage.glb")
		}
		format, _ := clibakemaps.MeshFormat(out)

		doc := CageResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "cage"},
			Input:      inPath,
			HighInput:  highIn,
			Format:     format,
		}
		doc.Diagnostics = append(doc.Diagnostics, lowDS...)
		if diag.HasErrors(lowDS) || lowSc == nil || lowSc.Built == nil {
			diag.Sort(doc.Diagnostics)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		var highBuilt *scenemodel.Built
		if highIn != "" {
			highSc, highDS, _, herr := clibakemaps.LoadBakeInput(highIn)
			if herr != nil && highSc == nil {
				return herr
			}
			doc.Diagnostics = append(doc.Diagnostics, highDS...)
			if diag.HasErrors(highDS) || highSc == nil || highSc.Built == nil {
				diag.Sort(doc.Diagnostics)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			highBuilt = highSc.Built
		}

		rep, err := sceneassembly.BuildBakeCage(lowSc.Built, sceneassembly.BakeCageOptions{
			Offset:     offset,
			High:       highBuilt,
			Padding:    padding,
			PaddingSet: set["padding"],
			Smooth:     smooth,
			SmoothSet:  set["smooth"],
			Relative:   rel,
			MaxOffset:  maxOff,
		})
		if err != nil {
			return err
		}
		doc.BakeCageReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			outBytes, _, err = sceneexportglb.ExportGLB(lowSc.Built, scenefbx.ModelAnimations(lowSc.Built))
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(lowSc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem + "_cage"})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			if rep.EnclosedHighVertsPct != nil {
				fmt.Fprintf(a.Stdout, "%s (parts=%d, verts=%d, offset=[%.4g..%.4g]m mean=%.4gm, enclosed=%.1f%%, %d bytes)\n",
					out, rep.Parts, rep.Vertices, rep.MinOffset, rep.MaxOffset, rep.MeanOffset, *rep.EnclosedHighVertsPct, doc.Bytes)
			} else {
				fmt.Fprintf(a.Stdout, "%s (parts=%d, verts=%d, offset=[%.4g..%.4g]m mean=%.4gm, %d bytes)\n",
					out, rep.Parts, rep.Vertices, rep.MinOffset, rep.MaxOffset, rep.MeanOffset, doc.Bytes)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
