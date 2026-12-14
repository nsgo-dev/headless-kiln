package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

var glbtexCommand = &command{
	name:    "glbtex",
	args:    "<input.glb>",
	summary: "Unpack embedded GLB textures to image files with manifest.json, or pack modified textures back into a GLB",
	define:  gtexDefine,
}

type gtexResult struct {
	result
	Mode     string                   `json:"mode"`
	Input    string                   `json:"input"`
	Dir      string                   `json:"dir"`
	Output   string                   `json:"output,omitempty"`
	Manifest *author.GLBTexManifest   `json:"manifest,omitempty"`
	Pack     *author.GLBTexPackReport `json:"pack,omitempty"`
}

func gtexDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		mode   string
		dir    string
		out    string
		asJSON bool
	)

	fs.StringVar(&mode, "mode", "unpack", "operation `mode`: unpack or pack")
	fs.StringVar(&dir, "dir", "", "texture `directory` (output directory for unpack, defaults to <stem>_textures; input directory for pack, required)")
	fs.StringVar(&out, "o", "", "output GLB `file` (required for -mode pack)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("glbtex takes one input GLB file, got %d arguments", len(args))
		}
		inPath := args[0]

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case "unpack":
			targetDir := strings.TrimSpace(dir)
			if targetDir == "" {
				stem := strings.TrimSuffix(inPath, filepath.Ext(inPath))
				targetDir = stem + "_textures"
			}
			manifest, err := author.UnpackGLBTextures(inPath, targetDir)
			if err != nil {
				return err
			}
			doc := gtexResult{
				result: result{
					Version:     jsonVersion,
					Command:     "glbtex",
					Diagnostics: []diag.Diagnostic{},
				},
				Mode:     "unpack",
				Input:    inPath,
				Dir:      targetDir,
				Manifest: &manifest,
			}
			return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
				gtexPrintUnpackSummary(w, targetDir, manifest)
			})

		case "pack":
			srcDir := strings.TrimSpace(dir)
			if srcDir == "" {
				return usagef("glbtex -mode pack requires -dir <tex-dir>")
			}
			outPath := strings.TrimSpace(out)
			if outPath == "" {
				return usagef("glbtex -mode pack requires -o <output.glb>")
			}
			if strings.ToLower(filepath.Ext(outPath)) != ".glb" {
				return usagef("-o must end in .glb, got %q", outPath)
			}
			rep, err := author.PackGLBTextures(inPath, srcDir, outPath)
			if err != nil {
				return err
			}
			doc := gtexResult{
				result: result{
					Version:     jsonVersion,
					Command:     "glbtex",
					Diagnostics: []diag.Diagnostic{},
				},
				Mode:   "pack",
				Input:  inPath,
				Dir:    srcDir,
				Output: outPath,
				Pack:   &rep,
			}
			return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
				gtexPrintPackSummary(w, rep)
			})

		default:
			return usagef("-mode must be unpack or pack, got %q", mode)
		}
	}
}

func gtexPrintUnpackSummary(w io.Writer, dir string, m author.GLBTexManifest) {
	fmt.Fprintf(w, "unpacked %d textures (%d bytes) to %s\n", m.TextureCount, m.TotalBytes, dir)
	if len(m.Textures) == 0 {
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "INDEX\tFILE\tSIZE\tMIME\tBYTES\tUSAGES")
	for _, tex := range m.Textures {
		fmt.Fprintf(tw, "%d\t%s\t%dx%d\t%s\t%d\t%s\n",
			tex.Index, tex.File, tex.Width, tex.Height, tex.MimeType, tex.Bytes, strings.Join(tex.Usages, ", "))
	}
	_ = tw.Flush()
}

func gtexPrintPackSummary(w io.Writer, rep author.GLBTexPackReport) {
	fmt.Fprintf(w, "packed %d textures into %s (%d -> %d bytes)\n",
		rep.ReplacedCount, rep.Output, rep.BytesBefore, rep.BytesAfter)
}
