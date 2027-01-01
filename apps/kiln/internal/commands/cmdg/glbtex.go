package cmdg

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var GlbtexCommand = &clikit.Command{
	Name:    "glbtex",
	Args:    "<input.glb>",
	Summary: "Unpack embedded GLB textures to image files with manifest.json, or pack modified textures back into a GLB",
	OutExts: []string{".glb", ""},
	Define:  gtexDefine,
}

type gtexResult struct {
	clikit.Result
	Mode     string                      `json:"mode"`
	Input    string                      `json:"input"`
	Dir      string                      `json:"dir"`
	Output   string                      `json:"output,omitempty"`
	Manifest *authorglb.GLBTexManifest   `json:"manifest,omitempty"`
	Pack     *authorglb.GLBTexPackReport `json:"pack,omitempty"`
}

func gtexDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode   string
		dir    string
		out    string
		asJSON bool
	)

	fs.StringVar(&mode, "mode", "unpack", "operation `mode`: unpack or pack")
	fs.StringVar(&dir, "tex-dir", "", "texture `directory` (output directory for unpack, which -o names too, defaults to <stem>_textures; input directory for pack, required)")
	fs.StringVar(&out, "o", "", "output GLB `file` (required for -mode pack)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("glbtex takes one input GLB file, got %d arguments", len(args))
		}
		inPath := args[0]

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case "unpack":
			if out != "" && dir == "" && filepath.Ext(out) == "" {
				// A folder in -o can only be where the textures go.
				dir, out = out, ""
			}
			if out != "" {
				return clikit.Usagef("glbtex -mode unpack takes no -o: it writes the textures to -tex-dir; give -mode pack to write a GLB from them")
			}
			targetDir := strings.TrimSpace(dir)
			if targetDir == "" {
				stem := strings.TrimSuffix(inPath, filepath.Ext(inPath))
				targetDir = stem + "_textures"
			}
			manifest, err := authorglb.UnpackGLBTextures(inPath, targetDir)
			if err != nil {
				return err
			}
			doc := gtexResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "glbtex",
					Diagnostics: []diag.Diagnostic{},
				},
				Mode:     "unpack",
				Input:    inPath,
				Dir:      targetDir,
				Manifest: &manifest,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				gtexPrintUnpackSummary(w, targetDir, manifest)
			})

		case "pack":
			srcDir := strings.TrimSpace(dir)
			if srcDir == "" {
				return clikit.Usagef("glbtex -mode pack requires -tex-dir <dir>")
			}
			outPath := strings.TrimSpace(out)
			if outPath == "" {
				return clikit.Usagef("glbtex -mode pack requires -o <output.glb>")
			}
			if strings.ToLower(filepath.Ext(outPath)) != ".glb" {
				return clikit.Usagef("-o must end in .glb, got %q", outPath)
			}
			rep, err := authorglb.PackGLBTextures(inPath, srcDir, outPath)
			if err != nil {
				return err
			}
			doc := gtexResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "glbtex",
					Diagnostics: []diag.Diagnostic{},
				},
				Mode:   "pack",
				Input:  inPath,
				Dir:    srcDir,
				Output: outPath,
				Pack:   &rep,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				gtexPrintPackSummary(w, rep)
			})

		default:
			return clikit.Usagef("-mode must be unpack or pack, got %q", mode)
		}
	}
}

func gtexPrintUnpackSummary(w io.Writer, dir string, m authorglb.GLBTexManifest) {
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

func gtexPrintPackSummary(w io.Writer, rep authorglb.GLBTexPackReport) {
	fmt.Fprintf(w, "packed %d textures into %s (%d -> %d bytes)\n",
		rep.ReplacedCount, rep.Output, rep.BytesBefore, rep.BytesAfter)
}
