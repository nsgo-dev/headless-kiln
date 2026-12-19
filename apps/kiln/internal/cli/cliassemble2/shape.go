package cliassemble2

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// compressShapes rewrites the morph targets of the .glb at inputPath as sparse, optionally quantized, accessors and writes the result to out, leaving everything else in the file as it was.
func (a *App) CompressShapes(doc *climesh.ShapeResult, asJSON bool, inputPath, out string, opts scenecore2.MorphCompressOptions) error {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return err
	}
	outBytes, rep, err := scenecore8.CompressMorphTargetsGLB(data, opts)
	if err != nil {
		return err
	}
	doc.Compress = &rep
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, outBytes); err != nil {
		return err
	}
	doc.File = out
	doc.Bytes = len(outBytes)
	if !asJSON {
		for _, t := range rep.Targets {
			var parts []string
			for _, at := range t.Attributes {
				layout := "sparse"
				if at.Dense {
					layout = "dense"
				}
				parts = append(parts, fmt.Sprintf("%s %s %s max error %.3g", at.Semantic, layout, at.Type, at.MaxError))
			}
			fmt.Fprintf(a.Stdout, "%s/%s: %d/%d vertices moved, %d -> %d bytes, %s\n", t.Mesh, t.Name, t.Moved, t.Vertices, t.BytesBefore, t.BytesAfter, strings.Join(parts, ", "))
		}
		for _, s := range rep.Skipped {
			fmt.Fprintf(a.Stdout, "skipped %s\n", s)
		}
		fmt.Fprintf(a.Stdout, "%s (%d targets, %d -> %d bytes)\n", out, len(rep.Targets), rep.BytesBefore, rep.BytesAfter)
	}
	return a.Finish(asJSON, doc, &doc.JSONResult)
}
