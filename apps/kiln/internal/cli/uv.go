package cli

import (
	"flag"
	"fmt"
	"path/filepath"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var uvCommand = &command{
	name:    "uv",
	args:    "<scene.yaml>",
	summary: "Export a 2D [0,1] UV wireframe layout PNG and audit UV coverage, overlaps, out-of-bounds and zero-area UV triangles",
	define:  defineUV,
}

type uvResult struct {
	result
	Scene       string                         `json:"scene"`
	Object      string                         `json:"object,omitempty"`
	File        string                         `json:"file,omitempty"`
	Size        int                            `json:"size"`
	PixelSHA256 string                         `json:"pixelSha256,omitempty"`
	Objects     map[string]scene.UVObjectStats `json:"objects,omitempty"`
}

func defineUV(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		objectID   string
		sz         int
		isolateStr string
		hideStr    string
		asJSON     bool
	)
	fs.StringVar(&out, "o", "", "output UV layout PNG `file` (default out/<scene name>-uv.png)")
	fs.StringVar(&objectID, "object", "", "optional object `id` (and descendants) to inspect instead of the whole scene")
	fs.IntVar(&sz, "size", 512, "square output image size in `pixels` (64-4096)")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("uv takes one scene file, got %d arguments", len(args))
		}
		if sz < 64 || sz > 4096 {
			return usagef("-size must be between 64 and 4096, got %d", sz)
		}
		scenePath := args[0]
		if out == "" {
			out = filepath.Join("out", sceneBase(scenePath)+"-uv.png")
		}
		sc, ds, err := scene.Load(scenePath, scene.LoadOptions{})
		if err != nil {
			return err
		}
		doc := uvResult{
			result: result{Version: jsonVersion, Command: "uv", Diagnostics: ds},
			Scene:  scenePath,
			Object: objectID,
			Size:   sz,
		}
		if diag.HasErrors(ds) {
			return a.finish(asJSON, &doc, &doc.result)
		}
		isoIDs, err := parseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := parseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		restoreVis, err := scene.ApplyVisibility(sc.Built, isoIDs, hideIDs)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreVis()

		img, stats, err := scene.RenderUVLayout(sc, objectID, sz)
		if err != nil {
			return usagef("%v", err)
		}
		if err := writePNGFile(out, img); err != nil {
			return err
		}
		doc.File = out
		doc.PixelSHA256 = render.PixelHash(img)
		doc.Objects = stats
		if !asJSON {
			fmt.Fprintln(a.stdout, out)
			for _, id := range sortedKeys(stats) {
				st := stats[id]
				fmt.Fprintf(a.stdout, "uv %s: hasUV %v, coverage %.1f%%, overlap %.1f%%, oob %d, zero-area %d\n",
					id, st.HasUV, st.Coverage*100, st.OverlapRatio*100, st.OutOfBoundsTriangles, st.ZeroAreaUVTriangles)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
